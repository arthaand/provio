"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  History,
  Loader2,
  Play,
  RefreshCw,
  RotateCcw,
  X,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { ConnectedSourceBadges, GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { RecommendationDetailContent } from "@/features/growth/recommendations-view";
import {
  type ApprovalItem,
  type ExecutionJobItem,
  formatRupiah,
  REC_TYPE_META,
} from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn } from "@/lib/utils/format";

function ApprovalsBody() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();
  // Hooks run unconditionally: `useCan(a) || useCan(b)` skipped the second call.
  const canApproveA = useCan("reconciliation:approve");
  const canApproveB = useCan("merchant:manage");
  const canApprove = canApproveA || canApproveB;

  const [statusFilter, setStatusFilter] = useState("PENDING");
  const [selected, setSelected] = useState<ApprovalItem | null>(null);
  const [lastExecution, setLastExecution] = useState<ExecutionJobItem | null>(null);
  const [note, setNote] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-approvals", storeQueryParam, statusFilter],
    queryFn: () => {
      const qs = new URLSearchParams();
      if (storeQueryParam) qs.set("store_id", storeQueryParam);
      if (statusFilter !== "ALL") qs.set("status", statusFilter);
      return api<{ approvals: ApprovalItem[] }>(`/growth/approvals?${qs.toString()}`);
    },
  });

  const decideMut = useMutation({
    mutationFn: (vars: { id: string; decision: string; note: string; execute_now: boolean }) =>
      api<{ approval: ApprovalItem; execution?: ExecutionJobItem | null }>(
        `/growth/approvals/${vars.id}/decide`,
        {
          method: "POST",
          body: {
            decision: vars.decision,
            note: vars.note,
            execute_now: vars.execute_now,
          },
        },
      ),
    onSuccess: (res) => {
      setActionError(null);
      setNote("");
      setSelected(res.approval);
      setLastExecution(res.execution ?? null);
      queryClient.invalidateQueries({ queryKey: ["growth-approvals"] });
      queryClient.invalidateQueries({ queryKey: ["growth-recommendations"] });
      queryClient.invalidateQueries({ queryKey: ["growth-executions"] });
      queryClient.invalidateQueries({ queryKey: ["growth-campaigns"] });
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
    },
    onError: (err) => setActionError(errorMessage(err)),
  });

  const runExecMut = useMutation({
    mutationFn: (approvalId: string) =>
      api<ExecutionJobItem>(`/growth/executions/run/${approvalId}`, {
        method: "POST",
      }),
    onSuccess: (job) => {
      setActionError(null);
      setLastExecution(job);
      queryClient.invalidateQueries({ queryKey: ["growth-approvals"] });
      queryClient.invalidateQueries({ queryKey: ["growth-recommendations"] });
      queryClient.invalidateQueries({ queryKey: ["growth-executions"] });
      queryClient.invalidateQueries({ queryKey: ["growth-campaigns"] });
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
      if (selected) {
        api<ApprovalItem>(`/growth/approvals/${selected.id}`)
          .then((fresh) => setSelected(fresh))
          .catch(() => {});
      }
    },
    onError: (err) => setActionError(errorMessage(err)),
  });

  const revalMut = useMutation({
    mutationFn: (id: string) =>
      api<ApprovalItem>(`/growth/approvals/${id}/revalidate`, {
        method: "POST",
      }),
    onSuccess: (res) => {
      setActionError(null);
      setSelected(res);
      queryClient.invalidateQueries({ queryKey: ["growth-approvals"] });
    },
    onError: (err) => setActionError(errorMessage(err)),
  });

  const list = data?.approvals ?? [];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div
          className={cn(
            "inline-flex flex-wrap rounded-xl border p-0.5 text-[12px]",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50",
          )}
        >
          {[
            { code: "PENDING", label: "Menunggu Approval" },
            { code: "BLOCKED_REVALIDATION", label: "Perlu Revalidasi" },
            { code: "REVISION_REQUESTED", label: "Diminta Revisi" },
            { code: "APPROVED", label: "Disetujui" },
            { code: "REJECTED", label: "Ditolak" },
            { code: "ALL", label: "Semua" },
          ].map((tab) => (
            <button
              key={tab.code}
              type="button"
              onClick={() => setStatusFilter(tab.code)}
              className={cn(
                "rounded-lg px-2.5 py-1 font-medium transition",
                statusFilter === tab.code
                  ? "bg-[#007AFF] text-white"
                  : isDark
                    ? "text-slate-400 hover:text-white"
                    : "text-slate-600 hover:text-slate-900",
              )}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {isLoading ? (
        <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat antrean Approval Center...
        </div>
      ) : list.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 p-10 text-center text-sm text-slate-500">
          Tidak ada item approval pada tab ini.
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5">
          {list.map((ap) => {
            const rec = ap.recommendation;
            const meta = REC_TYPE_META[rec.recommendation_type] ?? REC_TYPE_META.INCREASE_BUDGET;
            return (
              <div
                key={ap.id}
                onClick={() => {
                  setActionError(null);
                  setLastExecution(null);
                  setSelected(ap);
                }}
                className={cn(
                  "cursor-pointer rounded-2xl border p-4 transition",
                  isDark
                    ? "border-slate-800 bg-slate-900/75 hover:border-blue-500/45"
                    : "border-slate-200 bg-white shadow-2xs hover:border-blue-300",
                )}
              >
                <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-center">
                  <div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-[11px] font-semibold text-slate-400">
                        {rec.recommendation_code}
                      </span>
                      <span className={cn("rounded-md border px-2 py-0.5 text-[11px] font-semibold", isDark ? meta.badgeDark : meta.badgeLight)}>
                        {meta.label}
                      </span>
                      <span
                        className={cn(
                          "rounded-full px-2 py-0.5 text-[10.5px] font-bold uppercase",
                          ap.status === "APPROVED"
                            ? "bg-emerald-500/15 text-emerald-600"
                            : ap.status === "REJECTED"
                              ? "bg-rose-500/15 text-rose-600"
                              : ap.status === "BLOCKED_REVALIDATION"
                                ? "bg-amber-500/15 text-amber-600"
                                : "bg-blue-500/15 text-[#007AFF]",
                        )}
                      >
                        {ap.status}
                      </span>
                    </div>

                    <h3 className={cn("mt-1.5 text-[14.5px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
                      {rec.campaign_name}
                    </h3>
                    <p className="mt-0.5 text-[12px] text-slate-500">
                      {rec.store_name} {rec.sku ? `· SKU ${rec.sku}` : ""} · Budget{" "}
                      {formatRupiah(rec.current_daily_budget)} →{" "}
                      <strong className="text-[#007AFF]">{formatRupiah(rec.proposed_daily_budget)}</strong>
                    </p>
                    <p className="mt-1 text-[12px] text-slate-500">{ap.inventory_impact}</p>
                  </div>

                  <div className="flex flex-col items-start gap-2 sm:items-end">
                    <span className="text-[13px] font-bold text-emerald-600 tabular-nums">
                      Est. Profit Impact: +{formatRupiah(ap.estimated_profit_impact)}
                    </span>
                    <ConnectedSourceBadges
                      insightUsed={rec.insight_used}
                      procureUsed={rec.procure_used}
                      sentricUsed={rec.sentric_used}
                      isDark={isDark}
                    />
                  </div>
                </div>

                {ap.revalidation_required && (
                  <div className="mt-3 flex items-center gap-2 rounded-xl border border-amber-300 bg-amber-50/80 px-3 py-2 text-[12px] text-amber-800">
                    <AlertTriangle className="h-4 w-4 shrink-0" />
                    <span>{ap.revalidation_reason}</span>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      {/* 10-Section Approval Detail Drawer (Section 9) */}
      {selected && (
        <div className="fixed inset-0 z-50 flex justify-end bg-black/45 backdrop-blur-xs" onClick={() => setSelected(null)}>
          <div
            onClick={(e) => e.stopPropagation()}
            className={cn(
              "h-full w-full max-w-2xl overflow-y-auto border-l p-6 shadow-2xl",
              isDark ? "border-slate-800 bg-[#0F172A] text-slate-100" : "border-slate-200 bg-white text-slate-900",
            )}
          >
            <div className="flex items-start justify-between gap-3 border-b pb-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
              <div>
                <p className="text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
                  Approval Center · Status: {selected.status}
                </p>
                <h2 className="mt-1 text-lg font-bold">{selected.recommendation.campaign_name}</h2>
                <div className="mt-2">
                  <ConnectedSourceBadges
                    insightUsed={selected.recommendation.insight_used}
                    procureUsed={selected.recommendation.procure_used}
                    sentricUsed={selected.recommendation.sentric_used}
                    isDark={isDark}
                  />
                </div>
              </div>
              <button type="button" onClick={() => setSelected(null)} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-500/10">
                <X className="h-5 w-5" />
              </button>
            </div>

            {actionError && (
              <div className="mt-4 rounded-xl border border-rose-300 bg-rose-50 p-3 text-xs text-rose-700">
                {actionError}
              </div>
            )}

            {lastExecution && (
              <div
                className={cn(
                  "mt-4 rounded-xl border p-3.5 text-xs",
                  lastExecution.status === "EXECUTED"
                    ? "border-emerald-300 bg-emerald-50 text-emerald-900"
                    : lastExecution.status === "MANUAL_ACTION_REQUIRED"
                      ? "border-amber-300 bg-amber-50 text-amber-900"
                      : "border-rose-300 bg-rose-50 text-rose-900",
                )}
              >
                <div className="flex items-center gap-1.5 font-bold">
                  {lastExecution.status === "EXECUTED" ? (
                    <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
                  ) : (
                    <AlertTriangle className="h-4 w-4 shrink-0" />
                  )}
                  <span>
                    Status Eksekusi Shopee Ads: {lastExecution.status} ({lastExecution.operation_code})
                  </span>
                </div>
                {lastExecution.status === "EXECUTED" && (
                  <p className="mt-1">
                    Perubahan berhasil dikirim dan diverifikasi langsung melalui Shopee Open API v2.
                  </p>
                )}
                {lastExecution.failure_reason && (
                  <p className="mt-1 font-medium">Respons Shopee API: {lastExecution.failure_reason}</p>
                )}
                {lastExecution.manual_instructions && (
                  <pre className="mt-2 whitespace-pre-wrap rounded-lg bg-white/70 p-2.5 font-sans text-[11.5px] text-slate-800">
                    {lastExecution.manual_instructions}
                  </pre>
                )}
              </div>
            )}

            {selected.revalidation_required && (
              <div className="mt-4 flex flex-col justify-between gap-2 rounded-xl border border-amber-300 bg-amber-50 p-3 text-xs text-amber-900 sm:flex-row sm:items-center">
                <div>
                  <strong>Validasi Ulang Wajib Sebelum Eksekusi:</strong> {selected.revalidation_reason}
                </div>
                <button
                  type="button"
                  disabled={revalMut.isPending}
                  onClick={() => revalMut.mutate(selected.id)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-amber-600 px-3 py-1.5 font-semibold text-white hover:bg-amber-700"
                >
                  {revalMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
                  Revalidasi Data Live
                </button>
              </div>
            )}

            {/* Current vs Proposed Configuration + Inventory Impact */}
            <div
              className={cn(
                "mt-4 rounded-xl border p-3.5 text-[12.5px]",
                isDark ? "border-slate-800 bg-slate-900/80" : "border-blue-100 bg-blue-50/40",
              )}
            >
              <p className="mb-2 text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
                Current Configuration vs Proposed Changes
              </p>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <span className="text-[11px] text-slate-400">Current Campaign Config</span>
                  <p className="font-semibold">
                    Status: {selected.recommendation.campaign_status} · Budget:{" "}
                    {formatRupiah(selected.recommendation.current_daily_budget)}/hr
                  </p>
                </div>
                <div>
                  <span className="text-[11px] text-slate-400">Proposed Changes</span>
                  <p className="font-bold text-[#007AFF]">
                    {selected.recommendation.action_type} · Budget:{" "}
                    {formatRupiah(selected.recommendation.proposed_daily_budget)}/hr
                  </p>
                </div>
              </div>
              <p className="mt-2 text-[12px] text-slate-500">
                <strong>Inventory Impact:</strong> {selected.inventory_impact}
              </p>
            </div>

            <RecommendationDetailContent rec={selected.recommendation} isDark={isDark} />

            {/* Approval History Timeline */}
            <div
              className={cn(
                "mt-5 rounded-xl border p-3.5 text-[12px]",
                isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-slate-50/70",
              )}
            >
              <p className="mb-2 inline-flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
                <History className="h-3.5 w-3.5" /> Approval History
              </p>
              <div className="space-y-2">
                {(selected.history ?? []).map((h) => (
                  <div key={h.id} className="flex items-start justify-between gap-2 border-b pb-1.5 last:border-b-0"
                       style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                    <div>
                      <span className="font-semibold">{h.action}</span> ({h.to_status}) ·{" "}
                      <span className="text-slate-500">{h.actor_email}</span>
                      {h.note && <p className="text-[11.5px] text-slate-400">{h.note}</p>}
                    </div>
                    <span className="shrink-0 text-[11px] text-slate-400">
                      {new Date(h.created_at).toLocaleString("id-ID")}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            {/* Human Decision Actions */}
            {canApprove && (selected.status === "PENDING" || selected.status === "REVISION_REQUESTED" || selected.status === "BLOCKED_REVALIDATION") && (
              <div className="mt-5 space-y-3 border-t pt-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                <textarea
                  rows={2}
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  placeholder="Catatan persetujuan / alasan revisi / penolakan..."
                  className={cn(
                    "w-full rounded-xl border p-2.5 text-[12.5px] outline-none focus:border-[#007AFF]",
                    isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
                  )}
                />
                <div className="flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    disabled={decideMut.isPending}
                    onClick={() => decideMut.mutate({ id: selected.id, decision: "APPROVE", note, execute_now: true })}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-3.5 py-2 text-[12.5px] font-semibold text-white hover:bg-emerald-700 disabled:opacity-60"
                  >
                    {decideMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
                    Approve & Eksekusi ke Shopee
                  </button>
                  <button
                    type="button"
                    disabled={decideMut.isPending}
                    onClick={() => decideMut.mutate({ id: selected.id, decision: "REQUEST_REVISION", note, execute_now: false })}
                    className="inline-flex items-center gap-1.5 rounded-xl border border-amber-300 bg-amber-50 px-3 py-2 text-[12.5px] font-semibold text-amber-800 hover:bg-amber-100"
                  >
                    <RotateCcw className="h-3.5 w-3.5" /> Request Revision
                  </button>
                  <button
                    type="button"
                    disabled={decideMut.isPending}
                    onClick={() => decideMut.mutate({ id: selected.id, decision: "REJECT", note, execute_now: false })}
                    className="inline-flex items-center gap-1.5 rounded-xl border border-rose-300 bg-rose-50 px-3 py-2 text-[12.5px] font-semibold text-rose-700 hover:bg-rose-100"
                  >
                    <X className="h-3.5 w-3.5" /> Reject
                  </button>
                </div>
              </div>
            )}

            {/* Direct Re-Execute Button for Already Approved Items */}
            {canApprove && selected.status === "APPROVED" && (
              <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t pt-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
                <span className="text-xs text-slate-400">
                  Status Rekomendasi: <strong>{selected.recommendation.status}</strong> · Kampanye:{" "}
                  <strong>{selected.recommendation.campaign_status}</strong>
                </span>
                <div className="flex flex-wrap items-center gap-2">
                  {selected.recommendation.recommendation_type === "PAUSE_CAMPAIGN" && (
                    <Link
                      href="/growth/review-tasks"
                      className="inline-flex items-center gap-1.5 rounded-xl border border-blue-300 bg-blue-50 px-3.5 py-2 text-[12.5px] font-semibold text-[#007AFF] hover:bg-blue-100"
                    >
                      Buka di Campaign Recovery <ArrowRight className="h-3.5 w-3.5" />
                    </Link>
                  )}
                  <button
                    type="button"
                    disabled={runExecMut.isPending}
                    onClick={() => runExecMut.mutate(selected.id)}
                    className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0066D6] disabled:opacity-60"
                  >
                    {runExecMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
                    Eksekusi Sekarang ke Shopee
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function GrowthApprovalsView() {
  return (
    <GrowthShell
      title="Human-in-the-Loop Approval Center"
      subtitle="Seluruh rekomendasi iklan wajib melewati persetujuan manusia beserta validasi kesegaran data & ketersediaan stok sebelum dieksekusi."
    >
      <ApprovalsBody />
    </GrowthShell>
  );
}
