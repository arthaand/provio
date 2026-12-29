"use client";

import { useQuery } from "@tanstack/react-query";
import { Coins, Gift, TrendingDown, Wallet } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { EnterpriseDataTable, EnterpriseKpiCard, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n/locale-context";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { formatRupiah, formatRupiahUnit } from "@/features/backoffice/api";
import { SectionCard } from "@/features/backoffice/ui";

type TokenPackage = { id: string; code: string; name: string; description: string; tokens: number; bonus: number; price: number };
const PPN_RATE = 0.11;
type TokenSummary = { balance: number; total_topup: number; total_used: number; used_30d: number };
type LedgerEntry = { id: number; delta: number; balance_after: number; activity: string; reference: string; notes: string; created_at: string };
type CheckoutResult = { invoice_no: string; snap_token: string; redirect_url: string };

/** Human label for a ledger activity ("USAGE:AI_CHAT" → "Pemakaian · AI CHAT"). */
function activityLabel(a: string, t: (id: string, en: string) => string): string {
  if (a === "TOPUP") return t("Top up", "Top up");
  if (a === "ADJUSTMENT") return t("Penyesuaian admin", "Admin adjustment");
  if (a === "REFUND") return t("Refund", "Refund");
  if (a.startsWith("USAGE:"))
    return t(
      `Pesanan diproses · ${a.slice(6).replaceAll("_", " ")}`,
      `Order processed · ${a.slice(6).replaceAll("_", " ")}`,
    );
  return a;
}

export function TokenTab({
  canManage,
  gatewayEnabled,
  openSnap,
  onError,
}: {
  canManage: boolean;
  gatewayEnabled: boolean;
  openSnap: (token: string, redirectURL: string, invoiceNo: string) => Promise<void>;
  onError: (msg: string) => void;
}) {
  const { t } = useLocale();
  const overview = useQuery({
    queryKey: ["billing", "tokens"],
    queryFn: () => api<{ summary: TokenSummary; packages: TokenPackage[] }>("/billing/tokens"),
  });
  const ledger = useQuery({
    queryKey: ["billing", "tokens", "ledger"],
    queryFn: async () => (await api<{ data: LedgerEntry[] }>("/billing/tokens/ledger")).data,
  });
  const [paying, setPaying] = useState<string | null>(null);

  const s = overview.data?.summary;
  const packages = overview.data?.packages ?? [];
  // Best value = lowest price per pesanan, used for the "Paling hemat" tag.
  const perToken = (p: TokenPackage) => p.price / (p.tokens + p.bonus);
  const best = packages.length > 1 ? packages.reduce((a, b) => (perToken(b) < perToken(a) ? b : a)) : undefined;
  const basePerToken = packages.length ? Math.max(...packages.map(perToken)) : 0;

  async function buy(p: TokenPackage) {
    setPaying(p.id);
    try {
      const res = await api<CheckoutResult>("/billing/tokens/checkout", { method: "POST", body: { package_id: p.id } });
      await openSnap(res.snap_token, res.redirect_url, res.invoice_no);
    } catch (err) {
      onError(errorMessage(err));
    } finally {
      setPaying(null);
    }
  }

  const columns: TableColumn<LedgerEntry>[] = [
    { key: "date", header: t("Waktu", "Time"), sortValue: (e) => e.created_at, csvValue: (e) => e.created_at, render: (e) => <span className="text-[12px]">{formatDateTime(e.created_at)}</span> },
    {
      key: "activity",
      header: t("Aktivitas", "Activity"),
      sortValue: (e) => e.activity,
      csvValue: (e) => e.activity,
      render: (e) => (
        <div className="max-w-[360px] whitespace-normal">
          <p className="font-medium text-navy-900">{activityLabel(e.activity, t)}</p>
          {(e.notes || e.reference) && <p className="text-[11.5px] text-navy-500">{[e.reference, e.notes].filter(Boolean).join(" · ")}</p>}
        </div>
      ),
    },
    {
      key: "delta",
      header: t("Pesanan", "Orders"),
      align: "right",
      sortValue: (e) => e.delta,
      render: (e) => (
        <span className={cn("font-semibold tabular-nums", e.delta > 0 ? "text-emerald-700" : "text-navy-900")}>
          {e.delta > 0 ? "+" : "−"}
          {formatNumber(Math.abs(e.delta))}
        </span>
      ),
    },
    { key: "balance", header: t("Sisa kuota", "Remaining quota"), align: "right", sortValue: (e) => e.balance_after, render: (e) => <span className="tabular-nums">{formatNumber(e.balance_after)}</span> },
  ];

  return (
    <div>
      <div className="mb-4 grid grid-cols-2 gap-3">
        <EnterpriseKpiCard label={t("Sisa kuota pesanan", "Remaining order quota")} value={s ? formatNumber(s.balance) : "—"} icon={<Wallet className="h-4 w-4" />} tone={s && s.balance === 0 ? "amber" : "default"} />
        <EnterpriseKpiCard label={t("Pesanan diproses 30 hari", "Orders processed (30d)")} value={s ? formatNumber(s.used_30d) : "—"} icon={<TrendingDown className="h-4 w-4" />} />
      </div>

      <h2 className="mb-3 text-[15px] font-semibold text-navy-900">{t("Pilih paket kuota pesanan", "Choose an order quota package")}</h2>
      <div className="mb-6 grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {packages.map((p) => {
          const total = p.tokens + p.bonus;
          const saving = basePerToken > 0 ? Math.round((1 - perToken(p) / basePerToken) * 100) : 0;
          const isBest = best?.id === p.id;
          return (
            <div key={p.id} className={cn("flex flex-col rounded-2xl border bg-white p-5 shadow-xs", isBest ? "border-[#34c759] ring-1 ring-[#34c759]" : "border-black/[0.06]")}>
              <div className="flex items-start justify-between gap-2">
                <div>
                  <p className="text-[16px] font-semibold text-navy-900">{p.name}</p>
                  {p.description && <p className="mt-0.5 text-[12.5px] text-navy-500">{p.description}</p>}
                </div>
                {isBest && <span className="rounded-full bg-[#34c759] px-2 py-0.5 text-[10.5px] font-semibold text-white">{t("Paling hemat", "Best value")}</span>}
              </div>
              <p className="mt-4 flex items-baseline gap-1.5 text-[26px] font-bold tracking-[-0.02em] text-navy-900 tabular-nums">
                <Coins className="h-5 w-5 self-center text-amber-500" />
                {formatNumber(total)}
                <span className="text-[13px] font-medium text-navy-500">{t("pesanan", "orders")}</span>
              </p>
              {p.bonus > 0 && (
                <p className="flex items-center gap-1 text-[12px] font-medium text-emerald-700">
                  <Gift className="h-3.5 w-3.5" /> {t(`termasuk bonus ${formatNumber(p.bonus)} pesanan`, `includes ${formatNumber(p.bonus)} bonus orders`)}
                </p>
              )}
              <div className="mt-4 flex-1 text-[13px] text-navy-700">
                <p className="text-[20px] font-semibold text-navy-900 tabular-nums">{formatRupiah(p.price)}</p>
                <p className="text-[12px] text-navy-500">
                  {formatRupiahUnit(perToken(p))} / {t("pesanan", "order")}
                  {saving > 0 ? ` · ${t("hemat", "save")} ${saving}%` : ""}
                </p>
              </div>
              <Button className="mt-5 w-full" disabled={!canManage || !gatewayEnabled || p.price <= 0} loading={paying === p.id} onClick={() => buy(p)}>
                <Coins className="h-4 w-4" /> Top up
              </Button>
              {p.price > 0 && (() => {
                const tax = Math.round(p.price * PPN_RATE);
                const grandTotal = p.price + tax;
                return (
                  <div className="mt-3 space-y-1 rounded-xl border border-black/[0.06] bg-slate-50/70 px-3 py-2 text-[11.5px] text-navy-600 tabular-nums">
                    <div className="flex items-center justify-between gap-2">
                      <span>Subtotal</span>
                      <span className="font-medium text-navy-800">{formatRupiah(p.price)}</span>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span>{t("PPN 11%", "VAT 11%")}</span>
                      <span className="font-medium text-navy-800">{formatRupiah(tax)}</span>
                    </div>
                    <div className="flex items-center justify-between gap-2 border-t border-black/[0.06] pt-1 font-semibold text-navy-900">
                      <span>Total</span>
                      <span>{formatRupiah(grandTotal)}</span>
                    </div>
                  </div>
                );
              })()}
            </div>
          );
        })}
        {overview.data && packages.length === 0 && <p className="text-[13px] text-navy-500">{t("Belum ada paket kuota pesanan yang tersedia.", "No order quota packages are available yet.")}</p>}
      </div>

      <SectionCard title={t("Riwayat kuota pesanan", "Order quota history")} description={t("Setiap top up, pesanan yang diproses, dan penyesuaian beserta sisa kuota setelahnya.", "Every top up, processed order, and adjustment with the resulting balance.")} className="mb-4">
        <EnterpriseDataTable
          data={ledger.data ?? []}
          columns={columns}
          getRowId={(e) => String(e.id)}
          isLoading={ledger.isLoading}
          error={ledger.error}
          onRetry={() => ledger.refetch()}
          searchPlaceholder={t("Cari aktivitas, invoice, atau catatan…", "Search activity, invoice, or notes…")}
          searchMatcher={(e, q) => `${e.activity} ${e.reference} ${e.notes}`.toLowerCase().includes(q.toLowerCase())}
          filters={[
            {
              key: "kind",
              label: t("Jenis", "Type"),
              options: [
                { value: "TOPUP", label: t("Top up", "Top up") },
                { value: "USAGE", label: t("Pesanan diproses", "Order processed") },
                { value: "ADJUSTMENT", label: t("Penyesuaian", "Adjustment") },
                { value: "REFUND", label: t("Refund", "Refund") },
              ],
            },
          ]}
          filterMatcher={(e, f) => !f.kind || e.activity === f.kind || e.activity.startsWith(f.kind + ":")}
          exportFilename="riwayat-kuota-pesanan-provio.csv"
          emptyTitle={t("Belum ada riwayat kuota pesanan", "No order quota history yet")}
          emptyDescription={t("Top up pertama Anda akan tercatat di sini.", "Your first top up will appear here.")}
        />
      </SectionCard>
    </div>
  );
}
