import React, { useState } from "react";
import { shortUrl } from "./api.ts";
import "./App.css";

function isHttpUrl(value: string): boolean {
  try {
    const u = new URL(value);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

function App() {
  const [longUrl, setLongUrl] = useState("");
  const [userId, setUserId] = useState("");
  const [shortenedUrl, setShortenedUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [copied, setCopied] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setShortenedUrl(null);
    setError(null);
    setCopied(false);
    const url = longUrl.trim();
    const user = userId.trim();
    if (!url || !user) {
      setError("Enter both a URL and a user ID");
      return;
    }
    if (!isHttpUrl(url)) {
      setError("Enter a full URL starting with http:// or https://");
      return;
    }
    setLoading(true);
    const result = await shortUrl({ LongUrl: url, UserId: user });
    setLoading(false);
    if (result.ok) {
      setShortenedUrl(result.shortUrl);
    } else {
      setError(result.error);
    }
  };

  const handleCopy = async () => {
    if (!shortenedUrl) return;
    try {
      await navigator.clipboard.writeText(shortenedUrl);
      setCopied(true);
    } catch {
      setError("Could not copy to clipboard");
    }
  };

  return (
    <>
      <div>
        <h1>URL Shortener</h1>
      </div>
      <form onSubmit={handleSubmit}>
        <input
          type="url"
          placeholder="Enter URL to be shortened"
          value={longUrl}
          onChange={(e) => setLongUrl(e.target.value)}
        />
        <br />
        <input
          type="text"
          placeholder="Enter user ID"
          value={userId}
          onChange={(e) => setUserId(e.target.value)}
        />
        <br />
        <button type="submit" disabled={loading} style={{ padding: "10px 20px" }}>
          {loading ? "Shortening…" : "Shorten URL"}
        </button>
      </form>
      {shortenedUrl && (
        <p>
          Shortened URL : <a href={shortenedUrl}>{shortenedUrl}</a>{" "}
          <button type="button" onClick={handleCopy}>
            {copied ? "Copied!" : "Copy"}
          </button>
        </p>
      )}
      {error && <p style={{ color: "red" }}>{error}</p>}
    </>
  );
}

export default App;
