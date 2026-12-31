import { api } from "@/lib/api/client";

/**
 * Product media rules of the marketplaces, the same values as
 * services/api/internal/application/channelintegration/marketplace_media.go.
 * Files are checked in the browser against every selected marketplace, then
 * sent straight to one marketplace: PROViO stores only the returned URL.
 */
export type MediaKind = "IMAGE" | "VIDEO";
export type MarketplaceChannel = "SHOPEE" | "TIKTOK_SHOP";

export type MediaRules = {
  formats: string[]; // MIME types
  maxBytes: number;
  minSide: number; // px (images)
  maxSide: number; // px; for videos the largest side
  minSeconds: number; // videos
  maxSeconds: number; // videos
  unsupported?: boolean;
};

const MB = 1024 * 1024;

export const MEDIA_RULES: Record<MarketplaceChannel, Record<MediaKind, MediaRules>> = {
  SHOPEE: {
    IMAGE: { formats: ["image/jpeg", "image/png"], maxBytes: 2 * MB, minSide: 500, maxSide: 5000, minSeconds: 0, maxSeconds: 0 },
    VIDEO: { formats: ["video/mp4", "video/quicktime"], maxBytes: 30 * MB, minSide: 0, maxSide: 1280, minSeconds: 10, maxSeconds: 60 },
  },
  TIKTOK_SHOP: {
    IMAGE: { formats: ["image/jpeg", "image/png"], maxBytes: 5 * MB, minSide: 300, maxSide: 20000, minSeconds: 0, maxSeconds: 0 },
    // Video upload to TikTok Shop is not supported yet; a video goes to Shopee.
    VIDEO: { formats: [], maxBytes: 0, minSide: 0, maxSide: 0, minSeconds: 0, maxSeconds: 0, unsupported: true },
  },
};

export const MAX_PRODUCT_IMAGES = 9;

export const isMarketplaceChannel = (code: string): code is MarketplaceChannel => code === "SHOPEE" || code === "TIKTOK_SHOP";

/** The strictest rules of the given channels: a file passing them fits every one. */
export function combinedRules(channels: MarketplaceChannel[], kind: MediaKind): MediaRules | null {
  const list = [...new Set(channels)].map((c) => MEDIA_RULES[c][kind]).filter((r) => !r.unsupported);
  if (list.length === 0) return null;
  return {
    formats: list.reduce<string[]>((acc, r) => acc.filter((f) => r.formats.includes(f)), list[0].formats),
    maxBytes: Math.min(...list.map((r) => r.maxBytes)),
    minSide: Math.max(...list.map((r) => r.minSide)),
    maxSide: Math.min(...list.map((r) => r.maxSide)),
    minSeconds: Math.max(...list.map((r) => r.minSeconds)),
    maxSeconds: Math.min(...list.map((r) => r.maxSeconds)),
  };
}

type T = (id: string, en: string, params?: Record<string, string | number>) => string;

const formatLabel = (formats: string[]) =>
  formats.map((f) => ({ "image/jpeg": "JPG", "image/png": "PNG", "video/mp4": "MP4", "video/quicktime": "MOV" })[f] ?? f).join("/");

/** One line describing the rules, e.g. "JPG/PNG · max 2 MB · 500–5000 px". */
export function rulesHint(rules: MediaRules, kind: MediaKind, t: T): string {
  const size = t("maks {n} MB", "max {n} MB", { n: Math.round((rules.maxBytes / MB) * 10) / 10 });
  if (kind === "IMAGE") {
    return `${formatLabel(rules.formats)} · ${size} · ${t("{a}–{b} px per sisi", "{a}–{b} px per side", { a: rules.minSide, b: rules.maxSide })}`;
  }
  return `${formatLabel(rules.formats)} · ${size} · ${t("{a}–{b} detik", "{a}–{b} seconds", { a: rules.minSeconds, b: rules.maxSeconds })} · ${t("maks {n} px", "max {n} px", { n: rules.maxSide })}`;
}

function imageSize(file: File): Promise<{ w: number; h: number }> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      resolve({ w: img.naturalWidth, h: img.naturalHeight });
      URL.revokeObjectURL(url);
    };
    img.onerror = () => {
      reject(new Error("unreadable"));
      URL.revokeObjectURL(url);
    };
    img.src = url;
  });
}

/**
 * Duration and frame size read from the MP4/MOV header (moov > mvhd, trak >
 * tkhd). Unlike a <video> element this needs no codec, so it also works in
 * browsers without H.264/AAC. Null when the file has no readable header.
 */
export function readMp4Info(buf: ArrayBuffer): { w: number; h: number; seconds: number } | null {
  const dv = new DataView(buf);
  const type = (o: number) => String.fromCharCode(dv.getUint8(o + 4), dv.getUint8(o + 5), dv.getUint8(o + 6), dv.getUint8(o + 7));
  // Box [start, end) list of a container.
  function* boxes(start: number, end: number): Generator<{ t: string; body: number; end: number }> {
    let o = start;
    while (o + 8 <= end) {
      let size = dv.getUint32(o);
      let header = 8;
      if (size === 1) {
        if (o + 16 > end) return;
        size = Number(dv.getBigUint64(o + 8));
        header = 16;
      } else if (size === 0) {
        size = end - o;
      }
      if (size < header || o + size > end) return;
      yield { t: type(o), body: o + header, end: o + size };
      o += size;
    }
  }
  let seconds = 0;
  let w = 0;
  let h = 0;
  for (const top of boxes(0, buf.byteLength)) {
    if (top.t !== "moov") continue;
    for (const b of boxes(top.body, top.end)) {
      if (b.t === "mvhd") {
        const v1 = dv.getUint8(b.body) === 1;
        const timescale = dv.getUint32(b.body + (v1 ? 20 : 12));
        const duration = v1 ? Number(dv.getBigUint64(b.body + 24)) : dv.getUint32(b.body + 16);
        if (timescale > 0) seconds = duration / timescale;
      }
      if (b.t === "trak") {
        for (const tk of boxes(b.body, b.end)) {
          if (tk.t !== "tkhd") continue;
          const off = tk.body + (dv.getUint8(tk.body) === 1 ? 88 : 76);
          if (off + 8 > tk.end) continue;
          const tw = dv.getUint32(off) / 65536;
          const th = dv.getUint32(off + 4) / 65536;
          if (tw > 0 && th > 0 && w === 0) {
            w = Math.round(tw);
            h = Math.round(th);
          }
        }
      }
    }
  }
  return seconds > 0 && w > 0 ? { w, h, seconds } : null;
}

function videoMeta(file: File): Promise<{ w: number; h: number; seconds: number }> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const v = document.createElement("video");
    v.preload = "metadata";
    v.onloadedmetadata = () => {
      resolve({ w: v.videoWidth, h: v.videoHeight, seconds: v.duration });
      URL.revokeObjectURL(url);
    };
    v.onerror = () => {
      reject(new Error("unreadable"));
      URL.revokeObjectURL(url);
    };
    v.src = url;
  });
}

/** Why the file breaks the rules, or null when it fits. */
export async function checkMediaFile(file: File, kind: MediaKind, rules: MediaRules, t: T): Promise<string | null> {
  if (!rules.formats.includes(file.type)) {
    return t("Format {f} tidak diterima. Gunakan {ok}.", "Format {f} is not accepted. Use {ok}.", { f: file.type || "?", ok: formatLabel(rules.formats) });
  }
  if (file.size > rules.maxBytes) {
    return t("Ukuran {s} MB melebihi batas {m} MB.", "Size {s} MB exceeds the {m} MB limit.", {
      s: (file.size / MB).toFixed(1),
      m: Math.round((rules.maxBytes / MB) * 10) / 10,
    });
  }
  try {
    if (kind === "IMAGE") {
      const { w, h } = await imageSize(file);
      if (w < rules.minSide || h < rules.minSide) {
        return t("Resolusi {w}×{h} di bawah minimum {m}×{m} px.", "Resolution {w}×{h} is below the {m}×{m} px minimum.", { w, h, m: rules.minSide });
      }
      if (w > rules.maxSide || h > rules.maxSide) {
        return t("Resolusi {w}×{h} melebihi maksimum {m}×{m} px.", "Resolution {w}×{h} exceeds the {m}×{m} px maximum.", { w, h, m: rules.maxSide });
      }
      return null;
    }
    const { w, h, seconds } = readMp4Info(await file.arrayBuffer()) ?? (await videoMeta(file));
    if (seconds < rules.minSeconds || seconds > rules.maxSeconds) {
      return t("Durasi {s} detik di luar batas {a}–{b} detik.", "Duration {s} seconds is outside {a}–{b} seconds.", {
        s: Math.round(seconds),
        a: rules.minSeconds,
        b: rules.maxSeconds,
      });
    }
    if (Math.max(w, h) > rules.maxSide) {
      return t("Resolusi {w}×{h} melebihi maksimum {m} px.", "Resolution {w}×{h} exceeds the {m} px maximum.", { w, h, m: rules.maxSide });
    }
    return null;
  } catch {
    return t("File tidak bisa dibaca.", "The file cannot be read.");
  }
}

function toBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

export type HostedMedia = { channel: string; url: string; external_id: string; thumbnail_url?: string };

/** Sends one file to the marketplace store and returns the URL it hosts it at. */
export async function uploadToMarketplace(file: File, channelAccountId: string, kind: MediaKind, variant = false): Promise<HostedMedia> {
  return api<HostedMedia>("/marketplace-media", {
    method: "POST",
    body: { channel_account_id: channelAccountId, kind, variant, filename: file.name, data_base64: await toBase64(file) },
  });
}
