"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import type ApexCharts from "apexcharts";
import type { ApexOptions } from "apexcharts";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { cn } from "@/lib/utils/format";

export type DailyTrendPoint = {
  date: string; // YYYY-MM-DD
  label: string; // e.g. 15 Des
  revenue: number | null;
  expenses: number | null;
  profit: number | null;
  isToday?: boolean;
};

type SeriesKey = "revenue" | "expenses" | "profit";

const SERIES_META: Array<{
  key: SeriesKey;
  name: string;
  color: string;
  dotCls: string;
  activeCls: string;
}> = [
  {
    key: "revenue",
    name: "Omzet",
    color: "#2563EB",
    dotCls: "bg-[#2563EB]",
    activeCls: "border-blue-200 bg-blue-50/80 text-[#1D4ED8]",
  },
  {
    key: "expenses",
    name: "Biaya",
    color: "#F59E0B",
    dotCls: "bg-[#F59E0B]",
    activeCls: "border-amber-200 bg-amber-50/80 text-amber-800",
  },
  {
    key: "profit",
    name: "Net Profit",
    color: "#10B981",
    dotCls: "bg-[#10B981]",
    activeCls: "border-emerald-200 bg-emerald-50/80 text-emerald-800",
  },
];

export function FinanceTrendApexChart({
  data,
  isLoading,
  statusText,
}: {
  data: DailyTrendPoint[];
  isLoading?: boolean;
  statusText?: string;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const chartRef = useRef<ApexCharts | null>(null);
  const [visible, setVisible] = useState<Record<SeriesKey, boolean>>({
    revenue: true,
    expenses: true,
    profit: true,
  });

  const toggleSeries = (key: SeriesKey) => {
    setVisible((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      // Always keep at least one series visible
      if (!next.revenue && !next.expenses && !next.profit) return prev;
      return next;
    });
  };

  const activeMeta = useMemo(
    () => SERIES_META.filter((s) => visible[s.key]),
    [visible],
  );

  const series = useMemo(
    () =>
      activeMeta.map((s) => ({
        name: s.name,
        data: data.map((d) => d[s.key]),
      })),
    [activeMeta, data],
  );

  const options = useMemo<ApexOptions>(() => {
    const categories = data.map((d) => d.label);
    const colors = activeMeta.map((s) => s.color);
    const todayPoint = data.find((d) => d.isToday);

    return {
      chart: {
        type: "area",
        height: "100%",
        width: "100%",
        fontFamily: "inherit",
        toolbar: { show: false },
        zoom: { enabled: false },
        animations: {
          enabled: true,
          speed: 650,
          animateGradually: { enabled: true, delay: 90 },
          dynamicAnimation: { enabled: true, speed: 450 },
        },
        dropShadow: {
          enabled: true,
          top: 6,
          left: 0,
          blur: 8,
          opacity: 0.12,
        },
      },
      colors,
      dataLabels: { enabled: false },
      stroke: {
        curve: "smooth",
        width: activeMeta.map((s) => (s.key === "expenses" ? 2 : 2.75)),
        lineCap: "round",
      },
      fill: {
        type: "gradient",
        gradient: {
          shadeIntensity: 1,
          type: "vertical",
          opacityFrom: 0.34,
          opacityTo: 0.02,
          stops: [0, 88, 100],
        },
      },
      markers: {
        size: data.length <= 7 ? 3.5 : 0,
        strokeColors: "#FFFFFF",
        strokeWidth: 2,
        hover: { size: 6, sizeOffset: 2 },
      },
      grid: {
        borderColor: "#EEF2F7",
        strokeDashArray: 4,
        padding: { top: 6, right: 8, bottom: 0, left: 6 },
      },
      xaxis: {
        categories,
        axisBorder: { show: false },
        axisTicks: { show: false },
        tooltip: { enabled: false },
        labels: {
          style: {
            colors: "#64748B",
            fontSize: "10.5px",
            fontWeight: 500,
          },
          rotate: 0,
          hideOverlappingLabels: true,
        },
      },
      yaxis: {
        labels: {
          formatter: (val: number) => formatIDRCompact(val),
          style: {
            colors: "#64748B",
            fontSize: "10.5px",
            fontWeight: 500,
          },
        },
      },
      legend: { show: false },
      annotations: todayPoint
        ? {
            xaxis: [
              {
                x: todayPoint.label,
                borderColor: "#007AFF",
                strokeDashArray: 4,
                label: {
                  text: "Hari Ini",
                  orientation: "horizontal",
                  offsetY: -4,
                  style: {
                    background: "#007AFF",
                    color: "#FFFFFF",
                    fontSize: "10px",
                    fontWeight: 700,
                    padding: { left: 7, right: 7, top: 2, bottom: 2 },
                  },
                },
              },
            ],
          }
        : {},
      tooltip: {
        shared: true,
        intersect: false,
        custom: ({ dataPointIndex }) => {
          const pt = data[dataPointIndex];
          if (!pt) return "";
          const isEmptyFuture =
            pt.revenue === null && pt.expenses === null && pt.profit === null;
          if (isEmptyFuture) {
            return `
              <div style="background:rgba(15,23,42,0.92);backdrop-filter:blur(10px);border:1px solid rgba(255,255,255,0.1);border-radius:12px;padding:8px 12px;min-width:150px;box-shadow:0 12px 28px rgba(15,23,42,0.25);">
                <div style="color:#F8FAFC;font-weight:700;font-size:12px;">${pt.label}</div>
                <div style="color:#94A3B8;font-size:11px;margin-top:2px;">Belum ada data</div>
              </div>
            `;
          }
          const rev = pt.revenue ?? 0;
          const prof = pt.profit ?? 0;
          const margin = rev > 0 ? ((prof / rev) * 100).toFixed(1) : "0.0";
          const rows = activeMeta
            .map((s) => {
              const val = pt[s.key] ?? 0;
              return `
                <div style="display:flex;align-items:center;justify-content:space-between;gap:14px;padding:2px 0;">
                  <span style="display:inline-flex;align-items:center;gap:6px;color:#CBD5E1;font-size:11.5px;">
                    <span style="width:7px;height:7px;border-radius:9999px;background:${s.color};display:inline-block;"></span>
                    ${s.name}
                  </span>
                  <span style="font-weight:700;color:#FFFFFF;font-size:11.5px;font-variant-numeric:tabular-nums;">
                    ${formatIDR(val)}
                  </span>
                </div>
              `;
            })
            .join("");

          return `
            <div style="background:rgba(15,23,42,0.95);backdrop-filter:blur(10px);border:1px solid rgba(255,255,255,0.1);border-radius:12px;padding:10px 12px;min-width:190px;box-shadow:0 12px 28px rgba(15,23,42,0.28);">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;border-bottom:1px solid rgba(255,255,255,0.1);padding-bottom:6px;margin-bottom:6px;">
                <span style="color:#F8FAFC;font-weight:700;font-size:12px;">${pt.isToday ? `${pt.label} · Hari Ini` : pt.label}</span>
                <span style="background:rgba(16,185,129,0.18);color:#34D399;font-size:10px;font-weight:700;padding:1px 6px;border-radius:9999px;">
                  Margin ${margin}%
                </span>
              </div>
              ${rows}
            </div>
          `;
        },
      },
    };
  }, [activeMeta, data]);

  useEffect(() => {
    if (!containerRef.current || data.length === 0) return;

    let cancelled = false;

    async function syncChart() {
      const ApexChartsLib = (await import("apexcharts")).default;
      if (cancelled || !containerRef.current) return;

      if (!chartRef.current) {
        const instance = new ApexChartsLib(containerRef.current, {
          ...options,
          series,
        });
        chartRef.current = instance;
        await instance.render();
      } else {
        await chartRef.current.updateOptions(
          {
            ...options,
            series,
          },
          false,
          true,
        );
      }
    }

    syncChart();

    return () => {
      cancelled = true;
    };
  }, [options, series, data.length]);

  useEffect(() => {
    return () => {
      if (chartRef.current) {
        chartRef.current.destroy();
        chartRef.current = null;
      }
    };
  }, []);

  return (
    <div>
      {/* Interactive Series Toggle Pills */}
      <div className="mt-2.5 flex flex-wrap items-center gap-1.5 text-[11px] font-semibold">
        {SERIES_META.map((s) => {
          const isOn = visible[s.key];
          return (
            <button
              key={s.key}
              type="button"
              onClick={() => toggleSeries(s.key)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 transition active:scale-96",
                isOn
                  ? s.activeCls
                  : "border-[#E2E8F0] bg-[#F8FAFC] text-[#64748B] line-through decoration-[#94A3B8]/70 opacity-75 hover:opacity-100",
              )}
            >
              <span
                className={cn(
                  "h-2 w-2 rounded-full transition-opacity",
                  s.dotCls,
                  !isOn && "opacity-35",
                )}
              />
              <span>{s.name}</span>
            </button>
          );
        })}
      </div>

      {/* Chart Canvas */}
      <div className="relative mt-2 h-[225px] sm:mt-3 sm:h-[285px]">
        <div
          ref={containerRef}
          className={cn(
            "h-full w-full transition-opacity duration-200",
            (isLoading || data.length === 0) && "pointer-events-none opacity-0",
          )}
        />
        {isLoading ? (
          <div className="absolute inset-0 flex flex-col justify-between rounded-xl border border-[#EEF2F7] bg-[#F8FAFC] p-4">
            <div className="flex items-center justify-center pt-2">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-[#DCE7F7] bg-white px-3 py-1 text-[11.5px] font-semibold text-[#475569] shadow-2xs">
                <Loader2 className="h-3.5 w-3.5 animate-spin text-[#007AFF]" />
                <span>{statusText || "Memuat grafik keuangan…"}</span>
              </span>
            </div>
            <div className="grid flex-1 grid-cols-7 items-end gap-2.5 px-2 pt-5 pb-2 sm:gap-4 sm:px-6">
              {[42, 68, 54, 86, 62, 74, 48].map((h, i) => (
                <div key={i} className="flex h-full flex-col items-center justify-end gap-2">
                  <div
                    className="provio-skeleton w-full max-w-[34px] rounded-t-lg"
                    style={{ height: `${h}%` }}
                  />
                  <div className="provio-skeleton h-2.5 w-9 rounded" />
                </div>
              ))}
            </div>
          </div>
        ) : data.length === 0 ? (
          <div className="absolute inset-0 flex items-center justify-center rounded-xl bg-slate-50 text-[12px] text-[#64748B]">
            Belum ada transaksi pada rentang tanggal ini
          </div>
        ) : null}
      </div>
    </div>
  );
}
