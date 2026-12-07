"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, ClipboardList, Loader2, ShieldAlert } from "lucide-react";
import { useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { type ExecutionJobItem, formatRupiah } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

function ExecutionsBody() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const [selectedID, setSelectedID] = useState<string | null>(null);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-executions", storeQueryParam],
    queryFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api<{ executions: ExecutionJobItem[] }>(`/growth/executions${qs}`);
    },
  });

  const list = data?.executions ?? [];
  const activeJob = list.find((j) => j.id === selectedID) ?? list[0] ?? null;

  const card = cn(
    "rounded-2xl border p-4",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white shadow-2xs",
  );

  return (
    <div className="space-y-4">
      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {isLoading ? (
        <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat riwayat Execution Service & Performance Evaluation...
        </div>
      ) : list.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 p-10 text-center text-sm text-slate-500">
          Belum ada job eksekusi. Setujui rekomendasi di <strong>Approval Center</strong> lalu klik <strong>Approve & Jalankan Eksekusi</strong>.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
          {/* Job List */}
          <div className="space-y-2.5 xl:col-span-5">
            {list.map((j) => (
              <div
                key={j.id}
                onClick={() => setSelectedID(j.id)}
                className={cn(
                  "cursor-pointer rounded-2xl border p-3.5 transition",
                  activeJob?.id === j.id
                    ? "border-[#007AFF] ring-1 ring-[#007AFF]"
                    : isDark
                      ? "border-slate-800 bg-slate-900/60 hover:border-slate-700"
                      : "border-slate-200 bg-white hover:border-blue-200",
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-[11px] font-semibold text-[#007AFF]">
                    {j.recommendation_code}
                  </span>
                  <span
                    className={cn(
                      "rounded-full px-2 py-0.5 text-[10.5px] font-bold uppercase",
                      j.status === "EXECUTED"
                        ? "bg-emerald-500/15 text-emerald-600"
                        : j.status === "MANUAL_ACTION_REQUIRED"
                          ? "bg-amber-500/15 text-amber-600"
                          : "bg-rose-500/15 text-rose-600",
                    )}
                  >
                    {j.status}
                  </span>
                </div>
                <p className={cn("mt-1 line-clamp-1 text-[13.5px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
                  {j.campaign_name}
                </p>
                <p className="mt-0.5 text-[11.5px] text-slate-500">
                  {j.operation_code} · {new Date(j.started_at).toLocaleString("id-ID")}
                </p>
              </div>
            ))}
          </div>

          {/* 12-Step Execution Pipeline & Performance Evaluation Detail */}
          {activeJob && (
            <div className="space-y-4 xl:col-span-7">
              <div className={card}>
                <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-3"
                     style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                  <div>
                    <p className="text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
                      Separated Execution Service · 12-Stage Pipeline Trace
                    </p>
                    <h3 className="mt-0.5 text-[15px] font-bold">{activeJob.campaign_name}</h3>
                    <p className="text-[11.5px] text-slate-500">
                      Dieksekusi oleh {activeJob.executed_by_email} · Store {activeJob.store_name}
                    </p>
                  </div>
                </div>

                {activeJob.manual_instructions && (
                  <div className="mt-3 rounded-xl border border-amber-300 bg-amber-50 p-3 text-[12px] text-amber-950">
                    <p className="mb-1 inline-flex items-center gap-1.5 font-bold">
                      <ClipboardList className="h-4 w-4 text-amber-700" />
                      MANUAL_ACTION_REQUIRED — Panduan Shopee Seller Center:
                    </p>
                    <pre className="whitespace-pre-wrap font-sans text-[12px] leading-relaxed">
                      {activeJob.manual_instructions}
                    </pre>
                  </div>
                )}

                {activeJob.failure_reason && (
                  <div className="mt-3 rounded-xl border border-rose-300 bg-rose-50 p-3 text-[12px] text-rose-800">
                    <ShieldAlert className="mr-1 inline h-4 w-4" />
                    {activeJob.failure_reason}
                  </div>
                )}

                <div className="mt-3 space-y-2">
                  {(activeJob.logs ?? []).map((st) => (
                    <div
                      key={st.step_no}
                      className={cn(
                        "flex items-start gap-2.5 rounded-xl border px-3 py-2 text-[12px]",
                        isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-100 bg-slate-50/70",
                      )}
                    >
                      <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#007AFF]/15 text-[10.5px] font-bold text-[#007AFF]">
                        {st.step_no}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-[11px] font-bold">{st.step_code}</span>
                          <span
                            className={cn(
                              "rounded px-1.5 py-0.5 text-[10px] font-bold",
                              st.status === "OK"
                                ? "bg-emerald-500/15 text-emerald-600"
                                : st.status === "MANUAL"
                                  ? "bg-amber-500/15 text-amber-600"
                                  : st.status === "BLOCKED"
                                    ? "bg-rose-500/15 text-rose-600"
                                    : "bg-slate-500/15 text-slate-500",
                            )}
                          >
                            {st.status}
                          </span>
                        </div>
                        <p className="mt-0.5 text-slate-500">{st.detail}</p>
                      </div>
                    </div>
                  ))}
                </div>
              </div>

              {/* Performance Evaluation Card (Section 12) */}
              {activeJob.evaluation && (
                <div className={card}>
                  <div className="mb-3 flex items-center justify-between">
                    <div>
                      <p className="text-[11px] font-bold uppercase tracking-wider text-emerald-600">
                        Performance Evaluation (Before vs After Projection)
                      </p>
                      <p className="text-[11.5px] text-slate-500">
                        Window: {activeJob.evaluation.evaluation_window}
                      </p>
                    </div>
                    {activeJob.evaluation.synced_to_insight_at && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-600">
                        <CheckCircle2 className="h-3.5 w-3.5" /> Synced to PROViO Insight
                      </span>
                    )}
                  </div>

                  <div className="grid grid-cols-2 gap-3 text-[12.5px] sm:grid-cols-4">
                    <div>
                      <span className="text-[11px] text-slate-400">Ad Profit Before</span>
                      <p className="font-semibold">{formatRupiah(activeJob.evaluation.ad_profit_before)}</p>
                    </div>
                    <div>
                      <span className="text-[11px] text-slate-400">Ad Profit Target/After</span>
                      <p className="font-bold text-emerald-600">{formatRupiah(activeJob.evaluation.ad_profit_after)}</p>
                    </div>
                    <div>
                      <span className="text-[11px] text-slate-400">Profit Improvement</span>
                      <p className="font-bold text-[#007AFF]">
                        +{formatRupiah(activeJob.evaluation.ad_profit_improvement)}
                      </p>
                    </div>
                    <div>
                      <span className="text-[11px] text-slate-400">ROAS & Stock After</span>
                      <p className="font-semibold">
                        {activeJob.evaluation.roas_before.toFixed(2)}x → {activeJob.evaluation.roas_after.toFixed(2)}x ({activeJob.evaluation.stock_available_after} pcs)
                      </p>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export function GrowthExecutionsView() {
  return (
    <GrowthShell
      title="Execution History & Performance Evaluation"
      subtitle="Jejak 12-tahap Execution Service (revalidasi live Insight, Procure, Sentrix & Expiration) serta pengukuran hasil kembali ke PROViO Insight."
    >
      <ExecutionsBody />
    </GrowthShell>
  );
}
