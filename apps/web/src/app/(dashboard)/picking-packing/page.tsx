"use client";

import { Barcode, CheckCircle2, Package } from "lucide-react";
import { useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterprisePreviewBanner,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { formatNumber } from "@/lib/utils/format";

type WaveTask = {
  id: string;
  waveNo: string;
  orderRef: string;
  channel: string;
  warehouse: string;
  pickBin: string;
  sku: string;
  qty: number;
  picker: string;
  stage: "PICKING" | "PACKING" | "COMPLETED";
};

const INITIAL_WAVES: WaveTask[] = [];

export default function PickingPackingPage() {
  const [rows, setRows] = useState<WaveTask[]>(INITIAL_WAVES);
  const [toast, setToast] = useState<string | null>(null);

  const columns: TableColumn<WaveTask>[] = [
    {
      key: "waveNo",
      header: "Wave & Order",
      sortValue: (r) => r.waveNo,
      csvValue: (r) => `${r.waveNo} / ${r.orderRef}`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.orderRef}</p>
          <p className="text-[11px] text-[#64748B]">{r.waveNo}</p>
        </div>
      ),
    },
    {
      key: "channel",
      header: "Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => r.channel,
      render: (r) => (
        <span className="inline-flex items-center gap-2 font-semibold">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>{r.channel}</span>
        </span>
      ),
    },
    {
      key: "pickBin",
      header: "Optimal Bin Route",
      sortValue: (r) => r.pickBin,
      csvValue: (r) => `${r.warehouse} ${r.pickBin}`,
      render: (r) => (
        <span className="font-mono text-[12px] font-bold text-[#007AFF]">
          {r.warehouse} · {r.pickBin}
        </span>
      ),
    },
    {
      key: "sku",
      header: "SKU & Qty",
      csvValue: (r) => `${r.sku} (${r.qty})`,
      render: (r) => (
        <span>
          <strong className="font-mono">{r.sku}</strong> × {formatNumber(r.qty)}
        </span>
      ),
    },
    {
      key: "stage",
      header: "Fulfillment Stage",
      sortValue: (r) => r.stage,
      csvValue: (r) => r.stage,
      render: (r) => (
        <EnterpriseStatusBadge
          status={r.stage === "COMPLETED" ? "COMPLETED" : "PROCESSING"}
          label={r.stage}
        />
      ),
    },
    {
      key: "action",
      header: "Scan & Advance",
      align: "right",
      render: (r) =>
        r.stage !== "COMPLETED" ? (
          <button
            type="button"
            onClick={() => {
              const next = r.stage === "PICKING" ? "PACKING" : "COMPLETED";
              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, stage: next } : x)));
              setToast(
                next === "PACKING"
                  ? `${r.orderRef} selesai di-pick dari ${r.pickBin} dan masuk meja Packing.`
                  : `${r.orderRef} selesai dikemas & reservasi di-commit menjadi pemotongan stok final.`,
              );
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#E6F2FF] px-2.5 py-1 text-[11.5px] font-semibold text-[#007AFF]"
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            <span>{r.stage === "PICKING" ? "Verify Pick" : "Complete Pack"}</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#059669]">Dispatched</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="WAREHOUSE · OUTBOUND FULFILLMENT"
        title="Wave Picking & Packing"
        description="Rute pengambilan barang berurutan per lokasi bin, validasi scan barcode anti-salah kirim, dan serah terima kurir otomatis."
      />

      <EnterprisePreviewBanner
        moduleName="Wave Picking & Packing"
        productionAlternative={{ label: "Buka Pesanan & Stock Management", href: "/inventory" }}
      />

      {toast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{toast}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Active Pick Waves" value={formatNumber(rows.filter((x) => x.stage === "PICKING").length)} icon={<Package className="h-4 w-4" />} />
        <EnterpriseKpiCard label="At Packing Station" value={formatNumber(rows.filter((x) => x.stage === "PACKING").length)} />
        <EnterpriseKpiCard label="Dispatched Waves" value={formatNumber(rows.filter((x) => x.stage === "COMPLETED").length)} tone="emerald" icon={<Barcode className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Total Units in Wave" value={formatNumber(rows.reduce((s, x) => s + x.qty, 0))} />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.orderRef.toLowerCase().includes(q) || r.sku.toLowerCase().includes(q)}
        exportFilename="sentrix-picking-packing.csv"
      />
    </div>
  );
}
