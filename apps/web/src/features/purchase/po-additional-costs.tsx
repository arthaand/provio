"use client";

import { Plus, Trash2, Truck } from "lucide-react";
import { useState } from "react";
import { ConfirmDialog } from "@/components/enterprise/enterprise-ui";
import {
  ADDITIONAL_COST_TYPES,
  usePurchaseMutations,
  type AdditionalCost,
  type AdditionalCostInput,
  type AdditionalCostType,
  type PurchaseOrder,
} from "@/features/purchase/api";
import { ErrorBanner, FormSection, inputCls, primaryBtn, secondaryBtn, todayISO } from "@/features/purchase/ui";
import { errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";

const emptyInput = (): AdditionalCostInput => ({
  costType: "IMPORT_SHIPPING",
  description: "",
  vendor: "",
  reference: "",
  costDate: todayISO(),
  amount: 0,
  includeInHpp: true,
});

const dateFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });

/**
 * Additional costs of a purchase order (import / local shipping, customs …),
 * added after the order is created. Costs in HPP are spread over the lines by
 * value: received units get an HPP adjustment, later receipts carry them.
 */
export function POAdditionalCosts({ po, canWrite }: { po: PurchaseOrder; canWrite: boolean }) {
  const { addOrderCost, deleteOrderCost } = usePurchaseMutations();
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState<AdditionalCostInput>(emptyInput);
  const [amountText, setAmountText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [removing, setRemoving] = useState<AdditionalCost | null>(null);

  const costs = po.additionalCosts ?? [];
  const cancelled = po.status === "CANCELLED";
  const received = po.items.some((i) => i.acceptedQty > 0);
  const hppTotal = costs.filter((c) => c.includeInHpp).reduce((s, c) => s + c.amount, 0);

  function set<K extends keyof AdditionalCostInput>(key: K, value: AdditionalCostInput[K]) {
    setInput((prev) => ({ ...prev, [key]: value }));
  }

  async function save() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await addOrderCost(po.id, input);
      setNotice(
        input.includeInHpp && received
          ? "Biaya dicatat. HPP barang yang sudah diterima ikut disesuaikan; barang yang belum diterima memakainya saat GRN."
          : input.includeInHpp
            ? "Biaya dicatat dan akan masuk HPP saat barang diterima (GRN)."
            : "Biaya dicatat (tidak masuk HPP).",
      );
      setInput(emptyInput());
      setAmountText("");
      setOpen(false);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!removing) return;
    setBusy(true);
    setError(null);
    try {
      await deleteOrderCost(po.id, removing.id);
      setNotice("Biaya tambahan dihapus.");
      setRemoving(null);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <FormSection
      title={`Biaya Tambahan (${costs.length})`}
      description="Biaya setelah PO dibuat, misalnya ongkir impor, ongkir lokal ekspedisi, atau bea cukai. Biaya yang masuk HPP dibagi ke produk sesuai porsi nilainya."
      actions={
        canWrite && !cancelled && !open ? (
          <button type="button" className={secondaryBtn} onClick={() => setOpen(true)}>
            <Plus className="h-4 w-4" />
            <span>Tambah Biaya</span>
          </button>
        ) : undefined
      }
    >
      <div className="space-y-3">
        <ErrorBanner message={error} />
        {notice && <p className="rounded-xl bg-[#ECFDF5] px-3 py-2 text-[12.5px] text-[#047857]">{notice}</p>}

        {open && (
          <div className="space-y-3 rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-3.5">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#475569]">Jenis biaya</span>
                <select
                  className={inputCls}
                  value={input.costType}
                  onChange={(e) => set("costType", e.target.value as AdditionalCostType)}
                >
                  {ADDITIONAL_COST_TYPES.map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#475569]">Nominal</span>
                <span className="relative block">
                  <span className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-[12.5px] text-[#64748B]">Rp</span>
                  <input
                    inputMode="numeric"
                    className={cn(inputCls, "pl-9 text-right")}
                    value={amountText}
                    placeholder="0"
                    onChange={(e) => {
                      const n = Number(e.target.value.replace(/\D/g, "")) || 0;
                      setAmountText(n > 0 ? formatNumber(n) : "");
                      set("amount", n);
                    }}
                  />
                </span>
              </label>
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#475569]">Tanggal</span>
                <input type="date" className={inputCls} value={input.costDate} onChange={(e) => set("costDate", e.target.value)} />
              </label>
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#475569]">Ekspedisi / vendor</span>
                <input
                  className={inputCls}
                  value={input.vendor}
                  maxLength={200}
                  placeholder="mis. JNE Cargo, forwarder"
                  onChange={(e) => set("vendor", e.target.value)}
                />
              </label>
              <label className="space-y-1">
                <span className="text-[12px] font-semibold text-[#475569]">No. resi / invoice</span>
                <input
                  className={inputCls}
                  value={input.reference}
                  maxLength={100}
                  placeholder="Opsional"
                  onChange={(e) => set("reference", e.target.value)}
                />
              </label>
              <label className="space-y-1 sm:col-span-2 lg:col-span-3">
                <span className="text-[12px] font-semibold text-[#475569]">
                  Keterangan {input.costType === "OTHER" ? "(wajib)" : "(opsional)"}
                </span>
                <input
                  className={inputCls}
                  value={input.description}
                  maxLength={500}
                  placeholder="mis. Ongkir laut Guangzhou – Jakarta"
                  onChange={(e) => set("description", e.target.value)}
                />
              </label>
            </div>
            <label className="flex items-start gap-2 text-[12.5px] text-[#334155]">
              <input
                type="checkbox"
                className="mt-0.5 h-4 w-4 accent-[#007AFF]"
                checked={input.includeInHpp}
                onChange={(e) => set("includeInHpp", e.target.checked)}
              />
              <span>
                <strong>Masukkan ke HPP</strong> — dibagi ke produk PO ini sesuai porsi nilainya.
                {received && input.includeInHpp && " Sebagian barang sudah diterima: HPP-nya langsung disesuaikan dan biaya ini tidak bisa dihapus lagi."}
              </span>
            </label>
            <div className="flex flex-wrap gap-2">
              <button type="button" className={primaryBtn} disabled={busy || input.amount <= 0} onClick={() => void save()}>
                {busy ? "Menyimpan…" : "Simpan Biaya"}
              </button>
              <button
                type="button"
                className={secondaryBtn}
                disabled={busy}
                onClick={() => {
                  setOpen(false);
                  setInput(emptyInput());
                  setAmountText("");
                }}
              >
                Batal
              </button>
            </div>
          </div>
        )}

        {costs.length === 0 ? (
          !open && (
            <p className="flex items-center gap-2 text-[12.5px] text-[#64748B]">
              <Truck className="h-4 w-4" />
              {cancelled ? "PO dibatalkan." : "Belum ada biaya tambahan."}
            </p>
          )
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-[13px]">
              <thead>
                <tr className="border-b border-[#EEF2F7] text-left text-[11.5px] text-[#64748B]">
                  <th className="py-2 pr-3 font-semibold">Jenis</th>
                  <th className="py-2 pr-3 font-semibold">Ekspedisi / referensi</th>
                  <th className="py-2 pr-3 font-semibold">Tanggal</th>
                  <th className="py-2 pr-3 font-semibold">HPP</th>
                  <th className="py-2 pr-3 text-right font-semibold">Nominal</th>
                  {canWrite && <th className="py-2" />}
                </tr>
              </thead>
              <tbody>
                {costs.map((c) => (
                  <tr key={c.id} className="border-b border-[#F1F5F9] align-top">
                    <td className="py-2 pr-3">
                      <p className="font-semibold text-[#0F172A]">{c.costTypeLabel}</p>
                      {c.description && <p className="text-[11.5px] text-[#64748B]">{c.description}</p>}
                    </td>
                    <td className="py-2 pr-3 text-[12.5px] text-[#334155]">
                      {c.vendor || "—"}
                      {c.reference && <p className="font-mono text-[11.5px] text-[#64748B]">{c.reference}</p>}
                    </td>
                    <td className="py-2 pr-3 text-[12.5px] whitespace-nowrap text-[#334155]">
                      {dateFmt.format(new Date(`${c.costDate}T00:00:00`))}
                    </td>
                    <td className="py-2 pr-3">
                      <span
                        className={cn(
                          "rounded-md px-1.5 py-px text-[11.5px] font-semibold",
                          !c.includeInHpp ? "bg-[#F1F5F9] text-[#64748B]" : c.applied ? "bg-[#DCFCE7] text-[#15803D]" : "bg-[#E6F2FF] text-[#0062CC]",
                        )}
                      >
                        {!c.includeInHpp ? "Tidak masuk" : c.applied ? "Sudah masuk" : "Saat GRN"}
                      </span>
                    </td>
                    <td className="py-2 pr-3 text-right font-semibold whitespace-nowrap">{formatIDR(c.amount)}</td>
                    {canWrite && (
                      <td className="py-2 text-right">
                        {!c.applied && (
                          <button
                            type="button"
                            aria-label={`Hapus ${c.costTypeLabel}`}
                            title="Hapus biaya"
                            onClick={() => setRemoving(c)}
                            className="rounded-lg p-1.5 text-[#94A3B8] hover:bg-[#FEF2F2] hover:text-[#DC2626]"
                          >
                            <Trash2 className="h-4 w-4" />
                          </button>
                        )}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr className="text-[13px]">
                  <td colSpan={4} className="py-2 pr-3 text-[#64748B]">
                    Total biaya tambahan{hppTotal > 0 && hppTotal !== po.additionalCostTotal ? ` · ${formatIDR(hppTotal)} masuk HPP` : ""}
                  </td>
                  <td className="py-2 pr-3 text-right font-extrabold text-[#0B132B]">{formatIDR(po.additionalCostTotal)}</td>
                  {canWrite && <td />}
                </tr>
              </tfoot>
            </table>
          </div>
        )}
      </div>

      <ConfirmDialog
        open={removing !== null}
        onClose={() => !busy && setRemoving(null)}
        onConfirm={() => void remove()}
        title="Hapus biaya tambahan?"
        description={removing ? `${removing.costTypeLabel} ${formatIDR(removing.amount)} akan dihapus dari ${po.poNumber}.` : ""}
        confirmLabel={busy ? "Menghapus…" : "Hapus"}
        tone="danger"
      />
    </FormSection>
  );
}
