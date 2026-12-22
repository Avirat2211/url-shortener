import { useCallback, useEffect, useState } from "react";
import { CopyIcon, Trash2Icon } from "lucide-react";
import { flushSync } from "react-dom";
import { toast } from "sonner";
import { deleteLink, type Link, listLinks, type User } from "@/api";
import { AuthDialog } from "@/components/auth-dialog";
import { ShortLink } from "@/components/short-link";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { copyLink } from "@/lib/copy";

interface Props {
  /** null when signed out. */
  user: User | null;
  onSignedIn: (user: User) => void;
  onSessionExpired: () => void;
  onLinkDeleted: () => void;
}

export function LinksPage({ user, onSignedIn, onSessionExpired, onLinkDeleted }: Props) {
  return (
    <div className="pt-10 sm:pt-16">
      <h1 className="text-3xl font-semibold tracking-[-0.03em] sm:text-4xl">My links</h1>
      {user ? (
        <>
          <p className="mt-2 text-sm break-words text-muted-foreground">
            Signed in as {user.email}
          </p>
          <LinkList
            key={user.email}
            onSessionExpired={onSessionExpired}
            onDeleted={onLinkDeleted}
          />
        </>
      ) : (
        <>
          <p className="mt-3 text-muted-foreground">
            Sign in to see the links you've shortened with your account.
          </p>
          <AuthDialog
            trigger={<Button className="mt-6">Sign in</Button>}
            onSignedIn={onSignedIn}
          />
        </>
      )}
    </div>
  );
}

const formatDate = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format;

interface LinkListProps {
  onSessionExpired: () => void;
  onDeleted: () => void;
}

function LinkList({ onSessionExpired, onDeleted }: LinkListProps) {
  const [links, setLinks] = useState<Link[]>([]);
  const [next, setNext] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(
    async (before?: string, isStale?: () => boolean) => {
      setLoading(true);
      setError(null);
      const response = await listLinks(before);
      if (isStale?.()) return;
      setLoading(false);
      if (response.ok) {
        const page = response.data;
        setLinks((shown) => (before ? [...shown, ...page.links] : page.links));
        setNext(page.next);
      } else if (response.status === 401) {
        onSessionExpired();
      } else {
        setError(response.error);
      }
    },
    [onSessionExpired],
  );

  useEffect(() => {
    let stale = false;
    void load(undefined, () => stale);
    return () => {
      stale = true;
    };
  }, [load]);

  const isEmpty = !loading && !error && links.length === 0;
  return (
    <>
      {isEmpty && (
        <p className="mt-8 border-t pt-8 text-muted-foreground">
          No links yet.{" "}
          <a
            href="#/"
            className="font-medium text-foreground underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2"
          >
            Shorten your first one
          </a>
          .
        </p>
      )}

      {links.length > 0 && (
        <ul className="mt-8 divide-y border-y">
          {links.map((link) => (
            <li key={link.code} className="flex items-center gap-2 py-4">
              <div className="min-w-0 flex-1">
                <ShortLink url={link.short_url} hideScheme className="text-sm sm:text-base" />
                <p className="mt-1 truncate text-sm text-muted-foreground" title={link.long_url}>
                  {link.long_url}
                </p>
                <time
                  dateTime={link.created_at}
                  className="mt-1 block text-sm text-muted-foreground sm:hidden"
                >
                  {formatDate(new Date(link.created_at))}
                </time>
              </div>
              <time
                dateTime={link.created_at}
                className="hidden px-3 text-sm whitespace-nowrap text-muted-foreground tabular-nums sm:block"
              >
                {formatDate(new Date(link.created_at))}
              </time>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Copy ${link.short_url}`}
                onClick={() => copyLink(link.short_url)}
              >
                <CopyIcon />
              </Button>
              <DeleteButton
                link={link}
                onSessionExpired={onSessionExpired}
                onDeleted={() => {
                  flushSync(() => {
                    setLinks((shown) => shown.filter((l) => l.code !== link.code));
                  });
                  toast.success("Link deleted");
                  onDeleted();
                }}
              />
            </li>
          ))}
        </ul>
      )}

      {loading && (
        <p role="status" className="mt-8 flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner /> Loading links
        </p>
      )}
      {error && (
        <div className="mt-8">
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
          <Button
            variant="secondary"
            className="mt-4"
            onClick={() => load(links.length > 0 && next ? next : undefined)}
          >
            Try again
          </Button>
        </div>
      )}
      {!loading && !error && next && (
        <Button variant="secondary" className="mt-6" onClick={() => load(next)}>
          Show more
        </Button>
      )}
    </>
  );
}

interface DeleteButtonProps {
  link: Link;
  onDeleted: () => void;
  onSessionExpired: () => void;
}

function DeleteButton({ link, onDeleted, onSessionExpired }: DeleteButtonProps) {
  const [open, setOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const handleDelete = async () => {
    setDeleting(true);
    const response = await deleteLink(link.code);
    setDeleting(false);
    // 404 means it is already gone, for example deleted in another tab.
    if (response.ok || response.status === 404) {
      onDeleted();
    } else if (response.status === 401) {
      onSessionExpired();
    } else {
      toast.error(response.error);
    }
  };

  return (
    <AlertDialog open={open} onOpenChange={(next) => !deleting && setOpen(next)}>
      <AlertDialogTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={`Delete ${link.short_url}`}>
          <Trash2Icon />
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogTitle>Delete this link?</AlertDialogTitle>
        <AlertDialogDescription>
          <span className="font-mono break-all text-foreground">{link.short_url}</span> will stop
          working for everyone who has it. You can't undo this or get the same short link back.
        </AlertDialogDescription>
        <div className="mt-6 flex justify-end gap-3">
          <AlertDialogCancel disabled={deleting}>Cancel</AlertDialogCancel>
          <Button variant="destructive" disabled={deleting} onClick={handleDelete}>
            {deleting && <Spinner />}
            Delete link
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
