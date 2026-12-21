import { useCallback, useEffect, useState, type ChangeEvent, type FormEvent } from "react";
import { Archive, ImagePlus, Pencil, Plus, Search } from "lucide-react";
import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";

export interface QuestionOption {
  key: string;
  text: string;
}

export interface QuestionItem {
  id: string;
  program: "A" | "B" | "C";
  subject: string;
  prompt: string;
  media_path: string | null;
  media_url: string | null;
  options: QuestionOption[];
  correct_option: string;
  points: number;
  is_archived: boolean;
}

const DEFAULT_OPTIONS: QuestionOption[] = [
  { key: "A", text: "" },
  { key: "B", text: "" },
  { key: "C", text: "" },
  { key: "D", text: "" },
];

export default function QuestionsTab() {
  const [items, setItems] = useState<QuestionItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [programFilter, setProgramFilter] = useState("");
  const [search, setSearch] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<QuestionItem | null>(null);

  const [program, setProgram] = useState<"A" | "B" | "C">("C");
  const [subject, setSubject] = useState("");
  const [prompt, setPrompt] = useState("");
  const [mediaPath, setMediaPath] = useState<string | null>(null);
  const [mediaUrl, setMediaUrl] = useState<string | null>(null);
  const [options, setOptions] = useState<QuestionOption[]>(DEFAULT_OPTIONS);
  const [correctOption, setCorrectOption] = useState("A");
  const [points, setPoints] = useState("2.5");
  const [uploading, setUploading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const loadQuestions = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const qs = new URLSearchParams({ limit: "100" });
      if (programFilter) qs.set("program", programFilter);
      if (search.trim()) qs.set("search", search.trim());
      const res = await apiFetch<{ items: QuestionItem[] }>(`/api/v1/questions?${qs.toString()}`);
      setItems(res.items);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat bank soal");
    } finally {
      setLoading(false);
    }
  }, [programFilter, search]);

  useEffect(() => {
    void loadQuestions();
  }, [loadQuestions]);

  function openCreate() {
    setEditing(null);
    setProgram("C");
    setSubject("");
    setPrompt("");
    setMediaPath(null);
    setMediaUrl(null);
    setOptions(DEFAULT_OPTIONS.map((o) => ({ ...o })));
    setCorrectOption("A");
    setPoints("2.5");
    setFormError(null);
    setModalOpen(true);
  }

  function openEdit(q: QuestionItem) {
    setEditing(q);
    setProgram(q.program);
    setSubject(q.subject);
    setPrompt(q.prompt);
    setMediaPath(q.media_path);
    setMediaUrl(q.media_url);
    setOptions(q.options.map((o) => ({ ...o })));
    setCorrectOption(q.correct_option);
    setPoints(String(q.points));
    setFormError(null);
    setModalOpen(true);
  }

  async function handleImageUpload(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setUploading(true);
    setFormError(null);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const res = await apiFetch<{ media_path: string; media_url: string }>("/api/v1/media/upload", {
        method: "POST",
        body: fd,
      });
      setMediaPath(res.media_path);
      setMediaUrl(res.media_url);
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Gagal mengunggah gambar");
    } finally {
      setUploading(false);
    }
  }

  function toggleOptionE() {
    if (options.length === 4) {
      setOptions([...options, { key: "E", text: "" }]);
    } else {
      const trimmed = options.slice(0, 4);
      setOptions(trimmed);
      if (correctOption === "E") setCorrectOption("A");
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);

    if (!subject.trim() || !prompt.trim()) {
      setFormError("Mata pelajaran dan isi pertanyaan wajib diisi.");
      return;
    }
    if (options.some((o) => !o.text.trim())) {
      setFormError("Semua teks opsi pilihan ganda wajib diisi.");
      return;
    }
    const ptsNum = Number(points);
    if (!Number.isFinite(ptsNum) || ptsNum <= 0) {
      setFormError("Poin soal harus lebih besar dari 0.");
      return;
    }

    setSaving(true);
    try {
      const payload = {
        program,
        subject: subject.trim(),
        prompt: prompt.trim(),
        media_path: mediaPath,
        options,
        correct_option: correctOption,
        points: ptsNum,
      };
      if (editing) {
        await apiFetch(`/api/v1/questions/${editing.id}`, {
          method: "PATCH",
          body: JSON.stringify(payload),
        });
      } else {
        await apiFetch("/api/v1/questions", {
          method: "POST",
          body: JSON.stringify(payload),
        });
      }
      setModalOpen(false);
      await loadQuestions();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Gagal menyimpan soal");
    } finally {
      setSaving(false);
    }
  }

  async function handleArchive(id: string) {
    if (!window.confirm("Arsipkan soal ini dari bank soal?")) return;
    try {
      await apiFetch(`/api/v1/questions/${id}`, { method: "DELETE" });
      await loadQuestions();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal mengarsipkan soal");
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-64">
            <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari mapel atau isi soal..."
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
        </div>

        <Button onClick={openCreate}>
          <Plus className="h-4 w-4" />
          Buat Soal PG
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
                <th className="px-4 py-3">Jenjang</th>
                <th className="px-4 py-3">Mata Pelajaran</th>
                <th className="px-4 py-3">Pertanyaan</th>
                <th className="px-4 py-3">Kunci</th>
                <th className="px-4 py-3">Poin</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Memuat bank soal...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Belum ada soal Pilihan Ganda. Klik "Buat Soal PG" untuk menambahkan.
                  </td>
                </tr>
              ) : (
                items.map((q) => (
                  <tr key={q.id} className="hover:bg-muted/20">
                    <td className="px-4 py-3">
                      <Badge variant="outline">Paket {q.program}</Badge>
                    </td>
                    <td className="px-4 py-3 font-medium">{q.subject}</td>
                    <td className="max-w-md px-4 py-3">
                      <div className="line-clamp-2 text-foreground">{q.prompt}</div>
                      {q.media_url && (
                        <span className="mt-1 inline-block text-xs text-muted-foreground">[Dengan gambar]</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <Badge variant="secondary">{q.correct_option}</Badge>
                    </td>
                    <td className="px-4 py-3">{q.points}</td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex gap-1.5">
                        <Button variant="outline" size="sm" onClick={() => openEdit(q)}>
                          <Pencil className="h-3.5 w-3.5" />
                          Edit
                        </Button>
                        <Button variant="outline" size="sm" onClick={() => void handleArchive(q.id)}>
                          <Archive className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editing ? "Edit Soal Pilihan Ganda" : "Buat Soal Pilihan Ganda"}
        maxWidthClass="max-w-2xl"
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          {formError && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {formError}
            </div>
          )}

          <div className="grid grid-cols-3 gap-3">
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
              <Label>Mata Pelajaran</Label>
              <Input
                value={subject}
                onChange={(e) => setSubject(e.target.value)}
                placeholder="Mis. Matematika"
              />
            </div>
            <div className="space-y-1.5">
              <Label>Poin Soal</Label>
              <Input
                type="number"
                step="0.5"
                min="0.5"
                value={points}
                onChange={(e) => setPoints(e.target.value)}
              />
            </div>
          </div>

          <div className="space-y-1.5">
            <Label>Teks Pertanyaan</Label>
            <Textarea
              rows={3}
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              placeholder="Tuliskan pertanyaan soal..."
            />
          </div>

          <div className="space-y-2">
            <Label>Gambar Pendukung (Opsional, otomatis dikompres)</Label>
            <div className="flex items-center gap-3">
              <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border border-input bg-card px-3 py-1.5 text-xs font-medium hover:bg-muted">
                <ImagePlus className="h-4 w-4" />
                {uploading ? "Mengompres & Mengunggah..." : "Pilih Gambar"}
                <input type="file" accept="image/*" className="hidden" onChange={handleImageUpload} />
              </label>
              {mediaUrl && (
                <button
                  type="button"
                  onClick={() => {
                    setMediaPath(null);
                    setMediaUrl(null);
                  }}
                  className="text-xs text-destructive underline"
                >
                  Hapus Gambar
                </button>
              )}
            </div>
            {mediaUrl && (
              <img src={mediaUrl} alt="Preview soal" className="max-h-40 rounded border object-contain" />
            )}
          </div>

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label>Opsi Jawaban</Label>
              <Button type="button" variant="outline" size="sm" onClick={toggleOptionE}>
                {options.length === 4 ? "+ Tambah Opsi E" : "Gunakan 4 Opsi (A–D)"}
              </Button>
            </div>
            <div className="space-y-2">
              {options.map((opt, idx) => (
                <div key={opt.key} className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="correct_option"
                    checked={correctOption === opt.key}
                    onChange={() => setCorrectOption(opt.key)}
                    title="Tandai sebagai kunci jawaban"
                    className="h-4 w-4 accent-foreground"
                  />
                  <span className="w-6 text-sm font-semibold">{opt.key}.</span>
                  <Input
                    value={opt.text}
                    onChange={(e) => {
                      const next = [...options];
                      next[idx] = { ...opt, text: e.target.value };
                      setOptions(next);
                    }}
                    placeholder={`Teks opsi ${opt.key}`}
                  />
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              Pilih tombol radio di kiri untuk menentukan kunci jawaban (saat ini: <strong>{correctOption}</strong>).
            </p>
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setModalOpen(false)}>
              Batal
            </Button>
            <Button type="submit" disabled={saving || uploading}>
              {saving ? "Menyimpan..." : "Simpan Soal"}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
