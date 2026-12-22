import { cn } from "cn";

interface Props {
  url: string;
  /** Leave out "https://" where space is tight. */
  hideScheme?: boolean;
  className?: string;
}

/** A short URL as a link, with its code in the accent colour. */
export function ShortLink({ url, hideScheme = false, className }: Props) {
  const start = hideScheme ? url.indexOf("://") + 3 : 0;
  const codeStart = url.lastIndexOf("/") + 1;
  return (
    <a
      href={url}
      target="_blank"
      rel="noreferrer"
      className={cn(
        "font-mono break-all underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-4",
        className,
      )}
    >
      {url.slice(start, codeStart)}
      <span className="text-primary">{url.slice(codeStart)}</span>
    </a>
  );
}
