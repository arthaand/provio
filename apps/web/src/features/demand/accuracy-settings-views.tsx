"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Loader2, Save } from "lucide-react";
import { useEffect, useState } from "react";
import { DemandShell, PaginationFooter, useDemandEngine } from "@/features/demand/demand-shell";
import type { DemandSettings } from "@/features/demand/types";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

// ============================================================================
// Section 12: Forecast Accuracy (MAE, RMSE, WAPE, Bias, Over/Underforecast)
// ============================================================================
function AccuracyBody() {
  const { report, isDark, openSKUDrawer } = useDemandEngine();
  const [page, setPage] = useState(1);
  const pageSize = 20;

  if (!report) return null;
  const ov = report.accuracy_overall;
  const evalSKUs = (report.skus ?? []).filter((s) => s.actual_eval_units > 0 || s.forecast_eval_units > 0);

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        {[
          { label: "Forecast Accuracy", val: `${ov.forecast_accuracy_pct.toFixed(1)}%`, tone: "text-emerald-600" },
          { label: "WAPE (Weighted Error)", val: `${ov.wape.toFixed(1)}%`, tone: "text-[#007AFF]" },
          { label: "MAE (Mean Abs Error)", val: `${ov.mae.toFixed(2)} unit`, tone: "text-slate-800 dark:text-white" },
          { label: "RMSE", val: `${ov.rmse.toFixed(2)} unit`, tone: "text-slate-800 dark:text-white" },
          {
            label: "Forecast Bias",
            val: `${ov.forecast_bias_pct >= 0 ? "+" : ""}${ov.forecast_bias_pct.toFixed(1)}% (${ov.bias_direction})`,
            tone: ov.bias_direction === "BALANCED" ? "text-emerald-600" : "text-amber-600",
          },
        ].map((k) => (
          <div
            key={k.label}
            className={cn(
              "rounded-2xl border p-3.5",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <p className="text-[11px] text-slate-400">{k.label}</p>
            <p className={cn("mt-1 text-lg font-bold tabular-nums", k.tone)}>{k.val}</p>
          </div>
        ))}
      </div>

      {/* Accuracy by Horizon, Store & Marketplace */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        {[
          { title: "Accuracy by Forecast Period", rows: report.accuracy_by_horizon },
          { title: "Accuracy by Store", rows: report.accuracy_by_store },
          { title: "Accuracy by Marketplace", rows: report.accuracy_by_marketplace },
        ].map((grp) => (
          <div
            key={grp.title}
            className={cn(
              "rounded-2xl border p-4",
              isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
            )}
          >
            <h3 className="text-sm font-bold">{grp.title}</h3>
            <div className="mt-2.5 divide-y text-xs" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {(grp.rows ?? []).map((r) => (
                <div key={r.key} className="flex items-center justify-between py-2">
                  <div>
                    <p className="font-semibold">{r.label}</p>
                    <p className="text-[11px] text-slate-400">
                      MAE {r.mae} · RMSE {r.rmse} · Bias {r.forecast_bias_pct >= 0 ? "+" : ""}
                      {r.forecast_bias_pct}%
                    </p>
                  </div>
                  <span className="rounded-lg bg-emerald-500/15 px-2 py-0.5 font-bold text-emerald-600 tabular-nums">
                    {r.forecast_accuracy_pct.toFixed(1)}%
                  </span>
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>

      {/* Per-SKU Accuracy & Bias Detection Table */}
      <div
        className={cn(
          "overflow-hidden rounded-2xl border",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div className="border-b px-4 py-3" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <h3 className="text-sm font-bold">Evaluasi Forecasted Demand vs Actual Demand per SKU</h3>
          <p className="text-xs text-slate-500">
            Mendeteksi otomatis kecenderungan <strong>OVERFORECAST</strong> (prediksi terlalu tinggi) maupun <strong>UNDERFORECAST</strong> (prediksi terlalu rendah).
          </p>
        </div>
        <div className="stack-table overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead
              className={cn(
                "border-b text-[11px] uppercase",
                isDark ? "border-slate-800 bg-slate-950/60 text-slate-400" : "border-slate-200 bg-slate-50 text-slate-500",
              )}
            >
              <tr>
                <th className="px-3.5 py-2.5">SKU & Produk</th>
                <th className="px-3 py-2.5">Method</th>
                <th className="px-3 py-2.5 text-right">Actual Holdout</th>
                <th className="px-3 py-2.5 text-right">Forecast Holdout</th>
                <th className="px-3 py-2.5 text-right">MAE / RMSE</th>
                <th className="px-3 py-2.5 text-right">WAPE</th>
                <th className="px-3 py-2.5 text-right">Accuracy</th>
                <th className="px-3.5 py-2.5">Bias Detection</th>
              </tr>
            </thead>
            <tbody className="divide-y" style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
              {evalSKUs.slice((page - 1) * pageSize, page * pageSize).map((s) => (
                <tr
                  key={s.variant_id}
                  onClick={() => openSKUDrawer(s)}
                  className={cn("cursor-pointer", isDark ? "hover:bg-slate-800/40" : "hover:bg-blue-50/40")}
                >
                  <td className="max-w-[240px] px-3.5 py-2.5">
                    <p className="font-mono font-bold text-[#007AFF]">{s.sku}</p>
                    <p className="truncate text-[11px] text-slate-500">{s.product_name}</p>
                  </td>
                  <td className="px-3 py-2.5 font-mono text-[11px]">{s.forecast_method}</td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">{s.actual_eval_units}</td>
                  <td className="px-3 py-2.5 text-right font-semibold tabular-nums">{s.forecast_eval_units}</td>
                  <td className="px-3 py-2.5 text-right tabular-nums">
                    {s.mae} / {s.rmse}
                  </td>
                  <td className="px-3 py-2.5 text-right tabular-nums">{s.wape.toFixed(1)}%</td>
                  <td className="px-3 py-2.5 text-right font-bold text-emerald-600 tabular-nums">
                    {s.forecast_accuracy_pct.toFixed(1)}%
                  </td>
                  <td className="px-3.5 py-2.5">
                    <span
                      className={cn(
                        "rounded-full px-2 py-0.5 text-[10.5px] font-bold",
                        s.bias_direction === "BALANCED"
                          ? "bg-emerald-500/15 text-emerald-600"
                          : s.bias_direction === "OVERFORECAST"
                            ? "bg-amber-500/15 text-amber-600"
                            : "bg-rose-500/15 text-rose-600",
                      )}
                    >
                      {s.bias_direction} ({s.forecast_bias_pct >= 0 ? "+" : ""}
                      {s.forecast_bias_pct.toFixed(1)}%)
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <PaginationFooter
          page={page}
          totalItems={evalSKUs.length}
          pageSize={pageSize}
          onPageChange={setPage}
          isDark={isDark}
        />
      </div>
    </div>
  );
}

// ============================================================================
// Demand Settings
// ============================================================================
function SettingsBody() {
  const { report, isDark } = useDemandEngine();
  const queryClient = useQueryClient();
  const [form, setForm] = useState<DemandSettings | null>(null);
  const [savedMsg, setSavedMsg] = useState<string | null>(null);

  useEffect(() => {
    if (report?.settings) {
      setForm(report.settings);
    }
  }, [report?.settings]);

  const saveMut = useMutation({
    mutationFn: (payload: DemandSettings) =>
      api<DemandSettings>("/demand/settings", {
        method: "PUT",
        body: payload,
      }),
    onSuccess: (res) => {
      setForm(res);
      setSavedMsg("Pengaturan Demand Engine berhasil disimpan dan seluruh kalkulasi telah diperbarui.");
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
    onError: (err) => setSavedMsg(errorMessage(err)),
  });

  if (!form) return null;

  return (
    <div className="max-w-4xl space-y-4">
      {savedMsg && (
        <div className="flex items-center gap-2 rounded-xl border border-emerald-300 bg-emerald-50 p-3 text-xs font-semibold text-emerald-900">
          <CheckCircle2 className="h-4 w-4 text-emerald-600" />
          <span>{savedMsg}</span>
        </div>
      )}

      <div
        className={cn(
          "space-y-5 rounded-2xl border p-5",
          isDark ? "border-slate-800 bg-slate-900/80" : "border-slate-200 bg-white shadow-2xs",
        )}
      >
        <div>
          <h3 className="text-sm font-bold text-[#007AFF]">1. Ambang Batas Stock Coverage & Stockout Prediction (Hari)</h3>
          <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4 text-xs">
            {[
              { key: "critical_coverage_days", label: "Critical Coverage (<= Hari)" },
              { key: "low_coverage_days", label: "Low Coverage (<= Hari)" },
              { key: "healthy_coverage_days", label: "Healthy Min (Hari)" },
              { key: "excess_coverage_days", label: "Excess Stock (> Hari)" },
            ].map((f) => (
              <div key={f.key}>
                <label className="mb-1 block font-medium text-slate-500">{f.label}</label>
                <input
                  type="number"
                  value={form[f.key as keyof DemandSettings] as number}
                  onChange={(e) => setForm({ ...form, [f.key]: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
                />
              </div>
            ))}
          </div>
        </div>

        <div>
          <h3 className="text-sm font-bold text-[#007AFF]">2. Default Forecasting, Attribution & Safety Stock Policy</h3>
          <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3 text-xs">
            <div>
              <label className="mb-1 block font-medium text-slate-500">Default Forecast Method</label>
              <select
                value={form.default_forecast_method}
                onChange={(e) => setForm({ ...form, default_forecast_method: e.target.value })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              >
                <option value="AUTO_BEST_FIT">AUTO_BEST_FIT (Lowest Holdout Error)</option>
                <option value="WEIGHTED_MOVING_AVERAGE">WEIGHTED_MOVING_AVERAGE</option>
                <option value="EXPONENTIAL_SMOOTHING">EXPONENTIAL_SMOOTHING</option>
                <option value="SEASONAL_DOW">SEASONAL_DOW</option>
                <option value="MOVING_AVERAGE">MOVING_AVERAGE</option>
                <option value="TREND_REGRESSION">TREND_REGRESSION</option>
              </select>
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-500">Default Safety Stock Method</label>
              <select
                value={form.default_safety_method}
                onChange={(e) => setForm({ ...form, default_safety_method: e.target.value })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              >
                <option value="STATISTICAL">STATISTICAL</option>
                <option value="DEMAND_VARIABILITY">DEMAND_VARIABILITY</option>
                <option value="DAYS_OF_SUPPLY">DAYS_OF_SUPPLY</option>
                <option value="FIXED">FIXED</option>
              </select>
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-500">Target Service Level (%)</label>
              <input
                type="number"
                step={0.5}
                min={80}
                max={99.9}
                value={form.default_service_level_pct}
                onChange={(e) => setForm({ ...form, default_service_level_pct: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-500">Default Supplier Lead Time (Hari)</label>
              <input
                type="number"
                min={1}
                value={form.default_lead_time_days}
                onChange={(e) => setForm({ ...form, default_lead_time_days: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-500">Paid Ads Attribution Window (Hari)</label>
              <input
                type="number"
                min={1}
                max={30}
                value={form.attribution_window_days}
                onChange={(e) => setForm({ ...form, attribution_window_days: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              />
            </div>

            <div>
              <label className="mb-1 block font-medium text-slate-500">Peringatan Data Stale (Jam)</label>
              <input
                type="number"
                min={1}
                value={form.stale_data_warning_hours}
                onChange={(e) => setForm({ ...form, stale_data_warning_hours: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-300/80 bg-transparent px-3 py-2 font-semibold"
              />
            </div>
          </div>

          <label className="mt-4 flex items-center gap-2 text-xs font-medium">
            <input
              type="checkbox"
              checked={form.exclude_stockout_days}
              onChange={(e) => setForm({ ...form, exclude_stockout_days: e.target.checked })}
            />
            Jangan anggap periode stockout (Available Stock = 0) sebagai permintaan nol saat menghitung velocity & forecast
          </label>
        </div>

        <div className="border-t pt-4" style={{ borderColor: isDark ? "#1E293B" : "#E2E8F0" }}>
          <button
            type="button"
            disabled={saveMut.isPending}
            onClick={() => saveMut.mutate(form)}
            className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-xs font-semibold text-white hover:bg-[#0066D6]"
          >
            {saveMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
            Simpan Pengaturan Demand Engine
          </button>
        </div>
      </div>
    </div>
  );
}

export function ForecastAccuracyView() {
  return (
    <DemandShell
      title="Forecast Accuracy"
      breadcrumb="Forecast Accuracy"
      description="Pengukuran akurasi prediksi (MAE, RMSE, WAPE, Forecast Bias) dan deteksi Overforecast vs Underforecast."
    >
      <AccuracyBody />
    </DemandShell>
  );
}

export function DemandSettingsView() {
  return (
    <DemandShell
      title="Demand Settings"
      breadcrumb="Demand Settings"
      description="Konfigurasi batas Stock Coverage, klasifikasi risiko Stockout, metode Forecasting, Service Level Safety Stock, dan tata kelola data."
    >
      <SettingsBody />
    </DemandShell>
  );
}
