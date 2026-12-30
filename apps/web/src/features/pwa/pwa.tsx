"use client";

import { Download, Share, WifiOff } from "lucide-react";
import { useEffect, useState, useSyncExternalStore } from "react";

type InstallPrompt = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
};

// The browser offers installing once, soon after loading and long before the menu
// with the button is opened, so the offer is kept here.
let offer: InstallPrompt | null = null;
const listeners = new Set<() => void>();
function setOffer(next: InstallPrompt | null) {
  offer = next;
  listeners.forEach((fn) => fn());
}
const subscribe = (fn: () => void) => {
  listeners.add(fn);
  return () => void listeners.delete(fn);
};

/** Registers the service worker, keeps the install offer and tells when the connection is gone. */
export function PwaRuntime() {
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    const onOffer = (e: Event) => {
      e.preventDefault(); // the button in the account menu asks instead
      setOffer(e as InstallPrompt);
    };
    const onInstalled = () => setOffer(null);
    const onNetwork = () => setOffline(!navigator.onLine);
    window.addEventListener("beforeinstallprompt", onOffer);
    window.addEventListener("appinstalled", onInstalled);
    window.addEventListener("online", onNetwork);
    window.addEventListener("offline", onNetwork);
    onNetwork();
    // Not while developing: there the server restarts often and nobody is offline.
    if (process.env.NODE_ENV === "production" && "serviceWorker" in navigator) {
      const workers = navigator.serviceWorker;
      // An earlier worker switched navigation preload on, which sent every sign-in callback
      // twice. Switch it off at once: register() may take seconds to update that worker.
      workers
        .getRegistration()
        .then((registration) => registration?.navigationPreload?.disable())
        .catch(() => {});
      workers
        .register("/sw.js", { updateViaCache: "none" })
        .then((registration) => registration.update())
        .catch(() => {});
    }
    return () => {
      window.removeEventListener("beforeinstallprompt", onOffer);
      window.removeEventListener("appinstalled", onInstalled);
      window.removeEventListener("online", onNetwork);
      window.removeEventListener("offline", onNetwork);
    };
  }, []);

  if (!offline) return null;
  return (
    <div
      role="status"
      className="pointer-events-none fixed inset-x-0 bottom-4 z-[70] flex justify-center px-4"
    >
      <p className="flex items-center gap-2 rounded-xl bg-[#1D1D1F] px-4 py-2.5 text-[13px] font-medium text-white shadow-xl">
        <WifiOff className="h-4 w-4 shrink-0" aria-hidden="true" />
        Tidak ada koneksi. Data di layar mungkin tidak terbaru.
      </p>
    </div>
  );
}

/** "Pasang aplikasi" for a menu; nothing when PROViO is installed or cannot be. */
export function InstallAppItem({
  label = "Pasang aplikasi",
  buttonClassName = "flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]",
  hintClassName = "px-3 pb-2 text-[12px] leading-relaxed text-[#475569]",
}: { label?: string; buttonClassName?: string; hintClassName?: string } = {}) {
  const prompt = useSyncExternalStore(
    subscribe,
    () => offer,
    () => null,
  );
  const [ios, setIos] = useState(false);
  const [steps, setSteps] = useState(false);

  useEffect(() => {
    const installed =
      window.matchMedia("(display-mode: standalone)").matches ||
      (navigator as { standalone?: boolean }).standalone === true;
    // iPadOS calls itself a Mac; only its touch points give it away.
    const apple =
      /iPhone|iPad|iPod/.test(navigator.userAgent) ||
      (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
    setIos(apple && !installed);
  }, []);

  if (!prompt && !ios) return null;

  async function install() {
    if (!prompt) return setSteps((v) => !v);
    await prompt.prompt();
    await prompt.userChoice;
    setOffer(null); // an offer can be used once
  }

  return (
    <div>
      <button
        type="button"
        onClick={install}
        aria-expanded={prompt ? undefined : steps}
        className={buttonClassName}
      >
        <Download className="h-4 w-4 shrink-0 text-[#007AFF]" />
        <span>{label}</span>
      </button>
      {steps && !prompt && (
        <p className={hintClassName}>
          Di Safari, ketuk{" "}
          <Share
            className="inline h-3.5 w-3.5 align-text-bottom"
            aria-label="ikon Bagikan"
          />{" "}
          lalu pilih <strong>Tambah ke Layar Utama</strong>.
        </p>
      )}
    </div>
  );
}
