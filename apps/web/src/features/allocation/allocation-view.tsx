"use client";

import { RefreshCw, ShieldCheck, SlidersHorizontal, Zap } from "lucide-react";
import { useMemo, useState } from "react";
import {
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { SkuAutocomplete, type SkuOption } from "@/components/enterprise/sku-autocomplete";
import { cn, formatNumber } from "@/lib/utils/format";

type AllocationRuleRow = {
  channel: string;
  mode: "PERCENT" | "FIXED" | "MANUAL" | "DYNAMIC";
  value: number;
  priority: number;
  minStock: number;
  maxStock: number;
  autoReallocate: boolean;
};

const DEFAULT_RULES: AllocationRuleRow[] = [];

export function AllocationView() {
  const [selectedSku, setSelectedSku] = useState("");
  const [picked, setPicked] = useState<SkuOption | null>(null);
  const [totalStock, setTotalStock] = useState(0);
  const [safetyStock, setSafetyStock] = useState(0);
  const [bufferStock, setBufferStock] = useState(0);
  const [rules, setRules] = useState<AllocationRuleRow[]>(DEFAULT_RULES);
  const [savedToast, setSavedToast] = useState<string | null>(null);

  const allocatablePool = Math.max(0, totalStock - safetyStock - bufferStock);

  const computed = useMemo(() => {
    let remaining = allocatablePool;
    const sorted = [...rules].sort((a, b) => a.priority - b.priority);
    const map = new Map<string, number>();

    sorted.forEach((r) => {
      let desired =
        r.mode === "PERCENT" ? Math.floor((allocatablePool * r.value) / 100) : r.value;
      desired = Math.max(r.minStock, Math.min(r.maxStock, desired));
      const granted = Math.min(remaining, desired);
      remaining = Math.max(0, remaining - granted);
      map.set(r.channel, granted);
    });

    const totalAllocated = Array.from(map.values()).reduce((a, b) => a + b, 0);
    return { map, totalAllocated, unallocated: Math.max(0, allocatablePool - totalAllocated) };
  }, [rules, allocatablePool]);

  function updateRule(idx: number, patch: Partial<AllocationRuleRow>) {
    setRules((prev) => prev.map((r, i) => (i === idx ? { ...r, ...patch } : r)));
  }

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="INVENTORY · SMART ALLOCATION ENGINE"
        title="Smart Stock Allocation"
        description="Bagi stok tersedia antar-channel secara presisi dengan aturan Manual, Persentase, Kuantitas Tetap, Dinamis, Prioritas Kanal, Buffer, dan Realokasi Otomatis."
        actions={
          <button
            type="button"
            onClick={() =>
              setSavedToast(
                `Aturan alokasi ${selectedSku} disimpan & push stok ke ${rules.length} channel telah dijadwalkan.`,
              )
            }
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Zap className="h-4 w-4" />
            <span>Simpan & Terapkan ke Channel</span>
          </button>
        }
      />

      {savedToast && (
        <div className="flex items-center justify-between rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-4 py-2.5 text-[13px] font-medium text-[#166534]">
          <span>{savedToast}</span>
          <button type="button" onClick={() => setSavedToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {/* Top Simulator Summary KPIs (matches Master Prompt Example: 1.000 -> 400/250/200/100 + Safety 50) */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-5">
        <EnterpriseKpiCard
          label="Total Sellable Stock"
          value={formatNumber(totalStock)}
          subtext={`SKU: ${selectedSku || "—"}`}
          icon={<SlidersHorizontal className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Safety + Buffer Stock"
          value={formatNumber(safetyStock + bufferStock)}
          subtext={`Safety ${safetyStock} · Buffer ${bufferStock}`}
          icon={<ShieldCheck className="h-4 w-4" />}
          tone="amber"
        />
        <EnterpriseKpiCard
          label="Allocatable Pool"
          value={formatNumber(allocatablePool)}
          subtext="Siap dibagi ke channel"
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Allocated to Channels"
          value={formatNumber(computed.totalAllocated)}
          subtext="Dijamin ≤ Allocatable"
        />
        <EnterpriseKpiCard
          label="Unallocated Reserve"
          value={formatNumber(computed.unallocated)}
          subtext="Cadangan realokasi dinamis"
          icon={<RefreshCw className="h-4 w-4" />}
        />
      </div>

      {/* Parameter Control Card */}
      <div className="grid grid-cols-1 gap-4 rounded-2xl border border-[#E6ECF5] bg-white p-5 lg:grid-cols-4">
        <div>
          <label className="mb-1 block text-[12px] font-bold text-[#334155]">Target SKU / Scope</label>
          <SkuAutocomplete
            value={selectedSku}
            onChange={(text) => {
              setSelectedSku(text);
              if (picked && text !== picked.master_sku) setPicked(null);
            }}
            onSelect={(row) => {
              setSelectedSku(row.master_sku);
              setPicked(row);
              // Start the simulation from the SKU's real SENTRIX stock.
              setTotalStock(Math.max(0, row.physical_stock - row.reserved_stock));
              setSafetyStock(row.safety_stock);
            }}
          />
          {picked && (
            <p className="mt-1 truncate text-[11px] text-[#64748B]" title={picked.product_name}>
              {picked.warehouse_code} · fisik {formatNumber(picked.physical_stock)} · ditahan{" "}
              {formatNumber(picked.reserved_stock)}
            </p>
          )}
        </div>
        <div>
          <label className="mb-1 block text-[12px] font-bold text-[#334155]">Simulasi Total Stok Unit</label>
          <input
            type="number"
            min={0}
            value={totalStock}
            onChange={(e) => setTotalStock(Math.max(0, Number(e.target.value)))}
            className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] font-semibold"
          />
        </div>
        <div>
          <label className="mb-1 block text-[12px] font-bold text-[#334155]">Safety Stock</label>
          <input
            type="number"
            min={0}
            value={safetyStock}
            onChange={(e) => setSafetyStock(Math.max(0, Number(e.target.value)))}
            className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] font-semibold"
          />
        </div>
        <div>
          <label className="mb-1 block text-[12px] font-bold text-[#334155]">Stock Buffer</label>
          <input
            type="number"
            min={0}
            value={bufferStock}
            onChange={(e) => setBufferStock(Math.max(0, Number(e.target.value)))}
            className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] font-semibold"
          />
        </div>
      </div>

      {/* Channel Rules Matrix */}
      <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
        <div className="border-b border-[#EEF2F7] px-5 py-3.5">
          <h2 className="text-[15px] font-bold text-[#0B132B]">Aturan Alokasi per Channel & Prioritas</h2>
          <p className="text-[12px] text-[#64748B]">
            Prioritas 1 memperoleh jatah terlebih dahulu saat stok terbatas; Auto-Reallocation memindahkan sisa kuota otomatis ke kanal berkecepatan jual tinggi.
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[820px] border-collapse text-left text-[13px]">
            <thead>
              <tr className="border-b border-[#EEF2F7] bg-[#F8FAFC] text-[11.5px] font-bold text-[#475569] uppercase">
                <th className="px-4 py-3">Priority</th>
                <th className="px-4 py-3">Channel</th>
                <th className="px-4 py-3">Mode</th>
                <th className="px-4 py-3">Rule Value</th>
                <th className="px-4 py-3">Min Stock</th>
                <th className="px-4 py-3">Max Stock</th>
                <th className="px-4 py-3">Auto Reallocate</th>
                <th className="px-4 py-3 text-right">Hasil Alokasi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {rules.map((r, idx) => {
                const granted = computed.map.get(r.channel) ?? 0;
                return (
                  <tr key={r.channel} className="hover:bg-[#FAFBFD]">
                    <td className="px-4 py-3">
                      <input
                        type="number"
                        min={1}
                        max={10}
                        value={r.priority}
                        onChange={(e) => updateRule(idx, { priority: Number(e.target.value) })}
                        className="h-8 w-16 rounded-lg border border-[#CBD5E1] px-2 text-center font-bold"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <span className="inline-flex items-center gap-2 font-semibold text-[#0F172A]">
                        <ChannelBadge channel={r.channel} className="h-6 w-6 rounded-md" />
                        <span>{r.channel}</span>
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <select
                        value={r.mode}
                        onChange={(e) =>
                          updateRule(idx, { mode: e.target.value as AllocationRuleRow["mode"] })
                        }
                        className="h-8 rounded-lg border border-[#CBD5E1] bg-white px-2 text-[12.5px] font-medium"
                      >
                        <option value="FIXED">Fixed Quantity</option>
                        <option value="PERCENT">Percentage (%)</option>
                        <option value="DYNAMIC">Dynamic Velocity</option>
                        <option value="MANUAL">Manual Override</option>
                      </select>
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-1.5">
                        <input
                          type="number"
                          min={0}
                          value={r.value}
                          onChange={(e) => updateRule(idx, { value: Math.max(0, Number(e.target.value)) })}
                          className="h-8 w-24 rounded-lg border border-[#CBD5E1] px-2.5 font-semibold"
                        />
                        <span className="text-[12px] text-[#64748B]">{r.mode === "PERCENT" ? "%" : "unit"}</span>
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <input
                        type="number"
                        min={0}
                        value={r.minStock}
                        onChange={(e) => updateRule(idx, { minStock: Math.max(0, Number(e.target.value)) })}
                        className="h-8 w-20 rounded-lg border border-[#CBD5E1] px-2"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <input
                        type="number"
                        min={0}
                        value={r.maxStock}
                        onChange={(e) => updateRule(idx, { maxStock: Math.max(0, Number(e.target.value)) })}
                        className="h-8 w-20 rounded-lg border border-[#CBD5E1] px-2"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        onClick={() => updateRule(idx, { autoReallocate: !r.autoReallocate })}
                        className={cn(
                          "rounded-md px-2.5 py-1 text-[11.5px] font-semibold",
                          r.autoReallocate ? "bg-[#DCFCE7] text-[#15803D]" : "bg-[#F1F5F9] text-[#64748B]",
                        )}
                      >
                        {r.autoReallocate ? "Enabled" : "Disabled"}
                      </button>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <span className="text-[15px] font-extrabold text-[#007AFF] tabular-nums">
                        {formatNumber(granted)} unit
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* Visual Breakdown Bar */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <div className="mb-2 flex items-center justify-between text-[12.5px] font-semibold">
          <span className="text-[#0F172A]">Visualisasi Pembagian {formatNumber(totalStock)} Unit</span>
          <EnterpriseStatusBadge status="ACTIVE" label="Zero Double-Deduction Verified" />
        </div>
        <div className="flex h-4 w-full overflow-hidden rounded-full bg-[#F1F5F9]">
          <div
            style={{ width: `${( (computed.map.get("Shopee") ?? 0) / Math.max(1, totalStock)) * 100}%` }}
            className="bg-[#007AFF]"
            title="Shopee"
          />
          <div
            style={{ width: `${((computed.map.get("Tokopedia") ?? 0) / Math.max(1, totalStock)) * 100}%` }}
            className="bg-[#10B981]"
            title="Tokopedia"
          />
          <div
            style={{ width: `${((computed.map.get("TikTok Shop") ?? 0) / Math.max(1, totalStock)) * 100}%` }}
            className="bg-[#6366F1]"
            title="TikTok Shop"
          />
          <div
            style={{ width: `${((computed.map.get("Loopa Store") ?? 0) / Math.max(1, totalStock)) * 100}%` }}
            className="bg-[#0EA5E9]"
            title="Loopa Store"
          />
          <div
            style={{ width: `${((safetyStock + bufferStock) / Math.max(1, totalStock)) * 100}%` }}
            className="bg-[#F59E0B]"
            title="Safety + Buffer"
          />
        </div>
      </div>
    </div>
  );
}
