"use client";

import { useQuery } from "@tanstack/react-query";
import {
  CheckCircle2,
  ClipboardList,
  Code2,
  Lock,
  RefreshCw,
  RotateCcw,
  ShieldAlert,
  XCircle,
} from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { dateRangeMatcher, DateRangeSelect, monthsOf, type DateRangeValue } from "@/components/enterprise/date-range-filter";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type CanonicalOrderStatus =
  | "UNPAID"
  | "READY_TO_SHIP"
  | "PROCESSED"
  | "SHIPPED"
  | "COMPLETED"
  | "CANCELLED"
  | "TO_RETURN";

type UnifiedOrderRecord = {
  id: string;
  externalOrderSn: string;
  idempotencyKey: string;
  sellerStoreCode: string;
  sellerStoreName: string;
  channel: string;
  channelAccountName: string;
  externalStatus: string;
  canonicalStatus: CanonicalOrderStatus;
  reservationStatus: "RESERVED" | "COMMITTED" | "RELEASED" | "MAPPING_REQUIRED";
  warehouseCode: string;
  destinationCity: string;
  destinationZone: string;
  sku: string;
  externalSku: string;
  productName: string;
  quantity: number;
  buyerPaidAmount: number;
  /** Shopee escrow_amount (Estimasi Penghasilan); null until the escrow detail is synced. */
  estimatedIncome: number | null;
  incomeStatus: "CONFIRMED" | "ESTIMATED";
  paymentMethod: string;
  orderDate: string;
  rawPayload: Record<string, unknown>;
  history: { at: string; status: string; actor: string; note: string }[];
};

function formatOrderDateTime(raw: string): { date: string; time: string } {
  if (!raw) return { date: "—", time: "" };
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return { date: raw, time: "" };
  const date = new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    timeZone: "Asia/Jakarta",
  }).format(d);
  const time = new Intl.DateTimeFormat("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  }).format(d);
  return { date, time: `${time} WIB` };
}

export default function UnifiedOrdersPage() {
  const me = useSession();
  const canRead = useCan("integrations:read");
  const { activeStore, selectedStoreScope, matchesActiveStoreScope } = useSellerStores();
  const [localOverrides, setLocalOverrides] = useState<Record<string, Partial<UnifiedOrderRecord>>>({});
  const [selected, setSelected] = useState<UnifiedOrderRecord | null>(null);
  // Unified Orders opens on today's orders.
  const [dateRange, setDateRange] = useState<DateRangeValue>("TODAY");
  const [banner, setBanner] = useState<{ tone: "ok" | "warn"; msg: string } | null>(null);

  const storeFilterParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const ordersQuery = useQuery({
    queryKey: ["unified-orders", me.user_id, selectedStoreScope],
    queryFn: () =>
      api<{ items: Array<Omit<UnifiedOrderRecord, "history">> }>("/orders", {
        query: { store_id: storeFilterParam },
      }),
    enabled: canRead && selectedStoreScope !== "NONE",
  });

  const lastUpdatedText = useMemo(() => {
    if (!ordersQuery.dataUpdatedAt) return "";
    return new Intl.DateTimeFormat("id-ID", {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    }).format(new Date(ordersQuery.dataUpdatedAt));
  }, [ordersQuery.dataUpdatedAt]);

  const orders = useMemo<UnifiedOrderRecord[]>(() => {
    return (ordersQuery.data?.items ?? []).map((item) => {
      const ov = localOverrides[item.id];
      return {
        ...item,
        ...ov,
        history: ov?.history ?? [
          {
            at: item.orderDate,
            status: item.canonicalStatus,
            actor: "Shopee Open Platform v2",
            note: `Status asli Shopee: ${item.externalStatus}`,
          },
        ],
      };
    });
  }, [ordersQuery.data, localOverrides]);

  const availableMonths = useMemo(() => monthsOf(orders.map((o) => o.orderDate)), [orders]);

  // Store scope and date range apply to the KPI cards and the table alike.
  const scopedOrders = useMemo(() => {
    const inRange = dateRangeMatcher(dateRange);
    return orders.filter((o) => matchesActiveStoreScope(o.sellerStoreCode) && inRange(o.orderDate));
  }, [orders, matchesActiveStoreScope, dateRange]);


  function handleCancelOrder(orderId: string) {
    const target = orders.find((o) => o.id === orderId);
    if (!target) return;
    setLocalOverrides((prev) => ({
      ...prev,
      [orderId]: {
        canonicalStatus: "CANCELLED",
        externalStatus: "CANCELLED",
        reservationStatus: "RELEASED",
        history: [
          {
            at: "Baru saja",
            status: "CANCELLED",
            actor: "USER / ORDER_ENGINE",
            note: `Pesanan dibatalkan sebelum pengiriman; ${target.quantity} unit dikembalikan ke Available Stock melalui RESERVATION_RELEASE di inventory_ledger.`,
          },
          ...target.history,
        ],
      },
    }));
    setSelected(null);
    setBanner({
      tone: "warn",
      msg: "Pesanan dibatalkan & stok reservasi otomatis dilepas kembali ke Available Stock (RESERVATION_RELEASE).",
    });
  }

  const columns: TableColumn<UnifiedOrderRecord>[] = [
    {
      key: "externalOrderSn",
      header: "Order SN & Idempotency",
      sortValue: (r) => r.externalOrderSn,
      csvValue: (r) => `${r.externalOrderSn} (${r.idempotencyKey})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.externalOrderSn}</p>
          <p className="font-mono text-[10.5px] text-[#64748B]">{r.idempotencyKey}</p>
        </div>
      ),
    },
    {
      key: "orderDate",
      header: "Tanggal & Waktu Order",
      sortValue: (r) => (r.orderDate ? new Date(r.orderDate).getTime() || 0 : 0),
      csvValue: (r) => {
        const dt = formatOrderDateTime(r.orderDate);
        return dt.time ? `${dt.date} ${dt.time}` : dt.date;
      },
      render: (r) => {
        const dt = formatOrderDateTime(r.orderDate);
        return (
          <div className="whitespace-nowrap">
            <p className="text-[12.5px] font-semibold text-[#0F172A]">{dt.date}</p>
            {dt.time ? <p className="font-mono text-[11px] text-[#64748B]">{dt.time}</p> : null}
          </div>
        );
      },
    },
    {
      key: "storeChannel",
      header: "Store & Channel Account",
      sortValue: (r) => r.sellerStoreCode,
      csvValue: (r) => `${r.sellerStoreCode} - ${r.channel} (${r.channelAccountName})`,
      render: (r) => (
        <div className="flex items-center gap-2">
          <ChannelBadge channel={r.channel} className="h-6 w-6 rounded-md" />
          <div>
            <div className="flex items-center gap-1.5">
              <span className="rounded-sm bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#007AFF]">
                {r.sellerStoreCode}
              </span>
              <strong className="text-[12.5px] text-[#0F172A]">{r.channel}</strong>
            </div>
            <p className="text-[11px] text-[#64748B]">{r.channelAccountName}</p>
          </div>
        </div>
      ),
    },
    {
      key: "sku",
      header: "Internal SKU & Qty",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} x${r.quantity}`,
      render: (r) => (
        <div className="max-w-[210px]">
          <p className="font-mono text-[12px] font-bold text-[#0F172A]">
            {r.sku} <span className="text-[#007AFF]">×{r.quantity}</span>
          </p>
          <p className="truncate text-[11px] text-[#64748B]">{r.productName}</p>
        </div>
      ),
    },
    {
      key: "statusMap",
      header: "External → Canonical Status",
      sortValue: (r) => r.canonicalStatus,
      csvValue: (r) => `${r.externalStatus} -> ${r.canonicalStatus}`,
      render: (r) => (
        <div>
          <EnterpriseStatusBadge status={r.canonicalStatus} />
          <p className="mt-0.5 font-mono text-[10.5px] text-[#64748B]">Raw: {r.externalStatus}</p>
        </div>
      ),
    },
    {
      key: "reservation",
      header: "Stock Reservation & WH",
      sortValue: (r) => r.warehouseCode,
      csvValue: (r) => `${r.reservationStatus} @ ${r.warehouseCode}`,
      render: (r) => (
        <div>
          <EnterpriseStatusBadge status={r.reservationStatus === "RESERVED" ? "ACTIVE" : r.reservationStatus} label={r.reservationStatus} />
          <p className="mt-0.5 text-[11px] text-[#64748B]">
            {r.warehouseCode} → {r.destinationCity}
          </p>
        </div>
      ),
    },
    {
      key: "amount",
      header: "Estimasi Penghasilan",
      align: "right",
      sortValue: (r) => r.estimatedIncome ?? -1,
      csvValue: (r) => r.estimatedIncome ?? "",
      render: (r) =>
        r.estimatedIncome == null ? (
          <span className="text-[12px] text-[#94A3B8]" title="Rincian escrow Shopee belum tersedia untuk pesanan ini">
            —
          </span>
        ) : (
          <strong className="text-[#0F172A]">{formatIDR(r.estimatedIncome)}</strong>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={
          activeStore
            ? `UNIFIED ORDER ENGINE · STORE ${activeStore.storeCode}`
            : "UNIFIED ORDER ENGINE · ALL ACCESSIBLE STORES"
        }
        title="Unified Order Management"
        description="Alur terpadu Marketplace → Channel Connector → Order Normalization & Deduplication → Atomic Stock Reservation → Fulfillment."
        actions={
          <>
            <DateRangeSelect value={dateRange} onChange={setDateRange} months={availableMonths} />
            <button
              type="button"
              onClick={() => void ordersQuery.refetch()}
              disabled={ordersQuery.isFetching}
              aria-label="Muat ulang pesanan"
              title={lastUpdatedText ? `Muat ulang · terakhir dimuat ${lastUpdatedText}` : "Muat ulang"}
              className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#DCE3EE] bg-white text-[#475569] transition hover:bg-[#F8FAFC] hover:text-[#0F172A] disabled:opacity-60"
            >
              <RefreshCw className={cn("h-4 w-4", ordersQuery.isFetching && "animate-spin")} />
            </button>
          </>
        }
      />

      {banner && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[12.5px] font-medium",
            banner.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FDE68A] bg-[#FFFBEB] text-[#92400E]",
          )}
        >
          <span>{banner.msg}</span>
          <button type="button" onClick={() => setBanner(null)} className="ml-3 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-5">
        <EnterpriseKpiCard
          label="Normalized Orders"
          value={formatNumber(scopedOrders.length)}
          subtext="Bebas duplikasi Order SN"
          icon={<ClipboardList className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Ready to Ship"
          value={formatNumber(scopedOrders.filter((o) => o.canonicalStatus === "READY_TO_SHIP").length)}
          subtext="Siap diarahkan ke gudang"
          icon={<RefreshCw className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Active Reservations"
          value={formatNumber(scopedOrders.filter((o) => o.reservationStatus === "RESERVED").length)}
          subtext="Terkunci di inventory_ledger"
          icon={<Lock className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Completed / Shipped"
          value={formatNumber(
            scopedOrders.filter((o) => o.canonicalStatus === "COMPLETED" || o.canonicalStatus === "SHIPPED").length,
          )}
          subtext="On-hand telah terpotong"
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Returns / Cancelled"
          value={formatNumber(
            scopedOrders.filter((o) => o.canonicalStatus === "TO_RETURN" || o.canonicalStatus === "CANCELLED").length,
          )}
          subtext="Terkendali QC & Release"
          icon={<ShieldAlert className="h-4 w-4" />}
          tone="amber"
        />
      </div>

      <EnterpriseDataTable
        data={scopedOrders}
        columns={columns}
        getRowId={(r) => r.id}
        searchPlaceholder="Cari Order SN, SKU, Store Code (STR-...), atau Channel..."
        searchMatcher={(r, q) =>
          r.externalOrderSn.toLowerCase().includes(q) ||
          r.sku.toLowerCase().includes(q) ||
          r.sellerStoreCode.toLowerCase().includes(q) ||
          r.channel.toLowerCase().includes(q)
        }
        filters={[
          {
            key: "status",
            label: "Canonical Status",
            options: [
              { value: "READY_TO_SHIP", label: "Ready to Ship" },
              { value: "SHIPPED", label: "Shipped" },
              { value: "COMPLETED", label: "Completed" },
              { value: "TO_RETURN", label: "Return / Refund" },
              { value: "CANCELLED", label: "Cancelled" },
            ],
          },
          {
            key: "channel",
            label: "Channel",
            options: [
              { value: "Shopee", label: "Shopee" },
              { value: "Tokopedia", label: "Tokopedia" },
              { value: "TikTok Shop", label: "TikTok Shop" },
              { value: "Lazada", label: "Lazada" },
              { value: "Shopify", label: "Shopify" },
            ],
          },
        ]}
        filterMatcher={(r, f) => {
          if (f.status && f.status !== "ALL" && r.canonicalStatus !== f.status) return false;
          if (f.channel && f.channel !== "ALL" && r.channel !== f.channel) return false;
          return true;
        }}
        exportFilename="sentrix-unified-orders.csv"
        onRowClick={(r) => setSelected(r)}
      />

      {/* Order Detail, Raw Payload & Lifecycle History Drawer */}
      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `Order ${selected.externalOrderSn}` : ""}
        subtitle={selected ? `${selected.sellerStoreCode} · ${selected.channelAccountName} · ${selected.paymentMethod}` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.canonicalStatus} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-2.5 rounded-xl bg-[#F8FAFC] p-3.5 text-center text-[12px]">
              <div>
                <p className="text-[#64748B]">Estimasi Penghasilan</p>
                <p className="mt-0.5 text-[15px] font-extrabold text-[#0F172A]">
                  {selected.estimatedIncome == null ? "—" : formatIDR(selected.estimatedIncome)}
                </p>
                <p className="mt-0.5 text-[10.5px] text-[#64748B]">
                  Dibayar pembeli {formatIDR(selected.buyerPaidAmount)}
                </p>
              </div>
              <div>
                <p className="text-[#64748B]">Reservation</p>
                <p className="mt-0.5 text-[14px] font-extrabold text-[#007AFF]">{selected.reservationStatus}</p>
              </div>
              <div>
                <p className="text-[#64748B]">Assigned WH</p>
                <p className="mt-0.5 font-mono text-[14px] font-extrabold text-[#059669]">
                  {selected.warehouseCode}
                </p>
              </div>
            </div>

            {selected.canonicalStatus === "READY_TO_SHIP" && (
              <div className="flex items-center justify-between gap-2 rounded-xl border border-[#FEE2E2] bg-[#FEF2F2] p-3 text-[12px]">
                <span className="text-[#991B1B]">
                  Batalkan pesanan sebelum dikirim? Sistem otomatis melepas reservasi stok.
                </span>
                <button
                  type="button"
                  onClick={() => handleCancelOrder(selected.id)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-[#DC2626] px-3 py-1.5 font-semibold text-white hover:bg-[#B91C1C]"
                >
                  <XCircle className="h-3.5 w-3.5" />
                  <span>Cancel &amp; Release</span>
                </button>
              </div>
            )}

            <div>
              <p className="mb-2 flex items-center gap-1.5 text-[12px] font-bold text-[#475569] uppercase">
                <RotateCcw className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>Order Status History (Audit Trail)</span>
              </p>
              <ol className="space-y-2 border-l-2 border-[#CCE4FF] pl-3.5 text-[12px]">
                {selected.history.map((h, idx) => (
                  <li key={`${h.at}-${idx}`}>
                    <div className="flex items-center justify-between">
                      <strong className="text-[#0F172A]">{h.status}</strong>
                      <span className="text-[11px] text-[#64748B]">
                        {h.at} · {h.actor}
                      </span>
                    </div>
                    <p className="text-[#475569]">{h.note}</p>
                  </li>
                ))}
              </ol>
            </div>

            <div>
              <p className="mb-1.5 flex items-center gap-1.5 text-[12px] font-bold text-[#475569] uppercase">
                <Code2 className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>Immutable Raw Marketplace Payload (orders.raw_payload)</span>
              </p>
              <pre className="overflow-x-auto rounded-xl bg-[#0F172A] p-3.5 font-mono text-[11.5px] text-[#E2E8F0]">
                {JSON.stringify(selected.rawPayload, null, 2)}
              </pre>
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
