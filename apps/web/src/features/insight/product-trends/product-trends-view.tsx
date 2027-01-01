"use client";

import { useQueries, useQuery, keepPreviousData } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowDownRight,
  ArrowUpDown,
  ArrowUpRight,
  BarChart3,
  Boxes,
  Flame,
  GitCompareArrows,
  Info,
  Loader2,
  PackageX,
  PackageMinus,
  Radar,
  Moon,
  HelpCircle,
  Search,
  Skull,
  Sprout,
  TrendingDown,
  Waves,
  X,
  type LucideIcon,
} from "lucide-react";
import { useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { ActionBadge, ClassBadge, ConfidencePill, DetailPanel, RecommendationPanel, RecoveryBadge, ScoreRing, SourceList } from "./detail-panel";
import {
  ACTION_META,
  AVAIL_META,
  CLASS_META,
  RECOVERY_META,
  stageLabel,
  METRIC_ROWS,
  PERIODS,
  STAGE_META,
  metricText,
  num,
  signed,
  type ProductTrendDetail,
  type ProductTrendReport,
  type RecoveryAction,
  type TrendAction,
  type TrendClass,
  type TrendProduct,
  type TrendStage,
} from "./types";
import { AutoMobilePageHero } from "@/components/enterprise/mobile-page-hero";

// The statuses grouped by what they ask of the seller.
const CLASS_GROUPS: { title: string; classes: TrendClass[] }[] = [
  { title: "Permintaan sehat", classes: ["HOT_TREND", "GROWING", "STABLE", "SEASONAL"] },
  { title: "Perlu tindakan", classes: ["OUT_OF_STOCK", "LOW_STOCK", "DECLINING", "SATURATED"] },
  { title: "Tidak laku / dihentikan", classes: ["DORMANT", "DEAD", "SEASONAL_INACTIVE", "DISCONTINUED"] },
  { title: "Belum bisa dinilai", classes: ["INSUFFICIENT_DATA"] },
];

const CARD = "rounded-2xl border border-[#E3EAF6] bg-white shadow-[0_1px_4px_rgba(30,64,175,0.06)]";
const PAGE = 40;
const COMPARE_COLORS = ["#1652F0", "#0EA5E9", "#10B981", "#F59E0B"];

type SortKey = "score" | "growth" | "momentum" | "margin" | "units" | "confidence";

const sortValue: Record<SortKey, (p: TrendProduct) => number> = {
  score: (p) => p.score,
  growth: (p) => p.metrics.sales_growth.value ?? -1e9,
  momentum: (p) => p.metrics.demand_momentum.value ?? -1e9,
  margin: (p) => p.metrics.profit_margin.value ?? -1e9,
  units: (p) => p.units,
  confidence: (p) => p.confidence,
};

function Kpi({ icon: Icon, label, value, sub, tone, onClick, active }: { icon: LucideIcon; label: string; value: string; sub?: string; tone: string; onClick?: () => void; active?: boolean }) {
  const Tag = onClick ? "button" : "div";
  return (
    <Tag
      type={onClick ? "button" : undefined}
      onClick={onClick}
      aria-pressed={onClick ? active : undefined}
      className={cn(CARD, "flex items-start gap-3 p-4 text-left transition", onClick && "hover:border-[#A9C2F5]", active && "border-[#1652F0] ring-2 ring-[#1652F0]/15")}
    >
      <span className={cn("flex h-9 w-9 shrink-0 items-center justify-center rounded-xl", tone)}>
        <Icon className="h-4.5 w-4.5" />
      </span>
      <span className="min-w-0">
        <span className="block text-[11.5px] font-semibold text-[#5B6B8C]">{label}</span>
        <span className="block text-[22px] leading-tight font-bold text-[#0B1437] tabular-nums">{value}</span>
        {sub && <span className="block text-[11px] text-[#7A88A8]">{sub}</span>}
      </span>
    </Tag>
  );
}

function Delta({ v, unit = "%" }: { v: number | null; unit?: string }) {
  if (v === null) return <span className="text-[#94A3B8]">—</span>;
  const up = v > 0;
  return (
    <span className={cn("inline-flex items-center gap-0.5 font-semibold tabular-nums", v === 0 ? "text-[#44527A]" : up ? "text-[#047857]" : "text-[#B91C1C]")}>
      {v !== 0 && (up ? <ArrowUpRight className="h-3.5 w-3.5" /> : <ArrowDownRight className="h-3.5 w-3.5" />)}
      {signed(v, unit)}
    </span>
  );
}

export function ProductTrendsView() {
  const { tr } = useLocale();
  const me = useSession();
  const { activeStore, selectedStoreScope } = useSellerStores();
  const [period, setPeriod] = useState(30);
  const [search, setSearch] = useState("");
  const [classFilter, setClassFilter] = useState<TrendClass | "">("");
  const [actionFilter, setActionFilter] = useState<TrendAction | "">("");
  const [stageFilter, setStageFilter] = useState<TrendStage | "">("");
  const [channel, setChannel] = useState("");
  const [recoveryFilter, setRecoveryFilter] = useState<RecoveryAction | "">("");
  const [showNeverSold, setShowNeverSold] = useState(false);
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "score", desc: true });
  const [page, setPage] = useState(0);
  const [openID, setOpenID] = useState<string | null>(null);
  const [compare, setCompare] = useState<string[]>([]);
  const [comparing, setComparing] = useState(false);

  const noStore = selectedStoreScope === "NONE";
  const storeId = selectedStoreScope !== "ALL" && !noStore ? activeStore?.id || selectedStoreScope : undefined;
  const query = useQuery({
    queryKey: ["provio-product-trends", me.user_id, me.merchant_id, selectedStoreScope, period],
    queryFn: () => api<ProductTrendReport>("/insight/product-trends", { query: { period, store_id: storeId } }),
    enabled: !noStore,
    placeholderData: keepPreviousData,
  });
  const rep = query.data;
  const products = useMemo(() => rep?.products ?? [], [rep]);
  const channels = useMemo(() => Array.from(new Set(products.flatMap((p) => p.channels))).sort(), [products]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = products.filter(
      (p) =>
        (showNeverSold || !p.never_sold) &&
        (!classFilter || p.class === classFilter) &&
        (!actionFilter || p.recommendation.action === actionFilter) &&
        (!recoveryFilter || p.recovery?.action === recoveryFilter) &&
        (!stageFilter || p.stage === stageFilter) &&
        (!channel || p.channels.includes(channel)) &&
        (!q || p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q) || p.category.toLowerCase().includes(q)),
    );
    const f = sortValue[sort.key];
    return list.sort((a, b) => (sort.desc ? f(b) - f(a) : f(a) - f(b)));
  }, [products, search, classFilter, actionFilter, recoveryFilter, stageFilter, channel, showNeverSold, sort]);
  const pages = Math.max(1, Math.ceil(filtered.length / PAGE));
  const shown = filtered.slice(page * PAGE, page * PAGE + PAGE);
  const open = products.find((p) => p.product_id === openID) ?? null;
  const storeKey = `${selectedStoreScope}`;

  const o = rep?.overview;
  const cls = (c: TrendClass) => o?.by_class[c] ?? 0;
  const toggleClass = (c: TrendClass) => {
    setClassFilter((v) => (v === c ? "" : c));
    setShowNeverSold(c === "DORMANT" || c === "INSUFFICIENT_DATA" || c === "DEAD" ? true : showNeverSold);
    setPage(0);
  };
  const toggleCompare = (id: string) => setCompare((v) => (v.includes(id) ? v.filter((x) => x !== id) : v.length >= 4 ? v : [...v, id]));
  const sortBy = (key: SortKey) => setSort((s) => ({ key, desc: s.key === key ? !s.desc : true }));
  const best = filtered.find((p) => !p.never_sold && (p.recommendation.action === "BUY_MORE" || p.recommendation.action === "SCALE_ADS"));

  return (
    <div className="space-y-5 pb-24 text-[#0B1437]">
      <AutoMobilePageHero title={tr("insight.trendsTitle")} />
      <header className="flex flex-col justify-between gap-4 xl:flex-row xl:items-center">
        <div className="flex items-center gap-3 max-sm:sr-only">
          <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#1652F0] to-[#0EA5E9] text-white shadow-md shadow-blue-500/25">
            <Radar className="h-6 w-6" />
          </span>
          <div>
            <h1 className="text-[23px] leading-tight font-bold tracking-[-0.02em] sm:text-[26px]">{tr("insight.trendsTitle")}</h1>
            <p className="mt-0.5 text-[13px] leading-relaxed text-[#44527A]">
              {tr("insight.trendsDesc")}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="Periode" className="inline-flex h-10 items-center rounded-xl border border-[#DCE5F5] bg-[#F1F5FE] p-0.5">
            {PERIODS.map((p) => (
              <button
                key={p.days}
                type="button"
                aria-pressed={period === p.days}
                onClick={() => {
                  setPeriod(p.days);
                  setPage(0);
                }}
                className={cn("h-full rounded-[10px] px-3 text-[12.5px] font-semibold transition", period === p.days ? "bg-[#1652F0] text-white shadow-sm" : "text-[#22315C] hover:bg-white")}
              >
                {p.label}
              </button>
            ))}
          </div>
        </div>
      </header>

      {noStore ? (
        <p className={cn(CARD, "p-6 text-[13px] text-[#44527A]")}>Akun Anda belum punya akses ke toko mana pun.</p>
      ) : query.isError ? (
        <div className={cn(CARD, "p-6 text-[13px]")}>
          <p className="font-semibold text-[#B91C1C]">Analisis gagal dimuat</p>
          <p className="mt-1 text-[#44527A]">{errorMessage(query.error)}</p>
          <button type="button" onClick={() => void query.refetch()} className="mt-3 h-9 rounded-xl bg-[#1652F0] px-4 text-[12.5px] font-semibold text-white">
            Coba lagi
          </button>
        </div>
      ) : !rep ? (
        <div className={cn(CARD, "flex h-64 items-center justify-center gap-2 text-[13px] text-[#5B6B8C]")}>
          <Loader2 className="h-4 w-4 animate-spin" /> Menganalisis produk…
        </div>
      ) : (
        <div className={cn("space-y-5 transition-opacity", query.isPlaceholderData && "opacity-60")} aria-busy={query.isFetching}>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-[#5B6B8C]">
            <span>
              Periode {rep.from} – {rep.to}
              {rep.comparable ? ` · dibanding ${rep.prev_from} – ${rep.prev_to}` : ""}
            </span>
            <span>Riwayat data: {formatNumber(rep.history_days)} hari (sejak {rep.history_start || "—"})</span>
          </div>
          {rep.note && (
            <p role="status" className="flex items-start gap-2 rounded-xl border border-[#C7D7FE] bg-[#F1F5FF] px-3.5 py-2.5 text-[12.5px] text-[#1E3A8A]">
              <Info className="mt-px h-4 w-4 shrink-0" />
              {rep.note}
            </p>
          )}

          {/* 1. Dashboard Overview */}
          <section aria-label="Product Trend Dashboard" className="grid grid-cols-2 gap-3 md:grid-cols-4">
            <Kpi icon={Boxes} label="Total Products Analyzed" value={formatNumber(o!.analyzed)} sub={o!.never_sold ? `+${formatNumber(o!.never_sold)} belum pernah terjual` : "terjual dalam riwayat"} tone="bg-[#EAF1FF] text-[#1652F0]" />
            <Kpi icon={Flame} label="Hot Trending Products" value={formatNumber(cls("HOT_TREND"))} tone="bg-[#FFF1E6] text-[#EA580C]" onClick={() => toggleClass("HOT_TREND")} active={classFilter === "HOT_TREND"} />
            <Kpi icon={Sprout} label="Growing Products" value={formatNumber(cls("GROWING"))} tone="bg-[#E8F7EE] text-[#059669]" onClick={() => toggleClass("GROWING")} active={classFilter === "GROWING"} />
            <Kpi icon={Activity} label="Stable Products" value={formatNumber(cls("STABLE"))} tone="bg-[#EAF1FF] text-[#2563EB]" onClick={() => toggleClass("STABLE")} active={classFilter === "STABLE"} />
            <Kpi icon={TrendingDown} label="Declining Products" value={formatNumber(cls("DECLINING"))} tone="bg-[#FFF7E6] text-[#D97706]" onClick={() => toggleClass("DECLINING")} active={classFilter === "DECLINING"} />
            <Kpi icon={Waves} label="Saturated Products" value={formatNumber(cls("SATURATED"))} tone="bg-[#F3EEFF] text-[#7C3AED]" onClick={() => toggleClass("SATURATED")} active={classFilter === "SATURATED"} />
            <Kpi
              icon={Skull}
              label="Dead Product Risk"
              value={formatNumber(o!.dead_risk)}
              sub={`${formatNumber(cls("DEAD"))} dead · ${formatNumber(cls("DORMANT"))} dormant perlu dicek`}
              tone="bg-[#FEECEC] text-[#DC2626]"
              onClick={() => toggleClass(cls("DEAD") > 0 ? "DEAD" : "DORMANT")}
              active={classFilter === "DEAD" || classFilter === "DORMANT"}
            />
            <Kpi icon={BarChart3} label="Average Trend Score" value={num(o!.average_score, 1)} sub="dari 100" tone="bg-[#E6F7FF] text-[#0284C7]" />
          </section>

          {/* Product Availability Intelligence */}
          <section aria-label="Product Availability Intelligence" className={cn(CARD, "p-5")}>
            <div className="mb-4 flex flex-wrap items-baseline justify-between gap-2">
              <div>
                <h2 className="text-[14px] font-bold text-[#0B1437]">Product Availability Intelligence</h2>
                <p className="mt-0.5 text-[12px] text-[#64748B]">
                  Stok harian per varian dari ledger gudang{rep.stock_since ? ` sejak ${rep.stock_since}` : ""}. Hari varian habis tidak dihitung sebagai turunnya permintaan.
                </p>
              </div>
              {(classFilter === "OUT_OF_STOCK" || classFilter === "LOW_STOCK" || classFilter === "DORMANT" || classFilter === "INSUFFICIENT_DATA" || recoveryFilter === "RESTOCK") && (
                <button
                  type="button"
                  onClick={() => {
                    if (classFilter === "OUT_OF_STOCK" || classFilter === "LOW_STOCK" || classFilter === "DORMANT" || classFilter === "INSUFFICIENT_DATA") {
                      setClassFilter("");
                    }
                    if (recoveryFilter === "RESTOCK") setRecoveryFilter("");
                    setPage(0);
                  }}
                  className="text-[11.5px] font-semibold text-[#1652F0] hover:underline"
                >
                  Reset filter ketersediaan
                </button>
              )}
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {(
                [
                  {
                    icon: PackageX,
                    label: "Out of Stock",
                    value: formatNumber(cls("OUT_OF_STOCK")),
                    sub: "tidak bisa dijual saat ini",
                    tone: "bg-[#FEE2E2] text-[#DC2626]",
                    active: classFilter === "OUT_OF_STOCK",
                    onClick: () => toggleClass("OUT_OF_STOCK"),
                  },
                  {
                    icon: PackageMinus,
                    label: "Low Stock",
                    value: formatNumber(cls("LOW_STOCK")),
                    sub: `termasuk ${formatNumber(o!.by_availability.PARTIAL_STOCK ?? 0)} produk varian habis`,
                    tone: "bg-[#FFEDD5] text-[#EA580C]",
                    active: classFilter === "LOW_STOCK",
                    onClick: () => toggleClass("LOW_STOCK"),
                  },
                  {
                    icon: Moon,
                    label: "Dormant",
                    value: formatNumber(cls("DORMANT")),
                    sub: "tersedia, tanpa penjualan",
                    tone: "bg-[#F1F5F9] text-[#475569]",
                    active: classFilter === "DORMANT",
                    onClick: () => toggleClass("DORMANT"),
                  },
                  {
                    icon: HelpCircle,
                    label: "Insufficient Data",
                    value: formatNumber(cls("INSUFFICIENT_DATA")),
                    sub: "data historis belum cukup",
                    tone: "bg-[#F8FAFC] text-[#64748B]",
                    active: classFilter === "INSUFFICIENT_DATA",
                    onClick: () => toggleClass("INSUFFICIENT_DATA"),
                  },
                  {
                    icon: TrendingDown,
                    label: "Potential Revenue Loss",
                    value: formatIDR(o!.lost_revenue),
                    sub: "estimasi hilang selama stok habis",
                    tone: "bg-[#FEF2F2] text-[#B91C1C]",
                    active: false,
                    onClick: undefined,
                  },
                  {
                    icon: Boxes,
                    label: "Replenishment",
                    value: formatNumber(o!.by_recovery.RESTOCK ?? 0),
                    sub: "produk perlu segera diisi ulang",
                    tone: "bg-[#EAF1FF] text-[#1652F0]",
                    active: recoveryFilter === "RESTOCK",
                    onClick: () => {
                      setRecoveryFilter((v) => (v === "RESTOCK" ? "" : "RESTOCK"));
                      setPage(0);
                    },
                  },
                ] as const
              ).map((item) => {
                const Icon = item.icon;
                const Tag = item.onClick ? "button" : "div";
                return (
                  <Tag
                    key={item.label}
                    type={item.onClick ? "button" : undefined}
                    onClick={item.onClick}
                    aria-pressed={item.onClick ? item.active : undefined}
                    className={cn(
                      "flex h-full w-full flex-col justify-between rounded-xl border border-[#E3EAF6] bg-white p-3.5 text-left transition",
                      item.onClick && "cursor-pointer hover:border-[#A9C2F5] hover:bg-[#FAFBFD]",
                      item.active && "border-[#1652F0] bg-[#F5F8FF] ring-2 ring-[#1652F0]/15",
                    )}
                  >
                    <div className="flex items-start justify-between gap-2.5">
                      <span className="text-[12px] font-semibold text-[#5B6B8C]">{item.label}</span>
                      <span className={cn("flex h-8 w-8 shrink-0 items-center justify-center rounded-lg", item.tone)}>
                        <Icon className="h-4 w-4" />
                      </span>
                    </div>
                    <div className="mt-2">
                      <p className="text-[20px] leading-tight font-bold tracking-tight text-[#0B1437] tabular-nums">
                        {item.value}
                      </p>
                      <p className="mt-0.5 text-[11px] leading-snug text-[#7A88A8]">{item.sub}</p>
                    </div>
                  </Tag>
                );
              })}
            </div>
          </section>

          {/* 3 & 5. Classification and lifecycle */}
          <section className="grid gap-3 lg:grid-cols-3">
            <div className={cn(CARD, "p-4")}>
              <p className="mb-3 text-[13px] font-bold">Product Classification</p>
              {/* One bar for the whole catalog, then the statuses by what they ask of you. */}
              <div className="flex h-2.5 overflow-hidden rounded-full bg-[#EEF2FA]" aria-hidden>
                {CLASS_GROUPS.flatMap((g) => g.classes).map((c) =>
                  cls(c) > 0 ? <span key={c} style={{ width: `${(cls(c) / Math.max(1, o!.analyzed)) * 100}%`, background: CLASS_META[c].dot }} /> : null,
                )}
              </div>
              <ul className="mt-3 space-y-3">
                {CLASS_GROUPS.map((g) => {
                  const shown = g.classes.filter((c) => cls(c) > 0);
                  const total = g.classes.reduce((n, c) => n + cls(c), 0);
                  return (
                    <li key={g.title}>
                      <p className="flex items-baseline justify-between text-[12px]">
                        <span className="font-semibold text-[#0B1437]">{g.title}</span>
                        <span className="tabular-nums text-[#44527A]">{formatNumber(total)}</span>
                      </p>
                      {shown.length === 0 ? (
                        <p className="mt-1 text-[11px] text-[#94A3B8]">Tidak ada</p>
                      ) : (
                        <div className="mt-1.5 flex flex-wrap gap-1.5">
                          {shown.map((c) => (
                            <button
                              key={c}
                              type="button"
                              onClick={() => toggleClass(c)}
                              aria-pressed={classFilter === c}
                              title={CLASS_META[c].text}
                              className={cn(
                                "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11.5px] font-semibold transition",
                                classFilter === c ? "border-[#1652F0] bg-[#EEF3FF] text-[#1652F0]" : "border-[#E3EAF6] text-[#22315C] hover:border-[#A9C2F5]",
                              )}
                            >
                              <span className="h-2 w-2 rounded-full" style={{ background: CLASS_META[c].dot }} />
                              {CLASS_META[c].label}
                              <span className="tabular-nums text-[#5B6B8C]">{formatNumber(cls(c))}</span>
                            </button>
                          ))}
                        </div>
                      )}
                    </li>
                  );
                })}
              </ul>
              <p className="mt-3 text-[11px] text-[#7A88A8]">Klik status untuk menyaring tabel. Status dicek berurutan: katalog, stok, lalu permintaan.</p>
            </div>
            <div className={cn(CARD, "p-4")}>
              <p className="mb-3 text-[13px] font-bold">Product Lifecycle</p>
              <ol className="space-y-2">
                {(Object.keys(STAGE_META) as TrendStage[]).map((s, i) => (
                  <li key={s}>
                    <button
                      type="button"
                      onClick={() => {
                        setStageFilter((v) => (v === s ? "" : s));
                        setPage(0);
                      }}
                      className={cn("flex w-full items-center gap-3 rounded-lg px-1.5 py-1.5 text-left transition hover:bg-[#F5F8FF]", stageFilter === s && "bg-[#EEF3FF]")}
                    >
                      <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[#EAF1FF] text-[11.5px] font-bold text-[#1652F0]">{i + 1}</span>
                      <span className="flex-1">
                        <span className="block text-[12.5px] font-semibold">{STAGE_META[s].label}</span>
                        <span className="block text-[11px] text-[#7A88A8]">{STAGE_META[s].text}</span>
                      </span>
                      <span className="text-[13px] font-bold tabular-nums">{formatNumber(o!.by_stage[s] ?? 0)}</span>
                    </button>
                  </li>
                ))}
              </ol>
            </div>
            <div className={cn(CARD, "p-4")}>
              <p className="mb-3 text-[13px] font-bold">AI Recommendation</p>
              <ul className="grid grid-cols-2 gap-2">
                {(Object.keys(ACTION_META) as TrendAction[]).map((a) => (
                  <li key={a}>
                    <button
                      type="button"
                      onClick={() => {
                        setActionFilter((v) => (v === a ? "" : a));
                        setPage(0);
                      }}
                      className={cn("w-full rounded-xl border p-2.5 text-left transition hover:border-[#A9C2F5]", actionFilter === a ? "border-[#1652F0] bg-[#F5F8FF]" : "border-[#E3EAF6]")}
                    >
                      <ActionBadge value={a} />
                      <span className="mt-1.5 block text-[20px] font-bold tabular-nums">{formatNumber(o!.by_action[a] ?? 0)}</span>
                      <span className="block text-[11px] text-[#7A88A8]">{ACTION_META[a].text}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          </section>

          {best && (
            <section className="grid gap-3 lg:grid-cols-[1fr_1.2fr]">
              <button type="button" onClick={() => setOpenID(best.product_id)} className={cn(CARD, "flex items-center gap-3 p-4 text-left hover:border-[#A9C2F5]")}>
                <ScoreRing score={best.score} size={60} />
                <span className="min-w-0">
                  <span className="block text-[11px] font-bold tracking-wide text-[#1652F0] uppercase">Peluang teratas</span>
                  <span className="line-clamp-2 block text-[14px] font-bold">{best.name}</span>
                  <span className="mt-1 flex flex-wrap items-center gap-1.5">
                    <ClassBadge value={best.class} />
                    <ActionBadge value={best.recommendation.action} />
                  </span>
                </span>
              </button>
              <RecommendationPanel p={best} />
            </section>
          )}

          {/* 2. Product Trend Table */}
          <section className={CARD} aria-label="Product Trend Table">
            <div className="flex flex-wrap items-center gap-2 border-b border-[#E3EAF6] p-3">
              <label className="flex h-10 min-w-0 flex-1 basis-full items-center gap-2 rounded-xl border border-[#DCE5F5] px-3 sm:h-9 sm:min-w-[200px] sm:basis-auto">
                <Search className="h-4 w-4 text-[#7A88A8]" />
                <input
                  value={search}
                  onChange={(e) => {
                    setSearch(e.target.value);
                    setPage(0);
                  }}
                  placeholder="Cari produk, SKU, atau kategori…"
                  className="min-w-0 flex-1 bg-transparent text-[13px] outline-none"
                />
              </label>
              <select value={classFilter} onChange={(e) => { setClassFilter(e.target.value as TrendClass | ""); setPage(0); }} aria-label="Klasifikasi" className="h-10 min-w-0 rounded-xl border border-[#DCE5F5] bg-white px-2.5 text-[12.5px] max-sm:flex-1 max-sm:basis-[45%] sm:h-9">
                <option value="">Semua klasifikasi</option>
                {(Object.keys(CLASS_META) as TrendClass[]).map((c) => (
                  <option key={c} value={c}>{CLASS_META[c].label}</option>
                ))}
              </select>
              <select value={actionFilter} onChange={(e) => { setActionFilter(e.target.value as TrendAction | ""); setPage(0); }} aria-label="Rekomendasi" className="h-10 min-w-0 rounded-xl border border-[#DCE5F5] bg-white px-2.5 text-[12.5px] max-sm:flex-1 max-sm:basis-[45%] sm:h-9">
                <option value="">Semua rekomendasi</option>
                {(Object.keys(ACTION_META) as TrendAction[]).map((a) => (
                  <option key={a} value={a}>{ACTION_META[a].label}</option>
                ))}
              </select>
              <select value={recoveryFilter} onChange={(e) => { setRecoveryFilter(e.target.value as RecoveryAction | ""); setPage(0); }} aria-label="Recovery" className="h-10 min-w-0 rounded-xl border border-[#DCE5F5] bg-white px-2.5 text-[12.5px] max-sm:flex-1 max-sm:basis-[45%] sm:h-9">
                <option value="">Semua recovery</option>
                {(Object.keys(RECOVERY_META) as RecoveryAction[]).map((a) => (
                  <option key={a} value={a}>{RECOVERY_META[a].label}</option>
                ))}
              </select>
              {channels.length > 1 && (
                <select value={channel} onChange={(e) => { setChannel(e.target.value); setPage(0); }} aria-label="Marketplace" className="h-10 min-w-0 rounded-xl border border-[#DCE5F5] bg-white px-2.5 text-[12.5px] max-sm:flex-1 max-sm:basis-[45%] sm:h-9">
                  <option value="">Semua marketplace</option>
                  {channels.map((c) => (
                    <option key={c} value={c}>{c}</option>
                  ))}
                </select>
              )}
              <label className="flex items-center gap-1.5 text-[12px] text-[#44527A]">
                <input type="checkbox" checked={showNeverSold} onChange={(e) => { setShowNeverSold(e.target.checked); setPage(0); }} className="h-4 w-4 accent-[#1652F0]" />
                Tampilkan belum pernah terjual ({formatNumber(o!.never_sold)})
              </label>
            </div>
            <div>
              <table className="stack-table w-full table-fixed text-[11.5px]">
                <colgroup>
                  <col className="w-[32px]" />
                  <col className="w-[18%]" />
                  <col className="w-[46px]" />
                  <col className="w-[7%]" />
                  <col className="w-[8.5%]" />
                  <col className="w-[6%]" />
                  <col className="w-[7.5%]" />
                  <col className="w-[6%]" />
                  <col className="w-[7.5%]" />
                  <col className="w-[6.5%]" />
                  <col className="w-[10.5%]" />
                  <col className="w-[10.5%]" />
                  <col className="w-[68px]" />
                </colgroup>
                <thead className="bg-[#F7F9FE] text-left text-[10px] font-bold tracking-tight text-[#5B6B8C] uppercase">
                  <tr>
                    <th className="px-2 py-2.5"><span className="sr-only">Bandingkan</span></th>
                    <th className="px-1.5 py-2.5">Produk</th>
                    {([["score", "Skor"], ["growth", "Growth"], ["momentum", "Momentum"], ["margin", "Margin"]] as [SortKey, string][]).map(([k, l]) => (
                      <th key={k} className="px-1.5 py-2.5">
                        <button type="button" onClick={() => sortBy(k)} className="inline-flex items-center gap-0.5 uppercase hover:text-[#1652F0]">
                          {l}
                          <ArrowUpDown className={cn("h-2.5 w-2.5 shrink-0", sort.key === k ? "text-[#1652F0]" : "opacity-40")} />
                        </button>
                      </th>
                    ))}
                    <th className="px-1.5 py-2.5">Velocity</th>
                    <th className="px-1.5 py-2.5">Konversi</th>
                    <th className="px-1.5 py-2.5">Persaingan</th>
                    <th className="px-1.5 py-2.5">Harga</th>
                    <th className="px-1.5 py-2.5">Ketersediaan</th>
                    <th className="px-1.5 py-2.5">Rekomendasi</th>
                    <th className="px-1.5 py-2.5">
                      <button type="button" onClick={() => sortBy("confidence")} className="inline-flex items-center gap-0.5 uppercase hover:text-[#1652F0]">
                        Keyakinan <ArrowUpDown className={cn("h-2.5 w-2.5 shrink-0", sort.key === "confidence" ? "text-[#1652F0]" : "opacity-40")} />
                      </button>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#EEF2FA]">
                  {shown.map((p) => {
                    const m = p.metrics;
                    return (
                      <tr key={p.product_id} className="cursor-pointer transition hover:bg-[#F7F9FF]" onClick={() => setOpenID(p.product_id)}>
                        <td className="px-2 py-2" onClick={(e) => e.stopPropagation()}>
                          <input
                            type="checkbox"
                            aria-label={`Bandingkan ${p.name}`}
                            checked={compare.includes(p.product_id)}
                            disabled={!compare.includes(p.product_id) && compare.length >= 4}
                            onChange={() => toggleCompare(p.product_id)}
                            className="h-3.5 w-3.5 accent-[#1652F0]"
                          />
                        </td>
                        <td className="px-1.5 py-2">
                          <div className="flex min-w-0 items-center gap-2">
                            {p.image_url ? (
                              // eslint-disable-next-line @next/next/no-img-element
                              <img src={p.image_url} alt="" loading="lazy" className="h-8 w-8 shrink-0 rounded-lg object-cover ring-1 ring-[#E3EAF6]" />
                            ) : (
                              <span className="h-8 w-8 shrink-0 rounded-lg bg-[#EEF3FF]" />
                            )}
                            <div className="min-w-0 flex-1">
                              <p className="truncate text-[11.5px] font-semibold" title={p.name}>{p.name}</p>
                              <p className="flex items-center gap-1 truncate text-[10px] text-[#7A88A8]">
                                <ClassBadge value={p.class} />
                                <span className="truncate">{stageLabel(p.stage)} · {p.channels.join(", ") || "—"}</span>
                              </p>
                            </div>
                          </div>
                        </td>
                        <td className="px-1 py-2"><ScoreRing score={p.score} size={32} /></td>
                        <td className="px-1.5 py-2"><Delta v={m.sales_growth.value} /></td>
                        <td className="px-1.5 py-2"><Delta v={m.demand_momentum.value} unit="%/mg" /></td>
                        <td className="px-1.5 py-2 tabular-nums">
                          {m.profit_margin.value === null ? <span className="text-[#94A3B8]">—</span> : <span className={m.profit_margin.value < 0 ? "font-semibold text-[#B91C1C]" : ""}>{num(m.profit_margin.value, 1)}%</span>}
                        </td>
                        <td className="px-1.5 py-2 tabular-nums">
                          <span className="block truncate">{num(m.sales_velocity.value ?? 0, 2)}/hr</span>
                          <span className="block truncate text-[10px] text-[#7A88A8]">{formatNumber(p.units)} unit</span>
                        </td>
                        <td className="px-1.5 py-2 tabular-nums">{metricText(m.conversion_rate, (v) => `${num(v, 1)}%`)}</td>
                        <td className="px-1.5 py-2 break-words text-[11px] leading-tight">{m.competition.label || <span className="text-[#94A3B8]">—</span>}</td>
                        <td className="px-1.5 py-2"><Delta v={m.price_trend.value} /></td>
                        <td className="px-1.5 py-2">
                          <span className={cn("block truncate text-[11px] font-semibold", AVAIL_META[p.availability.status].tone)}>{AVAIL_META[p.availability.status].label}</span>
                          <span className="block text-[9.5px] leading-tight text-[#7A88A8] tabular-nums">
                            {formatNumber(p.stock)} unit
                            {p.availability.variants_out > 0 ? ` · ${p.availability.variants_out}/${p.availability.variants_total} habis` : ""}
                            {p.availability.variants_out === 0 && p.availability.rate_pct !== null ? ` · ${num(p.availability.rate_pct, 0)}% hari` : ""}
                            {p.availability.lost_revenue > 0 ? ` · hilang ${formatIDR(p.availability.lost_revenue)}` : ""}
                          </span>
                        </td>
                        <td className="px-1.5 py-2">
                          <span className="flex flex-col items-start gap-1 overflow-hidden">
                            <ActionBadge value={p.recommendation.action} />
                            {p.recovery && <RecoveryBadge value={p.recovery.action} />}
                          </span>
                        </td>
                        <td className="px-1.5 py-2"><ConfidencePill value={p.confidence} /></td>
                      </tr>
                    );
                  })}
                  {shown.length === 0 && (
                    <tr>
                      <td colSpan={13} className="px-4 py-10 text-center text-[13px] text-[#5B6B8C]">Tidak ada produk yang cocok dengan filter.</td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[#E3EAF6] px-3 py-2.5 text-[12px] text-[#5B6B8C]">
              <span>
                {formatNumber(filtered.length)} produk · klik baris untuk detail, centang hingga 4 untuk dibandingkan
              </span>
              <span className="flex items-center gap-2">
                <button type="button" disabled={page === 0} onClick={() => setPage((x) => x - 1)} className="h-8 rounded-lg border border-[#DCE5F5] px-3 disabled:opacity-40">Sebelumnya</button>
                {page + 1} / {pages}
                <button type="button" disabled={page + 1 >= pages} onClick={() => setPage((x) => x + 1)} className="h-8 rounded-lg border border-[#DCE5F5] px-3 disabled:opacity-40">Berikutnya</button>
              </span>
            </div>
          </section>

          <p className="flex items-start gap-1.5 text-[11.5px] leading-relaxed text-[#7A88A8]">
            <AlertTriangle className="mt-px h-3.5 w-3.5 shrink-0" />
            Skor tidak memakai omzet: pertumbuhan permintaan 35%, margin bersih 25%, risiko stok 15%, kecepatan jual 10%, konversi 10%, persaingan 5%. Data yang tidak tersedia
            tidak dihitung dan menurunkan keyakinan.
          </p>
        </div>
      )}

      {compare.length > 0 && rep && (
        <div className="fixed inset-x-0 bottom-0 z-[90] border-t border-[#D6E2FB] bg-white/95 px-4 py-3 backdrop-blur sm:px-6">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2">
            <span className="text-[12.5px] font-semibold">{compare.length} produk dipilih untuk dibandingkan</span>
            <span className="flex gap-2">
              <button type="button" onClick={() => setCompare([])} className="h-9 rounded-xl border border-[#DCE5F5] px-3 text-[12.5px] font-semibold text-[#44527A]">Hapus pilihan</button>
              <button type="button" disabled={compare.length < 2} onClick={() => setComparing(true)} className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#1652F0] px-4 text-[12.5px] font-semibold text-white disabled:opacity-40">
                <GitCompareArrows className="h-4 w-4" /> Bandingkan
              </button>
            </span>
          </div>
        </div>
      )}

      {open && rep && <DetailPanel product={open} period={period} storeKey={storeKey} storeId={storeId} market={rep.market} onClose={() => setOpenID(null)} />}
      {comparing && rep && (
        <ComparePanel
          products={compare.map((id) => products.find((p) => p.product_id === id)).filter((p): p is TrendProduct => !!p)}
          period={period}
          storeKey={storeKey}
          storeId={storeId}
          onClose={() => setComparing(false)}
        />
      )}
    </div>
  );
}

function ComparePanel({ products, period, storeKey, storeId, onClose }: { products: TrendProduct[]; period: number; storeKey: string; storeId?: string; onClose: () => void }) {
  const details = useQueries({
    queries: products.map((p) => ({
      queryKey: ["provio-product-trend", p.product_id, period, storeKey],
      queryFn: () => api<ProductTrendDetail>(`/insight/product-trends/${p.product_id}`, { query: { period, store_id: storeId } }),
    })),
  });
  const series = useMemo(() => {
    const byDate = new Map<string, Record<string, number | string>>();
    details.forEach((d, i) => {
      for (const pt of d.data?.daily ?? []) {
        if (pt.forecast) continue;
        const row = byDate.get(pt.date) ?? { date: pt.date };
        row[`p${i}`] = pt.units;
        byDate.set(pt.date, row);
      }
    });
    return Array.from(byDate.values()).sort((a, b) => String(a.date).localeCompare(String(b.date)));
  }, [details]);
  const loading = details.some((d) => d.isLoading);
  const rows: [string, (p: TrendProduct) => string][] = [
    ["Product Trend Score", (p) => String(p.score)],
    ["Status", (p) => CLASS_META[p.class].label],
    ["Permintaan", (p) => CLASS_META[p.demand_status].label],
    ["Ketersediaan", (p) => `${AVAIL_META[p.availability.status].label} · ${p.availability.rate_pct === null ? "—" : `${num(p.availability.rate_pct, 0)}% hari`}`],
    ["Varian habis", (p) => (p.availability.variants_total > 1 ? `${p.availability.variants_out} dari ${p.availability.variants_total} · ${num(p.availability.out_share_pct ?? 0, 0)}% permintaan` : "—")],
    ["Permintaan saat stok ada", (p) => (p.availability.demand_in_stock === null ? "—" : `${num(p.availability.demand_in_stock, 2)} unit/hari`)],
    ["Revenue loss (stok habis)", (p) => formatIDR(p.availability.lost_revenue)],
    ["Lifecycle", (p) => stageLabel(p.stage)],
    ...METRIC_ROWS.map(({ key, label, format }) => [label, (p: TrendProduct) => metricText(p.metrics[key], format) + (p.metrics[key].label ? ` · ${p.metrics[key].label}` : "")] as [string, (p: TrendProduct) => string]),
    ["Unit terjual", (p) => formatNumber(p.units)],
    ["Laba periode", (p) => (p.profit === null ? "HPP belum lengkap" : formatIDR(p.profit))],
    ["Perkiraan 30 hari", (p) => `${num(p.forecast.units_30, 1)} unit`],
    ["Saran beli", (p) => (p.forecast.recommend_stock > 0 ? `${formatNumber(p.forecast.recommend_stock)} unit` : "Stok cukup")],
    ["Rekomendasi", (p) => ACTION_META[p.recommendation.action].label + (p.recovery ? ` · ${RECOVERY_META[p.recovery.action].label}` : "")],
    ["Keyakinan data", (p) => `${p.confidence}%`],
  ];
  return createPortal(
    <div className="fixed inset-0 z-[110] flex items-end justify-center bg-slate-950/40 sm:items-center sm:p-6" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <section role="dialog" aria-modal="true" aria-label="Product Comparison" className="flex max-h-[92dvh] w-full max-w-6xl flex-col overflow-hidden rounded-t-3xl bg-white shadow-2xl sm:rounded-3xl">
        <header className="flex items-center justify-between border-b border-[#E3EAF6] px-5 py-3.5">
          <p className="flex items-center gap-2 text-[15px] font-bold text-[#0B1437]">
            <GitCompareArrows className="h-5 w-5 text-[#1652F0]" /> Product Comparison
          </p>
          <button type="button" onClick={onClose} aria-label="Tutup" className="flex h-10 w-10 items-center justify-center rounded-xl text-[#5B6B8C] hover:bg-[#F1F5FE]">
            <X className="h-5 w-5" />
          </button>
        </header>
        <div className="space-y-4 overflow-y-auto p-4 sm:p-5">
          <div className="h-[240px] rounded-2xl bg-[#F7F9FE] p-3">
            {loading ? (
              <div className="flex h-full items-center justify-center gap-2 text-[12.5px] text-[#5B6B8C]">
                <Loader2 className="h-4 w-4 animate-spin" /> Memuat grafik…
              </div>
            ) : (
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={series} margin={{ top: 6, right: 8, left: -14, bottom: 0 }}>
                  <CartesianGrid stroke="#E3EAF6" vertical={false} />
                  <XAxis dataKey="date" tick={{ fontSize: 10.5, fill: "#5B6B8C" }} minTickGap={24} tickLine={false} />
                  <YAxis tick={{ fontSize: 10.5, fill: "#5B6B8C" }} tickLine={false} axisLine={false} allowDecimals={false} />
                  <Tooltip contentStyle={{ borderRadius: 12, border: "1px solid #E3EAF6", fontSize: 12 }} />
                  <Legend wrapperStyle={{ fontSize: 11.5 }} />
                  {products.map((p, i) => (
                    <Line key={p.product_id} dataKey={`p${i}`} name={p.name.slice(0, 28)} stroke={COMPARE_COLORS[i]} strokeWidth={2} dot={false} connectNulls />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            )}
          </div>
          <div className="overflow-x-auto">
            <table className="stack-table w-full min-w-[640px] text-[12.5px]">
              <thead>
                <tr>
                  <th className="w-44 px-2 py-2 text-left text-[11px] font-bold text-[#5B6B8C] uppercase">Indikator</th>
                  {products.map((p, i) => (
                    <th key={p.product_id} className="px-2 py-2 text-left align-bottom">
                      <span className="flex items-center gap-1.5">
                        <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: COMPARE_COLORS[i] }} />
                        <span className="line-clamp-2 font-semibold text-[#0B1437]">{p.name}</span>
                      </span>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EEF2FA]">
                {rows.map(([label, fn]) => (
                  <tr key={label}>
                    <td className="px-2 py-2 font-semibold text-[#44527A]">{label}</td>
                    {products.map((p) => (
                      <td key={p.product_id} className="px-2 py-2 tabular-nums text-[#0B1437]">{fn(p)}</td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>,
    document.body,
  );
}
