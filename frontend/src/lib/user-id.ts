const KEY = "url-shortener:user-id";

let cached: string | null = null;

function randomId(): string {
  // Not crypto.randomUUID(): that is missing when served over plain HTTP.
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/**
 * Anonymous per-browser ID, sent as user_id until real accounts exist. It lets
 * the backend return the same short link when this browser repeats a URL.
 */
export function getUserId(): string {
  if (cached) return cached;
  try {
    cached = localStorage.getItem(KEY);
    if (!cached) {
      cached = randomId();
      localStorage.setItem(KEY, cached);
    }
  } catch {
    // Storage is blocked; the ID lasts until the page is reloaded.
    cached ??= randomId();
  }
  return cached;
}
