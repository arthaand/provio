import { NextResponse, type NextFetchEvent, type NextRequest } from "next/server";

// The middleware:
// 1. Forwards the requested path to Server Components in `x-PROVIO-pathname` so
//    the dashboard layout can redirect unauthenticated users without rewriting host.
// 2. Generates a cryptographic per-request CSP nonce (SEC-05 / OWASP A05) so
//    Next.js production renders strictly with `'nonce-<b64>' 'strict-dynamic'`
//    (eliminating `'unsafe-inline'` in `script-src` and restricting `connect-src 'self' https:`).
const PATHNAME_HEADER = "x-PROVIO-pathname";
const NONCE_HEADER = "x-nonce";

function generateCspNonce(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  let bin = "";
  for (let i = 0; i < bytes.length; i++) {
    bin += String.fromCharCode(bytes[i]);
  }
  return btoa(bin);
}

function buildContentSecurityPolicy(nonce: string, isProd: boolean): string {
  if (isProd) {
    return [
      "default-src 'self'",
      `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'`,
      "style-src 'self' 'unsafe-inline'",
      "img-src 'self' data: blob: https:",
      "font-src 'self' data:",
      "connect-src 'self' https:",
      "worker-src 'self'", // the service worker; script-src's 'strict-dynamic' would refuse it
      "manifest-src 'self'",
      "frame-src 'self' https://app.midtrans.com https://app.sandbox.midtrans.com https://api.midtrans.com https://api.sandbox.midtrans.com",
      "object-src 'none'",
      "frame-ancestors 'none'",
      "base-uri 'self'",
      "form-action 'self'",
      "upgrade-insecure-requests",
    ].join("; ");
  }
  // Development mode retains 'unsafe-inline'/'unsafe-eval' and ws:/http: for Next.js Turbopack HMR.
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'unsafe-inline' 'unsafe-eval' https://app.sandbox.midtrans.com https://app.midtrans.com`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https: http:",
    "font-src 'self' data:",
    "connect-src 'self' https: http: ws: wss:",
    "frame-src 'self' https://app.midtrans.com https://app.sandbox.midtrans.com https://api.midtrans.com https://api.sandbox.midtrans.com",
    "object-src 'none'",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join("; ");
}

// Crawlers do not run the page's JavaScript, so their visits to the public
// pages (and robots.txt, sitemap.xml, llms.txt) are reported from here to the
// backoffice visitor analytics. Only when PROVIO_ANALYTICS_INGEST_SECRET is
// set; the report never delays or fails the response.
const CRAWLER_UA = /bot|crawl|spider|slurp|gptbot|chatgpt-user|oai-searchbot|claude|perplexity|google-extended|applebot|bytespider|facebookexternalhit|meta-externalagent|linkedin|whatsapp/i;
const CRAWLED_PATHS = new Set(["/", "/pricing", "/register", "/login", "/privacy", "/terms", "/affiliate/login", "/robots.txt", "/sitemap.xml", "/llms.txt"]);

function reportCrawler(req: NextRequest, event: NextFetchEvent) {
  const secret = process.env.PROVIO_ANALYTICS_INGEST_SECRET;
  const ua = req.headers.get("user-agent") ?? "";
  if (!secret || !CRAWLER_UA.test(ua) || !CRAWLED_PATHS.has(req.nextUrl.pathname)) return;
  const api = process.env.PROVIO_API_URL ?? "http://localhost:5001";
  const ip = (req.headers.get("x-forwarded-for") ?? "").split(",")[0].trim() || req.headers.get("x-real-ip") || "";
  event.waitUntil(
    fetch(`${api}/api/v1/analytics/crawl`, {
      method: "POST",
      headers: { "content-type": "application/json", "x-analytics-secret": secret },
      body: JSON.stringify({ path: req.nextUrl.pathname, user_agent: ua, ip, referrer: req.headers.get("referer") ?? "" }),
    }).catch(() => undefined),
  );
}

export function middleware(req: NextRequest, event: NextFetchEvent) {
  reportCrawler(req, event);
  const nonce = generateCspNonce();
  const isProd = process.env.NODE_ENV === "production";
  const csp = buildContentSecurityPolicy(nonce, isProd);

  const requestHeaders = new Headers(req.headers);
  requestHeaders.set(PATHNAME_HEADER, req.nextUrl.pathname + req.nextUrl.search);
  requestHeaders.set(NONCE_HEADER, nonce);
  requestHeaders.set("Content-Security-Policy", csp);

  const res = NextResponse.next({ request: { headers: requestHeaders } });
  res.headers.set("Content-Security-Policy", csp);
  return res;
}

export const config = {
  // Skip API proxy, Next internals and static files.
  matcher: ["/((?!api/|_next/|favicon.ico|sw.js|offline.html|manifest.webmanifest|.*\\.(?:svg|png|jpg|ico)$).*)"],
};
