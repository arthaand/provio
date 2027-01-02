import type { Metadata, Viewport } from "next";

// Every /affiliate page (login and panel) points at the portal's own manifest,
// so "Install app" installs PROViO Affiliate rather than the merchant app.
export const metadata: Metadata = {
  manifest: "/affiliate/manifest.webmanifest",
  applicationName: "PROViO Affiliate",
  appleWebApp: { capable: true, title: "PROViO Affiliate", statusBarStyle: "default" },
};

export const viewport: Viewport = { themeColor: "#f5f5f7" };

export default function AffiliateLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
