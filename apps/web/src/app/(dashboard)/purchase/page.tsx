"use client";

import {
  ArrowRight,
  CheckCircle2,
  ClipboardList,
  Coins,
  PackagePlus,
  ShoppingBag,
  Truck,
  Users,
} from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import {
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ReplenishmentRequestsPanel } from "@/features/purchase/replenishment-requests-panel";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { usePurchaseStore } from "@/lib/enterprise/purchase-store";
import { formatNumber } from "@/lib/utils/format";

const WORKFLOW_STEPS = [
  "1. Buat PO",
  "2. Kirim PO (Incoming Stock)",
  "3. Supplier Kirim",
  "4. Catat GRN",
  "5. Validasi QC",
  "6. Konfirmasi GRN",
  "7. Post Ledger",
  "8. Saldo Central Inventory",
  "9. Auto-Sync Marketplace",
];

export default function PurchaseOverviewPage() {
  const { suppliers, purchaseOrders, goodsReceivings } = usePurchaseStore();

  const activeOrders = purchaseOrders.filter((p) => p.status !== "CANCELLED");
  const totalPurchaseValue = activeOrders.reduce((s, p) => s + p.totalAmount, 0);
  const openPos = purchaseOrders.filter((p) =>
    ["DRAFT", "PENDING_APPROVAL", "APPROVED", "ORDERED", "PARTIALLY_RECEIVED"].includes(p.status),
  );
  const pendingReceiving = purchaseOrders.filter(
    (p) => p.status === "ORDERED" || p.status === "PARTIALLY_RECEIVED",
  );
  const completedPos = purchaseOrders.filter((p) => p.status === "COMPLETED");

  const purchaseTrend = useMemo(() => {
    const byDate = new Map<string, number>();
    activeOrders.forEach((po) => {
      byDate.set(po.orderDate, (byDate.get(po.orderDate) ?? 0) + po.totalAmount / 1_000_000);
    });
    return Array.from(byDate.entries()).map(([period, spendJt]) => ({
      period,
      spendJt: Number(spendJt.toFixed(2)),
    }));
  }, [activeOrders]);

  const topSuppliers = useMemo(() => {
    return suppliers
      .map((sup) => {
        const pos = activeOrders.filter((p) => p.supplierId === sup.id);
        const value = pos.reduce((s, p) => s + p.totalAmount, 0);
        return { ...sup, poCount: pos.length, totalSpend: value };
      })
      .sort((a, b) => b.totalSpend - a.totalSpend)
      .slice(0, 4);
  }, [suppliers, activeOrders]);

  const outstandingPos = useMemo(() => {
    return pendingReceiving.map((po) => {
      const orderedUnits = po.items.reduce((s, i) => s + i.orderedQty, 0);
      const acceptedUnits = po.items.reduce((s, i) => s + i.acceptedQty, 0);
      return { ...po, orderedUnits, acceptedUnits, outstandingUnits: Math.max(0, orderedUnits - acceptedUnits) };
    });
  }, [pendingReceiving]);

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PURCHASE MANAGEMENT · PROCUREMENT HUB"
        title="Purchase Overview"
        description="Kendali pengadaan barang dari supplier hingga penerimaan gudang (GRN) yang terintegrasi otomatis ke Central Inventory dan seluruh marketplace."
        actions={
          <>
            <Link
              href="/purchase/receiving"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-3.5 text-[12.5px] font-semibold text-[#1E293B] hover:bg-[#F8FAFC]"
            >
              <Truck className="h-4 w-4 text-[#007AFF]" />
              <span>Receive Goods (GRN)</span>
            </Link>
            <Link
              href="/purchase/orders"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <PackagePlus className="h-4 w-4" />
              <span>Create Purchase Order</span>
            </Link>
          </>
        }
      />

      {/* ==================== 6 PURCHASE KPI CARDS ==================== */}
      <section className="grid grid-cols-2 gap-3.5 md:grid-cols-3 xl:grid-cols-6">
        <EnterpriseKpiCard
          label="Total Purchase This Month"
          value={`${formatNumber(activeOrders.length)} PO`}
          icon={<ShoppingBag className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Total Purchase Value"
          value={formatIDRCompact(totalPurchaseValue)}
          subtext="Termasuk pajak & ongkir"
          icon={<Coins className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Open Purchase Orders"
          value={formatNumber(openPos.length)}
          subtext="Draft s/d Partial"
          icon={<ClipboardList className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Pending Receiving"
          value={formatNumber(pendingReceiving.length)}
          subtext="Tercatat sbg Incoming"
          icon={<Truck className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Completed POs"
          value={formatNumber(completedPos.length)}
          subtext="100% masuk inventori"
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Total Suppliers"
          value={formatNumber(suppliers.length)}
          subtext={`${suppliers.filter((s) => s.status === "ACTIVE").length} supplier aktif`}
          icon={<Users className="h-4 w-4" />}
        />
      </section>

      {/* End-to-End Integration Pipeline Banner */}
      <div className="rounded-2xl border border-[#CCE4FF] bg-[#F8FAFF] px-4 py-3">
        <p className="mb-2 text-[11px] font-bold tracking-wider text-[#004A99] uppercase">
          End-to-End Central Inventory Integration Workflow
        </p>
        <div className="flex flex-wrap items-center gap-1.5 text-[11.5px] font-semibold text-[#003D80]">
          {WORKFLOW_STEPS.map((step, i) => (
            <span key={step} className="inline-flex items-center gap-1.5">
              <span className="rounded-lg border border-[#B3D7FF] bg-white px-2.5 py-1 shadow-2xs">{step}</span>
              {i < WORKFLOW_STEPS.length - 1 && <span className="text-[#60A5FA]">→</span>}
            </span>
          ))}
        </div>
      </div>

      {/* ==================== DEMAND ENGINE -> PROVIO PROCURE HANDOFF QUEUE ==================== */}
      <ReplenishmentRequestsPanel />

      {/* ==================== TREND CHART & TOP SUPPLIERS ==================== */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-7">
          <div className="mb-3 flex items-center justify-between">
            <div>
              <h2 className="text-[15.5px] font-bold text-[#0B132B]">Purchase Value Trend</h2>
              <p className="text-[12px] text-[#64748B]">Nilai pembelian bulanan ke seluruh supplier (Juta Rupiah)</p>
            </div>
            <Link href="/purchase/reports" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
              Laporan Lengkap →
            </Link>
          </div>
          <div className="h-[220px] w-full">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={purchaseTrend} margin={{ top: 8, right: 12, left: -10, bottom: 0 }}>
                <defs>
                  <linearGradient id="poTrendFill" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor="#007AFF" stopOpacity={0.22} />
                    <stop offset="100%" stopColor="#007AFF" stopOpacity={0.01} />
                  </linearGradient>
                </defs>
                <CartesianGrid stroke="#EEF2F8" vertical={false} />
                <XAxis dataKey="period" axisLine={false} tickLine={false} tick={{ fontSize: 12, fill: "#64748B" }} />
                <YAxis
                  axisLine={false}
                  tickLine={false}
                  tick={{ fontSize: 12, fill: "#64748B" }}
                  tickFormatter={(v) => `Rp ${v}Jt`}
                />
                <Tooltip formatter={(v: number) => [`Rp ${v} Juta`, "Nilai Pembelian"]} />
                <Area
                  type="monotone"
                  dataKey="spendJt"
                  stroke="#007AFF"
                  strokeWidth={2.4}
                  fill="url(#poTrendFill)"
                  dot={{ r: 3.5, fill: "#007AFF" }}
                />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>

        {/* Top Suppliers */}
        <div className="flex flex-col justify-between rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-5">
          <div>
            <div className="mb-3 flex items-center justify-between">
              <div>
                <h2 className="text-[15.5px] font-bold text-[#0B132B]">Top Suppliers</h2>
                <p className="text-[12px] text-[#64748B]">Berdasarkan total nilai Purchase Order aktif</p>
              </div>
              <Link href="/purchase/suppliers" className="text-[12px] font-semibold text-[#007AFF] hover:underline">
                Semua Supplier →
              </Link>
            </div>
            <ul className="divide-y divide-[#F1F5F9] text-[13px]">
              {topSuppliers.map((sup) => (
                <li key={sup.id} className="flex items-center justify-between gap-3 py-3">
                  <div className="min-w-0">
                    <p className="truncate font-bold text-[#0F172A]">{sup.name}</p>
                    <p className="text-[11.5px] text-[#64748B]">
                      {sup.code} · {sup.paymentTerms.replace("_", " ")} · {sup.poCount} PO
                    </p>
                  </div>
                  <strong className="shrink-0 font-extrabold text-[#007AFF] tabular-nums">
                    {formatIDRCompact(sup.totalSpend)}
                  </strong>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>

      {/* ==================== RECENT POs, RECENT GRNs, OUTSTANDING POs ==================== */}
      <section className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        {/* Recent Purchase Orders */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-4">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-[15px] font-bold text-[#0B132B]">Recent Purchase Orders</h2>
            <Link href="/purchase/orders" className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
              <span>Kelola PO</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
          <div className="divide-y divide-[#F1F5F9] text-[12.5px]">
            {purchaseOrders.slice(0, 4).map((po) => (
              <div key={po.id} className="flex items-center justify-between gap-2 py-2.5">
                <div className="min-w-0">
                  <p className="font-mono font-bold text-[#0F172A]">{po.poNumber}</p>
                  <p className="truncate text-[11.5px] text-[#64748B]">
                    {po.supplierName} · {po.warehouseCode}
                  </p>
                </div>
                <div className="shrink-0 text-right">
                  <p className="mb-0.5 font-bold text-[#0F172A]">{formatIDR(po.totalAmount)}</p>
                  <EnterpriseStatusBadge status={po.status} />
                </div>
              </div>
            ))}
          </div>
        </div>

        {/* Recent Goods Receiving */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-4">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-[15px] font-bold text-[#0B132B]">Recent Goods Receiving</h2>
            <Link href="/purchase/receiving" className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
              <span>Buka GRN</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
          <div className="divide-y divide-[#F1F5F9] text-[12.5px]">
            {goodsReceivings.slice(0, 4).map((grn) => {
              const accepted = grn.lines.reduce((s, l) => s + l.acceptedQty, 0);
              const damaged = grn.lines.reduce((s, l) => s + l.damagedQty + l.rejectedQty, 0);
              return (
                <div key={grn.id} className="flex items-center justify-between gap-2 py-2.5">
                  <div className="min-w-0">
                    <p className="font-mono font-bold text-[#0F172A]">{grn.grnNumber}</p>
                    <p className="truncate text-[11.5px] text-[#64748B]">
                      Ref {grn.poNumber} · {grn.warehouseCode} ({grn.binLocation})
                    </p>
                  </div>
                  <div className="shrink-0 text-right">
                    <p className="font-bold text-[#059669]">+{formatNumber(accepted)} layak jual</p>
                    <p className="text-[11px] text-[#64748B]">
                      {damaged > 0 ? `${damaged} rusak/ditolak · ` : ""}Sync aktif
                    </p>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* Outstanding Purchase Orders */}
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 xl:col-span-4">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-[15px] font-bold text-[#0B132B]">Outstanding Purchase Orders</h2>
            <span className="rounded-md bg-[#CCE4FF] px-2 py-0.5 text-[11px] font-semibold text-[#0062CC]">
              Incoming Stock
            </span>
          </div>
          <div className="divide-y divide-[#F1F5F9] text-[12.5px]">
            {outstandingPos.map((po) => (
              <div key={po.id} className="flex items-center justify-between gap-2 py-2.5">
                <div className="min-w-0">
                  <p className="font-mono font-bold text-[#0F172A]">{po.poNumber}</p>
                  <p className="truncate text-[11.5px] text-[#64748B]">
                    ETA {po.expectedDeliveryDate} · {po.warehouseCode}
                  </p>
                </div>
                <div className="shrink-0 text-right">
                  <p className="font-extrabold text-[#B45309]">Sisa {formatNumber(po.outstandingUnits)} unit</p>
                  <Link
                    href={`/purchase/receiving/new?po=${po.id}`}
                    className="text-[11.5px] font-semibold text-[#007AFF] hover:underline"
                  >
                    Terima Barang →
                  </Link>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>
    </div>
  );
}
