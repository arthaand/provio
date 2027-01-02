import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import { HOME_DESCRIPTION, HOME_TITLE, KEYWORDS, LEGAL_NAME, OG_IMAGE, SITE_URL } from "@/lib/seo/site";
import { PwaRuntime } from "@/features/pwa/pwa";
import { AffiliateRefTracker } from "@/features/affiliate/ref-tracker";
import { PageTracker } from "@/features/analytics/page-tracker";
import "./globals.css";
import { Providers } from "./providers";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: { default: HOME_TITLE, template: "%s | PROViO" },
  description: HOME_DESCRIPTION,
  keywords: KEYWORDS,
  applicationName: "PROViO",
  authors: [{ name: LEGAL_NAME, url: SITE_URL }],
  publisher: LEGAL_NAME,
  category: "business",
  openGraph: {
    type: "website",
    siteName: "PROViO",
    locale: "id_ID",
    alternateLocale: ["en_US"],
    title: HOME_TITLE,
    description: HOME_DESCRIPTION,
    url: SITE_URL,
    images: [{ url: OG_IMAGE, alt: "PROViO: dashboard profit real-time di HP" }],
  },
  twitter: { card: "summary_large_image", title: HOME_TITLE, description: HOME_DESCRIPTION, images: [OG_IMAGE] },
  robots: { index: true, follow: true, googleBot: { index: true, follow: true, "max-image-preview": "large", "max-snippet": -1 } },
  ...(process.env.NEXT_PUBLIC_GOOGLE_SITE_VERIFICATION || process.env.NEXT_PUBLIC_BING_SITE_VERIFICATION
    ? {
        verification: {
          google: process.env.NEXT_PUBLIC_GOOGLE_SITE_VERIFICATION,
          other: process.env.NEXT_PUBLIC_BING_SITE_VERIFICATION ? { "msvalidate.01": process.env.NEXT_PUBLIC_BING_SITE_VERIFICATION } : undefined,
        },
      }
    : {}),
  appleWebApp: { capable: true, title: "PROViO", statusBarStyle: "default" },
  // Order numbers and SKUs are not phone numbers.
  formatDetection: { telephone: false },
};

export const viewport: Viewport = { themeColor: "#f5f5f7" };

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // Reading x-nonce per request enables Next.js 15 App Router to stamp the
  // per-request CSP nonce onto framework <script> tags in production (SEC-05).
  const nonce = (await headers()).get("x-nonce") ?? undefined;

  return (
    <html lang="id" suppressHydrationWarning>
      <body suppressHydrationWarning data-csp-nonce={nonce} className="min-h-screen">
        <Providers>{children}</Providers>
        <AffiliateRefTracker />
        <PageTracker />
        <PwaRuntime />
      </body>
    </html>
  );
}
