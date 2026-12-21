import { useCallback, useEffect, useState, type FormEvent } from "react";
import { CheckCircle2, Download, Eye, ListChecks, Lock, Plus, Search, Send } from "lucide-react";
import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";
import type { QuestionItem } from "./QuestionsTab";

export interface ExamItem {
  id: string;
  code: string;
  title: string;
  program: "A" | "B" | "C";
  subject: string;
  duration_minutes: number;
  open_at: string;
  close_at: string;
  has_token: boolean;
  shuffle_questions: boolean;
  shuffle_options: boolean;
  requires_exam_browser: boolean;
  show_result_immediately: boolean;
  results_published_at: string | null;
  status: "draft" | "published" | "closed";
  question_count: number;
  attempt_count: number;
}

interface AttemptMonitoringItem {
  attempt_id: string;
  identifier: string;
  student_name: string;
  rombel: string | null;
  status: string;
  started_at: string;
  submitted_at: string | null;
  violation_count: number;
  score_total: number | null;
  max_score: number;
}

interface ExamEventItem {
  id: number;
  event_type: string;
  metadata: unknown;
  created_at: string;
}

interface ExamsTabProps {
  isAdmin: boolean;
  onRefreshSummary?: () => void;
}

export default function ExamsTab({ isAdmin, onRefreshSummary }: ExamsTabProps) {
  const [items, setItems] = useState<ExamItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [programFilter, setProgramFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [search, setSearch] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // Create Exam Modal
  const [createOpen, setCreateOpen] = useState(false);
  const [code, setCode] = useState("");
  const [title, setTitle] = useState("");
  const [program, setProgram] = useState<"A" | "B" | "C">("C");
  const [subject, setSubject] = useState("");
  const [duration, setDuration] = useState("90");
  const [openAt, setOpenAt] = useState(() => toLocalInputValue(new Date()));
  const [closeAt, setCloseAt] = useState(() => toLocalInputValue(new Date(Date.now() + 3 * 3600 * 1000)));
  const [token, setToken] = useState("");
  const [shuffleQ, setShuffleQ] = useState(true);
  const [shuffleO, setShuffleO] = useState(true);
  const [reqBrowser, setReqBrowser] = useState(false);
  const [showImm, setShowImm] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  // Attach Questions Modal
  const [attachExam, setAttachExam] = useState<ExamItem | null>(null);
  const [bankQuestions, setBankQuestions] = useState<QuestionItem[]>([]);
  const [selectedQIDs, setSelectedQIDs] = useState<string[]>([]);
  const [attaching, setAttaching] = useState(false);

  // Monitoring & Events Modal
  const [monitorExam, setMonitorExam] = useState<ExamItem | null>(null);
  const [attempts, setAttempts] = useState<AttemptMonitoringItem[]>([]);
  const [selectedAttemptEvents, setSelectedAttemptEvents] = useState<{
    studentName: string;
    events: ExamEventItem[];
  } | null>(null);

  const loadExams = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const qs = new URLSearchParams({ limit: "100" });
      if (programFilter) qs.set("program", programFilter);
      if (statusFilter) qs.set("status", statusFilter);
      if (search.trim()) qs.set("search", search.trim());
      const res = await apiFetch<{ items: ExamItem[] }>(`/api/v1/exams?${qs.toString()}`);
      setItems(res.items);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat jadwal ujian");
    } finally {
      setLoading(false);
    }
  }, [programFilter, search, statusFilter]);

  useEffect(() => {
    void loadExams();
  }, [loadExams]);

  async function handleCreateExam(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    if (!title.trim() || !subject.trim()) {
      setFormError("Judul ujian dan mata pelajaran wajib diisi.");
      return;
    }
    setSaving(true);
    try {
      await apiFetch("/api/v1/exams", {
        method: "POST",
        body: JSON.stringify({
          code: code.trim(),
          title: title.trim(),
          program,
          subject: subject.trim(),
          duration_minutes: Number(duration),
          open_at: new Date(openAt).toISOString(),
          close_at: new Date(closeAt).toISOString(),
          token: token.trim() || null,
          shuffle_questions: shuffleQ,
          shuffle_options: shuffleO,
          requires_exam_browser: reqBrowser,
          show_result_immediately: showImm,
        }),
      });
      setCreateOpen(false);
      setCode("");
      setTitle("");
      setSubject("");
      setToken("");
      await loadExams();
      onRefreshSummary?.();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Gagal membuat ujian");
    } finally {
      setSaving(false);
    }
  }

  async function openAttachModal(exam: ExamItem) {
    setAttachExam(exam);
    setErrorMsg(null);
    try {
      const [bankRes, detailRes] = await Promise.all([
        apiFetch<{ items: QuestionItem[] }>(`/api/v1/questions?program=${exam.program}&limit=100`),
        apiFetch<{ questions: Array<{ question_id: string }> }>(`/api/v1/exams/${exam.id}`),
      ]);
      setBankQuestions(bankRes.items);
      setSelectedQIDs(detailRes.questions.map((q) => q.question_id));
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat soal ujian");
    }
  }

  async function saveAttachedQuestions() {
    if (!attachExam) return;
    if (selectedQIDs.length === 0) {
      setErrorMsg("Pilih minimal 1 soal sebelum menyimpan.");
      return;
    }
    setAttaching(true);
    try {
      await apiFetch(`/api/v1/exams/${attachExam.id}/questions`, {
        method: "PUT",
        body: JSON.stringify({
          items: selectedQIDs.map((id, idx) => ({
            question_id: id,
            order_no: idx + 1,
          })),
        }),
      });
      setAttachExam(null);
      await loadExams();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal menyimpan soal ujian");
    } finally {
      setAttaching(false);
    }
  }

  async function handlePublishExam(id: string) {
    try {
      await apiFetch(`/api/v1/exams/${id}/publish`, { method: "POST" });
      await loadExams();
      onRefreshSummary?.();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal mempublikasikan ujian");
    }
  }

  async function handleCloseExam(id: string) {
    try {
      await apiFetch(`/api/v1/exams/${id}/close`, { method: "POST" });
      await loadExams();
      onRefreshSummary?.();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal menutup ujian");
    }
  }

  async function handlePublishResults(id: string) {
    try {
      await apiFetch(`/api/v1/exams/${id}/publish-results`, { method: "POST" });
      await loadExams();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal mempublikasikan hasil");
    }
  }

  async function openMonitoring(exam: ExamItem) {
    setMonitorExam(exam);
    setSelectedAttemptEvents(null);
    try {
      const res = await apiFetch<{ items: AttemptMonitoringItem[] }>(`/api/v1/exams/${exam.id}/attempts?limit=100`);
      setAttempts(res.items);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat monitoring peserta");
    }
  }

  async function inspectEvents(examId: string, att: AttemptMonitoringItem) {
    try {
      const res = await apiFetch<{ items: ExamEventItem[] }>(
        `/api/v1/exams/${examId}/attempts/${att.attempt_id}/events`
      );
      setSelectedAttemptEvents({ studentName: att.student_name, events: res.items });
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat log event");
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-60">
            <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari kode atau nama ujian..."
              className="pl-8"
            />
          </div>
          <select
            value={programFilter}
            onChange={(e) => setProgramFilter(e.target.value)}
            className="h-9 rounded-md border border-input bg-card px-3 text-sm"
          >
            <option value="">Jenjang: Semua Paket</option>
            <option value="A">Paket A</option>
            <option value="B">Paket B</option>
            <option value="C">Paket C</option>
          </select>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="h-9 rounded-md border border-input bg-card px-3 text-sm"
          >
            <option value="">Status: Semua</option>
            <option value="draft">Draft</option>
            <option value="published">Published</option>
            <option value="closed">Closed</option>
          </select>
        </div>

        <Button onClick={() => setCreateOpen(true)}>
          <Plus className="h-4 w-4" />
          Buat Ujian Baru
        </Button>
      </div>

      {errorMsg && (
        <div className="rounded-md border border-destructive/40 bg-destructive/10 px-4 py-2.5 text-sm text-destructive">
          {errorMsg}
        </div>
      )}

      <div className="rounded-lg border bg-card">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b bg-muted/40 text-xs font-medium text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Kode</th>
                <th className="px-4 py-3">Nama Ujian</th>
                <th className="px-4 py-3">Jenjang</th>
                <th className="px-4 py-3">Soal / Peserta</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Memuat jadwal ujian...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Belum ada jadwal ujian.
                  </td>
                </tr>
              ) : (
                items.map((ex) => (
                  <tr key={ex.id} className="hover:bg-muted/20">
                    <td className="px-4 py-3 font-mono text-xs font-semibold">{ex.code}</td>
                    <td className="px-4 py-3">
                      <div className="font-medium">{ex.title}</div>
                      <div className="text-xs text-muted-foreground">
                        {ex.subject} · {ex.duration_minutes} menit
                        {ex.has_token ? " · Token" : ""}
                        {ex.requires_exam_browser ? " · Exam Browser" : ""}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <Badge variant="outline">Paket {ex.program}</Badge>
                    </td>
                    <td className="px-4 py-3 text-xs">
                      <div>{ex.question_count} Soal</div>
                      <div className="text-muted-foreground">{ex.attempt_count} Attempt</div>
                    </td>
                    <td className="px-4 py-3">
                      <Badge variant={ex.status === "published" ? "default" : "muted"}>
                        {ex.status === "published"
                          ? "Berlangsung"
                          : ex.status === "draft"
                            ? "Draft"
                            : "Selesai"}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex flex-wrap justify-end gap-1.5">
                        {ex.status === "draft" && (
                          <>
                            <Button variant="outline" size="sm" onClick={() => void openAttachModal(ex)}>
                              <ListChecks className="h-3.5 w-3.5" />
                              Pilih Soal
                            </Button>
                            <Button size="sm" onClick={() => void handlePublishExam(ex.id)}>
                              <Send className="h-3.5 w-3.5" />
                              Publish
                            </Button>
                          </>
                        )}
                        {ex.status === "published" && (
                          <Button variant="outline" size="sm" onClick={() => void handleCloseExam(ex.id)}>
                            <Lock className="h-3.5 w-3.5" />
                            Tutup
                          </Button>
                        )}
                        <Button variant="outline" size="sm" onClick={() => void openMonitoring(ex)}>
                          <Eye className="h-3.5 w-3.5" />
                          Monitor
                        </Button>
                        {isAdmin && !ex.results_published_at && !ex.show_result_immediately && ex.status !== "draft" && (
                          <Button variant="outline" size="sm" onClick={() => void handlePublishResults(ex.id)}>
                            <CheckCircle2 className="h-3.5 w-3.5" />
                            Publikasi Nilai
                          </Button>
                        )}
                        {isAdmin && ex.status !== "draft" && (
                          <a
                            href={`/api/v1/exams/${ex.id}/results/export.csv`}
                            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-input bg-card px-3 text-xs font-medium hover:bg-accent"
                          >
                            <Download className="h-3.5 w-3.5" />
                            CSV
                          </a>
                        )}
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Modal Create Exam */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Buat Jadwal Ujian Baru"
        maxWidthClass="max-w-xl"
      >
        <form onSubmit={handleCreateExam} className="space-y-4">
          {formError && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {formError}
            </div>
          )}

          <div className="grid grid-cols-3 gap-3">
            <div className="space-y-1.5">
              <Label>Kode (Opsional)</Label>
              <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="Auto (CBT-...)" />
            </div>
            <div className="space-y-1.5">
              <Label>Jenjang</Label>
              <select
                value={program}
                onChange={(e) => setProgram(e.target.value as "A" | "B" | "C")}
                className="h-9 w-full rounded-md border border-input bg-card px-3 text-sm"
              >
                <option value="A">Paket A</option>
                <option value="B">Paket B</option>
                <option value="C">Paket C</option>
              </select>
            </div>
            <div className="space-y-1.5">
              <Label>Durasi (Menit)</Label>
              <Input type="number" min="1" value={duration} onChange={(e) => setDuration(e.target.value)} />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label>Judul Ujian</Label>
              <Input
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="UAS Matematika Paket C"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Mata Pelajaran</Label>
              <Input value={subject} onChange={(e) => setSubject(e.target.value)} placeholder="Matematika" />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label>Waktu Buka</Label>
              <Input type="datetime-local" value={openAt} onChange={(e) => setOpenAt(e.target.value)} />
            </div>
            <div className="space-y-1.5">
              <Label>Waktu Tutup</Label>
              <Input type="datetime-local" value={closeAt} onChange={(e) => setCloseAt(e.target.value)} />
            </div>
          </div>

          <div className="space-y-1.5">
            <Label>Token Ujian (Opsional)</Label>
            <Input value={token} onChange={(e) => setToken(e.target.value)} placeholder="Kosongkan jika tanpa token" />
          </div>

          <div className="grid grid-cols-2 gap-2 text-xs">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={shuffleQ} onChange={(e) => setShuffleQ(e.target.checked)} />
              Acak urutan soal
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={shuffleO} onChange={(e) => setShuffleO(e.target.checked)} />
              Acak urutan opsi PG
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={reqBrowser} onChange={(e) => setReqBrowser(e.target.checked)} />
              Wajib Browser Ujian Desktop
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={showImm} onChange={(e) => setShowImm(e.target.checked)} />
              Tampilkan nilai langsung saat submit
            </label>
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
              Batal
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "Menyimpan..." : "Simpan Jadwal"}
            </Button>
          </div>
        </form>
      </Modal>

      {/* Modal Attach Questions */}
      <Modal
        open={!!attachExam}
        onClose={() => setAttachExam(null)}
        title={`Pilih Soal — ${attachExam?.title ?? ""}`}
        description={`Menampilkan soal aktif untuk Paket ${attachExam?.program ?? ""}`}
        maxWidthClass="max-w-2xl"
      >
        <div className="space-y-4">
          <div className="max-h-80 divide-y overflow-y-auto rounded-md border">
            {bankQuestions.length === 0 ? (
              <div className="p-6 text-center text-sm text-muted-foreground">
                Belum ada soal di Bank Soal untuk Paket {attachExam?.program}.
              </div>
            ) : (
              bankQuestions.map((q) => {
                const checked = selectedQIDs.includes(q.id);
                return (
                  <label
                    key={q.id}
                    className="flex cursor-pointer items-start gap-3 p-3 text-sm hover:bg-muted/30"
                  >
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={(e) => {
                        if (e.target.checked) setSelectedQIDs((prev) => [...prev, q.id]);
                        else setSelectedQIDs((prev) => prev.filter((id) => id !== q.id));
                      }}
                      className="mt-1 h-4 w-4 accent-foreground"
                    />
                    <div className="flex-1">
                      <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span className="font-semibold text-foreground">{q.subject}</span>
                        <span>{q.points} poin</span>
                      </div>
                      <p className="mt-0.5 line-clamp-2 text-foreground">{q.prompt}</p>
                    </div>
                  </label>
                );
              })
            )}
          </div>

          <div className="flex items-center justify-between">
            <span className="text-xs text-muted-foreground">{selectedQIDs.length} soal terpilih</span>
            <div className="flex gap-2">
              <Button variant="outline" onClick={() => setAttachExam(null)}>
                Batal
              </Button>
              <Button disabled={attaching} onClick={() => void saveAttachedQuestions()}>
                {attaching ? "Menyimpan..." : "Simpan Daftar Soal"}
              </Button>
            </div>
          </div>
        </div>
      </Modal>

      {/* Modal Monitoring & Event Log */}
      <Modal
        open={!!monitorExam}
        onClose={() => setMonitorExam(null)}
        title={`Monitoring Peserta — ${monitorExam?.title ?? ""}`}
        description="Pantau status pengerjaan, jumlah pelanggaran fokus, dan skor."
        maxWidthClass="max-w-3xl"
      >
        <div className="space-y-4">
          <div className="max-h-72 overflow-y-auto rounded-md border">
            <table className="w-full text-left text-xs">
              <thead className="border-b bg-muted/40 text-muted-foreground">
                <tr>
                  <th className="px-3 py-2">NISN</th>
                  <th className="px-3 py-2">Nama</th>
                  <th className="px-3 py-2">Status</th>
                  <th className="px-3 py-2">Pelanggaran</th>
                  <th className="px-3 py-2">Nilai</th>
                  <th className="px-3 py-2 text-right">Log</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {attempts.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-3 py-6 text-center text-muted-foreground">
                      Belum ada peserta yang memulai ujian ini.
                    </td>
                  </tr>
                ) : (
                  attempts.map((a) => (
                    <tr key={a.attempt_id}>
                      <td className="px-3 py-2 font-mono">{a.identifier}</td>
                      <td className="px-3 py-2 font-medium">{a.student_name}</td>
                      <td className="px-3 py-2">
                        <Badge variant="outline">{a.status}</Badge>
                      </td>
                      <td className="px-3 py-2">
                        <Badge variant={a.violation_count > 0 ? "destructive" : "muted"}>
                          {a.violation_count}x
                        </Badge>
                      </td>
                      <td className="px-3 py-2">
                        {a.score_total !== null ? `${a.score_total} / ${a.max_score}` : "-"}
                      </td>
                      <td className="px-3 py-2 text-right">
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => monitorExam && void inspectEvents(monitorExam.id, a)}
                        >
                          Lihat Event
                        </Button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>

          {selectedAttemptEvents && (
            <div className="rounded-md border bg-muted/30 p-3">
              <div className="mb-2 text-xs font-semibold">
                Riwayat Event: {selectedAttemptEvents.studentName}
              </div>
              <div className="max-h-40 space-y-1 overflow-y-auto text-xs">
                {selectedAttemptEvents.events.map((ev) => (
                  <div key={ev.id} className="flex items-center justify-between border-b border-border/50 py-1">
                    <span className="font-mono font-medium">{ev.event_type}</span>
                    <span className="text-muted-foreground">
                      {new Date(ev.created_at).toLocaleString("id-ID")}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </Modal>
    </div>
  );
}

function toLocalInputValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
