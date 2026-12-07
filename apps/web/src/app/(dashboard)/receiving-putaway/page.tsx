"use client";

import { CheckCircle2, PackageCheck } from "lucide-react";
import { useState } from "react";
import {
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterprisePreviewBanner,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { formatNumber } from "@/lib/utils/format";

type ReceivingRow = {
  id: string;
  asnNo: string;
  supplier: string;
  warehouse: string;
  sku: string;
  expectedQty: number;
  goodQty: number;
  quarantinedQty: number;
  directedBin: string;
  status: "IN_PROGRESS" | "COMPLETED" | "PENDING";
};

const INITIAL_ASN: ReceivingRow[] = [];

export default function ReceivingPutawayPage() {
  const [rows, setRows] = useState<ReceivingRow[]>(INITIAL_ASN);
  const [toast, setToast] = useState<string | null>(null);

  const columns: TableColumn<ReceivingRow>[] = [
    {
      key: "asnNo",
      header: "ASN / PO Number",
      sortValue: (r) => r.asnNo,
      csvValue: (r) => r.asnNo,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.asnNo}</p>
          <p className="text-[11px] text-[#64748B]">{r.supplier}</p>
        </div>
      ),
    },
    {
      key: "sku",
      header: "SKU & Warehouse",
      sortValue: (r) => r.sku,
      csvValue: (r) => `${r.sku} (${r.warehouse})`,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-[#0F172A]">{r.sku}</p>
          <p className="text-[11px] text-[#64748B]">{r.warehouse}</p>
        </div>
      ),
    },
    {
      key: "expectedQty",
      header: "Expected",
      align: "right",
      sortValue: (r) => r.expectedQty,
      csvValue: (r) => r.expectedQty,
      render: (r) => <span>{formatNumber(r.expectedQty)}</span>,
    },
    {
      key: "goodQty",
      header: "QC Good /Quarantine",
      align: "right",
      csvValue: (r) => `${r.goodQty} / ${r.quarantinedQty}`,
      render: (r) => (
        <span>
          <strong className="text-[#059669]">{formatNumber(r.goodQty)}</strong> /{" "}
          <span className="text-[#B45309]">{formatNumber(r.quarantinedQty)}</span>
        </span>
      ),
    },
    {
      key: "directedBin",
      header: "Directed Putaway Bin",
      csvValue: (r) => r.directedBin,
      render: (r) => <span className="font-mono text-[12px] font-bold text-[#007AFF]">{r.directedBin}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
    {
      key: "action",
      header: "Action",
      align: "right",
      render: (r) =>
        r.status !== "COMPLETED" ? (
          <button
            type="button"
            onClick={() => {
              setRows((prev) => prev.map((x) => (x.id === r.id ? { ...x, status: "COMPLETED" } : x)));
              setToast(`Putaway ${r.asnNo} ke bin ${r.directedBin} selesai; saldo Available Stock otomatis bertambah.`);
            }}
            className="inline-flex items-center gap-1 rounded-lg bg-[#DCFCE7] px-2.5 py-1 text-[11.5px] font-semibold text-[#15803D]"
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            <span>Confirm Putaway</span>
          </button>
        ) : (
          <span className="text-[11.5px] text-[#64748B]">Putaway Done</span>
        ),
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="WAREHOUSE · INBOUND DOCK & QC"
        title="Receiving & Directed Putaway"
        description="Verifikasi penerimaan barang masuk (PO/ASN), pemisahan unit QC Quarantine, dan penempatan otomatis ke lokasi bin optimal."
      />

      <EnterprisePreviewBanner
        moduleName="Receiving & Directed Putaway"
        productionAlternative={{ label: "Buka Goods Receiving (GRN) Aktif", href: "/purchase/receiving" }}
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
        <EnterpriseKpiCard label="Inbound Shipments" value={formatNumber(rows.length)} icon={<PackageCheck className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Expected Units" value={formatNumber(rows.reduce((s, x) => s + x.expectedQty, 0))} />
        <EnterpriseKpiCard label="Good Units" value={formatNumber(rows.reduce((s, x) => s + x.goodQty, 0))} tone="emerald" />
        <EnterpriseKpiCard label="Quarantined Units" value={formatNumber(rows.reduce((s, x) => s + x.quarantinedQty, 0))} tone="amber" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.asnNo.toLowerCase().includes(q) || r.sku.toLowerCase().includes(q)}
        exportFilename="sentrix-receiving-putaway.csv"
      />
    </div>
  );
}
