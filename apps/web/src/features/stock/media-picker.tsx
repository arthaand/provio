"use client";

import { Film, ImagePlus, X } from "lucide-react";
import { useEffect, useRef } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import { checkMediaFile, type MediaKind, type MediaRules, rulesHint } from "./marketplace-media";

/** A file picked in the browser; it stays in memory until sent to the marketplace. */
export type PickedMedia = { id: string; file: File; preview: string; error: string | null };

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
  label,
}: {
  kind: MediaKind;
  max: number;
  items: PickedMedia[];
  onChange: (next: PickedMedia[]) => void;
  rules: MediaRules | null;
  emptyRulesText: string;
  compact?: boolean;
  label: string;
}) {
  const { t } = useLocale();
  const input = useRef<HTMLInputElement>(null);
  const latest = useRef(items);
  latest.current = items;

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
            <div
              className={cn(
                "overflow-hidden rounded-lg border bg-[#F8FAFC]",
                size,
                it.error ? "border-[#F87171] ring-2 ring-[#FECACA]" : "border-[#E2E8F0]",
              )}
              title={it.error ?? it.file.name}
            >
              {kind === "IMAGE" ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img src={it.preview} alt={it.file.name} className="h-full w-full object-cover" />
              ) : (
                <video src={it.preview} className="h-full w-full object-cover" muted />
              )}
            </div>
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
          >
            {kind === "IMAGE" ? <ImagePlus className="h-4 w-4" /> : <Film className="h-4 w-4" />}
            {!compact && <span>{kind === "IMAGE" ? `${items.length}/${max}` : t("Video", "Video")}</span>}
          </button>
        )}
        <input ref={input} type="file" accept={accept} multiple={max > 1} className="hidden" onChange={(e) => void add(e.target.files)} />
      </div>
      <p className="mt-1 text-[11px] text-[#64748B]">{rules ? rulesHint(rules, kind, t) : emptyRulesText}</p>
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
