import type { NextConfig } from "next";

// The browser talks only to this Next.js origin. /api/v1/* is proxied to the
// SENTRIX Go API, so the HttpOnly session cookie stays same-origin and is never
// readable by JavaScript.
//
// Per-request nonce Content-Security-Policy for HTML routes is generated in
// `src/middleware.ts` (`'nonce-<id>' 'strict-dynamic'` + `connect-src 'self' https:` in prod).
const apiURL = process.env.SENTRIX_API_URL ?? "http://localhost:5001";

const baseSecurityHeaders = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "X-DNS-Prefetch-Control", value: "off" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
  { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains; preload" },
];

const apiSecurityHeaders = [
  ...baseSecurityHeaders,
  { key: "Content-Security-Policy", value: "default-src 'none'; frame-ancestors 'none'" },
];

const nextConfig: NextConfig = {
  poweredByHeader: false,
  typescript: {
    ignoreBuildErrors: process.env.SKIP_BUILD_TYPECHECK === "1",
  },
  eslint: {
    ignoreDuringBuilds: process.env.SKIP_BUILD_TYPECHECK === "1",
  },
  // Next streams metadata into <body> for everything but known bots, and browsers
  // ignore a manifest link there: PROViO could not be installed as an app. Matching
  // every user agent keeps it in <head>.
  htmlLimitedBots: /.*/,
  async rewrites() {
    return [{ source: "/api/v1/:path*", destination: `${apiURL}/api/v1/:path*` }];
  },
  // Old address of the SKU mapping page, still in links people saved.
  async redirects() {
    return [{ source: "/sync-hub/sku-mappings", destination: "/sync/sku-mapping", permanent: true }];
  },
  async headers() {
    return [
      { source: "/:path*", headers: baseSecurityHeaders },
      { source: "/api/:path*", headers: apiSecurityHeaders },
      // A stored copy would keep an old service worker in charge.
      { source: "/sw.js", headers: [{ key: "Cache-Control", value: "no-cache" }] },
    ];
  },
};

export default nextConfig;
