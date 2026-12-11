"use client";

import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Check, Circle, Clock, Loader2, Play, XCircle } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import {
  formatRupiah,
  type CampaignAllocationSim,
  type ExecutionJobItem,
  type OptimizationAction,
} from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

export type ApplyInput = {
  period_days: number;
  total_daily_budget: number;
  horizon_days: number;
  min_profit_margin_pct: number;
  min_roas: number;
  simulated_hpp_delta_pct: number;
};

export function isRunnable(a: OptimizationAction) {
  return a.kind === "PAUSE" || a.kind === "RESUME" || a.kind === "INCREASE" || a.kind === "DECREASE";
}

const LABEL: Record<OptimizationAction["kind"], string> = {
  PAUSE: "Jeda",
  RESUME: "Aktifkan lagi",
  INCREASE: "Naikkan",
  DECREASE: "Turunkan",
  MANUAL: "Ubah sendiri",
  BLOCKED: "Tertahan",
  NONE: "Tidak diubah",
};

const TONE: Record<OptimizationAction["kind"], string> = {
  PAUSE: "bg-rose-500/15 text-rose-600",
  RESUME: "bg-emerald-500/15 text-emerald-600",
  INCREASE: "bg-emerald-500/15 text-emerald-600",
  DECREASE: "bg-amber-500/15 text-amber-600",
  MANUAL: "bg-blue-500/15 text-[#007AFF]",
  BLOCKED: "bg-slate-500/15 text-slate-500",
  NONE: "bg-slate-500/15 text-slate-500",
};

/** The change in words: what the budget is now and what it becomes. */
function change(al: CampaignAllocationSim) {
  const { kind, budget } = al.action;
  if (kind === "PAUSE") return `${formatRupiah(al.current_daily_budget)}/hari → berhenti`;
  if (kind === "RESUME") return `Jalan lagi, ${formatRupiah(budget)}/hari`;
  return `${formatRupiah(al.current_daily_budget)} → ${formatRupiah(budget)}`;
}

export function ActionCell({ al, isDark, onRun }: { al: CampaignAllocationSim; isDark: boolean; onRun?: () => void }) {
  const a = al.action;
  return (
    <div className="space-y-1">
      <div className="flex items-center gap-2">
        <span className={cn("rounded-md px-2 py-0.5 text-[11px] font-bold", TONE[a.kind])}>{LABEL[a.kind]}</span>
        {onRun && (
          <button
            type="button"
            onClick={onRun}
            aria-label={`Jalankan untuk ${al.campaign_name}`}
            className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11.5px] font-semibold text-[#007AFF] hover:bg-[#007AFF]/10"
          >
            <Play className="h-3 w-3" /> Jalankan
          </button>
        )}
      </div>
      {(isRunnable(a) || a.kind === "MANUAL") && (
        <p className={cn("text-[12px] font-semibold tabular-nums", isDark ? "text-white" : "text-slate-900")}>
          {change(al)}
          {a.partial && <span className="ml-1 font-normal text-slate-500">(bertahap)</span>}
        </p>
      )}
      {a.reason && a.kind !== "MANUAL" && <p className="text-[11.5px] text-slate-500">{a.reason}</p>}
      {a.check && (
        <p className="flex items-start gap-1 text-[11.5px] text-amber-600">
          <AlertTriangle className="mt-0.5 h-3 w-3 shrink-0" /> {a.check}
        </p>
      )}
      {a.pending && isRunnable(a) && (
        <p className="flex items-start gap-1 text-[11.5px] text-slate-500">
          <Clock className="mt-0.5 h-3 w-3 shrink-0" /> Ada permintaan yang menunggu di Approval Center
        </p>
      )}
    </div>
  );
}

type Outcome = { state: "wait" | "run" | "ok" | "filed" | "fail"; text: string };

/** Confirms the chosen changes, files them, and for approvers sends them one by one.
 *  If the page closes halfway, what is left stays waiting in the Approval Center. */
export function ApplyOptimizationDialog({
  items,
  input,
  storeId,
  horizonDays,
  canApprove,
  isDark,
  onClose,
}: {
  items: CampaignAllocationSim[];
  input: ApplyInput;
  storeId?: string;
  horizonDays: number;
  canApprove: boolean;
  isDark: boolean;
  onClose: (changed: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const [rows] = useState(items); // the list as confirmed, also after the page recalculates
  const [phase, setPhase] = useState<"ask" | "busy" | "done">("ask");
  const [sent, setSent] = useState(false);
  const [problem, setProblem] = useState("");
  const [outcome, setOutcome] = useState<Record<string, Outcome>>({});
  const set = (id: string, o: Outcome) => setOutcome((old) => ({ ...old, [id]: o }));

  async function go(execute: boolean) {
    setPhase("busy");
    setSent(execute);
    setProblem("");
    try {
      const qs = storeId ? `?store_id=${encodeURIComponent(storeId)}` : "";
      const { items: filed } = await api<{ items: { campaign_id: string; approval_id: string; message: string }[] }>(
        `/growth/profit-optimization/apply${qs}`,
        {
          method: "POST",
          body: {
            ...input,
            picks: rows.map((al) => ({ campaign_id: al.campaign_id, kind: al.action.kind, budget: al.action.budget })),
          },
        },
      );
      for (const f of filed) {
        set(
          f.campaign_id,
          !f.approval_id
            ? { state: "fail", text: f.message }
            : execute
              ? { state: "wait", text: "Menunggu giliran" }
              : { state: "filed", text: "Menunggu persetujuan" },
        );
      }
      if (execute) {
        for (const f of filed.filter((x) => x.approval_id)) {
          set(f.campaign_id, { state: "run", text: "Mengirim ke Shopee…" });
          try {
            const res = await api<{ execution?: ExecutionJobItem | null }>(`/growth/approvals/${f.approval_id}/decide`, {
              method: "POST",
              body: { decision: "APPROVE", note: "Disetujui di Profit Optimization", execute_now: true },
            });
            const job = res.execution;
            if (job?.status === "EXECUTED") set(f.campaign_id, { state: "ok", text: "Sudah diubah di Shopee" });
            else if (job?.status === "MANUAL_ACTION_REQUIRED")
              set(f.campaign_id, { state: "fail", text: `Shopee tidak mengizinkan PROViO mengubahnya. Ubah di Seller Center. ${job.failure_reason}` });
            else set(f.campaign_id, { state: "fail", text: job?.failure_reason || "Tidak ada jawaban dari Shopee. Cek halaman Execution History." });
          } catch (e) {
            set(f.campaign_id, { state: "fail", text: errorMessage(e) });
          }
        }
      }
      setPhase("done");
      for (const key of ["growth-profit-sim-v2", "growth-approvals", "growth-recommendations", "growth-executions", "growth-campaigns", "growth-overview"])
        queryClient.invalidateQueries({ queryKey: [key] });
    } catch (e) {
      setProblem(errorMessage(e));
      setPhase("ask");
    }
  }

  const lift = rows.reduce((sum, al) => sum + al.action.profit_lift, 0);
  const good = Object.values(outcome).filter((o) => o.state === "ok" || o.state === "filed").length;
  const muted = isDark ? "text-slate-400" : "text-slate-500";
  const quiet = cn(
    "rounded-xl border px-3.5 py-2 text-[13px] font-semibold",
    isDark ? "border-slate-700 text-slate-200 hover:bg-slate-800" : "border-slate-200 text-slate-700 hover:bg-slate-50",
  );
  const title =
    phase === "done"
      ? `${good} dari ${rows.length} ${sent ? "perubahan berhasil" : "permintaan terkirim"}`
      : phase === "busy"
        ? "Sedang diproses"
        : `Jalankan ${rows.length} perubahan?`;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4" role="alertdialog" aria-modal="true" aria-label={title}>
      <div className="fixed inset-0 bg-black/30" onClick={() => phase !== "busy" && onClose(phase === "done")} />
      <div
        className={cn(
          "relative z-10 flex max-h-[85vh] w-full max-w-xl flex-col rounded-2xl border shadow-xl",
          isDark ? "border-slate-700 bg-slate-900 text-white" : "border-slate-200 bg-white text-slate-900",
        )}
      >
        <div className="px-5 pb-3 pt-5">
          <h2 className="text-[16px] font-semibold">{title}</h2>
          <p className={cn("mt-1 text-[13px]", muted)}>
            {phase === "done"
              ? good === 0
                ? "Tidak ada yang berubah. Alasannya ada di bawah."
                : sent
                ? "Pantau hasilnya selama 3 hari sebelum mengubah kampanye yang sama lagi."
                : "Perubahan baru berjalan setelah disetujui di Approval Center."
              : `Perkiraan laba ${lift >= 0 ? "+" : ""}${formatRupiah(lift)} dalam ${horizonDays} hari. Hasil nyata bisa berbeda.`}
          </p>
          {phase === "ask" && input.simulated_hpp_delta_pct !== 0 && (
            <p className="mt-2 rounded-lg bg-amber-500/10 px-3 py-2 text-[12.5px] text-amber-600">
              Simulasi ini memakai perubahan HPP {input.simulated_hpp_delta_pct}%, bukan HPP yang sebenarnya.
            </p>
          )}
          {problem && <p className="mt-2 rounded-lg bg-rose-500/10 px-3 py-2 text-[12.5px] text-rose-600">{problem}</p>}
        </div>

        <ul className={cn("min-h-0 flex-1 divide-y overflow-y-auto border-y px-5", isDark ? "divide-slate-800 border-slate-800" : "divide-slate-100 border-slate-100")}>
          {rows.map((al) => {
            const o = outcome[al.campaign_id];
            return (
              <li key={al.campaign_id} className="flex items-start gap-3 py-3">
                {o && (
                  <span className="mt-0.5 shrink-0" aria-hidden="true">
                    {o.state === "run" ? (
                      <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" />
                    ) : o.state === "ok" ? (
                      <Check className="h-4 w-4 text-emerald-600" />
                    ) : o.state === "filed" ? (
                      <Clock className="h-4 w-4 text-[#007AFF]" />
                    ) : o.state === "fail" ? (
                      <XCircle className="h-4 w-4 text-rose-600" />
                    ) : (
                      <Circle className="h-4 w-4 text-slate-400" />
                    )}
                  </span>
                )}
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[13px] font-semibold" title={al.campaign_name}>{al.campaign_name}</p>
                  <p className={cn("text-[12.5px] tabular-nums", muted)}>
                    {LABEL[al.action.kind]}: {change(al)}
                  </p>
                  {o ? (
                    <p className={cn("mt-0.5 text-[12px]", o.state === "fail" ? "text-rose-600" : muted)}>{o.text}</p>
                  ) : (
                    al.action.check && <p className="mt-0.5 text-[12px] text-amber-600">{al.action.check}</p>
                  )}
                </div>
                <span className={cn("shrink-0 text-[12.5px] font-semibold tabular-nums", al.action.profit_lift >= 0 ? "text-emerald-600" : "text-rose-600")}>
                  {al.action.profit_lift >= 0 ? "+" : ""}
                  {formatRupiah(al.action.profit_lift)}
                </span>
              </li>
            );
          })}
        </ul>

        <div className="flex flex-wrap items-center justify-end gap-2 px-5 py-4">
          {phase === "done" ? (
            <>
              <Link href={sent ? "/growth/executions" : "/growth/approvals"} className={quiet}>
                {sent ? "Lihat Execution History" : "Buka Approval Center"}
              </Link>
              <button type="button" onClick={() => onClose(true)} className="rounded-xl bg-[#007AFF] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#0066D6]">
                Selesai
              </button>
            </>
          ) : phase === "busy" ? (
            <p className={cn("mr-auto text-[12.5px]", muted)}>Jangan tutup halaman ini. Yang belum terkirim akan tetap menunggu di Approval Center.</p>
          ) : (
            <>
              <button type="button" onClick={() => onClose(false)} className={cn(quiet, "mr-auto")}>
                Batal
              </button>
              <button
                type="button"
                onClick={() => go(false)}
                className={canApprove ? quiet : "rounded-xl bg-[#007AFF] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#0066D6]"}
              >
                Kirim ke Approval Center
              </button>
              {canApprove && (
                <button type="button" onClick={() => go(true)} className="rounded-xl bg-[#007AFF] px-4 py-2 text-[13px] font-semibold text-white hover:bg-[#0066D6]">
                  Setujui & jalankan di Shopee
                </button>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

/** A number that takes effect on Enter or on leaving the field, not on every key. */
export function NumberField({
  value,
  onCommit,
  min,
  max,
  step,
  isDark,
}: {
  value: number;
  onCommit: (v: number) => void;
  min: number;
  max: number;
  step: number;
  isDark: boolean;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const commit = () => {
    if (draft === null) return;
    const n = Number(draft);
    if (draft.trim() !== "" && Number.isFinite(n) && n !== value) onCommit(Math.min(max, Math.max(min, n)));
    setDraft(null);
  };
  return (
    <input
      type="number"
      step={step}
      min={min}
      max={max}
      value={draft ?? value}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === "Enter" && commit()}
      className={cn(
        "mt-1 w-full rounded-xl border px-3 py-2 text-[13px] font-semibold tabular-nums outline-none focus:border-[#007AFF]",
        isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
      )}
    />
  );
}
