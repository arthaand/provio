"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Calculator,
  CheckCircle2,
  Minus,
  PackagePlus,
  Plus,
  Receipt,
  Search,
  ShoppingCart,
  Store,
  Trash2,
  User,
  Warehouse,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useSession } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

type StoreOption = {
  id: string;
  store_code: string;
  store_name: string;
  default_warehouse_id: string;
};

type WarehouseOption = {
  id: string;
  code: string;
  name: string;
};

type CustomerOption = {
  id: string;
  customer_code: string;
  name: string;
  phone: string;
  city: string;
  segment: string;
};

type CatalogVariant = {
  variant_id: string;
  product_id: string;
  sku: string;
  product_name: string;
  variant_name: string;
  category: string;
  selling_price: number;
  cost_price: number;
  on_hand_qty: number;
  available_qty: number;
  image_url?: string;
};

type PosCatalogResponse = {
  stores: StoreOption[];
  warehouses: WarehouseOption[];
  customers: CustomerOption[];
  items: CatalogVariant[];
};

type CartLine = {
  key: string;
  variant_id: string;
  sku: string;
  product_name: string;
  variation_name: string;
  quantity: number;
  unit_price: number;
  line_discount: number;
  cost_price: number;
  available_qty: number | null;
};

const SUB_CHANNELS = [
  { code: "WALK_IN", label: "Toko Fisik (Walk-in)" },
  { code: "WHATSAPP", label: "WhatsApp / Chat" },
  { code: "B2B", label: "B2B / Grosir" },
  { code: "EVENT", label: "Event / Bazaar" },
] as const;

// QRIS, bank transfer and EDC are not available yet: shown, but cannot be picked.
const PAYMENT_METHODS = [
  { code: "CASH", label: "Tunai", mdrPct: 0, disabled: false },
  { code: "QRIS", label: "QRIS", mdrPct: 0.7, disabled: true },
  { code: "TRANSFER", label: "Transfer Bank", mdrPct: 0, disabled: true },
  { code: "EDC", label: "Kartu EDC", mdrPct: 1.5, disabled: true },
  { code: "TEMPO", label: "Tempo (Piutang)", mdrPct: 0, disabled: false },
] as const;

export default function MiniPosPage() {
  const { tr, t } = useLocale();
  const me = useSession();
  const qc = useQueryClient();
  const { activeStore, selectedStoreScope } = useSellerStores();

  const [storeId, setStoreId] = useState("");
  const [warehouseId, setWarehouseId] = useState("");
  const [search, setSearch] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const [highlightIdx, setHighlightIdx] = useState(0);
  const [selectedCategory, setSelectedCategory] = useState("ALL");

  const [subChannel, setSubChannel] = useState<string>("WALK_IN");
  const [paymentMethod, setPaymentMethod] = useState<string>("CASH");
  const [customerName, setCustomerName] = useState("");
  const [customerPhone, setCustomerPhone] = useState("");
  const [city, setCity] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [orderDiscount, setOrderDiscount] = useState(0);
  const [paymentFee, setPaymentFee] = useState(0);
  const [autoMdr, setAutoMdr] = useState(false);
  const [deductStock, setDeductStock] = useState(true);
  const [notes, setNotes] = useState("");

  const [cart, setCart] = useState<CartLine[]>([]);
  const [customName, setCustomName] = useState("");
  const [customPrice, setCustomPrice] = useState("");
  const [lastReceipt, setLastReceipt] = useState<{ invoice_no: string; buyer_paid_amount: number } | null>(null);

  const catalogQuery = useQuery({
    queryKey: ["provio-commerce-pos-catalog", me.user_id, selectedStoreScope, warehouseId, search],
    queryFn: () =>
      api<PosCatalogResponse>("/commerce/pos/catalog", {
        query: {
          warehouse_id: warehouseId || undefined,
          q: search.trim() || undefined,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  const stores = catalogQuery.data?.stores ?? [];
  const warehouses = catalogQuery.data?.warehouses ?? [];
  const items = catalogQuery.data?.items ?? [];

  useEffect(() => {
    if (activeStore?.id) {
      setStoreId(activeStore.id);
    } else if (!storeId && stores.length > 0) {
      setStoreId(stores[0].id);
    }
  }, [activeStore, stores, storeId]);

  useEffect(() => {
    if (!warehouseId && warehouses.length > 0) {
      const st = stores.find((s) => s.id === storeId);
      setWarehouseId(st?.default_warehouse_id || warehouses[0].id);
    }
  }, [warehouses, stores, storeId, warehouseId]);

  const categories = useMemo(() => {
    const set = new Set<string>();
    for (const it of items) {
      if (it.category) set.add(it.category);
    }
    return ["ALL", ...Array.from(set).slice(0, 8)];
  }, [items]);

  const filteredItems = useMemo(() => {
    if (selectedCategory === "ALL") return items;
    return items.filter((it) => it.category === selectedCategory);
  }, [items, selectedCategory]);

  const totals = useMemo(() => {
    let units = 0;
    let gross = 0;
    let lineDiscs = 0;
    let cogs = 0;
    for (const ln of cart) {
      units += ln.quantity;
      gross += ln.quantity * ln.unit_price;
      lineDiscs += ln.line_discount;
      cogs += ln.quantity * ln.cost_price;
    }
    const totalDisc = Math.min(gross, lineDiscs + Math.max(0, orderDiscount));
    const buyerPaid = Math.max(0, Math.round(gross - totalDisc));
    const mdrDef = PAYMENT_METHODS.find((m) => m.code === paymentMethod)?.mdrPct ?? 0;
    const effFee = autoMdr ? Math.round((buyerPaid * mdrDef) / 100) : Math.max(0, paymentFee);
    const netProfitEst = buyerPaid - cogs - effFee;
    return { units, gross, totalDisc, buyerPaid, effFee, cogs, netProfitEst };
  }, [cart, orderDiscount, paymentMethod, autoMdr, paymentFee]);

  function addCatalogItem(v: CatalogVariant) {
    setCart((prev) => {
      const idx = prev.findIndex((x) => x.variant_id === v.variant_id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = { ...next[idx], quantity: next[idx].quantity + 1 };
        return next;
      }
      return [
        ...prev,
        {
          key: v.variant_id,
          variant_id: v.variant_id,
          sku: v.sku,
          product_name: v.product_name,
          variation_name: v.variant_name === "Default" ? "" : v.variant_name,
          quantity: 1,
          unit_price: v.selling_price,
          line_discount: 0,
          cost_price: v.cost_price,
          available_qty: v.available_qty,
        },
      ];
    });
  }

  function addCustomItem() {
    const name = customName.trim();
    const price = Number(customPrice) || 0;
    if (!name || price <= 0) return;
    setCart((prev) => [
      ...prev,
      {
        key: `custom-${Date.now()}`,
        variant_id: "",
        sku: "CUSTOM-POS",
        product_name: name,
        variation_name: "",
        quantity: 1,
        unit_price: price,
        line_discount: 0,
        cost_price: 0,
        available_qty: null,
      },
    ]);
    setCustomName("");
    setCustomPrice("");
  }

  const checkoutMutation = useMutation({
    mutationFn: () =>
      api<{ id: string; invoice_no: string; buyer_paid_amount: number }>("/commerce/offline-orders", {
        method: "POST",
        body: JSON.stringify({
          seller_store_id: storeId,
          warehouse_id: warehouseId,
          sub_channel: subChannel,
          payment_method: paymentMethod,
          payment_status: paymentMethod === "TEMPO" ? "TEMPO" : "PAID",
          due_date: paymentMethod === "TEMPO" ? dueDate : "",
          customer_name: customerName,
          customer_phone: customerPhone,
          city,
          order_discount: Math.max(0, orderDiscount),
          payment_fee: totals.effFee,
          notes,
          deduct_stock: deductStock,
          items: cart.map((ln) => ({
            variant_id: ln.variant_id,
            sku: ln.sku,
            product_name: ln.product_name,
            variation_name: ln.variation_name,
            quantity: ln.quantity,
            unit_price: ln.unit_price,
            line_discount: ln.line_discount,
          })),
        }),
      }),
    onSuccess: (res) => {
      setLastReceipt({ invoice_no: res.invoice_no, buyer_paid_amount: totals.buyerPaid });
      setCart([]);
      setOrderDiscount(0);
      setPaymentFee(0);
      setNotes("");
      qc.invalidateQueries({ queryKey: ["provio-commerce-pos-catalog"] });
      qc.invalidateQueries({ queryKey: ["provio-commerce-overview"] });
      qc.invalidateQueries({ queryKey: ["provio-commerce-offline-orders"] });
      qc.invalidateQueries({ queryKey: ["provio-finance-overview"] });
      qc.invalidateQueries({ queryKey: ["unified-orders"] });
    },
  });

  return (
    <div className="space-y-4">
      <EnterprisePageHeader
        category={tr("commerce.posCategory")}
        title={tr("commerce.posTitle")}
        description={tr("commerce.posDesc")}
      />

      {lastReceipt && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[13px] text-[#065F46]">
          <div className="flex items-center gap-2 font-semibold">
            <CheckCircle2 className="h-4 w-4 text-[#059669]" />
            <span>
              Transaksi <strong className="font-mono">{lastReceipt.invoice_no}</strong> berhasil disimpan ({formatIDR(lastReceipt.buyer_paid_amount)}) — stok gudang &amp; laporan PROViO Finance telah diperbarui!
            </span>
          </div>
        </div>
      )}

      {checkoutMutation.isError && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
          {tr("commerce.posSaveError")} {errorMessage(checkoutMutation.error)}
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        {/* LEFT: SKU Catalog Browser */}
        <div className="space-y-3.5 xl:col-span-7">
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
            <div className="space-y-2.5">
              <div>
                <label className="mb-1 flex items-center gap-1.5 text-[11.5px] font-bold text-[#475569]">
                  <Warehouse className="h-3.5 w-3.5 text-[#0284C7]" />
                  <span>{tr("commerce.posWarehouse")}</span>
                </label>
                <select
                  value={warehouseId}
                  onChange={(e) => setWarehouseId(e.target.value)}
                  className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold text-[#0F172A] focus:border-[#EA580C] focus:outline-none"
                >
                  {warehouses.length === 0 ? (
                    <option value="">
                      {catalogQuery.isLoading ? "Memuat gudang..." : "Belum ada gudang aktif"}
                    </option>
                  ) : (
                    warehouses.map((w) => (
                      <option key={w.id} value={w.id}>
                        {w.code} · {w.name}
                      </option>
                    ))
                  )}
                </select>
                {warehouses.length > 0 && (
                  <div className="mt-2 flex flex-wrap items-center gap-2 text-[11.5px] text-[#64748B]">
                    {(() => {
                      const activeWh = warehouses.find((w) => w.id === warehouseId) ?? warehouses[0];
                      const totalAvailable = items.reduce((sum, it) => sum + Number(it.available_qty || 0), 0);
                      return (
                        <>
                          <span className="inline-flex items-center gap-1 rounded-md border border-[#BAE6FD]/70 bg-[#F0F9FF] px-2 py-0.5 font-mono font-semibold text-[#0369A1]">
                            {activeWh.code}
                          </span>
                          <span className="font-semibold text-[#334155]">{activeWh.name}</span>
                          <span className="text-[#CBD5E1]">•</span>
                          <span className="tabular-nums">{formatNumber(items.length)} SKU</span>
                          <span className="text-[#CBD5E1]">•</span>
                          <span className="font-semibold text-[#0F172A] tabular-nums">
                            {formatNumber(totalAvailable)} unit tersedia
                          </span>
                        </>
                      );
                    })()}
                  </div>
                )}
              </div>
            </div>

            <div className="mt-3 flex flex-col gap-2.5 sm:flex-row">
              <div className="relative flex-1">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="text"
                  value={search}
                  onFocus={() => setSearchOpen(true)}
                  onBlur={() => {
                    window.setTimeout(() => setSearchOpen(false), 160);
                  }}
                  onChange={(e) => {
                    setSearch(e.target.value);
                    setSearchOpen(true);
                    setHighlightIdx(0);
                  }}
                  onKeyDown={(e) => {
                    const list = filteredItems.slice(0, 8);
                    if (!searchOpen || list.length === 0) return;
                    if (e.key === "ArrowDown") {
                      e.preventDefault();
                      setHighlightIdx((i) => Math.min(i + 1, list.length - 1));
                    } else if (e.key === "ArrowUp") {
                      e.preventDefault();
                      setHighlightIdx((i) => Math.max(i - 1, 0));
                    } else if (e.key === "Enter") {
                      e.preventDefault();
                      const picked = list[highlightIdx] ?? list[0];
                      if (picked) {
                        addCatalogItem(picked);
                        setSearch("");
                        setSearchOpen(false);
                        setHighlightIdx(0);
                      }
                    } else if (e.key === "Escape") {
                      setSearchOpen(false);
                    }
                  }}
                  placeholder={tr("commerce.posSearchPlaceholder")}
                  aria-autocomplete="list"
                  aria-expanded={searchOpen}
                  className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-9 text-[12.5px] text-[#0F172A] focus:border-[#EA580C] focus:bg-white focus:outline-none"
                />
                {searchOpen && search.trim().length > 0 && (
                  <div
                    role="listbox"
                    className="absolute top-[calc(100%+6px)] right-0 left-0 z-40 max-h-80 overflow-y-auto rounded-2xl border border-[#DCE3EE] bg-white p-1.5 shadow-xl"
                  >
                    {catalogQuery.isFetching && filteredItems.length === 0 ? (
                      <div className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                        Mencari SKU...
                      </div>
                    ) : filteredItems.length === 0 ? (
                      <div className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                        SKU atau produk tidak ditemukan.
                      </div>
                    ) : (
                      filteredItems.slice(0, 8).map((it, idx) => (
                        <button
                          key={it.variant_id}
                          type="button"
                          role="option"
                          aria-selected={idx === highlightIdx}
                          onMouseEnter={() => setHighlightIdx(idx)}
                          onMouseDown={(e) => {
                            e.preventDefault();
                            addCatalogItem(it);
                            setSearch("");
                            setSearchOpen(false);
                            setHighlightIdx(0);
                          }}
                          className={cn(
                            "flex w-full items-center gap-3 rounded-xl px-2.5 py-2 text-left transition",
                            idx === highlightIdx ? "bg-[#FFF7ED]" : "hover:bg-[#F8FAFC]",
                          )}
                        >
                          {it.image_url ? (
                            // eslint-disable-next-line @next/next/no-img-element
                            <img
                              src={it.image_url}
                              alt={it.product_name}
                              loading="lazy"
                              className="h-10 w-10 shrink-0 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] object-cover"
                            />
                          ) : (
                            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] text-[#94A3B8]">
                              <PackagePlus className="h-4 w-4" />
                            </span>
                          )}
                          <div className="min-w-0 flex-1">
                            <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">
                              {it.product_name}
                            </p>
                            <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[#64748B]">
                              <span className="rounded bg-[#F1F5F9] px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-[#334155]">
                                {it.sku}
                              </span>
                              {it.variant_name && it.variant_name !== "Default" && (
                                <span className="truncate">{it.variant_name}</span>
                              )}
                            </div>
                          </div>
                          <div className="shrink-0 text-right">
                            <p className="font-mono text-[12px] font-bold text-[#0F172A] tabular-nums">
                              {it.selling_price > 0 ? formatIDR(it.selling_price) : "Set harga"}
                            </p>
                            <p
                              className={cn(
                                "text-[10.5px] font-semibold tabular-nums",
                                it.available_qty > 0 ? "text-[#059669]" : "text-[#DC2626]",
                              )}
                            >
                              {tr("commerce.posStock")}: {formatNumber(it.available_qty)}
                            </p>
                          </div>
                        </button>
                      ))
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="mt-2.5 flex flex-wrap gap-1.5">
              {categories.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setSelectedCategory(cat)}
                  className={cn(
                    "rounded-lg px-2.5 py-1 text-[11.5px] font-semibold transition",
                    selectedCategory === cat
                      ? "bg-[#EA580C] text-white"
                      : "bg-[#F1F5F9] text-[#475569] hover:bg-[#E2E8F0]",
                  )}
                >
                  {cat === "ALL" ? tr("commerce.allCategories") : cat}
                </button>
              ))}
            </div>
          </div>

          {/* SKU Grid */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-[14px] font-bold text-[#0F172A]">
                {tr("commerce.posCatalogTitle", { count: formatNumber(filteredItems.length) })}
              </h2>
              <span className="text-[11.5px] text-[#64748B]">{tr("commerce.posClickToAdd")}</span>
            </div>

            <div className="grid max-h-[500px] grid-cols-1 gap-2.5 overflow-y-auto pr-1 sm:grid-cols-2">
              {filteredItems.map((it) => {
                const inCart = cart.find((c) => c.variant_id === it.variant_id);
                return (
                  <button
                    key={it.variant_id}
                    type="button"
                    onClick={() => addCatalogItem(it)}
                    className={cn(
                      "flex flex-col justify-between rounded-xl border p-3 text-left transition hover:border-[#EA580C]",
                      inCart ? "border-[#EA580C] bg-[#FFF7ED]/50" : "border-[#EEF2F6] bg-[#FAFBFD] hover:bg-white",
                    )}
                  >
                    <div className="flex items-start gap-2.5">
                      {it.image_url ? (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img
                          src={it.image_url}
                          alt={it.product_name}
                          loading="lazy"
                          className="h-12 w-12 shrink-0 rounded-lg border border-[#E2E8F0] bg-white object-cover"
                        />
                      ) : (
                        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-white text-[#94A3B8]">
                          <PackagePlus className="h-4 w-4" />
                        </span>
                      )}
                      <div className="min-w-0 flex-1">
                        <div className="flex items-start justify-between gap-2">
                          <span className="truncate font-mono text-[11px] font-bold text-[#64748B]">{it.sku}</span>
                          <span
                            className={cn(
                              "shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10.5px] font-bold",
                              it.available_qty > 0
                                ? "bg-[#ECFDF5] text-[#059669]"
                                : "bg-[#FEF2F2] text-[#DC2626]",
                            )}
                          >
                            {tr("commerce.posStock")}: {formatNumber(it.available_qty)}
                          </span>
                        </div>
                        <p className="mt-1 line-clamp-2 text-[12.5px] font-bold text-[#0F172A]">{it.product_name}</p>
                        {it.variant_name && it.variant_name !== "Default" && (
                          <p className="truncate text-[11px] text-[#64748B]">{it.variant_name}</p>
                        )}
                      </div>
                    </div>
                    <div className="mt-2.5 flex items-center justify-between border-t border-[#EEF2F6] pt-2">
                      <div>
                        <p className="font-mono text-[13px] font-extrabold text-[#0F172A] tabular-nums">
                          {it.selling_price > 0 ? formatIDR(it.selling_price) : tr("commerce.posSetPrice")}
                        </p>
                        <p className="font-mono text-[10.5px] text-[#94A3B8]">HPP {formatIDR(it.cost_price)}</p>
                      </div>
                      <span className="inline-flex h-7 items-center gap-1 rounded-lg bg-[#EA580C] px-2 text-[11px] font-bold text-white">
                        <Plus className="h-3.5 w-3.5" />
                        {inCart ? `${inCart.quantity}x` : tr("commerce.posAdd")}
                      </span>
                    </div>
                  </button>
                );
              })}
            </div>

            {/* Quick Custom Item */}
            <div className="mt-3 border-t border-[#F1F5F9] pt-3">
              <p className="mb-1.5 flex items-center gap-1.5 text-[11.5px] font-bold text-[#475569]">
                <PackagePlus className="h-3.5 w-3.5 text-[#EA580C]" />
                <span>{tr("commerce.posCustomItemTitle")}</span>
              </p>
              <div className="flex flex-wrap gap-2">
                <input
                  type="text"
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                  placeholder={tr("commerce.posCustomNamePlaceholder")}
                  className="h-8 flex-1 rounded-lg border border-[#DCE3EE] px-2.5 text-[12px]"
                />
                <input
                  type="number"
                  value={customPrice}
                  onChange={(e) => setCustomPrice(e.target.value)}
                  placeholder={tr("commerce.posCustomPricePlaceholder")}
                  className="h-8 w-36 rounded-lg border border-[#DCE3EE] px-2.5 font-mono text-[12px]"
                />
                <button
                  type="button"
                  onClick={addCustomItem}
                  className="h-8 rounded-lg border border-[#EA580C] px-3 text-[12px] font-bold text-[#EA580C] hover:bg-[#FFF7ED]"
                >
                  {tr("commerce.posAddCustomBtn")}
                </button>
              </div>
            </div>
          </div>
        </div>

        {/* RIGHT: POS Cart & Checkout Panel */}
        <div className="xl:col-span-5">
          <div className="sticky top-4 space-y-3.5 rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
            <div className="flex items-center justify-between border-b border-[#F1F5F9] pb-3">
              <div className="flex items-center gap-2">
                <ShoppingCart className="h-4 w-4 text-[#EA580C]" />
                <h2 className="text-[14.5px] font-bold text-[#0F172A]">{tr("commerce.posCartTitle", { count: totals.units })}</h2>
              </div>
              {cart.length > 0 && (
                <button
                  type="button"
                  onClick={() => setCart([])}
                  className="text-[11.5px] font-semibold text-[#DC2626] hover:underline"
                >
                  {tr("commerce.posClearCart")}
                </button>
              )}
            </div>

            {/* Sub-Channel Pills */}
            <div>
              <label className="mb-1 block text-[11px] font-bold tracking-wide text-[#64748B] uppercase">
                {tr("commerce.posSubChannelLabel")}
              </label>
              <div className="grid grid-cols-2 gap-1.5">
                {SUB_CHANNELS.map((sc) => (
                  <button
                    key={sc.code}
                    type="button"
                    onClick={() => setSubChannel(sc.code)}
                    className={cn(
                      "rounded-xl border px-2.5 py-1.5 text-[12px] font-semibold transition",
                      subChannel === sc.code
                        ? "border-[#EA580C] bg-[#FFF7ED] text-[#C2410C]"
                        : "border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]",
                    )}
                  >
                    {sc.label}
                  </button>
                ))}
              </div>
            </div>

            {/* Customer Info */}
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div className="relative sm:col-span-1">
                <User className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="text"
                  value={customerName}
                  onChange={(e) => setCustomerName(e.target.value)}
                  placeholder={tr("commerce.posCustomerOptional")}
                  className="h-8 w-full rounded-lg border border-[#DCE3EE] pr-2 pl-7 text-[12px]"
                />
              </div>
              <input
                type="text"
                value={customerPhone}
                onChange={(e) => setCustomerPhone(e.target.value)}
                placeholder={tr("commerce.posPhonePlaceholder")}
                className="h-8 rounded-lg border border-[#DCE3EE] px-2.5 text-[12px]"
              />
              <input
                type="text"
                value={city}
                onChange={(e) => setCity(e.target.value)}
                placeholder={tr("commerce.posCityPlaceholder")}
                className="h-8 rounded-lg border border-[#DCE3EE] px-2.5 text-[12px]"
              />
            </div>

            {/* Cart Lines */}
            <div className="max-h-[260px] space-y-2 overflow-y-auto pr-1">
              {cart.length === 0 ? (
                <div className="rounded-xl border border-dashed border-[#CBD5E1] py-8 text-center text-[12.5px] text-[#64748B]">
                  {tr("commerce.posEmptyCart")}
                </div>
              ) : (
                cart.map((ln, idx) => (
                  <div key={ln.key} className="rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-2.5">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="truncate text-[12.5px] font-bold text-[#0F172A]">{ln.product_name}</p>
                        <p className="font-mono text-[10.5px] text-[#64748B]">
                          {ln.sku} {ln.variation_name ? `· ${ln.variation_name}` : ""}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => setCart((prev) => prev.filter((_, i) => i !== idx))}
                        className="text-[#94A3B8] hover:text-[#DC2626]"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>

                    <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                      <div className="inline-flex items-center rounded-lg border border-[#DCE3EE] bg-white">
                        <button
                          type="button"
                          onClick={() =>
                            setCart((prev) =>
                              prev.map((x, i) => (i === idx ? { ...x, quantity: Math.max(1, x.quantity - 1) } : x)),
                            )
                          }
                          className="px-2 py-1 text-[#475569] hover:text-[#0F172A]"
                        >
                          <Minus className="h-3 w-3" />
                        </button>
                        <span className="w-8 text-center font-mono text-[12px] font-bold">{ln.quantity}</span>
                        <button
                          type="button"
                          onClick={() =>
                            setCart((prev) => prev.map((x, i) => (i === idx ? { ...x, quantity: x.quantity + 1 } : x)))
                          }
                          className="px-2 py-1 text-[#475569] hover:text-[#0F172A]"
                        >
                          <Plus className="h-3 w-3" />
                        </button>
                      </div>

                      <div className="flex items-center gap-1.5">
                        <span className="text-[11px] text-[#64748B]">@Rp</span>
                        <input
                          type="number"
                          min={0}
                          value={ln.unit_price}
                          onChange={(e) => {
                            const val = Math.max(0, Number(e.target.value) || 0);
                            setCart((prev) => prev.map((x, i) => (i === idx ? { ...x, unit_price: val } : x)));
                          }}
                          className="h-7 w-24 rounded-lg border border-[#DCE3EE] bg-white px-2 text-right font-mono text-[12px] font-bold"
                        />
                      </div>

                      <span className="font-mono text-[12.5px] font-extrabold text-[#0F172A] tabular-nums">
                        {formatIDR(Math.max(0, ln.quantity * ln.unit_price - ln.line_discount))}
                      </span>
                    </div>
                  </div>
                ))
              )}
            </div>

            {/* Payment Method */}
            <div className="border-t border-[#F1F5F9] pt-3">
              <label className="mb-1.5 block text-[11px] font-bold tracking-wide text-[#64748B] uppercase">
                {tr("commerce.posPaymentMethodLabel")}
              </label>
              <div className="flex flex-wrap gap-1.5">
                {PAYMENT_METHODS.map((pm) => (
                  <button
                    key={pm.code}
                    type="button"
                    disabled={pm.disabled}
                    title={pm.disabled ? t("Belum tersedia", "Not available yet") : undefined}
                    onClick={() => {
                      if (pm.disabled) return;
                      setPaymentMethod(pm.code);
                      if (pm.mdrPct > 0) setAutoMdr(true);
                    }}
                    className={cn(
                      "rounded-lg border px-2.5 py-1 text-[11.5px] font-bold transition",
                      pm.disabled
                        ? "cursor-not-allowed border-[#E2E8F0] bg-[#F1F5F9] text-[#94A3B8] line-through decoration-1"
                        : paymentMethod === pm.code
                          ? "border-[#0F172A] bg-[#0F172A] text-white"
                          : "border-[#DCE3EE] bg-white text-[#475569] hover:bg-[#F8FAFC]",
                    )}
                  >
                    {pm.label}
                  </button>
                ))}
              </div>

              {paymentMethod === "TEMPO" && (
                <div className="mt-2 flex items-center justify-between gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-[12px]">
                  <span className="font-semibold text-[#92400E]">{tr("commerce.posDueDateLabel")}</span>
                  <input
                    type="date"
                    value={dueDate}
                    onChange={(e) => setDueDate(e.target.value)}
                    className="rounded-lg border border-[#FCD34D] bg-white px-2 py-1 font-mono text-[12px]"
                  />
                </div>
              )}
            </div>

            {/* Discount, MDR & Stock Toggle */}
            <div className="grid grid-cols-2 gap-2 text-[12px]">
              <div>
                <label className="mb-0.5 block text-[11px] font-semibold text-[#64748B]">{tr("commerce.posOrderDiscount")}</label>
                <input
                  type="number"
                  min={0}
                  value={orderDiscount || ""}
                  onChange={(e) => setOrderDiscount(Math.max(0, Number(e.target.value) || 0))}
                  placeholder="0"
                  className="h-8 w-full rounded-lg border border-[#DCE3EE] px-2.5 font-mono text-[12px]"
                />
              </div>
              <div>
                <div className="mb-0.5 flex items-center justify-between">
                  <label className="text-[11px] font-semibold text-[#64748B]">{tr("commerce.posMdrFee")}</label>
                  <button
                    type="button"
                    onClick={() => setAutoMdr((v) => !v)}
                    className="text-[10.5px] font-bold text-[#EA580C]"
                  >
                    {autoMdr ? "Auto %" : "Manual"}
                  </button>
                </div>
                <input
                  type="number"
                  min={0}
                  disabled={autoMdr}
                  value={totals.effFee || ""}
                  onChange={(e) => setPaymentFee(Math.max(0, Number(e.target.value) || 0))}
                  placeholder="0"
                  className="h-8 w-full rounded-lg border border-[#DCE3EE] px-2.5 font-mono text-[12px] disabled:bg-[#F8FAFC]"
                />
              </div>
            </div>

            <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[#EEF2F6] bg-[#F8FAFC] px-3 py-2 text-[12px]">
              <span className="font-semibold text-[#334155]">{tr("commerce.posDeductStockToggle")}</span>
              <input
                type="checkbox"
                checked={deductStock}
                onChange={(e) => setDeductStock(e.target.checked)}
                className="h-4 w-4 accent-[#EA580C]"
              />
            </label>

            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder={tr("commerce.posNotesPlaceholder")}
              className="h-8 w-full rounded-lg border border-[#DCE3EE] px-2.5 text-[12px]"
            />

            {/* Receipt Summary */}
            <div className="space-y-1.5 rounded-xl bg-[#0F172A] p-3.5 text-white">
              <div className="flex justify-between text-[12px] text-[#94A3B8]">
                <span>{tr("commerce.posSubtotal", { count: totals.units })}</span>
                <span className="font-mono tabular-nums">{formatIDR(totals.gross)}</span>
              </div>
              {totals.totalDisc > 0 && (
                <div className="flex justify-between text-[12px] text-[#FCA5A5]">
                  <span>{tr("commerce.posTotalDiscount")}</span>
                  <span className="font-mono tabular-nums">-{formatIDR(totals.totalDisc)}</span>
                </div>
              )}
              {totals.effFee > 0 && (
                <div className="flex justify-between text-[12px] text-[#FCD34D]">
                  <span>{tr("commerce.posMdrLine")}</span>
                  <span className="font-mono tabular-nums">-{formatIDR(totals.effFee)}</span>
                </div>
              )}
              <div className="flex items-baseline justify-between border-t border-white/15 pt-2">
                <span className="text-[13px] font-bold">{tr("commerce.posTotalDue")}</span>
                <span className="font-mono text-[20px] font-extrabold text-[#34D399] tabular-nums">
                  {formatIDR(totals.buyerPaid)}
                </span>
              </div>
              <div className="flex justify-between text-[11px] text-[#94A3B8]">
                <span>{tr("commerce.posEstGrossProfit")}</span>
                <span className="font-mono font-semibold text-white tabular-nums">
                  {formatIDR(totals.netProfitEst)}
                </span>
              </div>
            </div>

            <button
              type="button"
              disabled={cart.length === 0 || !storeId || checkoutMutation.isPending}
              onClick={() => checkoutMutation.mutate()}
              className="flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[#EA580C] text-[13.5px] font-bold text-white shadow-sm transition hover:bg-[#C2410C] disabled:cursor-not-allowed disabled:opacity-50"
            >
              <Calculator className="h-4 w-4" />
              <span>
                {checkoutMutation.isPending
                  ? tr("commerce.posSavingBtn")
                  : paymentMethod === "TEMPO"
                    ? tr("commerce.posSaveTempoBtn")
                    : tr("commerce.posCheckoutBtn")}
              </span>
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
