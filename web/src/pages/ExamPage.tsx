import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigate, useParams } from "react-router-dom";
import {
  AlertTriangle,
  Check,
  ChevronLeft,
  ChevronRight,
  Clock,
  CloudOff,
  GraduationCap,
  Loader2,
  Lock,
  Wifi,
  WifiOff,
} from "lucide-react";
import { useAuth } from "@/lib/auth";
import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";

interface ExamOption {
  key: string;
  text: string;
}

interface ExamQuestion {
  question_id: string;
  order_no: number;
  prompt: string;
  media_url: string | null;
  points: number;
  options: ExamOption[];
}

interface SavedAnswer {
  question_id: string;
  selected_option: string | null;
  is_flagged: boolean;
}

interface AttemptPayload {
  attempt_id: string;
  exam_title: string;
  status: "in_progress" | "submitted" | "graded" | "expired";
  server_now: string;
  expires_at: string;
  submitted_at?: string | null;
  remaining_sec: number;
  results_published?: boolean;
  score_total?: number | null;
  max_score?: number;
  questions?: ExamQuestion[];
  saved_answers?: SavedAnswer[];
}

interface LocalAnswerState {
  selected_option: string | null;
  is_flagged: boolean;
  client_updated_at: string;
}

interface PendingMutation {
  question_id: string;
  selected_option: string | null;
  is_flagged: boolean;
  client_updated_at: string;
}

type FontScale = "sm" | "base" | "lg";

const OPTION_LABELS = ["A", "B", "C", "D", "E"];

export default function ExamPage() {
  const { attemptId } = useParams<{ attemptId: string }>();
  const location = useLocation();
  const navigate = useNavigate();
  const { user } = useAuth();

  const initialState = (location.state as { initialAttempt?: AttemptPayload } | null)?.initialAttempt;

  const [loading, setLoading] = useState(!initialState);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [examTitle, setExamTitle] = useState(initialState?.exam_title ?? "Ujian CBT");
  const [attemptStatus, setAttemptStatus] = useState<AttemptPayload["status"]>(
    initialState?.status ?? "in_progress"
  );
  const [questions, setQuestions] = useState<ExamQuestion[]>(initialState?.questions ?? []);
  const [answers, setAnswers] = useState<Record<string, LocalAnswerState>>({});
  const [currentIdx, setCurrentIdx] = useState(0);
  const [fontScale, setFontScale] = useState<FontScale>("base");

  const [remainingSec, setRemainingSec] = useState<number>(initialState?.remaining_sec ?? 0);
  const [isOnline, setIsOnline] = useState<boolean>(navigator.onLine);
  const [saveState, setSaveState] = useState<"saved" | "saving" | "queued">("saved");
  const [focusWarning, setFocusWarning] = useState<{ count: number; visible: boolean }>({
    count: 0,
    visible: false,
  });

  const [submitModalOpen, setSubmitModalOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [completedResult, setCompletedResult] = useState<{
    status: string;
    results_published: boolean;
    score_total: number | null;
    max_score: number;
  } | null>(null);

  const answersStorageKey = `pkbm_cbt_answers_${attemptId}`;
  const queueStorageKey = `pkbm_cbt_queue_${attemptId}`;

  const debounceTimerRef = useRef<number | null>(null);
  const flushingRef = useRef(false);
  const autoSubmittedRef = useRef(false);
  const lastBlurEventAtRef = useRef(0);

  const readQueue = useCallback((): Record<string, PendingMutation> => {
    try {
      const raw = localStorage.getItem(queueStorageKey);
      return raw ? (JSON.parse(raw) as Record<string, PendingMutation>) : {};
    } catch {
      return {};
    }
  }, [queueStorageKey]);

  const writeQueue = useCallback(
    (q: Record<string, PendingMutation>) => {
      try {
        localStorage.setItem(queueStorageKey, JSON.stringify(q));
      } catch {
        // ignore storage quota errors
      }
    },
    [queueStorageKey]
  );

  const hydrateAttempt = useCallback(
    (data: AttemptPayload) => {
      setExamTitle(data.exam_title);
      setAttemptStatus(data.status);
      setRemainingSec(data.remaining_sec ?? 0);

      if (data.status !== "in_progress") {
        setCompletedResult({
          status: data.status,
          results_published: !!data.results_published,
          score_total: data.score_total ?? null,
          max_score: data.max_score ?? 0,
        });
        return;
      }

      setQuestions(data.questions ?? []);

      // Merge server saved answers with any pending offline queue in localStorage
      const merged: Record<string, LocalAnswerState> = {};
      for (const sa of data.saved_answers ?? []) {
        merged[sa.question_id] = {
          selected_option: sa.selected_option,
          is_flagged: sa.is_flagged,
          client_updated_at: data.server_now,
        };
      }
      try {
        const localRaw = localStorage.getItem(answersStorageKey);
        if (localRaw) {
          const localMap = JSON.parse(localRaw) as Record<string, LocalAnswerState>;
          const pendingQ = readQueue();
          for (const [qid, pending] of Object.entries(pendingQ)) {
            merged[qid] = {
              selected_option: pending.selected_option,
              is_flagged: pending.is_flagged,
              client_updated_at: pending.client_updated_at,
            };
          }
          // Preserve local flagged/selection if queue had entries
          for (const [qid, lval] of Object.entries(localMap)) {
            if (!merged[qid]) {
              merged[qid] = lval;
            }
          }
        }
      } catch {
        // ignore parse errors
      }

      setAnswers(merged);
      if (Object.keys(readQueue()).length > 0) {
        setSaveState("queued");
      }
    },
    [answersStorageKey, readQueue]
  );

  // Initial load from server if not passed via router state, or always sync on mount
  useEffect(() => {
    if (!attemptId) return;
    if (initialState) {
      hydrateAttempt(initialState);
      setLoading(false);
      return;
    }

    let cancelled = false;
    (async () => {
      setLoading(true);
      try {
        const data = await apiFetch<AttemptPayload>(`/api/v1/attempts/${attemptId}`);
        if (!cancelled) {
          hydrateAttempt(data);
        }
      } catch (err) {
        if (!cancelled) {
          setLoadError(err instanceof ApiError ? err.message : "Gagal memuat sesi ujian");
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [attemptId, hydrateAttempt, initialState]);

  const flushQueue = useCallback(async () => {
    if (!attemptId || !navigator.onLine || flushingRef.current || attemptStatus !== "in_progress") {
      return;
    }
    const queue = readQueue();
    const entries = Object.values(queue);
    if (entries.length === 0) {
      setSaveState("saved");
      return;
    }

    flushingRef.current = true;
    setSaveState("saving");
    try {
      for (const mut of entries) {
        const res = await apiFetch<{ saved: boolean; server_remaining_sec: number }>(
          `/api/v1/attempts/${attemptId}/answers`,
          {
            method: "PATCH",
            body: JSON.stringify(mut),
          }
        );
        setRemainingSec(res.server_remaining_sec);
        const latestQueue = readQueue();
        if (latestQueue[mut.question_id]?.client_updated_at === mut.client_updated_at) {
          delete latestQueue[mut.question_id];
          writeQueue(latestQueue);
        }
      }
      const remaining = Object.keys(readQueue()).length;
      setSaveState(remaining > 0 ? "queued" : "saved");
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        // Attempt already locked/expired on server; refresh state
        try {
          const latest = await apiFetch<AttemptPayload>(`/api/v1/attempts/${attemptId}`);
          hydrateAttempt(latest);
        } catch {
          // ignore
        }
      } else {
        setSaveState("queued");
      }
    } finally {
      flushingRef.current = false;
    }
  }, [attemptId, attemptStatus, hydrateAttempt, readQueue, writeQueue]);

  // Flush queued mutations when coming online or on mount
  useEffect(() => {
    if (isOnline && attemptStatus === "in_progress") {
      void flushQueue();
    }
  }, [attemptStatus, flushQueue, isOnline]);

  // Online / Offline listeners
  useEffect(() => {
    function handleOnline() {
      setIsOnline(true);
      void flushQueue();
      if (attemptId && attemptStatus === "in_progress") {
        void apiFetch(`/api/v1/attempts/${attemptId}/events`, {
          method: "POST",
          body: JSON.stringify({ event_type: "network_online" }),
        }).catch(() => {});
      }
    }
    function handleOffline() {
      setIsOnline(false);
      setSaveState("queued");
    }
    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
    };
  }, [attemptId, attemptStatus, flushQueue]);

  // Periodic heartbeat (every 30s)
  useEffect(() => {
    if (!attemptId || attemptStatus !== "in_progress") return;
    const timer = window.setInterval(() => {
      if (!navigator.onLine) return;
      void apiFetch(`/api/v1/attempts/${attemptId}/events`, {
        method: "POST",
        body: JSON.stringify({ event_type: "heartbeat" }),
      }).catch(() => {});
    }, 30000);
    return () => window.clearInterval(timer);
  }, [attemptId, attemptStatus]);

  // Focus / blur / minimize telemetry (log-only + warning banner, no auto-submit)
  useEffect(() => {
    if (!attemptId || attemptStatus !== "in_progress") return;

    const sendViolation = (eventType: "window_blur" | "window_minimize") => {
      const now = Date.now();
      if (now - lastBlurEventAtRef.current < 3000) return;
      lastBlurEventAtRef.current = now;
      if (!navigator.onLine) return;

      void apiFetch<{ recorded: boolean; violation_count: number; warning: boolean }>(
        `/api/v1/attempts/${attemptId}/events`,
        {
          method: "POST",
          body: JSON.stringify({
            event_type: eventType,
            metadata: { reason: eventType === "window_minimize" ? "tab_hidden" : "focus_lost" },
          }),
        }
      )
        .then((res) => {
          if (res.warning) {
            setFocusWarning({ count: res.violation_count, visible: true });
          }
        })
        .catch(() => {});
    };

    const onBlur = () => sendViolation("window_blur");
    const onVisibility = () => {
      if (document.visibilityState === "hidden") {
        sendViolation("window_minimize");
      }
    };

    window.addEventListener("blur", onBlur);
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.removeEventListener("blur", onBlur);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [attemptId, attemptStatus]);

  const handleSubmitExam = useCallback(
    async (isAuto = false) => {
      if (!attemptId || submitting) return;
      setSubmitting(true);
      try {
        await flushQueue();
        const res = await apiFetch<{
          attempt_id: string;
          status: string;
          results_published: boolean;
          score_total: number | null;
          max_score: number;
        }>(`/api/v1/attempts/${attemptId}/submit`, {
          method: "POST",
        });
        try {
          localStorage.removeItem(answersStorageKey);
          localStorage.removeItem(queueStorageKey);
        } catch {
          // ignore
        }
        setAttemptStatus("graded");
        setSubmitModalOpen(false);
        setCompletedResult(res);
      } catch (err) {
        if (!isAuto) {
          setLoadError(err instanceof ApiError ? err.message : "Gagal mengirimkan ujian");
        }
      } finally {
        setSubmitting(false);
      }
    },
    [answersStorageKey, attemptId, flushQueue, queueStorageKey, submitting]
  );

  // Server-authoritative countdown tick
  useEffect(() => {
    if (attemptStatus !== "in_progress") return;
    const interval = window.setInterval(() => {
      setRemainingSec((prev) => {
        if (prev <= 1) {
          if (!autoSubmittedRef.current) {
            autoSubmittedRef.current = true;
            void handleSubmitExam(true);
          }
          return 0;
        }
        return prev - 1;
      });
    }, 1000);
    return () => window.clearInterval(interval);
  }, [attemptStatus, handleSubmitExam]);

  const updateAnswer = useCallback(
    (questionId: string, patch: { selected_option?: string | null; is_flagged?: boolean }) => {
      if (attemptStatus !== "in_progress") return;

      const nowISO = new Date().toISOString();
      setAnswers((prev) => {
        const cur = prev[questionId] ?? {
          selected_option: null,
          is_flagged: false,
          client_updated_at: nowISO,
        };
        const nextVal: LocalAnswerState = {
          selected_option: patch.selected_option !== undefined ? patch.selected_option : cur.selected_option,
          is_flagged: patch.is_flagged !== undefined ? patch.is_flagged : cur.is_flagged,
          client_updated_at: nowISO,
        };
        const nextMap = { ...prev, [questionId]: nextVal };

        try {
          localStorage.setItem(answersStorageKey, JSON.stringify(nextMap));
        } catch {
          // ignore
        }

        const q = readQueue();
        q[questionId] = {
          question_id: questionId,
          selected_option: nextVal.selected_option,
          is_flagged: nextVal.is_flagged,
          client_updated_at: nowISO,
        };
        writeQueue(q);
        return nextMap;
      });

      setSaveState(navigator.onLine ? "saving" : "queued");
      if (debounceTimerRef.current) {
        window.clearTimeout(debounceTimerRef.current);
      }
      debounceTimerRef.current = window.setTimeout(() => {
        void flushQueue();
      }, 1100);
    },
    [answersStorageKey, attemptStatus, flushQueue, readQueue, writeQueue]
  );

  const summary = useMemo(() => {
    let answered = 0;
    let flagged = 0;
    let unanswered = 0;
    for (const q of questions) {
      const a = answers[q.question_id];
      if (a?.is_flagged) flagged++;
      if (a?.selected_option) answered++;
      else unanswered++;
    }
    return { answered, flagged, unanswered };
  }, [answers, questions]);

  const currentQuestion = questions[currentIdx];

  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="h-4 w-4 animate-spin" />
          Memuat lembar ujian...
        </div>
      </div>
    );
  }

  if (loadError && !completedResult) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-6">
        <div className="max-w-md w-full rounded-lg border bg-card p-6 text-center space-y-4">
          <AlertTriangle className="mx-auto h-8 w-8 text-destructive" />
          <h2 className="text-base font-semibold">Tidak Dapat Membuka Ujian</h2>
          <p className="text-sm text-muted-foreground">{loadError}</p>
          <Button onClick={() => navigate("/student")}>Kembali ke Portal Peserta</Button>
        </div>
      </div>
    );
  }

  if (completedResult) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-6">
        <div className="max-w-md w-full rounded-lg border bg-card p-8 text-center shadow-sm space-y-5">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-foreground text-background">
            <Check className="h-6 w-6" />
          </div>
          <div>
            <h1 className="text-xl font-bold">Ujian Telah Diselesaikan</h1>
            <p className="mt-1 text-sm text-muted-foreground">{examTitle}</p>
          </div>

          {completedResult.results_published && completedResult.score_total !== null ? (
            <div className="rounded-lg border bg-muted/50 p-4">
              <div className="text-xs uppercase tracking-wider text-muted-foreground">Nilai Akhir</div>
              <div className="mt-1 text-3xl font-bold">
                {completedResult.score_total.toFixed(1)}
                <span className="text-base font-normal text-muted-foreground">
                  {" "}
                  / {completedResult.max_score.toFixed(1)}
                </span>
              </div>
            </div>
          ) : (
            <div className="rounded-lg border bg-muted/50 p-4 text-xs text-muted-foreground flex items-center justify-center gap-2">
              <Lock className="h-4 w-4 shrink-0" />
              <span>Jawaban Anda telah terkunci. Nilai akan ditampilkan setelah dipublikasikan admin.</span>
            </div>
          )}

          <Button className="w-full" onClick={() => navigate("/student", { replace: true })}>
            Kembali ke Daftar Ujian
          </Button>
        </div>
      </div>
    );
  }

  const promptFontClass =
    fontScale === "sm" ? "text-sm leading-relaxed" : fontScale === "lg" ? "text-lg leading-relaxed" : "text-base leading-relaxed";

  return (
    <div className="min-h-screen flex flex-col bg-background select-none">
      {/* Top Bar */}
      <header className="sticky top-0 z-20 border-b bg-card px-6 py-3">
        <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-foreground text-background">
              <GraduationCap className="h-4 w-4" />
            </div>
            <div className="flex items-center gap-2 text-sm">
              <span className="font-bold tracking-tight">PKBM ONLINE CBT</span>
              <span className="text-muted-foreground">|</span>
              <span className="font-medium text-foreground">{examTitle}</span>
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            <Badge variant={isOnline ? "outline" : "destructive"} className="gap-1.5 py-1">
              {isOnline ? <Wifi className="h-3.5 w-3.5" /> : <WifiOff className="h-3.5 w-3.5" />}
              {isOnline ? "Terkoneksi" : "Offline"}
            </Badge>

            <Badge variant="outline" className="gap-1.5 py-1">
              {saveState === "saving" ? (
                <>
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  Menyimpan...
                </>
              ) : saveState === "queued" ? (
                <>
                  <CloudOff className="h-3.5 w-3.5" />
                  Menunggu Sinkron
                </>
              ) : (
                <>
                  <Check className="h-3.5 w-3.5" />
                  Tersimpan
                </>
              )}
            </Badge>

            <div className="flex items-center gap-1.5 rounded-md border bg-muted/50 px-3 py-1 font-mono text-sm font-semibold">
              <Clock className="h-3.5 w-3.5 text-muted-foreground" />
              {formatDuration(remainingSec)}
            </div>
          </div>

          <div className="text-xs text-muted-foreground">
            Peserta: <span className="font-semibold text-foreground">{user?.full_name}</span>
            <span className="mx-2">|</span>
            NISN: <span className="font-semibold text-foreground">{user?.identifier}</span>
          </div>
        </div>
      </header>

      {/* Focus Warning Banner */}
      {focusWarning.visible && (
        <div className="border-b border-destructive/30 bg-destructive/10 px-6 py-2.5">
          <div className="mx-auto flex max-w-[1440px] items-center justify-between gap-4 text-xs text-destructive">
            <div className="flex items-center gap-2 font-medium">
              <AlertTriangle className="h-4 w-4 shrink-0" />
              <span>
                Peringatan Fokus: Anda terdeteksi berpindah jendela atau me-minimize layar ujian (Tercatat{" "}
                {focusWarning.count}x). Tetap fokus pada lembar ujian.
              </span>
            </div>
            <button
              type="button"
              onClick={() => setFocusWarning((p) => ({ ...p, visible: false }))}
              className="underline hover:no-underline"
            >
              Tutup
            </button>
          </div>
        </div>
      )}

      {/* Split-Screen Content */}
      <main className="mx-auto grid w-full max-w-[1440px] flex-1 grid-cols-1 gap-6 p-6 lg:grid-cols-[1fr_340px]">
        {/* Left Panel: Question */}
        <section className="flex flex-col justify-between rounded-lg border bg-card p-6 shadow-sm">
          {currentQuestion ? (
            <div>
              <div className="flex items-center justify-between border-b pb-4">
                <h2 className="text-base font-semibold">
                  Soal Nomor {currentIdx + 1} dari {questions.length}
                </h2>
                <div className="flex items-center gap-1 rounded-md border p-0.5">
                  {(["sm", "base", "lg"] as FontScale[]).map((sc, idx) => {
                    const label = idx === 0 ? "A-" : idx === 1 ? "A" : "A+";
                    return (
                      <button
                        key={sc}
                        type="button"
                        onClick={() => setFontScale(sc)}
                        className={`rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                          fontScale === sc
                            ? "bg-foreground text-background"
                            : "text-muted-foreground hover:bg-muted"
                        }`}
                      >
                        {label}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className={`mt-5 whitespace-pre-wrap text-foreground ${promptFontClass}`}>
                {currentQuestion.prompt}
              </div>

              {currentQuestion.media_url && (
                <div className="mt-4">
                  <img
                    src={currentQuestion.media_url}
                    alt={`Gambar soal ${currentIdx + 1}`}
                    className="max-h-80 rounded-md border object-contain"
                  />
                </div>
              )}

              <div className="mt-6 space-y-3">
                {currentQuestion.options.map((opt, idx) => {
                  const selected = answers[currentQuestion.question_id]?.selected_option === opt.key;
                  const displayLabel = OPTION_LABELS[idx] ?? opt.key;
                  return (
                    <button
                      key={opt.key}
                      type="button"
                      onClick={() =>
                        updateAnswer(currentQuestion.question_id, {
                          selected_option: selected ? null : opt.key,
                        })
                      }
                      className={`flex w-full items-center gap-3.5 rounded-lg border px-4 py-3.5 text-left transition-all ${promptFontClass} ${
                        selected
                          ? "border-2 border-foreground bg-muted/60 font-medium"
                          : "border-border bg-card hover:bg-muted/30"
                      }`}
                    >
                      <span
                        className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-full border ${
                          selected ? "border-foreground" : "border-muted-foreground/50"
                        }`}
                      >
                        {selected && <span className="h-2.5 w-2.5 rounded-full bg-foreground" />}
                      </span>
                      <span>
                        <span className="mr-2 font-semibold">{displayLabel}.</span>
                        {opt.text}
                      </span>
                    </button>
                  );
                })}
              </div>

              <label className="mt-6 inline-flex cursor-pointer items-center gap-2 text-sm text-foreground">
                <input
                  type="checkbox"
                  checked={!!answers[currentQuestion.question_id]?.is_flagged}
                  onChange={(e) =>
                    updateAnswer(currentQuestion.question_id, { is_flagged: e.target.checked })
                  }
                  className="h-4 w-4 rounded border-input accent-foreground"
                />
                <span>Ragu-ragu</span>
              </label>
            </div>
          ) : (
            <div className="py-12 text-center text-sm text-muted-foreground">Tidak ada soal pada ujian ini.</div>
          )}

          <div className="mt-8 flex items-center justify-between border-t pt-4">
            <Button
              variant="outline"
              disabled={currentIdx <= 0}
              onClick={() => setCurrentIdx((i) => Math.max(0, i - 1))}
            >
              <ChevronLeft className="h-4 w-4" />
              Sebelumnya
            </Button>

            {currentIdx < questions.length - 1 ? (
              <Button
                variant="outline"
                onClick={() => setCurrentIdx((i) => Math.min(questions.length - 1, i + 1))}
              >
                Selanjutnya
                <ChevronRight className="h-4 w-4" />
              </Button>
            ) : (
              <Button onClick={() => setSubmitModalOpen(true)}>Selesaikan Ujian</Button>
            )}
          </div>
        </section>

        {/* Right Panel: Navigation Grid */}
        <aside className="flex flex-col justify-between rounded-lg border bg-card p-5 shadow-sm">
          <div>
            <h3 className="text-sm font-bold tracking-wide">NAVIGASI SOAL</h3>

            <div className="mt-3 flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
              <div className="flex items-center gap-1.5">
                <span className="h-3.5 w-3.5 rounded border border-zinc-400 bg-zinc-200" />
                <span>Terjawab</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="h-3.5 w-3.5 rounded border border-border bg-card" />
                <span>Belum</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="h-3.5 w-3.5 rounded border border-dashed border-foreground bg-zinc-100" />
                <span>Ragu-ragu</span>
              </div>
            </div>

            <div className="mt-4 grid grid-cols-5 gap-2">
              {questions.map((q, idx) => {
                const ans = answers[q.question_id];
                const isActive = idx === currentIdx;
                const isAnswered = !!ans?.selected_option;
                const isFlagged = !!ans?.is_flagged;

                let stateClass = "border-border bg-card text-foreground hover:bg-muted/40";
                if (isFlagged) {
                  stateClass = "border-dashed border-foreground bg-zinc-100 text-foreground";
                } else if (isAnswered) {
                  stateClass = "border-zinc-400 bg-zinc-200/80 text-foreground";
                }

                return (
                  <button
                    key={q.question_id}
                    type="button"
                    onClick={() => setCurrentIdx(idx)}
                    className={`relative flex h-10 items-center justify-center rounded-md border text-sm font-medium transition-all ${stateClass} ${
                      isActive ? "ring-2 ring-foreground ring-offset-1 font-bold" : ""
                    }`}
                  >
                    {idx + 1}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="mt-6 border-t pt-4">
            <Button
              variant="outline"
              className="w-full border-foreground/40 font-semibold hover:bg-foreground hover:text-background"
              onClick={() => setSubmitModalOpen(true)}
            >
              <AlertTriangle className="h-4 w-4" />
              Selesaikan Ujian
            </Button>
          </div>
        </aside>
      </main>

      {/* Submit Confirmation Modal */}
      <Modal
        open={submitModalOpen}
        onClose={() => !submitting && setSubmitModalOpen(false)}
        title="Konfirmasi Selesaikan Ujian"
        description="Setelah dikirim, jawaban tidak dapat diubah kembali."
      >
        <div className="space-y-4">
          <div className="grid grid-cols-3 gap-3 text-center">
            <div className="rounded-md border bg-muted/40 p-3">
              <div className="text-lg font-bold">{summary.answered}</div>
              <div className="text-xs text-muted-foreground">Terjawab</div>
            </div>
            <div className="rounded-md border bg-muted/40 p-3">
              <div className="text-lg font-bold">{summary.flagged}</div>
              <div className="text-xs text-muted-foreground">Ragu-ragu</div>
            </div>
            <div className="rounded-md border bg-muted/40 p-3">
              <div className="text-lg font-bold">{summary.unanswered}</div>
              <div className="text-xs text-muted-foreground">Kosong</div>
            </div>
          </div>

          {summary.unanswered > 0 && (
            <div className="rounded-md border border-border bg-muted/60 px-3 py-2 text-xs text-muted-foreground">
              Masih ada {summary.unanswered} soal yang belum terjawab. Anda yakin ingin mengakhiri ujian sekarang?
            </div>
          )}

          <div className="flex justify-end gap-2">
            <Button variant="outline" disabled={submitting} onClick={() => setSubmitModalOpen(false)}>
              Lanjut Mengerjakan
            </Button>
            <Button disabled={submitting} onClick={() => void handleSubmitExam(false)}>
              {submitting ? "Mengirim..." : "Ya, Selesaikan & Kirim"}
            </Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}

function formatDuration(totalSec: number): string {
  const s = Math.max(0, Math.floor(totalSec));
  const hrs = Math.floor(s / 3600);
  const mins = Math.floor((s % 3600) / 60);
  const secs = s % 60;
  return [hrs, mins, secs].map((v) => String(v).padStart(2, "0")).join(":");
}
