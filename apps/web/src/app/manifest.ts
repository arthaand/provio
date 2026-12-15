import type { MetadataRoute } from "next";

/** What phones and desktops need to install PROViO as an app. */
export default function manifest(): MetadataRoute.Manifest {
  return {
    id: "/",
    name: "PROViO — Business Technology Platform",
    short_name: "PROViO",
    description: "Stok, pesanan, pembelian, iklan, dan laba rugi semua toko dalam satu aplikasi.",
    lang: "id",
    start_url: "/dashboard",
    scope: "/",
    display: "standalone",
    background_color: "#f5f5f7",
    theme_color: "#f5f5f7",
    categories: ["business", "finance", "productivity"],
    icons: [
      { src: "/pwa/icon-192.png", sizes: "192x192", type: "image/png" },
      { src: "/pwa/icon-512.png", sizes: "512x512", type: "image/png" },
      { src: "/pwa/maskable-192.png", sizes: "192x192", type: "image/png", purpose: "maskable" },
      { src: "/pwa/maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
    shortcuts: [
      { name: "Pesanan", url: "/orders", icons: [{ src: "/pwa/icon-192.png", sizes: "192x192" }] },
      { name: "Stok", url: "/inventory", icons: [{ src: "/pwa/icon-192.png", sizes: "192x192" }] },
      { name: "Profit & Loss", url: "/finance/profit-loss", icons: [{ src: "/pwa/icon-192.png", sizes: "192x192" }] },
    ],
  };
}
