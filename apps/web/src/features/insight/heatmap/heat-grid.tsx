"use client";

import { CalendarDays, ImageOff } from "lucide-react";
import { memo, useLayoutEffect, useMemo, useRef, useState, type PointerEvent } from "react";
import {
  DETAILS,
  fmt,
  makeScale,
  ROW_LABEL,
  type ColumnDim,
  type HeatmapGrid,
  type Measures,
  type Metric,
  type PaletteId,
  type RowDim,
  type ScaleMode,
} from "@/features/insight/heatmap/config";
import { cn } from "@/lib/utils/format";

const EMPTY = "#EEF2F8";
const CELL_WIDTH: Record<ColumnDim, number> = { day: 31, week: 40, month: 27, year: 58, weekday_hour: 31, weekday: 64, hour: 36 };
/** Narrowest cell that fitting the page may produce; wider grids scroll. */
const FIT_WIDTH: Record<ColumnDim, number> = { day: 16, week: 24, month: 16, year: 26, weekday_hour: 16, weekday: 44, hour: 16 };
const ROW_HEIGHT = 49;
const HEAD_HEIGHT = [30, 24];

/** A cell to paint: ratios keep their zeros, an amount of zero is no activity. */
export function cellValue(metric: Metric, m: Measures | undefined): number | null {
  if (!m) return null;
  const v = metric.value(m);
  return v === null || (!metric.ratio && v === 0) ? null : v;
}

export function useHeatScale(grid: HeatmapGrid | undefined, metric: Metric, mode: ScaleMode, palette: PaletteId) {
  return useMemo(() => {
    const values = (grid?.cells ?? []).map((c) => cellValue(metric, c.m)).filter((v): v is number => v !== null);
    return { ...makeScale(values, mode, palette, !metric.ratio), count: values.length };
  }, [grid, metric, mode, palette]);
}

function Thumb({ src }: { src: string }) {
  const [broken, setBroken] = useState(false);
  if (!src || broken) {
    return (
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#F1F5FB] text-[#A5B4CC]">
        <ImageOff className="h-4 w-4" />
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img src={src} alt="" loading="lazy" onError={() => setBroken(true)} className="h-9 w-9 shrink-0 rounded-lg object-cover" />
  );
}

type Column = { label: string; title: string; last: boolean };

type TableProps = {
  grid: HeatmapGrid;
  columns: Column[];
  cells: Map<string, Measures>;
  metric: Metric;
  row: RowDim;
  color: (v: number) => string;
  labelWidth: number;
  cellWidth: number;
  rowHeight: number;
};

/** The header of a column group, shortened to the room it has. */
function groupLabel(label: string, width: number): string {
  if (width >= 124) return label;
  const short = label.replace(/(\d+ \p{L}+) \d{4}/u, "$1"); // "27 Des 2026 (Min)" → "27 Des (Min)"
  return width >= 84 ? short : short.replace(/ \(.*\)$/, "");
}

// Memoised apart from the tooltip: moving the pointer must not render thousands of cells.
const HeatTable = memo(function HeatTable({ grid, columns, cells, metric, row, color, labelWidth, cellWidth, rowHeight }: TableProps) {
  const withImage = (row === "product" || row === "variant") && rowHeight >= 40;
  const line = "border-[#E3EAF6] bg-white";
  return (
    <table className="table-fixed border-separate border-spacing-0 text-[#0B1437]" style={{ width: labelWidth + cellWidth * columns.length }}>
      <caption className="sr-only">
        Heatmap {metric.label} per {ROW_LABEL[row]}
      </caption>
      <colgroup>
        <col style={{ width: labelWidth }} />
        {columns.map((_, i) => (
          <col key={i} />
        ))}
      </colgroup>
      <thead>
        <tr style={{ height: HEAD_HEIGHT[0] }}>
          <th rowSpan={2} scope="col" className={cn("sticky top-0 left-0 z-30 border-r border-b px-3 text-left text-[13px] font-bold", line)}>
            {ROW_LABEL[row]}
          </th>
          {grid.groups.map((g) => (
            <th
              key={g.key}
              colSpan={g.columns.length}
              scope="colgroup"
              title={g.label}
              className={cn("sticky top-0 z-20 truncate border-r px-1 text-center font-bold", line, cellWidth * g.columns.length < 124 ? "text-[10.5px]" : "text-[12px]")}
            >
              {groupLabel(g.label, cellWidth * g.columns.length)}
            </th>
          ))}
        </tr>
        <tr style={{ height: HEAD_HEIGHT[1] }}>
          {columns.map((c, i) => (
            <th
              key={i}
              data-head={i}
              scope="col"
              style={{ top: HEAD_HEIGHT[0] }}
              className={cn("sticky z-20 overflow-hidden border-b p-0 text-center font-semibold", line, cellWidth < 20 ? "text-[9.5px]" : "text-[11px]", c.last && "border-r")}
            >
              {cellWidth >= 15 ? c.label : <span className="sr-only">{c.label}</span>}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {grid.rows.map((r, ri) => (
          <tr key={r.key} style={{ height: rowHeight }}>
            <th scope="row" title={r.label} className={cn("sticky left-0 z-10 border-r border-b px-2.5 py-0 text-left font-normal", line)}>
              <span className="flex items-center gap-2.5">
                {withImage && <Thumb src={r.image_url} />}
                <span className="min-w-0">
                  <span className="block truncate text-[12.5px] leading-tight font-semibold">{r.label}</span>
                  {rowHeight >= 38 && (
                    <span className="block truncate text-[11px] leading-snug text-[#5B6B8C]">
                      {r.sub || `Total ${fmt(metric.value(r.total), metric.format)}`}
                    </span>
                  )}
                </span>
              </span>
            </th>
            {columns.map((_, ci) => {
              const v = cellValue(metric, cells.get(`${ri}:${ci}`));
              return (
                <td
                  key={ci}
                  data-cell={`${ri}:${ci}`}
                  style={{ backgroundColor: v === null ? EMPTY : color(v) }}
                  className="border-r border-b border-white p-0 hover:outline-2 hover:-outline-offset-2 hover:outline-[#0B1437]"
                />
              );
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
});

type Hover = { r: number; c: number; x: number; y: number; below: boolean };

/**
 * The heatmap. Cells always stretch to the width they are given; with `fill`
 * the rows also stretch to the height, so the grid follows the window.
 * `zoom` multiplies that size.
 */
export function HeatGrid({
  grid,
  metric,
  row,
  column,
  color,
  zoom,
  fill = false,
}: {
  grid: HeatmapGrid;
  metric: Metric;
  row: RowDim;
  column: ColumnDim;
  color: (v: number) => string;
  zoom: number;
  fill?: boolean;
}) {
  const scroller = useRef<HTMLDivElement>(null);
  const center = useRef<number | null>(null); // middle of the view, as a share of the grid width
  const [box, setBox] = useState<{ w: number; h: number } | null>(null);
  const [hover, setHover] = useState<Hover | null>(null);
  const columns = useMemo<Column[]>(() => grid.groups.flatMap((g) => g.columns.map((c, i) => ({ ...c, last: i === g.columns.length - 1 }))), [grid]);
  const cells = useMemo(() => new Map(grid.cells.map((c) => [`${c.r}:${c.c}`, c.m])), [grid]);
  const lastUsed = useMemo(() => grid.cells.reduce((m, c) => Math.max(m, c.c), -1), [grid]);

  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const measure = () => setBox((b) => (b?.w === el.clientWidth && b.h === el.clientHeight ? b : { w: el.clientWidth, h: el.clientHeight }));
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  const width = box?.w ?? 0;
  const labelWidth = width < 640 ? 150 : fill ? 280 : 232;
  const cellWidth = Math.max((fill ? FIT_WIDTH : CELL_WIDTH)[column], (width - labelWidth) / Math.max(1, columns.length)) * zoom;
  const fitHeight = ((box?.h ?? 0) - HEAD_HEIGHT[0] - HEAD_HEIGHT[1]) / Math.max(1, grid.rows.length);
  // Taller rows than this add no detail, so a zoom mostly widens the cells.
  const rowHeight = Math.min(120, Math.max(22, Math.floor((fill ? Math.max(34, fitHeight) : ROW_HEIGHT) * zoom)));
  const ready = box !== null;

  // Resizing keeps the part being looked at in view.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (el && center.current !== null) el.scrollLeft = center.current * el.scrollWidth - el.clientWidth / 2;
    setHover(null);
  }, [cellWidth, rowHeight]);

  // Long periods open at their most recent activity.
  useLayoutEffect(() => {
    const el = scroller.current;
    const target = el?.querySelector<HTMLElement>(`[data-head="${lastUsed}"]`);
    if (el && target) {
      el.scrollLeft = target.offsetLeft + target.offsetWidth * 2 - el.clientWidth;
      center.current = (el.scrollLeft + el.clientWidth / 2) / el.scrollWidth;
    }
    setHover(null);
  }, [grid, lastUsed, ready]);

  function track(e: PointerEvent<HTMLElement>) {
    const el = (e.target as HTMLElement).closest<HTMLElement>("[data-cell]");
    if (!el) return setHover(null);
    const [r, c] = el.dataset.cell!.split(":").map(Number);
    if (hover?.r === r && hover.c === c) return;
    const at = el.getBoundingClientRect();
    setHover({
      r,
      c,
      x: Math.min(window.innerWidth - 140, Math.max(140, at.left + at.width / 2)),
      y: at.top < 270 ? at.bottom : at.top,
      below: at.top < 270,
    });
  }

  const active = hover && grid.rows[hover.r] && columns[hover.c] ? hover : null;
  const activeMeasures = active ? cells.get(`${active.r}:${active.c}`) : undefined;

  return (
    <>
      <div
        ref={scroller}
        onScroll={(e) => {
          const el = e.currentTarget;
          center.current = (el.scrollLeft + el.clientWidth / 2) / el.scrollWidth;
          setHover(null);
        }}
        onPointerMove={track}
        onPointerDown={track}
        onPointerLeave={() => setHover(null)}
        className={cn("relative isolate", fill ? "min-h-0 flex-1 overflow-auto overscroll-contain" : "overflow-x-auto")}
      >
        {ready && (
          <HeatTable
            grid={grid}
            columns={columns}
            cells={cells}
            metric={metric}
            row={row}
            color={color}
            labelWidth={labelWidth}
            cellWidth={cellWidth}
            rowHeight={rowHeight}
          />
        )}
      </div>

      {active && (
        <div
          role="tooltip"
          style={{ left: active.x, top: active.y }}
          className={cn(
            "pointer-events-none fixed z-[60] w-[264px] -translate-x-1/2 rounded-xl bg-[#0B1230] px-3.5 py-3 text-white shadow-xl",
            active.below ? "mt-2" : "-mt-2 -translate-y-full",
          )}
        >
          <p className="line-clamp-2 text-[12.5px] leading-snug font-bold">{grid.rows[active.r].label}</p>
          {grid.rows[active.r].sub && <p className="truncate text-[11px] text-white/65">{grid.rows[active.r].sub}</p>}
          <p className="mt-1 flex items-center gap-1.5 text-[11.5px] text-white/85">
            <CalendarDays className="h-3.5 w-3.5 shrink-0" />
            {columns[active.c].title}
          </p>
          {activeMeasures ? (
            <dl className="mt-2 space-y-1 text-[12px]">
              {metricLine(metric, activeMeasures) && (
                <div className="flex justify-between gap-3 border-b border-white/15 pb-1 font-bold">
                  <dt>{metric.label}</dt>
                  <dd>{metricLine(metric, activeMeasures)}</dd>
                </div>
              )}
              {DETAILS[metric.source].map((d) => (
                <div key={d.label} className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: d.color }} />
                  <dt className="flex-1 text-white/85">{d.label}</dt>
                  <dd className="font-semibold tabular-nums">{d.text(activeMeasures)}</dd>
                </div>
              ))}
            </dl>
          ) : (
            <p className="mt-2 text-[12px] text-white/70">Tidak ada aktivitas.</p>
          )}
        </div>
      )}
    </>
  );
}

/** The chosen metric, unless the source's own lines already show it. */
function metricLine(metric: Metric, m: Measures): string | null {
  const text = fmt(metric.value(m), metric.format);
  return DETAILS[metric.source].some((d) => d.text(m) === text) ? null : text;
}
