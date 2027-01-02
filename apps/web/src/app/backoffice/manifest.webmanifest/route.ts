// Web app manifest of the PROViO Backoffice. Its own id and scope make the
// backoffice install as a separate app from the merchant app (/manifest.webmanifest,
// scope "/") and the affiliate portal (/affiliate/). The root service worker
// (/sw.js, scope "/") already controls /backoffice and never caches its pages
// or API, so the installed app always shows live data (offline page otherwise).
export const dynamic = "force-static";

export function GET() {
  const icons = [
    { src: "/pwa/icon-192.png", sizes: "192x192", type: "image/png" },
    { src: "/pwa/icon-512.png", sizes: "512x512", type: "image/png" },
    { src: "/pwa/maskable-192.png", sizes: "192x192", type: "image/png", purpose: "maskable" },
    { src: "/pwa/maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
  ];
  const manifest = {
    id: "/backoffice/",
    name: "PROViO Backoffice",
    short_name: "PROViO Backoffice",
    description: "Backoffice platform PROViO: langganan, transaksi, live chat, dan analytics pengunjung.",
    lang: "id",
    start_url: "/backoffice/dashboard",
    scope: "/backoffice/",
    display: "standalone",
    orientation: "any",
    background_color: "#f5f5f7",
    theme_color: "#0f172a",
    categories: ["business", "productivity"],
    icons,
    shortcuts: [
      { name: "Transaksi", url: "/backoffice/transactions", icons: [icons[0]] },
      { name: "Live Chat", url: "/backoffice/chat", icons: [icons[0]] },
      { name: "Analytics", url: "/backoffice/analytics", icons: [icons[0]] },
    ],
  };
  return new Response(JSON.stringify(manifest), {
    headers: {
      "Content-Type": "application/manifest+json; charset=utf-8",
      "Cache-Control": "public, max-age=3600",
    },
  });
}
