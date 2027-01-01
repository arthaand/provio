"use client";

import { usePathname } from "next/navigation";
import { InsightAuthProvider } from "@/features/insight/auth-context";
import DownloadFooter from "@/features/insight/components/DownloadFooter";
import "@/features/insight/styles/provio-scoped.css";
import "@/features/insight/styles/insight-shell.css";

// Pages where PROViO hid the branded report footer.
const NO_FOOTER = ["/insight/profitos", "/insight/profitos/performance"];

const PLAIN_PAGES = ["/insight/revenue-profit", "/insight/heatmap", "/insight/product-trends", "/insight/loyalty-analysis"];

/**
 * PROViO Insight: the PROViO analytics pages inside the PROViO shell. Their
 * stylesheet is scoped to .pv-scope so it cannot affect the rest of PROViO.
 */
export default function InsightLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  // Enterprise Tailwind pages under /insight render cleanly without legacy .pv-scope overrides.
  if (PLAIN_PAGES.some((p) => pathname === p || pathname.startsWith(`${p}/`))) {
    return <InsightAuthProvider>{children}</InsightAuthProvider>;
  }
  return (
    <InsightAuthProvider>
      <div className="pv-scope pv-insight">
        <div className="db-main pv-main">
          {children}
          {!NO_FOOTER.includes(pathname) && (
            <div className="pv-footer">
              <DownloadFooter />
            </div>
          )}
        </div>
      </div>
    </InsightAuthProvider>
  );
}
