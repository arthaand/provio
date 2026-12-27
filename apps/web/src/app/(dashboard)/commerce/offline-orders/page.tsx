"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Calculator,
  CheckCircle2,
  Clock,
  Download,
  FileSpreadsheet,
  Plus,
  Search,
  Store,
  TrendingUp,
  Upload,
  Wallet,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import {
  dateRangeBounds,
  DateRangeSelect,
  type DateRangeValue,
} from "@/components/enterprise/date-range-filter";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseKpiCard,
  EnterprisePageHeader,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type OfflineOrderItemView = {
  id: string;
  variant_id: string;
  sku: string;
  product_name: string;
  variation_name: string;
  quantity: number;
  original_price: number;
  deal_price: number;
  seller_discount: number;
  cost_price: number;
  line_net: number;
};

type OfflineOrderView = {
  id: string;
  invoice_no: string;
  order_date: string;
  seller_store_id: string;
  store_code: string;
  store_name: string;
  warehouse_code: string;
  sub_channel: string;
  customer_name: string;
  customer_phone: string;
  city: string;
  payment_method: string;
  payment_status: "PAID" | "TEMPO" | "VOID" | string;
  order_status: string;
  due_date: string;
  reference_no: string;
  notes: string;
  deduct_stock: boolean;
  total_units: number;
  gross_amount: number;
  seller_discount: number;
  buyer_shipping_fee: number;
  seller_shipping_cost: number;
  payment_fee: number;
  buyer_paid_amount: number;
  net_received: number;
  cogs: number;
  gross_profit: number;
  items: OfflineOrderItemView[];
};

type OfflineOrdersPage = {
  items: OfflineOrderView[];
  available_months: string[];
  total_orders: number;
  total_units: number;
  net_sales: number;
  confirmed_cash: number;
  pending_receivable: number;
  payment_fees: number;
  total_cogs: number;
  gross_profit: number;
};

type PosCatalogResponse = {
  stores: { id: string; store_code: string; store_name: string; default_warehouse_id: string }[];
  warehouses: { id: string; code: string; name: string }[];
  items: {
    variant_id: string;
    sku: string;
    product_name: string;
    variant_name: string;
    selling_price: number;
    cost_price: number;
    available_qty: number;
  }[];
};

type ParsedImportRow = {
  invoice_no: string;
  order_date: string;
  store_code: string;
  warehouse_code: string;
  sub_channel: string;
  customer_name: string;
  customer_phone: string;
  city: string;
  sku: string;
  product_name: string;
  quantity: number;
  unit_price: number;
  discount: number;
  payment_method: string;
  payment_status: string;
  payment_fee: number;
  notes: string;
};

const SUB_LABEL: Record<string, string> = {
  WALK_IN: "Toko Fisik (POS)",
  WHATSAPP: "WhatsApp / Chat",
  B2B: "B2B / Grosir",
  EVENT: "Event / Bazaar",
};

export default function OfflineOrdersManagementPage() {
  const { tr } = useLocale();
  const me = useSession();
  const qc = useQueryClient();
  const { activeStore, selectedStoreScope, visibleStores, canViewAllStores } = useSellerStores();

  const [tab, setTab] = useState<"list" | "import">("list");
  const [dateRange, setDateRange] = useState<DateRangeValue>("LAST_30_DAYS");
  const [subChannel, setSubChannel] = useState("ALL");
  const [payStatus, setPayStatus] = useState("ALL");
  const [search, setSearch] = useState("");
  const [selectedOrder, setSelectedOrder] = useState<OfflineOrderView | null>(null);
  const [voidTarget, setVoidTarget] = useState<OfflineOrderView | null>(null);
  const [createOpen, setCreateOpen] = useState(false);

  // Manual Order Form state
  const [formStoreId, setFormStoreId] = useState("");
  const [formWarehouseId, setFormWarehouseId] = useState("");
  const [formDate, setFormDate] = useState(() => new Date().toISOString().slice(0, 10));
  const [formInvoice, setFormInvoice] = useState("");
  const [formSubChannel, setFormSubChannel] = useState("WHATSAPP");
  const [formCustomer, setFormCustomer] = useState("");
  const [formPhone, setFormPhone] = useState("");
  const [formCity, setFormCity] = useState("");
  const [formPayMethod, setFormPayMethod] = useState("TRANSFER");
  const [formDueDate, setFormDueDate] = useState("");
  const [formBuyerShip, setFormBuyerShip] = useState(0);
  const [formSellerShip, setFormSellerShip] = useState(0);
  const [formPayFee, setFormPayFee] = useState(0);
  const [formDeductStock, setFormDeductStock] = useState(true);
  const [formNotes, setFormNotes] = useState("");
  const [formSkuSearch, setFormSkuSearch] = useState("");
  const [formLines, setFormLines] = useState<
    { variant_id: string; sku: string; product_name: string; quantity: number; unit_price: number; line_discount: number }[]
  >([]);

  // CSV / Excel Import state
  const [importRows, setImportRows] = useState<ParsedImportRow[]>([]);
  const [importFilename, setImportFilename] = useState("");
  const [importDeductStock, setImportDeductStock] = useState(true);
  const [importResult, setImportResult] = useState<{
    imported_orders: number;
    imported_items: number;
    skipped_orders: number;
    errors: string[];
  } | null>(null);
  const [parseErr, setParseErr] = useState<string | null>(null);

  const bounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const storeParam =
    selectedStoreScope === "NONE"
      ? "00000000-0000-0000-0000-000000000000"
      : selectedStoreScope !== "ALL"
        ? activeStore?.id || selectedStoreScope
        : undefined;

  const ordersQuery = useQuery({
    queryKey: [
      "provio-commerce-offline-orders",
      me.user_id,
      selectedStoreScope,
      bounds.from,
      bounds.to,
      subChannel,
      payStatus,
      search,
    ],
    queryFn: () =>
      api<OfflineOrdersPage>("/commerce/offline-orders", {
        query: {
          from: bounds.from,
          to: bounds.to,
          store_id: storeParam,
          sub_channel: subChannel !== "ALL" ? subChannel : undefined,
          payment_status: payStatus !== "ALL" ? payStatus : undefined,
          q: search.trim() || undefined,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const catalogQuery = useQuery({
    queryKey: ["provio-commerce-pos-catalog", me.user_id, selectedStoreScope, formWarehouseId, formSkuSearch],
    queryFn: () =>
      api<PosCatalogResponse>("/commerce/pos/catalog", {
        query: {
          warehouse_id: formWarehouseId || undefined,
          q: formSkuSearch.trim() || undefined,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const stores = catalogQuery.data?.stores ?? [];
  const warehouses = catalogQuery.data?.warehouses ?? [];

  useEffect(() => {
    if (activeStore?.id) setFormStoreId(activeStore.id);
    else if (!formStoreId && stores.length > 0) setFormStoreId(stores[0].id);
  }, [activeStore, stores, formStoreId]);

  useEffect(() => {
    if (!formWarehouseId && warehouses.length > 0) {
      const st = stores.find((s) => s.id === formStoreId);
      setFormWarehouseId(st?.default_warehouse_id || warehouses[0].id);
    }
  }, [warehouses, stores, formStoreId, formWarehouseId]);

  function refreshAll() {
    qc.invalidateQueries({ queryKey: ["provio-commerce-offline-orders"] });
    qc.invalidateQueries({ queryKey: ["provio-commerce-overview"] });
    qc.invalidateQueries({ queryKey: ["provio-commerce-pos-catalog"] });
    qc.invalidateQueries({ queryKey: ["provio-finance-overview"] });
    qc.invalidateQueries({ queryKey: ["unified-orders"] });
  }

  const createMutation = useMutation({
    mutationFn: () =>
      api<OfflineOrderView>("/commerce/offline-orders", {
        method: "POST",
        body: JSON.stringify({
          invoice_no: formInvoice,
          order_date: formDate,
          seller_store_id: formStoreId,
          warehouse_id: formWarehouseId,
          sub_channel: formSubChannel,
          payment_method: formPayMethod,
          payment_status: formPayMethod === "TEMPO" ? "TEMPO" : "PAID",
          due_date: formPayMethod === "TEMPO" ? formDueDate : "",
          customer_name: formCustomer,
          customer_phone: formPhone,
          city: formCity,
          buyer_shipping_fee: formBuyerShip,
          seller_shipping_cost: formSellerShip,
          payment_fee: formPayFee,
          notes: formNotes,
          deduct_stock: formDeductStock,
          items: formLines,
        }),
      }),
    onSuccess: () => {
      setCreateOpen(false);
      setFormInvoice("");
      setFormCustomer("");
      setFormPhone("");
      setFormNotes("");
      setFormLines([]);
      refreshAll();
    },
  });

  const markPaidMutation = useMutation({
    mutationFn: (id: string) =>
      api(`/commerce/offline-orders/${encodeURIComponent(id)}/mark-paid`, {
        method: "POST",
        body: JSON.stringify({ payment_method: "TRANSFER" }),
      }),
    onSuccess: () => {
      setSelectedOrder(null);
      refreshAll();
    },
  });

  const voidMutation = useMutation({
    mutationFn: (id: string) =>
      api(`/commerce/offline-orders/${encodeURIComponent(id)}/cancel`, {
        method: "POST",
        body: JSON.stringify({ reason: "Dibatalkan melalui PROViO Commerce" }),
      }),
    onSuccess: () => {
      setVoidTarget(null);
      setSelectedOrder(null);
      refreshAll();
    },
  });

  const importMutation = useMutation({
    mutationFn: () =>
      api<{ imported_orders: number; imported_items: number; skipped_orders: number; errors: string[] }>(
        "/commerce/offline-orders/import",
        {
          method: "POST",
          body: JSON.stringify({
            seller_store_id: formStoreId,
            warehouse_id: formWarehouseId,
            deduct_stock: importDeductStock,
            rows: importRows,
          }),
        },
      ),
    onSuccess: (res) => {
      setImportResult(res);
      setImportRows([]);
      refreshAll();
    },
  });

  function downloadTemplateCsv() {
    const csv = [
      "no_nota,tanggal,store_code,warehouse_code,kanal_offline,pelanggan,telepon,kota,sku,nama_produk,qty,harga_satuan,diskon,metode_bayar,status_bayar,biaya_mdr,catatan",
      `WA-20261207-01,${new Date().toISOString().slice(0, 10)},${stores[0]?.store_code || "STR-MAIN-01"},${warehouses[0]?.code || "WH-UTAMA"},WHATSAPP,Budi Santoso,08123456789,Jakarta,${catalogQuery.data?.items[0]?.sku || "SKU-CONTOH"},${catalogQuery.data?.items[0]?.product_name || "Contoh Produk"},2,125000,5000,TRANSFER,PAID,0,Order WhatsApp Lunas`,
      `B2B-20261207-02,${new Date().toISOString().slice(0, 10)},${stores[0]?.store_code || "STR-MAIN-01"},${warehouses[0]?.code || "WH-UTAMA"},B2B,Toko Pancing Makmur,08198765432,Surabaya,${catalogQuery.data?.items[0]?.sku || "SKU-CONTOH"},${catalogQuery.data?.items[0]?.product_name || "Contoh Produk"},10,110000,0,TEMPO,TEMPO,0,Invoice Grosir Tempo 14 Hari`,
    ].join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "template-penjualan-offline-provio-commerce.csv";
    a.click();
    URL.revokeObjectURL(url);
  }

  async function handleSpreadsheetFile(file: File) {
    setParseErr(null);
    setImportResult(null);
    setImportFilename(file.name);
    try {
      const b64 = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result || ""));
        reader.onerror = () => reject(new Error("Gagal membaca berkas"));
        reader.readAsDataURL(file);
      });
      const parsed = await api<{ rows: string[][] }>("/spreadsheets/parse", {
        method: "POST",
        body: JSON.stringify({ filename: file.name, content_base64: b64 }),
      });
      const rawRows = parsed.rows ?? [];
      if (rawRows.length < 2) {
        setParseErr("Berkas tidak memiliki baris data setelah header.");
        return;
      }
      const headers = rawRows[0].map((h) => h.trim().toLowerCase().replace(/\s+/g, "_"));
      const col = (names: string[]) => headers.findIndex((h) => names.includes(h));
      const idxInv = col(["no_nota", "invoice_no", "no_pesanan", "invoice"]);
      const idxDate = col(["tanggal", "order_date", "date"]);
      const idxStore = col(["store_code", "kode_store", "store"]);
      const idxWh = col(["warehouse_code", "kode_gudang", "gudang"]);
      const idxSub = col(["kanal_offline", "sub_channel", "kanal", "channel"]);
      const idxCust = col(["pelanggan", "customer_name", "nama_pelanggan", "customer"]);
      const idxPhone = col(["telepon", "customer_phone", "no_hp", "wa"]);
      const idxCity = col(["kota", "city"]);
      const idxSku = col(["sku", "kode_sku", "internal_sku"]);
      const idxName = col(["nama_produk", "product_name", "produk"]);
      const idxQty = col(["qty", "jumlah", "quantity"]);
      const idxPrice = col(["harga_satuan", "unit_price", "harga"]);
      const idxDisc = col(["diskon", "discount"]);
      const idxPayM = col(["metode_bayar", "payment_method", "pembayaran"]);
      const idxPayS = col(["status_bayar", "payment_status", "status"]);
      const idxFee = col(["biaya_mdr", "payment_fee", "mdr"]);
      const idxNotes = col(["catatan", "notes"]);

      const numClean = (s?: string) => Number(String(s ?? "0").replace(/[^0-9.-]/g, "")) || 0;
      const mapped: ParsedImportRow[] = [];
      for (let i = 1; i < rawRows.length; i++) {
        const r = rawRows[i];
        const get = (idx: number) => (idx >= 0 && idx < r.length ? r[idx].trim() : "");
        const sku = get(idxSku);
        const pname = get(idxName);
        const price = numClean(get(idxPrice));
        const qty = Math.max(1, Math.round(numClean(get(idxQty)) || 1));
        if (!sku && !pname && price === 0) continue;
        mapped.push({
          invoice_no: get(idxInv),
          order_date: get(idxDate),
          store_code: get(idxStore),
          warehouse_code: get(idxWh),
          sub_channel: get(idxSub) || "WALK_IN",
          customer_name: get(idxCust),
          customer_phone: get(idxPhone),
          city: get(idxCity),
          sku,
          product_name: pname,
          quantity: qty,
          unit_price: price,
          discount: numClean(get(idxDisc)),
          payment_method: get(idxPayM) || "CASH",
          payment_status: get(idxPayS) || "PAID",
          payment_fee: numClean(get(idxFee)),
          notes: get(idxNotes),
        });
      }
      setImportRows(mapped);
    } catch (err) {
      setParseErr(errorMessage(err));
    }
  }

  const page = ordersQuery.data;
  const storeScopeLabel =
    selectedStoreScope === "NONE"
      ? tr("commerce.noStoreAccess")
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? tr("commerce.allAllowedStores", { count: visibleStores.length })
          : tr("commerce.allSellerStores", { count: visibleStores.length });

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category={tr("commerce.offlineCategory")}
        title={tr("commerce.offlineTitle")}
        description={tr("commerce.offlineDesc")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FED7AA] bg-[#FFF7ED] px-3 text-[12px] font-semibold text-[#C2410C]">
              <Store className="h-3.5 w-3.5" />
              <span>{storeScopeLabel}</span>
            </span>
            <Link
              href="/commerce/pos"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <Calculator className="h-4 w-4 text-[#EA580C]" />
              <span>{tr("commerce.offlinePosBtn")}</span>
            </Link>
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#EA580C] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#C2410C]"
            >
              <Plus className="h-4 w-4" />
              <span>{tr("commerce.offlineCreateBtn")}</span>
            </button>
          </div>
        }
      />

      {/* Mode Switcher */}
      <div className="inline-flex rounded-xl border border-[#E2E8F0] bg-white p-1">
        <button
          type="button"
          onClick={() => setTab("list")}
          className={cn(
            "rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
            tab === "list" ? "bg-[#0F172A] text-white" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          {tr("commerce.offlineTabList")}
        </button>
        <button
          type="button"
          onClick={() => setTab("import")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-bold transition",
            tab === "import" ? "bg-[#EA580C] text-white" : "text-[#475569] hover:text-[#0F172A]",
          )}
        >
          <Upload className="h-3.5 w-3.5" />
          <span>{tr("commerce.offlineTabImport")}</span>
        </button>
      </div>

      {tab === "list" ? (
        <>
          <section className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
            <EnterpriseKpiCard
              label={tr("commerce.offlineKpiNetSales")}
              value={formatIDRCompact(page?.net_sales ?? 0)}
              subtext={`${formatNumber(page?.total_orders ?? 0)} nota · ${formatNumber(page?.total_units ?? 0)} unit`}
              icon={<TrendingUp className="h-4 w-4" />}
            />
            <EnterpriseKpiCard
              label={tr("commerce.offlineKpiCash")}
              value={formatIDRCompact(page?.confirmed_cash ?? 0)}
              subtext={tr("commerce.offlineKpiCashSub")}
              icon={<CheckCircle2 className="h-4 w-4" />}
              tone="emerald"
            />
            <EnterpriseKpiCard
              label={tr("commerce.offlineKpiReceivable")}
              value={formatIDRCompact(page?.pending_receivable ?? 0)}
              subtext={tr("commerce.offlineKpiReceivableSub")}
              icon={<Clock className="h-4 w-4" />}
              tone="amber"
            />
            <EnterpriseKpiCard
              label={tr("commerce.offlineKpiProfit")}
              value={formatIDRCompact(page?.gross_profit ?? 0)}
              subtext={`HPP ${formatIDRCompact(page?.total_cogs ?? 0)} · MDR ${formatIDRCompact(page?.payment_fees ?? 0)}`}
              icon={<Wallet className="h-4 w-4" />}
              tone="emerald"
            />
          </section>

          {/* Filter Bar */}
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
            <div className="flex flex-wrap items-center gap-2">
              <DateRangeSelect value={dateRange} onChange={setDateRange} months={page?.available_months ?? []} />
              <select
                value={subChannel}
                onChange={(e) => setSubChannel(e.target.value)}
                className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A]"
              >
                <option value="ALL">{tr("commerce.offlineAllChannels")}</option>
                <option value="WALK_IN">Toko Fisik (POS)</option>
                <option value="WHATSAPP">WhatsApp / Chat</option>
                <option value="B2B">B2B / Grosir</option>
                <option value="EVENT">Event / Bazaar</option>
              </select>
              <select
                value={payStatus}
                onChange={(e) => setPayStatus(e.target.value)}
                className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A]"
              >
                <option value="ALL">{tr("commerce.offlineAllPayStatus")}</option>
                <option value="PAID">Lunas (PAID)</option>
                <option value="TEMPO">Piutang Tempo</option>
                <option value="VOID">Dibatalkan (VOID)</option>
              </select>
            </div>
            <div className="relative min-w-[240px] flex-1 sm:max-w-xs">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={tr("commerce.offlineSearchPlaceholder")}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-9 text-[12.5px]"
              />
            </div>
          </div>

          {/* Orders Table */}
          <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white shadow-xs">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-[12.5px]">
                <thead>
                  <tr className="border-b border-[#EEF2F6] bg-[#FAFBFD] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                    <th className="px-4 py-3">{tr("commerce.offlineColInvoice")}</th>
                    <th className="px-3 py-3">{tr("commerce.offlineColChannelStore")}</th>
                    <th className="px-3 py-3">{tr("commerce.offlineColCustomer")}</th>
                    <th className="px-3 py-3">{tr("commerce.offlineColSkuDetails")}</th>
                    <th className="px-3 py-3 text-right">{tr("commerce.offlineColAmount")}</th>
                    <th className="px-3 py-3 text-right">{tr("commerce.offlineColProfit")}</th>
                    <th className="px-3 py-3 text-center">{tr("commerce.offlineColPayStatus")}</th>
                    <th className="px-4 py-3 text-right">{tr("commerce.offlineColActions")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {ordersQuery.isLoading ? (
                    <tr>
                      <td colSpan={8} className="py-12 text-center text-[#64748B]">
                        {tr("commerce.offlineLoading")}
                      </td>
                    </tr>
                  ) : (page?.items ?? []).length === 0 ? (
                    <tr>
                      <td colSpan={8} className="py-12 text-center text-[#64748B]">
                        Belum ada transaksi penjualan offline pada periode ini. Klik{" "}
                        <button
                          type="button"
                          onClick={() => setCreateOpen(true)}
                          className="font-bold text-[#EA580C] underline"
                        >
                          Buat Pesanan Manual
                        </button>{" "}
                        atau buka{" "}
                        <Link href="/commerce/pos" className="font-bold text-[#EA580C] underline">
                          Mini POS
                        </Link>
                        .
                      </td>
                    </tr>
                  ) : (
                    page!.items.map((ord) => (
                      <tr key={ord.id} className="hover:bg-[#FAFBFD]">
                        <td className="px-4 py-3">
                          <button
                            type="button"
                            onClick={() => setSelectedOrder(ord)}
                            className="font-mono font-bold text-[#0F172A] hover:text-[#EA580C] hover:underline"
                          >
                            {ord.invoice_no}
                          </button>
                          <p className="font-mono text-[11px] text-[#64748B]">{ord.order_date}</p>
                        </td>
                        <td className="px-3 py-3">
                          <span className="inline-flex rounded-md bg-[#FFF7ED] px-2 py-0.5 text-[11px] font-bold text-[#C2410C]">
                            {SUB_LABEL[ord.sub_channel] || ord.sub_channel}
                          </span>
                          <p className="mt-0.5 text-[11px] text-[#64748B]">
                            {ord.store_code} · {ord.warehouse_code}
                          </p>
                        </td>
                        <td className="px-3 py-3">
                          <p className="font-semibold text-[#0F172A]">{ord.customer_name || "Walk-in Customer"}</p>
                          <p className="text-[11px] text-[#64748B]">
                            {[ord.customer_phone, ord.city].filter(Boolean).join(" · ") || ord.payment_method}
                          </p>
                        </td>
                        <td className="px-3 py-3">
                          <p className="font-medium text-[#0F172A]">
                            {ord.items[0]?.product_name || "Item Offline"}
                            {ord.items.length > 1 ? ` (+${ord.items.length - 1} lainnya)` : ""}
                          </p>
                          <p className="font-mono text-[11px] text-[#64748B]">{ord.total_units} unit</p>
                        </td>
                        <td className="px-3 py-3 text-right font-mono font-bold text-[#0F172A] tabular-nums">
                          {formatIDR(ord.buyer_paid_amount)}
                          <p className="text-[10.5px] font-normal text-[#64748B]">{ord.payment_method}</p>
                        </td>
                        <td className="px-3 py-3 text-right font-mono font-bold text-[#059669] tabular-nums">
                          {formatIDR(ord.gross_profit)}
                        </td>
                        <td className="px-3 py-3 text-center">
                          <span
                            className={cn(
                              "inline-flex rounded-full px-2.5 py-0.5 text-[11px] font-bold",
                              ord.payment_status === "PAID"
                                ? "bg-[#DCFCE7] text-[#15803D]"
                                : ord.payment_status === "VOID"
                                  ? "bg-[#FEE2E2] text-[#B91C1C]"
                                  : "bg-[#FEF3C7] text-[#B45309]",
                            )}
                          >
                            {ord.payment_status === "PAID"
                              ? tr("commerce.offlinePaidLabel")
                              : ord.payment_status === "VOID"
                                ? "VOID"
                                : tr("commerce.offlineTempoLabel")}
                          </span>
                        </td>
                        <td className="px-4 py-3 text-right">
                          <div className="inline-flex items-center gap-1.5">
                            {ord.payment_status === "TEMPO" && (
                              <button
                                type="button"
                                disabled={markPaidMutation.isPending}
                                onClick={() => markPaidMutation.mutate(ord.id)}
                                className="rounded-lg bg-[#059669] px-2.5 py-1 text-[11px] font-bold text-white hover:bg-[#047857]"
                              >
                                {tr("commerce.offlineMarkPaid")}
                              </button>
                            )}
                            {ord.payment_status !== "VOID" && (
                              <button
                                type="button"
                                onClick={() => setVoidTarget(ord)}
                                className="rounded-lg border border-[#FECACA] px-2 py-1 text-[11px] font-semibold text-[#DC2626] hover:bg-[#FEF2F2]"
                              >
                                Void
                              </button>
                            )}
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      ) : (
        /* IMPORT CSV / EXCEL TAB */
        <div className="space-y-4 rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
          <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[#F1F5F9] pb-4">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0F172A]">{tr("commerce.offlineImportTitle")}</h2>
              <p className="mt-0.5 text-[12.5px] text-[#64748B]">
                Baris dengan <code>no_nota</code> yang sama otomatis digabung menjadi 1 pesanan multi-SKU di{" "}
                <code>schema commerce</code> dan langsung masuk ke laporan PROViO Finance.
              </p>
            </div>
            <button
              type="button"
              onClick={downloadTemplateCsv}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <Download className="h-4 w-4 text-[#EA580C]" />
              <span>{tr("commerce.offlineDownloadTemplate")}</span>
            </button>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Default Store (jika kolom kosong)</label>
              <select
                value={formStoreId}
                onChange={(e) => setFormStoreId(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-3 text-[12.5px] font-semibold"
              >
                {stores.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.store_code} · {s.store_name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Default Gudang (jika kolom kosong)</label>
              <select
                value={formWarehouseId}
                onChange={(e) => setFormWarehouseId(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-3 text-[12.5px] font-semibold"
              >
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="flex items-end">
              <label className="flex h-9 w-full cursor-pointer items-center justify-between rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12px]">
                <span className="font-semibold text-[#0F172A]">Potong Stok Gudang Otomatis</span>
                <input
                  type="checkbox"
                  checked={importDeductStock}
                  onChange={(e) => setImportDeductStock(e.target.checked)}
                  className="h-4 w-4 accent-[#EA580C]"
                />
              </label>
            </div>
          </div>

          <label className="flex cursor-pointer flex-col items-center justify-center rounded-2xl border-2 border-dashed border-[#CBD5E1] bg-[#FAFBFD] py-8 transition hover:border-[#EA580C] hover:bg-[#FFF7ED]/30">
            <FileSpreadsheet className="h-8 w-8 text-[#EA580C]" />
            <span className="mt-2 text-[13px] font-bold text-[#0F172A]">
              {importFilename ? `Berkas dipilih: ${importFilename}` : "Klik untuk memilih file .CSV atau .XLSX"}
            </span>
            <span className="mt-0.5 text-[11.5px] text-[#64748B]">
              Matikan &ldquo;Potong Stok Gudang Otomatis&rdquo; jika hanya mengimpor arsip penjualan lama sebelum Stock Opname.
            </span>
            <input
              type="file"
              accept=".csv,.xlsx,.xlsm"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void handleSpreadsheetFile(f);
              }}
            />
          </label>

          {parseErr && (
            <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[12.5px] font-medium text-[#B91C1C]">
              {parseErr}
            </div>
          )}

          {importResult && (
            <div className="rounded-xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[12.5px] text-[#065F46]">
              <p className="font-bold">
                Import selesai: {importResult.imported_orders} pesanan ({importResult.imported_items} baris SKU) berhasil disimpan
                {importResult.skipped_orders > 0 ? `, ${importResult.skipped_orders} dilewati.` : "!"}
              </p>
              {importResult.errors.length > 0 && (
                <ul className="mt-1.5 list-disc pl-5 text-[11.5px] text-[#B45309]">
                  {importResult.errors.map((er, i) => (
                    <li key={i}>{er}</li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {importRows.length > 0 && (
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <p className="text-[13px] font-bold text-[#0F172A]">
                  Pratinjau Data Siap Import ({formatNumber(importRows.length)} baris)
                </p>
                <button
                  type="button"
                  disabled={importMutation.isPending}
                  onClick={() => importMutation.mutate()}
                  className="inline-flex h-9 items-center gap-2 rounded-xl bg-[#EA580C] px-4 text-[12.5px] font-bold text-white hover:bg-[#C2410C] disabled:opacity-50"
                >
                  <Upload className="h-4 w-4" />
                  <span>{importMutation.isPending ? tr("commerce.offlineImporting") : tr("commerce.offlineProcessImport")}</span>
                </button>
              </div>
              <div className="max-h-[300px] overflow-auto rounded-xl border border-[#EEF2F6]">
                <table className="w-full text-left text-[12px]">
                  <thead className="bg-[#F8FAFC] text-[11px] font-bold text-[#64748B] uppercase">
                    <tr>
                      <th className="px-3 py-2">No. Nota</th>
                      <th className="px-3 py-2">Tanggal</th>
                      <th className="px-3 py-2">Kanal</th>
                      <th className="px-3 py-2">Pelanggan</th>
                      <th className="px-3 py-2">SKU / Produk</th>
                      <th className="px-3 py-2 text-right">Qty</th>
                      <th className="px-3 py-2 text-right">Harga</th>
                      <th className="px-3 py-2">Status</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[#F1F5F9]">
                    {importRows.slice(0, 50).map((r, i) => (
                      <tr key={i}>
                        <td className="px-3 py-1.5 font-mono">{r.invoice_no || "(Auto)"}</td>
                        <td className="px-3 py-1.5 font-mono">{r.order_date || "Hari ini"}</td>
                        <td className="px-3 py-1.5">{r.sub_channel}</td>
                        <td className="px-3 py-1.5">{r.customer_name || "—"}</td>
                        <td className="px-3 py-1.5 font-mono">{r.sku || r.product_name}</td>
                        <td className="px-3 py-1.5 text-right font-mono">{r.quantity}</td>
                        <td className="px-3 py-1.5 text-right font-mono">{formatIDR(r.unit_price)}</td>
                        <td className="px-3 py-1.5 font-semibold">{r.payment_status}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Manual Offline Order Drawer */}
      <DetailDrawer
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title={tr("commerce.offlineCreateDrawerTitle")}
        subtitle="Tercatat ke schema commerce, potong stok gudang otomatis & masuk P&L PROViO Finance"
      >
        <div className="space-y-3.5 text-[12.5px]">
          {createMutation.isError && (
            <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] p-3 text-[#B91C1C]">
              {errorMessage(createMutation.error)}
            </div>
          )}

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Store</label>
              <select
                value={formStoreId}
                onChange={(e) => setFormStoreId(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-semibold"
              >
                {stores.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.store_code} · {s.store_name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Gudang Stok</label>
              <select
                value={formWarehouseId}
                onChange={(e) => setFormWarehouseId(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-semibold"
              >
                {warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} · {w.name}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="grid grid-cols-3 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Kanal Penjualan</label>
              <select
                value={formSubChannel}
                onChange={(e) => setFormSubChannel(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-semibold"
              >
                <option value="WHATSAPP">WhatsApp / Chat</option>
                <option value="B2B">B2B / Grosir</option>
                <option value="WALK_IN">Toko Fisik</option>
                <option value="EVENT">Event / Bazaar</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Tanggal Transaksi</label>
              <input
                type="date"
                value={formDate}
                onChange={(e) => setFormDate(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-mono"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">No. Nota (Opsional)</label>
              <input
                type="text"
                value={formInvoice}
                onChange={(e) => setFormInvoice(e.target.value)}
                placeholder="Auto-generate"
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-mono"
              />
            </div>
          </div>

          <div className="grid grid-cols-3 gap-2.5">
            <input
              type="text"
              value={formCustomer}
              onChange={(e) => setFormCustomer(e.target.value)}
              placeholder="Nama Pelanggan / Toko"
              className="h-9 rounded-xl border border-[#DCE3EE] px-2.5"
            />
            <input
              type="text"
              value={formPhone}
              onChange={(e) => setFormPhone(e.target.value)}
              placeholder="No. WhatsApp"
              className="h-9 rounded-xl border border-[#DCE3EE] px-2.5"
            />
            <input
              type="text"
              value={formCity}
              onChange={(e) => setFormCity(e.target.value)}
              placeholder="Kota Pengiriman"
              className="h-9 rounded-xl border border-[#DCE3EE] px-2.5"
            />
          </div>

          {/* Add SKU from Catalog */}
          <div className="rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-3">
            <label className="mb-1.5 block text-[11.5px] font-bold text-[#0F172A]">Cari &amp; Tambahkan SKU Produk</label>
            <input
              type="text"
              value={formSkuSearch}
              onChange={(e) => setFormSkuSearch(e.target.value)}
              placeholder="Ketik SKU atau nama produk..."
              className="h-8 w-full rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px]"
            />
            <div className="mt-2 flex max-h-36 flex-col gap-1 overflow-y-auto">
              {(catalogQuery.data?.items ?? []).slice(0, 8).map((it) => (
                <button
                  key={it.variant_id}
                  type="button"
                  onClick={() =>
                    setFormLines((prev) => [
                      ...prev,
                      {
                        variant_id: it.variant_id,
                        sku: it.sku,
                        product_name: it.product_name,
                        quantity: 1,
                        unit_price: it.selling_price,
                        line_discount: 0,
                      },
                    ])
                  }
                  className="flex items-center justify-between rounded-lg border border-[#E2E8F0] bg-white px-2.5 py-1.5 text-left text-[11.5px] hover:border-[#EA580C]"
                >
                  <span className="truncate font-semibold text-[#0F172A]">
                    <span className="font-mono text-[#64748B]">{it.sku}</span> · {it.product_name}
                  </span>
                  <span className="shrink-0 font-mono font-bold text-[#EA580C]">
                    + {formatIDR(it.selling_price)} (Stok {it.available_qty})
                  </span>
                </button>
              ))}
            </div>

            {formLines.length > 0 && (
              <div className="mt-3 space-y-1.5 border-t border-[#E2E8F0] pt-2.5">
                {formLines.map((ln, idx) => (
                  <div key={idx} className="flex items-center justify-between gap-2 rounded-lg bg-white p-2">
                    <span className="min-w-0 flex-1 truncate text-[12px] font-semibold">{ln.product_name}</span>
                    <input
                      type="number"
                      min={1}
                      value={ln.quantity}
                      onChange={(e) =>
                        setFormLines((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, quantity: Math.max(1, Number(e.target.value) || 1) } : x)),
                        )
                      }
                      className="h-7 w-14 rounded border border-[#DCE3EE] px-1.5 text-center font-mono text-[12px]"
                    />
                    <input
                      type="number"
                      min={0}
                      value={ln.unit_price}
                      onChange={(e) =>
                        setFormLines((prev) =>
                          prev.map((x, i) => (i === idx ? { ...x, unit_price: Math.max(0, Number(e.target.value) || 0) } : x)),
                        )
                      }
                      className="h-7 w-24 rounded border border-[#DCE3EE] px-1.5 text-right font-mono text-[12px]"
                    />
                    <button
                      type="button"
                      onClick={() => setFormLines((prev) => prev.filter((_, i) => i !== idx))}
                      className="text-[#DC2626]"
                    >
                      <XCircle className="h-4 w-4" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Metode Pembayaran</label>
              <select
                value={formPayMethod}
                onChange={(e) => setFormPayMethod(e.target.value)}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-semibold"
              >
                <option value="TRANSFER">Transfer Bank (Lunas)</option>
                <option value="CASH">Tunai (Lunas)</option>
                <option value="QRIS">QRIS (Lunas)</option>
                <option value="EDC">Kartu EDC (Lunas)</option>
                <option value="TEMPO">Invoice Tempo / Piutang</option>
              </select>
            </div>
            {formPayMethod === "TEMPO" ? (
              <div>
                <label className="mb-1 block text-[11.5px] font-bold text-[#B45309]">Jatuh Tempo</label>
                <input
                  type="date"
                  value={formDueDate}
                  onChange={(e) => setFormDueDate(e.target.value)}
                  className="h-9 w-full rounded-xl border border-[#FCD34D] bg-[#FFFBEB] px-2.5 font-mono"
                />
              </div>
            ) : (
              <div>
                <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Biaya Admin / MDR (Rp)</label>
                <input
                  type="number"
                  min={0}
                  value={formPayFee || ""}
                  onChange={(e) => setFormPayFee(Math.max(0, Number(e.target.value) || 0))}
                  className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-mono"
                />
              </div>
            )}
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Ongkir Dibayar Pembeli (Rp)</label>
              <input
                type="number"
                min={0}
                value={formBuyerShip || ""}
                onChange={(e) => setFormBuyerShip(Math.max(0, Number(e.target.value) || 0))}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-mono"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-bold text-[#475569]">Ongkir Aktual Kurir (Rp)</label>
              <input
                type="number"
                min={0}
                value={formSellerShip || ""}
                onChange={(e) => setFormSellerShip(Math.max(0, Number(e.target.value) || 0))}
                className="h-9 w-full rounded-xl border border-[#DCE3EE] px-2.5 font-mono"
              />
            </div>
          </div>

          <label className="flex items-center justify-between rounded-xl border border-[#EEF2F6] bg-[#F8FAFC] px-3 py-2">
            <span className="font-semibold text-[#0F172A]">Potong Stok Gudang Otomatis</span>
            <input
              type="checkbox"
              checked={formDeductStock}
              onChange={(e) => setFormDeductStock(e.target.checked)}
              className="h-4 w-4 accent-[#EA580C]"
            />
          </label>

          <textarea
            rows={2}
            value={formNotes}
            onChange={(e) => setFormNotes(e.target.value)}
            placeholder="Catatan pesanan..."
            className="w-full rounded-xl border border-[#DCE3EE] p-2.5"
          />

          <button
            type="button"
            disabled={formLines.length === 0 || createMutation.isPending}
            onClick={() => createMutation.mutate()}
            className="h-10 w-full rounded-xl bg-[#EA580C] font-bold text-white hover:bg-[#C2410C] disabled:opacity-50"
          >
            {createMutation.isPending ? tr("commerce.posSavingBtn") : tr("commerce.offlineSaveOrderBtn")}
          </button>
        </div>
      </DetailDrawer>

      {/* Order Detail Drawer */}
      <DetailDrawer
        open={!!selectedOrder}
        onClose={() => setSelectedOrder(null)}
        title={selectedOrder ? `Nota ${selectedOrder.invoice_no}` : ""}
        subtitle={selectedOrder ? `${selectedOrder.order_date} · ${selectedOrder.store_name}` : ""}
      >
        {selectedOrder && (
          <div className="space-y-4 text-[12.5px]">
            <div className="rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-3">
              <div className="flex justify-between">
                <span className="text-[#64748B]">Kanal</span>
                <strong className="text-[#0F172A]">{SUB_LABEL[selectedOrder.sub_channel] || selectedOrder.sub_channel}</strong>
              </div>
              <div className="mt-1.5 flex justify-between">
                <span className="text-[#64748B]">Pelanggan</span>
                <strong className="text-[#0F172A]">{selectedOrder.customer_name || "Walk-in"}</strong>
              </div>
              <div className="mt-1.5 flex justify-between">
                <span className="text-[#64748B]">Pembayaran</span>
                <strong className="font-mono text-[#0F172A]">
                  {selectedOrder.payment_method} ({selectedOrder.payment_status})
                </strong>
              </div>
            </div>

            <div className="divide-y divide-[#F1F5F9] rounded-xl border border-[#EEF2F6]">
              {selectedOrder.items.map((it) => (
                <div key={it.id} className="flex items-center justify-between p-3">
                  <div>
                    <p className="font-bold text-[#0F172A]">{it.product_name}</p>
                    <p className="font-mono text-[11px] text-[#64748B]">
                      {it.sku} · {it.quantity} × {formatIDR(it.original_price)}
                    </p>
                  </div>
                  <span className="font-mono font-bold text-[#0F172A]">{formatIDR(it.line_net)}</span>
                </div>
              ))}
            </div>

            <div className="space-y-1.5 rounded-xl bg-[#0F172A] p-3.5 text-white">
              <div className="flex justify-between text-[#94A3B8]">
                <span>Total Dibayar Pembeli</span>
                <span className="font-mono font-bold text-white">{formatIDR(selectedOrder.buyer_paid_amount)}</span>
              </div>
              <div className="flex justify-between text-[#94A3B8]">
                <span>HPP Produk Terjual</span>
                <span className="font-mono">-{formatIDR(selectedOrder.cogs)}</span>
              </div>
              <div className="flex justify-between border-t border-white/15 pt-2 font-bold text-[#34D399]">
                <span>Laba Kotor Transaksi</span>
                <span className="font-mono">{formatIDR(selectedOrder.gross_profit)}</span>
              </div>
            </div>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={!!voidTarget}
        title={tr("commerce.offlineVoidTitle")}
        description={
          voidTarget
            ? `Nota ${voidTarget.invoice_no} senilai ${formatIDR(voidTarget.buyer_paid_amount)} akan dibatalkan dan stok produk yang sebelumnya terpotong akan otomatis dikembalikan ke Gudang ${voidTarget.warehouse_code}.`
            : ""
        }
        confirmLabel={tr("commerce.offlineVoidConfirm")}
        tone="danger"
        onClose={() => setVoidTarget(null)}
        onConfirm={() => {
          if (voidTarget) voidMutation.mutate(voidTarget.id);
        }}
      />
    </div>
  );
}
