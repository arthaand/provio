"use client";

import { InsightAuthProvider } from "@/features/insight/auth-context";
import DownloadFooter from "@/features/insight/components/DownloadFooter";
import "@/features/insight/styles/provio-scoped.css";
import "@/features/insight/styles/insight-shell.css";

export function AdEngineScopedLayout({ children }: { children: React.ReactNode }) {
  return (
    <InsightAuthProvider>
      <div className="pv-scope pv-insight">
        <div className="db-main pv-main">
          {children}
          <div className="pv-footer">
            <DownloadFooter />
          </div>
        </div>
      </div>
    </InsightAuthProvider>
  );
}
