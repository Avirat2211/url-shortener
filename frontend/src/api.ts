import axios from "axios";

const BACKEND_URL = import.meta.env.VITE_BACKEND_URL;

interface ShortenResponse {
  message: string;
  short_url: string;
}

export type ShortenResult =
  | { ok: true; shortUrl: string }
  | { ok: false; error: string };

export async function shortenUrl(
  longUrl: string,
  userId: string,
): Promise<ShortenResult> {
  try {
    const response = await axios.post<ShortenResponse>(
      `${BACKEND_URL}/create-short-url`,
      { long_url: longUrl, user_id: userId },
      { timeout: 10_000 },
    );
    return { ok: true, shortUrl: response.data.short_url };
  } catch (error) {
    // Backend errors are client-safe messages, e.g. "long_url is too long".
    if (axios.isAxiosError(error) && error.response?.data?.error) {
      const message = String(error.response.data.error);
      return { ok: false, error: message.replace(/^long_url\b/, "The URL") };
    }
    return { ok: false, error: "Could not reach the server. Try again." };
  }
}
