"use client";

import { usePathname } from "next/navigation";
import { InsightAuthProvider } from "@/features/insight/auth-context";
import DownloadFooter from "@/features/insight/components/DownloadFooter";
import "@/features/insight/styles/provio-scoped.css";
import "@/features/insight/styles/insight-shell.css";

// Pages where PROViO hid the branded report footer.
const NO_FOOTER = ["/insight/profitos", "/insight/profitos/performance"];

/**
 * PROViO Insight: the PROViO analytics pages inside the SENTRIX shell. Their
 * stylesheet is scoped to .pv-scope so it cannot affect the rest of SENTRIX.
 */
export default function InsightLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  // Enterprise Tailwind pages under /insight render cleanly without legacy .pv-scope overrides.
  if (pathname === "/insight/revenue-profit" || pathname.startsWith("/insight/revenue-profit/")) {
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
