"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowDown, ArrowUp, Lightbulb, ListOrdered, Loader2, Plus, RefreshCw, Rocket, Save, Search, Trophy, X } from "lucide-react";
import { Fragment, useState } from "react";
import { ConfirmDialog } from "@/components/enterprise/enterprise-ui";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { ProductThumb } from "@/features/purchase/ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

// Contract: services/api/internal/growth/boost.go and boost_run.go.
type Mode = "BEST_SELLER" | "SMART_ROTATION" | "MANUAL";

type Settings = {
  mode: Mode;
  enabled: boolean;
  start_hour: number;
  end_hour: number;
  min_stock: number;
  skip_loss: boolean;
  rest_days: number;
  priorities: string[];
};

export type Shop = {
  channel_account_id: string;
  shop_name: string;
  store_id: string;
  store_name: string;
  settings: Settings;
  next_run_at: string | null;
  last_run_at: string | null;
  last_error: string;
};

type BoostProduct = {
  id: string;
  item_id: number;
  name: string;
  sku: string;
  image_url: string;
  stock: number | null;
  units_30d: number;
  units_7d: number;
  revenue_30d: number;
  profit_30d: number | null;
  last_boosted_at: string | null;
  boost_ends_at: string | null;
  performance: number;
  rested: number;
  score: number;
  skipped: string;
  manual_position: number;
};

type BoostEvent = { product_name: string; image_url: string; mode: Mode; source: "AUTO" | "MANUAL"; status: "BOOSTED" | "REFUSED"; reason: string; at: string; units_during: number };

type Detail = Shop & {
  products: BoostProduct[];
  advice: { mode: Mode; start_hour: number; end_hour: number; reasons: string[] };
  history: BoostEvent[];
  live: boolean;
  live_error: string;
  slots: number;
  free_slots: number;
  scheduler_running: boolean;
};

type RunResult = { boosted: string[]; refused: Record<string, string>; message: string };

const MODES: { key: Mode; label: string; text: string; icon: typeof Trophy }[] = [
  { key: "BEST_SELLER", label: "Best Seller", text: "Penjualan tertinggi 30 hari selalu didahulukan.", icon: Trophy },
  { key: "SMART_ROTATION", label: "Smart Rotation", text: "Bergiliran menurut performa dan waktu terakhir dinaikkan.", icon: RefreshCw },
  { key: "MANUAL", label: "Manual Priority", text: "Anda yang menentukan produk dan urutannya.", icon: ListOrdered },
];
const modeLabel = (m: Mode) => MODES.find((x) => x.key === m)?.label ?? m;

const clock = new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" });
const moment = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" });
const hour = (h: number) => `${String(h).padStart(2, "0")}.00`;
export const message = (err: unknown) => {
  const text = errorMessage(err).replace(/^input tidak valid: /i, "");
  return text.charAt(0).toUpperCase() + text.slice(1);
};

const PAGE = 20;
const MAX_MANUAL = 100;
const BOOST_MS = 4 * 60 * 60 * 1000;
const QUEUE_GRID = "md:grid-cols-[minmax(0,1fr)_52px_56px_104px_56px] md:gap-3";

export function GrowthBoostView() {
  return (
    <GrowthShell title="Product Boost" subtitle="Naikkan posisi produk di Shopee, gratis. Tiap toko punya 5 slot, dan satu produk menempatinya sekitar 4 jam." hidePeriod>
      <ShopeeShops feature="Naikkan Produk" showAutomation>{(shop) => <BoostShop shop={shop} />}</ShopeeShops>
    </GrowthShell>
  );
}

/** The connected Shopee shops as tabs; children render the chosen one. */
export function ShopeeShops({ feature, showAutomation = false, children }: { feature: string; showAutomation?: boolean; children: (shop: Shop, shops: Shop[]) => React.ReactNode }) {
  const { isDark, storeQueryParam } = useGrowthUI();
  const [chosen, setChosen] = useState("");
  const shops = useQuery({ queryKey: ["growth-boost"], queryFn: () => api<{ shops: Shop[] }>("/growth/boost") });
  if (shops.isPending) return <p className="text-[13px] text-slate-500">Memuat toko…</p>;
  if (shops.isError) return <Notice tone="error">{message(shops.error)}</Notice>;
  const list = shops.data.shops.filter((s) => !storeQueryParam || s.store_id === storeQueryParam);
  if (list.length === 0) return <Notice tone="info">Belum ada toko Shopee yang terhubung untuk pilihan store ini. {feature} hanya tersedia di Shopee.</Notice>;
  const shop = list.find((s) => s.channel_account_id === chosen) ?? list[0];
  return (
    <>
      {list.length > 1 && (
        <div role="group" aria-label="Toko Shopee" className={cn("flex gap-1 overflow-x-auto rounded-xl p-1 sm:inline-flex", isDark ? "bg-slate-900" : "bg-slate-100")}>
          {list.map((s) => (
            <button
              key={s.channel_account_id}
              type="button"
              aria-pressed={s === shop}
              onClick={() => setChosen(s.channel_account_id)}
              className={cn(
                "inline-flex h-9 shrink-0 items-center gap-2 rounded-lg px-3.5 text-[12.5px] font-semibold whitespace-nowrap transition",
                s === shop ? (isDark ? "bg-slate-700 text-white" : "bg-white text-slate-900 shadow-sm") : isDark ? "text-slate-400 hover:text-white" : "text-slate-600 hover:text-slate-900",
              )}
            >
              {showAutomation && <span aria-hidden="true" className={cn("h-2 w-2 rounded-full", s.settings.enabled ? "bg-emerald-500" : isDark ? "bg-slate-600" : "bg-slate-300")} />}
              {s.shop_name}
              {showAutomation && <span className="sr-only">{s.settings.enabled ? "(otomatis)" : "(nonaktif)"}</span>}
            </button>
          ))}
        </div>
      )}
      <Fragment key={shop.channel_account_id}>{children(shop, list)}</Fragment>
    </>
  );
}

export function Notice({ tone, children }: { tone: "error" | "info" | "ok"; children: React.ReactNode }) {
  return (
    <p
      role={tone === "error" ? "alert" : "status"}
      className={cn(
        "flex items-start gap-2 rounded-xl border px-3.5 py-2.5 text-[12.5px] font-medium",
        tone === "error" ? "border-rose-200 bg-rose-50 text-rose-800" : tone === "ok" ? "border-emerald-200 bg-emerald-50 text-emerald-800" : "border-amber-200 bg-amber-50 text-amber-900",
      )}
    >
      {tone !== "ok" && <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />}
      <span>{children}</span>
    </p>
  );
}

function BoostShop({ shop }: { shop: Shop }) {
  const { isDark } = useGrowthUI();
  const canWrite = useCan("integrations:write");
  const qc = useQueryClient();
  const id = shop.channel_account_id;
  const [draft, setDraft] = useState<Settings>(shop.settings);
  const [saved, setSaved] = useState<Settings>(shop.settings);
  const [notice, setNotice] = useState<{ tone: "ok" | "error" | "info"; text: string } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [limit, setLimit] = useState(PAGE);
  const [askShopee, setAskShopee] = useState(false);
  const dirty = JSON.stringify(draft) !== JSON.stringify(saved);

  const detail = useQuery({
    queryKey: ["growth-boost", id, draft.mode, askShopee],
    queryFn: () => api<Detail>(`/growth/boost/${id}`, { query: { mode: draft.mode, live: askShopee ? 1 : undefined } }),
    placeholderData: (prev) => prev,
    refetchInterval: 5 * 60_000,
  });
  const d = detail.data;
  const refresh = () => qc.invalidateQueries({ queryKey: ["growth-boost"] });

  const save = useMutation({
    mutationFn: () => api<void>(`/growth/boost/${id}`, { method: "PUT", body: draft }),
    onSuccess: async () => {
      setSaved(draft);
      setNotice({ tone: "ok", text: draft.enabled ? "Pengaturan disimpan. Slot diisi otomatis pada jam aktif." : "Pengaturan disimpan. Pengisian otomatis nonaktif." });
      await refresh();
    },
    onError: (err) => setNotice({ tone: "error", text: message(err) }),
  });
  const run = useMutation({
    mutationFn: () => api<RunResult>(`/growth/boost/${id}/run`, { method: "POST", body: { product_ids: [] } }),
    onSuccess: async (r) => {
      const refused = Object.entries(r.refused).map(([name, why]) => `${name}: ${why}`);
      setNotice({
        tone: r.boosted.length > 0 ? "ok" : "info",
        text: [r.boosted.length > 0 && `${r.boosted.length} produk dinaikkan.`, refused.length > 0 && `Ditolak: ${refused.join("; ")}.`, r.message].filter(Boolean).join(" "),
      });
      await refresh();
    },
    onError: (err) => setNotice({ tone: "error", text: message(err) }),
  });

  const set = (patch: Partial<Settings>) => {
    setNotice(null);
    setDraft((prev) => ({ ...prev, ...patch }));
  };
  const card = cn("rounded-2xl border", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white");
  const line = isDark ? "border-slate-800" : "border-slate-100";
  const field = cn("mt-1 h-9 w-full rounded-lg border px-2.5 text-[12.5px] font-medium", isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-300 bg-white text-slate-900");
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const manual = draft.mode === "MANUAL";

  const products = d?.products ?? [];
  const boosting = products.filter((p) => p.boost_ends_at).sort((a, b) => a.boost_ends_at!.localeCompare(b.boost_ends_at!));
  const queue = products.filter((p) => !p.boost_ends_at && !(manual && p.manual_position === 0));
  const next = queue.filter((p) => !p.skipped).slice(0, d?.free_slots ?? 0);
  const slots = d?.slots ?? 5;
  const advised = d && draft.mode === d.advice.mode && draft.start_hour === d.advice.start_hour && draft.end_hour === d.advice.end_hour;
  const blocked = dirty ? "Simpan pengaturan dulu" : d && d.free_slots === 0 ? "Semua slot terisi" : next.length === 0 ? "Tidak ada produk yang bisa dinaikkan" : "";

  return (
    <div className="space-y-4">
      {notice && <Notice tone={notice.tone}>{notice.text}</Notice>}
      {detail.isError && <Notice tone="error">{message(detail.error)}</Notice>}
      {d?.live_error && <Notice tone="error">{d.live_error}. Slot di bawah dihitung dari riwayat PROViO saja.</Notice>}
      {d && d.settings.enabled && !d.scheduler_running && <Notice tone="info">Otomatis aktif, tetapi worker tidak sedang berjalan di server ini, jadi slot belum terisi sendiri.</Notice>}
      {d && d.settings.enabled && d.last_error && <Notice tone="error">Percobaan otomatis terakhir gagal. {d.last_error}. Dicoba lagi otomatis.</Notice>}

      {/* Slots */}
      <section className={cn(card, "p-4 sm:p-5")}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-[15px] font-bold">
              {d ? `${slots - d.free_slots} dari ${slots} slot terisi` : "Memuat slot…"}
            </h2>
            {d && (
              <p className={cn("mt-0.5 flex flex-wrap items-center gap-x-2 text-[12px]", muted)}>
                {d.live ? "Sesuai Shopee saat ini" : "Menurut riwayat PROViO"}
                {!d.live && (
                  <button
                    type="button"
                    title="Produk yang dinaikkan lewat Seller Centre baru terlihat setelah diperiksa"
                    onClick={() => (askShopee ? void detail.refetch() : setAskShopee(true))}
                    disabled={detail.isFetching}
                    className="inline-flex items-center gap-1 font-semibold text-[#007AFF] hover:underline disabled:opacity-50"
                  >
                    {detail.isFetching && askShopee ? <Loader2 className="h-3 w-3 animate-spin" /> : <RefreshCw className="h-3 w-3" />} Periksa di Shopee
                  </button>
                )}
              </p>
            )}
          </div>
          <button
            type="button"
            disabled={!canWrite || Boolean(blocked) || run.isPending || !d}
            title={blocked || undefined}
            onClick={() => setConfirming(true)}
            className="inline-flex h-10 items-center gap-2 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-45"
          >
            {run.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Rocket className="h-4 w-4" />}
            {next.length > 0 && !blocked ? `Naikkan ${next.length} produk` : "Naikkan sekarang"}
          </button>
        </div>
        <ol className="mt-4 grid gap-2.5 sm:grid-cols-2 lg:grid-cols-5" aria-label="Slot">
          {Array.from({ length: slots }, (_, i) => {
            const on = boosting[i];
            const upcoming = on ? undefined : next[i - boosting.length];
            const p = on ?? upcoming;
            const left = on ? Math.max(0, new Date(on.boost_ends_at!).getTime() - Date.now()) : 0;
            return (
              <li
                key={i}
                className={cn(
                  "flex min-w-0 items-center gap-3 rounded-xl border p-3 lg:flex-col lg:items-start lg:gap-2.5",
                  on ? (isDark ? "border-emerald-800 bg-emerald-950/40" : "border-emerald-200 bg-emerald-50/60") : cn("border-dashed", isDark ? "border-slate-700" : "border-slate-300"),
                )}
              >
                {p ? (
                  <ProductThumb src={p.image_url} alt="" size={44} className={on ? undefined : "opacity-60"} />
                ) : (
                  <span aria-hidden="true" className={cn("h-11 w-11 shrink-0 rounded-lg", isDark ? "bg-slate-800" : "bg-slate-100")} />
                )}
                <div className="w-full min-w-0">
                  <p className={cn("text-[11.5px] font-semibold", on ? (isDark ? "text-emerald-300" : "text-emerald-700") : muted)}>
                    {on ? `Sampai ${clock.format(new Date(on.boost_ends_at!))}` : upcoming ? "Giliran berikutnya" : "Kosong"}
                  </p>
                  <p className={cn("truncate text-[12.5px] font-semibold", !on && muted)} title={p?.name}>
                    {p?.name ?? (detail.isPending ? "…" : manual && dirty ? "Simpan urutan dulu" : "Belum ada produk")}
                  </p>
                  {on && (
                    <span aria-hidden="true" className={cn("mt-1.5 block h-1 overflow-hidden rounded-full", isDark ? "bg-emerald-900" : "bg-emerald-200")}>
                      <span className="block h-full rounded-full bg-emerald-500" style={{ width: `${Math.min(100, (left / BOOST_MS) * 100)}%` }} />
                    </span>
                  )}
                </div>
              </li>
            );
          })}
        </ol>
      </section>

      <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
        {/* Settings first on small screens, beside the queue on wide ones */}
        <aside className={cn(card, "xl:order-2")} aria-label="Pengaturan">
          <div className="flex items-center justify-between gap-3 p-4">
            <div>
              <h2 className="text-[14px] font-bold">Isi otomatis</h2>
              <p className={cn("text-[12px]", muted)}>{draft.enabled ? `Aktif pukul ${hour(draft.start_hour)}–${hour(draft.end_hour)}` : "Nonaktif"}</p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={draft.enabled}
              aria-label="Isi slot otomatis"
              disabled={!canWrite}
              onClick={() => set({ enabled: !draft.enabled })}
              className={cn("relative inline-flex h-7 w-12 shrink-0 items-center rounded-full transition disabled:opacity-50", draft.enabled ? "bg-[#34C759]" : isDark ? "bg-slate-600" : "bg-slate-300")}
            >
              <span className={cn("inline-block h-6 w-6 rounded-full bg-white shadow transition", draft.enabled ? "translate-x-[22px]" : "translate-x-0.5")} />
            </button>
          </div>

          <div className={cn("border-t p-4", line)}>
            <h3 className="text-[12.5px] font-bold">Mode</h3>
            <div role="radiogroup" aria-label="Mode prioritas" className="mt-2 space-y-1.5">
              {MODES.map((m) => {
                const on = draft.mode === m.key;
                const Icon = m.icon;
                return (
                  <button
                    key={m.key}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    disabled={!canWrite}
                    onClick={() => {
                      set({ mode: m.key });
                      setLimit(PAGE);
                    }}
                    className={cn(
                      "flex w-full items-start gap-2.5 rounded-xl border p-2.5 text-left transition",
                      on ? "border-[#007AFF] bg-[#007AFF]/8" : cn("border-transparent", isDark ? "hover:bg-slate-800" : "hover:bg-slate-50"),
                    )}
                  >
                    <Icon className={cn("mt-0.5 h-4 w-4 shrink-0", on ? "text-[#007AFF]" : muted)} />
                    <span>
                      <span className="flex flex-wrap items-center gap-x-2 text-[13px] font-semibold">
                        {m.label}
                        {d?.advice.mode === m.key && <span className={cn("rounded-md px-1.5 py-0.5 text-[10.5px] font-bold", isDark ? "bg-blue-900/70 text-blue-200" : "bg-blue-100 text-[#0058B8]")}>Disarankan</span>}
                      </span>
                      <span className={cn("block text-[12px] leading-snug", muted)}>{m.text}</span>
                    </span>
                  </button>
                );
              })}
            </div>
            {d && (
              <details className={cn("mt-3 rounded-xl px-3 py-2.5 text-[12px]", isDark ? "bg-blue-950/50" : "bg-blue-50")}>
                <summary className="cursor-pointer font-semibold">
                  <Lightbulb className="mr-1.5 inline h-3.5 w-3.5 align-[-2px] text-[#007AFF]" />
                  Kenapa {modeLabel(d.advice.mode)}?
                </summary>
                <ul className={cn("mt-2 list-disc space-y-1.5 pl-4 leading-relaxed", isDark ? "text-slate-300" : "text-slate-700")}>
                  {d.advice.reasons.map((r) => (
                    <li key={r}>{r}</li>
                  ))}
                </ul>
              </details>
            )}
            {d && !advised && (
              <button
                type="button"
                disabled={!canWrite}
                onClick={() => set({ mode: d.advice.mode, start_hour: d.advice.start_hour, end_hour: d.advice.end_hour })}
                className="mt-2.5 block text-left text-[12px] leading-snug font-semibold text-[#007AFF] hover:underline disabled:opacity-50"
              >
                Pakai rekomendasi ({modeLabel(d.advice.mode)}, {hour(d.advice.start_hour)}–{hour(d.advice.end_hour)})
              </button>
            )}
          </div>

          <div className={cn("grid grid-cols-2 gap-3 border-t p-4 text-[12px] font-semibold", line)}>
            <label>
              Mulai (WIB)
              <select disabled={!canWrite} value={draft.start_hour} onChange={(e) => set({ start_hour: Number(e.target.value) })} className={field}>
                {Array.from({ length: 24 }, (_, h) => (
                  <option key={h} value={h}>
                    {hour(h)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Sampai (WIB)
              <select disabled={!canWrite} value={draft.end_hour} onChange={(e) => set({ end_hour: Number(e.target.value) })} className={field}>
                {Array.from({ length: 24 }, (_, i) => i + 1).map((h) => (
                  <option key={h} value={h}>
                    {hour(h)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Stok minimum
              <input type="number" min={1} disabled={!canWrite} value={draft.min_stock} onChange={(e) => set({ min_stock: Math.max(1, Math.floor(Number(e.target.value)) || 1) })} className={field} />
            </label>
            {draft.mode === "SMART_ROTATION" && (
              <label title="Produk yang baru dinaikkan mulai dari skor 0 dan pulih bertahap selama ini. Makin lama, makin banyak produk mendapat giliran.">
                Masa istirahat
                <select disabled={!canWrite} value={draft.rest_days} onChange={(e) => set({ rest_days: Number(e.target.value) })} className={field}>
                  {[...new Set([1, 2, 3, 5, 7, 14, draft.rest_days])].sort((a, b) => a - b).map((n) => (
                    <option key={n} value={n}>
                      {n} hari
                    </option>
                  ))}
                </select>
              </label>
            )}
            {!manual && (
              <label className="col-span-2 flex items-center gap-2">
                <input type="checkbox" disabled={!canWrite} checked={draft.skip_loss} onChange={(e) => set({ skip_loss: e.target.checked })} className="h-4 w-4 accent-[#007AFF]" />
                Lewati produk rugi
              </label>
            )}
          </div>

          <div className={cn("border-t p-4", line)}>
            <button
              type="button"
              disabled={!canWrite || !dirty || save.isPending}
              onClick={() => save.mutate()}
              className={cn(
                "inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl text-[13px] font-semibold",
                dirty ? "bg-[#007AFF] text-white hover:bg-[#0062CC]" : isDark ? "bg-slate-800 text-slate-400" : "bg-slate-100 text-slate-500",
              )}
            >
              {save.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : dirty && <Save className="h-4 w-4" />}
              {dirty ? "Simpan perubahan" : "Tersimpan"}
            </button>
            {dirty && (
              <button type="button" onClick={() => setDraft(saved)} className={cn("mt-2 w-full text-[12px] font-semibold hover:underline", muted)}>
                Batalkan perubahan
              </button>
            )}
          </div>
        </aside>

        <div className="min-w-0 space-y-4 xl:order-1">
          {manual ? (
            <section className={cn(card, "p-4 sm:p-5")}>
              <ManualList products={products} value={draft.priorities} disabled={!canWrite} onChange={(priorities) => set({ priorities })} />
            </section>
          ) : (
            <section className={cn(card, "overflow-hidden")}>
              <div className="px-4 pt-4 pb-3 sm:px-5">
                <h2 className="text-[14px] font-bold">Antrean {modeLabel(draft.mode)}</h2>
                <p className={cn("text-[12px]", muted)}>
                  {draft.mode === "SMART_ROTATION" ? "Skor dari unit terjual, profit, dan laju 7 hari, dikalikan pemulihan sejak terakhir dinaikkan." : "Diurutkan dari unit terjual 30 hari terakhir di toko ini."}
                </p>
              </div>
              <div className={cn("hidden border-y px-5 py-2 text-[11.5px] font-semibold md:grid", QUEUE_GRID, line, muted, !isDark && "bg-slate-50")}>
                <span>Produk</span>
                <span className="text-right">{draft.mode === "SMART_ROTATION" ? "Skor" : ""}</span>
                <span className="text-right">Terjual</span>
                <span className="text-right" title="30 hari, sebelum iklan dan operasional">
                  Profit
                </span>
                <span className="text-right">Stok</span>
              </div>
              <ol className={cn("divide-y border-t md:border-t-0", isDark ? "divide-slate-800" : "divide-slate-100", line, detail.isPlaceholderData && "opacity-50")}>
                {queue.slice(0, limit).map((p, i) => (
                  <li key={p.id} className={cn("px-4 py-3 text-[12.5px] sm:px-5 md:grid md:items-center", QUEUE_GRID)}>
                    <div className="flex min-w-0 items-center gap-3">
                      <span className={cn("w-5 shrink-0 text-right text-[12px] tabular-nums", muted)}>{i + 1}</span>
                      <ProductThumb src={p.image_url} alt="" size={40} />
                      <div className="min-w-0">
                        <p className="line-clamp-2 leading-snug font-semibold" title={p.name}>
                          {p.name}
                        </p>
                        <p className={cn("mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11.5px] empty:hidden", muted)}>
                          <BoostStatus skipped={p.skipped} next={next.includes(p)} isDark={isDark} />
                          {p.last_boosted_at && <span>Terakhir {moment.format(new Date(p.last_boosted_at))}</span>}
                        </p>
                      </div>
                    </div>
                    <div className="mt-2 ml-8 flex flex-wrap items-center gap-x-4 gap-y-1 md:contents">
                      <Figure label="Skor" hidden={draft.mode !== "SMART_ROTATION"} title={`Performa ${p.performance.toLocaleString("id-ID")} × pemulihan ${Math.round(p.rested * 100)}%`}>
                        <strong>{p.score.toLocaleString("id-ID")}</strong>
                      </Figure>
                      <Figure label="Terjual">{formatNumber(p.units_30d)}</Figure>
                      <Figure label="Profit" title={p.profit_30d === null && p.units_30d > 0 ? "HPP belum diisi" : undefined}>
                        {p.profit_30d === null ? <span className={muted}>{p.units_30d > 0 ? "Tanpa HPP" : "—"}</span> : <span className={p.profit_30d < 0 ? "text-rose-600" : undefined}>{formatIDR(p.profit_30d)}</span>}
                      </Figure>
                      <Figure label="Stok">{p.stock === null ? "—" : formatNumber(p.stock)}</Figure>
                    </div>
                  </li>
                ))}
                {queue.length === 0 && <li className={cn("px-5 py-10 text-center text-[12.5px]", muted)}>{detail.isPending ? "Memuat produk…" : "Belum ada produk di toko ini."}</li>}
              </ol>
              {queue.length > limit && (
                <button type="button" onClick={() => setLimit(limit + 50)} className={cn("w-full border-t py-3 text-[12.5px] font-semibold text-[#007AFF] hover:underline", line)}>
                  Tampilkan lebih banyak ({formatNumber(queue.length - limit)} produk lagi)
                </button>
              )}
            </section>
          )}

          {d && d.history.length > 0 && (
            <section className={cn(card, "overflow-hidden")}>
              <h2 className="px-4 pt-4 pb-2 text-[14px] font-bold sm:px-5">Riwayat</h2>
              <ul className={cn("max-h-96 divide-y overflow-y-auto text-[12.5px]", isDark ? "divide-slate-800" : "divide-slate-100")}>
                {d.history.map((h, i) => (
                  <li key={`${h.at}-${i}`} className="flex items-center gap-3 px-4 py-2.5 sm:px-5">
                    <ProductThumb src={h.image_url} alt="" size={34} />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-semibold" title={h.product_name}>
                        {h.product_name}
                      </p>
                      <p className={cn("text-[11.5px]", muted)}>
                        {moment.format(new Date(h.at))} · {modeLabel(h.mode)} · {h.source === "AUTO" ? "otomatis" : "manual"}
                      </p>
                      {h.status === "REFUSED" && <p className="text-[11.5px] font-semibold text-rose-600">Ditolak: {h.reason}</p>}
                    </div>
                    {h.status === "BOOSTED" && (
                      <p className="shrink-0 text-right" title="Unit terjual selama 4 jam dinaikkan">
                        <strong className="tabular-nums">{formatNumber(h.units_during)}</strong>
                        <span className={cn("block text-[11.5px]", muted)}>terjual</span>
                      </p>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={confirming}
        title={`Naikkan ${next.length} produk di ${shop.shop_name}?`}
        description={`Langsung diterapkan di Shopee dan tidak bisa dibatalkan selama sekitar 4 jam: ${next.map((p) => (p.name.length > 45 ? `${p.name.slice(0, 44).trim()}…` : p.name)).join("; ")}`}
        confirmLabel="Naikkan"
        onClose={() => setConfirming(false)}
        onConfirm={() => {
          setConfirming(false);
          setNotice(null);
          run.mutate();
        }}
      />
    </div>
  );
}

/** A figure of the queue: labelled on small screens, a column on wide ones. */
function Figure({ label, hidden, title, children }: { label: string; hidden?: boolean; title?: string; children: React.ReactNode }) {
  return (
    <span title={title} className={cn("text-[12px] tabular-nums md:text-right md:text-[12.5px]", hidden && "hidden md:inline")}>
      {!hidden && (
        <>
          <span className="mr-1 opacity-65 md:sr-only">{label}</span>
          {children}
        </>
      )}
    </span>
  );
}

function BoostStatus({ skipped, next, isDark }: { skipped: string; next: boolean; isDark: boolean }) {
  if (next) return <span className={cn("rounded-md px-2 py-0.5 text-[11.5px] font-semibold", isDark ? "bg-emerald-900/70 text-emerald-200" : "bg-emerald-100 text-emerald-800")}>Berikutnya</span>;
  if (skipped) return <span className={cn("rounded-md px-2 py-0.5 text-[11.5px] font-semibold", isDark ? "bg-slate-700 text-slate-200" : "bg-slate-200 text-slate-700")}>{skipped}</span>;
  return null;
}

/** The seller's own order: add from the shop's products, move, remove. */
function ManualList({ products, value, disabled, onChange }: { products: BoostProduct[]; value: string[]; disabled: boolean; onChange: (ids: string[]) => void }) {
  const { isDark } = useGrowthUI();
  const [query, setQuery] = useState("");
  const byId = new Map(products.map((p) => [p.id, p]));
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const found = products
    .filter((p) => !value.includes(p.id) && words.every((w) => `${p.name} ${p.sku}`.toLowerCase().includes(w)))
    .sort((a, b) => b.units_30d - a.units_30d)
    .slice(0, 8);
  const move = (i: number, by: number) => {
    const next = [...value];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    onChange(next);
  };
  const box = cn("rounded-xl border", isDark ? "border-slate-700" : "border-slate-200");
  const icon = "rounded-md p-1 text-slate-500 hover:bg-slate-500/10 disabled:opacity-30";
  return (
    <div className="grid gap-5 lg:grid-cols-2">
      <div>
        <h2 className="text-[14px] font-bold">Urutan prioritas ({value.length})</h2>
        {value.length === 0 ? (
          <p className={cn("mt-2 rounded-xl border border-dashed px-4 py-8 text-center text-[12.5px] text-slate-500", isDark ? "border-slate-700" : "border-slate-300")}>Belum ada produk. Tambahkan dari daftar Tambah produk.</p>
        ) : (
          <ol className={cn(box, "mt-2 max-h-80 divide-y overflow-y-auto", isDark ? "divide-slate-800" : "divide-slate-100")}>
            {value.map((id, i) => {
              const p = byId.get(id);
              const name = p?.name ?? "Produk tidak aktif lagi";
              return (
                <li key={id} className="flex items-center gap-2.5 px-2.5 py-2 text-[12px]">
                  <span className="w-5 text-right font-bold tabular-nums">{i + 1}</span>
                  <ProductThumb src={p?.image_url} alt="" size={30} />
                  <span className="min-w-0 flex-1">
                    <span className="line-clamp-2 leading-snug font-medium" title={name}>
                      {name}
                    </span>
                    <span className={cn("block text-[11.5px] leading-snug", isDark ? "text-slate-400" : "text-slate-500")}>
                      {p ? `${formatNumber(p.units_30d)} terjual · stok ${p.stock === null ? "—" : formatNumber(p.stock)}${p.boost_ends_at ? " · sedang dinaikkan" : p.skipped && p.manual_position > 0 ? ` · ${p.skipped.toLowerCase()}` : ""}` : "Akan dilewati"}
                    </span>
                  </span>
                  <button type="button" className={icon} disabled={disabled || i === 0} aria-label={`Naikkan urutan ${name}`} onClick={() => move(i, -1)}>
                    <ArrowUp className="h-3.5 w-3.5" />
                  </button>
                  <button type="button" className={icon} disabled={disabled || i === value.length - 1} aria-label={`Turunkan urutan ${name}`} onClick={() => move(i, 1)}>
                    <ArrowDown className="h-3.5 w-3.5" />
                  </button>
                  <button type="button" className={icon} disabled={disabled} aria-label={`Keluarkan ${name}`} onClick={() => onChange(value.filter((x) => x !== id))}>
                    <X className="h-3.5 w-3.5" />
                  </button>
                </li>
              );
            })}
          </ol>
        )}
      </div>
      <div>
        <label className="text-[14px] font-bold">
          Tambah produk
          <span className="relative mt-2 block">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-500" />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Cari nama produk atau SKU"
              className={cn("h-10 w-full rounded-xl border pr-3 pl-9 text-[12.5px] font-normal", isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-300 bg-white")}
            />
          </span>
        </label>
        <ul className={cn(box, "mt-2 divide-y", isDark ? "divide-slate-800" : "divide-slate-100")}>
          {found.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                disabled={disabled || value.length >= MAX_MANUAL}
                onClick={() => onChange([...value, p.id])}
                className="flex w-full items-center gap-2.5 px-2.5 py-2 text-left text-[12px] hover:bg-slate-500/5 disabled:opacity-50"
              >
                <ProductThumb src={p.image_url} alt="" size={30} />
                <span className="min-w-0 flex-1 truncate font-medium" title={p.name}>
                  {p.name}
                </span>
                <span className="shrink-0 text-slate-500">{formatNumber(p.units_30d)} terjual</span>
                <Plus className="h-4 w-4 shrink-0 text-[#007AFF]" />
              </button>
            </li>
          ))}
          {found.length === 0 && <li className="px-3 py-4 text-center text-[12.5px] text-slate-500">Tidak ada produk yang cocok.</li>}
        </ul>
      </div>
    </div>
  );
}
