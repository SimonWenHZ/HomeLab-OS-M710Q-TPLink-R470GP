import "./index.css";
// Chassis drawing styles must ship in the entry CSS: when they end up as a separate
// chunk stylesheet the browser never loads it, and the case loses its plugs and cables.
import "./components/n150.css";
import { reloadIfIdle, watchPageUpdates } from "./engine/pageUpdate";
import { bootLang } from "./i18n/boot";

window.addEventListener("vite:preloadError", (event) => {
  if (reloadIfIdle()) event.preventDefault();
});

watchPageUpdates();

// Texts are resolved while modules load, so the app may only be imported once the language is set.
void bootLang().then(() => import("./render"));

if (typeof window !== "undefined" && "serviceWorker" in navigator && window.isSecureContext) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch((err: unknown) => {
      if (!(err instanceof DOMException && err.name === "AbortError")) {
        console.warn("[main] SW register failed:", err);
      }
    });
  });
}
