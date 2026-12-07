import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

const dateTime = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const number = new Intl.NumberFormat("id-ID");

export function formatDateTime(value: string | null | undefined): string {
  if (!value) return "—";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "—" : dateTime.format(d);
}

export function formatNumber(value: number | null | undefined): string {
  return value === null || value === undefined ? "—" : number.format(value);
}

export function shortId(id: string | null | undefined): string {
  return id ? id.slice(0, 8) : "—";
}

// Indonesian labels for statuses returned by the API.
const statusLabels: Record<string, string> = {
  MATCHED: "Sesuai",
  MISMATCHED: "Tidak Sesuai",
  WAITING: "Menunggu",
  NEEDS_REVIEW: "Memerlukan Pemeriksaan",
  COMPLETED: "Selesai",
  PENDING: "Tertunda",
  RUNNING: "Berjalan",
  SUCCEEDED: "Berhasil",
  FAILED: "Gagal",
  CANCELLED: "Dibatalkan",
  CONFLICT: "Konflik",
  SYNCED: "Tersinkron",
  SKIPPED: "Dilewati",
  CONNECTED: "Terhubung",
  DISCONNECTED: "Terputus",
  AUTHORIZED: "Terotorisasi",
  EXPIRED: "Kedaluwarsa",
  REVOKED: "Dicabut",
  HEALTHY: "Sehat",
  DEGRADED: "Menurun",
  UNHEALTHY: "Bermasalah",
  UNKNOWN: "Belum diketahui",
  ACTIVE: "Aktif",
  REQUESTED: "Menunggu persetujuan",
  EXECUTED: "Dijalankan",
  SUPPORTED: "Didukung",
  VERIFICATION_REQUIRED: "Perlu verifikasi",
  NOT_SUPPORTED: "Tidak didukung",
  COMPLIANCE_APPROVAL_REQUIRED: "Perlu persetujuan compliance",
  NONE: "—",
  SCHEDULED: "Dijadwalkan",
  EXHAUSTED: "Habis",
  INACTIVE: "Nonaktif",
  ARCHIVED: "Diarsipkan",
  RELEASED: "Dilepas",
  COMMITTED: "Terjual",
};

export const MOVEMENT_LABELS: Record<string, string> = {
  OPENING_BALANCE: "Saldo awal",
  PURCHASE_RECEIPT: "Penerimaan pembelian",
  SALES_RESERVATION: "Reservasi penjualan",
  SALES_COMMIT: "Penjualan selesai",
  RESERVATION_RELEASE: "Reservasi dilepas",
  CUSTOMER_RETURN: "Retur pelanggan",
  SUPPLIER_RETURN: "Retur ke pemasok",
  STOCK_ADJUSTMENT: "Penyesuaian stok",
  STOCK_TRANSFER_OUT: "Transfer keluar",
  STOCK_TRANSFER_IN: "Transfer masuk",
  STOCK_DAMAGE: "Stok rusak",
  STOCK_LOSS: "Stok hilang",
  STOCK_FOUND: "Stok ditemukan",
  STOCK_COUNT_ADJUSTMENT: "Penyesuaian stock opname",
};

export function statusLabel(status: string | null | undefined): string {
  if (!status) return "—";
  return statusLabels[status] ?? status;
}
