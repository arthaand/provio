"use client";

import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArchiveX,
  ArrowRight,
  Boxes,
  Coins,
  Download,
  Layers,
  Lock,
  Package,
  PackageCheck,
  RotateCcw,
  ShoppingCart,
  Tag,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  DetailDrawer,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import type { Dashboard } from "@/lib/api/types";
import {
  formatIDR,
  formatIDRCompact,
  type MasterSkuRecord,
} from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { formatNumber } from "@/lib/utils/format";

const CHANNEL_COLORS = ["#007AFF", "#0EA5E9", "#007AFF", "#6366F1", "#10B981", "#F59E0B", "#64748B"];

export function DashboardView() {
  const { centralInventory, masterProductsCount } = usePurchaseStore();
  const {
    activeStore,
    visibleStores,
    canViewAllStores,
    effectiveInventoryMode,
    sellerInventoryMode,
    setSellerInventoryMode,
    resolveStoreForAccountName,
  } = useSellerStores();

  // 6 Global Filters (Section 4)
  const [dateRange, setDateRange] = useState<"7d" | "30d" | "90d">("7d");
  const [warehouseFilter, setWarehouseFilter] = useState("ALL");
  const [channelFilter, setChannelFilter] = useState("ALL");
  const [categoryFilter, setCategoryFilter] = useState("ALL");
  const [brandFilter, setBrandFilter] = useState("ALL");
  const [statusFilter, setStatusFilter] = useState("ALL");
  const [selectedSku, setSelectedSku] = useState<MasterSkuRecord | null>(null);

  const dashQuery = useQuery({
    queryKey: ["dashboard"],
    queryFn: () => api<Dashboard>("/dashboard"),
    refetchInterval: 30_000,
  });

  const availableWarehouses = useMemo(
    () => Array.from(new Set(centralInventory.map((s) => s.warehouse).filter((w) => w && w !== "—"))),
    [centralInventory],
  );
  const availableChannels = useMemo(
    () => Array.from(new Set(centralInventory.flatMap((s) => s.mappings.map((m) => m.channel)))),
    [centralInventory],
  );

  const filteredSkus = useMemo(() => {
    const visibleCodes = new Set(visibleStores.map((vs) => vs.storeCode));
    return centralInventory.filter((s) => {
      const ownerCode = resolveStoreForAccountName(s.mappings[0]?.storeName ?? "", s.sku).storeCode;
      // Restricted staff only see SKUs belonging to their permitted Stores
      if (!canViewAllStores && !visibleCodes.has(ownerCode)) return false;
      // When BY_STORE_WAREHOUSE is active (or a specific Store is selected in Store+WH mode), scope by Store
      if (effectiveInventoryMode === "BY_STORE_WAREHOUSE" && activeStore && ownerCode !== activeStore.storeCode) {
        return false;
      }
      if (warehouseFilter !== "ALL" && s.warehouse !== warehouseFilter) return false;
      if (categoryFilter !== "ALL" && s.category !== categoryFilter) return false;
      if (brandFilter !== "ALL" && s.brand !== brandFilter) return false;
      if (statusFilter !== "ALL" && s.status !== statusFilter) return false;
      if (channelFilter !== "ALL" && !s.mappings.some((m) => m.channel === channelFilter)) return false;
      return true;
    });
  }, [
    centralInventory,
    visibleStores,
    canViewAllStores,
    effectiveInventoryMode,
    activeStore,
    resolveStoreForAccountName,
    warehouseFilter,
    categoryFilter,
    brandFilter,
    statusFilter,
    channelFilter,
  ]);

  const isUnfiltered =
    canViewAllStores &&
    !(effectiveInventoryMode === "BY_STORE_WAREHOUSE" && activeStore) &&
    warehouseFilter === "ALL" &&
    channelFilter === "ALL" &&
    categoryFilter === "ALL" &&
    brandFilter === "ALL" &&
    statusFilter === "ALL";

  const distinctFilteredProducts = useMemo(
    () => new Set(filteredSkus.map((s) => s.productName)).size,
    [filteredSkus],
  );
  const totalProducts = isUnfiltered && masterProductsCount > 0 ? masterProductsCount : distinctFilteredProducts;
  const totalSkus = filteredSkus.length;
  const physicalStock = filteredSkus.reduce((s, x) => s + x.physicalStock, 0);
  const availableStock = filteredSkus.reduce((s, x) => s + x.availableStock, 0);
  const reservedStock = filteredSkus.reduce((s, x) => s + x.reservedStock, 0);
  const incomingStock = filteredSkus.reduce((s, x) => s + x.incomingStock, 0);
  const damagedStock = filteredSkus.reduce((s, x) => s + x.damagedStock, 0);
  const cogsValue = filteredSkus.reduce((s, x) => s + x.physicalStock * x.costPrice, 0);
  const retailValue = filteredSkus.reduce((s, x) => s + x.physicalStock * x.sellingPrice, 0);
  const totalValue = cogsValue > 0 ? cogsValue : retailValue;
  const lowStockItems = filteredSkus.filter((x) => x.status === "LOW_STOCK").length;
  const outOfStockItems = filteredSkus.filter((x) => x.status === "OUT_OF_STOCK").length;

  // Channel distribution from filtered SKUs
  const channelDist = useMemo(() => {
    const map = new Map<string, number>();
    filteredSkus.forEach((s) => {
      s.mappings.forEach((m) => {
        if (channelFilter !== "ALL" && m.channel !== channelFilter) return;
        map.set(m.channel, (map.get(m.channel) ?? 0) + m.allocatedQty);
      });
    });
    return Array.from(map.entries())
      .map(([name, qty], i) => ({ name, qty, color: CHANNEL_COLORS[i % CHANNEL_COLORS.length] }))
      .sort((a, b) => b.qty - a.qty);
  }, [filteredSkus, channelFilter]);

  // Warehouse distribution
  const warehouseDist = useMemo(() => {
    const byWh = new Map<string, { code: string; available: number; reserved: number }>();
    filteredSkus.forEach((s) => {
      const wh = s.warehouse || "WH-UTAMA";
      const cur = byWh.get(wh) ?? { code: wh, available: 0, reserved: 0 };
      cur.available += s.availableStock;
      cur.reserved += s.reservedStock;
      byWh.set(wh, cur);
    });
    return Array.from(byWh.values());
  }, [filteredSkus]);

  const valueTrendData = useMemo(() => {
    if (totalValue <= 0) return [];
    return [{ label: dateRange.toUpperCase(), valueM: Number((totalValue / 1_000_000_000).toFixed(3)) }];
  }, [totalValue, dateRange]);

  const turnoverByCat = useMemo(() => {
    const byCat = new Map<string, { sum: number; cnt: number }>();
    filteredSkus.forEach((s) => {
      const cur = byCat.get(s.category) ?? { sum: 0, cnt: 0 };
      cur.sum += s.turnoverRatio;
      cur.cnt += 1;
      byCat.set(s.category, cur);
    });
    return Array.from(byCat.entries()).map(([category, v]) => ({
      category,
      turnover: v.cnt > 0 ? Number((v.sum / v.cnt).toFixed(1)) : 0,
    }));
  }, [filteredSkus]);

  const topSelling = useMemo(
    () => [...filteredSkus].sort((a, b) => b.dailyVelocity - a.dailyVelocity).slice(0, 5),
    [filteredSkus],
  );
  const slowMoving = useMemo(
    () => filteredSkus.filter((s) => s.dailyVelocity < 15 && s.daysWithoutSale < 120).slice(0, 4),
    [filteredSkus],
  );
  const deadStock = useMemo(
    () => filteredSkus.filter((s) => s.daysWithoutSale >= 90),
    [filteredSkus],
  );

  function exportSummaryCSV() {
    const rows = filteredSkus
      .map((s) =>
        [
          s.sku,
          s.productName,
          s.category,
          s.brand,
          s.physicalStock,
          s.availableStock,
          s.reservedStock,
          s.costPrice,
          s.warehouse,
          s.status,
        ]
          .map((v) => escapeCsvCell(v))
          .join(","),
      )
      .join("\n");
    const csv = `"SKU","Product Name","Category","Brand","Physical","Available","Reserved","Cost Price","Warehouse","Status"\n${rows}`;
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "sentrix-inventory-overview.csv";
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · CONTROL CENTER"
        title="Inventory Overview"
        description="Single Source of Truth persediaan omnichannel real-time lintas marketplace, toko online, dan gudang."
        actions={
          <>
            <button
              type="button"
              onClick={exportSummaryCSV}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <Download className="h-3.5 w-3.5" />
              <span>Export Executive CSV</span>
            </button>
            <Link
              href="/synchronization"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white shadow-xs hover:bg-[#0062CC]"
            >
              <span>Sync All Channels</span>
            </Link>
          </>
        }
      />

      {/* ==================== SELLER INVENTORY GOVERNANCE MODE BAR ==================== */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-[#CCE4FF] bg-[#F8FAFF] px-4 py-2.5 text-[12.5px]">
        <div className="flex flex-wrap items-center gap-2 text-[#003D80]">
          <span className="font-bold">Konfigurasi Inventory Seller:</span>
          <span className="rounded-md bg-white px-2.5 py-0.5 font-semibold text-[#007AFF] ring-1 ring-[#B3D7FF]">
            {effectiveInventoryMode === "CENTRALIZED"
              ? "Terpusat (Shared Pool Lintas Store Seller)"
              : `Berdasarkan Store & Warehouse${activeStore ? ` · ${activeStore.storeCode}` : ""}`}
          </span>
        </div>
        <div className="inline-flex rounded-xl border border-[#CBD5E1] bg-white p-0.5 text-[11.5px]">
          <button
            type="button"
            onClick={() => setSellerInventoryMode("CENTRALIZED")}
            className={
              sellerInventoryMode === "CENTRALIZED"
                ? "rounded-lg bg-[#007AFF] px-2.5 py-1 font-bold text-white"
                : "px-2.5 py-1 font-semibold text-[#475569]"
            }
          >
            Terpusat
          </button>
          <button
            type="button"
            onClick={() => setSellerInventoryMode("BY_STORE_WAREHOUSE")}
            className={
              sellerInventoryMode === "BY_STORE_WAREHOUSE"
                ? "rounded-lg bg-[#007AFF] px-2.5 py-1 font-bold text-white"
                : "px-2.5 py-1 font-semibold text-[#475569]"
            }
          >
            Per Store & WH
          </button>
        </div>
      </div>

      {/* ==================== 6 GLOBAL FILTERS ==================== */}
      <section
        aria-label="Filter global inventori"
        className="flex flex-wrap items-center gap-2.5 rounded-2xl border border-[#E6ECF5] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.02)]"
      >
        <select
          aria-label="Date Range"
          value={dateRange}
          onChange={(e) => setDateRange(e.target.value as "7d" | "30d" | "90d")}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-[#FAFBFD] px-3 text-[12.5px] font-semibold text-[#0F172A]"
        >
          <option value="7d">Rentang: 7 Hari Terakhir</option>
          <option value="30d">Rentang: 30 Hari Terakhir</option>
          <option value="90d">Rentang: 90 Hari Terakhir</option>
        </select>

        <select
          aria-label="Warehouse"
          value={warehouseFilter}
          onChange={(e) => setWarehouseFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium text-[#334155]"
        >
          <option value="ALL">Gudang: Semua ({availableWarehouses.length})</option>
          {availableWarehouses.map((code) => (
            <option key={code} value={code}>
              {code}
            </option>
          ))}
        </select>

        <select
          aria-label="Channel"
          value={channelFilter}
          onChange={(e) => setChannelFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium text-[#334155]"
        >
          <option value="ALL">Channel: Semua ({availableChannels.length})</option>
          {availableChannels.map((ch) => (
            <option key={ch} value={ch}>
              {ch}
            </option>
          ))}
        </select>

        <select
          aria-label="Category"
          value={categoryFilter}
          onChange={(e) => setCategoryFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium text-[#334155]"
        >
          <option value="ALL">Kategori: Semua</option>
          <option value="Apparel">Apparel</option>
          <option value="Electronics">Electronics</option>
          <option value="Beauty & Care">Beauty & Care</option>
          <option value="Footwear">Footwear</option>
          <option value="Home Living">Home Living</option>
        </select>

        <select
          aria-label="Brand"
          value={brandFilter}
          onChange={(e) => setBrandFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium text-[#334155]"
        >
          <option value="ALL">Brand: Semua</option>
          {Array.from(new Set(centralInventory.map((s) => s.brand).filter((b) => b && b !== "—"))).map((b) => (
            <option key={b} value={b}>
              {b}
            </option>
          ))}
        </select>

        <select
          aria-label="SKU Status"
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="h-9 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] font-medium text-[#334155]"
        >
          <option value="ALL">Status SKU: Semua</option>
          <option value="ACTIVE">Active</option>
          <option value="LOW_STOCK">Low Stock</option>
          <option value="OUT_OF_STOCK">Out of Stock</option>
        </select>

        {!isUnfiltered && (
          <button
            type="button"
            onClick={() => {
              setWarehouseFilter("ALL");
              setChannelFilter("ALL");
              setCategoryFilter("ALL");
              setBrandFilter("ALL");
              setStatusFilter("ALL");
            }}
            className="inline-flex h-9 items-center gap-1 rounded-xl px-3 text-[12px] font-semibold text-[#007AFF] hover:bg-[#E6F2FF]"
          >
            <RotateCcw className="h-3.5 w-3.5" />
            <span>Reset Filter</span>
          </button>
        )}
      </section>

      {/* ==================== 10 ENTERPRISE KPI CARDS ==================== */}
      <section aria-label="10 KPI Utama Inventori" className="grid grid-cols-2 gap-3.5 md:grid-cols-3 xl:grid-cols-5">
        <EnterpriseKpiCard
          label="Total Products"
          value={formatNumber(totalProducts)}
          subtext="Master katalog aktif"
          icon={<Tag className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total SKUs"
          value={formatNumber(totalSkus)}
          subtext="Varian & bundle unik"
          icon={<Package className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Physical Stock"
          value={formatNumber(physicalStock)}
          subtext="Unit di seluruh gudang"
          icon={<Layers className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Available Stock"
          value={formatNumber(availableStock)}
          subtext="Physical − Reserved − Safety"
          icon={<ShoppingCart className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Reserved Stock"
          value={formatNumber(reservedStock)}
          subtext="Terkunci anti-oversell"
          icon={<Lock className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Incoming Stock"
          value={formatNumber(incomingStock)}
          subtext="PO & in-transit inbound"
          icon={<PackageCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Damaged Stock"
          value={formatNumber(damagedStock)}
          subtext="Dipisahkan otomatis"
          icon={<Boxes className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Total Inventory Value"
          value={formatIDRCompact(totalValue)}
          subtext={cogsValue > 0 ? "Metode WAC" : "Nilai Jual Katalog (HPP Rp 0)"}
          icon={<Coins className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Low Stock Items"
          value={formatNumber(lowStockItems)}
          subtext="≤ Safety Stock"
          icon={<AlertTriangle className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Out of Stock Items"
          value={formatNumber(outOfStockItems)}
          subtext="0 Available"
          icon={<XCircle className="h-4 w-4" />}
          tone="red"
        />
      </section>

      {/* ==================== VISUALIZATIONS ROW 1: VALUE TREND & CHANNEL DIST ==================== */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        {/* 1. Inventory Value Trend */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">1. Inventory Value Trend</h2>
              <p className="text-[12px] text-[#64748B]">Pergerakan nilai buku persediaan (Miliar Rupiah · WAC)</p>
            </div>
            <Link href="/intelligence/valuation" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Detail Valuasi →
            </Link>
          </div>
          <div className="h-[220px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={valueTrendData} margin={{ top: 8, right: 12, left: -12, bottom: 0 }}>
                <defs>
                  <linearGradient id="valFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#007AFF" stopOpacity={0.22} />
                    <stop offset="100%" stopColor="#007AFF" stopOpacity={0.01} />
                  </linearGradient>
                </defs>
                <CartesianGrid stroke="#EEF2F8" vertical={false} />
                <XAxis dataKey="label" axisLine={false} tickLine={false} tick={{ fontSize: 11.5, fill: "#64748B" }} />
                <YAxis
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 11.5, fill: "#64748B" }}
                  tickFormatter={(v) => `Rp ${v}M`}
                />
                <Tooltip formatter={(v: number) => [`Rp ${v} Miliar`, "Nilai Persediaan"]} />
                <Area
                  type="monotone"
                  dataKey="valueM"
                  stroke="#007AFF"
                  strokeWidth={2.4}
                  fill="url(#valFill)"
                  dot={{ r: 3.5, fill: "#007AFF" }}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        {/* 2. Stock Distribution by Channel */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">2. Stock Distribution by Channel</h2>
              <p className="text-[12px] text-[#64748B]">Kuota alokasi stok aktif per kanal penjualan</p>
            </div>
            <Link href="/allocation" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Atur Alokasi →
            </Link>
          </div>

          <div className="grid grid-cols-1 items-center gap-4 sm:grid-cols-[160px_1fr]">
            <div className="mx-auto h-[175px] w-[160px]">
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={channelDist}
                    dataKey="qty"
                    nameKey="name"
                    cx="50%"
                    cy="50%"
                    innerRadius={48}
                    outerRadius={74}
                    paddingAngle={2}
                  >
                    {channelDist.map((entry) => (
                      <Cell key={entry.name} fill={entry.color} />
                    ))}
                  </Pie>
                  <Tooltip formatter={(v: number, n: string) => [formatNumber(v), n]} />
                </PieChart>
              </ResponsiveContainer>
            </div>

            <ul className="space-y-2 text-[12.5px]">
              {channelDist.slice(0, 6).map((c) => (
                <li key={c.name} className="flex items-center justify-between gap-2">
                  <span className="flex items-center gap-2 text-[#334155]">
                    <span className="h-2.5 w-2.5 rounded-xs" style={{ backgroundColor: c.color }} />
                    <span className="font-medium">{c.name}</span>
                  </span>
                  <strong className="font-bold text-[#0F172A] tabular-nums">{formatNumber(c.qty)}</strong>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>

      {/* ==================== VISUALIZATIONS ROW 2: WAREHOUSE DIST & TURNOVER ==================== */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        {/* 3. Stock Distribution by Warehouse */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">3. Stock Distribution by Warehouse</h2>
              <p className="text-[12px] text-[#64748B]">Perbandingan stok tersedia dan direservasi di tiap gudang</p>
            </div>
            <Link href="/warehouses" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Kelola Gudang →
            </Link>
          </div>
          <div className="h-[210px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={warehouseDist} margin={{ top: 8, right: 12, left: -10, bottom: 0 }}>
                <CartesianGrid stroke="#EEF2F8" vertical={false} />
                <XAxis dataKey="code" axisLine={false} tickLine={false} tick={{ fontSize: 11.5, fill: "#64748B" }} />
                <YAxis
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 11.5, fill: "#64748B" }}
                  tickFormatter={(v) => `${Math.round(v / 1000)}K`}
                />
                <Tooltip formatter={(v: number, n: string) => [formatNumber(v), n]} />
                <Bar dataKey="available" name="Available" fill="#007AFF" radius={[6, 6, 0, 0]} />
                <Bar dataKey="reserved" name="Reserved" fill="#93C5FD" radius={[6, 6, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>

        {/* 4. Inventory Turnover */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">4. Inventory Turnover Ratio</h2>
              <p className="text-[12px] text-[#64748B]">Kecepatan perputaran stok tahunan (x/tahun) per kategori</p>
            </div>
            <Link href="/intelligence/profitability" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Analisis →
            </Link>
          </div>
          <div className="h-[210px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={turnoverByCat} layout="vertical" margin={{ top: 4, right: 18, left: 10, bottom: 0 }}>
                <CartesianGrid stroke="#EEF2F8" horizontal={false} />
                <XAxis type="number" axisLine={false} tickLine={false} tick={{ fontSize: 11.5, fill: "#64748B" }} />
                <YAxis
                  type="category"
                  dataKey="category"
                  width={76}
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 12, fill: "#334155" }}
                />
                <Tooltip formatter={(v: number) => [`${v}x / tahun`, "Turnover"]} />
                <Bar dataKey="turnover" fill="#0EA5E9" radius={[0, 6, 6, 0]} barSize={18} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>
      </section>

      {/* ==================== VISUALIZATIONS ROW 3: TOP SELLING, SLOW MOVING, DEAD STOCK, SYNC HEALTH ==================== */}
      <section className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
        {/* 5. Top Selling SKUs */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4">
          <div>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-[14.5px] font-bold text-[#0B132B]">5. Top Selling SKUs</h2>
              <Link href="/intelligence/forecasting" className="text-[11.5px] font-semibold text-[#007AFF]">
                Forecast →
              </Link>
            </div>
            <ul className="divide-y divide-[#F1F5F9] text-[12.5px]">
              {topSelling.map((sku) => (
                <li
                  key={sku.id}
                  onClick={() => setSelectedSku(sku)}
                  className="flex cursor-pointer items-center justify-between gap-2 py-2.5 hover:bg-[#F8FAFC]"
                >
                  <div className="min-w-0">
                    <p className="truncate font-bold text-[#0F172A]">{sku.sku}</p>
                    <p className="truncate text-[11.5px] text-[#64748B]">{sku.productName}</p>
                  </div>
                  <div className="shrink-0 text-right">
                    <span className="font-bold text-[#007AFF]">{sku.dailyVelocity}/hr</span>
                    <p className="text-[11px] text-[#64748B]">Avail: {formatNumber(sku.availableStock)}</p>
                  </div>
                </li>
              ))}
            </ul>
          </div>
        </div>

        {/* 6. Slow Moving Products */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4">
          <div>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-[14.5px] font-bold text-[#0B132B]">6. Slow Moving Products</h2>
              <span className="rounded-md bg-[#FEF3C7] px-2 py-0.5 text-[11px] font-semibold text-[#B45309]">
                Turnover Rendah
              </span>
            </div>
            <ul className="divide-y divide-[#F1F5F9] text-[12.5px]">
              {slowMoving.map((sku) => (
                <li
                  key={sku.id}
                  onClick={() => setSelectedSku(sku)}
                  className="flex cursor-pointer items-center justify-between gap-2 py-2.5 hover:bg-[#F8FAFC]"
                >
                  <div className="min-w-0">
                    <p className="truncate font-bold text-[#0F172A]">{sku.sku}</p>
                    <p className="truncate text-[11.5px] font-medium text-[#334155]" title={sku.productName}>
                      {sku.productName}
                    </p>
                    {sku.warehouse && (
                      <p className="truncate text-[11px] text-[#64748B]">{sku.warehouse}</p>
                    )}
                  </div>
                  <div className="shrink-0 text-right">
                    <span className="font-semibold text-[#B45309]">{sku.turnoverRatio}x turn</span>
                    <p className="text-[11px] text-[#64748B]">{formatNumber(sku.physicalStock)} unit</p>
                  </div>
                </li>
              ))}
            </ul>
          </div>
        </div>

        {/* 7. Dead Stock */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4">
          <div>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-[14.5px] font-bold text-[#0B132B]">7. Dead Stock (&gt;90 Hari)</h2>
              <Link href="/intelligence/dead-stock" className="inline-flex items-center gap-0.5 text-[11.5px] font-semibold text-[#007AFF]">
                <span>Likuidasi</span>
                <ArrowRight className="h-3 w-3" />
              </Link>
            </div>
            <ul className="divide-y divide-[#F1F5F9] text-[12.5px]">
              {deadStock.map((sku) => (
                <li
                  key={sku.id}
                  onClick={() => setSelectedSku(sku)}
                  className="flex cursor-pointer items-center justify-between gap-2 py-2.5 hover:bg-[#F8FAFC]"
                >
                  <div className="min-w-0">
                    <p className="truncate font-bold text-[#0F172A]">{sku.sku}</p>
                    <p className="truncate text-[11.5px] text-[#DC2626]">{sku.daysWithoutSale} hari tanpa penjualan</p>
                  </div>
                  <div className="shrink-0 text-right">
                    <span className="font-bold text-[#0F172A]">
                      {formatIDRCompact(sku.physicalStock * sku.costPrice)}
                    </span>
                    <p className="text-[11px] text-[#64748B]">{formatNumber(sku.physicalStock)} unit</p>
                  </div>
                </li>
              ))}
            </ul>
          </div>
          <div className="mt-3 flex items-center gap-2 rounded-xl bg-[#FEF2F2] px-3 py-2 text-[11.5px] text-[#991B1B]">
            <ArchiveX className="h-4 w-4 shrink-0" />
            <span>Modal tertahan dapat direalokasi lewat promo bundle.</span>
          </div>
        </div>

        {/* 8. Synchronization Health */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-4">
          <div>
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-[14.5px] font-bold text-[#0B132B]">8. Synchronization Health</h2>
              <Link href="/sync-monitor" className="text-[11.5px] font-semibold text-[#007AFF]">
                Monitor →
              </Link>
            </div>
            <ul className="divide-y divide-[#F1F5F9] text-[12px]">
              {visibleStores.flatMap((st) => st.marketplaces).slice(0, 5).map((mp) => (
                <li key={mp.id} className="flex items-center justify-between gap-2 py-2">
                  <span className="flex min-w-0 items-center gap-2 font-semibold text-[#0F172A]">
                    <ChannelBadge channel={mp.channel} className="h-5 w-5 rounded-[5px]" />
                    <span className="truncate">{mp.accountName}</span>
                  </span>
                  <div className="flex items-center gap-2">
                    <span className="text-[11px] text-[#64748B]">{mp.connectedAt}</span>
                    <EnterpriseStatusBadge status={mp.status === "CONNECTED" ? "HEALTHY" : mp.status} />
                  </div>
                </li>
              ))}
            </ul>
          </div>
          {dashQuery.data && (
            <p className="mt-2 text-[11px] text-[#64748B]">
              Job 24j: <strong>{formatNumber(dashQuery.data.sync_succeeded_24h)}</strong> sukses ·{" "}
              <strong>{formatNumber(dashQuery.data.sync_failed_24h)}</strong> gagal
            </p>
          )}
        </div>
      </section>

      {/* Quick SKU Detail Drawer */}
      <DetailDrawer
        open={!!selectedSku}
        onClose={() => setSelectedSku(null)}
        title={selectedSku?.sku ?? ""}
        subtitle={selectedSku ? `${selectedSku.productName} · ${selectedSku.variant}` : ""}
        badge={selectedSku && <EnterpriseStatusBadge status={selectedSku.status} />}
      >
        {selectedSku && (
          <>
            <div className="grid grid-cols-3 gap-3 rounded-xl bg-[#F8FAFC] p-3.5 text-center">
              <div>
                <p className="text-[11px] text-[#64748B]">Physical Stock</p>
                <p className="text-[17px] font-extrabold text-[#0F172A]">{formatNumber(selectedSku.physicalStock)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Available Stock</p>
                <p className="text-[17px] font-extrabold text-[#059669]">{formatNumber(selectedSku.availableStock)}</p>
              </div>
              <div>
                <p className="text-[11px] text-[#64748B]">Reserved Stock</p>
                <p className="text-[17px] font-extrabold text-[#007AFF]">{formatNumber(selectedSku.reservedStock)}</p>
              </div>
            </div>

            <div className="space-y-2">
              <p className="text-[12px] font-bold tracking-wide text-[#475569] uppercase">Informasi Master & Valuasi</p>
              <div className="divide-y divide-[#F1F5F9] rounded-xl border border-[#E6ECF5] px-3.5 text-[13px]">
                <div className="flex justify-between py-2">
                  <span className="text-[#64748B]">Barcode</span>
                  <span className="font-mono font-semibold">{selectedSku.barcode}</span>
                </div>
                <div className="flex justify-between py-2">
                  <span className="text-[#64748B]">Gudang & Lokasi Bin</span>
                  <span className="font-semibold">
                    {selectedSku.warehouse} ({selectedSku.binLocation})
                  </span>
                </div>
                <div className="flex justify-between py-2">
                  <span className="text-[#64748B]">Cost Price / Selling Price</span>
                  <span className="font-semibold">
                    {formatIDR(selectedSku.costPrice)} / {formatIDR(selectedSku.sellingPrice)}
                  </span>
                </div>
                <div className="flex justify-between py-2">
                  <span className="text-[#64748B]">Safety Stock / Reorder Point</span>
                  <span className="font-semibold">
                    {selectedSku.safetyStock} / {selectedSku.reorderPoint} unit
                  </span>
                </div>
              </div>
            </div>

            <div className="space-y-2">
              <p className="text-[12px] font-bold tracking-wide text-[#475569] uppercase">
                Pemetaan Multi-Marketplace ({selectedSku.mappings.length} Listing)
              </p>
              <div className="space-y-2">
                {selectedSku.mappings.map((m) => (
                  <div
                    key={`${m.channel}-${m.externalProductId}`}
                    className="flex items-center justify-between rounded-xl border border-[#E6ECF5] px-3.5 py-2.5"
                  >
                    <div className="flex items-center gap-2.5">
                      <ChannelBadge channel={m.channel} className="h-6 w-6 rounded-md" />
                      <div>
                        <p className="text-[13px] font-semibold text-[#0F172A]">{m.storeName}</p>
                        <p className="text-[11px] text-[#64748B]">Seller SKU: {m.externalSku}</p>
                      </div>
                    </div>
                    <div className="text-right">
                      <p className="text-[12.5px] font-bold text-[#0F172A]">Kuota: {formatNumber(m.allocatedQty)}</p>
                      <EnterpriseStatusBadge status={m.syncStatus} />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </>
        )}
      </DetailDrawer>
    </div>
  );
}
