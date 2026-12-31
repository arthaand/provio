import type { TranslationParams } from "@/lib/i18n";

type T = (idText: string, enText: string, params?: TranslationParams) => string;

/** Named audit events (written by the API) → plain-language sentence. */
function eventLabel(code: string, t: T): string | null {
  const m: Record<string, [string, string]> = {
    INVENTORY_SYNC_JOB_QUEUED: ["Sinkronisasi stok dijadwalkan", "Stock sync scheduled"],
    PRODUCT_SYNC_JOB_QUEUED: ["Sinkronisasi produk dijadwalkan", "Product sync scheduled"],
    SUPPLIER_CREATED: ["Menambah supplier", "Added a supplier"],
    SUPPLIER_UPDATED: ["Mengubah data supplier", "Updated a supplier"],
    SUPPLIER_DELETED: ["Menghapus supplier", "Deleted a supplier"],
    PO_CREATED: ["Membuat purchase order", "Created a purchase order"],
    PO_UPDATED: ["Mengubah purchase order", "Updated a purchase order"],
    PO_SUBMITTED: ["Mengajukan purchase order", "Submitted a purchase order"],
    PO_APPROVED: ["Menyetujui purchase order", "Approved a purchase order"],
    PO_ORDERED: ["Memesan ke supplier", "Placed the order with the supplier"],
    PO_CANCELLED: ["Membatalkan purchase order", "Cancelled a purchase order"],
    PO_COST_ADDED: ["Menambah biaya ke purchase order", "Added a cost to a purchase order"],
    GRN_POSTED: ["Mencatat penerimaan barang", "Recorded a goods receipt"],
    LOGIN_SUCCESS: ["Masuk ke akun", "Signed in"],
    LOGIN_FAILED: ["Gagal masuk (password salah)", "Failed sign-in attempt"],
    LOGOUT: ["Keluar dari akun", "Signed out"],
    SHOPEE_PARTNER_CONFIG_SAVED: ["Menyimpan pengaturan aplikasi Shopee", "Saved Shopee app settings"],
  };
  const hit = m[code];
  return hit ? t(hit[0], hit[1]) : null;
}

/** API resources (path after /api/v1/) → plain names. Longest prefix wins. */
const RESOURCES: [string, string, string][] = [
  ["purchase/costs/apply-all", "semua biaya pembelian (HPP)", "all purchase costs (COGS)"],
  ["purchase/costs", "biaya pembelian (HPP)", "purchase costs (COGS)"],
  ["purchase/orders", "purchase order", "a purchase order"],
  ["growth/profit-optimization/simulate", "simulasi optimasi profit", "a profit optimization simulation"],
  ["growth/profit-optimization/target-plan", "rencana target profit", "a profit target plan"],
  ["growth/profit-optimization/apply", "rekomendasi optimasi profit", "profit optimization recommendations"],
  ["growth/promotions", "promosi marketplace", "a marketplace promotion"],
  ["growth/approvals", "persetujuan Growth", "a Growth approval"],
  ["growth/rules", "aturan Growth", "a Growth rule"],
  ["billing/transactions", "status pembayaran tagihan", "a billing payment status"],
  ["billing/tokens/checkout", "pembelian token", "a token purchase"],
  ["billing/checkout", "pembayaran paket", "a plan payment"],
  ["sync-hub/conflicts", "konflik sinkronisasi", "a sync conflict"],
  ["sync-hub/settings", "pengaturan sinkronisasi", "sync settings"],
  ["sync-hub/products/sync", "sinkronisasi produk", "a product sync"],
  ["sync-hub/inventory/sync", "sinkronisasi stok", "a stock sync"],
  ["sync-hub/jobs", "proses sinkronisasi", "a sync job"],
  ["settings/reports/preview", "pratinjau laporan", "a report preview"],
  ["settings/reports", "pengaturan laporan", "report settings"],
  ["integrations/shopee/authorize", "koneksi akun Shopee", "a Shopee account connection"],
  ["integrations/tiktok/authorize", "koneksi akun TikTok Shop", "a TikTok Shop account connection"],
  ["integrations/shopee/sync-all", "sinkronisasi semua data Shopee", "a full Shopee data sync"],
  ["integrations/channel-accounts", "akun marketplace", "a marketplace account"],
  ["integrations", "integrasi marketplace", "a marketplace integration"],
  ["seller-stores", "toko", "a store"],
  ["seller/members", "anggota tim", "a team member"],
  ["demand/replenishments", "usulan restock", "a restock suggestion"],
  ["inventory/movements", "pergerakan stok", "a stock movement"],
  ["insight/profitos/costs", "biaya di Insight", "an Insight cost"],
  ["commerce/offline-orders", "transaksi kasir / offline", "an offline / cashier sale"],
  ["returns", "retur pesanan", "an order return"],
  ["products", "produk", "a product"],
  ["orders", "pesanan", "an order"],
];

function resourceOf(path: string, t: T): string {
  const p = path.replace(/^\/?api\/v1\//, "").replace(/^\//, "");
  let best: [string, string, string] | null = null;
  for (const r of RESOURCES) if ((p === r[0] || p.startsWith(r[0] + "/")) && (!best || r[0].length > best[0].length)) best = r;
  if (best) return t(best[1], best[2]);
  const last = p.split("/").filter((s) => s && !s.startsWith("{")).pop() ?? p;
  return last.replace(/[-_]/g, " ");
}

/** Plain-language description of an audit action (event code or "METHOD /api/v1/path"). */
export function describeAuditAction(action: string, t: T): string {
  const ev = eventLabel(action, t);
  if (ev) return ev;
  const m = /^(GET|POST|PUT|PATCH|DELETE)\s+(\S+)$/.exec(action.trim());
  if (!m) {
    const words = action.toLowerCase().replace(/_/g, " ");
    return words.charAt(0).toUpperCase() + words.slice(1);
  }
  const [, method, path] = m;
  const res = resourceOf(path, t);
  if (/\/delete$/.test(path) || method === "DELETE") return t("Menghapus {r}", "Deleted {r}", { r: res });
  if (/\/(preview|simulate)$/.test(path)) return t("Melihat {r}", "Viewed {r}", { r: res });
  if (/\/(sync|sync-all|control)$/.test(path)) return t("Menjalankan {r}", "Ran {r}", { r: res });
  if (/\/(authorize)$/.test(path)) return t("Memulai {r}", "Started {r}", { r: res });
  if (/\/(apply|apply-all|decide|resolve|actions|send|refresh)$/.test(path)) return t("Memproses {r}", "Processed {r}", { r: res });
  if (method === "PUT" || method === "PATCH") return t("Mengubah {r}", "Updated {r}", { r: res });
  return t("Menambah {r}", "Added {r}", { r: res });
}

/** Area of the app an audit entry belongs to. */
export function describeAuditModule(entityType: string, t: T): string {
  const m: Record<string, [string, string]> = {
    purchase: ["Pembelian", "Purchasing"],
    purchase_order: ["Purchase order", "Purchase orders"],
    supplier: ["Supplier", "Suppliers"],
    growth: ["Growth", "Growth"],
    billing: ["Tagihan & paket", "Billing & plan"],
    auth: ["Login & keamanan", "Sign-in & security"],
    sync_job: ["Sinkronisasi", "Sync"],
    "sync-hub": ["Sinkronisasi", "Sync"],
    settings: ["Pengaturan", "Settings"],
    integrations: ["Integrasi marketplace", "Marketplace integration"],
    shopee_partner_config: ["Integrasi marketplace", "Marketplace integration"],
    "seller-stores": ["Toko", "Stores"],
    seller: ["Anggota tim", "Team"],
    demand: ["Prediksi permintaan", "Demand planning"],
    inventory: ["Stok", "Stock"],
    insight: ["Insight", "Insight"],
    commerce: ["Commerce", "Commerce"],
    returns: ["Retur", "Returns"],
  };
  const key = (entityType || "").toLowerCase();
  const hit = m[key];
  if (hit) return t(hit[0], hit[1]);
  if (!key || key === "general") return t("Umum", "General");
  return key.replace(/[-_]/g, " ").replace(/^\w/, (c) => c.toUpperCase());
}

/** Friendly role name. */
export function describeAuditRole(role: string, actorType: string, t: T): string {
  const r = (role || "").toUpperCase();
  const m: Record<string, [string, string]> = {
    OWNER: ["Owner", "Owner"],
    BUSINESS_OWNER: ["Owner", "Owner"],
    SUPER_ADMIN: ["Admin", "Admin"],
    ADMIN: ["Admin", "Admin"],
    STAFF: ["Staf", "Staff"],
    USER: ["Pengguna", "User"],
    SYSTEM: ["Otomatis oleh sistem", "Automatic (system)"],
    PROVIDER: ["Marketplace", "Marketplace"],
  };
  const hit = m[r] ?? m[(actorType || "").toUpperCase()];
  if (hit) return t(hit[0], hit[1]);
  return r ? r.charAt(0) + r.slice(1).toLowerCase().replace(/_/g, " ") : t("Pengguna", "User");
}

export type AuditResult = "ok" | "denied" | "failed";

export function auditResultOf(status?: number): AuditResult {
  if (status === undefined || status < 400) return "ok";
  if (status === 401 || status === 403) return "denied";
  return "failed";
}

/** Kind of change an audit entry records — shown as a coloured type badge and used as a filter. */
export type AuditActionType = "create" | "update" | "delete" | "process" | "view" | "access" | "other";

export const AUDIT_ACTION_TYPES: AuditActionType[] = ["create", "update", "delete", "process", "view", "access", "other"];

/** Classifies an audit action (event code or "METHOD /api/v1/path"), mirroring describeAuditAction. */
export function auditActionTypeOf(action: string): AuditActionType {
  const a = action.trim();
  const m = /^(GET|POST|PUT|PATCH|DELETE)\s+(\S+)$/.exec(a);
  if (!m) {
    const code = a.toUpperCase();
    if (/^(LOGIN|LOGOUT)|_LOGIN|_LOGOUT|SIGN_?IN|SIGN_?OUT/.test(code)) return "access";
    if (/_(DELETED|REMOVED|PURGED)$/.test(code)) return "delete";
    if (/_(CREATED|ADDED|POSTED|REGISTERED)$/.test(code)) return "create";
    if (/_(UPDATED|SAVED|CHANGED|EDITED)$/.test(code)) return "update";
    if (/_(QUEUED|SUBMITTED|APPROVED|ORDERED|CANCELLED|REJECTED|SYNCED|APPLIED|SENT)$/.test(code)) return "process";
    return "other";
  }
  const [, method, path] = m;
  if (/\/delete$/.test(path) || method === "DELETE") return "delete";
  if (/\/(preview|simulate)$/.test(path) || method === "GET") return "view";
  if (/\/(sync|sync-all|control|authorize|apply|apply-all|decide|resolve|actions|send|refresh)$/.test(path)) return "process";
  if (method === "PUT" || method === "PATCH") return "update";
  return "create";
}

export function describeAuditActionType(type: AuditActionType, t: T): string {
  switch (type) {
    case "create":
      return t("Tambah", "Create");
    case "update":
      return t("Ubah", "Update");
    case "delete":
      return t("Hapus", "Delete");
    case "process":
      return t("Proses", "Process");
    case "view":
      return t("Lihat", "View");
    case "access":
      return t("Login / Logout", "Sign-in / out");
    default:
      return t("Lainnya", "Other");
  }
}
