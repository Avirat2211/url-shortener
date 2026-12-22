const BARE_HOST = /^[^\s/:@?#]+\.[^\s/:@?#]+(:\d+)?([/?#]\S*)?$/;

/**
 * Returns the http(s) URL the user meant, or null if there isn't one.
 * "example.com/page" is accepted and becomes "https://example.com/page".
 */
export function parseHttpUrl(input: string): string | null {
  const text = input.trim();
  const candidate = BARE_HOST.test(text) ? `https://${text}` : text;
  if (!/^https?:\/\//i.test(candidate)) return null;
  return URL.canParse(candidate) ? candidate : null;
}
