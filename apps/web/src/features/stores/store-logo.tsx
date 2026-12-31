"use client";

import { ImagePlus, Loader2, Store, Trash2 } from "lucide-react";
import { useRef, useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

/** Store logo, or a store icon when there is none. */
export function StoreLogo({ src, alt, className, iconClassName }: { src?: string; alt: string; className?: string; iconClassName?: string }) {
  const [broken, setBroken] = useState(false);
  if (!src || broken) {
    return (
      <span className={cn("flex shrink-0 items-center justify-center", className)} aria-hidden>
        <Store className={cn("h-1/2 w-1/2", iconClassName)} />
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img src={src} alt={alt} onError={() => setBroken(true)} className={cn("shrink-0 object-cover", className)} />
  );
}

const MAX_SOURCE_BYTES = 5 * 1024 * 1024;
const MAX_SIDE = 256;

/** Reads an image file and returns a square-fitted data URL no larger than 256px (WebP, PNG fallback). */
async function resizeToDataUrl(file: File): Promise<string> {
  const url = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("decode"));
      el.src = url;
    });
    const scale = Math.min(1, MAX_SIDE / Math.max(img.naturalWidth, img.naturalHeight));
    const w = Math.max(1, Math.round(img.naturalWidth * scale));
    const h = Math.max(1, Math.round(img.naturalHeight * scale));
    const canvas = document.createElement("canvas");
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("canvas");
    ctx.drawImage(img, 0, 0, w, h);
    const webp = canvas.toDataURL("image/webp", 0.88);
    return webp.startsWith("data:image/webp") ? webp : canvas.toDataURL("image/png");
  } finally {
    URL.revokeObjectURL(url);
  }
}

/** Logo field for the create/edit store form: pick, preview, replace or remove. */
export function StoreLogoPicker({ value, onChange }: { value: string; onChange: (dataUrl: string) => void }) {
  const { t } = useLocale();
  const inputRef = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function pick(file: File | undefined) {
    if (!file) return;
    setError("");
    if (!/^image\/(png|jpeg|webp)$/.test(file.type)) {
      setError(t("Pilih gambar PNG, JPG, atau WebP.", "Choose a PNG, JPG or WebP image."));
      return;
    }
    if (file.size > MAX_SOURCE_BYTES) {
      setError(t("Ukuran gambar maksimal 5 MB.", "The image must be 5 MB or smaller."));
      return;
    }
    setBusy(true);
    try {
      onChange(await resizeToDataUrl(file));
    } catch {
      setError(t("Gambar tidak bisa dibaca. Coba file lain.", "Could not read the image. Try another file."));
    } finally {
      setBusy(false);
      if (inputRef.current) inputRef.current.value = "";
    }
  }

  return (
    <div className="flex items-center gap-3">
      <button
        type="button"
        onClick={() => inputRef.current?.click()}
        aria-label={value ? t("Ganti logo toko", "Change store logo") : t("Unggah logo toko", "Upload store logo")}
        className="group relative h-16 w-16 shrink-0 overflow-hidden rounded-2xl border-2 border-dashed border-[#CBD5E1] bg-[#F8FAFC] transition hover:border-[#2563EB]"
      >
        {value ? (
          <StoreLogo src={value} alt={t("Logo toko", "Store logo")} className="h-full w-full" />
        ) : (
          <span className="flex h-full w-full items-center justify-center text-[#94A3B8] group-hover:text-[#2563EB]">
            <ImagePlus className="h-6 w-6" />
          </span>
        )}
        {busy && (
          <span className="absolute inset-0 flex items-center justify-center bg-white/70">
            <Loader2 className="h-5 w-5 animate-spin text-[#2563EB]" />
          </span>
        )}
      </button>
      <div className="min-w-0">
        <p className="text-[12px] font-semibold text-[#334155]">{t("Logo toko", "Store logo")}</p>
        <p className="text-[11px] text-[#94A3B8]">{t("PNG, JPG, atau WebP · maks 5 MB · disarankan persegi", "PNG, JPG or WebP · max 5 MB · square works best")}</p>
        <div className="mt-1 flex items-center gap-2">
          <button
            type="button"
            onClick={() => inputRef.current?.click()}
            disabled={busy}
            className="text-[12px] font-semibold text-[#2563EB] hover:underline disabled:opacity-50"
          >
            {value ? t("Ganti", "Change") : t("Unggah logo", "Upload logo")}
          </button>
          {value && (
            <button
              type="button"
              onClick={() => onChange("")}
              disabled={busy}
              className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#DC2626] hover:underline disabled:opacity-50"
            >
              <Trash2 className="h-3 w-3" />
              {t("Hapus", "Remove")}
            </button>
          )}
        </div>
        {error && <p className="mt-0.5 text-[11px] font-medium text-[#DC2626]">{error}</p>}
      </div>
      <input
        ref={inputRef}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        className="hidden"
        onChange={(e) => void pick(e.target.files?.[0])}
      />
    </div>
  );
}
