// Web app manifest of the PROViO Affiliate Portal. Its own id and scope make the
// portal install as a separate app from the merchant app (whose manifest is
// /manifest.webmanifest with scope "/"). The root service worker (/sw.js, scope
// "/") already controls /affiliate, which gives the installed app its offline page.
export const dynamic = "force-static";

export function GET() {
  const icons = [
    { src: "/pwa/icon-192.png", sizes: "192x192", type: "image/png" },
    { src: "/pwa/icon-512.png", sizes: "512x512", type: "image/png" },
    {
      src: "/pwa/maskable-192.png",
      sizes: "192x192",
      type: "image/png",
      purpose: "maskable",
    },
    {
      src: "/pwa/maskable-512.png",
      sizes: "512x512",
      type: "image/png",
      purpose: "maskable",
    },
  ];
  const manifest = {
    id: "/affiliate/",
    name: "PROViO Affiliate",
    short_name: "PROViO Affiliate",
    description:
      "Portal partner affiliate PROViO: referral, komisi, dan pencairan dana.",
    lang: "id",
    start_url: "/affiliate/dashboard",
    // "/affiliate" (no trailing slash) also covers /affiliate itself, where /affiliate/ redirects.
    scope: "/affiliate",
    display: "standalone",
    background_color: "#f5f5f7",
    theme_color: "#f5f5f7",
    categories: ["business", "finance"],
    icons,
    shortcuts: [
      { name: "Komisi", url: "/affiliate/commissions", icons: [icons[0]] },
      { name: "Pencairan", url: "/affiliate/payouts", icons: [icons[0]] },
      { name: "Referral", url: "/affiliate/referrals", icons: [icons[0]] },
    ],
  };
  return new Response(JSON.stringify(manifest), {
    headers: {
      "Content-Type": "application/manifest+json; charset=utf-8",
      "Cache-Control": "public, max-age=3600",
    },
  });
}
