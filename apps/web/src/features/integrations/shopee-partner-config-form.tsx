"use client";

import { Check, Copy, Eye, EyeOff, FlaskConical, Loader2, Lock, ShieldCheck, Store } from "lucide-react";
import { useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export type ShopeeEnv = "PRODUCTION" | "STAGING";

type KeyField = { id: string; setId: (v: string) => void; key: string; setKey: (v: string) => void };

/**
 * Form for the Shopee Partner ID & Partner Key: pick Live or Test, fill that pair (the other pair is optional,
 * folded away), and see where Shopee will send the seller back. Keys are write-only: saved keys show as "saved".
 */
export function ShopeePartnerConfigForm({
  env,
  setEnv,
  live,
  test,
  liveSaved,
  testSaved,
  callbackUrl,
  saving,
  onSubmit,
  onCancel,
}: {
  env: ShopeeEnv;
  setEnv: (v: ShopeeEnv) => void;
  live: KeyField;
  test: KeyField;
  liveSaved: { configured: boolean; version?: number };
  testSaved: { configured: boolean; version?: number };
  callbackUrl: string;
  saving: boolean;
  onSubmit: (e: React.FormEvent) => void;
  onCancel: () => void;
}) {
  const { t } = useLocale();
  const [showOther, setShowOther] = useState(false);
  const [copied, setCopied] = useState(false);

  const envCards: { value: ShopeeEnv; icon: React.ReactNode; title: string; desc: string; saved: boolean }[] = [
    {
      value: "PRODUCTION",
      icon: <Store className="h-4 w-4" />,
      title: t("Live", "Live"),
      desc: t("Untuk toko Shopee sungguhan", "For real Shopee shops"),
      saved: liveSaved.configured,
    },
    {
      value: "STAGING",
      icon: <FlaskConical className="h-4 w-4" />,
      title: t("Test (Sandbox)", "Test (Sandbox)"),
      desc: t("Untuk uji coba, tanpa pesanan asli", "For trials, no real orders"),
      saved: testSaved.configured,
    },
  ];

  const active = env === "PRODUCTION" ? live : test;
  const activeSaved = env === "PRODUCTION" ? liveSaved : testSaved;
  const other = env === "PRODUCTION" ? test : live;
  const otherSaved = env === "PRODUCTION" ? testSaved : liveSaved;
  const otherLabel = env === "PRODUCTION" ? t("Test (Sandbox)", "Test (Sandbox)") : t("Live", "Live");

  return (
    <form onSubmit={onSubmit} className="space-y-4">
      <div>
        <p className="mb-1.5 text-[12px] font-semibold text-[#334155]">{t("1. Pilih mode", "1. Choose a mode")}</p>
        <div className="grid grid-cols-2 gap-2" role="radiogroup">
          {envCards.map((c) => {
            const on = env === c.value;
            return (
              <button
                key={c.value}
                type="button"
                role="radio"
                aria-checked={on}
                onClick={() => setEnv(c.value)}
                className={cn(
                  "relative flex flex-col items-start gap-1 rounded-xl border p-3 text-left transition",
                  on ? "border-[#EE4D2D] bg-[#FFF5F1] ring-2 ring-[#EE4D2D]/15" : "border-[#E2E8F0] bg-white hover:bg-[#F8FAFC]",
                )}
              >
                <span className="flex items-center gap-1.5">
                  <span
                    className={cn(
                      "flex h-7 w-7 items-center justify-center rounded-lg",
                      on ? "bg-[#EE4D2D] text-white" : "bg-[#F1F5F9] text-[#64748B]",
                    )}
                  >
                    {c.icon}
                  </span>
                  <span className="text-[13px] font-bold text-[#0F172A]">{c.title}</span>
                </span>
                <span className="text-[11.5px] text-[#64748B]">{c.desc}</span>
                {c.saved && (
                  <span className="absolute top-2 right-2 inline-flex items-center gap-0.5 rounded-full bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] font-semibold text-[#047857]">
                    <Check className="h-2.5 w-2.5" />
                    {t("Tersimpan", "Saved")}
                  </span>
                )}
              </button>
            );
          })}
        </div>
      </div>

      <div className="space-y-3 rounded-xl border border-[#E2E8F0] bg-white p-3.5">
        <p className="text-[12px] font-semibold text-[#334155]">
          {t("2. Isi Partner ID & Partner Key {mode}", "2. Enter the {mode} Partner ID & Partner Key", {
            mode: env === "PRODUCTION" ? "Live" : "Test",
          })}
        </p>
        <KeyInputs field={active} saved={activeSaved} required />
      </div>

      <div className="rounded-xl border border-dashed border-[#CBD5E1]">
        <button
          type="button"
          onClick={() => setShowOther((v) => !v)}
          className="flex w-full items-center justify-between px-3.5 py-2.5 text-left text-[12px] font-semibold text-[#475569]"
        >
          <span>
            {t("Isi juga kunci {mode} (opsional)", "Also enter the {mode} keys (optional)", { mode: otherLabel })}
            {otherSaved.configured && (
              <span className="ml-1.5 rounded-full bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] text-[#047857]">{t("Tersimpan", "Saved")}</span>
            )}
          </span>
          <span className="text-[#007AFF]">{showOther ? t("Tutup", "Hide") : t("Buka", "Show")}</span>
        </button>
        {showOther && (
          <div className="space-y-3 border-t border-[#F1F5F9] px-3.5 py-3">
            <KeyInputs field={other} saved={otherSaved} />
          </div>
        )}
      </div>

      <div className="rounded-xl bg-[#F8FAFC] px-3.5 py-2.5">
        <p className="text-[11px] font-semibold text-[#64748B]">
          {t("Alamat kembali setelah login Shopee", "Return address after Shopee sign-in")}
        </p>
        <div className="mt-1 flex items-center gap-2">
          <code className="min-w-0 flex-1 truncate font-mono text-[11.5px] text-[#0F172A]" title={callbackUrl}>
            {callbackUrl}
          </code>
          <button
            type="button"
            onClick={() => {
              void navigator.clipboard?.writeText(callbackUrl).then(() => {
                setCopied(true);
                window.setTimeout(() => setCopied(false), 1500);
              });
            }}
            className="inline-flex shrink-0 items-center gap-1 rounded-md border border-[#E2E8F0] bg-white px-1.5 py-1 text-[11px] font-semibold text-[#475569] hover:bg-white/60"
          >
            {copied ? <Check className="h-3 w-3 text-[#059669]" /> : <Copy className="h-3 w-3" />}
            {copied ? t("Tersalin", "Copied") : t("Salin", "Copy")}
          </button>
        </div>
        <p className="mt-1 text-[11px] text-[#94A3B8]">
          {t(
            "Domain ini harus sama dengan Redirect URL Domain di Shopee Open Platform.",
            "This domain must match the Redirect URL Domain in Shopee Open Platform.",
          )}
        </p>
      </div>

      <p className="flex items-start gap-1.5 text-[11.5px] text-[#64748B]">
        <Lock className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#059669]" />
        {t(
          "Partner Key disimpan terenkripsi dan tidak pernah ditampilkan lagi setelah disimpan.",
          "The Partner Key is stored encrypted and is never shown again after saving.",
        )}
      </p>

      <div className="grid grid-cols-[auto_1fr] gap-2">
        <button
          type="button"
          onClick={onCancel}
          disabled={saving}
          className="h-10 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[13px] font-semibold text-[#475569] hover:bg-[#F8FAFC] disabled:opacity-60"
        >
          {t("Batal", "Cancel")}
        </button>
        <button
          type="submit"
          disabled={saving}
          className="inline-flex h-10 items-center justify-center gap-2 rounded-xl bg-[#EE4D2D] text-[13px] font-semibold text-white hover:bg-[#D73211] disabled:opacity-60"
        >
          {saving ? <Loader2 className="h-4 w-4 animate-spin" /> : <ShieldCheck className="h-4 w-4" />}
          {saving ? t("Menyimpan...", "Saving...") : t("Simpan", "Save")}
        </button>
      </div>
    </form>
  );
}

function KeyInputs({ field, saved, required }: { field: KeyField; saved: { configured: boolean; version?: number }; required?: boolean }) {
  const { t } = useLocale();
  const [show, setShow] = useState(false);
  return (
    <>
      <div>
        <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">
          Partner ID {required && <span className="text-[#DC2626]">*</span>}
        </label>
        <input
          type="text"
          inputMode="numeric"
          pattern="[0-9]*"
          required={required}
          value={field.id}
          onChange={(e) => field.setId(e.target.value.replace(/\D/g, ""))}
          placeholder={t("Contoh: 2048447", "e.g. 2048447")}
          className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 font-mono text-[13px] focus:border-[#EE4D2D] focus:ring-4 focus:ring-[#EE4D2D]/10 focus:outline-none"
        />
      </div>
      <div>
        <label className="mb-1 flex items-center justify-between text-[12px] font-semibold text-[#0F172A]">
          <span>
            Partner Key {required && !saved.configured && <span className="text-[#DC2626]">*</span>}
          </span>
          {saved.configured && (
            <span className="inline-flex items-center gap-0.5 rounded-full bg-[#ECFDF5] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#047857]">
              <Lock className="h-2.5 w-2.5" />
              {t("Tersimpan (v{v})", "Saved (v{v})", { v: saved.version || 1 })}
            </span>
          )}
        </label>
        <div className="relative">
          <input
            type={show ? "text" : "password"}
            autoComplete="new-password"
            required={required && !saved.configured}
            value={field.key}
            onChange={(e) => field.setKey(e.target.value)}
            placeholder={
              saved.configured
                ? t("Kosongkan jika tidak ingin mengganti", "Leave empty to keep the saved key")
                : t("Tempel Partner Key dari Shopee", "Paste the Partner Key from Shopee")
            }
            className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pr-10 pl-3 font-mono text-[13px] focus:border-[#EE4D2D] focus:ring-4 focus:ring-[#EE4D2D]/10 focus:outline-none"
          />
          <button
            type="button"
            onClick={() => setShow((v) => !v)}
            aria-label={show ? t("Sembunyikan", "Hide") : t("Tampilkan", "Show")}
            className="absolute top-1/2 right-2 -translate-y-1/2 rounded-md p-1 text-[#94A3B8] hover:text-[#475569]"
          >
            {show ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
          </button>
        </div>
      </div>
    </>
  );
}
