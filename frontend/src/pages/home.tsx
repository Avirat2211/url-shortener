import { type FormEvent, useRef, useState } from "react";
import { CopyIcon, ExternalLinkIcon } from "lucide-react";
import { shortenUrl } from "@/api";
import { CollapsingUrl } from "@/components/collapsing-url";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Spinner } from "@/components/ui/spinner";
import { copyLink } from "@/lib/copy";
import { parseHttpUrl } from "@/lib/url";
import { getUserId } from "@/lib/user-id";

interface ShortenedUrl {
  id: number;
  longUrl: string;
  shortUrl: string;
}

export function HomePage({ onSessionExpired }: { onSessionExpired: () => void }) {
  const [input, setInput] = useState("");
  const [result, setResult] = useState<ShortenedUrl | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const fail = (message: string) => {
    setError(message);
    inputRef.current?.focus();
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (loading) return;
    setResult(null);
    setError(null);

    if (!input.trim()) return fail("Paste a URL first.");
    const longUrl = parseHttpUrl(input);
    if (!longUrl) {
      return fail("That isn't a web address. Try something like https://example.com/page.");
    }

    setLoading(true);
    const response = await shortenUrl(longUrl, getUserId());
    setLoading(false);
    if (response.ok) {
      setResult({ id: Date.now(), longUrl, shortUrl: response.data.short_url });
    } else if (response.status === 401) {
      onSessionExpired();
      fail("Your session has expired. Sign in again, or press Shorten to continue without an account.");
    } else {
      fail(response.error);
    }
  };

  return (
    <div className="pt-[clamp(2.5rem,14vh,9rem)]">
      <h1 className="text-4xl font-semibold tracking-[-0.035em] text-balance sm:text-6xl">
        Make a long link short.
      </h1>

      <form onSubmit={handleSubmit} noValidate className="mt-10 sm:mt-12">
        <Label htmlFor="long-url" className="mb-2.5">
          Long URL
        </Label>
        <div className="flex flex-col gap-3 sm:flex-row">
          <Input
            ref={inputRef}
            id="long-url"
            type="text"
            inputMode="url"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            autoFocus
            placeholder="https://"
            value={input}
            onChange={(e) => {
              setInput(e.target.value);
              setError(null);
            }}
            aria-invalid={error !== null}
            aria-describedby={error ? "long-url-error" : undefined}
          />
          <Button type="submit" size="lg" disabled={loading} className="sm:w-36">
            {loading ? (
              <>
                <Spinner /> Shortening
              </>
            ) : (
              "Shorten"
            )}
          </Button>
        </div>
        {error && (
          <p id="long-url-error" role="alert" className="mt-2.5 text-sm text-destructive">
            {error}
          </p>
        )}
      </form>

      <p role="status" className="sr-only">
        {result && `Short link ready: ${result.shortUrl}`}
      </p>

      {result && (
        <section aria-label="Short link" className="mt-10 border-t pt-8">
          <CollapsingUrl
            key={result.id}
            longUrl={result.longUrl}
            shortUrl={result.shortUrl}
          />
          <p className="mt-2 truncate text-sm text-muted-foreground" title={result.longUrl}>
            Redirects to {result.longUrl}
          </p>
          <div className="mt-6 flex gap-3">
            <Button onClick={() => copyLink(result.shortUrl)}>
              <CopyIcon /> Copy
            </Button>
            <Button variant="secondary" asChild>
              <a href={result.shortUrl} target="_blank" rel="noreferrer">
                <ExternalLinkIcon /> Open
              </a>
            </Button>
          </div>
        </section>
      )}
    </div>
  );
}
