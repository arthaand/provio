export type OpnameType = "FULL_OPNAME" | "CYCLE_COUNT" | "SPOT_CHECK";
export type OpnameStatus = "IN_PROGRESS" | "PENDING_APPROVAL" | "COMPLETED" | "CANCELLED";

export type OpnameSummary = {
  id: string;
  opname_no: string;
  warehouse_id: string;
  warehouse_code: string;
  warehouse_name: string;
  opname_type: OpnameType;
  status: OpnameStatus;
  category_filter: string;
  blind_count: boolean;
  notes: string;
  decision_note: string;
  created_by: string;
  submitted_by: string;
  approved_by: string;
  started_at: string;
  submitted_at: string | null;
  completed_at: string | null;
  total_items: number;
  counted_items: number;
  variance_items: number;
  surplus_units: number;
  shortage_units: number;
  variance_value: number;
  missing_cost_skus: number;
  variance_hidden: boolean;
};

export type OpnameItem = {
  id: string;
  variant_id: string;
  sku: string;
  barcode: string;
  product_name: string;
  variant_name: string;
  category: string;
  system_qty: number | null;
  system_qty_at_count: number | null;
  counted_qty: number | null;
  variance: number | null;
  cost_price: number;
  note: string;
  counted_by: string;
  counted_at: string | null;
  adjusted_qty: number | null;
};

export type OpnameDetail = OpnameSummary & { items: OpnameItem[] };

export const TYPE_LABEL: Record<OpnameType, string> = {
  CYCLE_COUNT: "Cycle Count (ABC)",
  FULL_OPNAME: "Full Opname",
  SPOT_CHECK: "Spot Check",
};

export const STATUS_LABEL: Record<OpnameStatus, string> = {
  IN_PROGRESS: "Sedang dihitung",
  PENDING_APPROVAL: "Menunggu persetujuan",
  COMPLETED: "Selesai",
  CANCELLED: "Dibatalkan",
};

export const STATUS_LABEL_EN: Record<OpnameStatus, string> = {
  IN_PROGRESS: "Counting",
  PENDING_APPROVAL: "Awaiting approval",
  COMPLETED: "Completed",
  CANCELLED: "Cancelled",
};

export function formatRupiah(n: number): string {
  return new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);
}

export function formatDateTime(iso: string | null, locale = "id"): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString(locale === "en" ? "en-GB" : "id-ID", { dateStyle: "medium", timeStyle: "short" });
}

export function signed(n: number): string {
  return n > 0 ? `+${n.toLocaleString("id-ID")}` : n.toLocaleString("id-ID");
}
