import axios from "axios";

const http = axios.create({
  baseURL: import.meta.env.VITE_BACKEND_URL,
  timeout: 10_000,
  withCredentials: true, // the session cookie
});

export interface User {
  email: string;
}

export interface Link {
  code: string;
  short_url: string;
  long_url: string;
  created_at: string;
}

export interface LinkPage {
  links: Link[];
  /** Cursor for the following page, or null on the last one. */
  next: string | null;
}

export type Result<T> =
  | { ok: true; data: T }
  | { ok: false; error: string; status?: number };

async function send<T>(
  method: "GET" | "POST" | "DELETE",
  url: string,
  options?: { data?: unknown; params?: unknown },
): Promise<Result<T>> {
  try {
    const response = await http.request<T>({ method, url, ...options });
    return { ok: true, data: response.data };
  } catch (error) {
    const response = axios.isAxiosError(error) ? error.response : undefined;
    return {
      ok: false,
      status: response?.status,
      error: response?.data?.error
        ? toSentence(String(response.data.error))
        : "Could not reach the server. Try again.",
    };
  }
}

/** Backend errors are client-safe, like "long_url is too long". */
function toSentence(error: string): string {
  const text = error.replace(/^long_url\b/, "the URL");
  return `${text[0].toUpperCase()}${text.slice(1)}.`;
}

/** anonId identifies this browser when signed out; the server ignores it otherwise. */
export const shortenUrl = (longUrl: string, anonId: string) =>
  send<{ short_url: string }>("POST", "/create-short-url", {
    data: { long_url: longUrl, user_id: anonId },
  });

export const getMe = () => send<{ user: User | null }>("GET", "/api/me");

export const signUp = (email: string, password: string) =>
  send<{ user: User }>("POST", "/api/signup", { data: { email, password } });

export const logIn = (email: string, password: string) =>
  send<{ user: User }>("POST", "/api/login", { data: { email, password } });

export const logOut = () => send<void>("POST", "/api/logout");

export const listLinks = (before?: string) =>
  send<LinkPage>("GET", "/api/links", { params: { before } });

export const deleteLink = (code: string) =>
  send<void>("DELETE", `/api/links/${encodeURIComponent(code)}`);
