"use client";

import { Download, EllipsisVertical, Share, WifiOff, X } from "lucide-react";
import { useEffect, useState, useSyncExternalStore } from "react";
import { useLocale } from "@/lib/i18n";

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

/** Whether the page runs as an installed app (standalone), and the device kind. */
export function useInstallState(): { installed: boolean; ios: boolean; mobile: boolean } {
  const [state, setState] = useState({ installed: true, ios: false, mobile: false });
  useEffect(() => {
    const installed =
      window.matchMedia("(display-mode: standalone)").matches ||
      (navigator as { standalone?: boolean }).standalone === true;
    // iPadOS calls itself a Mac; only its touch points give it away.
    const ios =
      /iPhone|iPad|iPod/.test(navigator.userAgent) ||
      (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
    const mobile = ios || /Android|Mobi/i.test(navigator.userAgent);
    setState({ installed, ios, mobile });
  }, []);
  return state;
}

/**
 * "Pasang aplikasi" for a menu; nothing when PROViO is installed or cannot be.
 * With `manualFallback`, a phone whose browser has not offered installing (yet)
 * still gets the button, with the browser-menu steps instead of the dialog.
 */
export function InstallAppItem({
  label = "Pasang aplikasi",
  buttonClassName = "flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]",
  hintClassName = "px-3 pb-2 text-[12px] leading-relaxed text-[#475569]",
  manualFallback = false,
}: { label?: string; buttonClassName?: string; hintClassName?: string; manualFallback?: boolean } = {}) {
  const { t } = useLocale();
  const prompt = useSyncExternalStore(
    subscribe,
    () => offer,
    () => null,
  );
  const { installed, ios: apple, mobile } = useInstallState();
  const ios = apple && !installed;
  const manual = manualFallback && mobile && !installed && !ios;
  const [steps, setSteps] = useState(false);

  if (installed || (!prompt && !ios && !manual)) return null;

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
      {steps && !prompt && ios && (
        <p className={hintClassName}>
          {t("Di Safari, ketuk", "In Safari, tap")}{" "}
          <Share
            className="inline h-3.5 w-3.5 align-text-bottom"
            aria-label={t("ikon Bagikan", "Share icon")}
          />{" "}
          {t("lalu pilih", "then choose")} <strong>{t("Tambah ke Layar Utama", "Add to Home Screen")}</strong>.
        </p>
      )}
      {steps && !prompt && !ios && (
        <p className={hintClassName}>
          {t("Buka menu browser", "Open the browser menu")}{" "}
          <EllipsisVertical className="inline h-3.5 w-3.5 align-text-bottom" aria-label={t("ikon menu", "menu icon")} />{" "}
          {t("lalu pilih", "then choose")} <strong>{t("Instal aplikasi", "Install app")}</strong>{" "}
          {t("atau", "or")} <strong>{t("Tambahkan ke layar utama", "Add to Home screen")}</strong>.
        </p>
      )}
    </div>
  );
}

/**
 * Phones, not installed yet: a card inviting to install the app of this area
 * (backoffice, affiliate portal). Closing it hides it on that device.
 */
export function MobileInstallBanner({
  title,
  body,
  installLabel,
  storageKey,
  icon,
  tone = "dark",
  className,
}: {
  title: string;
  body: string;
  installLabel: string;
  storageKey: string;
  icon: React.ReactNode;
  tone?: "dark" | "light";
  className?: string;
}) {
  const { t } = useLocale();
  const { installed, mobile } = useInstallState();
  const [hidden, setHidden] = useState(true);
  useEffect(() => {
    try {
      setHidden(window.localStorage.getItem(storageKey) === "1");
    } catch {
      setHidden(false);
    }
  }, [storageKey]);
  if (installed || !mobile || hidden) return null;
  function dismiss() {
    setHidden(true);
    try {
      window.localStorage.setItem(storageKey, "1");
    } catch {
      /* storage unavailable: hidden for this visit only */
    }
  }
  const dark = tone === "dark";
  return (
    <div
      className={
        "mb-4 flex items-start gap-3 rounded-2xl p-3.5 lg:hidden " +
        (dark
          ? "bg-gradient-to-br from-[#0f172a] to-[#1e293b] text-white shadow-[0_10px_24px_-14px_rgba(15,23,42,0.8)]"
          : "border border-blue-100 bg-gradient-to-br from-blue-50 to-white text-slate-900 shadow-sm") +
        (className ? " " + className : "")
      }
    >
      <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-[#5856d6] to-[#007aff] text-white">
        {icon}
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-[13.5px] font-semibold">{title}</p>
        <p className={"mt-0.5 text-[12px] leading-snug " + (dark ? "text-white/65" : "text-slate-500")}>{body}</p>
        <div className="-ml-3 mt-1">
          <InstallAppItem
            label={installLabel}
            buttonClassName={
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12.5px] font-semibold " +
              (dark ? "text-[#64b5ff] hover:bg-white/[0.08]" : "text-[#007aff] hover:bg-blue-100/60")
            }
            hintClassName={"px-3 pb-1 text-[12px] leading-relaxed " + (dark ? "text-white/75" : "text-slate-600")}
            manualFallback
          />
        </div>
      </div>
      <button
        type="button"
        onClick={dismiss}
        aria-label={t("Tutup", "Close")}
        className={"rounded-full p-1 " + (dark ? "text-white/50 hover:bg-white/10 hover:text-white" : "text-slate-400 hover:bg-slate-100 hover:text-slate-700")}
      >
        <X className="h-4 w-4" />
      </button>
    </div>
  );
}
