"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Loader2, Plus, Save, Trash2 } from "lucide-react";
import { useState } from "react";
import { GrowthShell, useGrowthUI } from "@/features/growth/growth-shell";
import { type AutomationRule, type CampaignRow, formatRupiah } from "@/features/growth/types";
import { api, errorMessage } from "@/lib/api/client";
import type { Page, Product } from "@/lib/api/types";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

const EMPTY_FORM = {
  id: "",
  scope_type: "SELLER",
  scope_id: "",
  rule_name: "Sustainable Profit Rule",
  min_roas: 2.5,
  target_roas: 4.2,
  min_profit_margin_pct: 12,
  max_ad_spend: 15000000,
  max_budget_increase_pct: 20,
  max_budget_decrease_pct: 35,
  min_available_stock: 15,
  max_stock_coverage_days: 90,
  max_daily_budget: 1000000,
  min_data_confidence_pct: 70,
  recommendation_expiration_hours: 24,
  approval_mode: "MANUAL_APPROVAL",
  is_active: true,
};

function RulesBody() {
  const { isDark, storeQueryParam } = useGrowthUI();
  const { visibleStores } = useSellerStores();
  const queryClient = useQueryClient();
  const [form, setForm] = useState(EMPTY_FORM);
  const [editing, setEditing] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const [isErrorMsg, setIsErrorMsg] = useState(false);

  const { data, isLoading, error } = useQuery({
    queryKey: ["growth-rules", storeQueryParam],
    queryFn: () =>
      api<{ rules: AutomationRule[] }>("/growth/rules", {
        query: storeQueryParam ? { store_id: storeQueryParam } : undefined,
      }),
  });

  const visibleRules = (data?.rules ?? []).filter((r) => {
    if (!storeQueryParam) return true;
    if (r.scope_type === "SELLER") return true;
    if (r.scope_type === "STORE") return r.scope_id === storeQueryParam;
    return true;
  });

  const campaignsQuery = useQuery({
    queryKey: ["growth-campaigns-picker", storeQueryParam],
    enabled: editing && form.scope_type === "CAMPAIGN",
    queryFn: () =>
      api<{ campaigns: CampaignRow[] }>("/growth/campaigns", {
        query: { days: 30, ...(storeQueryParam ? { store_id: storeQueryParam } : {}) },
      }),
  });

  const productsQuery = useQuery({
    queryKey: ["growth-products-picker", storeQueryParam],
    enabled: editing && form.scope_type === "PRODUCT",
    queryFn: () =>
      api<Page<Product>>("/products", {
        query: { limit: 300, ...(storeQueryParam ? { store_id: storeQueryParam } : {}) },
      }),
  });

  const saveMut = useMutation({
    mutationFn: () =>
      form.id
        ? api(`/growth/rules/${form.id}`, { method: "PUT", body: form })
        : api("/growth/rules", { method: "POST", body: form }),
    onSuccess: () => {
      setIsErrorMsg(false);
      setMsg("Automation Rule berhasil disimpan.");
      setEditing(false);
      queryClient.invalidateQueries({ queryKey: ["growth-rules"] });
    },
    onError: (err) => {
      setIsErrorMsg(true);
      setMsg(errorMessage(err));
    },
  });

  const delMut = useMutation({
    mutationFn: (id: string) =>
      api(`/growth/rules/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["growth-rules"] });
    },
  });

  const card = cn(
    "rounded-2xl border p-4",
    isDark ? "border-slate-800 bg-slate-900/75" : "border-slate-200 bg-white shadow-2xs",
  );
  const inputCls = cn(
    "mt-1 w-full rounded-xl border px-3 py-2 text-[12.5px] font-medium outline-none focus:border-[#007AFF]",
    isDark ? "border-slate-700 bg-slate-950 text-white" : "border-slate-200 bg-slate-50 text-slate-900",
  );

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-[12.5px] text-slate-500">
          Hierarki evaluasi rule: <strong>CAMPAIGN → PRODUCT → STORE → SELLER</strong>. Default mode eksekusi adalah <strong>MANUAL APPROVAL</strong>.
        </p>
        <button
          type="button"
          onClick={() => {
            setForm(
              storeQueryParam
                ? { ...EMPTY_FORM, scope_type: "STORE", scope_id: storeQueryParam }
                : EMPTY_FORM,
            );
            setEditing(true);
            setMsg(null);
          }}
          className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0066D6]"
        >
          <Plus className="h-3.5 w-3.5" /> Buat Rule Baru
        </button>
      </div>

      {msg && (
        <div
          className={cn(
            "rounded-xl border px-3.5 py-2 text-xs font-medium",
            isErrorMsg
              ? "border-rose-300 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50 text-emerald-800",
          )}
        >
          {msg}
        </div>
      )}
      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errorMessage(error)}
        </div>
      )}

      {editing && (
        <div className={card}>
          <h3 className="mb-3 text-[14px] font-bold">
            {form.id ? "Edit Automation Rule" : "Tambah Automation Rule Baru"}
          </h3>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <label className="text-[11px] font-semibold text-slate-500">Nama Rule</label>
              <input
                value={form.rule_name}
                onChange={(e) => setForm({ ...form, rule_name: e.target.value })}
                className={inputCls}
              />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Scope Level</label>
              <select
                value={form.scope_type}
                onChange={(e) => setForm({ ...form, scope_type: e.target.value, scope_id: "" })}
                className={inputCls}
              >
                <option value="SELLER">SELLER (Default Global)</option>
                <option value="STORE">STORE (Per Toko)</option>
                <option value="CAMPAIGN">CAMPAIGN (Per Kampanye Iklan)</option>
                <option value="PRODUCT">PRODUCT (Per Produk Katalog)</option>
              </select>
            </div>

            {form.scope_type === "STORE" && (
              <div>
                <label className="text-[11px] font-semibold text-slate-500">Pilih Store</label>
                <select
                  value={form.scope_id}
                  onChange={(e) => setForm({ ...form, scope_id: e.target.value })}
                  className={inputCls}
                >
                  <option value="">-- Pilih Store --</option>
                  {visibleStores.map((st) => {
                    const val = /^[0-9a-f-]{36}$/i.test(st.id) ? st.id : st.storeCode;
                    return (
                      <option key={st.id} value={val}>
                        {st.storeName} ({st.storeCode})
                      </option>
                    );
                  })}
                </select>
              </div>
            )}

            {form.scope_type === "CAMPAIGN" && (
              <div>
                <label className="text-[11px] font-semibold text-slate-500">Pilih Kampanye Shopee Ads</label>
                <select
                  value={form.scope_id}
                  onChange={(e) => setForm({ ...form, scope_id: e.target.value })}
                  className={inputCls}
                >
                  <option value="">-- Pilih Kampanye --</option>
                  {(campaignsQuery.data?.campaigns ?? []).slice(0, 200).map((c) => (
                    <option key={c.id} value={c.id}>
                      #{c.external_campaign_id} · {c.campaign_name.slice(0, 48)}
                    </option>
                  ))}
                </select>
              </div>
            )}

            {form.scope_type === "PRODUCT" && (
              <div>
                <label className="text-[11px] font-semibold text-slate-500">Pilih Produk</label>
                <select
                  value={form.scope_id}
                  onChange={(e) => setForm({ ...form, scope_id: e.target.value })}
                  className={inputCls}
                >
                  <option value="">-- Pilih Produk --</option>
                  {(productsQuery.data?.items ?? []).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.variants?.[0]?.sku ? `${p.variants[0].sku} · ` : ""}{p.name.slice(0, 48)}
                    </option>
                  ))}
                </select>
              </div>
            )}

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Approval Mode</label>
              <select
                value={form.approval_mode}
                onChange={(e) => setForm({ ...form, approval_mode: e.target.value })}
                className={inputCls}
              >
                <option value="MANUAL_APPROVAL">MANUAL_APPROVAL (Default)</option>
                <option value="GUARDED_AUTO">GUARDED_AUTO</option>
              </select>
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Minimum ROAS (x)</label>
              <input type="number" step="0.1" value={form.min_roas} onChange={(e) => setForm({ ...form, min_roas: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Target ROAS (x)</label>
              <input type="number" step="0.1" value={form.target_roas} onChange={(e) => setForm({ ...form, target_roas: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Min Profit Margin (%)</label>
              <input type="number" step="1" value={form.min_profit_margin_pct} onChange={(e) => setForm({ ...form, min_profit_margin_pct: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Ad Spend Bulanan (IDR)</label>
              <input type="number" step="500000" value={form.max_ad_spend} onChange={(e) => setForm({ ...form, max_ad_spend: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Budget Increase (%)</label>
              <input type="number" step="1" value={form.max_budget_increase_pct} onChange={(e) => setForm({ ...form, max_budget_increase_pct: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Budget Decrease (%)</label>
              <input type="number" step="1" value={form.max_budget_decrease_pct} onChange={(e) => setForm({ ...form, max_budget_decrease_pct: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Min Available Stock (pcs)</label>
              <input type="number" step="1" value={form.min_available_stock} onChange={(e) => setForm({ ...form, min_available_stock: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Stock Coverage (hari)</label>
              <input type="number" step="5" value={form.max_stock_coverage_days} onChange={(e) => setForm({ ...form, max_stock_coverage_days: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Max Daily Budget / Kampanye (IDR)</label>
              <input type="number" step="25000" value={form.max_daily_budget} onChange={(e) => setForm({ ...form, max_daily_budget: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Min Data Confidence (%)</label>
              <input type="number" step="5" value={form.min_data_confidence_pct} onChange={(e) => setForm({ ...form, min_data_confidence_pct: Number(e.target.value) })} className={inputCls} />
            </div>

            <div>
              <label className="text-[11px] font-semibold text-slate-500">Recommendation Expiration (jam)</label>
              <input type="number" step="1" value={form.recommendation_expiration_hours} onChange={(e) => setForm({ ...form, recommendation_expiration_hours: Number(e.target.value) })} className={inputCls} />
            </div>
          </div>

          <div className="mt-4 flex items-center gap-2">
            <button
              type="button"
              disabled={saveMut.isPending}
              onClick={() => saveMut.mutate()}
              className="inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-[12.5px] font-semibold text-white hover:bg-[#0066D6]"
            >
              {saveMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
              Simpan Rule
            </button>
            <button
              type="button"
              onClick={() => setEditing(false)}
              className="rounded-xl border border-slate-300 px-3.5 py-2 text-[12.5px] font-medium text-slate-600"
            >
              Batal
            </button>
          </div>
        </div>
      )}

      {isLoading ? (
        <div className="flex h-44 items-center justify-center gap-2 text-sm text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-[#007AFF]" /> Memuat daftar rule...
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3.5">
          {visibleRules.map((r) => (
            <div key={r.id} className={card}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="rounded-md bg-blue-500/15 px-2 py-0.5 text-[11px] font-bold text-[#007AFF]">
                      {r.scope_type} · {r.scope_label}
                    </span>
                    <span className="rounded-md bg-emerald-500/15 px-2 py-0.5 text-[11px] font-semibold text-emerald-600">
                      {r.approval_mode}
                    </span>
                  </div>
                  <h3 className={cn("mt-1.5 text-[15px] font-bold", isDark ? "text-white" : "text-slate-900")}>
                    {r.rule_name}
                  </h3>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => {
                      setForm({
                        id: r.id,
                        scope_type: r.scope_type,
                        scope_id: r.scope_id || "",
                        rule_name: r.rule_name,
                        min_roas: r.min_roas,
                        target_roas: r.target_roas,
                        min_profit_margin_pct: r.min_profit_margin_pct,
                        max_ad_spend: r.max_ad_spend,
                        max_budget_increase_pct: r.max_budget_increase_pct,
                        max_budget_decrease_pct: r.max_budget_decrease_pct,
                        min_available_stock: r.min_available_stock,
                        max_stock_coverage_days: r.max_stock_coverage_days,
                        max_daily_budget: r.max_daily_budget,
                        min_data_confidence_pct: r.min_data_confidence_pct,
                        recommendation_expiration_hours: r.recommendation_expiration_hours,
                        approval_mode: r.approval_mode,
                        is_active: r.is_active,
                      });
                      setEditing(true);
                    }}
                    className="rounded-lg border border-slate-300 px-3 py-1 text-[12px] font-semibold hover:bg-slate-500/10"
                  >
                    Edit
                  </button>
                  {r.scope_type !== "SELLER" && (
                    <button
                      type="button"
                      onClick={() => delMut.mutate(r.id)}
                      className="rounded-lg border border-rose-200 p-1.5 text-rose-600 hover:bg-rose-50"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>

              <div className="mt-3 grid grid-cols-2 gap-2.5 border-t pt-3 text-[12px] sm:grid-cols-4 lg:grid-cols-6"
                   style={{ borderColor: isDark ? "#1E293B" : "#F1F5F9" }}>
                <div>
                  <span className="text-slate-400">Min / Target ROAS</span>
                  <p className="font-semibold">{r.min_roas}x / {r.target_roas}x</p>
                </div>
                <div>
                  <span className="text-slate-400">Min Profit Margin</span>
                  <p className="font-semibold">{r.min_profit_margin_pct}%</p>
                </div>
                <div>
                  <span className="text-slate-400">Budget Step (+ / -)</span>
                  <p className="font-semibold">+{r.max_budget_increase_pct}% / -{r.max_budget_decrease_pct}%</p>
                </div>
                <div>
                  <span className="text-slate-400">Min Available Stock</span>
                  <p className="font-semibold">{r.min_available_stock} pcs (Max {r.max_stock_coverage_days}h)</p>
                </div>
                <div>
                  <span className="text-slate-400">Max Daily Budget</span>
                  <p className="font-semibold">{formatRupiah(r.max_daily_budget)}</p>
                </div>
                <div>
                  <span className="text-slate-400">Confidence & Expiry</span>
                  <p className="font-semibold">{r.min_data_confidence_pct}% · {r.recommendation_expiration_hours} jam</p>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function GrowthRulesView() {
  return (
    <GrowthShell
      title="Automation Rules & Thresholds"
      subtitle="Aturan profitabilitas, batas ROAS, batas kenaikan budget, dan ketersediaan stok minimum yang dapat disesuaikan per Seller atau Store."
    >
      <RulesBody />
    </GrowthShell>
  );
}
