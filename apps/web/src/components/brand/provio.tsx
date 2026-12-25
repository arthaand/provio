import { Boxes, Landmark, Megaphone, ShoppingBag, Sparkles, Store, type LucideIcon } from "lucide-react";
import Image from "next/image";
import { cn } from "@/lib/utils/format";

// Official PROViO artwork, taken from the PROViO app (provio/public): icon.png as-is and
// the wordmark of logo.png cut out with its white background made transparent.
const PROVIO_ICON = "/brand/provio-icon.png";
const PROVIO_WORDMARK = "/brand/provio-wordmark.png"; // 746 x 131

/** The PROViO symbol (official icon). */
export function ProvioAppIcon({ className, priority = false }: { className?: string; priority?: boolean }) {
  return (
    <Image
      src={PROVIO_ICON}
      alt=""
      aria-hidden="true"
      width={512}
      height={512}
      priority={priority}
      className={cn("shrink-0 object-contain drop-shadow-[0_6px_16px_rgba(64,72,255,0.28)]", className)}
    />
  );
}

/** The PROViO wordmark (official logo lettering). */
export function ProvioWordmark({ className }: { className?: string }) {
  return (
    <Image
      src={PROVIO_WORDMARK}
      alt="PROViO"
      width={746}
      height={131}
      priority
      className={cn("h-auto object-contain", className)}
    />
  );
}


export type Product = {
  name: string;
  /** One word for the dock. */
  short: string;
  category: string;
  /** What the product does. Every capability named here and in features exists today. */
  description: string;
  descriptionEn: string;
  features: string[];
  icon: LucideIcon;
  /** Glyph colour (the product colour; the glass itself is clear). */
  ink: string;
  /** Faint colour wash inside the clear glass. */
  tint: string;
};

// The PROViO product ecosystem. Icons and colours match the workspace switcher in the app.
export const PRODUCTS: Product[] = [
  {
    name: "Inventory",
    short: "Inventory",
    category: "Central Inventory & Warehouse",
    description:
      "Satu sumber data stok untuk semua gudang dan channel, dengan sinkronisasi ke marketplace dan peramalan kebutuhan stok.",
    descriptionEn:
      "A single source of stock truth across all warehouses and channels, with marketplace sync and demand forecasting.",
    features: ["Inventory", "Warehouse", "SyncHub", "Demand Engine"],
    icon: Boxes,
    ink: "text-[#007AFF]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(0,122,255,0.28),transparent_70%)]",
  },
  {
    name: "Commerce",
    short: "Omnichannel",
    category: "Sentrix Omnichannel, Orders & Mini POS",
    description:
      "Pesanan marketplace, kasir toko, dan penjualan offline dikelola dari satu tempat, termasuk retur dan alokasi stok per channel.",
    descriptionEn:
      "Manage marketplace orders, store POS, and offline sales in one place, including returns and per-channel stock allocation.",
    features: ["Sentrix Omnichannel", "Marketplace Orders", "Mini POS", "Offline Sales"],
    icon: Store,
    ink: "text-[#EA580C]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(234,88,12,0.28),transparent_70%)]",
  },
  {
    name: "Procure",
    short: "Purchasing",
    category: "Purchasing & Procurement Management",
    description:
      "Alur pembelian dari Purchase Order, persetujuan, hingga penerimaan barang yang langsung menambah stok dan memperbarui HPP.",
    descriptionEn:
      "End-to-end purchasing from Purchase Orders and approvals to goods receiving that updates stock and COGS automatically.",
    features: ["Purchase Orders", "Suppliers", "Goods Receiving"],
    icon: ShoppingBag,
    ink: "text-[#1C3D8F]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(28,61,143,0.26),transparent_70%)]",
  },
  {
    name: "Insight",
    short: "Analytics",
    category: "Business Intelligence & Analytics",
    description:
      "Analisis omzet, profit, dan performa per produk, channel, dan waktu, lengkap dengan deteksi risiko penjualan dan retur.",
    descriptionEn:
      "Analyze revenue, profit, and performance by product, channel, and time, complete with sales and return risk detection.",
    features: ["Revenue & Profit", "Heat Map", "SKU Performance", "Risk Analysis"],
    icon: Sparkles,
    ink: "text-[#7C3AED]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(124,58,237,0.28),transparent_70%)]",
  },
  {
    name: "Growth",
    short: "Marketing",
    category: "Marketing, AdEngine & AI Ads Automation",
    description:
      "Pantau biaya dan hasil Shopee Ads, terima rekomendasi AI, lalu jalankan optimasi lewat persetujuan dan aturan otomatis.",
    descriptionEn:
      "Track Shopee Ads spend and results, receive AI recommendations, and run optimizations via approvals and automated rules.",
    features: ["PROViO AdEngine", "Marketing Funnel", "Ad Cost & CPS", "AI Ads Automation"],
    icon: Megaphone,
    ink: "text-[#0284C7]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(2,132,199,0.28),transparent_70%)]",
  },
  {
    name: "Finance",
    short: "Finance",
    category: "Financial, Settlement & Cost Management",
    description:
      "Laba rugi, dana cair marketplace, dan biaya operasional dalam satu laporan, dari penjualan kotor sampai laba bersih.",
    descriptionEn:
      "Profit & loss, marketplace settlements, and operating expenses in one report—from gross sales to net profit.",
    features: ["P&L Overview", "Escrow & Settlements", "Cost Management", "Expense Ledger"],
    icon: Landmark,
    ink: "text-[#059669]",
    tint: "bg-[radial-gradient(circle_at_50%_85%,rgba(5,150,105,0.28),transparent_70%)]",
  },
];

/** "Inventory, Commerce, …, dan Finance", for page descriptions. */
export const PRODUCT_NAMES = new Intl.ListFormat("id-ID").format(PRODUCTS.map((p) => p.name));

/**
 * Product icon as clear macOS "Liquid Glass": an almost transparent frosted tile that lets
 * the background through, a bright glass rim and sheen, and the glyph in the product colour.
 */
export function ProductTile({ product, className }: { product: Product; className?: string }) {
  const Icon = product.icon;
  return (
    <span
      className={cn(
        "provio-product-tile relative isolate flex shrink-0 items-center justify-center overflow-hidden rounded-[26%]",
        "border border-white/80 bg-gradient-to-b from-white/45 via-white/20 to-white/10",
        "backdrop-blur-2xl backdrop-saturate-[1.8]",
        "shadow-[0_1px_2px_rgba(0,0,0,0.06),0_8px_22px_-8px_rgba(0,0,0,0.22)]",
        className,
      )}
      aria-hidden="true"
    >
      {/* Faint product-colour light caught inside the glass. */}
      <span className={cn("pointer-events-none absolute inset-0", product.tint)} />
      {/* Glass thickness: bright top rim, soft shade at the bottom edge. */}
      <span className="provio-product-rim pointer-events-none absolute inset-0 rounded-[inherit] shadow-[inset_0_1px_1.5px_rgba(255,255,255,0.95),inset_0_-1px_2px_rgba(0,0,0,0.06),inset_0_0_0_0.5px_rgba(255,255,255,0.4)]" />
      {/* Curved specular reflection on the upper half. */}
      <span className="provio-product-sheen pointer-events-none absolute -inset-x-2 -top-2 h-[55%] rounded-b-[70%] bg-gradient-to-b from-white/75 via-white/30 to-white/0" />
      <Icon
        className={cn(
          "provio-product-glyph relative h-[52%] w-[52%] drop-shadow-[0_1px_0_rgba(255,255,255,0.9)] drop-shadow-[0_2px_6px_rgba(0,0,0,0.12)]",
          product.ink,
        )}
        strokeWidth={2.1}
      />
    </span>
  );
}
