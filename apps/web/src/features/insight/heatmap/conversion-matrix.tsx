"use client";

import { CalendarDays, MousePointerClick, ShoppingBag, ShoppingCart, Filter } from "lucide-react";
import { useState, type PointerEvent } from "react";
import { cn, formatNumber } from "@/lib/utils/format";

export type Count = { clicks: number; ad_orders: number; orders: number };
/** Cells show conversion, or store orders while clicks per hour are missing. */
export type Mode = "conversion" | "orders";

export type MatrixCell = Count & { title: string; caption?: string; noClicks?: boolean };
export type MatrixRow = { key: string; label: string; sub?: string; image?: string; total: Count; cells: (MatrixCell | null)[] };

/** Below this a single order swings the rate by 10 points or more. */
export const MIN_CLICKS = 10;

export const rateOf = (c: Count) => (c.clicks > 0 ? (c.ad_orders / c.clicks) * 100 : null);
export const rateText = (v: number | null) =>
  v === null ? "—" : `${v.toLocaleString("id-ID", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}%`;

/** The value a cell is coloured by, null when there is nothing sound to show. */
export function cellOf(c: Count, mode: Mode): number | null {
  if (mode === "orders") return c.orders > 0 ? c.orders : null;
  return c.clicks >= MIN_CLICKS ? rateOf(c) : null;
}

type Hover = { r: number; c: number; x: number; y: number; below: boolean };

export function ConversionMatrix({
  head,
  columns,
  rows,
  mode,
  scale,
  average,
  minCell,
  labelWidth,
  rowHeight,
  storeOrders,
  zoom,
  fill,
}: {
  head: string;
  columns: string[];
  rows: MatrixRow[];
  mode: Mode;
  scale: { color: (v: number) => string; place: (v: number) => number };
  average: string;
  minCell: number;
  labelWidth: number;
  rowHeight: number;
  /** The rows know store orders (days do, products do not). */
  storeOrders: boolean;
  zoom: number;
  fill: boolean;
}) {
  const [hover, setHover] = useState<Hover | null>(null);
  const AVERAGE = 92;

  function track(e: PointerEvent<HTMLElement>) {
    const el = (e.target as HTMLElement).closest<HTMLElement>("[data-cell]");
    if (!el) return setHover(null);
    const [r, c] = el.dataset.cell!.split(":").map(Number);
    if (hover?.r === r && hover.c === c) return;
    const at = el.getBoundingClientRect();
    const below = at.top < 210;
    setHover({ r, c, x: Math.min(window.innerWidth - 128, Math.max(128, at.left + at.width / 2)), y: below ? at.bottom : at.top, below });
  }

  const active = hover ? rows[hover.r]?.cells[hover.c] : null;
  const line = "border-[#E3EAF6] bg-white";
  return (
    <>
      <div className={cn("relative isolate", fill && "min-h-0 flex-1")}>
        <div
          onScroll={() => setHover(null)}
          onPointerMove={track}
          onPointerDown={track}
          onPointerLeave={() => setHover(null)}
          className={fill ? "absolute inset-0 overflow-auto overscroll-contain" : "max-h-[660px] overflow-auto"}
        >
          <table
            className="table-fixed border-separate border-spacing-0 text-[#0B1437]"
            style={{ width: `${100 * Math.max(1, zoom)}%`, minWidth: labelWidth + AVERAGE + columns.length * minCell * zoom, height: fill ? `${100 * Math.max(1, zoom)}%` : undefined }}
          >
            <colgroup>
              <col style={{ width: labelWidth }} />
              {columns.map((c, i) => (
                <col key={i} />
              ))}
              <col style={{ width: AVERAGE }} />
            </colgroup>
            <thead>
              <tr className="h-10">
                <th scope="col" className={cn("sticky top-0 left-0 z-30 border-r border-b px-3 text-left text-[13px] font-bold", line)}>
                  {head}
                </th>
                {columns.map((c, i) => (
                  <th key={i} scope="col" className={cn("sticky top-0 z-20 truncate border-b px-0.5 text-center text-[12px] font-bold", line)}>
                    {c}
                  </th>
                ))}
                <th scope="col" className={cn("sticky top-0 z-20 border-b border-l px-1 text-center text-[12px] font-bold", line)}>
                  {average}
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, ri) => (
                <tr key={r.key} style={{ height: Math.round(rowHeight * (fill ? 0.8 : zoom)) }}>
                  <th scope="row" title={r.label} className={cn("sticky left-0 z-10 border-r border-b px-3 py-0 text-left", line)}>
                    <span className="flex items-center gap-2.5">
                      {r.image && (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img src={r.image} alt="" loading="lazy" onError={(e) => (e.currentTarget.style.display = "none")} className="h-8 w-8 shrink-0 rounded-lg object-cover" />
                      )}
                      <span className="min-w-0">
                        <span className="block truncate text-[12.5px] leading-tight font-semibold">{r.label}</span>
                        {r.sub && <span className="block truncate text-[11px] leading-snug font-normal text-[#5B6B8C]">{r.sub}</span>}
                      </span>
                    </span>
                  </th>
                  {r.cells.map((c, ci) => {
                    if (!c) return <td key={ci} className="border-r border-b border-white bg-white p-0" />;
                    const v = cellOf(c, mode);
                    return (
                      <td
                        key={ci}
                        data-cell={`${ri}:${ci}`}
                        style={{ backgroundColor: v === null ? "#EEF2F8" : scale.color(v) }}
                        className={cn(
                          "border-r border-b border-white p-0 text-center hover:outline-2 hover:-outline-offset-2 hover:outline-[#0B1437]",
                          // Blue and red ends are too dark for dark text.
                          v !== null && (scale.place(v) < 0.1 || scale.place(v) > 0.93) && "text-white",
                        )}
                      >
                        {c.caption && (
                          <>
                            <span className="block text-[11px] leading-tight">{c.caption}</span>
                            <span className="block truncate text-[13px] leading-tight font-bold tabular-nums">{v === null ? "—" : mode === "orders" ? formatNumber(v) : rateText(v)}</span>
                          </>
                        )}
                      </td>
                    );
                  })}
                  <td className="border-b border-l border-[#E3EAF6] bg-[#F7F9FF] text-center text-[12.5px] font-bold tabular-nums">{rateText(rateOf(r.total))}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {active && hover && (
        <div
          role="tooltip"
          style={{ left: hover.x, top: hover.y }}
          className={cn(
            "pointer-events-none fixed z-[60] w-[240px] -translate-x-1/2 rounded-xl bg-[#0B1230] px-3.5 py-3 text-[12px] text-white shadow-xl",
            hover.below ? "mt-2" : "-mt-2 -translate-y-full",
          )}
        >
          {!storeOrders && <p className="mb-0.5 line-clamp-2 leading-snug font-bold">{rows[hover.r].label}</p>}
          <p className="flex items-center gap-1.5 font-bold">
            <CalendarDays className="h-3.5 w-3.5 shrink-0" /> {active.title}
          </p>
          <dl className="mt-2 space-y-1">
            {!active.noClicks && (
              <>
                <TipLine icon={MousePointerClick} label="Klik iklan" value={formatNumber(active.clicks)} />
                <TipLine icon={ShoppingCart} label="Pesanan iklan" value={formatNumber(active.ad_orders)} />
                <TipLine icon={Filter} label="Conversion" value={rateText(rateOf(active))} strong />
              </>
            )}
            {storeOrders && <TipLine icon={ShoppingBag} label="Pesanan toko" value={formatNumber(active.orders)} strong={mode === "orders"} />}
          </dl>
          {active.noClicks ? (
            <p className="mt-1.5 text-[11px] leading-snug text-white/65">Klik iklan per jam belum tersinkron untuk tanggal ini.</p>
          ) : (
            active.clicks > 0 && active.clicks < MIN_CLICKS && <p className="mt-1.5 text-[11px] leading-snug text-white/65">Klik terlalu sedikit untuk diberi warna.</p>
          )}
        </div>
      )}
    </>
  );
}

function TipLine({ icon: Icon, label, value, strong }: { icon: typeof Filter; label: string; value: string; strong?: boolean }) {
  return (
    <div className="flex items-center gap-2">
      <Icon className="h-3.5 w-3.5 shrink-0 text-white/80" />
      <dt className="flex-1 text-white/85">{label}</dt>
      <dd className={cn("tabular-nums", strong ? "font-bold" : "font-medium")}>{value}</dd>
    </div>
  );
}
