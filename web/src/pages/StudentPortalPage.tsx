import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Calendar, Clock, GraduationCap, KeyRound, Lock, LogOut, Play, ShieldAlert } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

export interface StudentExamItem {
  exam_id: string;
  code: string;
  title: string;
  subject: string;
  duration_minutes: number;
  open_at: string;
  close_at: string;
  requires_token: boolean;
  requires_exam_browser: boolean;
  exam_status: "published" | "closed";
  attempt_id: string | null;
  attempt_status: "in_progress" | "submitted" | "graded" | "expired" | null;
  results_published: boolean;
  score_total: number | null;
  max_score: number;
}

export default function StudentPortalPage() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  const [exams, setExams] = useState<StudentExamItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [tokenModalExam, setTokenModalExam] = useState<StudentExamItem | null>(null);
  const [tokenInput, setTokenInput] = useState("");
  const [startError, setStartError] = useState<string | null>(null);
  const [startingId, setStartingId] = useState<string | null>(null);

  const loadExams = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const data = await apiFetch<{ items: StudentExamItem[] }>("/api/v1/student/exams");
      setExams(data.items);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat daftar ujian");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadExams();
  }, [loadExams]);

  async function startExam(exam: StudentExamItem, token?: string) {
    setStartError(null);
    setStartingId(exam.exam_id);
    try {
      const data = await apiFetch<{ attempt_id: string }>(`/api/v1/exams/${exam.exam_id}/start`, {
        method: "POST",
        body: JSON.stringify({
          token: token ?? "",
          client_platform: "desktop_web",
        }),
      });
      setTokenModalExam(null);
      setTokenInput("");
      navigate(`/exam/${data.attempt_id}`, { state: { initialAttempt: data } });
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : "Gagal memulai ujian";
      if (tokenModalExam) {
        setStartError(msg);
      } else {
        setErrorMsg(msg);
      }
    } finally {
      setStartingId(null);
    }
  }

  function handleActionClick(exam: StudentExamItem) {
    if (exam.attempt_id && exam.attempt_status === "in_progress") {
      void startExam(exam);
      return;
    }
    if (exam.requires_token) {
      setTokenInput("");
      setStartError(null);
      setTokenModalExam(exam);
      return;
    }
    void startExam(exam);
  }

  function getWindowState(exam: StudentExamItem) {
    const now = Date.now();
    const open = new Date(exam.open_at).getTime();
    const close = new Date(exam.close_at).getTime();
    if (exam.exam_status === "closed" || now > close) return "closed";
    if (now < open) return "upcoming";
    return "open";
  }

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b bg-card">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-3.5">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-md bg-foreground text-background">
              <GraduationCap className="h-5 w-5" />
            </div>
            <div>
              <div className="text-sm font-bold tracking-tight">PKBM ONLINE CBT</div>
              <div className="text-xs text-muted-foreground">Portal Peserta Ujian</div>
            </div>
          </div>

          <div className="flex items-center gap-4">
            <div className="text-right text-xs">
              <div className="font-semibold text-foreground">{user?.full_name}</div>
              <div className="text-muted-foreground">
                NISN: {user?.identifier} · Paket {user?.program}
                {user?.rombel ? ` (${user.rombel})` : ""}
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={() => void logout()}>
              <LogOut className="h-3.5 w-3.5" />
              Keluar
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-6 py-8">
        <div className="mb-6 flex items-center justify-between">
          <div>
            <h1 className="text-xl font-bold tracking-tight">Daftar Ujian Paket {user?.program}</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              Pilih jadwal ujian yang tersedia. Pastikan koneksi stabil sebelum menekan tombol Mulai Ujian.
            </p>
          </div>
          <Button variant="outline" size="sm" onClick={() => void loadExams()}>
            Muat Ulang
          </Button>
        </div>

        {errorMsg && (
          <div className="mb-5 rounded-md border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive">
            {errorMsg}
          </div>
        )}

        {loading ? (
          <div className="rounded-lg border bg-card p-10 text-center text-sm text-muted-foreground">
            Memuat daftar ujian...
          </div>
        ) : exams.length === 0 ? (
          <div className="rounded-lg border bg-card p-10 text-center text-sm text-muted-foreground">
            Belum ada jadwal ujian yang dipublikasikan untuk Paket {user?.program}.
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {exams.map((exam) => {
              const winState = getWindowState(exam);
              const isDone =
                exam.attempt_status === "graded" ||
                exam.attempt_status === "submitted" ||
                exam.attempt_status === "expired";
              const isResume = exam.attempt_status === "in_progress";

              return (
                <Card key={exam.exam_id} className="flex flex-col justify-between">
                  <CardHeader className="pb-3">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex items-center gap-2">
                          <Badge variant="muted">{exam.code}</Badge>
                          <span className="text-xs font-medium text-muted-foreground">{exam.subject}</span>
                        </div>
                        <CardTitle className="mt-2 text-lg">{exam.title}</CardTitle>
                      </div>
                      {isDone ? (
                        <Badge variant="secondary">Selesai</Badge>
                      ) : isResume ? (
                        <Badge variant="default">Sedang Dikerjakan</Badge>
                      ) : winState === "open" ? (
                        <Badge variant="default">Tersedia</Badge>
                      ) : winState === "upcoming" ? (
                        <Badge variant="outline">Belum Dibuka</Badge>
                      ) : (
                        <Badge variant="muted">Berakhir</Badge>
                      )}
                    </div>
                  </CardHeader>

                  <CardContent className="space-y-4">
                    <div className="grid grid-cols-2 gap-2 text-xs text-muted-foreground">
                      <div className="flex items-center gap-1.5">
                        <Clock className="h-3.5 w-3.5" />
                        <span>Durasi {exam.duration_minutes} menit</span>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <Calendar className="h-3.5 w-3.5" />
                        <span>Tutup: {new Date(exam.close_at).toLocaleString("id-ID")}</span>
                      </div>
                    </div>

                    {(exam.requires_token || exam.requires_exam_browser) && (
                      <div className="flex flex-wrap gap-2">
                        {exam.requires_token && (
                          <Badge variant="outline" className="gap-1 font-normal">
                            <KeyRound className="h-3 w-3" /> Token Ujian
                          </Badge>
                        )}
                        {exam.requires_exam_browser && (
                          <Badge variant="outline" className="gap-1 font-normal">
                            <ShieldAlert className="h-3 w-3" /> Wajib Exam Browser
                          </Badge>
                        )}
                      </div>
                    )}

                    {isDone ? (
                      <div className="rounded-md border bg-muted/50 px-3.5 py-2.5 text-xs">
                        {exam.results_published && exam.score_total !== null ? (
                          <div className="flex items-center justify-between">
                            <span className="font-medium text-muted-foreground">Nilai Akhir Anda</span>
                            <span className="text-base font-bold text-foreground">
                              {exam.score_total.toFixed(1)} / {exam.max_score.toFixed(1)}
                            </span>
                          </div>
                        ) : (
                          <div className="flex items-center gap-2 text-muted-foreground">
                            <Lock className="h-3.5 w-3.5" />
                            <span>Jawaban tersimpan. Nilai menunggu publikasi oleh admin.</span>
                          </div>
                        )}
                      </div>
                    ) : (
                      <div className="pt-1">
                        <Button
                          className="w-full"
                          disabled={winState !== "open" || startingId === exam.exam_id}
                          onClick={() => handleActionClick(exam)}
                        >
                          <Play className="h-4 w-4" />
                          {startingId === exam.exam_id
                            ? "Membuka Ujian..."
                            : isResume
                              ? "Lanjutkan Ujian"
                              : winState === "upcoming"
                                ? `Dibuka ${new Date(exam.open_at).toLocaleString("id-ID")}`
                                : winState === "closed"
                                  ? "Jadwal Telah Berakhir"
                                  : "Mulai Ujian"}
                        </Button>
                      </div>
                    )}
                  </CardContent>
                </Card>
              );
            })}
          </div>
        )}
      </main>

      <Modal
        open={!!tokenModalExam}
        onClose={() => setTokenModalExam(null)}
        title="Masukkan Token Ujian"
        description={tokenModalExam ? `${tokenModalExam.title} (${tokenModalExam.code})` : undefined}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (tokenModalExam) void startExam(tokenModalExam, tokenInput);
          }}
          className="space-y-4"
        >
          {startError && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {startError}
            </div>
          )}
          <div className="space-y-1.5">
            <Label htmlFor="exam-token">Token Ujian dari Pengawas</Label>
            <Input
              id="exam-token"
              value={tokenInput}
              onChange={(e) => setTokenInput(e.target.value)}
              placeholder="Contoh: PKBMC26"
              autoFocus
            />
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setTokenModalExam(null)}>
              Batal
            </Button>
            <Button type="submit" disabled={!tokenInput.trim() || startingId !== null}>
              {startingId ? "Memverifikasi..." : "Masuk & Mulai"}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
