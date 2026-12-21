import { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  BookOpen,
  Calendar,
  FileCheck2,
  GraduationCap,
  Home,
  LogOut,
  Users,
} from "lucide-react";
import { useAuth } from "@/lib/auth";
import { apiFetch } from "@/lib/api";
import { Card, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import QuestionsTab from "@/components/admin/QuestionsTab";
import ExamsTab from "@/components/admin/ExamsTab";
import UsersTab from "@/components/admin/UsersTab";

type SidebarTab = "overview" | "questions" | "exams" | "grading" | "users";

interface DashboardSummary {
  students: { total: number; A: number; B: number; C: number };
  questions: { total: number; A: number; B: number; C: number };
  exams: { total: number; active: number; upcoming: number; closed: number };
  violations: { total_events: number; affected_attempts: number };
}

export default function AdminDashboardPage() {
  const { user, logout } = useAuth();
  const isAdmin = user?.role === "admin";

  const [activeTab, setActiveTab] = useState<SidebarTab>("overview");
  const [summary, setSummary] = useState<DashboardSummary | null>(null);

  const loadSummary = useCallback(async () => {
    try {
      const data = await apiFetch<DashboardSummary>("/api/v1/dashboard/summary");
      setSummary(data);
    } catch {
      // ignore summary fetch error
    }
  }, []);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary]);

  const navItems: Array<{ id: SidebarTab; label: string; icon: typeof Home; adminOnly?: boolean }> = [
    { id: "overview", label: "Ringkasan", icon: Home },
    { id: "questions", label: "Bank Soal", icon: BookOpen },
    { id: "exams", label: "Jadwal", icon: Calendar },
    { id: "grading", label: "Koreksi", icon: FileCheck2 },
    { id: "users", label: "Peserta", icon: Users, adminOnly: true },
  ];

  const visibleNav = navItems.filter((item) => !item.adminOnly || isAdmin);
  const tabTitle = visibleNav.find((n) => n.id === activeTab)?.label ?? "Ringkasan";

  return (
    <div className="min-h-screen flex bg-background">
      {/* Sidebar */}
      <aside className="w-60 shrink-0 border-r bg-card flex flex-col justify-between">
        <div>
          <div className="flex items-center gap-2.5 border-b px-5 py-4">
            <div className="flex h-9 w-9 items-center justify-center rounded-md bg-foreground text-background">
              <GraduationCap className="h-5 w-5" />
            </div>
            <div>
              <div className="text-sm font-bold tracking-tight">PKBM CBT</div>
              <div className="text-xs text-muted-foreground">Admin & Tutor Portal</div>
            </div>
          </div>

          <nav className="space-y-1 p-3">
            {visibleNav.map((item) => {
              const Icon = item.icon;
              const active = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveTab(item.id)}
                  className={`flex w-full items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors ${
                    active
                      ? "bg-muted text-foreground font-semibold"
                      : "text-muted-foreground hover:bg-muted/50 hover:text-foreground"
                  }`}
                >
                  <Icon className="h-4 w-4" />
                  <span>{item.label}</span>
                </button>
              );
            })}
          </nav>
        </div>

        <div className="border-t p-4">
          <div className="flex items-center justify-between gap-2">
            <div className="min-w-0">
              <div className="truncate text-sm font-semibold">{user?.full_name}</div>
              <div className="text-xs capitalize text-muted-foreground">({user?.role})</div>
            </div>
            <button
              type="button"
              onClick={() => void logout()}
              className="rounded p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
              title="Keluar"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Main Area */}
      <div className="flex-1 flex flex-col min-w-0">
        <header className="flex items-center justify-between border-b bg-card px-6 py-3.5">
          <div className="flex items-center gap-2 text-sm">
            <span className="text-muted-foreground">Dashboard</span>
            <span className="text-muted-foreground">/</span>
            <span className="font-semibold text-foreground">{tabTitle}</span>
          </div>
          <div className="text-xs text-muted-foreground">
            {new Date().toLocaleDateString("id-ID", {
              weekday: "long",
              day: "numeric",
              month: "long",
              year: "numeric",
            })}
          </div>
        </header>

        <main className="flex-1 p-6 space-y-6">
          {activeTab === "overview" && (
            <>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <Card>
                  <CardContent className="p-5">
                    <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                      <Users className="h-4 w-4" />
                      <span>Total Peserta</span>
                    </div>
                    <div className="mt-2 text-3xl font-bold">{summary?.students.total ?? 0}</div>
                    <div className="mt-1.5 text-xs text-muted-foreground">
                      Paket A: {summary?.students.A ?? 0} · Paket B: {summary?.students.B ?? 0} · Paket C:{" "}
                      {summary?.students.C ?? 0}
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="p-5">
                    <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                      <BookOpen className="h-4 w-4" />
                      <span>Bank Soal PG</span>
                    </div>
                    <div className="mt-2 text-3xl font-bold">{summary?.questions.total ?? 0} Soal</div>
                    <div className="mt-1.5 text-xs text-muted-foreground">
                      Paket A: {summary?.questions.A ?? 0} · Paket B: {summary?.questions.B ?? 0} · Paket C:{" "}
                      {summary?.questions.C ?? 0}
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="p-5">
                    <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                      <Calendar className="h-4 w-4" />
                      <span>Jadwal Ujian</span>
                    </div>
                    <div className="mt-2 text-3xl font-bold">{summary?.exams.total ?? 0} Ujian</div>
                    <div className="mt-1.5 text-xs text-muted-foreground">
                      {summary?.exams.active ?? 0} Berlangsung · {summary?.exams.upcoming ?? 0} Mendatang
                    </div>
                  </CardContent>
                </Card>

                <Card>
                  <CardContent className="p-5">
                    <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                      <AlertTriangle className="h-4 w-4" />
                      <span>Rekap Pelanggaran</span>
                    </div>
                    <div className="mt-2 text-3xl font-bold">{summary?.violations.total_events ?? 0} Event</div>
                    <div className="mt-1.5 flex items-center gap-2 text-xs text-muted-foreground">
                      <span>{summary?.violations.affected_attempts ?? 0} Attempt terdampak</span>
                      <Badge variant="muted">Log Only</Badge>
                    </div>
                  </CardContent>
                </Card>
              </div>

              <div className="space-y-3">
                <div>
                  <h2 className="text-base font-semibold">Manajemen Ujian & Evaluasi</h2>
                  <p className="text-xs text-muted-foreground">
                    Daftar ujian CBT untuk Paket A, Paket B, dan Paket C
                  </p>
                </div>
                <ExamsTab isAdmin={isAdmin} onRefreshSummary={() => void loadSummary()} />
              </div>
            </>
          )}

          {activeTab === "questions" && <QuestionsTab />}

          {activeTab === "exams" && (
            <ExamsTab isAdmin={isAdmin} onRefreshSummary={() => void loadSummary()} />
          )}

          {activeTab === "grading" && (
            <Card>
              <CardContent className="p-10 text-center space-y-2">
                <FileCheck2 className="mx-auto h-8 w-8 text-muted-foreground" />
                <h2 className="text-base font-semibold">Koreksi Manual (Fase Lanjutan)</h2>
                <p className="mx-auto max-w-md text-sm text-muted-foreground">
                  Pada versi MVP saat ini, seluruh soal bertipe Pilihan Ganda dan dinilai otomatis oleh server
                  saat ujian disubmit. Koreksi esai akan ditambahkan pada fase berikutnya.
                </p>
              </CardContent>
            </Card>
          )}

          {activeTab === "users" && isAdmin && (
            <UsersTab onRefreshSummary={() => void loadSummary()} />
          )}
        </main>
      </div>
    </div>
  );
}
