"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, BadgePercent, BarChart3, Calculator, Gift, Layers, Lightbulb, Loader2, PackagePlus, PackageX, Pencil, Plus, RefreshCw, Sparkles, Square, Star, Ticket, TrendingUp, Upload, Zap, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { ConfirmDialog } from "@/components/enterprise/enterprise-ui";
import { message, Notice, ShopeeShops, type Shop } from "@/features/growth/boost-view";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import {
  buildSingleDeadStockDraft,
  DeadStockPromoPanel,
} from "@/features/growth/dead-stock-promo-panel";
import {
  LosingProductPriceModal,
  type LosingProductWarning,
} from "@/features/growth/losing-product-price-modal";
import { PromoEditor } from "@/features/growth/promotion-editor";
import { PromoImpactPanel } from "@/features/growth/promo-impact-panel";
import {
  PromoDraftNetProfitCard,
  PromoProfitSimulatorPanel,
  useStoreCalcDefaults,
  type CalcDefaults,
} from "@/features/growth/promo-profit-breakdown";
import { SmartCrossSellingPanel } from "@/features/growth/smart-cross-selling-panel";
import { KINDS, promotionKey, rupiah, when, type Forecast, type Kind, type Overview, type Promotion, type PromoDraft, type Recommendation, type SyncResult } from "@/features/growth/promotions-api";
import { ProductThumb } from "@/features/purchase/ui";
import { api } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

export const KIND_ICONS: Record<Kind, LucideIcon> = { DISCOUNT: BadgePercent, VOUCHER: Ticket, BUNDLE: Layers, ADD_ON: PackagePlus, TOP_PICKS: Star, FOLLOW_PRIZE: Gift, FLASH_SALE: Zap };

type Tab = "RECOMMENDED" | "DEAD_STOCK" | "IMPACT" | "PROFIT_CALC" | "CROSS_SELL" | Kind;

const STATUS: Record<Promotion["status"], { label: string; tone: string }> = {
  RUNNING: { label: "Berjalan", tone: "bg-emerald-100 text-emerald-800" },
  UPCOMING: { label: "Akan datang", tone: "bg-blue-100 text-blue-800" },
  ENDED: { label: "Selesai", tone: "bg-slate-200 text-slate-700" },
  FAILED: { label: "Gagal", tone: "bg-rose-100 text-rose-800" },
  UNKNOWN: { label: "Periksa di Shopee", tone: "bg-amber-100 text-amber-900" },
  SENDING: { label: "Dikirim", tone: "bg-amber-100 text-amber-900" },
};
const active = (p: Promotion) => p.status === "RUNNING" || p.status === "UPCOMING";

export function GrowthPromotionsView() {
  return (
    <GrowthShell title="Promotion Engine" subtitle="Promo Shopee yang dihitung dari profit sebenarnya: setelah semua potongan Shopee, HPP, dan biaya kemasan." hidePeriod>
      <ShopeeShops feature="Promotion Engine">{(shop) => <PromoShop shop={shop} />}</ShopeeShops>
    </GrowthShell>
  );
}

function PromoShop({ shop }: { shop: Shop }) {
  const { isDark } = useGrowthUI();
  const canWrite = useCan("integrations:write");
  const qc = useQueryClient();
  const id = shop.channel_account_id;
  const [tab, setTab] = useState<Tab>("RECOMMENDED");
  const [draft, setDraft] = useState<Partial<PromoDraft> & { kind: Kind } | null>(null);
  const [editing, setEditing] = useState<Promotion | null>(null);
  const [ending, setEnding] = useState<Promotion | null>(null);
  const [updatingWarning, setUpdatingWarning] = useState<LosingProductWarning | null>(null);
  const [notice, setNotice] = useState<{ tone: "ok" | "error" | "info"; text: string } | null>(null);
  const query = useQuery({ queryKey: promotionKey(id), queryFn: () => api<Overview>(`/growth/promotions/${id}`), staleTime: 60_000, placeholderData: keepPreviousData });
  const calcDefaultsQuery = useStoreCalcDefaults(true);
  const refresh = () => qc.invalidateQueries({ queryKey: promotionKey(id) });

  const sync = useMutation({
    mutationFn: () => api<SyncResult>(`/growth/promotions/${id}/sync`, { method: "POST", body: {} }),
    onSuccess: async (r) => {
      const problems = Object.entries(r.problems) as [Kind, string][];
      setNotice({
        tone: problems.length > 0 ? "info" : "ok",
        text: [`${r.found} promo aktif dibaca dari Shopee.`, ...problems.map(([k, why]) => `${KINDS[k].label}: ${why}`)].join(" "),
      });
      await refresh();
    },
    onError: (err) => setNotice({ tone: "error", text: message(err) }),
  });
  const end = useMutation({
    mutationFn: (p: Promotion) => api<void>(`/growth/promotions/${id}/${p.id}/end`, { method: "POST", body: {} }),
    onSuccess: async (_r, p) => {
      setNotice({ tone: "ok", text: `"${p.name}" ${p.status === "UPCOMING" ? "dibatalkan" : "diakhiri"} di Shopee.` });
      await refresh();
    },
    onError: (err) => setNotice({ tone: "error", text: message(err) }),
  });

  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const card = cn("rounded-2xl border", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white");
  if (query.isError) return <Notice tone="error">{message(query.error)}</Notice>;
  const d = query.data;
  if (!d) {
    return (
      <p className={cn("flex items-center gap-2 text-[13px]", muted)}>
        <Loader2 className="h-4 w-4 animate-spin" /> Menghitung profit dan rekomendasi…
      </p>
    );
  }
  const e = d.economics;
  const noCost = d.products.filter((p) => p.cost === null && p.stock > 0).length;
  const start = (next: Partial<PromoDraft> & { kind: Kind }) => {
    setNotice(null);
    setDraft(next);
  };
  const deadStock = d.dead_stock ?? [];
  const totalDeadStockValue = deadStock.reduce((acc, x) => acc + x.stock_value, 0);
  const kind =
    tab === "RECOMMENDED" || tab === "DEAD_STOCK" || tab === "IMPACT" || tab === "PROFIT_CALC" || tab === "CROSS_SELL"
      ? null
      : tab;

  return (
    <div className="space-y-4">
      {d.last_order_at && Date.now() - new Date(d.last_order_at).getTime() > 2 * 86_400_000 && <Notice tone="info">Pesanan terakhir yang tersinkron: {when(d.last_order_at)}. Sinkronkan pesanan dulu supaya rekomendasi dan hasil promo memakai data terbaru.</Notice>}
      {notice && <Notice tone={notice.tone}>{notice.text}</Notice>}

      <section className={cn(card, "flex flex-wrap items-center justify-between gap-x-8 gap-y-4 p-4 sm:px-5")}>
        <dl className="flex flex-wrap gap-x-8 gap-y-3">
          <Fact label="Diterima dari penjualan" value={`${Math.round(e.payout_rate * 100)}%`} hint={e.settled > 0 ? `Dari ${formatNumber(e.settled)} pesanan yang dananya sudah cair, sebelum biaya tetap` : "Perkiraan, karena belum cukup pesanan yang dananya cair"} muted={muted} />
          <Fact label="Biaya tetap per pesanan" value={rupiah(e.fixed_fee + e.order_cost)} hint={`Shopee ${rupiah(e.fixed_fee)} + kemasan dan biaya per pesanan ${rupiah(e.order_cost)}`} muted={muted} />
          <Fact label="Nilai tengah pesanan" value={rupiah(d.median_order)} hint={`${formatNumber(d.orders_30d)} pesanan, 30 hari terakhir`} muted={muted} />
          <Fact label="Pesanan satu produk" value={`${Math.round(d.one_product_pct)}%`} hint="Pesanan yang hanya berisi satu jenis produk" muted={muted} />
        </dl>
        <button
          type="button"
          disabled={!canWrite || sync.isPending}
          onClick={() => {
            setNotice(null);
            sync.mutate();
          }}
          title="Membaca promo yang dibuat lewat Seller Centre"
          className={cn("inline-flex h-9 items-center gap-1.5 rounded-xl border px-3.5 text-[12.5px] font-semibold disabled:opacity-50", isDark ? "border-slate-700 hover:bg-slate-800" : "border-slate-300 hover:bg-slate-50")}
        >
          <RefreshCw className={cn("h-3.5 w-3.5", sync.isPending && "animate-spin")} /> Ambil promo dari Shopee
        </button>
      </section>

      <div role="tablist" aria-label="Jenis promo" className={cn("flex gap-1 overflow-x-auto border-b", isDark ? "border-slate-800" : "border-slate-200")}>
        {(["RECOMMENDED", "DEAD_STOCK", "IMPACT", "PROFIT_CALC", "CROSS_SELL", ...Object.keys(KINDS)] as Tab[]).map((t) => {
          const on = t === tab;
          const Icon =
            t === "RECOMMENDED"
              ? Lightbulb
              : t === "DEAD_STOCK"
                ? PackageX
                : t === "IMPACT"
                  ? BarChart3
                  : t === "PROFIT_CALC"
                    ? Calculator
                    : t === "CROSS_SELL"
                      ? Sparkles
                      : KIND_ICONS[t];
          const n =
            t === "RECOMMENDED"
              ? d.recommendations.length
              : t === "DEAD_STOCK"
                ? deadStock.length
                : t === "IMPACT"
                  ? d.promotions.filter((p) => p.result !== null).length
                  : t === "PROFIT_CALC" || t === "CROSS_SELL"
                    ? 0
                    : d.promotions.filter((p) => p.kind === t && active(p)).length;
          return (
            <button
              key={t}
              type="button"
              role="tab"
              aria-selected={on}
              onClick={() => setTab(t)}
              className={cn("-mb-px inline-flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2.5 text-[12.5px] font-semibold whitespace-nowrap", on ? "border-[#007AFF] text-[#007AFF]" : cn("border-transparent", isDark ? "text-slate-400 hover:text-white" : "text-slate-600 hover:text-slate-900"))}
            >
              <Icon className="h-3.5 w-3.5" />
              {t === "RECOMMENDED"
                ? "Rekomendasi"
                : t === "DEAD_STOCK"
                  ? "Dead Stock"
                  : t === "IMPACT"
                    ? "Dampak & Evaluasi"
                    : t === "PROFIT_CALC"
                      ? "Kalkulasi Profit & Biaya"
                      : t === "CROSS_SELL"
                        ? "Smart Cross-Selling"
                        : KINDS[t].label}
              {n > 0 && <span className={cn("rounded-full px-1.5 text-[11px] tabular-nums", on ? "bg-[#007AFF]/12" : isDark ? "bg-slate-800" : "bg-slate-100")}>{n}</span>}
            </button>
          );
        })}
      </div>

      {tab === "DEAD_STOCK" ? (
        <DeadStockPromoPanel overview={d} isDark={isDark} canWrite={canWrite} onCreatePromo={start} />
      ) : tab === "IMPACT" ? (
        <PromoImpactPanel overview={d} channelAccountId={id} isDark={isDark} />
      ) : tab === "PROFIT_CALC" ? (
        <PromoProfitSimulatorPanel
          overview={d}
          isDark={isDark}
          onCreatePromoFromSim={(simDraft) => start(simDraft)}
        />
      ) : tab === "CROSS_SELL" ? (
        <SmartCrossSellingPanel isDark={isDark} canWrite={canWrite} products={d.products} onCreatePromo={start} />
      ) : kind === null ? (
        <>
          {d.recommendations.length === 0 ? (
            <p className={cn(card, "px-5 py-10 text-center text-[13px]", muted)}>Belum ada promo yang terbukti menguntungkan dari data toko ini. Lengkapi HPP dan tunggu penjualan lebih banyak.</p>
          ) : (
            <div className="grid gap-4 xl:grid-cols-2">
              {d.recommendations.map((r) => (
                <RecommendationCard
                  key={r.title}
                  r={r}
                  products={d.products}
                  economics={d.economics}
                  defaults={calcDefaultsQuery.data}
                  running={d.promotions.some((p) => p.kind === r.draft.kind && active(p))}
                  canWrite={canWrite}
                  onUse={() => start(r.draft)}
                />
              ))}
            </div>
          )}
          {d.recommendations.some((r) => r.monthly !== null) && (
            <p className={cn("text-[12px] leading-relaxed", muted)}>
              Angka per bulan adalah simulasi jika sebagian kecil pembeli merespons, bukan janji hasil. &quot;Balik modal&quot; adalah bagian pembeli yang perlu merespons supaya potongannya tertutup.
            </p>
          )}
          {noCost > 0 && (
            <Notice tone="info">
              {formatNumber(noCost)} produk berstok belum punya HPP, jadi belum bisa dinilai untuk promo.{" "}
              <Link href="/purchase/cost" className="font-bold underline">
                Isi HPP
              </Link>
            </Notice>
          )}
          {deadStock.length > 0 && (
            <section className={cn(card, "overflow-hidden")}>
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 pt-4 pb-3 sm:px-5">
                <div>
                  <h2 className="flex items-center gap-2 text-[14px] font-bold">
                    <PackageX className="h-4 w-4 text-amber-500" />
                    <span>
                      {formatNumber(deadStock.length)} barang dead stock — prioritas nilai stok tertinggi ({rupiah(totalDeadStockValue)})
                    </span>
                  </h2>
                  <p className={cn("text-[12px]", muted)}>
                    Diurutkan dari nilai stok tertahan paling besar agar pencairan modal maksimal dengan harga promo yang tetap aman.
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    disabled={!canWrite}
                    onClick={() => {
                      const topPool = deadStock
                        .filter((x) => !x.on_sale && (x.cost === null || x.max_safe_discount_pct >= 5))
                        .slice(0, 15);
                      const chosen = topPool.length > 0 ? topPool : deadStock.slice(0, 15);
                      const safeWithHpp = chosen.filter((x) => x.cost !== null && x.max_safe_discount_pct > 0);
                      const pctVal =
                        safeWithHpp.length > 0
                          ? Math.max(5, Math.min(20, Math.min(...safeWithHpp.map((x) => x.max_safe_discount_pct)), 10))
                          : 10;
                      start({
                        kind: "DISCOUNT",
                        name: `Clearance Prioritas Stok ${pctVal}%`,
                        product_ids: chosen.map((x) => x.product_id),
                        percent: pctVal,
                      });
                    }}
                    className="inline-flex h-8.5 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3 text-[12px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-45"
                  >
                    <BadgePercent className="h-3.5 w-3.5" />
                    <span>Buat Promo Top Prioritas</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setTab("DEAD_STOCK")}
                    className={cn(
                      "inline-flex h-8.5 items-center gap-1 rounded-xl border px-3 text-[12px] font-semibold transition",
                      isDark ? "border-slate-700 hover:bg-slate-800" : "border-slate-300 hover:bg-slate-50",
                    )}
                  >
                    <span>Lihat Semua ({formatNumber(deadStock.length)})</span>
                    <ArrowRight className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
              <ul className={cn("divide-y border-t text-[12.5px]", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100")}>
                {deadStock.slice(0, 5).map((item, idx) => (
                  <li key={item.product_id} className="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3 sm:px-5">
                    <div className="flex min-w-0 flex-1 basis-64 items-center gap-3">
                      <div className="relative shrink-0">
                        <ProductThumb src={item.image_url} alt="" size={38} />
                        <span className="absolute -top-1.5 -left-1.5 rounded-md bg-amber-500 px-1.5 py-0.5 text-[10px] font-extrabold text-white tabular-nums">
                          #{idx + 1}
                        </span>
                      </div>
                      <div className="min-w-0">
                        <p className="line-clamp-2 leading-snug font-semibold" title={item.name}>
                          {item.name}
                        </p>
                        <p className={cn("text-[11.5px]", muted)}>
                          {item.tier === "DEAD" ? "0 terjual 30 hari" : `Overstock (${formatNumber(item.dead_units)} pcs >90h)`} · stok {formatNumber(item.stock)} pcs
                        </p>
                      </div>
                    </div>
                    <Pair
                      label={item.stock_cost_value !== null ? "Nilai modal stok" : "Nilai jual stok"}
                      value={rupiah(item.stock_value)}
                      note={`${formatNumber(item.stock)} pcs`}
                      muted={muted}
                    />
                    <Pair
                      label={`Saran ${KINDS[item.suggested_kind].label}`}
                      value={rupiah(item.est_promo_price)}
                      note={`diskon ${item.recommended_discount_pct}%`}
                      muted={muted}
                    />
                    <Pair
                      label="Est. kas cair"
                      value={rupiah(item.est_cash_recovery)}
                      note={item.est_unit_profit !== null ? `profit +${rupiah(Math.max(0, item.est_unit_profit))}/pcs` : "cek HPP"}
                      muted={muted}
                    />
                    <button
                      type="button"
                      disabled={!canWrite}
                      onClick={() => start(buildSingleDeadStockDraft(item, d))}
                      className="inline-flex h-8.5 shrink-0 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3 text-[12px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-45"
                    >
                      <BadgePercent className="h-3.5 w-3.5" />
                      <span>Promosikan</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {d.warnings.length > 0 && (
            <section className={cn(card, "overflow-hidden")}>
              <div className="px-4 pt-4 pb-3 sm:px-5">
                <h2 className="flex items-center gap-2 text-[14px] font-bold">
                  <TrendingUp className="h-4 w-4 text-rose-600" /> {d.warnings.length} produk dijual rugi
                </h2>
                <p className={cn("text-[12px]", muted)}>Promo tidak menolong produk ini. Menaikkan harganya langsung menambah profit.</p>
              </div>
              <ul className={cn("divide-y border-t text-[12.5px]", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100")}>
                {d.warnings.slice(0, 10).map((w) => (
                  <li key={w.product_id} className="flex flex-wrap items-center gap-x-5 gap-y-2 px-4 py-3 sm:px-5">
                    <div className="flex min-w-0 flex-1 basis-64 items-center gap-3">
                      <ProductThumb src={w.image_url} alt="" size={38} />
                      <div className="min-w-0">
                        <p className="line-clamp-2 leading-snug font-semibold" title={w.name}>
                          {w.name}
                        </p>
                        <p className={cn("text-[11.5px]", muted)}>
                          {formatNumber(w.units_30d)} terjual 30 hari, rugi {rupiah(w.lost_30d)}
                        </p>
                      </div>
                    </div>
                    <Pair label="Harga sekarang" value={rupiah(w.price)} note={`rugi ${rupiah(-w.profit)}/unit`} bad muted={muted} />
                    <Pair label="Minimal" value={rupiah(w.break_even)} note="tidak rugi" muted={muted} />
                    <Pair label="Disarankan" value={rupiah(w.safer_price)} note="margin 10%" muted={muted} />
                    <button
                      type="button"
                      disabled={!canWrite}
                      onClick={() => setUpdatingWarning(w)}
                      className="inline-flex h-8.5 shrink-0 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3 text-[12px] font-semibold text-white shadow-2xs transition hover:bg-[#0062CC] disabled:opacity-45"
                    >
                      <Upload className="h-3.5 w-3.5" />
                      <span>Update ke Marketplace</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </>
      ) : (
        <KindPanel
          kind={kind}
          overview={d}
          defaults={calcDefaultsQuery.data}
          canWrite={canWrite}
          card={card}
          muted={muted}
          onCreate={() => start(d.recommendations.find((r) => r.draft.kind === kind)?.draft ?? { kind })}
          onEdit={setEditing}
          onEnd={setEnding}
        />
      )}

      {(draft || editing) && (
        <PromoEditor
          shop={shop}
          overview={d}
          draft={draft}
          editing={editing}
          onClose={() => {
            setDraft(null);
            setEditing(null);
          }}
          onDone={async (p) => {
            setDraft(null);
            setEditing(null);
            setTab(p.kind);
            setNotice(p.problem ? { tone: "info", text: `"${p.name}" dibuat di Shopee, tetapi ${p.problem}` } : { tone: "ok", text: `"${p.name}" tersimpan di Shopee.` });
            await refresh();
          }}
          onFailed={() => void refresh()}
        />
      )}
      {updatingWarning && (
        <LosingProductPriceModal
          warning={updatingWarning}
          hpp={d.products.find((p) => p.id === updatingWarning.product_id)?.cost ?? null}
          economics={d.economics}
          defaults={calcDefaultsQuery.data}
          preferredAccountId={id}
          onClose={() => setUpdatingWarning(null)}
          onUpdated={() => {
            setNotice({
              tone: "ok",
              text: `Harga "${updatingWarning.name}" berhasil diperbarui ke marketplace.`,
            });
            void qc.invalidateQueries({ queryKey: ["growth-price-update-impacts", id] });
            void refresh();
          }}
        />
      )}
      <ConfirmDialog
        open={Boolean(ending)}
        tone="danger"
        title={ending?.status === "UPCOMING" ? `Batalkan "${ending.name}"?` : `Akhiri "${ending?.name ?? ""}"?`}
        description="Langsung diterapkan di Shopee dan tidak bisa dibatalkan. Promo yang sama harus dibuat ulang."
        confirmLabel={ending?.status === "UPCOMING" ? "Batalkan promo" : "Akhiri"}
        onClose={() => setEnding(null)}
        onConfirm={() => {
          const p = ending!;
          setEnding(null);
          setNotice(null);
          end.mutate(p);
        }}
      />
    </div>
  );
}

function Fact({ label, value, hint, muted }: { label: string; value: string; hint: string; muted: string }) {
  return (
    <div title={hint}>
      <dt className={cn("text-[12px]", muted)}>{label}</dt>
      <dd className="text-[17px] font-bold tabular-nums">{value}</dd>
    </div>
  );
}

function Pair({ label, value, note, bad, muted }: { label: string; value: string; note: string; bad?: boolean; muted: string }) {
  return (
    <div className="w-28">
      <p className={cn("text-[11.5px]", muted)}>{label}</p>
      <p className="font-bold tabular-nums">{value}</p>
      <p className={cn("text-[11.5px]", bad ? "font-semibold text-rose-600" : muted)}>{note}</p>
    </div>
  );
}

const pct = (v: number) => `${(v * 100).toLocaleString("id-ID", { maximumFractionDigits: 1 })}%`;

function RecommendationCard({
  r,
  products,
  economics,
  defaults,
  running,
  canWrite,
  onUse,
}: {
  r: Recommendation;
  products: Overview["products"];
  economics: Overview["economics"];
  defaults?: CalcDefaults;
  running: boolean;
  canWrite: boolean;
  onUse: () => void;
}) {
  const { isDark } = useGrowthUI();
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const Icon = KIND_ICONS[r.draft.kind];
  return (
    <article className={cn("flex flex-col rounded-2xl border p-4 sm:p-5", isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white")}>
      <div className="flex items-start gap-3">
        <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#007AFF]/10 text-[#007AFF]">
          <Icon className="h-5 w-5" />
        </span>
        <div className="min-w-0">
          <h2 className="text-[14.5px] leading-snug font-bold">{r.title}</h2>
          <p className={cn("text-[12px]", muted)}>
            {KINDS[r.draft.kind].label} · {r.goal}
          </p>
        </div>
      </div>
      {r.monthly !== null && r.break_even !== null && (
        <div className={cn("mt-3.5 flex flex-wrap gap-x-8 gap-y-2 rounded-xl px-3.5 py-3", isDark ? "bg-emerald-950/50" : "bg-emerald-50")}>
          <div>
            <p className={cn("text-[11.5px]", isDark ? "text-emerald-200/80" : "text-emerald-900/75")}>Jika {pct(r.uptake)} pembeli merespons</p>
            <p className={cn("text-[17px] font-bold tabular-nums", isDark ? "text-emerald-300" : "text-emerald-800")}>+{rupiah(r.monthly)}/bulan</p>
          </div>
          <div>
            <p className={cn("text-[11.5px]", isDark ? "text-emerald-200/80" : "text-emerald-900/75")}>Balik modal</p>
            <p className={cn("text-[17px] font-bold tabular-nums", isDark ? "text-emerald-300" : "text-emerald-800")}>{pct(r.break_even)} pembeli</p>
          </div>
        </div>
      )}
      <ul className={cn("mt-3.5 list-disc space-y-1.5 pl-4 text-[12.5px] leading-relaxed", isDark ? "text-slate-300" : "text-slate-700")}>
        {r.reasons.map((x) => (
          <li key={x}>{x}</li>
        ))}
      </ul>
      <Thumbs forecast={r.forecast} muted={muted} />
      <PromoDraftNetProfitCard
        draft={r.draft}
        products={products}
        economics={economics}
        defaults={defaults}
        isDark={isDark}
      />
      <div className="mt-auto flex flex-wrap items-center gap-3 pt-4">
        <button type="button" disabled={!canWrite} onClick={onUse} className="inline-flex h-9 items-center rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50">
          Tinjau promo
        </button>
        {running && <span className={cn("text-[12px]", muted)}>Sudah ada {KINDS[r.draft.kind].label} yang aktif</span>}
      </div>
    </article>
  );
}

function Thumbs({ forecast, muted }: { forecast: Forecast; muted: string }) {
  if (forecast.lines.length === 0) return null;
  return (
    <div className="mt-3 flex items-center gap-1.5">
      {forecast.lines.slice(0, 6).map((l) => (
        <span key={l.product_id} title={l.name}>
          <ProductThumb src={l.image_url} alt={l.name} size={32} />
        </span>
      ))}
      {forecast.lines.length > 6 && <span className={cn("text-[12px]", muted)}>+{forecast.lines.length - 6}</span>}
    </div>
  );
}

function KindPanel({ kind, overview, defaults, canWrite, card, muted, onCreate, onEdit, onEnd }: {
  kind: Kind;
  overview: Overview;
  defaults?: CalcDefaults;
  canWrite: boolean;
  card: string;
  muted: string;
  onCreate: () => void;
  onEdit: (p: Promotion) => void;
  onEnd: (p: Promotion) => void;
}) {
  const { isDark } = useGrowthUI();
  const list = overview.promotions.filter((p) => p.kind === kind);
  const info = KINDS[kind];
  return (
    <section className={cn(card, "overflow-hidden")}>
      <div className="flex flex-wrap items-center justify-between gap-3 p-4 sm:px-5">
        <div className="min-w-0 flex-1 basis-72">
          <h2 className="text-[14.5px] font-bold">{info.label}</h2>
          <p className={cn("text-[12.5px]", muted)}>{info.text}</p>
        </div>
        <button type="button" disabled={!canWrite} onClick={onCreate} className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50">
          <Plus className="h-4 w-4" /> Buat {info.label}
        </button>
      </div>
      {list.length === 0 ? (
        <p className={cn("border-t px-5 py-10 text-center text-[12.5px]", isDark ? "border-slate-800" : "border-slate-100", muted)}>Belum ada {info.label} yang tercatat. Promo dari Seller Centre muncul setelah Anda menekan &quot;Ambil promo dari Shopee&quot;.</p>
      ) : (
        <ul className={cn("divide-y border-t text-[12.5px]", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100")}>
          {list.map((p) => (
            <li key={p.id} className="flex flex-wrap items-center gap-x-5 gap-y-2.5 px-4 py-3.5 sm:px-5">
              <div className="min-w-0 flex-1 basis-64">
                <p className="flex flex-wrap items-center gap-2 font-semibold">
                  {p.name}
                  <span className={cn("rounded-md px-2 py-0.5 text-[11px] font-semibold", STATUS[p.status].tone)}>{STATUS[p.status].label}</span>
                </p>
                <p className={cn("mt-0.5 text-[12px]", muted)}>
                  {[p.starts_at && p.ends_at ? `${when(p.starts_at)} – ${when(p.ends_at)}` : "Tanpa batas waktu", planText(p), p.source === "SHOPEE" && "dari Seller Centre"].filter(Boolean).join(" · ")}
                </p>
                {p.problem && <p className={cn("mt-1 text-[12px] font-medium", p.status === "FAILED" ? "text-rose-600" : isDark ? "text-amber-300" : "text-amber-800")}>{p.problem}</p>}
                {kind !== "TOP_PICKS" && (
                  <PromoDraftNetProfitCard
                    draft={p.plan}
                    products={overview.products}
                    economics={overview.economics}
                    defaults={defaults}
                    isDark={isDark}
                  />
                )}
              </div>
              {p.result && (
                <div title={`${p.result.days.toLocaleString("id-ID")} hari promo dibanding ${p.result.days.toLocaleString("id-ID")} hari sebelumnya, sebelum iklan. Produk tanpa HPP tidak dihitung.`}>
                  <p className={cn("text-[11.5px]", muted)}>Profit per hari</p>
                  <p className="font-bold tabular-nums">
                    {rupiah(p.result.profit_per_day_before)} → <span className={p.result.profit_per_day >= p.result.profit_per_day_before ? "text-emerald-600" : "text-rose-600"}>{rupiah(p.result.profit_per_day)}</span>
                  </p>
                  <p className={cn("text-[11.5px]", muted)}>
                    Pesanan {formatNumber(p.result.orders_before)} → {formatNumber(p.result.orders)}
                  </p>
                </div>
              )}
              {p.quantity > 0 && (kind === "VOUCHER" || kind === "FOLLOW_PRIZE") && (
                <div>
                  <p className={cn("text-[11.5px]", muted)}>Dipakai</p>
                  <p className="font-bold tabular-nums">
                    {formatNumber(p.used)} / {formatNumber(p.quantity)}
                  </p>
                </div>
              )}
              {active(p) && canWrite && p.external_id !== "0" && (
                <div className="flex gap-1.5">
                  {kind !== "FLASH_SALE" && (
                    <button type="button" onClick={() => onEdit(p)} className={cn("inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-[12px] font-semibold", isDark ? "border-slate-700 hover:bg-slate-800" : "border-slate-300 hover:bg-slate-50")}>
                      <Pencil className="h-3 w-3" /> Ubah
                    </button>
                  )}
                  <button type="button" onClick={() => onEnd(p)} className={cn("inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-[12px] font-semibold text-rose-600", isDark ? "border-slate-700 hover:bg-slate-800" : "border-slate-300 hover:bg-rose-50")}>
                    <Square className="h-3 w-3" /> {p.status === "UPCOMING" ? "Batalkan" : "Akhiri"}
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function planText(p: Promotion): string {
  const d = p.plan;
  const off = d.amount > 0 ? rupiah(d.amount) : d.percent > 0 ? `${d.percent}%` : "";
  switch (p.kind) {
    case "VOUCHER":
    case "FOLLOW_PRIZE":
      return [d.code && `kode ${d.code}`, off && `potongan ${off}`, d.min_spend > 0 && `min. belanja ${rupiah(d.min_spend)}`].filter(Boolean).join(", ");
    case "BUNDLE":
      return off ? `beli ${d.min_items} hemat ${off}` : "";
    default:
      return [off && `diskon ${off}`, d.product_ids.length > 0 && `${d.product_ids.length} produk`].filter(Boolean).join(", ");
  }
}

