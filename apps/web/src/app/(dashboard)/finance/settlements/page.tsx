"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Clock, Receipt, Search, Wallet } from "lucide-react";
import { useMemo, useState } from "react";
import {
  dateRangeBounds,
  DateRangeSelect,
} from "@/components/enterprise/date-range-filter";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { formatNumber } from "@/lib/utils/format";
import { useResponsiveDateRange } from "@/features/dashboard/use-responsive-date-range";

type SettlementRow = {
  order_id: string;
  external_order_sn: string;
  order_date: string;
  seller_store_id: string;
  store_code: string;
  store_name: string;
  channel: string;
  shop_name: string;
  order_status: string;
  verification_status: string;
  buyer_paid_amount: number;
  commission_fee: number;
  service_fee: number;
  transaction_fee: number;
  shipping_fee: number;
  shipping_rebate: number;
  seller_discount: number;
  refund_amount: number;
  total_deductions: number;
  escrow_amount: number | null;
  expected_net_payout: number;
};

type SettlementPage = {
  items: SettlementRow[];
  total: number;
  available_months?: string[];
  confirmed_count: number;
  estimated_count: number;
  total_buyer_paid: number;
  total_marketplace_fees: number;
  total_confirmed_escrow: number;
  total_estimated_receivable: number;
};

export default function FinanceSettlementsPage() {
  const me = useSession();
  const { activeStore, selectedStoreScope } = useSellerStores();
  const [dateRange, setDateRange] = useResponsiveDateRange("LAST_30_DAYS");
  const [statusFilter, setStatusFilter] = useState<"ALL" | "CONFIRMED" | "ESTIMATED">("ALL");
  const [search, setSearch] = useState("");
  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);

  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const query = useQuery({
    queryKey: ["provio-finance-settlements", me.user_id, selectedStoreScope, bounds.from, bounds.to, statusFilter, search],
    queryFn: () =>
      api<SettlementPage>("/finance/settlements", {
        query: {
          from: bounds.from,
          to: bounds.to,
          status: statusFilter,
          q: search.trim() || undefined,
          limit: 200,
          store_id: storeParam,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const data = query.data;

  const columns: TableColumn<SettlementRow>[] = [
    {
      key: "orderSn",
      header: "No. Pesanan & Tanggal",
      sortValue: (r) => r.order_date,
      csvValue: (r) => `${r.external_order_sn} (${r.order_date})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.external_order_sn}</p>
          <p className="text-[11px] text-[#64748B]">{r.order_date} WIB</p>
        </div>
      ),
    },
    {
      key: "store",
      header: "Store & Kanal",
      sortValue: (r) => r.store_code,
      csvValue: (r) => `${r.store_code} | ${r.channel} (${r.shop_name})`,
      render: (r) => (
        <div className="space-y-0.5">
          <div className="inline-flex items-center gap-1.5 font-semibold text-[#0F172A]">
            <ChannelBadge channel={r.channel} className="h-5 w-5 rounded" />
            <span>{r.shop_name}</span>
          </div>
          <p className="text-[11px] text-[#64748B]">
            {r.store_code} · {r.store_name}
          </p>
        </div>
      ),
    },
    {
      key: "buyerPaid",
      header: "Dibayar Pembeli",
      align: "right",
      sortValue: (r) => r.buyer_paid_amount,
      csvValue: (r) => r.buyer_paid_amount,
      render: (r) => <span className="font-mono font-semibold text-[#0F172A]">{formatIDR(r.buyer_paid_amount)}</span>,
    },
    {
      key: "fees",
      header: "Administrasi & Layanan",
      align: "right",
      sortValue: (r) => r.total_deductions,
      csvValue: (r) => r.total_deductions,
      render: (r) => (
        <div className="text-right">
          <p className="font-mono font-semibold text-[#DC2626]">-{formatIDR(r.total_deductions)}</p>
          <p className="text-[10.5px] text-[#64748B]">
            Administrasi {formatIDR(r.commission_fee)} · Layanan & transaksi {formatIDR(r.service_fee + r.transaction_fee)}
          </p>
        </div>
      ),
    },
    {
      key: "payout",
      header: "Dana Cair (Escrow)",
      align: "right",
      sortValue: (r) => r.escrow_amount ?? r.expected_net_payout,
      csvValue: (r) => r.escrow_amount ?? r.expected_net_payout,
      render: (r) => (
        <div className="text-right">
          <p className="font-mono font-extrabold text-[#059669]">
            {formatIDR(r.escrow_amount ?? r.expected_net_payout)}
          </p>
          <p className="text-[10.5px] text-[#64748B]">
            {r.verification_status === "CONFIRMED" ? "Escrow terkonfirmasi" : "Estimasi bersih"}
          </p>
        </div>
      ),
    },
    {
      key: "status",
      header: "Status Settlement",
      align: "center",
      sortValue: (r) => r.verification_status,
      csvValue: (r) => `${r.verification_status} (${r.order_status})`,
      render: (r) => (
        <div className="flex flex-col items-center gap-1">
          <EnterpriseStatusBadge status={r.verification_status} />
          <span className="text-[10px] font-semibold text-[#64748B]">{r.order_status}</span>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PROViO FINANCE · ESCROW & SETTLEMENT RECONCILIATION"
        title="Escrow & Marketplace Settlements"
        description="Rekonsiliasi pencairan dana pesanan marketplace (Shopee / Loopa), rincian potongan komisi, biaya layanan, ongkir, serta piutang settlement yang masih berjalan."
        actions={<DateRangeSelect value={dateRange} onChange={setDateRange} months={data?.available_months ?? []} />}
      />

      {query.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
          Gagal memuat data settlement: {errorMessage(query.error)}
        </div>
      )}

      <section className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <EnterpriseKpiCard
          label="Total Dibayar Pembeli"
          value={formatIDRCompact(data?.total_buyer_paid ?? 0)}
          subtext={`${formatNumber(data?.total ?? 0)} pesanan aktif`}
          icon={<Wallet className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Potongan Platform"
          value={formatIDRCompact(data?.total_marketplace_fees ?? 0)}
          subtext="Komisi + layanan + transaksi + ongkir"
          icon={<Receipt className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Escrow Terkonfirmasi Cair"
          value={formatIDRCompact(data?.total_confirmed_escrow ?? 0)}
          subtext={`${formatNumber(data?.confirmed_count ?? 0)} pesanan CONFIRMED`}
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Estimasi Piutang Cair"
          value={formatIDRCompact(data?.total_estimated_receivable ?? 0)}
          subtext={`${formatNumber(data?.estimated_count ?? 0)} pesanan ESTIMATED`}
          icon={<Clock className="h-4 w-4" />}
          tone="amber"
        />
      </section>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
        <div className="flex flex-wrap items-center gap-1.5">
          {(["ALL", "CONFIRMED", "ESTIMATED"] as const).map((st) => (
            <button
              key={st}
              type="button"
              onClick={() => setStatusFilter(st)}
              className={`rounded-xl px-3 py-1.5 text-[12px] font-semibold transition ${
                statusFilter === st
                  ? "bg-[#059669] text-white"
                  : "bg-[#F1F5F9] text-[#475569] hover:bg-[#E2E8F0]"
              }`}
            >
              {st === "ALL" ? "Semua Settlement" : st === "CONFIRMED" ? "Confirmed Escrow" : "Estimated / Proses"}
            </button>
          ))}
        </div>
        <div className="relative min-w-[240px]">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Cari nomor pesanan (Order SN)…"
            className="h-9 w-full rounded-xl border border-[#DCE3EE] pr-3 pl-8 text-[12.5px] focus:border-[#059669] focus:outline-none"
          />
        </div>
      </div>

      <EnterpriseDataTable
        data={data?.items ?? []}
        columns={columns}
        getRowId={(r) => r.order_id}
        exportFilename="provio-finance-settlements"
        isLoading={query.isLoading}
        emptyTitle="Belum ada transaksi settlement pada periode dan cakupan Store ini."
      />
    </div>
  );
}
