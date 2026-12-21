import type { ReactNode } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AuthProvider, useAuth } from "@/lib/auth";
import LoginPage from "@/pages/LoginPage";
import StudentPortalPage from "@/pages/StudentPortalPage";
import ExamPage from "@/pages/ExamPage";
import AdminDashboardPage from "@/pages/AdminDashboardPage";

function RequireRole({
  roles,
  children,
}: {
  roles: Array<"admin" | "tutor" | "student">;
  children: ReactNode;
}) {
  const { user, loading } = useAuth();
  if (loading) {
    return (
      <div className="min-h-screen flex items-center justify-center text-sm text-muted-foreground">
        Memuat sesi...
      </div>
    );
  }
  if (!user) return <Navigate to="/login" replace />;
  if (!roles.includes(user.role)) {
    return <Navigate to={user.role === "student" ? "/student" : "/admin"} replace />;
  }
  return <>{children}</>;
}

function HomeRedirect() {
  const { user, loading } = useAuth();
  if (loading) return null;
  if (!user) return <Navigate to="/login" replace />;
  return <Navigate to={user.role === "student" ? "/student" : "/admin"} replace />;
}

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<HomeRedirect />} />
          <Route path="/login" element={<LoginPage />} />
          <Route
            path="/student"
            element={
              <RequireRole roles={["student"]}>
                <StudentPortalPage />
              </RequireRole>
            }
          />
          <Route
            path="/exam/:attemptId"
            element={
              <RequireRole roles={["student"]}>
                <ExamPage />
              </RequireRole>
            }
          />
          <Route
            path="/admin"
            element={
              <RequireRole roles={["admin", "tutor"]}>
                <AdminDashboardPage />
              </RequireRole>
            }
          />
          <Route
            path="/tutor"
            element={
              <RequireRole roles={["admin", "tutor"]}>
                <AdminDashboardPage />
              </RequireRole>
            }
          />
          <Route path="*" element={<HomeRedirect />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
