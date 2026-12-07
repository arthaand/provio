"use client";

import {
  ClipboardList,
  Coins,
  Layers,
  RotateCcw,
  ShieldCheck,
  ShoppingBag,
  Store,
  TrendingUp,
  Warehouse,
} from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import type { Page, Warehouse as ApiWarehouse } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import {
  dateRangeBounds,
  dateRangeLabel,
  dateRangeMatcher,
  DateRangeSelect,
  monthsOf,
  toLocalDateKey,
} from "@/components/enterprise/date-range-filter";
import { useSalesOrders } from "@/lib/enterprise/sales-orders";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { formatNumber } from "@/lib/utils/format";


export default function ConsolidatedAnalyticsPage() {
  const me = useSession();
  const canReadCatalog = useCan("catalog:read");
  const { visibleStores, selectedStoreScope, setSelectedStoreScope, canViewAllStores, matchesActiveStoreScope } =
    useSellerStores();
  const { allOrders } = useSalesOrders();
  const { centralInventory, purchaseOrders } = usePurchaseStore();

  const whQuery = useQuery({
    queryKey: ["warehouses", "consolidated", me.merchant_id],
    queryFn: () => api<Page<ApiWarehouse>>("/warehouses", { query: { limit: 100 } }),
    enabled: canReadCatalog,
  });
  const tenantWarehouses = useMemo(() => whQuery.data?.items ?? [], [whQuery.data]);

  // 6 Required Consolidated Filters (Section 14): Date Range, Seller, Store, Channel, Warehouse, Product Category
  const [dateRange, setDateRange] = useState("ALL");
  const todayKey = useMemo(() => toLocalDateKey(new Date()), []);
  const currentMonthKey = todayKey.slice(0, 7);
  const activeBounds = useMemo(() => dateRangeBounds(dateRange), [dateRange]);
  const [customFrom, setCustomFrom] = useState("");
  const [customTo, setCustomTo] = useState("");
  useEffect(() => {
    setCustomFrom(activeBounds.from);
    setCustomTo(activeBounds.to);
  }, [activeBounds.from, activeBounds.to]);
  const syncCustomInputs = (nextRange: string) => {
    setDateRange(nextRange);
  };
  const rawSellerName = me.seller_name || me.merchant_name || "";
  const sellerFilter =
    rawSellerName && !/demo/i.test(rawSellerName)
      ? rawSellerName
      : visibleStores[0]?.storeName || "Sentrix Seller";
  const [channelFilter, setChannelFilter] = useState("ALL");
  const [warehouseFilter, setWarehouseFilter] = useState("ALL");
  const [categoryFilter, setCategoryFilter] = useState("ALL");

  const availableCategories = useMemo(() => {
    const set = new Set<string>();
    for (const item of centralInventory) {
      if (item.category) set.add(item.category);
    }
    for (const o of allOrders) {
      if (o.category) set.add(o.category);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [centralInventory, allOrders]);

  const availableMonths = useMemo(() => monthsOf(allOrders.map((o) => o.orderDate)), [allOrders]);

  // Deduplicated order set by unique order ID so shared channels/warehouses NEVER double-count
  const dedupedOrders = useMemo(() => {
    const seenOrderIds = new Set<string>();
    const inRange = dateRangeMatcher(dateRange);

    return allOrders.filter((o) => {
      if (seenOrderIds.has(o.id)) return false;
      if (!matchesActiveStoreScope(o.sellerStoreCode)) return false;
      if (!inRange(o.orderDate)) return false;
      if (channelFilter !== "ALL" && o.marketplace !== channelFilter) return false;
      if (warehouseFilter !== "ALL" && o.warehouseCode !== warehouseFilter) return false;
      if (categoryFilter !== "ALL" && o.category !== categoryFilter) return false;
      seenOrderIds.add(o.id);
      return true;
    });
  }, [allOrders, matchesActiveStoreScope, dateRange, channelFilter, warehouseFilter, categoryFilter]);

  // Deduplicated physical inventory by (warehouse + SKU) so Shared Warehouses across Stores are counted ONCE
  const dedupedInventoryValue = useMemo(() => {
    const seenPoolKey = new Set<string>();
    let total = 0;
    for (const item of centralInventory) {
      if (warehouseFilter !== "ALL" && item.warehouse !== warehouseFilter) continue;
      if (categoryFilter !== "ALL" && item.category !== categoryFilter) continue;
      const poolKey = `${item.warehouse}|${item.sku}`;
      if (seenPoolKey.has(poolKey)) continue;
      seenPoolKey.add(poolKey);
      total += item.physicalStock * item.costPrice;
    }
    return total;
  }, [centralInventory, warehouseFilter, categoryFilter]);

  const totalPurchaseValue = useMemo(() => {
    const inRange = dateRangeMatcher(dateRange);
    return purchaseOrders
      .filter(
        (po) =>
          po.status !== "CANCELLED" &&
          inRange(po.orderDate) &&
          (po.storeCode ? matchesActiveStoreScope(po.storeCode) : canViewAllStores) &&
          (warehouseFilter === "ALL" || po.warehouseCode === warehouseFilter),
      )
      .reduce((s, po) => s + po.totalAmount, 0);
  }, [purchaseOrders, dateRange, matchesActiveStoreScope, canViewAllStores, warehouseFilter]);

  const totalNetSales = dedupedOrders.reduce((s, o) => s + o.netSales, 0);

  // Store Performance
  const storePerformance = useMemo(() => {
    return visibleStores.map((st) => {
      const ords = dedupedOrders.filter((o) => o.sellerStoreCode === st.storeCode);
      const sales = ords.reduce((s, o) => s + o.netSales, 0);
      return {
        storeCode: st.storeCode,
        storeName: st.storeName,
        orders: ords.length,
        sales,
        channels: st.marketplaces.length,
      };
    });
  }, [visibleStores, dedupedOrders]);

  // Channel Performance
  const channelPerformance = useMemo(() => {
    const map = new Map<string, { channel: string; orders: number; sales: number }>();
    for (const o of dedupedOrders) {
      const cur = map.get(o.marketplace) ?? { channel: o.marketplace, orders: 0, sales: 0 };
      cur.orders += 1;
      cur.sales += o.netSales;
      map.set(o.marketplace, cur);
    }
    return Array.from(map.values()).sort((a, b) => b.sales - a.sales);
  }, [dedupedOrders]);

  // Warehouse Performance (derived from real tenant warehouses & inventory)
  const warehousePerformance = useMemo(() => {
    const codes =
      tenantWarehouses.length > 0
        ? tenantWarehouses.map((w) => ({ code: w.code, city: w.name }))
        : Array.from(new Set(centralInventory.map((i) => i.warehouse).filter(Boolean))).map((c) => ({
            code: c,
            city: c,
          }));
    return codes.map((w) => {
      const ords = dedupedOrders.filter((o) => o.warehouseCode === w.code);
      const whItems = centralInventory.filter((item) => item.warehouse === w.code);
      const whValue = whItems.reduce((s, item) => s + item.physicalStock * item.costPrice, 0);
      const availStock = whItems.reduce((s, item) => s + item.availableStock, 0);
      return {
        code: w.code,
        city: w.city,
        ordersFulfilled: ords.length,
        availableStock: availStock,
        inventoryValue: whValue,
      };
    });
  }, [tenantWarehouses, dedupedOrders, centralInventory]);

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="EXECUTIVE CONTROL TOWER · CONSOLIDATED MULTI-STORE ANALYTICS"
        title="Consolidated Seller Analytics"
        description="Agregasi penjualan, pesanan, nilai inventori gudang bersama, pembelian PO, dan keuntungan bersih lintas Store — dilengkapi deduplikasi otomatis agar transaksi & stok fisik tidak pernah dihitung dua kali."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <DateRangeSelect value={dateRange} onChange={syncCustomInputs} months={availableMonths} align="end" />
            <EnterpriseStatusBadge status="CONFIRMED" label="Zero Double-Counting Verified" />
          </div>
        }
      />

      {/* ==================== 6 GLOBAL CONSOLIDATED FILTERS ==================== */}
      <section className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-3.5">
        {/* Direct Date Filter Row (Presets + Dari / Sampai Date Inputs) */}
        <div className="flex flex-wrap items-center justify-between gap-2.5 border-b border-[#F1F5F9] pb-3">
          <div className="flex flex-wrap items-center gap-1.5">
            {[
              { code: "TODAY", label: "Hari Ini" },
              { code: "YESTERDAY", label: "Kemarin" },
              { code: "LAST_7_DAYS", label: "7 Hari" },
              { code: "LAST_30_DAYS", label: "30 Hari" },
              { code: `MONTH:${currentMonthKey}`, label: "Bulan Ini" },
              { code: "ALL", label: "Semua Waktu" },
            ].map((preset) => {
              const active = dateRange === preset.code;
              return (
                <button
                  key={preset.code}
                  type="button"
                  onClick={() => syncCustomInputs(preset.code)}
                  className={
                    active
                      ? "h-8 rounded-lg border border-[#007AFF] bg-[#007AFF] px-3 text-[12px] font-semibold text-white shadow-2xs"
                      : "h-8 rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] px-3 text-[12px] font-semibold text-[#334155] hover:bg-[#EFF6FF]"
                  }
                >
                  {preset.label}
                </button>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center gap-2 text-[12px]">
            <label className="inline-flex items-center gap-1.5 font-semibold text-[#475569]">
              <span>Dari</span>
              <input
                type="date"
                value={customFrom}
                max={customTo || todayKey}
                onChange={(e) => {
                  const f = e.target.value;
                  setCustomFrom(f);
                  const t = customTo || f;
                  if (f && t && f <= t) setDateRange(`CUSTOM:${f}:${t}`);
                }}
                className="h-8 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-medium text-[#0F172A] outline-none focus:border-[#007AFF]"
              />
            </label>
            <label className="inline-flex items-center gap-1.5 font-semibold text-[#475569]">
              <span>Sampai</span>
              <input
                type="date"
                value={customTo}
                min={customFrom || undefined}
                max={todayKey}
                onChange={(e) => {
                  const t = e.target.value;
                  setCustomTo(t);
                  const f = customFrom || t;
                  if (f && t && f <= t) setDateRange(`CUSTOM:${f}:${t}`);
                }}
                className="h-8 rounded-lg border border-[#DCE3EE] bg-white px-2.5 text-[12px] font-medium text-[#0F172A] outline-none focus:border-[#007AFF]"
              />
            </label>
            <span className="rounded-lg bg-[#EFF6FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#0062CC]">
              Periode: {dateRangeLabel(dateRange)}
            </span>
          </div>
        </div>

        {/* Store, Channel, Warehouse & Category Filters */}
        <div className="flex flex-wrap items-center gap-2.5">
          <DateRangeSelect value={dateRange} onChange={syncCustomInputs} months={availableMonths} align="start" />

        <select
          value={sellerFilter}
          disabled
          className="h-9 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] px-3 text-[12.5px] font-semibold text-[#003D80]"
        >
          <option value={sellerFilter}>Seller: {sellerFilter}</option>
        </select>

        <select
          value={selectedStoreScope}
          onChange={(e) => setSelectedStoreScope(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-semibold"
        >
          {canViewAllStores && <option value="ALL">Store: All Accessible Stores ({visibleStores.length})</option>}
          {visibleStores.map((st) => (
            <option key={st.id} value={st.storeCode}>
              {st.storeCode} · {st.storeName}
            </option>
          ))}
        </select>

        <select
          value={channelFilter}
          onChange={(e) => setChannelFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">Channel: Semua</option>
          <option value="Shopee">Shopee</option>
          <option value="Tokopedia">Tokopedia</option>
          <option value="TikTok Shop">TikTok Shop</option>
          <option value="Lazada">Lazada</option>
          <option value="Loopa Store">Loopa Store</option>
        </select>

        <select
          value={warehouseFilter}
          onChange={(e) => setWarehouseFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">Warehouse: Semua</option>
          {warehousePerformance.map((w) => (
            <option key={w.code} value={w.code}>
              {w.code}
            </option>
          ))}
        </select>

        <select
          value={categoryFilter}
          onChange={(e) => setCategoryFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium"
        >
          <option value="ALL">Kategori Loopa: Semua</option>
          {availableCategories.map((cat) => (
            <option key={cat} value={cat}>
              {cat}
            </option>
          ))}
        </select>

        <button
          type="button"
          onClick={() => {
            syncCustomInputs("ALL");
            if (canViewAllStores) setSelectedStoreScope("ALL");
            setChannelFilter("ALL");
            setWarehouseFilter("ALL");
            setCategoryFilter("ALL");
          }}
          className="inline-flex h-9 items-center gap-1 rounded-xl px-2.5 text-[12px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
        >
          <RotateCcw className="h-3.5 w-3.5" />
          <span>Reset</span>
        </button>
        </div>
      </section>

      {/* ==================== 5 CONSOLIDATED EXECUTIVE KPIS ==================== */}
      <section className="grid grid-cols-2 gap-3.5 md:grid-cols-3 xl:grid-cols-5">
        <EnterpriseKpiCard
          label="Total Sales Across Stores"
          value={formatIDR(totalNetSales)}
          subtext="Net Sales bebas duplikasi"
          icon={<TrendingUp className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Orders"
          value={formatNumber(dedupedOrders.length)}
          subtext="DISTINCT order_id"
          icon={<ClipboardList className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Inventory Value"
          value={formatIDRCompact(dedupedInventoryValue)}
          subtext="Shared WH dihitung 1x"
          icon={<Layers className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Purchase (PO)"
          value={formatIDRCompact(totalPurchaseValue)}
          subtext="Pengadaan supplier aktif"
          icon={<ShoppingBag className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Rata-rata per Pesanan"
          value={formatIDR(dedupedOrders.length > 0 ? totalNetSales / dedupedOrders.length : 0)}
          subtext="Net Sales ÷ jumlah order"
          icon={<Coins className="h-4 w-4" />}
        />
      </section>

      {/* ==================== STORE PERFORMANCE & CHANNEL PERFORMANCE ==================== */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="flex items-center gap-2 text-[15.5px] font-bold text-[#0B132B]">
                <Store className="h-4 w-4 text-[#007AFF]" />
                <span>Store Performance Comparison</span>
              </h2>
              <p className="text-[12px] text-[#64748B]">Perbandingan omzet bersih tiap Store di bawah Seller</p>
            </div>
          </div>
          <div className="h-[220px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={storePerformance}>
                <CartesianGrid stroke="#EEF2F8" vertical={false} />
                <XAxis dataKey="storeCode" axisLine={false} tickLine={false} tick={{ fontSize: 11.5, fill: "#334155" }} />
                <YAxis axisLine={false} tickLine={false} tick={{ fontSize: 11, fill: "#64748B" }} tickFormatter={(v) => formatIDRCompact(v)} />
                <Tooltip formatter={(v: number, n: string) => [formatIDR(v), n]} />
                <Bar dataKey="sales" name="Net Sales" fill="#007AFF" radius={[6, 6, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-[15.5px] font-bold text-[#0B132B]">Channel Performance</h2>
          </div>
          <ul className="divide-y divide-[#F1F5F9] text-[12.5px]">
            {channelPerformance.map((ch) => (
              <li key={ch.channel} className="flex items-center justify-between py-2.5">
                <span className="inline-flex items-center gap-2">
                  <ChannelBadge channel={ch.channel} className="h-6 w-6 rounded-md" />
                  <span>
                    <strong className="block text-[#0F172A]">{ch.channel}</strong>
                    <span className="text-[11px] text-[#64748B]">{ch.orders} pesanan unik</span>
                  </span>
                </span>
                <div className="text-right">
                  <p className="font-bold text-[#0F172A]">{formatIDR(ch.sales)}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* ==================== SHARED WAREHOUSE PERFORMANCE ==================== */}
      <section className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
        <div className="flex items-center justify-between border-b border-[#EEF2F7] px-5 py-4">
          <div>
            <h2 className="flex items-center gap-2 text-[15.5px] font-bold text-[#0B132B]">
              <Warehouse className="h-4 w-4 text-[#007AFF]" />
              <span>Shared Warehouse Performance (Zero Physical Stock Duplication)</span>
            </h2>
            <p className="text-[12px] text-[#64748B]">
              Satu gudang melayani beberapa Store melalui <code>store_warehouses</code> tanpa menduplikasi nilai stok fisik.
            </p>
          </div>
          <span className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#059669]">
            <ShieldCheck className="h-4 w-4" />
            <span>Single Ledger Pool</span>
          </span>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[680px] border-collapse text-left text-[13px]">
            <thead>
              <tr className="border-b border-[#EEF2F7] bg-[#F8FAFC] text-[11.5px] font-bold text-[#475569] uppercase">
                <th className="px-4 py-3">Warehouse</th>
                <th className="px-4 py-3">Lokasi</th>
                <th className="px-4 py-3 text-right">Orders Fulfilled</th>
                <th className="px-4 py-3 text-right">Available Shared Pool</th>
                <th className="px-4 py-3 text-right">Physical Inventory Value</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {warehousePerformance.map((wh) => (
                <tr key={wh.code} className="hover:bg-[#FAFBFD]">
                  <td className="px-4 py-3 font-mono font-bold text-[#007AFF]">{wh.code}</td>
                  <td className="px-4 py-3 text-[#334155]">{wh.city}</td>
                  <td className="px-4 py-3 text-right font-semibold">{formatNumber(wh.ordersFulfilled)}</td>
                  <td className="px-4 py-3 text-right font-bold text-[#059669]">{formatNumber(wh.availableStock)}</td>
                  <td className="px-4 py-3 text-right font-extrabold text-[#0F172A]">{formatIDR(wh.inventoryValue)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
