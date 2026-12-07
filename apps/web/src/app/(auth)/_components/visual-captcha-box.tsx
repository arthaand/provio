"use client";

import { Check, RefreshCw, ShieldCheck } from "lucide-react";
import { useEffect, useState } from "react";
import { cn } from "@/lib/utils/format";

export type CaptchaChallengeData = {
  token: string;
  target_emoji: string;
  target_label: string;
  tiles: { emoji: string }[];
  expires_in: number;
};

export function VisualCaptchaBox({
  nonce,
  picked,
  onTogglePick,
  onRefresh,
  onLoaded,
  errorMessage,
  shake,
  disabled,
}: {
  nonce: number;
  picked: number[];
  onTogglePick: (idx: number) => void;
  onRefresh: () => void;
  onLoaded: (challenge: CaptchaChallengeData | null) => void;
  errorMessage?: string | null;
  shake?: boolean;
  disabled?: boolean;
}) {
  const [challenge, setChallenge] = useState<CaptchaChallengeData | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setLoadErr(null);
    setChallenge(null);

    fetch("/api/v1/auth/captcha", { cache: "no-store" })
      .then((res) => (res.ok ? (res.json() as Promise<CaptchaChallengeData>) : null))
      .then((data) => {
        if (cancelled) return;
        if (data?.token && Array.isArray(data.tiles)) {
          setChallenge(data);
          onLoaded(data);
        } else {
          setChallenge(null);
          onLoaded(null);
          setLoadErr("Tantangan gagal dimuat. Klik tombol muat ulang untuk mencoba lagi.");
        }
      })
      .catch(() => {
        if (cancelled) return;
        setChallenge(null);
        onLoaded(null);
        setLoadErr("Tantangan gagal dimuat. Klik tombol muat ulang untuk mencoba lagi.");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [nonce]);

  const msg = errorMessage || loadErr;

  return (
    <div
      role="region"
      aria-label="Verifikasi keamanan CAPTCHA"
      className={cn(
        "rounded-xl border border-[#BFDBFE] bg-[#F8FAFF] p-3 transition",
        shake && "animate-pulse border-[#FCA5A5] bg-[#FEF2F2]/70",
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 rounded-full bg-[#EFF6FF] px-2.5 py-0.5 text-[11px] font-bold text-[#1D4ED8]">
          <ShieldCheck className="h-3.5 w-3.5" />
          <span>Verifikasi Keamanan</span>
        </span>
        <button
          type="button"
          onClick={onRefresh}
          disabled={disabled || loading}
          title="Ganti tantangan CAPTCHA"
          aria-label="Ganti tantangan CAPTCHA"
          className="inline-flex h-7 w-7 items-center justify-center rounded-lg border border-[#DCE3EE] bg-white text-[#475569] transition hover:bg-[#F1F5F9] hover:text-[#0F172A] disabled:opacity-50"
        >
          <RefreshCw className={cn("h-3.5 w-3.5", loading && "animate-spin")} />
        </button>
      </div>

      <p className="mt-2 text-center text-[12.5px] text-[#1E293B]" aria-live="polite">
        {challenge ? (
          <>
            Ketuk semua{" "}
            <span className="inline-block rounded-md bg-white px-1.5 py-0.5 text-[15px] shadow-2xs">
              {challenge.target_emoji}
            </span>{" "}
            <strong className="font-bold text-[#0F172A]">{challenge.target_label}</strong>
          </>
        ) : (
          <span className="text-[#64748B]">Menyiapkan tantangan keamanan...</span>
        )}
      </p>

      <div
        role="group"
        aria-label="Pilih gambar yang sesuai"
        className="mt-2.5 grid grid-cols-3 gap-1.5"
      >
        {(challenge?.tiles ?? Array.from({ length: 9 }, () => null)).map((tile, idx) => {
          const selected = picked.includes(idx);
          return (
            <button
              key={`${challenge?.token ?? "loading"}-${idx}`}
              type="button"
              disabled={!tile || disabled}
              aria-pressed={selected}
              aria-label={tile ? `Kotak ${idx + 1}` : "Memuat kotak"}
              onClick={() => tile && onTogglePick(idx)}
              className={cn(
                "relative flex h-12 items-center justify-center rounded-xl border text-[22px] transition select-none",
                !tile && "animate-pulse border-[#E2E8F0] bg-[#F1F5F9]",
                tile && !selected && "border-[#DCE3EE] bg-white hover:border-[#93C5FD] hover:bg-[#F0F7FF]",
                selected && "border-[#007AFF] bg-[#EFF6FF] ring-2 ring-[#007AFF]/25",
                disabled && "cursor-not-allowed opacity-60",
              )}
            >
              {tile && <span>{tile.emoji}</span>}
              {selected && (
                <span
                  aria-hidden="true"
                  className="absolute top-1 right-1 flex h-4 w-4 items-center justify-center rounded-full bg-[#007AFF] text-white"
                >
                  <Check className="h-2.5 w-2.5" strokeWidth={3} />
                </span>
              )}
            </button>
          );
        })}
      </div>

      <p
        aria-live="polite"
        className={cn(
          "mt-2 text-center text-[11.5px]",
          msg ? "font-semibold text-[#DC2626]" : "text-[#64748B]",
        )}
      >
        {msg ||
          (picked.length > 0
            ? `${picked.length} kotak dipilih — lanjutkan setelah semua sesuai`
            : "Pilih semua kotak yang cocok untuk melanjutkan")}
      </p>
    </div>
  );
}
