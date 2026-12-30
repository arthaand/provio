"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Archive,
  ArrowRight,
  BarChart3,
  CheckCircle2,
  CheckSquare,
  ClipboardList,
  Info,
  Loader2,
  Play,
  Rocket,
  Save,
  Sparkles,
  Square,
  X,
  XCircle,
} from "lucide-react";
import { useEffect, useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import {
  type CampaignReviewTask,
  type FunnelDiagnostic,
  formatRupiah,
  type ReviewChecklistItem,
  type ReviewTasksOverview,
} from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn } from "@/lib/utils/format";

const STATUS_META: Record<string, { label: string; badge: string }> = {
  OPEN: {
    label: "Perlu Review",
    badge: "bg-amber-500/15 text-amber-600 border-amber-500/30",
  },
  IN_REVIEW: {
    label: "Sedang Direview",
    badge: "bg-blue-500/15 text-[#007AFF] border-blue-500/30",
  },
  ACTION_IN_PROGRESS: {
    label: "Perbaikan Berjalan",
    badge: "bg-indigo-500/15 text-indigo-600 border-indigo-500/30",
  },
  READY_TO_RELAUNCH: {
    label: "Siap Relaunch",
    badge: "bg-emerald-500/15 text-emerald-600 border-emerald-500/30",
  },
  RELAUNCHED: {
    label: "Sudah Relaunch ke Shopee",
    badge: "bg-teal-500/15 text-teal-600 border-teal-500/30",
  },
  ARCHIVED: {
    label: "Dihentikan Permanen",
    badge: "bg-slate-500/15 text-slate-500 border-slate-500/30",
  },
};

const STAGE_META: Record<string, { label: string; color: string }> = {
  VISIBILITY: {
    label: "1. Visibility (Tayangan)",
    color: "bg-sky-500/15 text-sky-600 border-sky-500/30",
  },
  TRAFFIC_APPEAL: {
    label: "2. Traffic & Appeal (CTR/CPC)",
    color: "bg-violet-500/15 text-violet-600 border-violet-500/30",
  },
  CONVERSION: {
    label: "3. Conversion (CVR/Orders)",
    color: "bg-amber-500/15 text-amber-600 border-amber-500/30",
  },
  PROFITABILITY: {
    label: "4. Profitability (ROAS/Profit)",
    color: "bg-rose-500/15 text-rose-600 border-rose-500/30",
  },
  INVENTORY_READINESS: {
    label: "5. Inventory Readiness (Stok)",
    color: "bg-orange-500/15 text-orange-600 border-orange-500/30",
  },
};

const HEALTH_BADGE: Record<string, { label: string; cls: string }> = {
  HEALTHY: { label: "Sehat", cls: "bg-emerald-500/15 text-emerald-600" },
  WARNING: { label: "Waspada", cls: "bg-amber-500/15 text-amber-600" },
  CRITICAL: { label: "Kritis", cls: "bg-rose-500/15 text-rose-600" },
  OBSERVATION: { label: "Observasi", cls: "bg-slate-500/15 text-slate-500" },
};

const RELEVANCE_BADGE: Record<string, { label: string; cls: string }> = {
  CORE: { label: "Metrik Inti", cls: "bg-blue-500/10 text-[#007AFF]" },
  ADDED_ESSENTIAL: { label: "Ditambahkan (Esensial)", cls: "bg-emerald-500/15 text-emerald-600" },
  SECONDARY_CPC: { label: "Sekunder pada CPC", cls: "bg-slate-500/15 text-slate-500" },
};

function FunnelDiagnosticPanel({
  funnel,
  isDark,
  title,
}: {
  funnel: FunnelDiagnostic;
  isDark: boolean;
  title: string;
}) {
  const stageMeta = STAGE_META[funnel.bottleneck_stage] ?? STAGE_META.PROFITABILITY;

  return (
    <div className="space-y-4">
      {/* Executive Bottleneck Callout */}
      <div
        className={cn(
          "rounded-2xl border p-4",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-blue-100 bg-blue-50/45",
        )}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[11px] font-bold uppercase tracking-wider text-[#007AFF]">
              {title} · {funnel.analysis_period}
            </span>
            <span className={cn("rounded-full border px-2.5 py-0.5 text-[11px] font-semibold", stageMeta.color)}>
              Bottleneck: {funnel.bottleneck_label}
            </span>
          </div>
          <span
            className={cn(
              "rounded-lg px-2.5 py-1 text-xs font-bold tabular-nums",
              funnel.health_score >= 70
                ? "bg-emerald-500/15 text-emerald-600"
                : funnel.health_score >= 45
                  ? "bg-amber-500/15 text-amber-600"
                  : "bg-rose-500/15 text-rose-600",
            )}
          >
            Funnel Health Score: {funnel.health_score}/100
          </span>
        </div>
        <p className={cn("mt-2 text-[12.5px] leading-relaxed", isDark ? "text-slate-300" : "text-slate-700")}>
          {funnel.executive_summary}
        </p>

        {/* Visual 4-Stage Conversion Progression */}
        <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-4">
          {[
            {
              stage: "Stage 1 · Visibility",
              primary: `${funnel.impressions.toLocaleString("id-ID")} Tayangan`,
              sub: `CPM ${formatRupiah(funnel.cpm)}`,
            },
            {
              stage: "Stage 2 · Traffic Appeal",
              primary: `${funnel.clicks.toLocaleString("id-ID")} Klik`,
              sub: `CTR ${funnel.ctr.toFixed(2)}% · CPC ${formatRupiah(funnel.cpc)}`,
            },
            {
              stage: "Stage 3 · Storefront Conversion",
              primary: `${funnel.ad_orders.toLocaleString("id-ID")} Pesanan`,
              sub: `CVR ${funnel.cvr.toFixed(2)}% · CPA ${funnel.ad_orders > 0 ? formatRupiah(funnel.cpa) : "0 Order"}`,
            },
            {
              stage: "Stage 4 · Profit Sustainability",
              primary: formatRupiah(funnel.advertising_profit),
              sub: `ROAS ${funnel.roas.toFixed(2)}x (Impas ${funnel.breakeven_roas.toFixed(2)}x)`,
              profit: funnel.advertising_profit,
            },
          ].map((st, idx) => (
            <div
              key={st.stage}
              className={cn(
                "relative rounded-xl border p-3",
                isDark ? "border-slate-800 bg-slate-950/70" : "border-slate-200 bg-white",
              )}
            >
              <div className="flex items-center justify-between text-[10.5px] font-semibold uppercase tracking-wide text-slate-400">
                <span>{st.stage}</span>
                {idx < 3 && <ArrowRight className="hidden h-3.5 w-3.5 text-slate-400 sm:block" />}
              </div>
              <p
                className={cn(
                  "mt-1 text-[14.5px] font-bold tabular-nums",
                  st.profit !== undefined
                    ? st.profit < 0
                      ? "text-rose-600"
                      : "text-emerald-600"
                    : isDark
                      ? "text-white"
                      : "text-slate-900",
                )}
              >
                {st.primary}
              </p>
              <p className="mt-0.5 text-[11px] text-slate-500">{st.sub}</p>
            </div>
          ))}
        </div>
      </div>

      {/* AI Actionable Recommendations per Funnel Stage */}
      <div
        className={cn(
          "rounded-2xl border p-4",
          isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white",
        )}
      >
        <h4 className="mb-3 inline-flex items-center gap-1.5 text-[12px] font-bold uppercase tracking-wider text-[#007AFF]">
          <Sparkles className="h-4 w-4" /> Rekomendasi Perbaikan Berdasarkan Bottleneck Funnel
        </h4>
        <div className="space-y-2.5">
          {(funnel.recommendations ?? []).map((rec, idx) => (
            <div
              key={`${rec.stage}-${idx}`}
              className={cn(
                "rounded-xl border p-3 text-[12.5px]",
                isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/90 bg-slate-50/70",
              )}
            >
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className={cn(
                    "rounded-md px-2 py-0.5 text-[10.5px] font-bold uppercase",
                    rec.priority === "CRITICAL"
                      ? "bg-rose-500/15 text-rose-600"
                      : rec.priority === "HIGH"
                        ? "bg-amber-500/15 text-amber-600"
                        : "bg-blue-500/15 text-[#007AFF]",
                  )}
                >
                  {rec.priority}
                </span>
                <span className="text-[11px] font-semibold text-slate-400">
                  {STAGE_META[rec.stage]?.label ?? rec.stage} · {rec.owner_module}
                </span>
              </div>
              <p className={cn("mt-1 font-medium", isDark ? "text-slate-200" : "text-slate-800")}>
                <strong>Masalah:</strong> {rec.issue}
              </p>
              <p className="mt-1 text-[#007AFF]">
                <strong>Tindakan:</strong> {rec.action}
              </p>
              <p className="mt-0.5 text-[11.5px] text-emerald-600">
                <strong>Target Dampak:</strong> {rec.expected_impact}
              </p>
            </div>
          ))}
        </div>
      </div>

      {/* Complete Marketing Funnel Metrics Table (Metric | Fungsi | Nilai | Benchmark | Status) */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h4 className="text-[13px] font-bold">
            Matriks Evaluasi Marketing Funnel & Profitabilitas (Multi-Source PROViO)
          </h4>
          <p className="text-[11.5px] text-slate-500">
            Mencakup metrik inti iklan, penambahan metrik esensial konversi & unit economics (CVR, AOV, Break-even ROAS, Margin Kontribusi, Stok Siap Jual), serta penyaringan metrik non-relevan.
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-[12px]">
            <thead
              className={cn(
                "border-b text-[11px] uppercase tracking-wider",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">Metric</th>
                <th className="px-3.5 py-2.5">Fungsi & Rumus</th>
                <th className="px-3.5 py-2.5">Nilai Aktual</th>
                <th className="px-3.5 py-2.5">Benchmark</th>
                <th className="px-3.5 py-2.5">Status</th>
                <th className="px-3.5 py-2.5">Evaluasi AI</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
              {(funnel.metrics ?? []).map((m) => {
                const hb = HEALTH_BADGE[m.health] ?? HEALTH_BADGE.OBSERVATION;
                const rb = RELEVANCE_BADGE[m.relevance_note] ?? RELEVANCE_BADGE.CORE;
                return (
                  <tr key={m.code} className={isDark ? "hover:bg-slate-800/40" : "hover:bg-slate-50/80"}>
                    <td className="px-3.5 py-2.5 align-top">
                      <div className="font-semibold">{m.name}</div>
                      <span className={cn("mt-1 inline-block rounded px-1.5 py-0.5 text-[10px] font-semibold", rb.cls)}>
                        {rb.label}
                      </span>
                    </td>
                    <td className="max-w-xs px-3.5 py-2.5 align-top">
                      <p className={isDark ? "text-slate-300" : "text-slate-700"}>{m.role}</p>
                      <p className="mt-0.5 font-mono text-[10.5px] text-slate-400">{m.formula}</p>
                    </td>
                    <td className="whitespace-nowrap px-3.5 py-2.5 align-top font-bold tabular-nums">
                      {m.formatted_value}
                    </td>
                    <td className="px-3.5 py-2.5 align-top text-[11.5px] text-slate-500">{m.benchmark}</td>
                    <td className="whitespace-nowrap px-3.5 py-2.5 align-top">
                      <span className={cn("rounded-full px-2 py-0.5 text-[10.5px] font-bold", hb.cls)}>
                        {hb.label}
                      </span>
                    </td>
                    <td className="max-w-xs px-3.5 py-2.5 align-top text-[11.5px] text-slate-500">{m.insight}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Filtered / Excluded Non-Relevant Metrics */}
      {(funnel.excluded_metrics ?? []).length > 0 && (
        <div
          className={cn(
            "rounded-2xl border p-3.5 text-[12px]",
            isDark ? "border-slate-800 bg-slate-900/60" : "border-slate-200 bg-slate-50/80",
          )}
        >
          <p className="mb-2 inline-flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wider text-slate-500">
            <XCircle className="h-3.5 w-3.5 text-rose-500" /> Metrik Tidak Relevan yang Dihapus / Dikecualikan dari Keputusan
          </p>
          <div className="grid grid-cols-1 gap-2 md:grid-cols-3">
            {funnel.excluded_metrics.map((ex) => (
              <div
                key={ex.name}
                className={cn(
                  "rounded-xl border p-2.5",
                  isDark ? "border-slate-800 bg-slate-950/50" : "border-slate-200 bg-white",
                )}
              >
                <p className="font-semibold">{ex.name}</p>
                <p className="mt-0.5 text-[11px] text-slate-500">{ex.reason}</p>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function ReviewTasksBody() {
  const { isDark, periodDays, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();
  // Hooks run unconditionally: `useCan(a) || useCan(b)` skipped the second call.
  const canManageA = useCan("reconciliation:approve");
  const canManageB = useCan("merchant:manage");
  const canManageC = useCan("integrations:write");
  const canManage = canManageA || canManageB || canManageC;

  const [activeTab, setActiveTab] = useState<"TASKS" | "STORE_FUNNEL">("TASKS");
  const [statusFilter, setStatusFilter] = useState("ALL");
  const [selected, setSelected] = useState<CampaignReviewTask | null>(null);

  // Editable form state inside task drawer
  const [editStatus, setEditStatus] = useState("IN_REVIEW");
  const [editPriority, setEditPriority] = useState("HIGH");
  const [editNotes, setEditNotes] = useState("");
  const [editResolution, setEditResolution] = useState("");
  const [editChecklist, setEditChecklist] = useState<ReviewChecklistItem[]>([]);
  const [relaunchBudget, setRelaunchBudget] = useState(100000);
  const [relaunchRoas, setRelaunchRoas] = useState(5.0);
  const [feedbackMsg, setFeedbackMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-review-tasks", storeQueryParam, statusFilter, periodDays],
    queryFn: () => {
      const qs = new URLSearchParams();
      if (storeQueryParam) qs.set("store_id", storeQueryParam);
      if (statusFilter !== "ALL") qs.set("status", statusFilter);
      qs.set("days", String(periodDays));
      return api<ReviewTasksOverview>(`/growth/review-tasks?${qs.toString()}`);
    },
  });

  useEffect(() => {
    if (selected) {
      setEditStatus(selected.status);
      setEditPriority(selected.priority);
      setEditNotes(selected.review_notes || "");
      setEditResolution(selected.resolution_action || "");
      setEditChecklist(selected.checklist ?? []);
      setRelaunchBudget(selected.relaunch_daily_budget >= 100000 ? selected.relaunch_daily_budget : 100000);
      setRelaunchRoas(
        selected.relaunch_roas_target >= 0
          ? selected.relaunch_roas_target
          : Math.max(4, Number((selected.funnel.breakeven_roas * 1.25).toFixed(1)) || 5),
      );
    }
  }, [selected]);

  const updateMut = useMutation({
    mutationFn: (vars: {
      id: string;
      status: string;
      priority: string;
      review_notes: string;
      resolution_action: string;
      checklist: ReviewChecklistItem[];
      relaunch_daily_budget: number;
      relaunch_roas_target: number;
    }) =>
      api<CampaignReviewTask>(`/growth/review-tasks/${vars.id}`, {
        method: "PUT",
        body: {
          status: vars.status,
          priority: vars.priority,
          review_notes: vars.review_notes,
          resolution_action: vars.resolution_action,
          checklist: vars.checklist,
          relaunch_daily_budget: Math.max(100000, vars.relaunch_daily_budget),
          relaunch_roas_target: vars.relaunch_roas_target,
        },
      }),
    onSuccess: (updated) => {
      setSelected(updated);
      setFeedbackMsg({ type: "ok", text: "Progress review & checklist perbaikan berhasil disimpan." });
      queryClient.invalidateQueries({ queryKey: ["growth-review-tasks"] });
    },
    onError: (err) => setFeedbackMsg({ type: "err", text: errorMessage(err) }),
  });

  const relaunchMut = useMutation({
    mutationFn: (vars: { id: string; daily_budget: number; roas_target: number; note: string }) =>
      api<CampaignReviewTask>(`/growth/review-tasks/${vars.id}/relaunch`, {
        method: "POST",
        body: {
          daily_budget: vars.daily_budget,
          roas_target: vars.roas_target,
          note: vars.note,
        },
      }),
    onSuccess: (updated) => {
      setSelected(updated);
      setFeedbackMsg({
        type: "ok",
        text: `Kampanye #${updated.external_campaign_id} berhasil di-relaunch ke Shopee (Modal ${formatRupiah(updated.relaunch_daily_budget)}/hr · Target ROAS ${updated.relaunch_roas_target > 0 ? `${updated.relaunch_roas_target}x` : "Auto ROAS"})!`,
      });
      queryClient.invalidateQueries({ queryKey: ["growth-review-tasks"] });
      queryClient.invalidateQueries({ queryKey: ["growth-campaigns-v3"] });
      queryClient.invalidateQueries({ queryKey: ["growth-overview"] });
    },
    onError: (err) => setFeedbackMsg({ type: "err", text: errorMessage(err) }),
  });

  function toggleChecklistItem(itemId: string) {
    setEditChecklist((prev) =>
      prev.map((it) => (it.id === itemId ? { ...it, done: !it.done } : it)),
    );
  }

  const tasks = data?.tasks ?? [];

  return (
    <div className="space-y-4">
      {/* Top KPI Cards */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        {[
          { label: "Perlu Review (Open)", val: data?.open_count ?? 0, tone: "text-amber-600" },
          { label: "Perbaikan Berjalan", val: data?.in_progress_count ?? 0, tone: "text-[#007AFF]" },
          { label: "Siap Relaunch", val: data?.ready_to_relaunch_count ?? 0, tone: "text-emerald-600" },
          { label: "Sudah Relaunch", val: data?.relaunched_count ?? 0, tone: "text-teal-600" },
          {
            label: "Biaya Bakar Dihentikan / Hari",
            val: formatRupiah(data?.saved_daily_burn ?? 0),
            tone: "text-emerald-600",
          },
        ].map((kpi) => (
          <div
            key={kpi.label}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className="text-[11px] font-medium text-slate-400">{kpi.label}</p>
            <p className={cn("mt-1 text-xl font-bold tabular-nums", kpi.tone)}>{kpi.val}</p>
          </div>
        ))}
      </div>

      {/* Mode Switcher: Task List vs Store-Wide Marketing Funnel */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className={cn(
            "inline-flex rounded-xl border p-0.5 text-[12.5px]",
            isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-100/80",
          )}
        >
          <button
            type="button"
            onClick={() => setActiveTab("TASKS")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition",
              activeTab === "TASKS"
                ? "bg-[#007AFF] text-white"
                : isDark
                  ? "text-slate-400 hover:text-white"
                  : "text-slate-600 hover:text-slate-900",
            )}
          >
            <ClipboardList className="h-3.5 w-3.5" />
            Task List Kampanye Di-Pause ({tasks.length})
          </button>
          <button
            type="button"
            onClick={() => setActiveTab("STORE_FUNNEL")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition",
              activeTab === "STORE_FUNNEL"
                ? "bg-[#007AFF] text-white"
                : isDark
                  ? "text-slate-400 hover:text-white"
                  : "text-slate-600 hover:text-slate-900",
            )}
          >
            <BarChart3 className="h-3.5 w-3.5" />
            Marketing Funnel & Kamus Metrik Toko
          </button>
        </div>

        {activeTab === "TASKS" && (
          <div
            className={cn(
              "inline-flex flex-wrap rounded-xl border p-0.5 text-[11.5px]",
              isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50",
            )}
          >
            {[
              { code: "ALL", label: "Semua Task" },
              { code: "OPEN", label: "Perlu Review" },
              { code: "IN_REVIEW", label: "Direview" },
              { code: "ACTION_IN_PROGRESS", label: "Perbaikan" },
              { code: "READY_TO_RELAUNCH", label: "Siap Relaunch" },
              { code: "RELAUNCHED", label: "Relaunched" },
              { code: "ARCHIVED", label: "Diarsipkan" },
            ].map((st) => (
              <button
                key={st.code}
                type="button"
                onClick={() => setStatusFilter(st.code)}
                className={cn(
                  "rounded-lg px-2.5 py-1 font-medium transition",
                  statusFilter === st.code
                    ? "bg-[#007AFF] text-white"
                    : isDark
                      ? "text-slate-400 hover:text-white"
                      : "text-slate-600 hover:text-slate-900",
                )}
              >
                {st.label}
              </button>
            ))}
          </div>
        )}
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {isLoading ? (
        <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat Campaign Recovery & diagnostik Marketing Funnel...
        </div>
      ) : activeTab === "STORE_FUNNEL" ? (
        data?.aggregate_funnel ? (
          <FunnelDiagnosticPanel
            funnel={data.aggregate_funnel}
            isDark={isDark}
            title="Agregat Marketing Funnel Seluruh Kampanye Toko"
          />
        ) : null
      ) : tasks.length === 0 ? (
        <div
          className={cn(
            "rounded-2xl border border-dashed p-10 text-center text-sm",
            isDark ? "border-slate-800 text-slate-400" : "border-slate-300 text-slate-500",
          )}
        >
          Belum ada task review pada filter ini. Setiap kali rekomendasi <strong>Pause Campaign</strong> di-approve di Approval Center, kampanye otomatis masuk ke daftar ini beserta analisis Marketing Funnel lengkap.
        </div>
      ) : (
        <div className="space-y-3.5">
          {tasks.map((task) => {
            const stMeta = STATUS_META[task.status] ?? STATUS_META.OPEN;
            const bnMeta = STAGE_META[task.bottleneck_stage] ?? STAGE_META.PROFITABILITY;
            const doneCount = (task.checklist ?? []).filter((c) => c.done).length;
            const totalCount = (task.checklist ?? []).length;

            return (
              <div
                key={task.id}
                onClick={() => {
                  setFeedbackMsg(null);
                  setSelected(task);
                }}
                className={cn(
                  "cursor-pointer rounded-2xl border p-4 transition",
                  isDark
                    ? "border-slate-800 bg-slate-900/75 hover:border-blue-500/45"
                    : "border-slate-200 bg-white shadow-2xs hover:border-blue-300",
                )}
              >
                <div className="flex flex-col justify-between gap-3 lg:flex-row lg:items-start">
                  <div className="space-y-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="font-mono text-[11px] font-bold text-[#007AFF]">{task.task_code}</span>
                      {task.recommendation_code && (
                        <span className="font-mono text-[11px] text-slate-400">· {task.recommendation_code}</span>
                      )}
                      <span className={cn("rounded-full border px-2.5 py-0.5 text-[10.5px] font-bold", stMeta.badge)}>
                        {stMeta.label}
                      </span>
                      <span className={cn("rounded-full border px-2.5 py-0.5 text-[10.5px] font-semibold", bnMeta.color)}>
                        Bottleneck: {bnMeta.label}
                      </span>
                      <span
                        className={cn(
                          "rounded-md px-2 py-0.5 text-[10.5px] font-semibold uppercase",
                          task.campaign_status === "paused"
                            ? "bg-amber-500/15 text-amber-600"
                            : "bg-emerald-500/15 text-emerald-600",
                        )}
                      >
                        Shopee: {task.campaign_status}
                      </span>
                    </div>

                    <h3 className={cn("text-[15px] font-bold", isDark ? "text-white" : "text-slate-900")}>
                      {task.campaign_name}
                    </h3>
                    <p className="text-[12px] text-slate-500">
                      {task.store_name} · Kampanye #{task.external_campaign_id}
                      {task.sku ? ` · SKU ${task.sku}` : ""} · Stok Siap Jual:{" "}
                      <strong>{task.funnel.available_stock} pcs</strong>
                    </p>
                    <p className="line-clamp-2 text-[12px] text-slate-500">
                      <strong>Alasan Pause:</strong> {task.pause_reason}
                    </p>
                  </div>

                  <div className="flex shrink-0 flex-col items-start gap-1.5 lg:items-end">
                    <span
                      className={cn(
                        "text-[13px] font-bold tabular-nums",
                        task.funnel.advertising_profit < 0 ? "text-rose-600" : "text-emerald-600",
                      )}
                    >
                      Ad Profit ({periodDays}H): {formatRupiah(task.funnel.advertising_profit)}
                    </span>
                    <span className="text-[11.5px] text-slate-400">
                      Checklist Tindakan: <strong>{doneCount}/{totalCount}</strong> selesai
                    </span>
                    <span className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
                      Review Funnel & Tindakan <ArrowRight className="h-3.5 w-3.5" />
                    </span>
                  </div>
                </div>

                {/* Compact Funnel Strip on Card */}
                <div
                  className={cn(
                    "mt-3 grid grid-cols-2 gap-2 rounded-xl border p-2.5 text-[11.5px] sm:grid-cols-6",
                    isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-100 bg-slate-50/80",
                  )}
                >
                  <div>
                    <span className="text-slate-400">Impressions</span>
                    <p className="font-semibold tabular-nums">{task.funnel.impressions.toLocaleString("id-ID")}</p>
                  </div>
                  <div>
                    <span className="text-slate-400">Clicks & CTR</span>
                    <p className="font-semibold tabular-nums">
                      {task.funnel.clicks.toLocaleString("id-ID")} ({task.funnel.ctr.toFixed(2)}%)
                    </p>
                  </div>
                  <div>
                    <span className="text-slate-400">CPC</span>
                    <p className="font-semibold tabular-nums">{formatRupiah(task.funnel.cpc)}</p>
                  </div>
                  <div>
                    <span className="text-slate-400">Orders & CVR</span>
                    <p className="font-semibold tabular-nums">
                      {task.funnel.ad_orders} ({task.funnel.cvr.toFixed(2)}%)
                    </p>
                  </div>
                  <div>
                    <span className="text-slate-400">Ad Spend</span>
                    <p className="font-semibold tabular-nums">{formatRupiah(task.funnel.ad_spend)}</p>
                  </div>
                  <div>
                    <span className="text-slate-400">ROAS vs Impas</span>
                    <p className="font-semibold tabular-nums">
                      {task.funnel.roas.toFixed(2)}x / {task.funnel.breakeven_roas.toFixed(2)}x
                    </p>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Full Campaign Review & Funnel Action Drawer */}
      {selected && (
        <div
          className="fixed inset-0 z-50 flex justify-end bg-black/50 backdrop-blur-xs"
          onClick={() => setSelected(null)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className={cn(
              "h-full w-full max-w-4xl overflow-y-auto border-l p-6 shadow-2xl",
              isDark ? "border-slate-800 bg-[#0F172A] text-slate-100" : "border-slate-200 bg-white text-slate-900",
            )}
          >
            <div
              className="flex items-start justify-between gap-3 border-b pb-4"
              style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}
            >
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs font-bold text-[#007AFF]">{selected.task_code}</span>
                  <span
                    className={cn(
                      "rounded-full border px-2.5 py-0.5 text-[11px] font-bold",
                      (STATUS_META[selected.status] ?? STATUS_META.OPEN).badge,
                    )}
                  >
                    {(STATUS_META[selected.status] ?? STATUS_META.OPEN).label}
                  </span>
                  <span className="text-xs text-slate-400">
                    Shopee Kampanye #{selected.external_campaign_id} · Status Live:{" "}
                    <strong>{selected.campaign_status}</strong>
                  </span>
                </div>
                <h2 className="mt-1.5 text-lg font-bold">{selected.campaign_name}</h2>
                <p className="mt-0.5 text-xs text-slate-500">
                  {selected.store_name} {selected.sku ? `· SKU ${selected.sku}` : ""} · HPP Final:{" "}
                  <strong>{formatRupiah(selected.funnel.final_hpp)}</strong> · Harga Jual:{" "}
                  <strong>{formatRupiah(selected.funnel.selling_price)}</strong> · Stok Tersedia:{" "}
                  <strong>{selected.funnel.available_stock} pcs</strong>
                </p>
              </div>
              <button
                type="button"
                onClick={() => setSelected(null)}
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-500/10"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {feedbackMsg && (
              <div
                className={cn(
                  "mt-4 flex items-center gap-2 rounded-xl border p-3 text-xs font-medium",
                  feedbackMsg.type === "ok"
                    ? "border-emerald-300 bg-emerald-50 text-emerald-900"
                    : "border-rose-300 bg-rose-50 text-rose-800",
                )}
              >
                {feedbackMsg.type === "ok" ? (
                  <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600" />
                ) : (
                  <AlertTriangle className="h-4 w-4 shrink-0 text-rose-600" />
                )}
                <span>{feedbackMsg.text}</span>
              </div>
            )}

            {/* Actionable Checklist & Workflow Section */}
            <div
              className={cn(
                "mt-4 rounded-2xl border p-4",
                isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-slate-50/70",
              )}
            >
              <h3 className="text-[12.5px] font-bold uppercase tracking-wider text-[#007AFF]">
                Checklist Tindakan Perbaikan & Status Review
              </h3>
              <p className="mt-0.5 text-xs text-slate-500">
                Selesaikan item perbaikan di bawah ini sebelum memutuskan apakah kampanye layak diaktifkan kembali (relaunch) atau dihentikan permanen.
              </p>

              <div className="mt-3 space-y-2">
                {editChecklist.map((chk) => (
                  <button
                    key={chk.id}
                    type="button"
                    onClick={() => toggleChecklistItem(chk.id)}
                    className={cn(
                      "flex w-full items-start gap-2.5 rounded-xl border p-2.5 text-left text-[12.5px] transition",
                      chk.done
                        ? isDark
                          ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-200"
                          : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
                        : isDark
                          ? "border-slate-800 bg-slate-950/60 text-slate-200"
                          : "border-slate-200 bg-white text-slate-800",
                    )}
                  >
                    {chk.done ? (
                      <CheckSquare className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                    ) : (
                      <Square className="mt-0.5 h-4 w-4 shrink-0 text-slate-400" />
                    )}
                    <span className={chk.done ? "line-through opacity-80" : ""}>{chk.label}</span>
                  </button>
                ))}
              </div>

              {canManage && (
                <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                      Status Tindak Lanjut
                    </label>
                    <select
                      value={editStatus}
                      onChange={(e) => setEditStatus(e.target.value)}
                      className={cn(
                        "w-full rounded-xl border px-3 py-2 text-[12.5px] outline-none focus:border-[#007AFF]",
                        isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-white text-slate-900",
                      )}
                    >
                      <option value="OPEN">Perlu Review (OPEN)</option>
                      <option value="IN_REVIEW">Sedang Direview (IN_REVIEW)</option>
                      <option value="ACTION_IN_PROGRESS">Perbaikan Berjalan (ACTION_IN_PROGRESS)</option>
                      <option value="READY_TO_RELAUNCH">Siap Relaunch (READY_TO_RELAUNCH)</option>
                      <option value="ARCHIVED">Hentikan Permanen / Arsipkan (ARCHIVED)</option>
                    </select>
                  </div>

                  <div>
                    <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                      Keputusan / Tindakan Utama
                    </label>
                    <input
                      type="text"
                      value={editResolution}
                      onChange={(e) => setEditResolution(e.target.value)}
                      placeholder="Contoh: Ganti foto sampul + pasang voucher toko 5% + turunkan bid CPC"
                      className={cn(
                        "w-full rounded-xl border px-3 py-2 text-[12.5px] outline-none focus:border-[#007AFF]",
                        isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-white text-slate-900",
                      )}
                    />
                  </div>

                  <div className="sm:col-span-2">
                    <label className="mb-1 block text-[11px] font-semibold text-slate-400">
                      Catatan Evaluasi Tim Marketing / Merchandising
                    </label>
                    <textarea
                      rows={2}
                      value={editNotes}
                      onChange={(e) => setEditNotes(e.target.value)}
                      placeholder="Catat hasil review produk, perubahan harga/foto, atau alasan penghentian..."
                      className={cn(
                        "w-full rounded-xl border p-2.5 text-[12.5px] outline-none focus:border-[#007AFF]",
                        isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-white text-slate-900",
                      )}
                    />
                  </div>

                  <div className="space-y-3 sm:col-span-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        disabled={updateMut.isPending}
                        onClick={() =>
                          updateMut.mutate({
                            id: selected.id,
                            status: editStatus,
                            priority: editPriority,
                            review_notes: editNotes,
                            resolution_action: editResolution,
                            checklist: editChecklist,
                            relaunch_daily_budget: Math.max(100000, relaunchBudget),
                            relaunch_roas_target: relaunchRoas,
                          })
                        }
                        className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0066D6] disabled:opacity-60"
                      >
                        {updateMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
                        Simpan Progress Review
                      </button>

                      {selected.status !== "ARCHIVED" && (
                        <button
                          type="button"
                          disabled={updateMut.isPending}
                          onClick={() =>
                            updateMut.mutate({
                              id: selected.id,
                              status: "ARCHIVED",
                              priority: editPriority,
                              review_notes: editNotes,
                              resolution_action: editResolution || "RETIRED_PERMANENTLY",
                              checklist: editChecklist,
                              relaunch_daily_budget: Math.max(100000, relaunchBudget),
                              relaunch_roas_target: relaunchRoas,
                            })
                          }
                          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-300 px-3 py-2 text-[12px] font-semibold text-slate-600 hover:bg-slate-100"
                        >
                          <Archive className="h-3.5 w-3.5" /> Hentikan Permanen
                        </button>
                      )}
                    </div>

                    {/* Live Shopee Relaunch Action with Target ROAS + Min Rp100.000 Daily Budget */}
                    <div
                      className={cn(
                        "rounded-xl border p-3",
                        isDark
                          ? "border-emerald-500/30 bg-emerald-500/10"
                          : "border-emerald-300 bg-emerald-50/75",
                      )}
                    >
                      <div className="mb-2 flex flex-wrap items-center justify-between gap-1 text-[11.5px]">
                        <span className="font-bold text-emerald-700">
                          Konfigurasi Relaunch Kampanye ke Shopee Open API v2
                        </span>
                        <span className="text-slate-500">
                          Impas HPP: <strong>{selected.funnel.breakeven_roas.toFixed(2)}x</strong> · Isi ROAS{" "}
                          <code>0</code> untuk Auto ROAS Shopee
                        </span>
                      </div>

                      <div className="flex flex-wrap items-end justify-between gap-3">
                        <div className="flex flex-wrap items-end gap-3">
                          <div className="text-[11px]">
                            <label className="block font-semibold text-emerald-700">
                              Modal Harian Relaunch (Min Rp100.000)
                            </label>
                            <input
                              type="number"
                              min={100000}
                              step={5000}
                              value={relaunchBudget}
                              onChange={(e) => setRelaunchBudget(Number(e.target.value))}
                              onBlur={() => {
                                if (!relaunchBudget || relaunchBudget < 100000) {
                                  setRelaunchBudget(100000);
                                }
                              }}
                              className={cn(
                                "mt-1 w-40 rounded-lg border px-2.5 py-1.5 text-xs font-bold tabular-nums outline-none",
                                relaunchBudget < 100000
                                  ? "border-rose-400 bg-rose-50 text-rose-700"
                                  : isDark
                                    ? "border-slate-700 bg-slate-900 text-white"
                                    : "border-emerald-300 bg-white text-slate-900",
                              )}
                            />
                            {relaunchBudget < 100000 && (
                              <span className="mt-0.5 block text-[10.5px] font-semibold text-rose-600">
                                Wajib minimal Rp100.000
                              </span>
                            )}
                          </div>

                          <div className="text-[11px]">
                            <label className="block font-semibold text-emerald-700">
                              Target ROAS Shopee (x)
                            </label>
                            <input
                              type="number"
                              min={0}
                              max={100}
                              step={0.5}
                              value={relaunchRoas}
                              onChange={(e) => setRelaunchRoas(Math.max(0, Number(e.target.value)))}
                              className={cn(
                                "mt-1 w-32 rounded-lg border px-2.5 py-1.5 text-xs font-bold tabular-nums outline-none",
                                isDark
                                  ? "border-slate-700 bg-slate-900 text-white"
                                  : "border-emerald-300 bg-white text-slate-900",
                              )}
                            />
                          </div>
                        </div>

                        <button
                          type="button"
                          disabled={relaunchMut.isPending || relaunchBudget < 100000}
                          onClick={() =>
                            relaunchMut.mutate({
                              id: selected.id,
                              daily_budget: Math.max(100000, relaunchBudget),
                              roas_target: Math.max(0, relaunchRoas),
                              note: editResolution || editNotes,
                            })
                          }
                          className="inline-flex items-center gap-1.5 rounded-xl bg-emerald-600 px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-60"
                        >
                          {relaunchMut.isPending ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <Rocket className="h-3.5 w-3.5" />
                          )}
                          Relaunch ke Shopee
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              )}
            </div>

            {/* Full Campaign Marketing Funnel & Recommendations */}
            <div className="mt-5">
              <FunnelDiagnosticPanel
                funnel={selected.funnel}
                isDark={isDark}
                title={`Diagnostik Marketing Funnel Kampanye #${selected.external_campaign_id}`}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export function GrowthReviewTasksView() {
  return (
    <GrowthShell
      title="Campaign Recovery"
      subtitle="Daftar tindak lanjut kampanye yang di-pause beserta evaluasi lengkap 4 tahap Marketing Funnel, unit economics HPP, kesiapan stok, dan rekomendasi perbaikan sebelum relaunch."
    >
      <ReviewTasksBody />
    </GrowthShell>
  );
}
