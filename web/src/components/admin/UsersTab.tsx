import { useCallback, useEffect, useState, type FormEvent } from "react";
import { KeyRound, Plus, Search, Upload } from "lucide-react";
import { ApiError, apiFetch } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";

interface UserItem {
  id: string;
  identifier: string;
  full_name: string;
  role: "admin" | "tutor" | "student";
  program: "A" | "B" | "C" | null;
  rombel: string | null;
  is_active: boolean;
}

interface CSVImportResult {
  total_rows: number;
  inserted: number;
  skipped: number;
  errors: Array<{ row: number; identifier: string; reason: string }>;
}

export default function UsersTab({ onRefreshSummary }: { onRefreshSummary?: () => void }) {
  const [items, setItems] = useState<UserItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [roleFilter, setRoleFilter] = useState("");
  const [programFilter, setProgramFilter] = useState("");
  const [search, setSearch] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // Create User Modal
  const [createOpen, setCreateOpen] = useState(false);
  const [identifier, setIdentifier] = useState("");
  const [fullName, setFullName] = useState("");
  const [pin, setPin] = useState("");
  const [role, setRole] = useState<"student" | "tutor" | "admin">("student");
  const [program, setProgram] = useState<"A" | "B" | "C">("C");
  const [rombel, setRombel] = useState("");
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  // CSV Import Modal
  const [csvOpen, setCsvOpen] = useState(false);
  const [csvFile, setCsvFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);
  const [csvResult, setCsvResult] = useState<CSVImportResult | null>(null);

  // Reset PIN result banner
  const [pinBanner, setPinBanner] = useState<string | null>(null);

  const loadUsers = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const qs = new URLSearchParams({ limit: "100" });
      if (roleFilter) qs.set("role", roleFilter);
      if (programFilter) qs.set("program", programFilter);
      if (search.trim()) qs.set("search", search.trim());
      const res = await apiFetch<{ items: UserItem[] }>(`/api/v1/admin/users?${qs.toString()}`);
      setItems(res.items);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memuat daftar pengguna");
    } finally {
      setLoading(false);
    }
  }, [programFilter, roleFilter, search]);

  useEffect(() => {
    void loadUsers();
  }, [loadUsers]);

  async function handleCreateUser(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    if (!identifier.trim() || !fullName.trim() || pin.length < 4) {
      setFormError("NISN/Identifier, nama lengkap, dan PIN (min. 4 karakter) wajib diisi.");
      return;
    }
    setSaving(true);
    try {
      await apiFetch("/api/v1/admin/users", {
        method: "POST",
        body: JSON.stringify({
          identifier: identifier.trim(),
          full_name: fullName.trim(),
          pin,
          role,
          program: role === "student" ? program : undefined,
          rombel: rombel.trim() || undefined,
        }),
      });
      setCreateOpen(false);
      setIdentifier("");
      setFullName("");
      setPin("");
      setRombel("");
      await loadUsers();
      onRefreshSummary?.();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : "Gagal menambah akun");
    } finally {
      setSaving(false);
    }
  }

  async function handleResetPIN(u: UserItem) {
    try {
      const res = await apiFetch<{ temporary_pin: string }>(`/api/v1/admin/users/${u.id}/reset-pin`, {
        method: "POST",
      });
      setPinBanner(`PIN baru untuk ${u.full_name} (${u.identifier}): ${res.temporary_pin}`);
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal mereset PIN");
    }
  }

  async function handleToggleActive(u: UserItem) {
    try {
      await apiFetch(`/api/v1/admin/users/${u.id}`, {
        method: "PATCH",
        body: JSON.stringify({ is_active: !u.is_active }),
      });
      await loadUsers();
      onRefreshSummary?.();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal memperbarui status akun");
    }
  }

  async function handleImportCSV(e: FormEvent) {
    e.preventDefault();
    if (!csvFile) return;
    setImporting(true);
    setCsvResult(null);
    setErrorMsg(null);
    try {
      const fd = new FormData();
      fd.append("file", csvFile);
      const res = await apiFetch<CSVImportResult>("/api/v1/admin/users/import-csv", {
        method: "POST",
        body: fd,
      });
      setCsvResult(res);
      await loadUsers();
      onRefreshSummary?.();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : "Gagal mengimpor CSV");
    } finally {
      setImporting(false);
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
              placeholder="Cari NISN, nama, rombel..."
              className="pl-8"
            />
          </div>
          <select
            value={roleFilter}
            onChange={(e) => setRoleFilter(e.target.value)}
            className="h-9 rounded-md border border-input bg-card px-3 text-sm"
          >
            <option value="">Role: Semua</option>
            <option value="student">Peserta</option>
            <option value="tutor">Tutor</option>
            <option value="admin">Admin</option>
          </select>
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

        <div className="flex gap-2">
          <Button
            variant="outline"
            onClick={() => {
              setCsvResult(null);
              setCsvFile(null);
              setCsvOpen(true);
            }}
          >
            <Upload className="h-4 w-4" />
            Import CSV
          </Button>
          <Button onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" />
            Tambah Akun
          </Button>
        </div>
      </div>

      {pinBanner && (
        <div className="flex items-center justify-between rounded-md border border-foreground/30 bg-muted px-4 py-2.5 text-sm font-medium">
          <span>{pinBanner}</span>
          <button type="button" onClick={() => setPinBanner(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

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
                <th className="px-4 py-3">NISN / ID</th>
                <th className="px-4 py-3">Nama Lengkap</th>
                <th className="px-4 py-3">Role</th>
                <th className="px-4 py-3">Jenjang / Rombel</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Memuat data peserta...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-muted-foreground">
                    Tidak ada akun yang cocok.
                  </td>
                </tr>
              ) : (
                items.map((u) => (
                  <tr key={u.id} className="hover:bg-muted/20">
                    <td className="px-4 py-3 font-mono text-xs font-semibold">{u.identifier}</td>
                    <td className="px-4 py-3 font-medium">{u.full_name}</td>
                    <td className="px-4 py-3">
                      <Badge variant="outline">{u.role}</Badge>
                    </td>
                    <td className="px-4 py-3 text-xs">
                      {u.program ? `Paket ${u.program}` : "-"}
                      {u.rombel ? ` · ${u.rombel}` : ""}
                    </td>
                    <td className="px-4 py-3">
                      <Badge variant={u.is_active ? "default" : "muted"}>
                        {u.is_active ? "Aktif" : "Nonaktif"}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex gap-1.5">
                        <Button variant="outline" size="sm" onClick={() => void handleResetPIN(u)}>
                          <KeyRound className="h-3.5 w-3.5" />
                          Reset PIN
                        </Button>
                        <Button variant="outline" size="sm" onClick={() => void handleToggleActive(u)}>
                          {u.is_active ? "Nonaktifkan" : "Aktifkan"}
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

      {/* Modal Tambah Akun */}
      <Modal open={createOpen} onClose={() => setCreateOpen(false)} title="Tambah Akun Baru">
        <form onSubmit={handleCreateUser} className="space-y-4">
          {formError && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {formError}
            </div>
          )}
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label>NISN / Identifier</Label>
              <Input value={identifier} onChange={(e) => setIdentifier(e.target.value)} placeholder="30812495" />
            </div>
            <div className="space-y-1.5">
              <Label>PIN Awal</Label>
              <Input value={pin} onChange={(e) => setPin(e.target.value)} placeholder="Min. 4 karakter" />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label>Nama Lengkap</Label>
            <Input value={fullName} onChange={(e) => setFullName(e.target.value)} placeholder="Nama lengkap" />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="space-y-1.5">
              <Label>Role</Label>
              <select
                value={role}
                onChange={(e) => setRole(e.target.value as "student" | "tutor" | "admin")}
                className="h-9 w-full rounded-md border border-input bg-card px-3 text-sm"
              >
                <option value="student">Peserta</option>
                <option value="tutor">Tutor</option>
                <option value="admin">Admin</option>
              </select>
            </div>
            {role === "student" && (
              <>
                <div className="space-y-1.5">
                  <Label>Paket</Label>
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
                  <Label>Rombel</Label>
                  <Input value={rombel} onChange={(e) => setRombel(e.target.value)} placeholder="C-12A" />
                </div>
              </>
            )}
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
              Batal
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "Menyimpan..." : "Simpan Akun"}
            </Button>
          </div>
        </form>
      </Modal>

      {/* Modal Import CSV */}
      <Modal
        open={csvOpen}
        onClose={() => setCsvOpen(false)}
        title="Import Peserta dari CSV"
        description="Header CSV wajib: identifier,full_name,pin,role,program,rombel"
        maxWidthClass="max-w-xl"
      >
        <form onSubmit={handleImportCSV} className="space-y-4">
          <Input
            type="file"
            accept=".csv,text/csv"
            onChange={(e) => setCsvFile(e.target.files?.[0] ?? null)}
          />

          {csvResult && (
            <div className="space-y-3 rounded-md border bg-muted/40 p-3 text-xs">
              <div className="flex gap-4 font-semibold">
                <span>Total Baris: {csvResult.total_rows}</span>
                <span>Berhasil: {csvResult.inserted}</span>
                <span>Dilewati: {csvResult.skipped}</span>
              </div>
              {csvResult.errors.length > 0 && (
                <div className="max-h-40 overflow-y-auto rounded border bg-card">
                  <table className="w-full text-left">
                    <thead className="border-b bg-muted/40">
                      <tr>
                        <th className="px-2 py-1">Baris</th>
                        <th className="px-2 py-1">Identifier</th>
                        <th className="px-2 py-1">Alasan</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {csvResult.errors.map((er, i) => (
                        <tr key={i}>
                          <td className="px-2 py-1">{er.row}</td>
                          <td className="px-2 py-1 font-mono">{er.identifier || "-"}</td>
                          <td className="px-2 py-1 text-destructive">{er.reason}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )}

          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setCsvOpen(false)}>
              Tutup
            </Button>
            <Button type="submit" disabled={!csvFile || importing}>
              {importing ? "Mengimpor..." : "Mulai Import"}
            </Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
