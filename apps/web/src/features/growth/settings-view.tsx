"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Lock, Loader2, Save, ScrollText, ShieldCheck } from "lucide-react";
import { useEffect, useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import {
  type AdapterHealth,
  type AdsAccountStatus,
  type AuditLogItem,
  type AutomationPolicy,
  formatRupiah,
} from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

type SettingsPayload = {
  accounts: AdsAccountStatus[];
  adapters: AdapterHealth[];
  policy: AutomationPolicy;
  audit_logs: AuditLogItem[];
};

function SettingsBody() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const queryClient = useQueryClient();
  const [policy, setPolicy] = useState<AutomationPolicy | null>(null);
  const [savedBanner, setSavedBanner] = useState<string | null>(null);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-settings", storeQueryParam],
    queryFn: () => {
      const qs = storeQueryParam ? `?store_id=${encodeURIComponent(storeQueryParam)}` : "";
      return api<SettingsPayload>(`/growth/settings${qs}`);
    },
  });

  useEffect(() => {
    if (data?.policy) setPolicy(data.policy);
  }, [data?.policy]);

  const saveMut = useMutation({
    mutationFn: () =>
      api<AutomationPolicy>("/growth/policy", {
        method: "PUT",
        body: policy,
      }),
    onSuccess: (res) => {
      setPolicy(res);
      setSavedBanner("Kebijakan keamanan & guardrail PROViO Growth berhasil disimpan.");
      queryClient.invalidateQueries({ queryKey: ["growth-settings"] });
    },
  });

  const card = cn(
    "rounded-2xl border p-4",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white shadow-2xs",
  );

  if (isLoading || !data) {
    return (
      <div className="flex h-48 items-center justify-center gap-2 text-sm text-slate-400">
        <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat konfigurasi integrasi & audit trail...
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}
      {savedBanner && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2 text-xs text-emerald-800">
          {savedBanner}
        </div>
      )}

      {/* Shopee Ads Accounts */}
      <div className={card}>
        <h2 className="mb-3 text-[14px] font-bold">Akun Shopee Ads Terhubung</h2>
        {data.accounts.length === 0 ? (
          <p className="text-xs text-slate-500">Belum ada akun Shopee yang terhubung pada filter Store ini.</p>
        ) : (
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
            {data.accounts.map((acc) => (
              <div
                key={acc.id}
                className={cn(
                  "rounded-xl border p-3.5 text-[12.5px]",
                  isDark ? "border-slate-800 bg-slate-950/60" : "border-slate-200/80 bg-slate-50/70",
                )}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-bold">{acc.shop_name}</span>
                  <span
                    className={cn(
                      "rounded-full px-2 py-0.5 text-[10.5px] font-semibold",
                      acc.api_read_ready ? "bg-emerald-500/15 text-emerald-600" : "bg-amber-500/15 text-amber-600",
                    )}
                  >
                    {acc.connection_status}
                  </span>
                </div>
                <p className="mt-1 text-[11.5px] text-slate-500">
                  Store: {acc.store_name} · Shop ID: {acc.external_shop_id}
                </p>
                <div className="mt-2 flex items-center justify-between text-[12px]">
                  <span className="text-slate-500">
                    Saldo Iklan:{" "}
                    <strong>
                      {acc.ads_credit_balance !== undefined && acc.ads_credit_balance !== null
                        ? formatRupiah(acc.ads_credit_balance)
                        : "—"}
                    </strong>
                  </span>
                  <span className="font-semibold text-[#007AFF]">{formatNumber(acc.campaign_count)} kampanye</span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Governance & Safety Policy Editor */}
      {policy && (
        <div className={card}>
          <div className="mb-3 flex items-center gap-2">
            <ShieldCheck className="h-4 w-4 text-[#007AFF]" />
            <h2 className="text-[14px] font-bold">Governance & Safety Guardrails</h2>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="flex items-center gap-2.5 text-[12.5px]">
              <input
                type="checkbox"
                checked={policy.require_human_approval}
                onChange={(e) => setPolicy({ ...policy, require_human_approval: e.target.checked })}
                className="h-4 w-4 accent-[#007AFF]"
              />
              <span>Wajib Human Approval sebelum setiap perubahan iklan</span>
            </label>

            <label className="flex items-center gap-2.5 text-[12.5px]">
              <input
                type="checkbox"
                checked={policy.block_on_zero_available_stock}
                onChange={(e) => setPolicy({ ...policy, block_on_zero_available_stock: e.target.checked })}
                className="h-4 w-4 accent-[#007AFF]"
              />
              <span>Blokir kenaikan budget ketika Available Stock = 0 pcs</span>
            </label>

            <label className="flex items-center gap-2.5 text-[12.5px]">
              <input
                type="checkbox"
                checked={policy.revalidate_before_execution}
                onChange={(e) => setPolicy({ ...policy, revalidate_before_execution: e.target.checked })}
                className="h-4 w-4 accent-[#007AFF]"
              />
              <span>Wajib revalidasi Insight, Procure & Sentrix sebelum eksekusi</span>
            </label>

            <label className="flex items-center gap-2.5 text-[12.5px]">
              <input
                type="checkbox"
                checked={policy.publish_evaluation_to_insight}
                onChange={(e) => setPolicy({ ...policy, publish_evaluation_to_insight: e.target.checked })}
                className="h-4 w-4 accent-[#007AFF]"
              />
              <span>Kembalikan hasil Performance Evaluation ke PROViO Insight</span>
            </label>

            <div className="flex items-center gap-2 text-[12px] text-emerald-600 sm:col-span-2">
              <Lock className="h-3.5 w-3.5" />
              <span>
                Invarian Terkunci: <strong>Incoming Stock selalu dikecualikan dari Available Stock</strong> (mengikuti Single Source of Truth PROViO Inventory).
              </span>
            </div>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-4">
            <div>
              <label className="text-[11px] font-semibold text-slate-500">HPP Spike Alert Threshold (%)</label>
              <input
                type="number"
                value={policy.hpp_spike_alert_threshold_pct}
                onChange={(e) => setPolicy({ ...policy, hpp_spike_alert_threshold_pct: Number(e.target.value) })}
                className={cn(
                  "mt-1 w-full rounded-xl border px-3 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Stock Drop Revalidation (%)</label>
              <input
                type="number"
                value={policy.stock_drop_revalidation_pct}
                onChange={(e) => setPolicy({ ...policy, stock_drop_revalidation_pct: Number(e.target.value) })}
                className={cn(
                  "mt-1 w-full rounded-xl border px-3 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Data Staleness (jam)</label>
              <input
                type="number"
                value={policy.max_data_staleness_hours}
                onChange={(e) => setPolicy({ ...policy, max_data_staleness_hours: Number(e.target.value) })}
                className={cn(
                  "mt-1 w-full rounded-xl border px-3 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Min Margin Pasca-Clearance (%)</label>
              <input
                type="number"
                value={policy.clearance_min_post_promo_margin_pct}
                onChange={(e) => setPolicy({ ...policy, clearance_min_post_promo_margin_pct: Number(e.target.value) })}
                className={cn(
                  "mt-1 w-full rounded-xl border px-3 py-1.5 text-[12.5px]",
                  isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50",
                )}
              />
            </div>
          </div>

          <div className="mt-4">
            <button
              type="button"
              disabled={saveMut.isPending}
              onClick={() => saveMut.mutate()}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0066D6]"
            >
              {saveMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              Simpan Kebijakan Guardrail
            </button>
          </div>
        </div>
      )}

      {/* Immutable Ads Audit Trail */}
      <div className={card}>
        <div className="mb-3 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <ScrollText className="h-4 w-4 text-[#007AFF]" />
            <h2 className="text-[14px] font-bold">Immutable Audit Trail (`growth.ads_audit_logs`)</h2>
          </div>
          <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-emerald-600">
            <CheckCircle2 className="h-3.5 w-3.5" /> Append-Only PostgreSQL Trigger Active
          </span>
        </div>

        <div className="space-y-2 text-[12px]">
          {(data.audit_logs ?? []).map((log) => (
            <div
              key={log.id}
              className={cn(
                "flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2",
                isDark ? "border-slate-800 bg-slate-950/50" : "border-slate-100 bg-slate-50/70",
              )}
            >
              <div>
                <span className="font-mono font-bold text-[#007AFF]">{log.action}</span> ·{" "}
                <span className="text-slate-500">{log.entity_type}</span> · oleh{" "}
                <strong>{log.actor_email}</strong>
              </div>
              <span className="text-[11px] text-slate-400">
                {new Date(log.created_at).toLocaleString("id-ID")}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

export function GrowthSettingsView() {
  return (
    <GrowthShell
      title="PROViO Growth Settings & Governance"
      subtitle="Konfigurasi koneksi Shopee Ads, guardrail keselamatan AI, dan jejak audit append-only."
    >
      <SettingsBody />
    </GrowthShell>
  );
}
