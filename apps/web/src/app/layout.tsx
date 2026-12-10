import type { Metadata } from "next";
import { headers } from "next/headers";
import { PRODUCT_NAMES } from "@/components/brand/provio";
import "./globals.css";
import { Providers } from "./providers";

export const metadata: Metadata = {
  title: "PROViO",
  description: `PROViO Business Technology Platform: ${PRODUCT_NAMES} dalam satu platform.`,
  applicationName: "PROViO",
};

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // Reading x-nonce per request enables Next.js 15 App Router to stamp the
  // per-request CSP nonce onto framework <script> tags in production (SEC-05).
  const nonce = (await headers()).get("x-nonce") ?? undefined;

  return (
    <html lang="id" suppressHydrationWarning>
      <body suppressHydrationWarning data-csp-nonce={nonce} className="min-h-screen">
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
