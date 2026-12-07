"use client";

import {
  ArrowRight,
  Boxes,
  CheckCircle2,
  GitFork,
  MapPin,
  PackageCheck,
  Printer,
  Sparkles,
  Truck,
} from "lucide-react";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterprisePreviewBanner,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type FulfillmentStage = "ASSIGNED" | "PICKING" | "PACKING" | "SHIPPED" | "DELIVERED";

type FulfillmentRecord = {
  id: string;
  fulfillmentNo: string;
  orderSn: string;
  sellerStoreCode: string;
  channel: string;
  warehouseCode: string;
  binLocation: string;
  destinationCity: string;
  destinationZone: "JABODETABEK" | "JAWA_TIMUR" | "JAWA_BARAT";
  routingStrategy: "OPTIMAL_SINGLE_WAREHOUSE" | "SPLIT_WAREHOUSE";
  routingScore: number;
  isPartial: boolean;
  sku: string;
  productName: string;
  quantity: number;
  carrier: string;
  trackingNo: string;
  shippingCost: number;
  stage: FulfillmentStage;
};

const INITIAL_FULFILLMENTS: FulfillmentRecord[] = [];

const SHARED_WH_STOCK: {
  code: string;
  zone: "JAWA_TIMUR" | "JABODETABEK" | "JAWA_BARAT";
  priority: number;
  costIndex: number;
  available: number;
  bin: string;
}[] = [];

const NEXT_STAGE: Record<FulfillmentStage, FulfillmentStage | null> = {
  ASSIGNED: "PICKING",
  PICKING: "PACKING",
  PACKING: "SHIPPED",
  SHIPPED: "DELIVERED",
  DELIVERED: null,
};

export default function FulfillmentPage() {
  const { activeStore, matchesActiveStoreScope } = useSellerStores();
  const [rows, setRows] = useState<FulfillmentRecord[]>(INITIAL_FULFILLMENTS);
  const [selected, setSelected] = useState<FulfillmentRecord | null>(null);
  const [simZone, setSimZone] = useState<"JAWA_TIMUR" | "JABODETABEK" | "JAWA_BARAT">("JAWA_TIMUR");
  const [simQty, setSimQty] = useState<number>(6);
  const [allowSplit, setAllowSplit] = useState<boolean>(true);
  const [notice, setNotice] = useState<string | null>(null);

  const scopedRows = useMemo(
    () => rows.filter((r) => matchesActiveStoreScope(r.sellerStoreCode)),
    [rows, matchesActiveStoreScope],
  );

  // Live Intelligent Warehouse Routing Simulation (mirrors Go domain/fulfillment/router.go)
  const simResult = useMemo(() => {
    const scored = SHARED_WH_STOCK.map((w) => {
      const zoneBonus = w.zone === simZone ? 40 : 0;
      const priorityBonus = Math.max(0, 32 - (w.priority - 1) * 8);
      const score = Number((zoneBonus + priorityBonus + 28 - w.costIndex * 10).toFixed(1));
      return { ...w, score };
    }).sort((a, b) => b.score - a.score);

    const single = scored.find((w) => w.available >= simQty);
    if (single) {
      return {
        strategy: "OPTIMAL_SINGLE_WAREHOUSE" as const,
        allocations: [{ code: single.code, qty: simQty, score: single.score, bin: single.bin }],
      };
    }
    if (!allowSplit) {
      return { strategy: "INSUFFICIENT_SINGLE" as const, allocations: [] };
    }
    let rem = simQty;
    const splits: { code: string; qty: number; score: number; bin: string }[] = [];
    for (const w of scored) {
      if (rem <= 0) break;
      const take = Math.min(rem, w.available);
      if (take > 0) {
        splits.push({ code: w.code, qty: take, score: w.score, bin: w.bin });
        rem -= take;
      }
    }
    return rem === 0
      ? { strategy: "SPLIT_WAREHOUSE" as const, allocations: splits }
      : { strategy: "INSUFFICIENT_TOTAL" as const, allocations: [] };
  }, [simZone, simQty, allowSplit]);

  function dispatchSimulatedFulfillment() {
    if (simResult.allocations.length === 0) return;
    const orderSn = `261204SPX${Math.floor(10000 + Math.random() * 89999)}`;
    const created: FulfillmentRecord[] = simResult.allocations.map((a, idx) => ({
      id: `fo-${Date.now()}-${idx}`,
      fulfillmentNo: `FO-202612-${Math.floor(100 + Math.random() * 899)}${simResult.allocations.length > 1 ? String.fromCharCode(65 + idx) : ""}`,
      orderSn,
      sellerStoreCode: activeStore?.storeCode ?? "UNASSIGNED",
      channel: "Shopee",
      warehouseCode: a.code,
      binLocation: a.bin,
      destinationCity: simZone === "JAWA_TIMUR" ? "Surabaya" : simZone === "JAWA_BARAT" ? "Bandung" : "Jakarta",
      destinationZone: simZone,
      routingStrategy: simResult.strategy === "SPLIT_WAREHOUSE" ? "SPLIT_WAREHOUSE" : "OPTIMAL_SINGLE_WAREHOUSE",
      routingScore: a.score,
      isPartial: simResult.allocations.length > 1,
      sku: "APP-TSH-BLK-L",
      productName: "AeroCotton Heavyweight Oversized Tee",
      quantity: a.qty,
      carrier: "SPX Express",
      trackingNo: `SPXID04${Math.floor(1000000 + Math.random() * 8999999)}`,
      shippingCost: 14000,
      stage: "ASSIGNED",
    }));
    setRows((prev) => [...created, ...prev]);
    setNotice(
      simResult.allocations.length > 1
        ? `Order ${orderSn} (${simQty} unit) berhasil dipecah (Split Fulfillment) ke ${created.map((c) => `${c.warehouseCode} (${c.quantity}u)`).join(" + ")} tanpa duplikasi stok fisik.`
        : `Order ${orderSn} diarahkan ke gudang optimal ${created[0].warehouseCode} (Skor ${created[0].routingScore}).`,
    );
  }

  function advanceStage(id: string) {
    setRows((prev) =>
      prev.map((r) => {
        if (r.id !== id) return r;
        const next = NEXT_STAGE[r.stage];
        return next ? { ...r, stage: next } : r;
      }),
    );
  }

  const columns: TableColumn<FulfillmentRecord>[] = [
    {
      key: "fulfillmentNo",
      header: "Fulfillment & Order SN",
      sortValue: (r) => r.fulfillmentNo,
      csvValue: (r) => `${r.fulfillmentNo} (${r.orderSn})`,
      render: (r) => (
        <div>
          <div className="flex items-center gap-1.5">
            <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.fulfillmentNo}</p>
            {r.isPartial && <EnterpriseStatusBadge status="SPLIT_WAREHOUSE" />}
          </div>
          <p className="font-mono text-[11px] text-[#64748B]">Order: {r.orderSn}</p>
        </div>
      ),
    },
    {
      key: "store",
      header: "Store & Channel",
      sortValue: (r) => r.sellerStoreCode,
      csvValue: (r) => `${r.sellerStoreCode} - ${r.channel}`,
      render: (r) => (
        <span className="inline-flex items-center gap-2">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>
            <span className="rounded-sm bg-[#E6F2FF] px-1.5 py-0.5 font-mono text-[10.5px] font-bold text-[#007AFF]">
              {r.sellerStoreCode}
            </span>
            <span className="ml-1.5 text-[12px] font-semibold text-[#0F172A]">{r.channel}</span>
          </span>
        </span>
      ),
    },
    {
      key: "routing",
      header: "Assigned WH & Picking Bin",
      sortValue: (r) => r.warehouseCode,
      csvValue: (r) => `${r.warehouseCode} (${r.binLocation})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#007AFF]">
            {r.warehouseCode}{" "}
            <span className="font-sans text-[11px] font-semibold text-[#059669]">(Score {r.routingScore})</span>
          </p>
          <p className="font-mono text-[11px] text-[#64748B]">
            Bin {r.binLocation} → {r.destinationCity}
          </p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Qty",
      align: "right",
      sortValue: (r) => r.quantity,
      csvValue: (r) => `${r.sku} x${r.quantity}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12px] font-bold text-[#0F172A]">
            {r.sku} ×{r.quantity}
          </p>
          <p className="text-[11px] text-[#64748B]">{r.carrier}</p>
        </div>
      ),
    },
    {
      key: "stage",
      header: "Fulfillment Stage",
      sortValue: (r) => r.stage,
      csvValue: (r) => r.stage,
      render: (r) => <EnterpriseStatusBadge status={r.stage} />,
    },
    {
      key: "action",
      header: "Workflow Action",
      align: "right",
      render: (r) => {
        const next = NEXT_STAGE[r.stage];
        return (
          <div onClick={(e) => e.stopPropagation()}>
            {next ? (
              <button
                type="button"
                onClick={() => advanceStage(r.id)}
                className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-bold text-[#007AFF] hover:bg-[#CCE4FF]"
              >
                <span>Advance → {next}</span>
                <ArrowRight className="h-3 w-3" />
              </button>
            ) : (
              <span className="text-[11.5px] font-semibold text-[#059669]">✓ Selesai</span>
            )}
          </div>
        );
      },
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="FULFILLMENT ENGINE · INTELLIGENT SHARED-WAREHOUSE ROUTING"
        title="Fulfillment & Warehouse Routing"
        description="Penugasan gudang otomatis berdasarkan Stock Availability, Store Priority, Fulfillment Cost, dan Shipping Destination — mendukung Partial / Split Fulfillment lintas gudang bersama."
      />

      <EnterprisePreviewBanner
        moduleName="Fulfillment & Warehouse Routing"
        productionAlternative={{ label: "Buka Pesanan Aktif (Unified Orders)", href: "/orders" }}
      />

      {notice && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[12.5px] font-medium text-[#166534]">
          <span>{notice}</span>
          <button type="button" onClick={() => setNotice(null)} className="ml-3 text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Active Fulfillment Orders"
          value={formatNumber(scopedRows.length)}
          subtext="Terhubung ke Shared Warehouses"
          icon={<Boxes className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Picking & Packing"
          value={formatNumber(scopedRows.filter((r) => r.stage === "PICKING" || r.stage === "PACKING").length)}
          subtext="Urutan rak/bin optimal"
          icon={<PackageCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Shipped / Delivered"
          value={formatNumber(scopedRows.filter((r) => r.stage === "SHIPPED" || r.stage === "DELIVERED").length)}
          subtext="AWB & tracking aktif"
          icon={<Truck className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Split Shipments"
          value={formatNumber(scopedRows.filter((r) => r.isPartial).length)}
          subtext="Multi-warehouse fulfillment"
          icon={<GitFork className="h-4 w-4" />}
        />
      </div>

      {/* Interactive Intelligent Warehouse Routing Simulator */}
      <section className="rounded-2xl border border-[#CCE4FF] bg-gradient-to-r from-[#F8FAFF] to-white p-5">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <p className="flex items-center gap-1.5 text-[12px] font-bold tracking-wide text-[#007AFF] uppercase">
              <Sparkles className="h-4 w-4" />
              <span>Intelligent Warehouse Routing Engine</span>
            </p>
            <p className="mt-0.5 text-[12.5px] text-[#475569]">
              Tambahkan gudang pada menu Warehouse Management dan saldo stok pada Central Inventory untuk mengaktifkan penugasan rute otomatis.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2.5">
            <select
              value={simZone}
              onChange={(e) => setSimZone(e.target.value as "JAWA_TIMUR" | "JABODETABEK" | "JAWA_BARAT")}
              className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-semibold"
            >
              <option value="JAWA_TIMUR">Tujuan: Jawa Timur (Surabaya)</option>
              <option value="JABODETABEK">Tujuan: Jabodetabek (Jakarta)</option>
              <option value="JAWA_BARAT">Tujuan: Jawa Barat (Bandung)</option>
            </select>
            <input
              type="number"
              min={1}
              max={22}
              value={simQty}
              onChange={(e) => setSimQty(Math.max(1, Number(e.target.value)))}
              className="h-9 w-24 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[12.5px] font-bold"
            />
            <label className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#334155]">
              <input
                type="checkbox"
                checked={allowSplit}
                onChange={(e) => setAllowSplit(e.target.checked)}
                className="rounded border-[#CBD5E1]"
              />
              <span>Izinkan Split WH</span>
            </label>
            <button
              type="button"
              onClick={dispatchSimulatedFulfillment}
              disabled={simResult.allocations.length === 0}
              className={cn(
                "h-9 rounded-xl px-4 text-[12.5px] font-semibold text-white",
                simResult.allocations.length > 0 ? "bg-[#007AFF] hover:bg-[#0062CC]" : "bg-[#94A3B8]",
              )}
            >
              Buat Fulfillment Order
            </button>
          </div>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-2 text-[12px]">
          <span className="font-bold text-[#0F172A]">Rekomendasi Engine:</span>
          {simResult.allocations.length === 0 ? (
            <span className="font-semibold text-[#DC2626]">
              Stok tidak mencukupi tanpa Split Fulfillment — aktifkan Split WH atau kurangi qty.
            </span>
          ) : (
            simResult.allocations.map((a) => (
              <span
                key={a.code}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[#B3D7FF] bg-white px-2.5 py-1 font-semibold text-[#003D80]"
              >
                <MapPin className="h-3.5 w-3.5 text-[#007AFF]" />
                <span>
                  {a.code}: <strong>{a.qty} unit</strong> (Bin {a.bin} · Score {a.score})
                </span>
              </span>
            ))
          )}
        </div>
      </section>

      <EnterpriseDataTable
        data={scopedRows}
        columns={columns}
        getRowId={(r) => r.id}
        searchPlaceholder="Cari nomor FO, Order SN, AWB, atau kode gudang..."
        searchMatcher={(r, q) =>
          r.fulfillmentNo.toLowerCase().includes(q) ||
          r.orderSn.toLowerCase().includes(q) ||
          r.trackingNo.toLowerCase().includes(q) ||
          r.warehouseCode.toLowerCase().includes(q)
        }
        exportFilename="sentrix-fulfillment-orders.csv"
        onRowClick={(r) => setSelected(r)}
      />

      {/* Shipping Label & Picking List Drawer */}
      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected ? `${selected.fulfillmentNo} · Shipping Label & Picking` : ""}
        subtitle={selected ? `Order ${selected.orderSn} · ${selected.carrier} (${selected.trackingNo})` : ""}
        badge={selected && <EnterpriseStatusBadge status={selected.stage} />}
      >
        {selected && (
          <div className="space-y-4">
            <div className="rounded-2xl border-2 border-dashed border-[#0F172A] bg-white p-4">
              <div className="flex items-center justify-between border-b border-[#E2E8F0] pb-2.5">
                <div>
                  <p className="text-[11px] font-bold text-[#64748B] uppercase">Omnichannel Shipping Label</p>
                  <p className="text-[16px] font-extrabold text-[#0F172A]">{selected.carrier}</p>
                </div>
                <span className="rounded-md bg-[#0F172A] px-2.5 py-1 font-mono text-[12px] font-bold text-white">
                  {selected.trackingNo}
                </span>
              </div>
              <div className="mt-3 grid grid-cols-2 gap-3 text-[12.5px]">
                <div>
                  <p className="text-[11px] text-[#64748B]">Pengirim (Store &amp; WH)</p>
                  <p className="font-bold text-[#0F172A]">
                    {selected.sellerStoreCode} · {selected.warehouseCode}
                  </p>
                </div>
                <div>
                  <p className="text-[11px] text-[#64748B]">Tujuan Pengiriman</p>
                  <p className="font-bold text-[#0F172A]">
                    {selected.destinationCity} ({selected.destinationZone})
                  </p>
                </div>
              </div>
              <div className="mt-3 rounded-xl bg-[#F8FAFC] p-3 text-[12px]">
                <p className="font-bold text-[#0F172A]">
                  Picking Instruction: Ambil {selected.quantity}× <code>{selected.sku}</code> di lokasi rak{" "}
                  <code className="text-[#007AFF]">{selected.binLocation}</code>
                </p>
                <p className="mt-0.5 text-[#64748B]">
                  {selected.productName} · Ongkir Kurir: {formatIDR(selected.shippingCost)}
                </p>
              </div>
            </div>

            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#059669]">
                <CheckCircle2 className="h-4 w-4" />
                <span>Barcode &amp; AWB tervalidasi</span>
              </span>
              <button
                type="button"
                onClick={() => window.print()}
                className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
              >
                <Printer className="h-4 w-4" />
                <span>Print Label AWB</span>
              </button>
            </div>
          </div>
        )}
      </DetailDrawer>
    </div>
  );
}
