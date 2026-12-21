import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { z } from "zod";
import { ArrowRight, Eye, EyeOff, GraduationCap, Lock, Monitor, User } from "lucide-react";
import { useAuth } from "@/lib/auth";
import { ApiError } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";

const loginSchema = z.object({
  identifier: z.string().trim().min(1, "Nomor Peserta / NISN wajib diisi"),
  pin: z.string().min(1, "PIN / Kata Sandi wajib diisi"),
});

export default function LoginPage() {
  const { user, loading, login } = useAuth();
  const navigate = useNavigate();

  const [identifier, setIdentifier] = useState("");
  const [pin, setPin] = useState("");
  const [showPin, setShowPin] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  if (!loading && user) {
    if (user.role === "student") return <Navigate to="/student" replace />;
    return <Navigate to="/admin" replace />;
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setErrorMsg(null);

    const parsed = loginSchema.safeParse({ identifier, pin });
    if (!parsed.success) {
      setErrorMsg(parsed.error.issues[0]?.message || "Periksa kembali input login");
      return;
    }

    setSubmitting(true);
    try {
      const loggedUser = await login(parsed.data.identifier, parsed.data.pin);
      if (loggedUser.role === "student") {
        navigate("/student", { replace: true });
      } else {
        navigate("/admin", { replace: true });
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(err.message);
      } else {
        setErrorMsg("Gagal terhubung ke server. Periksa koneksi Anda.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="min-h-screen flex flex-col items-center justify-center bg-background px-4 py-10">
      <Card className="w-full max-w-[440px] border-border shadow-sm">
        <CardContent className="p-8">
          <div className="flex flex-col items-center text-center">
            <div className="flex items-center gap-2.5">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-foreground/20 bg-foreground text-background">
                <GraduationCap className="h-5 w-5" />
              </div>
              <div className="text-left leading-tight">
                <div className="text-sm font-bold tracking-wider">PKBM</div>
                <div className="text-sm font-bold tracking-wider">CBT</div>
              </div>
            </div>

            <h1 className="mt-6 text-2xl font-bold tracking-tight">Masuk ke Portal Ujian</h1>
            <div className="mt-2 flex items-center gap-2 text-sm text-muted-foreground">
              <span>Ujian Paket A / B / C</span>
              <Badge variant="muted" className="font-normal">
                Pendidikan Kesetaraan
              </Badge>
            </div>
          </div>

          <form onSubmit={handleSubmit} className="mt-7 space-y-4">
            {errorMsg && (
              <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                {errorMsg}
              </div>
            )}

            <div className="space-y-1.5">
              <Label htmlFor="identifier">Nomor Peserta / NISN</Label>
              <div className="relative">
                <User className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                <Input
                  id="identifier"
                  value={identifier}
                  onChange={(e) => setIdentifier(e.target.value)}
                  placeholder="Masukkan Nomor Peserta / NISN"
                  className="h-10 pl-9"
                  autoComplete="username"
                  autoFocus
                />
              </div>
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="pin">PIN / Kata Sandi</Label>
              <div className="relative">
                <Lock className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                <Input
                  id="pin"
                  type={showPin ? "text" : "password"}
                  value={pin}
                  onChange={(e) => setPin(e.target.value)}
                  placeholder="Masukkan PIN / kata sandi"
                  className="h-10 pl-9 pr-10"
                  autoComplete="current-password"
                />
                <button
                  type="button"
                  onClick={() => setShowPin((v) => !v)}
                  className="absolute right-2.5 top-2.5 rounded p-0.5 text-muted-foreground hover:text-foreground"
                  aria-label="Tampilkan atau sembunyikan PIN"
                >
                  {showPin ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>

            <Button type="submit" className="mt-2 h-10 w-full" disabled={submitting}>
              {submitting ? "Memproses..." : "Masuk ke Ujian"}
              <ArrowRight className="h-4 w-4" />
            </Button>
          </form>

          <div className="mt-6 rounded-md border bg-muted/60 p-3.5 text-xs text-muted-foreground">
            <div className="flex items-start gap-2.5">
              <Monitor className="mt-0.5 h-4 w-4 shrink-0" />
              <div>
                <p>
                  Disarankan menggunakan browser desktop (Chrome / Edge / Firefox) versi terbaru untuk kelancaran ujian.
                </p>
                <p className="mt-1">Lupa PIN? Hubungi Admin atau Tutor PKBM untuk reset PIN.</p>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      <p className="mt-6 text-xs text-muted-foreground">
        © 2026 PKBM CBT · Sistem Ujian Pendidikan Kesetaraan Paket A, B, dan C
      </p>
    </div>
  );
}
