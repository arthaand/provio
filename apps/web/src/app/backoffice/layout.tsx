import type { Metadata, Viewport } from "next";

// Every /backoffice page (login and panel) points at the backoffice's own
// manifest, so "Install app" installs PROViO Backoffice rather than the
// merchant app.
export const metadata: Metadata = {
  manifest: "/backoffice/manifest.webmanifest",
  applicationName: "PROViO Backoffice",
  appleWebApp: { capable: true, title: "PROViO Backoffice", statusBarStyle: "black-translucent" },
  robots: { index: false, follow: false },
};

export const viewport: Viewport = { themeColor: "#0f172a" };

export default function BackofficeLayout({ children }: { children: React.ReactNode }) {
  return children;
}
