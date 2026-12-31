"use client";

import { ChevronLeft, ChevronRight, Film, ImagePlus, Play, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import { checkMediaFile, type MediaKind, type MediaRules, readMp4Info, rulesHint } from "./marketplace-media";

/** A file picked in the browser; it stays in memory until sent to the marketplace. */
export type PickedMedia = { id: string; file: File; preview: string; error: string | null; seconds?: number };

let seq = 0;

/** Re-checks picked files against new rules (the selected marketplaces changed). */
export async function recheckMedia(
  items: PickedMedia[],
  kind: MediaKind,
  rules: MediaRules | null,
  t: (id: string, en: string, params?: Record<string, string | number>) => string,
): Promise<PickedMedia[]> {
  if (!rules) return items.map((it) => ({ ...it, error: null }));
  return Promise.all(items.map(async (it) => ({ ...it, error: await checkMediaFile(it.file, kind, rules, t) })));
}

/**
 * Picks product images, a product video or a variant image. Each file is
 * checked against the rules of the selected marketplaces; a file that breaks
 * them shows why and blocks saving until it is replaced.
 */
export function MediaPicker({
  kind,
  max,
  items,
  onChange,
  rules,
  emptyRulesText,
  compact = false,
  hideRules = false,
  label,
}: {
  kind: MediaKind;
  max: number;
  items: PickedMedia[];
  onChange: (next: PickedMedia[]) => void;
  rules: MediaRules | null;
  emptyRulesText: string;
  compact?: boolean;
  /** Hides the rules line; files are still checked and their errors shown. */
  hideRules?: boolean;
  label: string;
}) {
  const { t } = useLocale();
  const input = useRef<HTMLInputElement>(null);
  const latest = useRef(items);
  latest.current = items;
  const [viewing, setViewing] = useState<number | null>(null);

  // Previews are object URLs: release them when the picker goes away.
  useEffect(() => () => latest.current.forEach((it) => URL.revokeObjectURL(it.preview)), []);

  async function add(files: FileList | null) {
    if (!files || files.length === 0) return;
    const room = Math.max(0, max - items.length);
    const picked = await Promise.all(
      [...files].slice(0, room).map(async (file) => ({
        id: `m-${Date.now()}-${++seq}`,
        file,
        preview: URL.createObjectURL(file),
        error: rules ? await checkMediaFile(file, kind, rules, t) : null,
        // Read from the MP4/MOV header so the tile can show it without decoding the video.
        seconds: kind === "VIDEO" ? readMp4Info(await file.arrayBuffer())?.seconds : undefined,
      })),
    );
    onChange([...latest.current, ...picked]);
    if (input.current) input.current.value = "";
  }

  function remove(id: string) {
    const it = items.find((x) => x.id === id);
    if (it) URL.revokeObjectURL(it.preview);
    onChange(items.filter((x) => x.id !== id));
  }

  const accept = rules?.formats.join(",") || (kind === "IMAGE" ? "image/jpeg,image/png" : "video/mp4,video/quicktime");
  const size = compact ? "h-14 w-14" : "h-20 w-20";

  return (
    <div>
      <div className="flex flex-wrap items-start gap-2">
        {items.map((it, idx) => (
          <div key={it.id} className="relative">
            <button
              type="button"
              onClick={() => setViewing(idx)}
              aria-label={kind === "IMAGE" ? t("Lihat {name}", "View {name}", { name: it.file.name }) : t("Putar {name}", "Play {name}", { name: it.file.name })}
              className={cn(
                "group relative block cursor-zoom-in overflow-hidden rounded-lg border",
                kind === "VIDEO" ? "bg-[#0F172A]" : "bg-[#F8FAFC]",
                size,
                it.error ? "border-[#F87171] ring-2 ring-[#FECACA]" : "border-[#E2E8F0]",
              )}
              title={it.error ?? it.file.name}
            >
              {kind === "IMAGE" ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img src={it.preview} alt={it.file.name} className="h-full w-full object-cover" />
              ) : (
                <>
                  {/* "#t=0.1" asks for the first frame; the overlay stays visible when the browser cannot decode it. */}
                  <video src={`${it.preview}#t=0.1`} preload="metadata" muted playsInline className="h-full w-full object-cover" />
                  <span className="pointer-events-none absolute inset-0 flex items-center justify-center">
                    <span className="flex h-7 w-7 items-center justify-center rounded-full bg-white/85 text-[#0F172A] shadow transition group-hover:scale-110">
                      <Play className="ml-0.5 h-3.5 w-3.5 fill-current" />
                    </span>
                  </span>
                  <span className="pointer-events-none absolute inset-x-0 bottom-0 flex items-center gap-1 bg-gradient-to-t from-black/70 to-transparent px-1.5 pt-3 pb-1 text-[10px] font-semibold text-white">
                    <Film className="h-3 w-3" />
                    {it.seconds ? `${Math.floor(it.seconds / 60)}:${String(Math.round(it.seconds % 60)).padStart(2, "0")}` : t("Video", "Video")}
                  </span>
                </>
              )}
            </button>
            {kind === "IMAGE" && idx === 0 && !compact && max > 1 && (
              <span className="absolute bottom-1 left-1 rounded bg-[#007AFF] px-1 text-[9px] font-bold text-white">{t("Utama", "Cover")}</span>
            )}
            <button
              type="button"
              onClick={() => remove(it.id)}
              aria-label={t("Hapus {name}", "Remove {name}", { name: it.file.name })}
              className="absolute -top-1.5 -right-1.5 inline-flex h-5 w-5 items-center justify-center rounded-full bg-[#0F172A] text-white shadow hover:bg-[#DC2626]"
            >
              <X className="h-3 w-3" />
            </button>
          </div>
        ))}
        {items.length < max && (
          <button
            type="button"
            onClick={() => input.current?.click()}
            className={cn(
              "flex flex-col items-center justify-center gap-0.5 rounded-lg border border-dashed border-[#93C5FD] bg-[#F0F9FF] text-[10.5px] font-semibold text-[#0369A1] hover:bg-[#E0F2FE]",
              size,
            )}
            aria-label={label}
            title={rules ? rulesHint(rules, kind, t) : undefined}
          >
            {kind === "IMAGE" ? <ImagePlus className="h-4 w-4" /> : <Film className="h-4 w-4" />}
            {!compact && <span>{kind === "IMAGE" ? `${items.length}/${max}` : t("Video", "Video")}</span>}
          </button>
        )}
        <input ref={input} type="file" accept={accept} multiple={max > 1} className="hidden" onChange={(e) => void add(e.target.files)} />
      </div>
      {!hideRules && <p className="mt-1 text-[11px] text-[#64748B]">{rules ? rulesHint(rules, kind, t) : emptyRulesText}</p>}
      {viewing !== null && items[viewing] && (
        <MediaLightbox items={items} index={viewing} kind={kind} onIndex={setViewing} onClose={() => setViewing(null)} />
      )}
      {items.some((it) => it.error) && (
        <ul className="mt-1 space-y-0.5">
          {items
            .filter((it) => it.error)
            .map((it) => (
              <li key={it.id} className="text-[11px] font-semibold text-[#B91C1C]">
                {it.file.name}: {it.error}
              </li>
            ))}
        </ul>
      )}
    </div>
  );
}

/** Full-size view of the picked photos (browsable) or the video (played with controls). */
function MediaLightbox({
  items,
  index,
  kind,
  onIndex,
  onClose,
}: {
  items: PickedMedia[];
  index: number;
  kind: MediaKind;
  onIndex: (i: number) => void;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const [failed, setFailed] = useState(false);
  const it = items[index];
  const many = kind === "IMAGE" && items.length > 1;
  const go = (d: number) => {
    setFailed(false);
    onIndex((index + d + items.length) % items.length);
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
      if (many && e.key === "ArrowRight") go(1);
      if (many && e.key === "ArrowLeft") go(-1);
    };
    window.addEventListener("keydown", onKey);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
    };
  });

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={it.file.name}
      className="fixed inset-0 z-[100] flex items-center justify-center bg-black/80 p-4"
      onClick={onClose}
    >
      <div className="relative flex max-h-full max-w-5xl flex-col items-center" onClick={(e) => e.stopPropagation()}>
        <button
          type="button"
          onClick={onClose}
          aria-label={t("Tutup", "Close")}
          className="absolute -top-2 -right-2 z-10 inline-flex h-8 w-8 items-center justify-center rounded-full bg-white text-[#0F172A] shadow hover:bg-[#F1F5F9]"
        >
          <X className="h-4 w-4" />
        </button>
        {kind === "IMAGE" ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={it.preview} alt={it.file.name} className="max-h-[80vh] max-w-full rounded-lg object-contain" />
        ) : failed ? (
          <div className="flex h-64 w-[min(90vw,560px)] flex-col items-center justify-center gap-2 rounded-lg bg-[#0F172A] px-6 text-center text-white">
            <Film className="h-8 w-8 text-[#94A3B8]" />
            <p className="text-[13px] font-semibold">{t("Browser ini tidak bisa memutar video ini.", "This browser cannot play this video.")}</p>
            <p className="text-[12px] text-[#CBD5E1]">
              {t(
                "File tetap valid dan akan diunggah ke marketplace. Coba putar di Chrome atau Safari.",
                "The file is still valid and will be uploaded to the marketplace. Try playing it in Chrome or Safari.",
              )}
            </p>
          </div>
        ) : (
          <video
            key={it.id}
            src={it.preview}
            controls
            autoPlay
            playsInline
            onError={() => setFailed(true)}
            className="max-h-[80vh] max-w-full rounded-lg bg-black"
          />
        )}
        <p className="mt-2 max-w-full truncate text-[12px] text-white/80">
          {it.file.name}
          {many ? ` · ${index + 1}/${items.length}` : ""}
        </p>
        {many && (
          <>
            <button
              type="button"
              onClick={() => go(-1)}
              aria-label={t("Foto sebelumnya", "Previous photo")}
              className="absolute top-1/2 -left-12 hidden h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-white/90 text-[#0F172A] hover:bg-white sm:inline-flex"
            >
              <ChevronLeft className="h-5 w-5" />
            </button>
            <button
              type="button"
              onClick={() => go(1)}
              aria-label={t("Foto berikutnya", "Next photo")}
              className="absolute top-1/2 -right-12 hidden h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-white/90 text-[#0F172A] hover:bg-white sm:inline-flex"
            >
              <ChevronRight className="h-5 w-5" />
            </button>
          </>
        )}
      </div>
    </div>
  );
}
