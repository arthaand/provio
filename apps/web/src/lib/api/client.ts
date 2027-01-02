// Central API client for browser code. All calls go to /api/v1 on this origin
// (proxied to the Go API). The session cookie is HttpOnly and sent automatically.

export type ApiIssue = { index: number; code: string; message: string };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public issues?: ApiIssue[],
    public details?: Record<string, unknown>,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

type Query = Record<string, string | number | boolean | undefined | null>;

type Options = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  query?: Query;
  headers?: Record<string, string>;
};

function buildURL(path: string, query?: Query): string {
  const url = "/api/v1" + path;
  if (!query) return url;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v !== undefined && v !== null && v !== "") params.set(k, String(v));
  }
  const qs = params.toString();
  return qs ? `${url}?${qs}` : url;
}

let activeStoreScopeHeader = "";

/**
 * Synchronizes the active Store ID / code chosen in TopBarStoreSwitcher with the
 * central API client so store-scoped backend endpoints receive X-Store-ID automatically.
 */
export function setActiveStoreHeader(storeIdOrCode: string): void {
  activeStoreScopeHeader = storeIdOrCode.trim();
}

function shouldAttachActiveStoreHeader(path: string): boolean {
  if (!activeStoreScopeHeader || activeStoreScopeHeader === "ALL" || activeStoreScopeHeader === "NONE") {
    return false;
  }
  if (
    path === "/me" ||
    path.startsWith("/auth/") ||
    path.startsWith("/seller-stores") ||
    path.startsWith("/seller/")
  ) {
    return false;
  }
  return true;
}

export async function api<T>(path: string, opts: Options = {}): Promise<T> {
  const method = opts.method ?? "GET";
  const headers: Record<string, string> = { Accept: "application/json", ...opts.headers };
  const hasExplicitStore =
    opts.query !== undefined && Object.prototype.hasOwnProperty.call(opts.query, "store_id");
  const explicitStore = hasExplicitStore && opts.query?.store_id !== null && opts.query?.store_id !== undefined
    ? String(opts.query.store_id).trim()
    : "";
  if (!headers["X-Store-ID"]) {
    if (hasExplicitStore) {
      const upper = explicitStore.toUpperCase();
      if (explicitStore && upper !== "ALL" && upper !== "ALL_STORES" && upper !== "NONE") {
        headers["X-Store-ID"] = explicitStore;
      }
    } else if (shouldAttachActiveStoreHeader(path)) {
      headers["X-Store-ID"] = activeStoreScopeHeader;
    }
  }
  // The API rejects state-changing requests without a JSON content type (CSRF guard).
  if (method !== "GET") headers["Content-Type"] = "application/json";

  let res: Response;
  try {
    res = await fetch(buildURL(path, opts.query), {
      method,
      headers,
      body:
        opts.body === undefined
          ? method === "GET"
            ? undefined
            : "{}"
          : typeof opts.body === "string"
            ? opts.body
            : JSON.stringify(opts.body),
      credentials: "same-origin",
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "network_error", "Tidak dapat terhubung ke server PROViO.");
  }

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!res.ok) {
    const err = (data as { error?: Record<string, unknown> & { code?: string; message?: string; issues?: ApiIssue[] } } | null)?.error;
    // Backoffice and affiliate calls handle their own 401 (redirect to
    // /backoffice/login or /affiliate/login), never the merchant login.
    if (
      res.status === 401 &&
      typeof window !== "undefined" &&
      !path.startsWith("/auth/") &&
      !path.startsWith("/backoffice/") &&
      !path.startsWith("/affiliate/")
    ) {
      const next = encodeURIComponent(window.location.pathname);
      window.location.assign(`/login?next=${next}`);
    }
    throw new ApiError(res.status, err?.code ?? "http_error", err?.message ?? `HTTP ${res.status}`, err?.issues, err);
  }
  return data as T;
}

/**
 * Downloads a file endpoint (e.g. CSV export) with the same session and store
 * scope as api(), and saves it under the server's file name.
 */
export async function apiDownload(path: string, query?: Query, fallbackName = "export.csv"): Promise<void> {
  const headers: Record<string, string> = {};
  if (shouldAttachActiveStoreHeader(path)) headers["X-Store-ID"] = activeStoreScopeHeader;
  let res: Response;
  try {
    res = await fetch(buildURL(path, query), { headers, credentials: "same-origin", cache: "no-store" });
  } catch {
    throw new ApiError(0, "network_error", "Tidak dapat terhubung ke server PROViO.");
  }
  if (!res.ok) {
    let message = `HTTP ${res.status}`;
    let code = "http_error";
    try {
      const err = ((await res.json()) as { error?: { code?: string; message?: string } }).error;
      message = err?.message ?? message;
      code = err?.code ?? code;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, code, message);
  }
  const name = /filename="?([^";]+)"?/i.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? fallbackName;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 2000);
}

/** The UI language outside React (set by the LocaleProvider on <html lang>). */
function isEnglish(): boolean {
  return typeof document !== "undefined" && document.documentElement.lang === "en";
}

/** Messages for the plan errors the API sends as a code with figures. */
function planErrorMessage(err: ApiError): string | null {
  const en = isEnglish();
  const d = err.details ?? {};
  const num = (v: unknown) => new Intl.NumberFormat(en ? "en-US" : "id-ID").format(Number(v) || 0);
  switch (err.code) {
    case "plan_limit_reached": {
      const plan = String(d.plan ?? "");
      const stores = d.kind === "stores";
      if (en) {
        return `The ${plan} plan allows ${num(d.max)} ${stores ? "store(s)" : "user(s)"} (${num(d.used)} in use). Upgrade your plan to add more.`;
      }
      return `Paket ${plan} maksimal ${num(d.max)} ${stores ? "toko" : "user"} (terpakai ${num(d.used)}). Upgrade paket untuk menambah ${stores ? "toko" : "member"}.`;
    }
    case "order_quota_exceeded":
      return en
        ? `${num(d.count)} order(s) are past this month's order quota and cannot be processed. Upgrade your plan or top up order quota on the Billing page.`
        : `${num(d.count)} pesanan melewati kuota pesanan bulan ini dan belum bisa diproses. Upgrade paket atau top up kuota pesanan di halaman Langganan.`;
    case "module_forbidden":
      return en
        ? "This feature is not included in your plan or access. Upgrade your plan on the Billing page."
        : "Fitur ini tidak termasuk paket atau hak akses Anda. Upgrade paket di halaman Langganan.";
    case "feature_disabled":
      return en ? "This feature is not available yet." : "Fitur ini belum tersedia.";
  }
  return null;
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    const planMsg = planErrorMessage(err);
    if (planMsg) return planMsg;
    switch (err.status) {
      case 0:
        return err.message;
      case 403:
        return "Anda tidak memiliki izin untuk tindakan ini.";
      case 404:
        return "Data tidak ditemukan.";
      default:
        return err.message;
    }
  }
  return "Terjadi kesalahan yang tidak terduga.";
}
