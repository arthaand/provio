// Contract: services/api/internal/growth/promotion.go and promotion_run.go.

export type Kind = "DISCOUNT" | "VOUCHER" | "BUNDLE" | "ADD_ON" | "TOP_PICKS" | "FOLLOW_PRIZE" | "FLASH_SALE";

export const KINDS: Record<Kind, { label: string; text: string }> = {
  DISCOUNT: { label: "Discount", text: "Diskon harga untuk produk yang dipilih. Paling cocok untuk stok lama yang marginnya masih kuat." },
  VOUCHER: { label: "Voucher", text: "Potongan dengan minimum belanja, untuk seluruh toko atau produk tertentu." },
  BUNDLE: { label: "Bundle Deal", text: "Potongan jika pembeli mengambil beberapa barang sekaligus. Menghemat biaya tetap per pesanan." },
  ADD_ON: { label: "Add-on Deal", text: "Produk tambahan dengan harga hemat saat produk utama dibeli." },
  TOP_PICKS: { label: "Top Picks", text: "Koleksi produk pilihan yang tampil di halaman produk toko. Tanpa potongan harga, dan hanya satu koleksi yang aktif." },
  FOLLOW_PRIZE: { label: "Follow Prize", text: "Voucher untuk pembeli yang mulai mengikuti toko." },
  FLASH_SALE: { label: "Flash Sale", text: "Harga khusus pada satu sesi. Tersedia jika toko dan produknya memenuhi syarat Shopee." },
};

export type PromoDraft = {
  kind: Kind;
  name: string;
  starts_at: string;
  ends_at: string;
  product_ids: string[];
  add_on_ids: string[];
  percent: number;
  amount: number;
  max_amount: number;
  min_spend: number;
  quantity: number;
  code: string;
  min_items: number;
  buyer_limit: number;
  timeslot_id: number;
  allow_loss: boolean;
};

export type ForecastLine = {
  product_id: string;
  name: string;
  image_url: string;
  price: number;
  promo_price: number;
  before: number | null;
  after: number | null;
  break_even_pct: number | null;
  loss: boolean;
};
export type Forecast = { lines: ForecastLine[]; losing: number; unknown: number; order_profit: number | null; max_cost: number };

export type Recommendation = { title: string; goal: string; reasons: string[]; draft: PromoDraft; forecast: Forecast; monthly: number | null; uptake: number; break_even: number | null };

export type PromoProduct = {
  id: string;
  item_id: number;
  name: string;
  sku: string;
  image_url: string;
  stock: number;
  price: number;
  cost: number | null;
  units_30d: number;
  units_90d?: number;
  days_unsold?: number | null;
  orders_30d: number;
  on_sale: boolean;
};

export type DeadStockItem = {
  product_id: string;
  name: string;
  sku: string;
  image_url: string;
  tier: "DEAD" | "OVERSTOCK";
  stock: number;
  dead_units: number;
  price: number;
  cost: number | null;
  stock_cost_value: number | null;
  stock_retail_value: number;
  stock_value: number;
  dead_value: number;
  units_30d: number;
  units_90d: number;
  days_unsold: number | null;
  on_sale: boolean;
  suggested_kind: Kind;
  anchor_product_id?: string;
  anchor_product_name?: string;
  recommended_discount_pct: number;
  max_safe_discount_pct: number;
  est_promo_price: number;
  est_unit_profit: number | null;
  est_cash_recovery: number;
  reason: string;
};

export type Promotion = {
  id: string;
  kind: Kind;
  external_id: string;
  name: string;
  starts_at: string | null;
  ends_at: string | null;
  status: "UPCOMING" | "RUNNING" | "ENDED" | "FAILED" | "UNKNOWN" | "SENDING";
  source: "PROVIO" | "SHOPEE";
  plan: PromoDraft;
  quantity: number;
  used: number;
  problem: string;
  created_at: string;
  result: {
    days: number;
    hours?: number;
    orders: number;
    orders_before: number;
    units?: number;
    units_before?: number;
    revenue?: number;
    revenue_before?: number;
    total_profit?: number;
    total_profit_before?: number;
    profit_per_day: number;
    profit_per_day_before: number;
  } | null;
};

export type Overview = {
  channel_account_id: string;
  shop_name: string;
  economics: { payout_rate: number; fixed_fee: number; order_cost: number; cost_share: number; settled: number };
  median_order: number;
  orders_30d: number;
  one_product_pct: number;
  recommendations: Recommendation[];
  warnings: { product_id: string; name: string; image_url: string; units_30d: number; price: number; profit: number; lost_30d: number; break_even: number; safer_price: number }[];
  dead_stock?: DeadStockItem[];
  promotions: Promotion[];
  products: PromoProduct[];
  last_order_at: string | null;
};

export type SyncResult = { found: number; problems: Partial<Record<Kind, string>> };
export type FlashSlot = { id: number; starts_at: string; ends_at: string };

export const promotionKey = (account: string) => ["growth-promotions", account] as const;

const idr = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 0 });
export const rupiah = (v: number) => `${Math.round(v) < 0 ? "−" : ""}Rp${idr.format(Math.abs(Math.round(v)))}`;

const moment = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" });
export const when = (iso: string) => moment.format(new Date(iso));
