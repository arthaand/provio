"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import type ApexCharts from "apexcharts";
import type { ApexOptions } from "apexcharts";
import { formatIDR, type AffiliateTrendPoint } from "./api";

type SeriesKey = "clicks" | "referrals" | "commission";

const SERIES_META: Array<{
  key: SeriesKey;
  name: string;
  color: string;
  dotCls: string;
  activeCls: string;
}> = [
  {
    key: "clicks",
    name: "Total Klik",
    color: "#06B6D4",
    dotCls: "bg-cyan-500",
    activeCls: "border-cyan-200 bg-cyan-50/80 text-cyan-800",
  },
  {
    key: "referrals",
    name: "Total Referral",
    color: "#007AFF",
    dotCls: "bg-[#007AFF]",
    activeCls: "border-brand-200 bg-blue-50/80 text-brand-600",
  },
  {
    key: "commission",
    name: "Total Komisi",
    color: "#10B981",
    dotCls: "bg-[#10B981]",
    activeCls: "border-emerald-200 bg-emerald-50/80 text-emerald-800",
  },
];

function formatShortDate(iso: string): string {
  const parts = iso.split("-");
  if (parts.length !== 3) return iso;
  const d = new Date(Number(parts[0]), Number(parts[1]) - 1, Number(parts[2]));
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    day: "numeric",
    month: "short",
  }).format(d);
}

function compactIDR(val: number): string {
  if (Math.abs(val) >= 1_000_000) return `Rp ${(val / 1_000_000).toFixed(1)}jt`;
  if (Math.abs(val) >= 1_000) return `Rp ${Math.round(val / 1_000)}rb`;
  return `Rp ${Math.round(val)}`;
}

export function AffiliateTrendApexChart({
  data,
  isLoading,
}: {
  data: AffiliateTrendPoint[];
  isLoading?: boolean;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const chartRef = useRef<ApexCharts | null>(null);
  const dark = useAffiliateDark();
  const [visible, setVisible] = useState<Record<SeriesKey, boolean>>({
    clicks: true,
    referrals: true,
    commission: true,
  });

  const toggleSeries = (key: SeriesKey) => {
    setVisible((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      if (!next.clicks && !next.referrals && !next.commission) return prev;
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
    const categories = data.map((d) => formatShortDate(d.date));
    const colors = activeMeta.map((s) => s.color);
    const hasCount = visible.clicks || visible.referrals;
    const hasCommission = visible.commission;

    const yaxis: ApexOptions["yaxis"] = activeMeta.map((s, idx) => {
      const isComm = s.key === "commission";
      const showAxis = isComm
        ? idx === activeMeta.length - 1 || !hasCount
        : idx === 0;
      return {
        seriesName: s.name,
        opposite: isComm && hasCount,
        show: showAxis,
        min: 0,
        forceNiceScale: true,
        labels: {
          style: { colors: dark ? "#98989D" : "#6E6E73", fontSize: "10.5px" },
          formatter: (val: number) =>
            isComm ? compactIDR(val) : `${Math.round(val)}`,
        },
        ...(hasCount && hasCommission && isComm ? {} : {}),
      };
    });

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
          speed: 550,
          animateGradually: { enabled: true, delay: 70 },
          dynamicAnimation: { enabled: true, speed: 350 },
        },
        dropShadow: {
          enabled: true,
          top: 6,
          left: 0,
          blur: 8,
          opacity: 0.1,
        },
      },
      colors,
      dataLabels: { enabled: false },
      stroke: {
        curve: "smooth",
        width: 2.5,
        lineCap: "round",
      },
      fill: {
        type: "gradient",
        gradient: {
          shadeIntensity: 1,
          type: "vertical",
          opacityFrom: 0.3,
          opacityTo: 0.02,
          stops: [0, 90, 100],
        },
      },
      markers: {
        size: data.length <= 7 ? 3.5 : 0,
        strokeColors: dark ? "#2C2C2E" : "#FFFFFF",
        strokeWidth: 2,
        hover: { size: 5.5, sizeOffset: 2 },
      },
      grid: {
        borderColor: dark ? "rgba(255,255,255,0.08)" : "rgba(0,0,0,0.08)",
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
            colors: dark ? "#98989D" : "#6E6E73",
            fontSize: "10.5px",
            fontWeight: 500,
          },
          rotate: 0,
          hideOverlappingLabels: true,
        },
      },
      yaxis,
      legend: { show: false },
      tooltip: {
        shared: true,
        intersect: false,
        theme: dark ? "dark" : "light",
        y: {
          formatter: (val: number, opts?: { seriesIndex?: number }) => {
            const meta = activeMeta[opts?.seriesIndex ?? 0];
            if (meta?.key === "commission") return formatIDR(val);
            return new Intl.NumberFormat("id-ID").format(val);
          },
        },
      },
    };
  }, [
    activeMeta,
    data,
    dark,
    visible.clicks,
    visible.commission,
    visible.referrals,
  ]);

  useEffect(() => {
    let cancelled = false;
    let instance: ApexCharts | null = null;

    async function render() {
      if (!containerRef.current) return;
      const ApexChartsMod = (await import("apexcharts")).default;
      if (cancelled || !containerRef.current) return;
      if (chartRef.current) {
        chartRef.current.destroy();
        chartRef.current = null;
      }
      instance = new ApexChartsMod(containerRef.current, {
        ...options,
        series,
      });
      await instance.render();
      chartRef.current = instance;
    }

    render();
    return () => {
      cancelled = true;
      if (instance) {
        instance.destroy();
      }
      if (chartRef.current === instance) {
        chartRef.current = null;
      }
    };
  }, [options, series]);

  return (
    <div className="mt-3">
      {/* Interactive series toggle pills */}
      <div className="mb-2 flex flex-wrap items-center gap-1.5">
        {SERIES_META.map((s) => {
          const active = visible[s.key];
          return (
            <button
              key={s.key}
              type="button"
              onClick={() => toggleSeries(s.key)}
              className={`inline-flex min-h-9 items-center gap-1.5 rounded-full border px-3 py-1.5 text-[11px] font-semibold transition sm:min-h-0 sm:px-2.5 sm:py-1 ${
                active
                  ? s.activeCls
                  : "border-slate-200 bg-slate-50 text-slate-400 opacity-70 hover:opacity-100"
              }`}
            >
              <span
                className={`h-2 w-2 rounded-full ${active ? s.dotCls : "bg-slate-300"}`}
              />
              {s.name}
            </button>
          );
        })}
      </div>

      <div className="relative h-[220px] w-full sm:h-[260px]">
        {isLoading && (
          <div className="absolute inset-0 z-10 flex items-center justify-center rounded-xl bg-white/70 text-xs text-slate-500 backdrop-blur-[1px]">
            <Loader2 className="mr-2 h-4 w-4 animate-spin text-brand-500" />
            Memuat grafik tren...
          </div>
        )}
        <div ref={containerRef} className="h-full w-full" />
      </div>
    </div>
  );
}

/** Follows the portal's light/dark switch (the data-affiliate-theme attribute). */
function useAffiliateDark(): boolean {
  const [dark, setDark] = useState(false);
  useEffect(() => {
    const read = () =>
      setDark(
        document
          .querySelector("[data-affiliate-theme]")
          ?.getAttribute("data-affiliate-theme") === "dark",
      );
    read();
    const obs = new MutationObserver(read);
    obs.observe(document.body, {
      attributes: true,
      subtree: true,
      attributeFilter: ["data-affiliate-theme"],
    });
    return () => obs.disconnect();
  }, []);
  return dark;
}
