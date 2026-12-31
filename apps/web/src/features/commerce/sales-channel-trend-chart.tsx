"use client";

import type ApexCharts from "apexcharts";
import type { ApexOptions } from "apexcharts";
import { Loader2 } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

export type SalesChannelTrendPoint = {
  date: string; // YYYY-MM-DD
  marketplace_sales: number;
  offline_sales: number;
  total_orders: number;
};

type SeriesKey = "marketplace_sales" | "offline_sales";

const todayKey = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta" }).format(new Date());

/**
 * Daily sales, marketplace vs offline/cashier, in the same style as the dashboard's finance trend
 * (ApexCharts area with gradient fill, toggle pills, dark tooltip, "today" marker).
 */
export function SalesChannelTrendChart({ data, isLoading }: { data: SalesChannelTrendPoint[]; isLoading?: boolean }) {
  const { t, locale } = useLocale();
  const containerRef = useRef<HTMLDivElement>(null);
  const chartRef = useRef<ApexCharts | null>(null);
  const [visible, setVisible] = useState<Record<SeriesKey, boolean>>({ marketplace_sales: true, offline_sales: true });

  const meta = useMemo(
    () => [
      {
        key: "marketplace_sales" as const,
        name: t("Marketplace Online", "Online marketplace"),
        color: "#2563EB",
        dotCls: "bg-[#2563EB]",
        activeCls: "border-blue-200 bg-blue-50/80 text-[#1D4ED8]",
      },
      {
        key: "offline_sales" as const,
        name: t("Offline & Mode Kasir", "Offline & cashier"),
        color: "#F97316",
        dotCls: "bg-[#F97316]",
        activeCls: "border-orange-200 bg-orange-50/80 text-[#C2410C]",
      },
    ],
    [t],
  );

  const points = useMemo(() => {
    const fmt = new Intl.DateTimeFormat(locale === "en" ? "en-GB" : "id-ID", { day: "numeric", month: "short" });
    const today = todayKey();
    return data.map((d) => ({
      ...d,
      label: fmt.format(new Date(`${d.date}T00:00:00`)),
      isToday: d.date === today,
    }));
  }, [data, locale]);

  const activeMeta = useMemo(() => meta.filter((m) => visible[m.key]), [meta, visible]);
  const series = useMemo(
    () => activeMeta.map((m) => ({ name: m.name, data: points.map((p) => p[m.key]) })),
    [activeMeta, points],
  );

  const totals = useMemo(() => {
    const mp = data.reduce((s, d) => s + d.marketplace_sales, 0);
    const off = data.reduce((s, d) => s + d.offline_sales, 0);
    return { mp, off };
  }, [data]);

  const toggle = (key: SeriesKey) =>
    setVisible((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      return next.marketplace_sales || next.offline_sales ? next : prev;
    });

  const options = useMemo<ApexOptions>(() => {
    const todayPoint = points.find((p) => p.isToday);
    const todayText = t("Hari Ini", "Today");
    const ordersText = t("pesanan", "orders");
    const totalText = t("Total", "Total");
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
        dropShadow: { enabled: true, top: 6, left: 0, blur: 8, opacity: 0.12 },
      },
      colors: activeMeta.map((m) => m.color),
      dataLabels: { enabled: false },
      stroke: { curve: "smooth", width: 2.75, lineCap: "round" },
      fill: {
        type: "gradient",
        gradient: { shadeIntensity: 1, type: "vertical", opacityFrom: 0.34, opacityTo: 0.02, stops: [0, 88, 100] },
      },
      markers: {
        size: points.length <= 7 ? 3.5 : 0,
        strokeColors: "#FFFFFF",
        strokeWidth: 2,
        hover: { size: 6, sizeOffset: 2 },
      },
      grid: { borderColor: "#EEF2F7", strokeDashArray: 4, padding: { top: 6, right: 8, bottom: 0, left: 6 } },
      xaxis: {
        categories: points.map((p) => p.label),
        axisBorder: { show: false },
        axisTicks: { show: false },
        tooltip: { enabled: false },
        labels: {
          style: { colors: "#64748B", fontSize: "10.5px", fontWeight: 500 },
          rotate: 0,
          hideOverlappingLabels: true,
        },
      },
      yaxis: {
        labels: {
          formatter: (val: number) => formatIDRCompact(val),
          style: { colors: "#64748B", fontSize: "10.5px", fontWeight: 500 },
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
                  text: todayText,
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
          const p = points[dataPointIndex];
          if (!p) return "";
          const total = p.marketplace_sales + p.offline_sales;
          const rows = meta
            .map((m) => {
              const val = p[m.key];
              const share = total > 0 ? ((val / total) * 100).toFixed(0) : "0";
              return `
                <div style="display:flex;align-items:center;justify-content:space-between;gap:14px;padding:2px 0;">
                  <span style="display:inline-flex;align-items:center;gap:6px;color:#CBD5E1;font-size:11.5px;">
                    <span style="width:7px;height:7px;border-radius:9999px;background:${m.color};display:inline-block;"></span>
                    ${m.name} <span style="color:#64748B">${share}%</span>
                  </span>
                  <span style="font-weight:700;color:#FFFFFF;font-size:11.5px;font-variant-numeric:tabular-nums;">${formatIDR(val)}</span>
                </div>`;
            })
            .join("");
          return `
            <div style="background:rgba(15,23,42,0.95);backdrop-filter:blur(10px);border:1px solid rgba(255,255,255,0.1);border-radius:12px;padding:10px 12px;min-width:210px;box-shadow:0 12px 28px rgba(15,23,42,0.28);">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:10px;border-bottom:1px solid rgba(255,255,255,0.1);padding-bottom:6px;margin-bottom:6px;">
                <span style="color:#F8FAFC;font-weight:700;font-size:12px;">${p.isToday ? `${p.label} · ${todayText}` : p.label}</span>
                <span style="background:rgba(37,99,235,0.22);color:#93C5FD;font-size:10px;font-weight:700;padding:1px 6px;border-radius:9999px;">${formatNumber(p.total_orders)} ${ordersText}</span>
              </div>
              ${rows}
              <div style="display:flex;justify-content:space-between;gap:14px;border-top:1px solid rgba(255,255,255,0.1);margin-top:6px;padding-top:6px;">
                <span style="color:#F8FAFC;font-size:11.5px;font-weight:700;">${totalText}</span>
                <span style="color:#34D399;font-size:12px;font-weight:800;font-variant-numeric:tabular-nums;">${formatIDR(total)}</span>
              </div>
            </div>`;
        },
      },
    };
  }, [activeMeta, meta, points, t]);

  useEffect(() => {
    if (!containerRef.current || points.length === 0) return;
    let cancelled = false;
    (async () => {
      const ApexChartsLib = (await import("apexcharts")).default;
      if (cancelled || !containerRef.current) return;
      if (!chartRef.current) {
        chartRef.current = new ApexChartsLib(containerRef.current, { ...options, series });
        await chartRef.current.render();
      } else {
        await chartRef.current.updateOptions({ ...options, series }, false, true);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [options, series, points.length]);

  useEffect(
    () => () => {
      chartRef.current?.destroy();
      chartRef.current = null;
    },
    [],
  );

  return (
    <div>
      {/* Toggle pills with period totals */}
      <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-semibold">
        {meta.map((m) => {
          const on = visible[m.key];
          return (
            <button
              key={m.key}
              type="button"
              onClick={() => toggle(m.key)}
              aria-pressed={on}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 transition active:scale-96",
                on
                  ? m.activeCls
                  : "border-[#E2E8F0] bg-[#F8FAFC] text-[#64748B] line-through decoration-[#94A3B8]/70 opacity-75 hover:opacity-100",
              )}
            >
              <span className={cn("h-2 w-2 rounded-full", m.dotCls, !on && "opacity-35")} />
              <span>{m.name}</span>
              <span className="font-mono tabular-nums opacity-80">
                {formatIDRCompact(m.key === "marketplace_sales" ? totals.mp : totals.off)}
              </span>
            </button>
          );
        })}
      </div>

      <div className="relative mt-2 h-[225px] sm:mt-3 sm:h-[285px]">
        <div
          ref={containerRef}
          className={cn(
            "h-full w-full transition-opacity duration-200",
            (isLoading || points.length === 0) && "pointer-events-none opacity-0",
          )}
        />
        {isLoading ? (
          <div className="absolute inset-0 flex flex-col justify-between rounded-xl border border-[#EEF2F7] bg-[#F8FAFC] p-4">
            <div className="flex items-center justify-center pt-2">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-[#DCE7F7] bg-white px-3 py-1 text-[11.5px] font-semibold text-[#475569] shadow-2xs">
                <Loader2 className="h-3.5 w-3.5 animate-spin text-[#007AFF]" />
                <span>{t("Memuat grafik penjualan…", "Loading sales chart…")}</span>
              </span>
            </div>
            <div className="grid flex-1 grid-cols-7 items-end gap-2.5 px-2 pt-5 pb-2 sm:gap-4 sm:px-6">
              {[42, 68, 54, 86, 62, 74, 48].map((h, i) => (
                <div key={i} className="flex h-full flex-col items-center justify-end gap-2">
                  <div className="provio-skeleton w-full max-w-[34px] rounded-t-lg" style={{ height: `${h}%` }} />
                  <div className="provio-skeleton h-2.5 w-9 rounded" />
                </div>
              ))}
            </div>
          </div>
        ) : points.length === 0 ? (
          <div className="absolute inset-0 flex items-center justify-center rounded-xl bg-slate-50 text-[12px] text-[#64748B]">
            {t("Belum ada transaksi pada rentang tanggal ini", "No transactions in this date range")}
          </div>
        ) : null}
      </div>
    </div>
  );
}
