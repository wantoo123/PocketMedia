import type {
  AuthStatus,
  Library,
  LibraryItem,
  Playback,
  PrepareResponse,
} from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly reason?: string;

  constructor(status: number, code: string, reason?: string) {
    super(code);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.reason = reason;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response;
  try {
    response = await fetch(path, {
      credentials: "same-origin",
      ...init,
      headers: {
        Accept: "application/json",
        ...(init?.headers ?? {}),
      },
    });
  } catch {
    throw new ApiError(0, "network_error");
  }
  if (response.status === 401) {
    window.dispatchEvent(new Event("pm:unauthorized"));
  }
  if (!response.ok) {
    let code = `http_${response.status}`;
    let reason: string | undefined;
    try {
      const body = (await response.json()) as {
        error?: string;
        code?: string;
        reason?: string;
      };
      code = body.code ?? body.error ?? code;
      reason = body.reason;
    } catch {
      // Non-JSON error body.
    }
    throw new ApiError(response.status, code, reason);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export const api = {
  status(): Promise<AuthStatus> {
    return request<AuthStatus>("/api/auth/status", { cache: "no-store" });
  },

  library(force = false): Promise<Library> {
    return request<Library>("/api/library", force ? { cache: "no-store" } : undefined);
  },

  playback(id: string): Promise<Playback> {
    return request<Playback>(`/api/media/${encodeURIComponent(id)}/playback`, {
      cache: "no-store",
    });
  },

  prepare(id: string): Promise<PrepareResponse> {
    return request<PrepareResponse>(`/api/media/${encodeURIComponent(id)}/prepare`, {
      method: "POST",
      cache: "no-store",
    });
  },

  logout(): Promise<void> {
    return request<void>("/api/auth/logout", { method: "POST" });
  },
};

export function thumbUrl(item: LibraryItem): string {
  const mtime = Math.floor(Date.parse(item.mtime) / 1000) || 0;
  return `/api/media/${encodeURIComponent(item.id)}/thumb?v=${mtime}-${item.size}`;
}
