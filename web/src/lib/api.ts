export class ApiError extends Error {
  code: string;
  status: number;
  details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const isFormData = init?.body instanceof FormData;
  const headers = new Headers(init?.headers);
  if (!isFormData && !headers.has("Content-Type") && init?.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(path, {
    ...init,
    headers,
    credentials: "include",
  });

  if (!res.ok) {
    let code = "HTTP_ERROR";
    let message = `Permintaan gagal (${res.status})`;
    let details: unknown;
    try {
      const data = await res.json();
      if (data?.error) {
        code = data.error.code || code;
        message = data.error.message || message;
        details = data.error.details;
      }
    } catch {
      // ignore non-json error body
    }
    throw new ApiError(res.status, code, message, details);
  }

  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

export interface AuthUser {
  id: string;
  identifier: string;
  full_name: string;
  role: "admin" | "tutor" | "student";
  program: "A" | "B" | "C" | null;
  rombel: string | null;
  is_active: boolean;
}
