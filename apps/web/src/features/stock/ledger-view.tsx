"use client";

import { useQuery } from "@tanstack/react-query";
import { History, Lock, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api } from "@/lib/api/client";
import type { LedgerEntry, Page } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type LedgerMovementRow = {
  id: string;
  entryNo: string;
  sku: string;
  productName: string;
  variantName: string;
  warehouse: string;
  movementType: string;
  onHandDelta: number;
  reservedDelta: number;
  onHandAfter: number;
  reference: string;
  actor: string;
  reason: string;
  createdAt: string;
};

export function LedgerView() {
  const { t, tr, locale } = useLocale();
  const canRead = useCan("inventory:read");
  const [selected, setSelected] = useState<LedgerMovementRow | null>(null);
  // ?sku= (e.g. from the inventory page) shows that SKU's history only. Read after
  // mount so the page needs no Suspense boundary for useSearchParams.
  const [skuFilter, setSkuFilter] = useState("");
  useEffect(() => {
    setSkuFilter(new URLSearchParams(window.location.search).get("sku")?.trim() ?? "");
  }, []);
  function clearSkuFilter() {
    setSkuFilter("");
    window.history.replaceState(null, "", window.location.pathname);
  }

  const ledgerQuery = useQuery({
    queryKey: ["inventory-ledger", skuFilter],
    queryFn: () =>
      api<Page<LedgerEntry>>("/inventory/ledger", { query: { limit: 100, ...(skuFilter ? { sku: skuFilter } : {}) } }),
    enabled: canRead,
  });

  const rows = useMemo<LedgerMovementRow[]>(() => {
    return (ledgerQuery.data?.items ?? []).map((e) => ({
      id: e.id,
      entryNo: `LED-${e.id.slice(0, 8).toUpperCase()}`,
      sku: e.sku,
      productName: e.product_name || "",
      variantName: e.variant_name || "",
      warehouse: e.warehouse,
      movementType: e.movement_type,
      onHandDelta: e.on_hand_delta,
      reservedDelta: e.reserved_delta,
      onHandAfter: e.on_hand_after,
      reference: `${e.reference_type}:${e.reference_id}`,
      actor: e.actor_id ? `${e.actor_type}:${e.actor_id}` : e.actor_type,
      reason: e.reason || "—",
      createdAt: new Date(e.created_at).toLocaleString(locale === "en" ? "en-GB" : "id-ID"),
    }));
  }, [ledgerQuery.data, locale]);

  const inboundTotal = rows.filter((r) => r.onHandDelta > 0).reduce((s, r) => s + r.onHandDelta, 0);
  const outboundTotal = rows.filter((r) => r.onHandDelta < 0).reduce((s, r) => s + r.onHandDelta, 0);

  const columns: TableColumn<LedgerMovementRow>[] = [
    {
      key: "entryNo",
      header: t("ID Entri & Waktu", "Entry ID & Time"),
      sortValue: (r) => r.entryNo,
      csvValue: (r) => `${r.entryNo} (${r.createdAt})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.entryNo}</p>
          <p className="text-[11px] text-[#64748B]">{r.createdAt}</p>
        </div>
      ),
    },
    {
      key: "product",
      header: t("Produk & Variasi", "Product & Variation"),
      sortValue: (r) => r.productName,
      csvValue: (r) => (r.variantName ? `${r.productName} (${r.variantName})` : r.productName),
      render: (r) => (
        <div className="max-w-[320px]">
          <p className="line-clamp-2 text-[12.5px] font-semibold text-[#0F172A]" title={r.productName}>
            {r.productName || "—"}
          </p>
          {r.variantName && <p className="text-[11px] text-[#64748B]">{r.variantName}</p>}
        </div>
      ),
    },
    {
      key: "sku",
      header: t("SKU & Gudang", "SKU & Warehouse"),
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11px] text-[#64748B]">{r.warehouse}</p>
        </div>
      ),
    },
    {
      key: "movementType",
      header: t("Jenis Mutasi", "Movement Type"),
      sortValue: (r) => r.movementType,
      csvValue: (r) => r.movementType,
      render: (r) => <EnterpriseStatusBadge status="ACTIVE" label={r.movementType} />,
    },
    {
      key: "onHandDelta",
      header: t("Δ Fisik", "On-Hand Δ"),
      align: "right",
      sortValue: (r) => r.onHandDelta,
      csvValue: (r) => r.onHandDelta,
      render: (r) => (
        <span
          className={cn(
            "font-bold",
            r.onHandDelta > 0 ? "text-[#059669]" : r.onHandDelta < 0 ? "text-[#DC2626]" : "text-[#64748B]",
          )}
        >
          {r.onHandDelta > 0 ? `+${formatNumber(r.onHandDelta)}` : formatNumber(r.onHandDelta)}
        </span>
      ),
    },
    {
      key: "reservedDelta",
      header: t("Δ Dipesan", "Reserved Δ"),
      align: "right",
      sortValue: (r) => r.reservedDelta,
      csvValue: (r) => r.reservedDelta,
      render: (r) => (
        <span className="font-semibold text-[#007AFF]">
          {r.reservedDelta > 0 ? `+${r.reservedDelta}` : r.reservedDelta}
        </span>
      ),
    },
    {
      key: "onHandAfter",
      header: t("Saldo Akhir", "Balance After"),
      align: "right",
      sortValue: (r) => r.onHandAfter,
      csvValue: (r) => r.onHandAfter,
      render: (r) => <span className="font-extrabold text-[#0F172A]">{formatNumber(r.onHandAfter)}</span>,
    },
    {
      key: "reference",
      header: t("Referensi & Pelaku", "Reference & Actor"),
      csvValue: (r) => `${r.reference} (${r.actor})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-[#0F172A]">{r.reference}</p>
          <p className="text-[11px] text-[#64748B]">{r.actor}</p>
        </div>
      ),
    },
  ];

  // Phone layout of one ledger entry: what moved, by how much, and the balance after.
  function mobileCard(r: LedgerMovementRow) {
    const delta = r.onHandDelta;
    return (
      <div className="space-y-2">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <p className="line-clamp-2 text-[13.5px] leading-snug font-semibold text-[#0F172A]">{r.productName || r.sku}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-semibold text-[#334155]">{r.sku}</span>
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse}</span>
              {r.variantName && <span className="truncate text-[#64748B]">{r.variantName}</span>}
            </div>
          </div>
          <div className="shrink-0 text-right">
            <p
              className={cn(
                "text-[18px] leading-tight font-extrabold tabular-nums",
                delta > 0 ? "text-[#059669]" : delta < 0 ? "text-[#DC2626]" : "text-[#64748B]",
              )}
            >
              {delta > 0 ? `+${formatNumber(delta)}` : formatNumber(delta)}
            </p>
            <p className="text-[10.5px] text-[#64748B]">
              {t("saldo {n}", "balance {n}", { n: formatNumber(r.onHandAfter) })}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
          <span className="rounded-full bg-[#F1F5F9] px-2 py-0.5 font-semibold text-[#334155]">
            {r.movementType.replaceAll("_", " ")}
          </span>
          {r.reservedDelta !== 0 && (
            <span className="rounded-full bg-[#EFF6FF] px-2 py-0.5 font-semibold text-[#007AFF]">
              {t("dipesan {n}", "reserved {n}", { n: r.reservedDelta > 0 ? `+${r.reservedDelta}` : r.reservedDelta })}
            </span>
          )}
        </div>
        <div className="flex items-center justify-between gap-2 border-t border-[#F1F5F9] pt-1.5 text-[10.5px] text-[#94A3B8]">
          <span className="min-w-0 truncate font-mono">{r.reference}</span>
          <span className="shrink-0">{r.createdAt}</span>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.ledgerCategory")}
        title={tr("inventory.ledgerTitle")}
        description={tr("inventory.ledgerDesc")}
      />

      {skuFilter && (
        <div className="flex flex-wrap items-center gap-2 rounded-xl border border-[#CCE4FF] bg-[#F5FAFF] px-3.5 py-2.5 text-[12.5px] text-[#0F172A]">
          <span>{t("Riwayat untuk SKU", "History for SKU")}</span>
          <span className="rounded-md bg-white px-2 py-0.5 font-mono font-bold ring-1 ring-[#CCE4FF]">{skuFilter}</span>
          <button
            type="button"
            onClick={clearSkuFilter}
            className="ml-auto inline-flex items-center gap-1 rounded-lg px-2 py-1 font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
          >
            <X className="h-3.5 w-3.5" />
            {t("Tampilkan semua SKU", "Show all SKUs")}
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.ledgerKpiIntegrity")}
          value="Append-Only"
          subtext={t("Tidak bisa diubah atau dihapus", "Cannot be changed or deleted")}
          icon={<Lock className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={tr("inventory.ledgerKpiEntries")}
          value={formatNumber(rows.length)}
          subtext={t("{n} entri terbaru", "Latest {n} entries", { n: 100 })}
          icon={<History className="h-4 w-4" />}
        />
        <EnterpriseKpiCard label={tr("inventory.ledgerKpiInbound")} value={`+${formatNumber(inboundTotal)}`} tone="emerald" />
        <EnterpriseKpiCard label={tr("inventory.ledgerKpiOutbound")} value={formatNumber(outboundTotal)} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        isLoading={ledgerQuery.isLoading}
        searchMatcher={(r, q) =>
          r.sku.toLowerCase().includes(q) ||
          r.productName.toLowerCase().includes(q) ||
          r.variantName.toLowerCase().includes(q) ||
          r.reference.toLowerCase().includes(q) ||
          r.entryNo.toLowerCase().includes(q)
        }
        exportFilename="PROVIO-immutable-ledger.csv"
        onRowClick={(r) => setSelected(r)}
        mobileCard={mobileCard}
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.entryNo ?? ""}
        subtitle={
          selected
            ? [selected.productName, selected.variantName, selected.sku, selected.warehouse].filter(Boolean).join(" · ")
            : ""
        }
        badge={<EnterpriseStatusBadge status="APPROVED" label={t("Catatan permanen", "Immutable record")} />}
      >
        {selected && (
          <div className="space-y-3 rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-4 text-[13px]">
            <div className="flex justify-between gap-3">
              <span className="shrink-0 text-[#64748B]">{t("Jenis mutasi", "Movement type")}</span>
              <span className="text-right font-bold break-all">{selected.movementType}</span>
            </div>
            <div className="flex justify-between gap-3">
              <span className="shrink-0 text-[#64748B]">{t("Δ fisik / saldo akhir", "On-hand Δ / balance")}</span>
              <span className="text-right font-bold tabular-nums">
                {selected.onHandDelta > 0 ? `+${formatNumber(selected.onHandDelta)}` : formatNumber(selected.onHandDelta)} /{" "}
                {formatNumber(selected.onHandAfter)}
              </span>
            </div>
            <div className="flex justify-between gap-3">
              <span className="shrink-0 text-[#64748B]">{t("Dokumen referensi", "Reference document")}</span>
              <span className="text-right font-mono font-semibold break-all">{selected.reference}</span>
            </div>
            <div className="flex justify-between gap-3">
              <span className="shrink-0 text-[#64748B]">{t("Pelaku", "Actor")}</span>
              <span className="text-right font-semibold break-all">{selected.actor}</span>
            </div>
            <div className="flex justify-between gap-3">
              <span className="shrink-0 text-[#64748B]">{t("Waktu", "Time")}</span>
              <span className="text-right font-semibold">{selected.createdAt}</span>
            </div>
            <div className="border-t border-[#E2E8F0] pt-2">
              <p className="text-[#64748B]">{t("Alasan audit:", "Audit reason:")}</p>
              <p className="mt-1 font-medium text-[#0F172A]">{selected.reason}</p>
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
