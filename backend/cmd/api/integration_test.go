package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pkbm-cbt/backend/internal/config"
	"pkbm-cbt/backend/internal/db"
)

func setupTestServer(t *testing.T) (*httptest.Server, *pgxpool.Pool, config.Config) {
	t.Helper()
	cfg := config.Load()
	cfg.MediaRoot = t.TempDir()
	cfg.ExamBrowserSecret = "test-browser-secret-123456"

	ctx := context.Background()
	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := db.RunMigrations(ctx, cfg.DatabaseURL, migrationsDir, "reset"); err != nil {
		t.Fatalf("reset migrations: %v", err)
	}
	if err := db.RunMigrations(ctx, cfg.DatabaseURL, migrationsDir, "up"); err != nil {
		t.Fatalf("up migrations: %v", err)
	}

	pool, err := db.ConnectPool(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
	})

	ts := httptest.NewServer(NewRouter(pool, cfg))
	t.Cleanup(ts.Close)
	return ts, pool, cfg
}

func newCookieClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar}
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any, headers ...map[string]string) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal json: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, hm := range headers {
		for k, v := range hm {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

func loginClient(t *testing.T, baseURL, identifier, pin string) *http.Client {
	t.Helper()
	client := newCookieClient(t)
	resp, raw := doJSON(t, client, http.MethodPost, baseURL+"/api/v1/auth/login", map[string]string{
		"identifier": identifier,
		"pin":        pin,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed for %s: status=%d body=%s", identifier, resp.StatusCode, string(raw))
	}
	return client
}

func makeExamBrowserHeaders(secret, clientName string) map[string]string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(clientName + ":" + ts))
	sig := hex.EncodeToString(mac.Sum(nil))
	return map[string]string{
		"X-Exam-Client":           clientName,
		"X-Exam-Client-Timestamp": ts,
		"X-Exam-Client-Signature": sig,
	}
}

func TestEndToEndMVPWorkflow(t *testing.T) {
	ts, _, cfg := setupTestServer(t)
	baseURL := ts.URL

	// 1. Health check (Fase 0)
	anon := newCookieClient(t)
	resp, raw := doJSON(t, anon, http.MethodGet, baseURL+"/healthz", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"db":"ok"`) {
		t.Fatalf("unexpected healthz response: %d %s", resp.StatusCode, string(raw))
	}

	// 2. Login rate limit (Fase 1)
	for i := 0; i < 5; i++ {
		r, _ := doJSON(t, anon, http.MethodPost, baseURL+"/api/v1/auth/login", map[string]string{
			"identifier": "nobody",
			"pin":        "wrong",
		})
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on attempt %d, got %d", i+1, r.StatusCode)
		}
	}
	rLim, _ := doJSON(t, anon, http.MethodPost, baseURL+"/api/v1/auth/login", map[string]string{
		"identifier": "nobody",
		"pin":        "wrong",
	})
	if rLim.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limited, got %d", rLim.StatusCode)
	}

	// 3. Admin login + CSV Import (duplikasi NISN & error baris) + Reset PIN
	adminClient := loginClient(t, baseURL, "admin", "admin123")

	csvContent := "identifier,full_name,pin,role,program,rombel\n" +
		"30812495,Ahmad Kurniawan,112233,student,C,C-12A\n" +
		"30812495,Duplikat Ahmad,112233,student,C,C-12A\n" +
		"tutor01,Budi Tutor,tutor123,tutor,,\n" +
		"bad01,Siswa Tanpa Paket,112233,student,,\n"

	var csvBuf bytes.Buffer
	mw := multipart.NewWriter(&csvBuf)
	fw, _ := mw.CreateFormFile("file", "peserta.csv")
	_, _ = fw.Write([]byte(csvContent))
	_ = mw.Close()

	reqCSV, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/admin/users/import-csv", &csvBuf)
	reqCSV.Header.Set("Content-Type", mw.FormDataContentType())
	respCSV, err := adminClient.Do(reqCSV)
	if err != nil {
		t.Fatalf("import csv: %v", err)
	}
	rawCSV, _ := io.ReadAll(respCSV.Body)
	respCSV.Body.Close()
	if respCSV.StatusCode != http.StatusOK {
		t.Fatalf("import csv status=%d body=%s", respCSV.StatusCode, string(rawCSV))
	}
	var csvRes struct {
		TotalRows int `json:"total_rows"`
		Inserted  int `json:"inserted"`
		Skipped   int `json:"skipped"`
		Errors    []struct {
			Row        int    `json:"row"`
			Identifier string `json:"identifier"`
			Reason     string `json:"reason"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(rawCSV, &csvRes)
	if csvRes.Inserted != 2 || csvRes.Skipped != 2 || len(csvRes.Errors) != 2 {
		t.Fatalf("unexpected CSV import result: %+v", csvRes)
	}

	// Reset PIN for student
	respUsers, rawUsers := doJSON(t, adminClient, http.MethodGet, baseURL+"/api/v1/admin/users?search=30812495", nil)
	if respUsers.StatusCode != http.StatusOK {
		t.Fatalf("list users failed: %d", respUsers.StatusCode)
	}
	var usersList struct {
		Items []struct {
			ID         string `json:"id"`
			Identifier string `json:"identifier"`
		} `json:"items"`
	}
	_ = json.Unmarshal(rawUsers, &usersList)
	studentID := usersList.Items[0].ID

	respReset, rawReset := doJSON(t, adminClient, http.MethodPost, baseURL+"/api/v1/admin/users/"+studentID+"/reset-pin", map[string]string{
		"new_pin": "654321",
	})
	if respReset.StatusCode != http.StatusOK || !strings.Contains(string(rawReset), "654321") {
		t.Fatalf("reset pin failed: %d %s", respReset.StatusCode, string(rawReset))
	}

	// 4. RBAC checks
	tutorClient := loginClient(t, baseURL, "tutor01", "tutor123")
	studentClient := loginClient(t, baseURL, "30812495", "654321")

	if r, _ := doJSON(t, studentClient, http.MethodGet, baseURL+"/api/v1/questions", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected student forbidden on /questions, got %d", r.StatusCode)
	}
	if r, _ := doJSON(t, tutorClient, http.MethodGet, baseURL+"/api/v1/admin/users", nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("expected tutor forbidden on /admin/users, got %d", r.StatusCode)
	}

	// 5. Upload & Compress Image (1600x900 PNG -> compressed JPEG <= 1200px) + Serve Media
	img := image.NewRGBA(image.Rect(0, 0, 1600, 900))
	for x := 0; x < 100; x++ {
		img.Set(x, x, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)

	var upBuf bytes.Buffer
	upWriter := multipart.NewWriter(&upBuf)
	upPart, _ := upWriter.CreateFormFile("file", "diagram.png")
	_, _ = upPart.Write(pngBuf.Bytes())
	_ = upWriter.Close()

	reqUp, _ := http.NewRequest(http.MethodPost, baseURL+"/api/v1/media/upload", &upBuf)
	reqUp.Header.Set("Content-Type", upWriter.FormDataContentType())
	respUp, err := tutorClient.Do(reqUp)
	if err != nil {
		t.Fatalf("upload media: %v", err)
	}
	rawUp, _ := io.ReadAll(respUp.Body)
	respUp.Body.Close()
	if respUp.StatusCode != http.StatusCreated {
		t.Fatalf("upload failed: %d %s", respUp.StatusCode, string(rawUp))
	}
	var upRes struct {
		MediaPath string `json:"media_path"`
		MediaURL  string `json:"media_url"`
	}
	_ = json.Unmarshal(rawUp, &upRes)

	respImg, err := studentClient.Get(baseURL + upRes.MediaURL)
	if err != nil || respImg.StatusCode != http.StatusOK {
		t.Fatalf("get uploaded media failed: %v", err)
	}
	imgBytes, _ := io.ReadAll(respImg.Body)
	respImg.Body.Close()
	decodedImg, err := jpeg.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		t.Fatalf("expected compressed JPEG output: %v", err)
	}
	if decodedImg.Bounds().Dx() != 1200 {
		t.Fatalf("expected resized width 1200, got %d", decodedImg.Bounds().Dx())
	}

	// 6. Create 2 PG Questions
	createQ := func(prompt, correct string, pts float64) string {
		r, rawQ := doJSON(t, tutorClient, http.MethodPost, baseURL+"/api/v1/questions", map[string]any{
			"program":    "C",
			"subject":    "Matematika",
			"prompt":     prompt,
			"media_path": upRes.MediaPath,
			"options": []map[string]string{
				{"key": "A", "text": "Pilihan A"},
				{"key": "B", "text": "Pilihan B"},
				{"key": "C", "text": "Pilihan C"},
				{"key": "D", "text": "Pilihan D"},
			},
			"correct_option": correct,
			"points":         pts,
		})
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create question failed: %d %s", r.StatusCode, string(rawQ))
		}
		var qr struct {
			Question struct {
				ID string `json:"id"`
			} `json:"question"`
		}
		_ = json.Unmarshal(rawQ, &qr)
		return qr.Question.ID
	}

	q1ID := createQ("Soal 1 snapshot test", "B", 40)
	q2ID := createQ("Soal 2 snapshot test", "D", 60)

	// 7. Create Exam with Token + Exam Browser Gate, attach questions, publish, then mutate Q1 in bank soal
	now := time.Now().UTC()
	rEx, rawEx := doJSON(t, tutorClient, http.MethodPost, baseURL+"/api/v1/exams", map[string]any{
		"code":                    "CBT-C01",
		"title":                   "UAS Matematika Paket C",
		"program":                 "C",
		"subject":                 "Matematika",
		"duration_minutes":        90,
		"open_at":                 now.Add(-5 * time.Minute),
		"close_at":                now.Add(2 * time.Hour),
		"token":                   "PKBMC26",
		"shuffle_questions":       true,
		"shuffle_options":         true,
		"requires_exam_browser":   true,
		"show_result_immediately": false,
	})
	if rEx.StatusCode != http.StatusCreated {
		t.Fatalf("create exam failed: %d %s", rEx.StatusCode, string(rawEx))
	}
	var exRes struct {
		Exam struct {
			ID string `json:"id"`
		} `json:"exam"`
	}
	_ = json.Unmarshal(rawEx, &exRes)
	examID := exRes.Exam.ID

	rAttach, rawAttach := doJSON(t, tutorClient, http.MethodPut, baseURL+"/api/v1/exams/"+examID+"/questions", map[string]any{
		"items": []map[string]any{
			{"question_id": q1ID, "order_no": 1},
			{"question_id": q2ID, "order_no": 2},
		},
	})
	if rAttach.StatusCode != http.StatusOK {
		t.Fatalf("attach questions failed: %d %s", rAttach.StatusCode, string(rawAttach))
	}

	if rPub, rawPub := doJSON(t, tutorClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/publish", nil); rPub.StatusCode != http.StatusOK {
		t.Fatalf("publish exam failed: %d %s", rPub.StatusCode, string(rawPub))
	}

	// Mutate Q1 after publish — must NOT alter exam snapshot!
	_, _ = doJSON(t, tutorClient, http.MethodPatch, baseURL+"/api/v1/questions/"+q1ID, map[string]any{
		"program": "C",
		"subject": "Matematika",
		"prompt":  "Soal 1 DIUBAH SETELAH PUBLISH",
		"options": []map[string]string{
			{"key": "A", "text": "Baru A"},
			{"key": "B", "text": "Baru B"},
			{"key": "C", "text": "Baru C"},
			{"key": "D", "text": "Baru D"},
		},
		"correct_option": "A",
		"points":         10,
	})

	// 8. Browser Gate & Token Validation
	rNoGate, rawNoGate := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/start", map[string]string{"token": "PKBMC26"})
	if rNoGate.StatusCode != http.StatusForbidden || !strings.Contains(string(rawNoGate), "BROWSER_REQUIRED") {
		t.Fatalf("expected BROWSER_REQUIRED, got %d %s", rNoGate.StatusCode, string(rawNoGate))
	}

	browserHeaders := makeExamBrowserHeaders(cfg.ExamBrowserSecret, "pkbm-exam-browser/3.0")
	rBadTok, rawBadTok := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/start", map[string]string{"token": "SALAH"}, browserHeaders)
	if rBadTok.StatusCode != http.StatusForbidden || !strings.Contains(string(rawBadTok), "TOKEN_INVALID") {
		t.Fatalf("expected TOKEN_INVALID, got %d %s", rBadTok.StatusCode, string(rawBadTok))
	}

	// 9. StartAttempt -> Check no answer key leak + deterministic shuffle on resume
	rStart1, rawStart1 := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/start", map[string]string{"token": "PKBMC26"}, browserHeaders)
	if rStart1.StatusCode != http.StatusOK {
		t.Fatalf("start attempt failed: %d %s", rStart1.StatusCode, string(rawStart1))
	}
	bodyStr1 := string(rawStart1)
	if strings.Contains(bodyStr1, "correct_option") {
		t.Fatalf("SECURITY VIOLATION: answer key leaked to student: %s", bodyStr1)
	}
	if strings.Contains(bodyStr1, "DIUBAH SETELAH PUBLISH") {
		t.Fatalf("SNAPSHOT VIOLATION: post-publish edit affected active exam: %s", bodyStr1)
	}

	var startRes1 struct {
		AttemptID string `json:"attempt_id"`
		Questions []struct {
			QuestionID string `json:"question_id"`
			OrderNo    int    `json:"order_no"`
			Options    []struct {
				Key string `json:"key"`
			} `json:"options"`
		} `json:"questions"`
	}
	_ = json.Unmarshal(rawStart1, &startRes1)

	// Resume StartAttempt -> must return same attempt_id & identical shuffle order
	rStart2, rawStart2 := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/start", map[string]string{}, browserHeaders)
	if rStart2.StatusCode != http.StatusOK {
		t.Fatalf("resume attempt failed: %d %s", rStart2.StatusCode, string(rawStart2))
	}
	var startRes2 struct {
		AttemptID string `json:"attempt_id"`
		Questions []struct {
			QuestionID string `json:"question_id"`
			Options    []struct {
				Key string `json:"key"`
			} `json:"options"`
		} `json:"questions"`
	}
	_ = json.Unmarshal(rawStart2, &startRes2)
	if startRes1.AttemptID != startRes2.AttemptID || len(startRes1.Questions) != 2 || startRes1.Questions[0].QuestionID != startRes2.Questions[0].QuestionID {
		t.Fatalf("deterministic resume mismatch")
	}

	attemptID := startRes1.AttemptID

	// 10. Upsert answers (Q1=B correct 40pts, Q2=A wrong 0pts) + Record window_blur event
	rAns1, _ := doJSON(t, studentClient, http.MethodPatch, baseURL+"/api/v1/attempts/"+attemptID+"/answers", map[string]any{
		"question_id":     q1ID,
		"selected_option": "B",
		"is_flagged":      false,
	}, browserHeaders)
	if rAns1.StatusCode != http.StatusOK {
		t.Fatalf("upsert answer 1 failed: %d", rAns1.StatusCode)
	}
	rAns2, _ := doJSON(t, studentClient, http.MethodPatch, baseURL+"/api/v1/attempts/"+attemptID+"/answers", map[string]any{
		"question_id":     q2ID,
		"selected_option": "A",
		"is_flagged":      true,
	}, browserHeaders)
	if rAns2.StatusCode != http.StatusOK {
		t.Fatalf("upsert answer 2 failed: %d", rAns2.StatusCode)
	}

	rEv, rawEv := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/attempts/"+attemptID+"/events", map[string]any{
		"event_type": "window_blur",
		"metadata":   map[string]string{"reason": "focus_lost"},
	})
	if rEv.StatusCode != http.StatusOK || !strings.Contains(string(rawEv), `"violation_count":1`) {
		t.Fatalf("unexpected event response: %d %s", rEv.StatusCode, string(rawEv))
	}

	// Verify GET /api/v1/attempts/:id (refresh mid-exam) & GET /api/v1/student/exams
	rGetAtt, rawGetAtt := doJSON(t, studentClient, http.MethodGet, baseURL+"/api/v1/attempts/"+attemptID, nil, browserHeaders)
	if rGetAtt.StatusCode != http.StatusOK || strings.Contains(string(rawGetAtt), "correct_option") || !strings.Contains(string(rawGetAtt), `"saved_answers"`) {
		t.Fatalf("unexpected GET attempt response: %d %s", rGetAtt.StatusCode, string(rawGetAtt))
	}
	rStuExams, rawStuExams := doJSON(t, studentClient, http.MethodGet, baseURL+"/api/v1/student/exams", nil)
	if rStuExams.StatusCode != http.StatusOK || !strings.Contains(string(rawStuExams), "CBT-C01") {
		t.Fatalf("unexpected student exams list: %d %s", rStuExams.StatusCode, string(rawStuExams))
	}
	rDash, rawDash := doJSON(t, adminClient, http.MethodGet, baseURL+"/api/v1/dashboard/summary", nil)
	if rDash.StatusCode != http.StatusOK || !strings.Contains(string(rawDash), `"total_events":1`) {
		t.Fatalf("unexpected dashboard summary: %d %s", rDash.StatusCode, string(rawDash))
	}

	// 11. Submit Attempt twice -> Idempotent, score withheld (null) until published!
	rSub1, rawSub1 := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/attempts/"+attemptID+"/submit", nil, browserHeaders)
	if rSub1.StatusCode != http.StatusOK {
		t.Fatalf("submit 1 failed: %d %s", rSub1.StatusCode, string(rawSub1))
	}
	var subRes struct {
		Status           string   `json:"status"`
		ResultsPublished bool     `json:"results_published"`
		ScoreTotal       *float64 `json:"score_total"`
		MaxScore         float64  `json:"max_score"`
	}
	_ = json.Unmarshal(rawSub1, &subRes)
	if subRes.Status != "graded" || subRes.ResultsPublished || subRes.ScoreTotal != nil || subRes.MaxScore != 100 {
		t.Fatalf("unexpected submit result before publish: %+v", subRes)
	}

	rSub2, _ := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/attempts/"+attemptID+"/submit", nil, browserHeaders)
	if rSub2.StatusCode != http.StatusOK {
		t.Fatalf("idempotent double submit failed: %d", rSub2.StatusCode)
	}

	// Attempt re-start after submit -> 409 ATTEMPT_ALREADY_SUBMITTED
	rReStart, rawReStart := doJSON(t, studentClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/start", map[string]string{}, browserHeaders)
	if rReStart.StatusCode != http.StatusConflict || !strings.Contains(string(rawReStart), "ATTEMPT_ALREADY_SUBMITTED") {
		t.Fatalf("expected ATTEMPT_ALREADY_SUBMITTED, got %d %s", rReStart.StatusCode, string(rawReStart))
	}

	// 12. Publish Results (Admin only) + Student sees 40.00 + Export CSV
	if rTutorPub, _ := doJSON(t, tutorClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/publish-results", nil); rTutorPub.StatusCode != http.StatusForbidden {
		t.Fatalf("expected tutor forbidden on publish-results, got %d", rTutorPub.StatusCode)
	}
	if rAdminPub, _ := doJSON(t, adminClient, http.MethodPost, baseURL+"/api/v1/exams/"+examID+"/publish-results", nil); rAdminPub.StatusCode != http.StatusOK {
		t.Fatalf("admin publish-results failed: %d", rAdminPub.StatusCode)
	}

	rStuRes, rawStuRes := doJSON(t, studentClient, http.MethodGet, baseURL+"/api/v1/student/attempts/"+attemptID+"/result", nil)
	if rStuRes.StatusCode != http.StatusOK {
		t.Fatalf("student result failed: %d %s", rStuRes.StatusCode, string(rawStuRes))
	}
	var stuResult struct {
		ResultsPublished bool     `json:"results_published"`
		ScoreTotal       *float64 `json:"score_total"`
	}
	_ = json.Unmarshal(rawStuRes, &stuResult)
	if !stuResult.ResultsPublished || stuResult.ScoreTotal == nil || *stuResult.ScoreTotal != 40 {
		t.Fatalf("expected published score 40, got %+v", stuResult)
	}

	rCSVExp, rawCSVExp := doJSON(t, adminClient, http.MethodGet, baseURL+"/api/v1/exams/"+examID+"/results/export.csv", nil)
	if rCSVExp.StatusCode != http.StatusOK || !strings.Contains(string(rawCSVExp), "30812495,Ahmad Kurniawan,C,C-12A,graded") || !strings.Contains(string(rawCSVExp), "40.00,100.00") {
		t.Fatalf("unexpected CSV export: %d %s", rCSVExp.StatusCode, string(rawCSVExp))
	}
}
