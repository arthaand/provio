"use client";

import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { Crown, Gem, HeartPulse, Loader2, Moon, RefreshCw, Sparkles, UserCheck, Users, Wallet } from "lucide-react";
import { useCallback, useState } from "react";
import { EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { CustomerDrawer } from "@/features/insight/rfm/customer-drawer";
import { CustomersTab } from "@/features/insight/rfm/customers-tab";
import { OverviewTab } from "@/features/insight/rfm/overview-tab";
import { SettingsTab } from "@/features/insight/rfm/settings-tab";
import type { RFMDashboard, RFMDrill } from "@/features/insight/rfm/types";
import { CARD, CONTROL, EmptyState, InfoTip, money, moneyShort, num, shortDate, Skeleton } from "@/features/insight/rfm/ui";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type Tab = "overview" | "customers" | "recommendations" | "campaigns" | "settings";
type Period = "default" | "90" | "180" | "365" | "730" | "custom";

function isoDaysBefore(to: string, days: number): string {
  const d = new Date(`${to}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() - (days - 1));
  return d.toISOString().slice(0, 10);
}

function todayWIB(): string {
  return new Date(Date.now() + 7 * 3600_000).toISOString().slice(0, 10);
}

export function RFMView() {
  const { t, locale } = useLocale();
  const me = useSession();
  const qc = useQueryClient();
  const { selectedStoreScope } = useSellerStores();
  const canWrite = useCan("integrations:write");

  const [tab, setTab] = useState<Tab>("overview");
  const [period, setPeriod] = useState<Period>("default");
  const [to, setTo] = useState(todayWIB());
  const [customFrom, setCustomFrom] = useState(isoDaysBefore(todayWIB(), 365));
  const [channel, setChannel] = useState("");
  const [category, setCategory] = useState("");
  const [drill, setDrill] = useState<RFMDrill>({});
  const [openKey, setOpenKey] = useState<string | null>(null);
  const [recomputing, setRecomputing] = useState(false);
  const [recomputeError, setRecomputeError] = useState("");

  /** Bilingual message for an API failure (the API's own messages are Indonesian only). */
  const errorText = useCallback(
    (status: number) => {
      switch (status) {
        case 0:
          return t("Tidak dapat terhubung ke server PROViO.", "Cannot reach the PROViO server.");
        case 400:
          return t("Filter atau isian tidak valid. Periksa tanggal dan nilai yang dimasukkan.", "Invalid filter or input. Check the dates and values.");
        case 403:
          return t("Anda tidak memiliki izin untuk tindakan ini.", "You do not have permission for this action.");
        case 404:
          return t("Hasil perhitungan sudah kedaluwarsa. Muat ulang halaman.", "This calculation has expired. Reload the page.");
        default:
          return t("Terjadi kesalahan saat memuat analisis loyalitas. Coba lagi.", "Something went wrong loading the loyalty analysis. Please try again.");
      }
    },
    [t],
  );

  const from = period === "default" ? "" : period === "custom" ? customFrom : isoDaysBefore(to, Number(period));
  const noStore = selectedStoreScope === "NONE";
  const filterKey = { from, to, channel, category };
  const queryKey = ["insight-rfm-dashboard", me.merchant_id, selectedStoreScope, filterKey];
  const dashQuery = { from: from || undefined, to, channel: channel || undefined, category: category || undefined };

  /** Forces a fresh calculation (results are otherwise reused for six hours). */
  async function recalculate() {
    setRecomputing(true);
    setRecomputeError("");
    try {
      const fresh = await api<RFMDashboard>("/insight/rfm/dashboard", { query: { ...dashQuery, recompute: 1 } });
      qc.setQueryData(queryKey, fresh);
      void qc.invalidateQueries({ queryKey: ["insight-rfm-customers"] });
    } catch (err) {
      setRecomputeError(errorText((err as { status?: number }).status ?? 0));
    } finally {
      setRecomputing(false);
    }
  }

  const query = useQuery({
    queryKey,
    queryFn: () => api<RFMDashboard>("/insight/rfm/dashboard", { query: dashQuery }),
    enabled: !noStore,
    placeholderData: keepPreviousData,
    staleTime: 5 * 60_000,
  });
  const data = query.data;


  const drillTo = (d: RFMDrill) => {
    setDrill(d);
    setTab("customers");
  };

  // Recommendations and Campaigns are shown as "coming soon" and cannot be opened yet
  // (their views live in recommendations-tab.tsx and campaigns-tab.tsx).
  const tabs: { id: Tab; label: string; soon?: boolean }[] = [
    { id: "overview", label: t("Ringkasan", "Overview") },
    { id: "customers", label: t("Pelanggan", "Customers") },
    { id: "recommendations", label: t("Rekomendasi", "Recommendations"), soon: true },
    { id: "campaigns", label: t("Campaign", "Campaigns"), soon: true },
    { id: "settings", label: t("Pengaturan", "Settings") },
  ];

  const k = data?.kpis;
  const pct = (n: number) => (k && k.customers > 0 ? `${num((n / k.customers) * 100, locale, 1)}%` : "—");

  return (
    <div className="pb-24">
      <EnterprisePageHeader
        category="PROViO Insight"
        title={t("Analisis Loyalitas", "Loyalty Analysis")}
        description={t(
          "Analisis perilaku belanja pelanggan berdasarkan riwayat transaksi, frekuensi pembelian, dan nilai belanja.",
          "Analysis of customer buying behaviour based on transaction history, purchase frequency and spend value.",
        )}
      />

      {/* Filters */}
      <div className={cn(CARD, "mb-4 grid grid-cols-2 gap-2 p-3 sm:flex sm:flex-wrap sm:items-end")}>
        <FilterField label={t("Periode analisis", "Analysis period")} className="col-span-2 sm:w-48">
          <select value={period} onChange={(e) => setPeriod(e.target.value as Period)} className={cn(CONTROL, "w-full")}>
            <option value="default">
              {t("Bawaan ({n} hari)", "Default ({n} days)", { n: data?.settings.window_days ?? 365 })}
            </option>
            <option value="90">{t("90 hari", "90 days")}</option>
            <option value="180">{t("180 hari", "180 days")}</option>
            <option value="365">{t("12 bulan", "12 months")}</option>
            <option value="730">{t("24 bulan", "24 months")}</option>
            <option value="custom">{t("Rentang tanggal", "Date range")}</option>
          </select>
        </FilterField>
        {period === "custom" && (
          <FilterField label={t("Dari", "From")}>
            <input type="date" value={customFrom} max={to} onChange={(e) => setCustomFrom(e.target.value)} className={cn(CONTROL, "w-full")} />
          </FilterField>
        )}
        <FilterField
          label={t("Tanggal acuan", "Reference date")}
          tip={t("Recency dihitung dari tanggal ini. Transaksi setelah tanggal ini tidak dihitung.", "Recency is measured from this date. Orders after it are not counted.")}
          tipLabel={t("Tentang tanggal acuan", "About the reference date")}
        >
          <input type="date" value={to} max={todayWIB()} onChange={(e) => setTo(e.target.value || todayWIB())} className={cn(CONTROL, "w-full")} />
        </FilterField>
        <FilterField label={t("Marketplace / channel", "Marketplace / channel")}>
          <select value={channel} onChange={(e) => setChannel(e.target.value)} className={cn(CONTROL, "w-full sm:w-44")}>
            <option value="">{t("Semua channel", "All channels")}</option>
            {data?.channels.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
        </FilterField>
        <FilterField label={t("Kategori produk", "Product category")}>
          <select value={category} onChange={(e) => setCategory(e.target.value)} className={cn(CONTROL, "w-full sm:w-44")}>
            <option value="">{t("Semua kategori", "All categories")}</option>
            {data?.categories.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </FilterField>
        <p className="col-span-2 self-center text-[11.5px] text-[#8E8E93] sm:ml-auto sm:max-w-[220px]">
          {t("Toko mengikuti pilihan store di bagian atas.", "The store follows the store picker at the top.")}
        </p>
      </div>

      {noStore ? (
        <div className={CARD}>
          <EmptyState icon={<Users className="h-5 w-5" />} title={t("Pilih store", "Choose a store")} text={t("Pilih store untuk melihat analisis loyalitas.", "Choose a store to see the loyalty analysis.")} />
        </div>
      ) : query.isError && !data ? (
        <div className={CARD}>
          <EmptyState
            icon={<Users className="h-5 w-5" />}
            title={t("Analisis loyalitas gagal dimuat", "Could not load the loyalty analysis")}
            text={errorText((query.error as { status?: number }).status ?? 0)}
          />
        </div>
      ) : !data || !k ? (
        <div className="space-y-4">
          <p className="flex items-center gap-2 text-[12.5px] text-[#6E6E73]">
            <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
            {t("Menyiapkan analisis… perhitungan pertama untuk filter baru bisa memerlukan beberapa detik.", "Preparing the analysis… the first calculation for new filters can take a few seconds.")}
          </p>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
            {Array.from({ length: 10 }).map((_, i) => (
              <Skeleton key={i} className="h-24" />
            ))}
          </div>
          <Skeleton className="h-80" />
        </div>
      ) : (
        <div className={cn("space-y-4", query.isFetching && "opacity-80")}>
          <RunStrip
            data={data}
            fetching={query.isFetching || recomputing}
            onRecompute={() => void recalculate()}
            t={t}
            locale={locale}
          />
          {recomputeError && <p className="text-[12.5px] text-[#DC2626]">{recomputeError}</p>}

          {k.customers === 0 ? (
            <div className={CARD}>
              <EmptyState
                icon={<Users className="h-5 w-5" />}
                title={t("Belum ada pelanggan untuk dianalisis", "No customers to analyse yet")}
                text={t(
                  "Tidak ada pesanan valid dengan identitas pembeli pada periode dan filter ini. Coba perpanjang periode atau ubah filter.",
                  "There are no valid orders with a buyer identity for this period and filters. Try a longer period or other filters.",
                )}
              />
            </div>
          ) : (
            <>
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
                <EnterpriseKpiCard label={t("Pelanggan dianalisis", "Customers analysed")} value={num(k.customers, locale)} subtext={t("{n} order valid", "{n} valid orders", { n: num(data.run.orders, locale) })} icon={<Users className="h-4 w-4" />} />
                <EnterpriseKpiCard label={t("Pelanggan aktif", "Active customers")} value={num(k.active, locale)} subtext={t("{p} · skor R ≥ 3", "{p} · R score ≥ 3", { p: pct(k.active) })} icon={<UserCheck className="h-4 w-4" />} tone="emerald" />
                <EnterpriseKpiCard label={t("Champions", "Champions")} value={num(k.champions, locale)} subtext={t("{p} pelanggan terbaik", "{p} best customers", { p: pct(k.champions) })} icon={<Crown className="h-4 w-4" />} />
                <EnterpriseKpiCard label={t("Pelanggan setia", "Loyal customers")} value={num(k.loyal, locale)} subtext={pct(k.loyal)} icon={<Gem className="h-4 w-4" />} />
                <EnterpriseKpiCard label={t("Pelanggan potensial", "Potential customers")} value={num(k.potential, locale)} subtext={t("{p} · baru & calon setia", "{p} · new & potential loyal", { p: pct(k.potential) })} icon={<Sparkles className="h-4 w-4" />} />
                <EnterpriseKpiCard label={t("Berisiko tidak aktif", "At risk of churning")} value={num(k.at_risk, locale)} subtext={pct(k.at_risk)} icon={<HeartPulse className="h-4 w-4" />} tone="amber" />
                <EnterpriseKpiCard label={t("Tidak aktif", "Inactive")} value={num(k.inactive, locale)} subtext={t("{p} · tidak aktif & hilang", "{p} · hibernating & lost", { p: pct(k.inactive) })} icon={<Moon className="h-4 w-4" />} tone="red" />
                <EnterpriseKpiCard label={t("Frekuensi rata-rata", "Average frequency")} value={t("{n}×", "{n}×", { n: num(k.avg_frequency, locale, 2) })} subtext={t("{p}% belanja ulang", "{p}% repeat buyers", { p: num(k.repeat_rate, locale, 1) })} />
                <EnterpriseKpiCard label={t("Nilai transaksi rata-rata", "Average order value")} value={moneyShort(k.avg_order_value, locale)} subtext={money(k.avg_order_value, locale)} />
                <EnterpriseKpiCard label={t("Total omset pelanggan", "Total customer revenue")} value={moneyShort(k.revenue, locale)} subtext={t("Nilai barang order valid", "Item value of valid orders")} icon={<Wallet className="h-4 w-4" />} />
              </div>

              <div role="tablist" className="-mx-4 flex gap-1 overflow-x-auto border-b border-black/[0.08] px-4 [scrollbar-width:none] sm:mx-0 sm:px-0 dark:border-white/10 [&::-webkit-scrollbar]:hidden">
                {tabs.map((x) =>
                  x.soon ? (
                    <button
                      key={x.id}
                      role="tab"
                      type="button"
                      disabled
                      aria-disabled="true"
                      aria-selected={false}
                      title={t("Segera hadir", "Coming soon")}
                      className="-mb-px inline-flex shrink-0 cursor-not-allowed items-center gap-1.5 border-b-2 border-transparent px-3 py-2.5 text-[13px] font-semibold whitespace-nowrap text-[#AEAEB2]"
                    >
                      {x.label}
                      <span className="rounded-full bg-black/[0.05] px-1.5 py-0.5 text-[10px] font-semibold text-[#8E8E93] dark:bg-white/10">
                        {t("Segera hadir", "Coming soon")}
                      </span>
                    </button>
                  ) : (
                    <button
                      key={x.id}
                      role="tab"
                      type="button"
                      aria-selected={tab === x.id}
                      onClick={() => setTab(x.id)}
                      className={cn(
                        "-mb-px shrink-0 border-b-2 px-3 py-2.5 text-[13px] font-semibold whitespace-nowrap transition",
                        tab === x.id ? "border-[#007AFF] text-[#007AFF]" : "border-transparent text-[#6E6E73] hover:text-[#1D1D1F]",
                      )}
                    >
                      {x.label}
                    </button>
                  ),
                )}
              </div>

              {tab === "overview" && <OverviewTab data={data} t={t} locale={locale} onDrill={drillTo} />}
              {tab === "customers" && (
                <CustomersTab runId={data.run.id} drill={drill} setDrill={setDrill} onOpen={setOpenKey} onError={errorText} t={t} locale={locale} />
              )}
            </>
          )}
          {tab === "settings" && (
            <SettingsTab
              key={data.settings.updated_at ?? "default"}
              settings={data.settings}
              canWrite={canWrite}
              onSaved={() => void qc.invalidateQueries({ queryKey: ["insight-rfm-dashboard"] })}
              onError={errorText}
              t={t}
              locale={locale}
            />
          )}
          {k.customers === 0 && tab !== "settings" && (
            <button type="button" onClick={() => setTab("settings")} className="text-[12.5px] font-semibold text-[#007AFF]">
              {t("Buka pengaturan analisis", "Open analysis settings")}
            </button>
          )}
        </div>
      )}

      {data && <CustomerDrawer runId={data.run.id} customerKey={openKey} onClose={() => setOpenKey(null)} onError={errorText} t={t} locale={locale} />}
    </div>
  );
}

function FilterField({ label, tip, tipLabel, className, children }: { label: string; tip?: string; tipLabel?: string; className?: string; children: React.ReactNode }) {
  return (
    <label className={cn("block min-w-0", className)}>
      <span className="mb-1 flex items-center gap-1 text-[11.5px] font-medium text-[#6E6E73]">
        {label}
        {tip && <InfoTip text={tip} label={tipLabel ?? label} />}
      </span>
      {children}
    </label>
  );
}

function RunStrip({
  data,
  fetching,
  onRecompute,
  t,
  locale,
}: {
  data: RFMDashboard;
  fetching: boolean;
  onRecompute: () => void;
  t: (id: string, en: string, p?: Record<string, string | number>) => string;
  locale: string;
}) {
  const r = data.run;
  const computed = new Date(r.computed_at).toLocaleString(locale === "en" ? "en-GB" : "id-ID", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
    timeZone: "Asia/Jakarta",
  });
  return (
    <div className="flex flex-col gap-2 rounded-xl border border-[#007AFF]/15 bg-[#007AFF]/[0.04] px-3.5 py-2.5 text-[12px] text-[#3A3A3C] sm:flex-row sm:items-center sm:justify-between">
      <p className="leading-relaxed">
        {t("Periode {a} – {b}", "Period {a} – {b}", { a: shortDate(r.window_from, locale), b: shortDate(r.window_to, locale) })}
        {" · "}
        {data.settings.method === "PERCENTILE" ? t("Metode persentil", "Percentile method") : t("Metode ambang batas", "Threshold method")}
        {" · "}
        {t("Dihitung {d} WIB ({s} dtk)", "Calculated {d} WIB ({s}s)", { d: computed, s: num(r.duration_ms / 1000, locale, 1) })}
        {r.anonymous_orders > 0 && (
          <>
            {" · "}
            <span className="inline-flex items-center gap-1">
              {t("{n} order tanpa identitas pembeli tidak dihitung", "{n} orders without a buyer identity not counted", { n: num(r.anonymous_orders, locale) })}
              <InfoTip
                text={t(
                  "Order tanpa nama pengguna marketplace atau data pelanggan offline tidak bisa dikaitkan ke satu pelanggan, jadi dikeluarkan dari analisis.",
                  "Orders without a marketplace username or offline customer record cannot be linked to one customer, so they are left out.",
                )}
                label={t("Tentang order tanpa identitas", "About orders without identity")}
              />
            </span>
          </>
        )}
      </p>
      <button
        type="button"
        onClick={onRecompute}
        disabled={fetching}
        title={t("Hasil disimpan hingga 6 jam. Hitung ulang untuk memakai data terbaru.", "Results are kept for up to 6 hours. Recalculate to use the latest data.")}
        className="inline-flex h-8 shrink-0 items-center gap-1.5 self-start rounded-lg bg-white px-3 font-semibold text-[#007AFF] shadow-xs hover:bg-slate-50 disabled:opacity-60 sm:self-auto"
      >
        <RefreshCw className={cn("h-3.5 w-3.5", fetching && "animate-spin")} />
        {t("Hitung ulang", "Recalculate")}
      </button>
    </div>
  );
}
