let csrfToken = "";

export function setCSRFToken(tok: string) {
  csrfToken = tok;
}

function getCSRFCookie(): string {
  const m = document.cookie.match(/(?:^|;\s*)linklab_csrf=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : "";
}

export class APIError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function apiRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method || "GET").toUpperCase();
  const headers: Record<string, string> = {
    Accept: "application/json",
    ...(init.headers as Record<string, string>),
  };
  if (init.body && !headers["Content-Type"]) {
    headers["Content-Type"] = "application/json";
  }
  if (["POST", "PUT", "PATCH", "DELETE"].includes(method)) {
    const tok = csrfToken || getCSRFCookie();
    if (tok) headers["X-CSRF-Token"] = tok;
  }
  const resp = await fetch(path, {
    ...init,
    method,
    headers,
    credentials: "same-origin",
  });
  if (!resp.ok) {
    let code = "http_error";
    let msg = resp.statusText;
    try {
      const body = await resp.json();
      if (body.error) msg = body.error;
      if (body.code) code = body.code;
    } catch {
      // ignore non-json error body
    }
    throw new APIError(resp.status, code, msg);
  }
  return resp.json() as Promise<T>;
}
