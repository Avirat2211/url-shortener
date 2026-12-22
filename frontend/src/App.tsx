import { useCallback, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { toast } from "sonner";
import { getMe, logOut, type User } from "@/api";
import { AuthDialog } from "@/components/auth-dialog";
import { Button } from "@/components/ui/button";
import { Toaster } from "@/components/ui/sonner";
import { useRoute } from "@/lib/route";
import { HomePage } from "@/pages/home";
import { LinksPage } from "@/pages/links";

function App() {
  const route = useRoute();
  // undefined until the server says whether this browser has a session.
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const mainRef = useRef<HTMLElement>(null);

  useEffect(() => {
    void getMe().then((me) => setUser(me.ok ? me.data.user : null));
  }, []);

  useEffect(() => {
    document.title = route === "/links" ? "My links · URL Shortener" : "URL Shortener";
  }, [route]);

  // For when the focused control disappears, like "Sign in" after signing in.
  // An open dialog traps focus, so callers must first remove it with flushSync.
  const focusMain = () => mainRef.current?.focus();

  const handleSignedIn = (signedIn: User) => {
    flushSync(() => setUser(signedIn));
    focusMain();
  };

  const handleSessionExpired = useCallback(() => setUser(null), []);

  const handleSignOut = async () => {
    const response = await logOut();
    if (!response.ok) {
      toast.error(`You're still signed in. ${response.error}`);
      return;
    }
    setUser(null);
    location.hash = "#/";
    toast.success("Signed out");
  };

  return (
    <div className="mx-auto min-h-dvh max-w-3xl px-5 pb-16 sm:px-8">
      <header className="flex h-18 items-center justify-between gap-2">
        <a
          href="#/"
          className="flex items-center gap-2.5 rounded-sm text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-4"
        >
          <img src="/icon.svg" alt="" className="size-6" />
          URL Shortener
        </a>
        {user === null && (
          <AuthDialog
            trigger={
              <Button variant="secondary" size="sm">
                Sign in
              </Button>
            }
            onSignedIn={handleSignedIn}
          />
        )}
        {user && (
          <nav aria-label="Account" className="-mr-3 flex">
            <Button variant="ghost" size="sm" asChild>
              <a href="#/links" aria-current={route === "/links" ? "page" : undefined}>
                My links
              </a>
            </Button>
            <Button variant="ghost" size="sm" onClick={handleSignOut}>
              Sign out
            </Button>
          </nav>
        )}
      </header>

      <main ref={mainRef} tabIndex={-1} className="outline-none">
        {route === "/" && <HomePage onSessionExpired={handleSessionExpired} />}
        {route === "/links" && user !== undefined && (
          <LinksPage
            user={user}
            onSignedIn={handleSignedIn}
            onSessionExpired={handleSessionExpired}
            onLinkDeleted={focusMain}
          />
        )}
      </main>
      <Toaster />
    </div>
  );
}

export default App;
