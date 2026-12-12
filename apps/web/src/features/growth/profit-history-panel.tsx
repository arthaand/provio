"use client";

// Riwayat Harga, ROAS & Profit (Profit Optimization Intelligence): per day the selling
// price, the ROAS of the product's ads and the profit as PROViO Finance counts it, and
// the price and ROAS that together gave the most profit.
// Contract: services/api/internal/finance/product_history.go.

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, History, ImageOff, Loader2, Search, Sparkles } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";
import { formatRupiah } from "@/features/growth/types";

type ProductCost = { key: string; product_name: string; sku: string; image_url: string; net_sales: number; profit: number; units: number };
type Day = {
  date: string;
  units: number;
  price: number;
  net_sales: number;
  profit: number;
  ad_spend: number;
  ad_gmv: number;
  roas: number;
  roas_target: number;
};
type Combo = {
  price_band: string;
  roas_band: string;
  days: number;
  profit_per_day: number;
  units_per_day: number;
  margin_pct: number;
  roas: number;
  roas_target: number;
  low_data: boolean;
  best: boolean;
};
type History = {
  key: string;
  product_name: string;
  from: string;
  to: string;
  days: Day[];
  combos: Combo[];
  best: Combo | null;
  ad_only_days: number;
  ad_only_loss: number;
  targets_since: string;
};

const PERIODS = [30, 60, 90] as const;

function isoDay(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}
const shortDay = (iso: string) => new Date(`${iso}T00:00:00`).toLocaleDateString("id-ID", { day: "numeric", month: "short" });
const dec = (v: number) => v.toLocaleString("id-ID", { maximumFractionDigits: 2 });

export function ProfitHistoryPanel({ isDark, storeId }: { isDark: boolean; storeId: string }) {
  const [period, setPeriod] = useState<(typeof PERIODS)[number]>(90);
  const [key, setKey] = useState("");

  const range = useMemo(() => {
    const to = new Date();
    const from = new Date();
    from.setDate(to.getDate() - (period - 1));
    return { from: isoDay(from), to: isoDay(to) };
  }, [period]);
  const store = storeId ? { store_id: storeId } : {};

  const products = useQuery({
    queryKey: ["profit-history-products", storeId, range.from, range.to],
    queryFn: () => api<{ items: ProductCost[] }>("/finance/product-costs", { query: { ...range, ...store } }),
    placeholderData: keepPreviousData,
  });
  const list = useMemo(() => [...(products.data?.items ?? [])].sort((a, b) => b.profit - a.profit), [products.data]);
  const chosen = key || list[0]?.key || "";

  const history = useQuery({
    queryKey: ["profit-history", storeId, chosen, range.from, range.to],
    queryFn: () => api<History>("/finance/product-history", { query: { key: chosen, ...range, ...store } }),
    enabled: chosen !== "",
    placeholderData: keepPreviousData,
  });
  const h = history.data;

  const card = cn("rounded-2xl border p-4", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200/80 bg-white shadow-2xs");
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const strong = isDark ? "text-white" : "text-slate-900";
  const input = cn(
    "h-10 rounded-xl border px-3 text-[12.5px] outline-none",
    isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-white text-slate-900",
  );

  return (
    <div className={card}>
      <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-2">
          <History className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" />
          <div className="min-w-0">
            <h2 className={cn("text-[14px] font-semibold", strong)}>Riwayat Harga, ROAS &amp; Profit</h2>
            <p className={cn("mt-0.5 text-[12px]", muted)}>
              Harga jual, ROAS iklan, dan profit per hari (dihitung seperti PROViO Finance), lalu kombinasi harga dan ROAS yang menghasilkan profit
              terbaik.
            </p>
          </div>
        </div>
        <div className="flex w-full min-w-0 flex-wrap items-center gap-2 sm:w-auto">
          <ProductPicker products={list} value={chosen} onChange={setKey} isDark={isDark} />
          <select aria-label="Periode" value={period} onChange={(e) => setPeriod(Number(e.target.value) as (typeof PERIODS)[number])} className={input}>
            {PERIODS.map((d) => (
              <option key={d} value={d}>
                {d} hari
              </option>
            ))}
          </select>
        </div>
      </div>

      {(products.isLoading || (history.isLoading && chosen)) && (
        <div className={cn("flex items-center gap-2 py-8 text-[12.5px]", muted)}>
          <Loader2 className="h-4 w-4 animate-spin" /> Memuat riwayat…
        </div>
      )}
      {!products.isLoading && list.length === 0 && <p className={cn("py-6 text-[12.5px]", muted)}>Belum ada produk terjual pada periode ini.</p>}

      {h && (
        <div className={cn("space-y-4", history.isFetching && "opacity-70")}>
          <Recommendation h={h} isDark={isDark} />
          <DailyChart days={h.days} isDark={isDark} />
          <ComboTable combos={h.combos} isDark={isDark} />
          <p className={cn("text-[11.5px] leading-relaxed", muted)}>
            Profit per hari = penjualan bersih − HPP − potongan Shopee − iklan produk (termasuk PPN) − biaya operasional. Hari dengan iklan tanpa penjualan
            dihitung rugi sebesar biaya iklannya
            {h.ad_only_days > 0 ? ` (${formatNumber(h.ad_only_days)} hari, ${formatRupiah(h.ad_only_loss)})` : ""}. Angka ini menunjukkan apa yang terjadi
            bersamaan, bukan sebab-akibat: musim, promo Shopee, dan stok juga berpengaruh.{" "}
            {h.targets_since
              ? `Target ROAS tercatat sejak ${shortDay(h.targets_since)}; sebelum itu yang tersedia hanya ROAS aktual.`
              : "Target ROAS belum tercatat; yang tersedia ROAS aktual."}
          </p>
        </div>
      )}
    </div>
  );
}

function Recommendation({ h, isDark }: { h: History; isDark: boolean }) {
  const b = h.best;
  if (!b) {
    return (
      <div className={cn("rounded-xl border px-3.5 py-3 text-[12.5px]", isDark ? "border-slate-700 text-slate-300" : "border-slate-200 text-slate-600")}>
        Belum ada kombinasi harga dan ROAS dengan profit positif selama minimal {MIN_BEST_DAYS} hari pada periode ini.
      </div>
    );
  }
  return (
    <div
      className={cn(
        "flex flex-wrap items-start gap-3 rounded-xl border px-3.5 py-3",
        isDark ? "border-emerald-900 bg-emerald-950/40" : "border-emerald-100 bg-gradient-to-r from-emerald-50 to-teal-50",
      )}
    >
      <Sparkles className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
      <div className="min-w-0 flex-1 text-[12.5px]">
        <p className={cn("font-semibold", isDark ? "text-emerald-200" : "text-emerald-900")}>
          Profit terbaik: harga {b.price_band} dengan {b.roas_band === "Tanpa iklan" ? "tanpa iklan" : `ROAS ${b.roas_band}`}
          {b.roas_target > 0 ? ` (target ROAS ${dec(b.roas_target)})` : ""}
        </p>
        <p className={cn("mt-0.5", isDark ? "text-emerald-300/80" : "text-emerald-800")}>
          Rata-rata {formatRupiah(b.profit_per_day)} per hari, margin {dec(b.margin_pct)}%, {dec(b.units_per_day)} unit per hari
          {b.roas > 0 ? `, ROAS aktual ${dec(b.roas)}` : ""} · dari {formatNumber(b.days)} hari
          {b.low_data ? " (data masih sedikit)" : ""}.
        </p>
        <p className={cn("mt-0.5 text-[11px]", isDark ? "text-emerald-300/60" : "text-emerald-700/80")}>
          Dipilih dari kombinasi dengan minimal {MIN_BEST_DAYS} hari data; kombinasi yang baru terjadi 1–2 hari bisa kebetulan.
        </p>
      </div>
    </div>
  );
}

function DailyChart({ days, isDark }: { days: Day[]; isDark: boolean }) {
  const [hover, setHover] = useState<number | null>(null);
  if (days.length === 0) return null;
  const W = 900;
  const H = 180;
  const pad = { l: 8, r: 8, t: 10, b: 6 };
  const maxAbs = Math.max(1, ...days.map((d) => Math.abs(d.profit)));
  const hasLoss = days.some((d) => d.profit < 0);
  const zero = pad.t + (hasLoss ? (H - pad.t - pad.b) / 2 : H - pad.t - pad.b);
  const scale = (hasLoss ? (H - pad.t - pad.b) / 2 : H - pad.t - pad.b) / maxAbs;
  const step = (W - pad.l - pad.r) / days.length;
  const prices = days.filter((d) => d.units > 0).map((d) => d.price);
  // At least ±10% of the average price, so small changes do not look like big swings.
  const avg = prices.reduce((a, b) => a + b, 0) / Math.max(1, prices.length);
  const pMin = Math.min(...prices, avg * 0.9);
  const pMax = Math.max(...prices, avg * 1.1);
  const py = (p: number) => pad.t + (pMax > pMin ? (1 - (p - pMin) / (pMax - pMin)) : 0.5) * (H - pad.t - pad.b);
  const pricePath = days
    .map((d, i) => (d.units > 0 ? `${i === 0 || days[i - 1].units <= 0 ? "M" : "L"}${pad.l + step * (i + 0.5)},${py(d.price)}` : ""))
    .join(" ");
  const d = hover !== null ? days[hover] : null;
  const label = isDark ? "text-slate-400" : "text-slate-500";
  // Tooltip inside the chart, beside the hovered day: to its right on the left half, to its left on the right half.
  const x = hover !== null ? ((hover + 0.5) / days.length) * 100 : 0;
  const side = x > 50 ? "left" : "right";

  return (
    <div>
      <div className={cn("mb-1.5 flex flex-wrap items-center gap-3 text-[11px]", label)}>
        <span className="inline-flex items-center gap-1">
          <span className="h-2.5 w-2.5 rounded-sm bg-emerald-500" /> Profit per hari
        </span>
        <span className="inline-flex items-center gap-1">
          <span className="h-2.5 w-2.5 rounded-sm bg-rose-500" /> Rugi
        </span>
        <span className="inline-flex items-center gap-1">
          <span className="h-0.5 w-4 bg-[#007AFF]" /> Harga jual
        </span>
      </div>
      <div className="relative">
        <svg viewBox={`0 0 ${W} ${H}`} className="h-48 w-full cursor-crosshair" preserveAspectRatio="none" onMouseLeave={() => setHover(null)} role="img" aria-label="Profit dan harga per hari">
          <line x1={pad.l} x2={W - pad.r} y1={zero} y2={zero} className={isDark ? "stroke-slate-700" : "stroke-slate-200"} />
          {hover !== null && (
            <rect x={pad.l + step * hover} y={pad.t} width={step} height={H - pad.t - pad.b} className={isDark ? "fill-slate-700/40" : "fill-slate-200/60"} />
          )}
          {days.map((day, i) => {
            const h = Math.abs(day.profit) * scale;
            return (
              <g key={day.date} onMouseEnter={() => setHover(i)} onClick={() => setHover(i)}>
                <rect x={pad.l + step * i} y={0} width={step} height={H} fill="transparent" />
                <rect
                  x={pad.l + step * i + step * 0.15}
                  y={day.profit >= 0 ? zero - h : zero}
                  width={Math.max(1, step * 0.7)}
                  height={Math.max(1, h)}
                  rx={1.5}
                  className={cn(day.profit >= 0 ? "fill-emerald-500" : "fill-rose-500", hover === null || hover === i ? "opacity-90" : "opacity-45")}
                />
              </g>
            );
          })}
          {prices.length > 1 && <path d={pricePath} fill="none" stroke="#007AFF" strokeWidth={1.8} vectorEffect="non-scaling-stroke" pointerEvents="none" />}
        </svg>
        {d && (
          <div
            role="tooltip"
            style={{ left: `${x}%`, transform: side === "left" ? "translateX(calc(-100% - 14px))" : "translateX(14px)" }}
            className={cn(
              "pointer-events-none absolute top-0 z-20 w-60 rounded-xl border px-3 py-2.5 text-[11.5px] shadow-xl",
              isDark ? "border-slate-700 bg-slate-900 text-slate-200" : "border-slate-200 bg-white text-slate-700",
            )}
          >
            <p className={cn("mb-1.5 text-[12px] font-bold", isDark ? "text-white" : "text-slate-900")}>
              {new Date(`${d.date}T00:00:00`).toLocaleDateString("id-ID", { weekday: "long", day: "numeric", month: "long" })}
            </p>
            <TipRow label="Profit" value={formatRupiah(d.profit)} tone={d.profit < 0 ? "text-rose-600" : "text-emerald-600"} strong />
            {d.units > 0 ? (
              <>
                <TipRow label="Harga jual" value={`${formatRupiah(d.price)}/unit`} />
                <TipRow label="Terjual" value={`${formatNumber(d.units)} unit`} />
              </>
            ) : (
              <TipRow label="Penjualan" value="Tidak terjual" />
            )}
            {d.ad_spend > 0 ? (
              <>
                <TipRow label="Biaya iklan" value={formatRupiah(d.ad_spend)} />
                <TipRow label="ROAS aktual" value={dec(d.roas)} />
                {d.roas_target > 0 && <TipRow label="Target ROAS" value={dec(d.roas_target)} />}
              </>
            ) : (
              <TipRow label="Iklan" value="Tanpa iklan" />
            )}
          </div>
        )}
      </div>
      <div className={cn("mt-1 flex justify-between text-[11px]", label)}>
        <span>{shortDay(days[0].date)}</span>
        {days.length > 2 && <span>{shortDay(days[Math.floor(days.length / 2)].date)}</span>}
        <span>{shortDay(days[days.length - 1].date)}</span>
      </div>
    </div>
  );
}

function TipRow({ label, value, tone, strong }: { label: string; value: string; tone?: string; strong?: boolean }) {
  return (
    <div className="flex items-center justify-between gap-3 py-0.5">
      <span className="text-slate-500">{label}</span>
      <span className={cn("font-mono tabular-nums", strong && "font-bold", tone)}>{value}</span>
    </div>
  );
}

/** Days a combination needs to be recommended (finance/product_history.go minBestDays). */
const MIN_BEST_DAYS = 3;

function ComboTable({ combos, isDark }: { combos: Combo[]; isDark: boolean }) {
  if (combos.length === 0) return null;
  // Combinations that can be recommended first, the ones with too few days after.
  const enough = combos.filter((c) => c.days >= MIN_BEST_DAYS);
  const few = combos.filter((c) => c.days < MIN_BEST_DAYS);
  const head = cn("px-2.5 py-2 text-left text-[11px] font-semibold uppercase tracking-wide", isDark ? "text-slate-400" : "text-slate-500");
  const cell = cn("px-2.5 py-2 text-[12.5px]", isDark ? "text-slate-200" : "text-slate-700");
  const sub = isDark ? "text-slate-500" : "text-slate-400";
  const row = (c: Combo, faded: boolean) => (
    <tr
      key={`${c.price_band}|${c.roas_band}`}
      className={cn(
        "border-b last:border-0",
        isDark ? "border-slate-800" : "border-slate-100",
        c.best && (isDark ? "bg-emerald-950/40" : "bg-emerald-50/70"),
        faded && "opacity-55",
      )}
    >
      <td className={cell}>
        {c.price_band}
        {c.best && (
          <span
            title={`Profit per hari tertinggi di antara kombinasi dengan minimal ${MIN_BEST_DAYS} hari data`}
            className="ml-1.5 cursor-help rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white"
          >
            Terbaik
          </span>
        )}
      </td>
      <td className={cell}>
        {c.roas_band}
        {c.roas > 0 && <span className={sub}> · aktual {dec(c.roas)}</span>}
        {c.roas_target > 0 && <span className={sub}> · target {dec(c.roas_target)}</span>}
      </td>
      <td className={cn(cell, "text-right font-mono font-semibold", c.profit_per_day < 0 && "text-rose-600")}>{formatRupiah(c.profit_per_day)}</td>
      <td className={cn(cell, "text-right")}>{dec(c.margin_pct)}%</td>
      <td className={cn(cell, "text-right")}>{dec(c.units_per_day)}</td>
      <td className={cn(cell, "text-right")}>
        {formatNumber(c.days)}
        {!faded && c.low_data && <span className="ml-1 text-[10.5px] text-amber-600">sedikit</span>}
      </td>
    </tr>
  );
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[640px] border-collapse">
        <thead>
          <tr className={cn("border-b", isDark ? "border-slate-800" : "border-slate-200")}>
            <th className={head}>Harga jual</th>
            <th className={head}>ROAS iklan</th>
            <th className={cn(head, "text-right")}>Profit / hari</th>
            <th className={cn(head, "text-right")}>Margin</th>
            <th className={cn(head, "text-right")}>Unit / hari</th>
            <th className={cn(head, "text-right")}>Hari</th>
          </tr>
        </thead>
        <tbody>
          {enough.length === 0 && (
            <tr>
              <td colSpan={6} className={cn(cell, sub)}>
                Belum ada kombinasi dengan minimal {MIN_BEST_DAYS} hari data.
              </td>
            </tr>
          )}
          {enough.map((c) => row(c, false))}
          {few.length > 0 && (
            <tr className={cn("border-b", isDark ? "border-slate-800 bg-slate-900" : "border-slate-100 bg-slate-50")}>
              <td colSpan={6} className={cn("px-2.5 py-1.5 text-[11px] font-semibold", isDark ? "text-slate-400" : "text-slate-500")}>
                Data belum cukup (kurang dari {MIN_BEST_DAYS} hari) · tidak dipakai untuk rekomendasi karena bisa kebetulan
              </td>
            </tr>
          )}
          {few.map((c) => row(c, true))}
        </tbody>
      </table>
    </div>
  );
}

function Thumb({ src, size }: { src: string; size: number }) {
  const [broken, setBroken] = useState(false);
  if (!src || broken) {
    return (
      <span style={{ width: size, height: size }} className="flex shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-400">
        <ImageOff className="h-3.5 w-3.5" />
      </span>
    );
  }
  // eslint-disable-next-line @next/next/no-img-element -- marketplace images from many hosts
  return <img src={src} alt="" width={size} height={size} loading="lazy" onError={() => setBroken(true)} style={{ width: size, height: size }} className="shrink-0 rounded-lg object-cover" />;
}

/** Product search with suggestions as you type: image, name, SKU and profit. */
function ProductPicker({ products, value, onChange, isDark }: { products: ProductCost[]; value: string; onChange: (key: string) => void; isDark: boolean }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const current = products.find((p) => p.key === value);

  const matches = useMemo(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    return products.filter((p) => words.every((w) => `${p.product_name} ${p.sku}`.toLowerCase().includes(w))).slice(0, 50);
  }, [products, query]);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const pick = (p: ProductCost) => {
    onChange(p.key);
    setOpen(false);
    setQuery("");
  };

  return (
    <div ref={box} className="relative w-full min-w-0 sm:w-[380px]">
      <div
        className={cn(
          "flex h-10 items-center gap-2 rounded-xl border px-2",
          isDark ? "border-slate-700 bg-slate-950" : "border-slate-200 bg-white",
          open && "ring-2 ring-[#007AFF]/30",
        )}
        onClick={() => {
          setOpen(true);
          field.current?.focus();
        }}
      >
        {open || !current ? <Search className="ml-1 h-4 w-4 shrink-0 text-slate-400" /> : <Thumb src={current.image_url} size={28} />}
        <input
          ref={field}
          role="combobox"
          aria-expanded={open}
          aria-controls="profit-history-products"
          aria-label="Cari produk"
          value={open ? query : current?.product_name ?? ""}
          placeholder={current ? current.product_name : "Cari produk…"}
          onFocus={() => setOpen(true)}
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(0);
            setOpen(true);
          }}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setOpen(true);
              setActive((i) => Math.min(i + 1, matches.length - 1));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setActive((i) => Math.max(i - 1, 0));
            } else if (e.key === "Enter" && matches[active]) {
              e.preventDefault();
              pick(matches[active]);
            } else if (e.key === "Escape") {
              setOpen(false);
              field.current?.blur();
            }
          }}
          className={cn("min-w-0 flex-1 truncate bg-transparent text-[12.5px] outline-none", isDark ? "text-white placeholder:text-slate-500" : "text-slate-900 placeholder:text-slate-500")}
        />
        <ChevronDown className="h-4 w-4 shrink-0 text-slate-400" />
      </div>
      {open && (
        <ul
          id="profit-history-products"
          role="listbox"
          className={cn(
            "absolute left-0 right-0 z-30 mt-1 max-h-80 overflow-y-auto rounded-xl border p-1 shadow-lg",
            isDark ? "border-slate-700 bg-slate-900" : "border-slate-200 bg-white",
          )}
        >
          {matches.length === 0 && <li className="px-3 py-2.5 text-[12.5px] text-slate-500">Produk tidak ditemukan.</li>}
          {matches.map((p, i) => (
            <li
              key={p.key}
              role="option"
              aria-selected={p.key === value}
              onMouseDown={(e) => {
                e.preventDefault();
                pick(p);
              }}
              onMouseEnter={() => setActive(i)}
              className={cn(
                "flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5",
                i === active && (isDark ? "bg-slate-800" : "bg-slate-100"),
                p.key === value && "font-semibold",
              )}
            >
              <Thumb src={p.image_url} size={36} />
              <span className="min-w-0 flex-1">
                <span className={cn("block truncate text-[12.5px]", isDark ? "text-white" : "text-slate-900")}>{p.product_name}</span>
                <span className="block truncate text-[11px] text-slate-500">
                  {p.sku || "—"} · {formatNumber(p.units)} terjual
                </span>
              </span>
              <span className={cn("shrink-0 font-mono text-[12px] tabular-nums", p.profit < 0 ? "text-rose-600" : isDark ? "text-emerald-400" : "text-emerald-700")}>
                {formatRupiah(p.profit)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
