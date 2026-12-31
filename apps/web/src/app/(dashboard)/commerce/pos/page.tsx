"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Calculator,
  CheckCircle2,
  Loader2,
  PackagePlus,
  Plus,
  Receipt,
  ScanBarcode,
  Search,
  ShoppingCart,
  User,
  Warehouse,
  X,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { posChannelOptions } from "@/features/commerce/pos-channels";
import { AutoMobilePageHero } from "@/components/enterprise/mobile-page-hero";
import { PosCartLine, PosThumb } from "@/features/commerce/pos-cart-line";
import { PosCatalogPager, usePaged } from "@/features/commerce/pos-mobile";
import { PosSavedTransactions } from "@/features/commerce/pos-saved-transactions";
import { PosSelect } from "@/features/commerce/pos-select";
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
  image_url: string;
};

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
  const [catalogName, setCatalogName] = useState("");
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
  const [lastReceipt, setLastReceipt] = useState<{
    invoice_no: string;
    buyer_paid_amount: number;
  } | null>(null);
  const [lastAddedKey, setLastAddedKey] = useState<string | null>(null);
  const [tab, setTab] = useState<"cashier" | "saved">("cashier");
  const flashTimer = useRef<number | null>(null);
  useEffect(
    () => () => {
      if (flashTimer.current) window.clearTimeout(flashTimer.current);
    },
    [],
  );

  // Switching store (header) changes the product data: start over with that store's catalog,
  // warehouse and an empty cart instead of carrying lines from the previous store.
  const [catalogStoreScope, setCatalogStoreScope] =
    useState(selectedStoreScope);
  if (catalogStoreScope !== selectedStoreScope) {
    setCatalogStoreScope(selectedStoreScope);
    setStoreId("");
    setWarehouseId("");
    setSearch("");
    setCatalogName("");
    setSelectedCategory("ALL");
    setCart([]);
    setLastReceipt(null);
  }

  const catalogQuery = useQuery({
    queryKey: [
      "provio-commerce-pos-catalog",
      me.user_id,
      selectedStoreScope,
      warehouseId,
      search,
    ],
    queryFn: () =>
      api<PosCatalogResponse>("/commerce/pos/catalog", {
        query: {
          warehouse_id: warehouseId || undefined,
          q: search.trim() || undefined,
        },
      }),
    enabled: selectedStoreScope !== "NONE",
    // Keep the list while searching or changing warehouse in the same store; a store switch starts empty
    // so the page shows the loading state instead of the previous store's products.
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey[2] === selectedStoreScope ? prev : undefined,
  });
  const catalogLoading = catalogQuery.isLoading;
  const channelOptions = posChannelOptions(t);
  const activeStoreName =
    activeStore?.storeName || activeStore?.storeCode || "";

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

  // Plain-text product name filter for the catalog grid (client-side, over the loaded catalog).
  const gridItems = useMemo(() => {
    const q = catalogName.trim().toLowerCase();
    if (!q) return filteredItems;
    return filteredItems.filter(
      (it) =>
        it.product_name.toLowerCase().includes(q) ||
        (it.variant_name || "").toLowerCase().includes(q),
    );
  }, [filteredItems, catalogName]);
  const catalogPage = usePaged(
    gridItems,
    12,
    [
      selectedStoreScope,
      warehouseId,
      selectedCategory,
      catalogName,
      search,
    ].join("|"),
  );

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
    const mdrDef =
      PAYMENT_METHODS.find((m) => m.code === paymentMethod)?.mdrPct ?? 0;
    const effFee = autoMdr
      ? Math.round((buyerPaid * mdrDef) / 100)
      : Math.max(0, paymentFee);
    const netProfitEst = buyerPaid - cogs - effFee;
    return { units, gross, totalDisc, buyerPaid, effFee, cogs, netProfitEst };
  }, [cart, orderDiscount, paymentMethod, autoMdr, paymentFee]);

  function flashCartLine(key: string) {
    setLastAddedKey(key);
    if (flashTimer.current) window.clearTimeout(flashTimer.current);
    flashTimer.current = window.setTimeout(() => setLastAddedKey(null), 1400);
    window.requestAnimationFrame(() => {
      document
        .getElementById(`pos-cart-${key}`)
        ?.scrollIntoView({ block: "nearest", behavior: "smooth" });
    });
  }

  function addCatalogItem(v: CatalogVariant) {
    flashCartLine(v.variant_id);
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
          image_url: v.image_url || "",
        },
      ];
    });
  }

  function addCustomItem() {
    const name = customName.trim();
    const price = Number(customPrice) || 0;
    if (!name || price <= 0) return;
    const key = `custom-${Date.now()}`;
    flashCartLine(key);
    setCart((prev) => [
      ...prev,
      {
        key,
        variant_id: "",
        sku: "CUSTOM-POS",
        product_name: name,
        variation_name: "",
        quantity: 1,
        unit_price: price,
        line_discount: 0,
        cost_price: 0,
        available_qty: null,
        image_url: "",
      },
    ]);
    setCustomName("");
    setCustomPrice("");
  }

  const checkoutMutation = useMutation({
    mutationFn: () =>
      api<{ id: string; invoice_no: string; buyer_paid_amount: number }>(
        "/commerce/offline-orders",
        {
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
        },
      ),
    onSuccess: (res) => {
      setLastReceipt({
        invoice_no: res.invoice_no,
        buyer_paid_amount: totals.buyerPaid,
      });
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
    <div className="space-y-3 md:space-y-4">
      <h1 className="sr-only">{tr("commerce.posTitle")}</h1>
      <AutoMobilePageHero title={tr("commerce.posTitle")} />

      <div
        role="tablist"
        aria-label={tr("commerce.posTitle")}
        className="inline-flex rounded-2xl border border-[#E6ECF5] bg-white p-1 shadow-xs"
      >
        {[
          {
            id: "cashier" as const,
            icon: Calculator,
            label: t("Kasir Cepat", "Quick Cashier"),
          },
          {
            id: "saved" as const,
            icon: Receipt,
            label: t("Transaksi Tersimpan", "Saved Transactions"),
          },
        ].map((tb) => (
          <button
            key={tb.id}
            type="button"
            role="tab"
            aria-selected={tab === tb.id}
            onClick={() => setTab(tb.id)}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-[12.5px] font-bold transition",
              tab === tb.id
                ? "bg-gradient-to-r from-[#F97316] to-[#EA580C] text-white shadow-sm"
                : "text-[#64748B] hover:bg-[#F8FAFC] hover:text-[#0F172A]",
            )}
          >
            <tb.icon className="h-4 w-4" />
            {tb.label}
            {tb.id === "cashier" && totals.units > 0 && (
              <span
                className={cn(
                  "rounded-full px-1.5 font-mono text-[10.5px]",
                  tab === tb.id
                    ? "bg-white/25 text-white"
                    : "bg-[#FFEDD5] text-[#C2410C]",
                )}
              >
                {totals.units}
              </span>
            )}
          </button>
        ))}
      </div>

      {tab === "saved" ? (
        <PosSavedTransactions />
      ) : (
        <>
          {lastReceipt && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[13px] text-[#065F46]">
              <div className="flex items-center gap-2 font-semibold">
                <CheckCircle2 className="h-4 w-4 text-[#059669]" />
                <span>
                  {t(
                    "Transaksi {invoice} tersimpan ({amount}). Stok gudang & PROViO Finance sudah diperbarui.",
                    "Transaction {invoice} saved ({amount}). Warehouse stock & PROViO Finance are updated.",
                    {
                      invoice: lastReceipt.invoice_no,
                      amount: formatIDR(lastReceipt.buyer_paid_amount),
                    },
                  )}
                </span>
              </div>
              <button
                type="button"
                onClick={() => setTab("saved")}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[#6EE7B7] bg-white px-3 py-1.5 text-[12px] font-bold text-[#047857] hover:bg-[#F0FDF4]"
              >
                <Receipt className="h-3.5 w-3.5" />
                {t("Lihat transaksi", "View transactions")}
              </button>
            </div>
          )}

          {checkoutMutation.isError && (
            <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] font-medium text-[#B91C1C]">
              {tr("commerce.posSaveError")}{" "}
              {errorMessage(checkoutMutation.error)}
            </div>
          )}

          <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
            {/* LEFT: SKU Catalog Browser */}
            <div className="space-y-3.5 max-md:hidden xl:col-span-7">
              {/* SKU Grid: desktop/tablet only. On mobile, products are added through the SKU search in the cart panel. */}
              <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs max-md:hidden">
                <div>
                  <div className="mb-3 flex flex-wrap gap-1.5">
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

                  <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-[14px] font-bold text-[#0F172A]">
                      {tr("commerce.posCatalogTitle", {
                        count: formatNumber(gridItems.length),
                      })}
                    </h2>
                    <div className="relative w-full sm:w-64">
                      <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                      <input
                        type="search"
                        value={catalogName}
                        onChange={(e) => setCatalogName(e.target.value)}
                        disabled={catalogLoading}
                        placeholder={t(
                          "Cari nama produk...",
                          "Search product name...",
                        )}
                        aria-label={t(
                          "Cari nama produk di katalog",
                          "Search product name in the catalog",
                        )}
                        className="h-8 w-full rounded-lg border border-[#DCE3EE] bg-[#F8FAFC] pr-7 pl-8 text-[12px] text-[#0F172A] focus:border-[#EA580C] focus:bg-white focus:outline-none disabled:cursor-wait"
                      />
                      {catalogName && (
                        <button
                          type="button"
                          onClick={() => setCatalogName("")}
                          aria-label={t("Hapus pencarian", "Clear search")}
                          className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded p-0.5 text-[#94A3B8] hover:bg-[#E2E8F0] hover:text-[#334155]"
                        >
                          <X className="h-3.5 w-3.5" />
                        </button>
                      )}
                    </div>
                  </div>

                  {catalogLoading ? (
                    <div
                      role="status"
                      aria-label={t("Memuat produk", "Loading products")}
                      className="grid max-h-[500px] grid-cols-1 gap-2.5 overflow-hidden pr-1 sm:grid-cols-2"
                    >
                      {Array.from({ length: 6 }, (_, i) => (
                        <div
                          key={i}
                          className="animate-pulse rounded-xl border border-[#EEF2F6] bg-[#FAFBFD] p-3"
                        >
                          <div className="flex items-start gap-2.5">
                            <div className="h-12 w-12 shrink-0 rounded-lg bg-[#E2E8F0]" />
                            <div className="flex-1 space-y-2">
                              <div className="h-2.5 w-1/3 rounded bg-[#E2E8F0]" />
                              <div className="h-3 w-4/5 rounded bg-[#E2E8F0]" />
                              <div className="h-2.5 w-1/2 rounded bg-[#E2E8F0]" />
                            </div>
                          </div>
                          <div className="mt-3 h-6 rounded bg-[#EEF2F6]" />
                        </div>
                      ))}
                    </div>
                  ) : catalogQuery.isError ? (
                    <div className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 py-4 text-center text-[12px] font-medium text-[#B91C1C]">
                      {t(
                        "Katalog gagal dimuat:",
                        "Could not load the catalog:",
                      )}{" "}
                      {errorMessage(catalogQuery.error)}
                    </div>
                  ) : gridItems.length === 0 ? (
                    <div className="rounded-xl border border-dashed border-[#DCE3EE] px-3 py-8 text-center text-[12px] text-[#64748B]">
                      {catalogName.trim()
                        ? t(
                            'Tidak ada produk bernama "{q}" di katalog ini.',
                            'No product named "{q}" in this catalog.',
                            { q: catalogName.trim() },
                          )
                        : search.trim()
                          ? t(
                              "SKU atau produk tidak ditemukan.",
                              "No SKU or product found.",
                            )
                          : t(
                              "Belum ada produk untuk toko ini.",
                              "This store has no products yet.",
                            )}
                    </div>
                  ) : (
                    <>
                      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                        {catalogPage.slice.map((it) => {
                          const inCart = cart.find(
                            (c) => c.variant_id === it.variant_id,
                          );
                          return (
                            <button
                              key={it.variant_id}
                              type="button"
                              onClick={() => addCatalogItem(it)}
                              className={cn(
                                "flex flex-col justify-between rounded-xl border p-3 text-left transition hover:border-[#EA580C]",
                                inCart
                                  ? "border-[#EA580C] bg-[#FFF7ED]/50"
                                  : "border-[#EEF2F6] bg-[#FAFBFD] hover:bg-white",
                              )}
                            >
                              <div className="flex items-start gap-2.5">
                                <PosThumb
                                  src={it.image_url}
                                  alt={it.product_name}
                                  className="h-12 w-12 rounded-lg"
                                />
                                <div className="min-w-0 flex-1">
                                  <div className="flex items-start justify-between gap-2">
                                    <span className="truncate font-mono text-[11px] font-bold text-[#64748B]">
                                      {it.sku}
                                    </span>
                                    <span
                                      className={cn(
                                        "shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10.5px] font-bold",
                                        it.available_qty > 0
                                          ? "bg-[#ECFDF5] text-[#059669]"
                                          : "bg-[#FEF2F2] text-[#DC2626]",
                                      )}
                                    >
                                      {tr("commerce.posStock")}:{" "}
                                      {formatNumber(it.available_qty)}
                                    </span>
                                  </div>
                                  <p className="mt-1 line-clamp-2 text-[12.5px] font-bold text-[#0F172A]">
                                    {it.product_name}
                                  </p>
                                  {it.variant_name &&
                                    it.variant_name !== "Default" && (
                                      <p className="truncate text-[11px] text-[#64748B]">
                                        {it.variant_name}
                                      </p>
                                    )}
                                </div>
                              </div>
                              <div className="mt-2.5 flex items-center justify-between border-t border-[#EEF2F6] pt-2">
                                <div>
                                  <p className="font-mono text-[13px] font-extrabold text-[#0F172A] tabular-nums">
                                    {it.selling_price > 0
                                      ? formatIDR(it.selling_price)
                                      : tr("commerce.posSetPrice")}
                                  </p>
                                  <p className="font-mono text-[10.5px] text-[#94A3B8]">
                                    HPP {formatIDR(it.cost_price)}
                                  </p>
                                </div>
                                <span className="inline-flex h-7 items-center gap-1 rounded-lg bg-[#EA580C] px-2 text-[11px] font-bold text-white">
                                  <Plus className="h-3.5 w-3.5" />
                                  {inCart
                                    ? `${inCart.quantity}x`
                                    : tr("commerce.posAdd")}
                                </span>
                              </div>
                            </button>
                          );
                        })}
                      </div>
                      <PosCatalogPager
                        page={catalogPage.page}
                        pages={catalogPage.pages}
                        from={catalogPage.from}
                        to={catalogPage.to}
                        total={catalogPage.total}
                        onPage={catalogPage.setPage}
                      />
                    </>
                  )}
                </div>
              </div>
            </div>

            {/* RIGHT: POS Cart & Checkout Panel */}
            <div className="xl:col-span-5">
              <div className="sticky top-4 space-y-3.5 rounded-2xl border border-[#E6ECF5] bg-white p-4 shadow-xs">
                <div className="flex items-center justify-between border-b border-[#F1F5F9] pb-3">
                  <div className="flex items-center gap-2.5">
                    <span className="relative flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-[#FB923C] to-[#EA580C] text-white shadow-sm">
                      <ShoppingCart className="h-4 w-4" />
                      {totals.units > 0 && (
                        <span className="absolute -top-1.5 -right-1.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-[#0F172A] px-1 font-mono text-[10px] font-bold text-white ring-2 ring-white">
                          {totals.units > 99 ? "99+" : totals.units}
                        </span>
                      )}
                    </span>
                    <div>
                      <h2 className="text-[14.5px] leading-tight font-bold text-[#0F172A]">
                        {tr("commerce.posCartTitle", { count: totals.units })}
                      </h2>
                      {cart.length > 0 && (
                        <p className="text-[11px] text-[#64748B]">
                          {t("{n} produk · {total}", "{n} products · {total}", {
                            n: cart.length,
                            total: formatIDR(totals.buyerPaid),
                          })}
                        </p>
                      )}
                    </div>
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

                {/* Offline sales channel */}
                <PosSelect
                  label={tr("commerce.posSubChannelLabel")}
                  value={subChannel}
                  onChange={setSubChannel}
                  options={channelOptions}
                  placeholder={t("Pilih kanal", "Choose a channel")}
                />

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

                {/* Add items: SKU search + non-catalog item */}
                <div className="space-y-2.5 rounded-2xl border border-[#BAE6FD] bg-gradient-to-br from-[#F0F9FF] to-white p-3">
                  <label
                    htmlFor="pos-sku-search"
                    className="flex items-center gap-1.5 text-[11.5px] font-bold tracking-wide text-[#0369A1] uppercase"
                  >
                    <ScanBarcode className="h-4 w-4" />
                    {t("Cari & tambah produk", "Find & add products")}
                  </label>
                  {catalogLoading && (
                    <div
                      role="status"
                      className="flex items-center gap-1.5 rounded-xl bg-[#F0F9FF] px-3 py-2 text-[11.5px] font-semibold text-[#0369A1]"
                    >
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                      <span>
                        {activeStoreName
                          ? t(
                              "Memuat produk {store}...",
                              "Loading {store} products...",
                              { store: activeStoreName },
                            )
                          : t("Memuat produk...", "Loading products...")}
                      </span>
                    </div>
                  )}
                  <div className="flex flex-col gap-2.5 sm:flex-row">
                    <div className="relative flex-1">
                      <Search className="pointer-events-none absolute top-1/2 left-3.5 h-5 w-5 -translate-y-1/2 text-[#0284C7]" />
                      {catalogQuery.isFetching && !catalogLoading ? (
                        <Loader2
                          className="pointer-events-none absolute top-1/2 right-3.5 h-4 w-4 -translate-y-1/2 animate-spin text-[#0284C7]"
                          aria-label={t(
                            "Memperbarui katalog",
                            "Updating catalog",
                          )}
                        />
                      ) : (
                        <kbd className="pointer-events-none absolute top-1/2 right-3 hidden -translate-y-1/2 rounded-md border border-[#BAE6FD] bg-white px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-[#0369A1] sm:block">
                          Enter ↵
                        </kbd>
                      )}
                      <input
                        id="pos-sku-search"
                        type="text"
                        value={search}
                        disabled={catalogLoading}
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
                            setHighlightIdx((i) =>
                              Math.min(i + 1, list.length - 1),
                            );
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
                        className="h-11 w-full rounded-xl border-2 border-[#7DD3FC] bg-white pr-20 pl-11 text-[13.5px] font-medium text-[#0F172A] shadow-sm transition placeholder:text-[#94A3B8] hover:border-[#38BDF8] focus:border-[#0284C7] focus:ring-4 focus:ring-[#0284C7]/15 focus:outline-none disabled:cursor-wait disabled:border-[#E2E8F0] disabled:bg-[#F8FAFC]"
                      />
                      {searchOpen && search.trim().length > 0 && (
                        <div
                          role="listbox"
                          className="absolute top-[calc(100%+6px)] right-0 left-0 z-40 max-h-80 overflow-y-auto rounded-2xl border border-[#DCE3EE] bg-white p-1.5 shadow-xl"
                        >
                          {catalogQuery.isFetching &&
                          filteredItems.length === 0 ? (
                            <div className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                              {t("Mencari SKU...", "Searching SKUs...")}
                            </div>
                          ) : filteredItems.length === 0 ? (
                            <div className="px-3 py-4 text-center text-[12px] text-[#64748B]">
                              {t(
                                "SKU atau produk tidak ditemukan.",
                                "No SKU or product found.",
                              )}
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
                                  idx === highlightIdx
                                    ? "bg-[#FFF7ED]"
                                    : "hover:bg-[#F8FAFC]",
                                )}
                              >
                                <PosThumb
                                  src={it.image_url}
                                  alt={it.product_name}
                                  className="h-10 w-10 rounded-lg"
                                />
                                <div className="min-w-0 flex-1">
                                  <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">
                                    {it.product_name}
                                  </p>
                                  <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[#64748B]">
                                    <span className="rounded bg-[#F1F5F9] px-1.5 py-0.5 font-mono text-[10.5px] font-semibold text-[#334155]">
                                      {it.sku}
                                    </span>
                                    {it.variant_name &&
                                      it.variant_name !== "Default" && (
                                        <span className="truncate">
                                          {it.variant_name}
                                        </span>
                                      )}
                                  </div>
                                </div>
                                <div className="shrink-0 text-right">
                                  <p className="font-mono text-[12px] font-bold text-[#0F172A] tabular-nums">
                                    {it.selling_price > 0
                                      ? formatIDR(it.selling_price)
                                      : tr("commerce.posSetPrice")}
                                  </p>
                                  <p
                                    className={cn(
                                      "text-[10.5px] font-semibold tabular-nums",
                                      it.available_qty > 0
                                        ? "text-[#059669]"
                                        : "text-[#DC2626]",
                                    )}
                                  >
                                    {tr("commerce.posStock")}:{" "}
                                    {formatNumber(it.available_qty)}
                                  </p>
                                </div>
                              </button>
                            ))
                          )}
                        </div>
                      )}
                    </div>
                  </div>
                  {/* Quick Custom Item */}
                  <div>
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

                {/* Cart Lines */}
                <div className="max-h-[340px] space-y-2 overflow-y-auto pr-1">
                  {cart.length === 0 ? (
                    <div className="flex flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-[#CBD5E1] bg-[#FAFBFD] px-4 py-8 text-center">
                      <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[#FFF7ED] text-[#EA580C]">
                        <ShoppingCart className="h-5 w-5" />
                      </span>
                      <p className="text-[12.5px] font-semibold text-[#334155]">
                        {tr("commerce.posEmptyCart")}
                      </p>
                      <p className="text-[11px] text-[#94A3B8]">
                        {t(
                          "Cari SKU atau klik produk di katalog.",
                          "Search a SKU or click a product in the catalog.",
                        )}
                      </p>
                    </div>
                  ) : (
                    cart.map((ln, idx) => (
                      <PosCartLine
                        key={ln.key}
                        line={ln}
                        highlighted={lastAddedKey === ln.key}
                        onQuantity={(qty) =>
                          setCart((prev) =>
                            prev.map((x, i) =>
                              i === idx ? { ...x, quantity: qty } : x,
                            ),
                          )
                        }
                        onPrice={(price) =>
                          setCart((prev) =>
                            prev.map((x, i) =>
                              i === idx ? { ...x, unit_price: price } : x,
                            ),
                          )
                        }
                        onRemove={() =>
                          setCart((prev) => prev.filter((_, i) => i !== idx))
                        }
                      />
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
                        title={
                          pm.disabled
                            ? t("Belum tersedia", "Not available yet")
                            : undefined
                        }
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
                              ? "border-[#0284C7] bg-[#0284C7] text-white shadow-sm"
                              : "border-[#DCE3EE] bg-white text-[#475569] hover:bg-[#F8FAFC]",
                        )}
                      >
                        {pm.label}
                      </button>
                    ))}
                  </div>

                  {paymentMethod === "TEMPO" && (
                    <div className="mt-2 flex items-center justify-between gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-3 py-2 text-[12px]">
                      <span className="font-semibold text-[#92400E]">
                        {tr("commerce.posDueDateLabel")}
                      </span>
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
                    <label className="mb-0.5 block text-[11px] font-semibold text-[#64748B]">
                      {tr("commerce.posOrderDiscount")}
                    </label>
                    <input
                      type="number"
                      min={0}
                      value={orderDiscount || ""}
                      onChange={(e) =>
                        setOrderDiscount(
                          Math.max(0, Number(e.target.value) || 0),
                        )
                      }
                      placeholder="0"
                      className="h-8 w-full rounded-lg border border-[#DCE3EE] px-2.5 font-mono text-[12px]"
                    />
                  </div>
                  <div>
                    <div className="mb-0.5 flex items-center justify-between">
                      <label className="text-[11px] font-semibold text-[#64748B]">
                        {tr("commerce.posMdrFee")}
                      </label>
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
                      onChange={(e) =>
                        setPaymentFee(Math.max(0, Number(e.target.value) || 0))
                      }
                      placeholder="0"
                      className="h-8 w-full rounded-lg border border-[#DCE3EE] px-2.5 font-mono text-[12px] disabled:bg-[#F8FAFC]"
                    />
                  </div>
                </div>

                <label className="flex cursor-pointer items-center justify-between rounded-xl border border-[#EEF2F6] bg-[#F8FAFC] px-3 py-2 text-[12px]">
                  <span className="font-semibold text-[#334155]">
                    {tr("commerce.posDeductStockToggle")}
                  </span>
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
                <div className="space-y-1.5 rounded-2xl bg-gradient-to-br from-[#1E40AF] via-[#2563EB] to-[#1D4ED8] p-4 text-white shadow-lg shadow-blue-600/25">
                  <div className="flex justify-between text-[12px] text-[#DBEAFE]">
                    <span>
                      {tr("commerce.posSubtotal", { count: totals.units })}
                    </span>
                    <span className="font-mono tabular-nums">
                      {formatIDR(totals.gross)}
                    </span>
                  </div>
                  {totals.totalDisc > 0 && (
                    <div className="flex justify-between text-[12px] text-[#FECACA]">
                      <span>{tr("commerce.posTotalDiscount")}</span>
                      <span className="font-mono tabular-nums">
                        -{formatIDR(totals.totalDisc)}
                      </span>
                    </div>
                  )}
                  {totals.effFee > 0 && (
                    <div className="flex justify-between text-[12px] text-[#FDE68A]">
                      <span>{tr("commerce.posMdrLine")}</span>
                      <span className="font-mono tabular-nums">
                        -{formatIDR(totals.effFee)}
                      </span>
                    </div>
                  )}
                  <div className="flex items-baseline justify-between border-t border-white/25 pt-2">
                    <span className="text-[13px] font-bold">
                      {tr("commerce.posTotalDue")}
                    </span>
                    <span className="font-mono text-[22px] font-extrabold text-white tabular-nums">
                      {formatIDR(totals.buyerPaid)}
                    </span>
                  </div>
                  <div className="flex justify-between text-[11px] text-[#BFDBFE]">
                    <span>{tr("commerce.posEstGrossProfit")}</span>
                    <span className="font-mono font-semibold text-white tabular-nums">
                      {formatIDR(totals.netProfitEst)}
                    </span>
                  </div>
                </div>

                {/* One warehouse: it is picked automatically, so the picker is not shown. */}
                {(catalogLoading || warehouses.length !== 1) && (
                  <PosSelect
                    label={tr("commerce.posWarehouse")}
                    labelIcon={Warehouse}
                    accent="sky"
                    value={warehouseId}
                    onChange={setWarehouseId}
                    options={warehouses.map((w) => ({
                      value: w.id,
                      label: w.name,
                      description: w.code,
                      icon: Warehouse,
                    }))}
                    loading={catalogLoading}
                    placeholder={
                      catalogLoading
                        ? t("Memuat gudang...", "Loading warehouses...")
                        : t("Belum ada gudang aktif", "No active warehouse yet")
                    }
                  />
                )}

                <button
                  type="button"
                  disabled={
                    cart.length === 0 ||
                    !storeId ||
                    !warehouseId ||
                    checkoutMutation.isPending
                  }
                  onClick={() => checkoutMutation.mutate()}
                  className="flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-[#F97316] to-[#EA580C] text-[14px] font-bold text-white shadow-md shadow-orange-500/20 transition hover:from-[#EA580C] hover:to-[#C2410C] active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-50 disabled:shadow-none"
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
        </>
      )}
    </div>
  );
}
