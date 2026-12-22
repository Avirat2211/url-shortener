import { type CSSProperties, useEffect, useMemo, useState } from "react";
import { pairCharacters } from "@/lib/collapse";

// More characters than this never fit on the line, so they aren't animated.
const MAX_CELLS = 72;
const HOLD_MS = 280;
const STAGGER_MS = 260;
const CELL_MS = 520; // keep in step with collapse-width in index.css
const TOTAL_MS = HOLD_MS + STAGGER_MS + CELL_MS;

const prefersReducedMotion = () =>
  window.matchMedia("(prefers-reduced-motion: reduce)").matches;

interface Props {
  longUrl: string;
  shortUrl: string;
}

/**
 * Shows shortUrl, arriving by collapsing longUrl into it. Give it a `key` that
 * changes per result so the animation restarts.
 */
export function CollapsingUrl({ longUrl, shortUrl }: Props) {
  const [done, setDone] = useState(prefersReducedMotion);

  useEffect(() => {
    if (done) return;
    const timer = setTimeout(() => setDone(true), TOTAL_MS);
    return () => clearTimeout(timer);
  }, [done]);

  const cells = useMemo(
    () => pairCharacters(longUrl.slice(0, MAX_CELLS), shortUrl),
    [longUrl, shortUrl],
  );

  const codeStart = shortUrl.lastIndexOf("/") + 1;

  // Size the text so the whole short URL fits on one line (0.6em per character).
  const style = {
    fontSize: `clamp(0.875rem, calc(100cqi / ${shortUrl.length * 0.605}), 1.5rem)`,
  };

  return (
    <div className="@container">
      <div className="font-mono leading-normal" style={style}>
        {done ? (
          <a
            href={shortUrl}
            target="_blank"
            rel="noreferrer"
            className="break-all underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-4"
          >
            {shortUrl.slice(0, codeStart)}
            <span className="text-primary">{shortUrl.slice(codeStart)}</span>
          </a>
        ) : (
          <div aria-hidden className="flex overflow-hidden whitespace-pre">
            {cells.map((cell, i) => (
              <span
                key={i}
                className="collapse-cell"
                style={
                  {
                    "--from-width": cell.from ? "1ch" : "0ch",
                    "--to-width": cell.to ? "1ch" : "0ch",
                    "--delay": `${HOLD_MS + (i / cells.length) * STAGGER_MS}ms`,
                  } as CSSProperties
                }
              >
                <span className="from text-muted-foreground">{cell.from}</span>
                <span className={cell.toIndex >= codeStart ? "to text-primary" : "to"}>
                  {cell.to}
                </span>
              </span>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
