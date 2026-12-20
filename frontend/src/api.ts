import axios from "axios";

const URL = import.meta.env.VITE_BACKEND_URL;

interface ShortenRequest {
  LongUrl: string;
  UserId: string;
}

interface ShortenResponse {
  message: string;
  short_url: string;
}

export type ShortenResult =
  | { ok: true; shortUrl: string }
  | { ok: false; error: string };

export const shortUrl = async ({
  LongUrl,
  UserId,
}: ShortenRequest): Promise<ShortenResult> => {
  try {
    const response = await axios.post<ShortenResponse>(
      `${URL}/create-short-url`,
      { long_url: LongUrl, user_id: UserId },
    );
    return { ok: true, shortUrl: response.data.short_url };
  } catch (error) {
    // Backend errors are client-safe messages, e.g. validation failures.
    if (axios.isAxiosError(error) && error.response?.data?.error) {
      return { ok: false, error: error.response.data.error };
    }
    return { ok: false, error: "Could not reach the server. Try again." };
  }
};
