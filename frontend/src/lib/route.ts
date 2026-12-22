import { useSyncExternalStore } from "react";

export type Route = "/" | "/links";

// Routes live in the URL hash, so any static host can serve the app without
// rewrite rules. Navigate with ordinary links: <a href="#/links">.
const read = (): Route => (location.hash === "#/links" ? "/links" : "/");

const subscribe = (onChange: () => void) => {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
};

export const useRoute = () => useSyncExternalStore(subscribe, read);
