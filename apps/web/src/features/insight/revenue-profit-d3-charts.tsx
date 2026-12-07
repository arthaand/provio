"use client";

import { max, min } from "d3-array";
import { scaleBand, scaleLinear } from "d3-scale";
import {
  arc as d3Arc,
  area as d3Area,
  curveMonotoneX,
  line as d3Line,
  pie as d3Pie,
  type PieArcDatum,
  stack as d3Stack,
} from "d3-shape";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

export type D3DailyPoint = {
  day_index: number;
  current_date: string;
  comparison_date: string;
  current_orders: number;
  comparison_orders: number;
  current_gross_revenue: number;
  current_net_revenue: number;
  comparison_net_revenue: number;
  current_total_cost: number;
  comparison_total_cost: number;
  current_net_profit: number;
  comparison_net_profit: number;
  cogs: number;
  marketplace_fees: number;
  shipping_costs: number;
  marketing_costs: number;
  operational_costs: number;
  other_costs: number;
  gross_margin_pct: number;
  net_margin_pct: number;
  cost_to_revenue_ratio_pct: number;
};

export type D3RevVsCostItem = {
  period: string;
  netRevenue: number;
  totalCost: number;
  netProfit: number;
};

export type D3CostPieItem = {
  key: string;
  name: string;
  value: number;
  share: number;
  color: string;
  drilldownKey?: string;
};

export type D3CostCompareItem = {
  key: string;
  name: string;
  current: number;
  previous: number;
  diffPct: number | null;
  drilldownKey?: string;
};

function useContainerWidth(initial = 640) {
  const ref = useRef<HTMLDivElement | null>(null);
  const [width, setWidth] = useState(initial);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => {
      const w = el.getBoundingClientRect().width;
      if (w > 40) setWidth(Math.floor(w));
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => measure());
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  return { ref, width };
}

function shortDateLabel(iso: string, fallbackIndex: number): string {
  if (!iso || iso.length < 10) return `H-${fallbackIndex + 1}`;
  const [, m, d] = iso.split("-");
  const months = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
  const mi = Number(m) - 1;
  return mi >= 0 && mi < 12 ? `${Number(d)} ${months[mi]}` : iso.slice(5);
}

function LegendRow({
  items,
  darkMode,
}: {
  items: { label: string; color: string; dashed?: boolean }[];
  darkMode: boolean;
}) {
  return (
    <div className="mt-2.5 flex flex-wrap items-center justify-center gap-x-4 gap-y-1.5 text-[11.5px]">
      {items.map((it) => (
        <span
          key={it.label}
          className={cn("inline-flex items-center gap-1.5 font-medium", darkMode ? "text-slate-300" : "text-[#475569]")}
        >
          {it.dashed ? (
            <span className="inline-block h-0.5 w-3.5 border-t-2 border-dashed" style={{ borderColor: it.color }} />
          ) : (
            <span className="inline-block h-2.5 w-2.5 rounded-full" style={{ backgroundColor: it.color }} />
          )}
          <span>{it.label}</span>
        </span>
      ))}
    </div>
  );
}

function FloatingTooltip({
  x,
  containerWidth,
  darkMode,
  children,
}: {
  x: number;
  containerWidth: number;
  darkMode: boolean;
  children: React.ReactNode;
}) {
  const alignRight = x > containerWidth * 0.58;
  return (
    <div
      style={{
        left: alignRight ? undefined : Math.max(8, x + 14),
        right: alignRight ? Math.max(8, containerWidth - x + 14) : undefined,
        top: 10,
      }}
      className={cn(
        "pointer-events-none absolute z-20 min-w-[205px] rounded-xl border px-3 py-2.5 text-[11.5px] shadow-lg backdrop-blur-md",
        darkMode
          ? "border-slate-700 bg-slate-900/95 text-slate-100"
          : "border-[#E2E8F0] bg-white/95 text-[#0F172A]",
      )}
    >
      {children}
    </div>
  );
}

// ============================================================================
// 1. D3 Revenue & Profit Trend (Area + Dual Line + Interactive Crosshair)
// ============================================================================

export function D3RevenueProfitTrendChart({
  data,
  currentLabel,
  comparisonLabel,
  darkMode,
}: {
  data: D3DailyPoint[];
  currentLabel: string;
  comparisonLabel: string;
  darkMode: boolean;
}) {
  const { ref, width } = useContainerWidth(640);
  const gradId = useId().replace(/:/g, "");
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const height = 248;
  const margin = { top: 12, right: 16, bottom: 28, left: 68 };
  const innerW = Math.max(40, width - margin.left - margin.right);
  const innerH = Math.max(40, height - margin.top - margin.bottom);

  const computed = useMemo(() => {
    if (data.length === 0) return null;
    const maxVal =
      max(data, (d) => Math.max(d.current_net_revenue, d.comparison_net_revenue, d.current_net_profit, 0)) ?? 0;
    const minVal = min(data, (d) => Math.min(0, d.current_net_profit)) ?? 0;
    const yTop = maxVal > 0 ? maxVal * 1.1 : 100_000;
    const yBot = minVal < 0 ? minVal * 1.12 : 0;

    const xScale = scaleLinear()
      .domain([0, Math.max(1, data.length - 1)])
      .range([0, innerW]);

    const yScale = scaleLinear().domain([yBot, yTop]).nice(5).range([innerH, 0]);
    const zeroY = yScale(0);

    const revArea = d3Area<D3DailyPoint>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y0(zeroY)
      .y1((d) => yScale(d.current_net_revenue))
      .curve(curveMonotoneX);

    const revLine = d3Line<D3DailyPoint>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y((d) => yScale(d.current_net_revenue))
      .curve(curveMonotoneX);

    const compLine = d3Line<D3DailyPoint>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y((d) => yScale(d.comparison_net_revenue))
      .curve(curveMonotoneX);

    const profitLine = d3Line<D3DailyPoint>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y((d) => yScale(d.current_net_profit))
      .curve(curveMonotoneX);

    const xTicks: number[] = [];
    const step = Math.max(1, Math.ceil(data.length / 7));
    for (let i = 0; i < data.length; i += step) xTicks.push(i);
    if (data.length > 1 && xTicks[xTicks.length - 1] !== data.length - 1) {
      if (data.length - 1 - xTicks[xTicks.length - 1] > step * 0.45) xTicks.push(data.length - 1);
    }

    return {
      xScale,
      yScale,
      zeroY,
      yTicks: yScale.ticks(5),
      xTicks,
      revAreaPath: revArea(data) ?? "",
      revLinePath: revLine(data) ?? "",
      compLinePath: compLine(data) ?? "",
      profitLinePath: profitLine(data) ?? "",
    };
  }, [data, innerW, innerH]);

  if (!computed || data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Belum ada data tren harian pada periode ini.
      </div>
    );
  }

  const gridStroke = darkMode ? "#1E293B" : "#F1F5F9";
  const axisColor = darkMode ? "#94A3B8" : "#64748B";
  const activePoint = hoverIdx !== null ? data[hoverIdx] : null;
  const activeX =
    hoverIdx !== null ? (data.length === 1 ? innerW / 2 : computed.xScale(hoverIdx)) : 0;

  return (
    <div ref={ref} className="relative w-full select-none">
      <svg
        width={width}
        height={height}
        className="overflow-visible"
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = e.clientX - rect.left - margin.left;
          if (data.length === 1) {
            setHoverIdx(0);
            return;
          }
          const idx = Math.round(computed.xScale.invert(Math.max(0, Math.min(innerW, relX))));
          setHoverIdx(Math.max(0, Math.min(data.length - 1, idx)));
        }}
        onMouseLeave={() => setHoverIdx(null)}
      >
        <defs>
          <linearGradient id={`d3-rev-grad-${gradId}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#2563EB" stopOpacity={0.24} />
            <stop offset="100%" stopColor="#2563EB" stopOpacity={0.01} />
          </linearGradient>
        </defs>

        <g transform={`translate(${margin.left},${margin.top})`}>
          {/* Y Gridlines & Labels */}
          {computed.yTicks.map((t) => {
            const y = computed.yScale(t);
            return (
              <g key={t} transform={`translate(0,${y})`}>
                <line
                  x1={0}
                  x2={innerW}
                  stroke={t === 0 ? (darkMode ? "#334155" : "#CBD5E1") : gridStroke}
                  strokeDasharray={t === 0 ? undefined : "3,3"}
                />
                <text
                  x={-10}
                  dy="0.32em"
                  textAnchor="end"
                  fill={axisColor}
                  fontSize={11}
                  className="font-mono"
                >
                  {formatIDRCompact(t)}
                </text>
              </g>
            );
          })}

          {/* X Axis Labels */}
          {computed.xTicks.map((idx) => {
            const x = data.length === 1 ? innerW / 2 : computed.xScale(idx);
            return (
              <text
                key={idx}
                x={x}
                y={innerH + 20}
                textAnchor="middle"
                fill={axisColor}
                fontSize={11}
              >
                {shortDateLabel(data[idx].current_date, idx)}
              </text>
            );
          })}

          {/* D3 Area & Lines */}
          {data.length > 1 ? (
            <>
              <path d={computed.revAreaPath} fill={`url(#d3-rev-grad-${gradId})`} />
              <path
                d={computed.compLinePath}
                fill="none"
                stroke="#94A3B8"
                strokeWidth={1.8}
                strokeDasharray="5,4"
              />
              <path d={computed.revLinePath} fill="none" stroke="#2563EB" strokeWidth={2.3} />
              <path d={computed.profitLinePath} fill="none" stroke="#10B981" strokeWidth={2.3} />
            </>
          ) : (
            <>
              <circle cx={innerW / 2} cy={computed.yScale(data[0].comparison_net_revenue)} r={5} fill="#94A3B8" />
              <circle cx={innerW / 2} cy={computed.yScale(data[0].current_net_revenue)} r={6} fill="#2563EB" />
              <circle cx={innerW / 2} cy={computed.yScale(data[0].current_net_profit)} r={5} fill="#10B981" />
            </>
          )}

          {/* Hover Crosshair & Active Dots */}
          {activePoint && (
            <g>
              <line
                x1={activeX}
                x2={activeX}
                y1={0}
                y2={innerH}
                stroke={darkMode ? "#475569" : "#94A3B8"}
                strokeDasharray="3,3"
              />
              <circle
                cx={activeX}
                cy={computed.yScale(activePoint.comparison_net_revenue)}
                r={4}
                fill="#94A3B8"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
              <circle
                cx={activeX}
                cy={computed.yScale(activePoint.current_net_revenue)}
                r={4.8}
                fill="#2563EB"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
              <circle
                cx={activeX}
                cy={computed.yScale(activePoint.current_net_profit)}
                r={4.8}
                fill="#10B981"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
            </g>
          )}
        </g>
      </svg>

      {activePoint && (
        <FloatingTooltip x={margin.left + activeX} containerWidth={width} darkMode={darkMode}>
          <div className="mb-1.5 flex items-center justify-between gap-3 border-b border-current/10 pb-1">
            <span className="font-bold">{shortDateLabel(activePoint.current_date, activePoint.day_index - 1)}</span>
            <span className="font-mono text-[10.5px] opacity-75">
              {formatNumber(activePoint.current_orders)} pesanan
            </span>
          </div>
          <div className="space-y-1">
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#2563EB]" />
                <span>Net Rev ({currentLabel})</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(activePoint.current_net_revenue)}</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5 opacity-80">
                <span className="h-2 w-2 rounded-full bg-[#94A3B8]" />
                <span>Pembanding ({shortDateLabel(activePoint.comparison_date, activePoint.day_index - 1)})</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(activePoint.comparison_net_revenue)}</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#10B981]" />
                <span>Net Profit</span>
              </span>
              <strong
                className={cn(
                  "font-mono tabular-nums",
                  activePoint.current_net_profit >= 0 ? "text-[#10B981]" : "text-[#EF4444]",
                )}
              >
                {formatIDR(activePoint.current_net_profit)}
              </strong>
            </div>
          </div>
        </FloatingTooltip>
      )}

      <LegendRow
        darkMode={darkMode}
        items={[
          { label: `Net Revenue (${currentLabel})`, color: "#2563EB" },
          { label: `Net Revenue (${comparisonLabel})`, color: "#94A3B8", dashed: true },
          { label: "Net Profit (Current)", color: "#10B981" },
        ]}
      />
    </div>
  );
}

// ============================================================================
// 2. D3 Revenue vs Total Cost Grouped Bar Chart
// ============================================================================

export function D3RevenueVsCostBarChart({
  data,
  darkMode,
}: {
  data: D3RevVsCostItem[];
  darkMode: boolean;
}) {
  const { ref, width } = useContainerWidth(460);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const height = 248;
  const margin = { top: 12, right: 14, bottom: 28, left: 68 };
  const innerW = Math.max(40, width - margin.left - margin.right);
  const innerH = Math.max(40, height - margin.top - margin.bottom);

  const series = [
    { key: "netRevenue" as const, label: "Net Revenue", color: "#2563EB" },
    { key: "totalCost" as const, label: "Total Cost", color: "#F59E0B" },
    { key: "netProfit" as const, label: "Net Profit", color: "#10B981" },
  ];

  const computed = useMemo(() => {
    if (data.length === 0) return null;
    const maxVal = max(data, (d) => Math.max(d.netRevenue, d.totalCost, d.netProfit, 0)) ?? 0;
    const minVal = min(data, (d) => Math.min(0, d.netProfit)) ?? 0;
    const yTop = maxVal > 0 ? maxVal * 1.12 : 100_000;
    const yBot = minVal < 0 ? minVal * 1.15 : 0;

    const x0 = scaleBand<string>()
      .domain(data.map((d) => d.period))
      .range([0, innerW])
      .paddingInner(0.28)
      .paddingOuter(0.14);

    const x1 = scaleBand<string>()
      .domain(series.map((s) => s.key))
      .range([0, x0.bandwidth()])
      .padding(0.14);

    const yScale = scaleLinear().domain([yBot, yTop]).nice(5).range([innerH, 0]);

    return {
      x0,
      x1,
      yScale,
      zeroY: yScale(0),
      yTicks: yScale.ticks(5),
    };
  }, [data, innerW, innerH]);

  if (!computed || data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Belum ada data perbandingan periode.
      </div>
    );
  }

  const gridStroke = darkMode ? "#1E293B" : "#F1F5F9";
  const axisColor = darkMode ? "#94A3B8" : "#64748B";
  const hovered = hoverIdx !== null ? data[hoverIdx] : null;
  const hoveredX =
    hovered && computed.x0(hovered.period) !== undefined
      ? (computed.x0(hovered.period) ?? 0) + computed.x0.bandwidth() / 2
      : 0;

  return (
    <div ref={ref} className="relative w-full select-none">
      <svg width={width} height={height} className="overflow-visible" onMouseLeave={() => setHoverIdx(null)}>
        <g transform={`translate(${margin.left},${margin.top})`}>
          {computed.yTicks.map((t) => {
            const y = computed.yScale(t);
            return (
              <g key={t} transform={`translate(0,${y})`}>
                <line
                  x1={0}
                  x2={innerW}
                  stroke={t === 0 ? (darkMode ? "#334155" : "#CBD5E1") : gridStroke}
                  strokeDasharray={t === 0 ? undefined : "3,3"}
                />
                <text x={-10} dy="0.32em" textAnchor="end" fill={axisColor} fontSize={11} className="font-mono">
                  {formatIDRCompact(t)}
                </text>
              </g>
            );
          })}

          {data.map((d, idx) => {
            const gx = computed.x0(d.period) ?? 0;
            const bw = computed.x0.bandwidth();
            const isHover = hoverIdx === idx;
            return (
              <g
                key={d.period}
                transform={`translate(${gx},0)`}
                onMouseEnter={() => setHoverIdx(idx)}
                className="cursor-pointer"
              >
                <rect
                  x={-6}
                  y={0}
                  width={bw + 12}
                  height={innerH}
                  rx={8}
                  fill={isHover ? (darkMode ? "rgba(59,130,246,0.08)" : "rgba(37,99,235,0.05)") : "transparent"}
                />
                {series.map((s) => {
                  const val = d[s.key];
                  const sx = computed.x1(s.key) ?? 0;
                  const sw = Math.min(34, computed.x1.bandwidth());
                  const xOffset = sx + (computed.x1.bandwidth() - sw) / 2;
                  const yPos = val >= 0 ? computed.yScale(val) : computed.zeroY;
                  const barH = Math.max(2, Math.abs(computed.yScale(val) - computed.zeroY));
                  return (
                    <rect
                      key={s.key}
                      x={xOffset}
                      y={yPos}
                      width={sw}
                      height={barH}
                      rx={Math.min(5, sw / 2)}
                      fill={val < 0 && s.key === "netProfit" ? "#EF4444" : s.color}
                      opacity={hoverIdx === null || isHover ? 1 : 0.65}
                    />
                  );
                })}
                <text x={bw / 2} y={innerH + 20} textAnchor="middle" fill={axisColor} fontSize={11}>
                  {d.period}
                </text>
              </g>
            );
          })}
        </g>
      </svg>

      {hovered && (
        <FloatingTooltip x={margin.left + hoveredX} containerWidth={width} darkMode={darkMode}>
          <p className="mb-1.5 border-b border-current/10 pb-1 font-bold">{hovered.period}</p>
          <div className="space-y-1">
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#2563EB]" />
                <span>Net Revenue</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(hovered.netRevenue)}</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#F59E0B]" />
                <span>Total Cost</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(hovered.totalCost)}</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#10B981]" />
                <span>Net Profit</span>
              </span>
              <strong
                className={cn("font-mono tabular-nums", hovered.netProfit >= 0 ? "text-[#10B981]" : "text-[#EF4444]")}
              >
                {formatIDR(hovered.netProfit)}
              </strong>
            </div>
          </div>
        </FloatingTooltip>
      )}

      <LegendRow
        darkMode={darkMode}
        items={series.map((s) => ({ label: s.label, color: s.color }))}
      />
    </div>
  );
}

// ============================================================================
// 3. D3 Cost Breakdown Stacked Area Chart
// ============================================================================

const STACK_KEYS = [
  { key: "cogs", label: "COGS", color: "#2563EB" },
  { key: "marketplace_fees", label: "Marketplace Fees", color: "#0EA5E9" },
  { key: "marketing_costs", label: "Marketing", color: "#F59E0B" },
  { key: "shipping_costs", label: "Shipping", color: "#6366F1" },
  { key: "operational_costs", label: "Operational", color: "#10B981" },
] as const;

export function D3CostBreakdownStackedChart({
  data,
  darkMode,
}: {
  data: D3DailyPoint[];
  darkMode: boolean;
}) {
  const { ref, width } = useContainerWidth(640);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const height = 248;
  const margin = { top: 12, right: 16, bottom: 28, left: 68 };
  const innerW = Math.max(40, width - margin.left - margin.right);
  const innerH = Math.max(40, height - margin.top - margin.bottom);

  const computed = useMemo(() => {
    if (data.length === 0) return null;
    const stackGen = d3Stack<D3DailyPoint>().keys(STACK_KEYS.map((k) => k.key));
    const stacked = stackGen(data);
    const maxSum =
      max(stacked[stacked.length - 1], (pt) => pt[1]) ?? 0;

    const xScale = scaleLinear()
      .domain([0, Math.max(1, data.length - 1)])
      .range([0, innerW]);

    const yScale = scaleLinear()
      .domain([0, maxSum > 0 ? maxSum * 1.08 : 100_000])
      .nice(5)
      .range([innerH, 0]);

    const areaGen = d3Area<[number, number]>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y0((pt) => yScale(pt[0]))
      .y1((pt) => yScale(pt[1]))
      .curve(curveMonotoneX);

    const topLineGen = d3Line<[number, number]>()
      .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
      .y((pt) => yScale(pt[1]))
      .curve(curveMonotoneX);

    const layers = stacked.map((layer, idx) => {
      const tuples = layer.map((pt) => [pt[0], pt[1]] as [number, number]);
      return {
        meta: STACK_KEYS[idx],
        areaPath: areaGen(tuples) ?? "",
        linePath: topLineGen(tuples) ?? "",
      };
    });

    const xTicks: number[] = [];
    const step = Math.max(1, Math.ceil(data.length / 7));
    for (let i = 0; i < data.length; i += step) xTicks.push(i);
    if (data.length > 1 && xTicks[xTicks.length - 1] !== data.length - 1) {
      if (data.length - 1 - xTicks[xTicks.length - 1] > step * 0.45) xTicks.push(data.length - 1);
    }

    return { xScale, yScale, yTicks: yScale.ticks(5), xTicks, layers };
  }, [data, innerW, innerH]);

  if (!computed || data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Belum ada data pergerakan biaya harian.
      </div>
    );
  }

  const gridStroke = darkMode ? "#1E293B" : "#F1F5F9";
  const axisColor = darkMode ? "#94A3B8" : "#64748B";
  const activePoint = hoverIdx !== null ? data[hoverIdx] : null;
  const activeX = hoverIdx !== null ? (data.length === 1 ? innerW / 2 : computed.xScale(hoverIdx)) : 0;

  return (
    <div ref={ref} className="relative w-full select-none">
      <svg
        width={width}
        height={height}
        className="overflow-visible"
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = e.clientX - rect.left - margin.left;
          if (data.length === 1) {
            setHoverIdx(0);
            return;
          }
          const idx = Math.round(computed.xScale.invert(Math.max(0, Math.min(innerW, relX))));
          setHoverIdx(Math.max(0, Math.min(data.length - 1, idx)));
        }}
        onMouseLeave={() => setHoverIdx(null)}
      >
        <g transform={`translate(${margin.left},${margin.top})`}>
          {computed.yTicks.map((t) => {
            const y = computed.yScale(t);
            return (
              <g key={t} transform={`translate(0,${y})`}>
                <line x1={0} x2={innerW} stroke={gridStroke} strokeDasharray={t === 0 ? undefined : "3,3"} />
                <text x={-10} dy="0.32em" textAnchor="end" fill={axisColor} fontSize={11} className="font-mono">
                  {formatIDRCompact(t)}
                </text>
              </g>
            );
          })}

          {computed.xTicks.map((idx) => (
            <text
              key={idx}
              x={data.length === 1 ? innerW / 2 : computed.xScale(idx)}
              y={innerH + 20}
              textAnchor="middle"
              fill={axisColor}
              fontSize={11}
            >
              {shortDateLabel(data[idx].current_date, idx)}
            </text>
          ))}

          {computed.layers.map((l) => (
            <g key={l.meta.key}>
              <path d={l.areaPath} fill={l.meta.color} fillOpacity={darkMode ? 0.52 : 0.68} />
              <path d={l.linePath} fill="none" stroke={l.meta.color} strokeWidth={1.3} />
            </g>
          ))}

          {activePoint && (
            <line
              x1={activeX}
              x2={activeX}
              y1={0}
              y2={innerH}
              stroke={darkMode ? "#94A3B8" : "#475569"}
              strokeDasharray="3,3"
            />
          )}
        </g>
      </svg>

      {activePoint && (
        <FloatingTooltip x={margin.left + activeX} containerWidth={width} darkMode={darkMode}>
          <div className="mb-1.5 flex items-center justify-between gap-3 border-b border-current/10 pb-1">
            <span className="font-bold">{shortDateLabel(activePoint.current_date, activePoint.day_index - 1)}</span>
            <span className="font-mono text-[11px] font-bold">
              Total {formatIDRCompact(activePoint.current_total_cost)}
            </span>
          </div>
          <div className="space-y-1">
            {STACK_KEYS.slice()
              .reverse()
              .map((sk) => (
                <div key={sk.key} className="flex items-center justify-between gap-4">
                  <span className="inline-flex items-center gap-1.5">
                    <span className="h-2 w-2 rounded-full" style={{ backgroundColor: sk.color }} />
                    <span>{sk.label}</span>
                  </span>
                  <strong className="font-mono tabular-nums">{formatIDR(activePoint[sk.key])}</strong>
                </div>
              ))}
          </div>
        </FloatingTooltip>
      )}

      <LegendRow
        darkMode={darkMode}
        items={STACK_KEYS.map((k) => ({ label: k.label, color: k.color }))}
      />
    </div>
  );
}

// ============================================================================
// 4. D3 Cost Distribution Donut Chart (d3.pie + d3.arc + Interactive Center)
// ============================================================================

export function D3CostDistributionDonutChart({
  data,
  totalCost,
  darkMode,
  onSelectSlice,
}: {
  data: D3CostPieItem[];
  totalCost: number;
  darkMode: boolean;
  onSelectSlice?: (drilldownKey: string) => void;
}) {
  const [hoverKey, setHoverKey] = useState<string | null>(null);

  const size = 206;
  const outerR = 86;
  const innerR = 56;

  const arcs = useMemo(() => {
    const pieGen = d3Pie<D3CostPieItem>()
      .value((d) => d.value)
      .sort(null)
      .padAngle(0.022);
    const arcNormal = d3Arc<PieArcDatum<D3CostPieItem>>().innerRadius(innerR).outerRadius(outerR).cornerRadius(5);
    const arcHover = d3Arc<PieArcDatum<D3CostPieItem>>()
      .innerRadius(innerR - 1)
      .outerRadius(outerR + 6)
      .cornerRadius(6);

    return pieGen(data).map((datum) => ({
      datum,
      normalPath: arcNormal(datum) ?? "",
      hoverPath: arcHover(datum) ?? "",
    }));
  }, [data]);

  if (data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Tidak ada beban biaya tercatat pada periode ini.
      </div>
    );
  }

  const activeItem = hoverKey ? data.find((d) => d.key === hoverKey) ?? null : null;

  return (
    <div className="grid h-[275px] grid-cols-1 items-center gap-3 sm:grid-cols-12">
      <div className="flex items-center justify-center sm:col-span-6">
        <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="overflow-visible">
          <g transform={`translate(${size / 2},${size / 2})`}>
            {arcs.map(({ datum, normalPath, hoverPath }) => {
              const isHover = hoverKey === datum.data.key;
              return (
                <path
                  key={datum.data.key}
                  d={isHover ? hoverPath : normalPath}
                  fill={datum.data.color}
                  opacity={hoverKey === null || isHover ? 1 : 0.55}
                  className="cursor-pointer transition-opacity duration-150"
                  onMouseEnter={() => setHoverKey(datum.data.key)}
                  onMouseLeave={() => setHoverKey(null)}
                  onClick={() => {
                    if (datum.data.drilldownKey && onSelectSlice) {
                      onSelectSlice(datum.data.drilldownKey);
                    }
                  }}
                />
              );
            })}

            {/* Center Metric Label */}
            <text
              y={-12}
              textAnchor="middle"
              fill={darkMode ? "#94A3B8" : "#64748B"}
              fontSize={10.5}
              fontWeight={600}
            >
              {activeItem ? activeItem.name.slice(0, 16) : "Total Cost"}
            </text>
            <text
              y={8}
              textAnchor="middle"
              fill={darkMode ? "#F8FAFC" : "#0F172A"}
              fontSize={14.5}
              fontWeight={700}
              className="font-mono"
            >
              {formatIDRCompact(activeItem ? activeItem.value : totalCost)}
            </text>
            <text
              y={24}
              textAnchor="middle"
              fill={activeItem ? activeItem.color : "#2563EB"}
              fontSize={11}
              fontWeight={700}
              className="font-mono"
            >
              {activeItem ? `${activeItem.share.toFixed(1)}%` : "100%"}
            </text>
          </g>
        </svg>
      </div>

      {/* Interactive D3 Legend List */}
      <div className="space-y-1.5 overflow-y-auto pr-1 text-[11.5px] sm:col-span-6">
        {data.map((item) => {
          const isHover = hoverKey === item.key;
          return (
            <button
              key={item.key}
              type="button"
              onMouseEnter={() => setHoverKey(item.key)}
              onMouseLeave={() => setHoverKey(null)}
              onClick={() => {
                if (item.drilldownKey && onSelectSlice) onSelectSlice(item.drilldownKey);
              }}
              className={cn(
                "flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left transition",
                isHover
                  ? darkMode
                    ? "bg-slate-800 text-white"
                    : "bg-[#EFF6FF] text-[#0F172A]"
                  : darkMode
                    ? "text-slate-300 hover:bg-slate-800/60"
                    : "text-[#334155] hover:bg-slate-50",
              )}
            >
              <div className="flex min-w-0 items-center gap-2">
                <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ backgroundColor: item.color }} />
                <span className="truncate font-medium">{item.name}</span>
              </div>
              <div className="shrink-0 text-right font-mono tabular-nums">
                <span className="font-bold">{item.share.toFixed(1)}%</span>
                <span className={cn("ml-1.5 text-[10.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
                  ({formatIDRCompact(item.value)})
                </span>
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}

// ============================================================================
// 5. D3 Cost Comparison per Category (Horizontal Paired Bar Chart)
// ============================================================================

export function D3CostComparisonHorizontalChart({
  data,
  currentLabel,
  comparisonLabel,
  darkMode,
  onSelectCategory,
}: {
  data: D3CostCompareItem[];
  currentLabel: string;
  comparisonLabel: string;
  darkMode: boolean;
  onSelectCategory?: (drilldownKey: string) => void;
}) {
  const { ref, width } = useContainerWidth(560);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const height = 248;
  const margin = { top: 8, right: 56, bottom: 26, left: 124 };
  const innerW = Math.max(40, width - margin.left - margin.right);
  const innerH = Math.max(40, height - margin.top - margin.bottom);

  const computed = useMemo(() => {
    if (data.length === 0) return null;
    const maxVal = max(data, (d) => Math.max(d.current, d.previous, 0)) ?? 0;

    const yBand = scaleBand<string>()
      .domain(data.map((d) => d.name))
      .range([0, innerH])
      .paddingInner(0.26)
      .paddingOuter(0.08);

    const xScale = scaleLinear()
      .domain([0, maxVal > 0 ? maxVal * 1.12 : 100_000])
      .nice(4)
      .range([0, innerW]);

    return { yBand, xScale, xTicks: xScale.ticks(4) };
  }, [data, innerW, innerH]);

  if (!computed || data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Belum ada kategori biaya tercatat.
      </div>
    );
  }

  const gridStroke = darkMode ? "#1E293B" : "#F1F5F9";
  const axisColor = darkMode ? "#94A3B8" : "#64748B";
  const hovered = hoverIdx !== null ? data[hoverIdx] : null;

  return (
    <div ref={ref} className="relative w-full select-none">
      <svg width={width} height={height} className="overflow-visible" onMouseLeave={() => setHoverIdx(null)}>
        <g transform={`translate(${margin.left},${margin.top})`}>
          {computed.xTicks.map((t) => {
            const x = computed.xScale(t);
            return (
              <g key={t} transform={`translate(${x},0)`}>
                <line y1={0} y2={innerH} stroke={gridStroke} strokeDasharray={t === 0 ? undefined : "3,3"} />
                <text y={innerH + 18} textAnchor="middle" fill={axisColor} fontSize={10.5} className="font-mono">
                  {formatIDRCompact(t)}
                </text>
              </g>
            );
          })}

          {data.map((item, idx) => {
            const gy = computed.yBand(item.name) ?? 0;
            const bh = computed.yBand.bandwidth();
            const singleH = Math.max(5, Math.min(13, (bh - 3) / 2));
            const curW = Math.max(item.current > 0 ? 3 : 0, computed.xScale(item.current));
            const prevW = Math.max(item.previous > 0 ? 3 : 0, computed.xScale(item.previous));
            const isHover = hoverIdx === idx;

            return (
              <g
                key={item.key}
                transform={`translate(0,${gy})`}
                onMouseEnter={() => setHoverIdx(idx)}
                onClick={() => {
                  if (item.drilldownKey && onSelectCategory) onSelectCategory(item.drilldownKey);
                }}
                className="cursor-pointer"
              >
                <rect
                  x={-margin.left + 4}
                  y={-2}
                  width={innerW + margin.left + margin.right - 8}
                  height={bh + 4}
                  rx={6}
                  fill={isHover ? (darkMode ? "rgba(59,130,246,0.09)" : "rgba(37,99,235,0.05)") : "transparent"}
                />

                <text
                  x={-10}
                  y={bh / 2}
                  dy="0.32em"
                  textAnchor="end"
                  fill={isHover ? (darkMode ? "#F8FAFC" : "#0F172A") : axisColor}
                  fontSize={11.5}
                  fontWeight={isHover ? 600 : 500}
                >
                  {item.name}
                </text>

                {/* Current Period Bar */}
                <rect x={0} y={bh / 2 - singleH - 1} width={curW} height={singleH} rx={3.5} fill="#2563EB" />
                {/* Previous Period Bar */}
                <rect x={0} y={bh / 2 + 1} width={prevW} height={singleH} rx={3.5} fill="#94A3B8" opacity={0.85} />

                {/* Delta % Label */}
                {item.diffPct !== null && (item.current > 0 || item.previous > 0) && (
                  <text
                    x={Math.max(curW, prevW) + 6}
                    y={bh / 2}
                    dy="0.32em"
                    fontSize={10}
                    fontWeight={600}
                    fill={item.diffPct > 0 ? "#EF4444" : item.diffPct < 0 ? "#10B981" : axisColor}
                    className="font-mono"
                  >
                    {item.diffPct > 0 ? `+${item.diffPct.toFixed(0)}%` : `${item.diffPct.toFixed(0)}%`}
                  </text>
                )}
              </g>
            );
          })}
        </g>
      </svg>

      {hovered && (
        <FloatingTooltip x={width * 0.55} containerWidth={width} darkMode={darkMode}>
          <p className="mb-1.5 border-b border-current/10 pb-1 font-bold">{hovered.name}</p>
          <div className="space-y-1">
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#2563EB]" />
                <span>{currentLabel}</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(hovered.current)}</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#94A3B8]" />
                <span>{comparisonLabel}</span>
              </span>
              <strong className="font-mono tabular-nums">{formatIDR(hovered.previous)}</strong>
            </div>
          </div>
        </FloatingTooltip>
      )}

      <LegendRow
        darkMode={darkMode}
        items={[
          { label: `Periode Aktif (${currentLabel})`, color: "#2563EB" },
          { label: `Pembanding (${comparisonLabel})`, color: "#94A3B8" },
        ]}
      />
    </div>
  );
}

// ============================================================================
// 6. D3 Profitability & Cost Efficiency Multi-Line Chart
// ============================================================================

export function D3ProfitabilityTrendChart({
  data,
  darkMode,
}: {
  data: D3DailyPoint[];
  darkMode: boolean;
}) {
  const { ref, width } = useContainerWidth(560);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  const height = 248;
  const margin = { top: 12, right: 16, bottom: 28, left: 52 };
  const innerW = Math.max(40, width - margin.left - margin.right);
  const innerH = Math.max(40, height - margin.top - margin.bottom);

  const computed = useMemo(() => {
    if (data.length === 0) return null;
    const maxPct =
      max(data, (d) => Math.max(d.gross_margin_pct, d.net_margin_pct, d.cost_to_revenue_ratio_pct, 20)) ?? 100;
    const minPct = min(data, (d) => Math.min(0, d.gross_margin_pct, d.net_margin_pct)) ?? 0;

    const xScale = scaleLinear()
      .domain([0, Math.max(1, data.length - 1)])
      .range([0, innerW]);

    const yScale = scaleLinear()
      .domain([minPct < 0 ? minPct * 1.1 : 0, Math.min(250, maxPct * 1.1)])
      .nice(5)
      .range([innerH, 0]);

    const mkLine = (getter: (d: D3DailyPoint) => number) =>
      d3Line<D3DailyPoint>()
        .x((_, i) => (data.length === 1 ? innerW / 2 : xScale(i)))
        .y((d) => yScale(Math.max(-150, Math.min(250, getter(d)))))
        .curve(curveMonotoneX);

    const xTicks: number[] = [];
    const step = Math.max(1, Math.ceil(data.length / 7));
    for (let i = 0; i < data.length; i += step) xTicks.push(i);
    if (data.length > 1 && xTicks[xTicks.length - 1] !== data.length - 1) {
      if (data.length - 1 - xTicks[xTicks.length - 1] > step * 0.45) xTicks.push(data.length - 1);
    }

    return {
      xScale,
      yScale,
      yTicks: yScale.ticks(5),
      xTicks,
      grossPath: mkLine((d) => d.gross_margin_pct)(data) ?? "",
      netPath: mkLine((d) => d.net_margin_pct)(data) ?? "",
      costRatioPath: mkLine((d) => d.cost_to_revenue_ratio_pct)(data) ?? "",
    };
  }, [data, innerW, innerH]);

  if (!computed || data.length === 0) {
    return (
      <div className={cn("flex h-[275px] items-center justify-center text-[12.5px]", darkMode ? "text-slate-400" : "text-[#64748B]")}>
        Belum ada data tren margin harian.
      </div>
    );
  }

  const gridStroke = darkMode ? "#1E293B" : "#F1F5F9";
  const axisColor = darkMode ? "#94A3B8" : "#64748B";
  const activePoint = hoverIdx !== null ? data[hoverIdx] : null;
  const activeX = hoverIdx !== null ? (data.length === 1 ? innerW / 2 : computed.xScale(hoverIdx)) : 0;

  return (
    <div ref={ref} className="relative w-full select-none">
      <svg
        width={width}
        height={height}
        className="overflow-visible"
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = e.clientX - rect.left - margin.left;
          if (data.length === 1) {
            setHoverIdx(0);
            return;
          }
          const idx = Math.round(computed.xScale.invert(Math.max(0, Math.min(innerW, relX))));
          setHoverIdx(Math.max(0, Math.min(data.length - 1, idx)));
        }}
        onMouseLeave={() => setHoverIdx(null)}
      >
        <g transform={`translate(${margin.left},${margin.top})`}>
          {computed.yTicks.map((t) => {
            const y = computed.yScale(t);
            return (
              <g key={t} transform={`translate(0,${y})`}>
                <line
                  x1={0}
                  x2={innerW}
                  stroke={t === 0 ? (darkMode ? "#334155" : "#CBD5E1") : gridStroke}
                  strokeDasharray={t === 0 ? undefined : "3,3"}
                />
                <text x={-8} dy="0.32em" textAnchor="end" fill={axisColor} fontSize={11} className="font-mono">
                  {t}%
                </text>
              </g>
            );
          })}

          {computed.xTicks.map((idx) => (
            <text
              key={idx}
              x={data.length === 1 ? innerW / 2 : computed.xScale(idx)}
              y={innerH + 20}
              textAnchor="middle"
              fill={axisColor}
              fontSize={11}
            >
              {shortDateLabel(data[idx].current_date, idx)}
            </text>
          ))}

          {data.length > 1 ? (
            <>
              <path
                d={computed.costRatioPath}
                fill="none"
                stroke="#F59E0B"
                strokeWidth={1.9}
                strokeDasharray="5,4"
              />
              <path d={computed.grossPath} fill="none" stroke="#2563EB" strokeWidth={2.2} />
              <path d={computed.netPath} fill="none" stroke="#10B981" strokeWidth={2.3} />
            </>
          ) : (
            <>
              <circle cx={innerW / 2} cy={computed.yScale(data[0].cost_to_revenue_ratio_pct)} r={5} fill="#F59E0B" />
              <circle cx={innerW / 2} cy={computed.yScale(data[0].gross_margin_pct)} r={5} fill="#2563EB" />
              <circle cx={innerW / 2} cy={computed.yScale(data[0].net_margin_pct)} r={5} fill="#10B981" />
            </>
          )}

          {activePoint && (
            <g>
              <line
                x1={activeX}
                x2={activeX}
                y1={0}
                y2={innerH}
                stroke={darkMode ? "#475569" : "#94A3B8"}
                strokeDasharray="3,3"
              />
              <circle
                cx={activeX}
                cy={computed.yScale(Math.max(-150, Math.min(250, activePoint.cost_to_revenue_ratio_pct)))}
                r={4.2}
                fill="#F59E0B"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
              <circle
                cx={activeX}
                cy={computed.yScale(Math.max(-150, Math.min(250, activePoint.gross_margin_pct)))}
                r={4.5}
                fill="#2563EB"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
              <circle
                cx={activeX}
                cy={computed.yScale(Math.max(-150, Math.min(250, activePoint.net_margin_pct)))}
                r={4.5}
                fill="#10B981"
                stroke={darkMode ? "#0F172A" : "#FFFFFF"}
                strokeWidth={2}
              />
            </g>
          )}
        </g>
      </svg>

      {activePoint && (
        <FloatingTooltip x={margin.left + activeX} containerWidth={width} darkMode={darkMode}>
          <p className="mb-1.5 border-b border-current/10 pb-1 font-bold">
            {shortDateLabel(activePoint.current_date, activePoint.day_index - 1)}
          </p>
          <div className="space-y-1">
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#2563EB]" />
                <span>Gross Margin</span>
              </span>
              <strong className="font-mono tabular-nums">{activePoint.gross_margin_pct.toFixed(2)}%</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#10B981]" />
                <span>Net Margin</span>
              </span>
              <strong className="font-mono tabular-nums">{activePoint.net_margin_pct.toFixed(2)}%</strong>
            </div>
            <div className="flex items-center justify-between gap-4">
              <span className="inline-flex items-center gap-1.5">
                <span className="h-2 w-2 rounded-full bg-[#F59E0B]" />
                <span>Cost-to-Revenue</span>
              </span>
              <strong className="font-mono tabular-nums">{activePoint.cost_to_revenue_ratio_pct.toFixed(2)}%</strong>
            </div>
          </div>
        </FloatingTooltip>
      )}

      <LegendRow
        darkMode={darkMode}
        items={[
          { label: "Gross Margin (%)", color: "#2563EB" },
          { label: "Net Margin (%)", color: "#10B981" },
          { label: "Cost-to-Revenue (%)", color: "#F59E0B", dashed: true },
        ]}
      />
    </div>
  );
}
