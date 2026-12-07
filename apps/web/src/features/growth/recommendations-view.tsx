"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Clock,
  Eye,
  Loader2,
  ShieldAlert,
  Sparkles,
  X,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { ConnectedSourceBadges, GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import {
  type EvidenceItem,
  formatRupiah,
  REC_TYPE_META,
  type Recommendation,
} from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

function RecommendationsBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();
  const [typeFilter, setTypeFilter] = useState("ALL");
  const [statusFilter, setStatusFilter] = useState("PENDING_APPROVAL");
  const [selectedID, setSelectedID] = useState<string | null>(null);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-recommendations", storeQueryParam, typeFilter, statusFilter],
    queryFn: () => {
      const qs = new URLSearchParams();
      if (storeQueryParam) qs.set("store_id", storeQueryParam);
      if (typeFilter !== "ALL") qs.set("type", typeFilter);
      if (statusFilter !== "ALL") qs.set("status", statusFilter);
      return api<{ recommendations: Recommendation[] }>(`/growth/recommendations?${qs.toString()}`);
    },
  });

  const detailQuery = useQuery({
    queryKey: ["growth-recommendation-detail", selectedID],
    enabled: Boolean(selectedID),
    queryFn: () => api<Recommendation>(`/growth/recommendations/${selectedID}`),
  });

  const generateMut = useMutation({
    mutationFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api(`/growth/recommendations/generate${qs}`, {
        method: "POST",
        body: { period_days: periodDays, limit: 25 },
      });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["growth-recommendations"] });
      queryClient.invalidateQueries({ queryKey: ["growth-approvals"] });
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
    },
  });

  const list = data?.recommendations ?? [];

  return (
    <div className="space-y-4">
      {/* Filter Bar */}
      <div className="flex flex-col justify-between gap-3 lg:flex-row lg:items-center">
        <div className="flex flex-wrap items-center gap-2">
          <select
            value={typeFilter}
            onChange={(e) => setTypeFilter(e.target.value)}
            className={cn(
              "rounded-xl border px-3 py-2 text-[12.5px] font-medium outline-none",
              isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
            )}
          >
            <option value="ALL">Semua Tipe Rekomendasi (7 Tipe)</option>
            {Object.entries(REC_TYPE_META).map(([k, v]) => (
              <option key={k} value={k}>
                {v.label}
              </option>
            ))}
          </select>

          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className={cn(
              "rounded-xl border px-3 py-2 text-[12.5px] font-medium outline-none",
              isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-slate-50 text-slate-800",
            )}
          >
            <option value="PENDING_APPROVAL">Menunggu Approval</option>
            <option value="REVISION_REQUESTED">Perlu Revisi</option>
            <option value="REJECTED">Ditolak</option>
            <option value="ALL">Semua Belum Disetujui</option>
          </select>
        </div>

        <button
          type="button"
          disabled={generateMut.isPending}
          onClick={() => generateMut.mutate()}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white shadow-xs hover:bg-[#0066D6] disabled:opacity-60"
        >
          {generateMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
          Refresh Rekomendasi AI ({periodDays}H)
        </button>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {isLoading ? (
        <div className="flex h-52 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat rekomendasi AI...
        </div>
      ) : list.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-300 p-10 text-center text-sm text-slate-500">
          Tidak ada rekomendasi yang sesuai filter. Klik <strong>Refresh Rekomendasi AI</strong> untuk menganalisis data terbaru.
        </div>
      ) : (
        <div className="space-y-3">
          {list.map((rec) => {
            const meta = REC_TYPE_META[rec.recommendation_type] ?? REC_TYPE_META.INCREASE_BUDGET;
            return (
              <div
                key={rec.id}
                className={cn(
                  "rounded-2xl border p-4 transition",
                  isDark
                    ? "border-slate-800 bg-slate-900/75 hover:border-blue-500/40"
                    : "border-slate-200/85 bg-white shadow-2xs hover:border-blue-300",
                )}
              >
                <div className="flex flex-col justify-between gap-4 lg:flex-row lg:items-center">
                  {/* Left: Badges, Campaign Name, Masalah & Tindakan */}
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-[11px] font-semibold text-slate-400">
                        {rec.recommendation_code}
                      </span>
                      <span className={cn("rounded-md border px-2 py-0.5 text-[11px] font-semibold", isDark ? meta.badgeDark : meta.badgeLight)}>
                        {meta.label}
                      </span>
                      <span
                        className={cn(
                          "rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                          rec.priority === "CRITICAL"
                            ? "bg-rose-500/15 text-rose-600"
                            : rec.priority === "HIGH"
                              ? "bg-amber-500/15 text-amber-600"
                              : "bg-blue-500/15 text-blue-600",
                        )}
                      >
                        {rec.priority} · Risk {rec.risk_level}
                      </span>
                      <span className="text-[11px] text-slate-400">
                        · Store: {rec.store_name} {rec.sku ? `· SKU: ${rec.sku}` : ""} · Confidence {rec.confidence_pct.toFixed(0)}%
                      </span>
                    </div>

                    <h3 className={cn("mt-1.5 text-[14.5px] font-semibold", isDark ? "text-white" : "text-slate-900")}>
                      {rec.campaign_name}
                    </h3>

                    <div className="mt-1.5 space-y-0.5 text-[12px]">
                      <p className={cn(isDark ? "text-slate-300" : "text-slate-700")}>
                        <strong>Masalah:</strong> {rec.business_problem}
                      </p>
                      <p className="text-slate-500">
                        <strong>Tindakan:</strong> {rec.proposed_action}
                      </p>
                    </div>
                  </div>

                  {/* Right: Budget Change, Profit Impact, Sources & Actions */}
                  <div className="flex shrink-0 flex-col items-start justify-between gap-2.5 border-t pt-3 lg:w-72 lg:items-end lg:border-t-0 lg:border-l lg:pt-0 lg:pl-4"
                       style={{ borderColor: isDark ? "rgba(148,163,184,0.12)" : "rgba(15,23,42,0.08)" }}>
                    <div className="flex flex-wrap items-center gap-2 lg:flex-col lg:items-end lg:gap-1">
                      <span className="rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[12px] font-bold text-emerald-600 tabular-nums">
                        +{formatRupiah(rec.expected_profit_delta)} / 14H
                      </span>
                      <span className="text-[11.5px] text-slate-500 tabular-nums">
                        Modal: {rec.current_daily_budget > 0 ? formatRupiah(rec.current_daily_budget) : "Tanpa Batas"} →{" "}
                        <strong className="text-[#007AFF]">
                          {rec.recommendation_type === "PAUSE_CAMPAIGN" ? "PAUSE" : formatRupiah(rec.proposed_daily_budget)}
                        </strong>
                      </span>
                    </div>

                    <ConnectedSourceBadges
                      insightUsed={rec.insight_used}
                      procureUsed={rec.procure_used}
                      sentricUsed={rec.sentric_used}
                      isDark={isDark}
                    />

                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => setSelectedID(rec.id)}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-[12px] font-semibold transition",
                          isDark
                            ? "border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700"
                            : "border-slate-200 bg-white text-slate-700 hover:bg-slate-50",
                        )}
                      >
                        <Eye className="h-3.5 w-3.5 text-[#007AFF]" /> Detail & Evidence
                      </button>
                      {rec.approval_request_id && (
                        <Link
                          href={`/growth/approvals?highlight=${rec.approval_request_id}`}
                          className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-2.5 py-1.5 text-[12px] font-semibold text-white hover:bg-[#0066D6]"
                        >
                          Approval <ArrowRight className="h-3 w-3" />
                        </Link>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Recommendation Detail Drawer (Section 8) */}
      {selectedID && (
        <div className="fixed inset-0 z-50 flex justify-end bg-black/45 backdrop-blur-xs" onClick={() => setSelectedID(null)}>
          <div
            onClick={(e) => e.stopPropagation()}
            className={cn(
              "h-full w-full max-w-2xl overflow-y-auto border-l p-6 shadow-2xl",
              isDark ? "border-slate-800 bg-[#0F172A] text-slate-100" : "border-slate-200 bg-white text-slate-900",
            )}
          >
            <div className="flex items-start justify-between gap-3 border-b pb-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
              <div>
                <p className="font-mono text-xs font-semibold text-[#007AFF]">
                  {detailQuery.data?.recommendation_code ?? "Memuat..."}
                </p>
                <h2 className="mt-1 text-lg font-bold">
                  {detailQuery.data?.campaign_name ?? "Detail Rekomendasi AI"}
                </h2>
                {detailQuery.data && (
                  <div className="mt-2">
                    <ConnectedSourceBadges
                      insightUsed={detailQuery.data.insight_used}
                      procureUsed={detailQuery.data.procure_used}
                      sentricUsed={detailQuery.data.sentric_used}
                      isDark={isDark}
                    />
                  </div>
                )}
              </div>
              <button
                type="button"
                onClick={() => setSelectedID(null)}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-500/10"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {detailQuery.isLoading || !detailQuery.data ? (
              <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
                <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat bukti lintas-modul...
              </div>
            ) : (
              <RecommendationDetailContent rec={detailQuery.data} isDark={isDark} />
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function RecommendationDetailContent({ rec, isDark }: { rec: Recommendation; isDark: boolean }) {
  const bySource = (src: string): EvidenceItem[] =>
    (rec.evidence ?? []).filter((e) => e.source_module === src);

  const box = cn(
    "rounded-xl border p-3.5 text-[12.5px]",
    isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200/80 bg-slate-50/70",
  );

  return (
    <div className="mt-5 space-y-5">
      {/* 1. Recommendation Summary */}
      <div className={box}>
        <p className="mb-2 text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
          1. Recommendation Summary
        </p>
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3">
          <div>
            <span className="text-[11px] text-slate-400">Store</span>
            <p className="font-semibold">{rec.store_name}</p>
          </div>
          <div>
            <span className="text-[11px] text-slate-400">Produk / SKU</span>
            <p className="font-semibold">{rec.sku || "UNMAPPED"}</p>
          </div>
          <div>
            <span className="text-[11px] text-slate-400">Action & Priority</span>
            <p className="font-semibold">{rec.action_type} ({rec.priority})</p>
          </div>
          <div>
            <span className="text-[11px] text-slate-400">Budget Saat Ini</span>
            <p className="font-semibold">{formatRupiah(rec.current_daily_budget)}/hr</p>
          </div>
          <div>
            <span className="text-[11px] text-slate-400">Budget Rekomendasi</span>
            <p className="font-bold text-[#007AFF]">{formatRupiah(rec.proposed_daily_budget)}/hr ({rec.budget_delta_pct > 0 ? "+" : ""}{rec.budget_delta_pct}%)</p>
          </div>
          <div>
            <span className="text-[11px] text-slate-400">Est. Profit Uplift (14H)</span>
            <p className="font-bold text-emerald-600">+{formatRupiah(rec.expected_profit_delta)}</p>
          </div>
        </div>
      </div>

      {/* 2. Intelligence Evidence by Source */}
      <div className="space-y-3">
        <p className="text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
          2. Multi-Source Intelligence Evidence
        </p>

        {rec.insight_used && (
          <EvidenceGroup title="PROViO Insight — Advertising, Sales & Profit Evidence" items={bySource("PROVIO_INSIGHT")} isDark={isDark} />
        )}
        {rec.procure_used && (
          <EvidenceGroup title="PROViO Procure — HPP Final, Landed Cost & Cost Trend" items={bySource("PROVIO_PROCURE")} isDark={isDark} />
        )}
        {rec.sentric_used && (
          <EvidenceGroup title="PROViO Inventory — Available Stock, Velocity & Coverage" items={bySource("PROVIO_SENTRIX")} isDark={isDark} />
        )}
      </div>

      {/* 3. AI Analysis */}
      <div className={box}>
        <p className="mb-2.5 text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
          3. AI Business & Profit Analysis
        </p>
        <div className="space-y-2.5">
          <div>
            <span className="text-[11px] font-semibold text-slate-400">Business Problem</span>
            <p className="mt-0.5">{rec.business_problem}</p>
          </div>
          <div>
            <span className="text-[11px] font-semibold text-slate-400">Root Cause</span>
            <p className="mt-0.5">{rec.root_cause}</p>
          </div>
          <div>
            <span className="text-[11px] font-semibold text-slate-400">Opportunity</span>
            <p className="mt-0.5">{rec.opportunity}</p>
          </div>
          <div>
            <span className="text-[11px] font-semibold text-slate-400">Proposed Action</span>
            <p className="mt-0.5 font-semibold text-[#007AFF]">{rec.proposed_action}</p>
          </div>
          <div>
            <span className="text-[11px] font-semibold text-slate-400">Expected Impact</span>
            <p className="mt-0.5 text-emerald-600">{rec.expected_impact}</p>
          </div>
          <div>
            <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-amber-500">
              <ShieldAlert className="h-3.5 w-3.5" /> Risk Assessment ({rec.risk_level})
            </span>
            <p className="mt-0.5">{rec.risk_assessment}</p>
          </div>
        </div>
      </div>

      {/* 4. Data Transparency */}
      <div className={box}>
        <p className="mb-2 text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
          4. Data Transparency & Provenance
        </p>
        <div className="grid grid-cols-2 gap-2 text-[11.5px]">
          <div>
            <span className="text-slate-400">Insight Snapshot ID:</span>{" "}
            <span className="font-mono">{rec.insight_snapshot_id}</span>
          </div>
          {rec.procure_used && (
            <div>
              <span className="text-slate-400">Procure Snapshot ID:</span>{" "}
              <span className="font-mono">{rec.procure_snapshot_id || "UNAVAILABLE"}</span>
            </div>
          )}
          {rec.sentric_used && (
            <div>
              <span className="text-slate-400">Sentrix Snapshot ID:</span>{" "}
              <span className="font-mono">{rec.sentric_snapshot_id || "UNAVAILABLE"}</span>
            </div>
          )}
          <div>
            <span className="text-slate-400">Analysis Period:</span> {rec.analysis_period}
          </div>
          <div>
            <span className="text-slate-400">Data Freshness:</span>{" "}
            <span className="font-semibold text-emerald-600">{rec.data_freshness}</span>
          </div>
          <div>
            <span className="text-slate-400">Data Completeness:</span> {rec.completeness_pct}%
          </div>
          <div className="col-span-2 flex items-center gap-1 text-slate-400">
            <Clock className="h-3.5 w-3.5" /> Berlaku hingga: {new Date(rec.expires_at).toLocaleString("id-ID")}
          </div>
        </div>
      </div>
    </div>
  );
}

function EvidenceGroup({
  title,
  items,
  isDark,
}: {
  title: string;
  items: EvidenceItem[];
  isDark: boolean;
}) {
  if (items.length === 0) return null;
  return (
    <div
      className={cn(
        "rounded-xl border p-3",
        isDark ? "border-slate-800 bg-slate-900/60" : "border-slate-200/80 bg-white",
      )}
    >
      <p className="mb-2 text-[11.5px] font-semibold text-slate-500">{title}</p>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
        {items.map((it) => (
          <div
            key={it.id || it.metric_key}
            className={cn(
              "rounded-lg border px-2.5 py-2",
              isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-100 bg-slate-50/70",
            )}
          >
            <p className="text-[10.5px] text-slate-400">{it.metric_label}</p>
            <p
              className={cn(
                "mt-0.5 text-[12.5px] font-semibold",
                it.availability === "UNAVAILABLE" ? "text-amber-500" : isDark ? "text-white" : "text-slate-900",
              )}
            >
              {it.metric_value}
            </p>
          </div>
        ))}
      </div>
    </div>
  );
}

export function GrowthRecommendationsView() {
  return (
    <GrowthShell
      title="AI Recommendations Engine"
      subtitle="Rekomendasi optimasi iklan berbasis 4 dimensi (Advertising Efficiency, Product Profitability, Inventory Readiness, Business Growth Opportunity)."
    >
      <RecommendationsBody />
    </GrowthShell>
  );
}
