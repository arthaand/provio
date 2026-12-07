"use client";

import { CheckCircle2, Clock, XCircle } from "lucide-react";
import { useState } from "react";
import { EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { PRODUCT_SYNC_FIELDS, type SyncJobDetail, type SyncJobItemDetail } from "@/features/synchub/types";
import { cn, formatNumber } from "@/lib/utils/format";

// Shapes written by the API into sync_job_items.before_data / after_data for product sync jobs.
type PlannedChange = {
  field: string;
  before_value: unknown;
  after_value: unknown;
  changed: boolean;
  conflict: boolean;
};

type VariantSKUPlanRow = {
  variant_id: string;
  variant_name: string;
  shopee_model_id: string;
  current_sku: string;
  target_sku: string;
  changed: boolean;
};

type ItemPlan = {
  fields: string[];
  action: string;
  changes: PlannedChange[];
  variants: VariantSKUPlanRow[];
  /** True for items created before plans were stored on the job. */
  legacy: boolean;
};

type ItemResult = {
  parentSKU: string;
  confirmed: Record<string, string>;
};

const FIELD_LABELS: Record<string, string> = {
  ...Object.fromEntries(PRODUCT_SYNC_FIELDS.map((f) => [f.key, f.label])),
  sku: "SKU Induk",
  variant_sku: "SKU Variasi",
};

const ACTION_LABELS: Record<string, string> = {
  UPDATE_FIELDS: "Perbarui field",
  CREATE_LISTING: "Buat listing baru",
  INBOUND_IMPORT: "Impor ke SENTRIX",
  VERIFY_AND_SYNC: "Tidak ada perbedaan · kirim ulang & verifikasi",
};

const VARIANT_ROW_LIMIT = 100;

export function fieldLabel(key: string): string {
  return FIELD_LABELS[key] ?? key;
}

function asArray<T>(v: unknown): T[] {
  return Array.isArray(v) ? (v as T[]) : [];
}

function readPlan(item: SyncJobItemDetail, jobFields: string[]): ItemPlan {
  const b = item.before_data ?? {};
  const fields = asArray<string>(b.selected_fields);
  return {
    fields: fields.length ? fields : jobFields,
    action: typeof b.planned_action === "string" ? b.planned_action : "",
    changes: asArray<PlannedChange>(b.planned_changes),
    variants: asArray<VariantSKUPlanRow>(b.variant_sku_plan),
    legacy: !("planned_changes" in b),
  };
}

function readResult(item: SyncJobItemDetail): ItemResult {
  const a = item.after_data ?? {};
  const confirmed =
    a.variant_skus_confirmed && typeof a.variant_skus_confirmed === "object"
      ? (a.variant_skus_confirmed as Record<string, string>)
      : {};
  return { parentSKU: typeof a.parent_sku_pushed === "string" ? a.parent_sku_pushed : "", confirmed };
}

function formatValue(v: unknown): string {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "number") return formatNumber(v);
  return String(v);
}

const isOpenStatus = (s: string) =>
  ["PENDING", "PROCESSING", "RUNNING", "RETRYING", "QUEUED"].includes(s.toUpperCase());

export function SelectedFieldChips({ fields, className }: { fields: string[]; className?: string }) {
  if (!fields.length) return null;
  return (
    <div className={cn("flex flex-wrap gap-1", className)}>
      {fields.map((f) => (
        <span
          key={f}
          className="rounded-md border border-[#B3D7FF] bg-[#E6F2FF] px-1.5 py-0.5 text-[10.5px] font-semibold text-[#004A99]"
        >
          {fieldLabel(f)}
        </span>
      ))}
    </div>
  );
}

function VariantStatus({ row, item, result }: { row: VariantSKUPlanRow; item: SyncJobItemDetail; result: ItemResult }) {
  const confirmedSKU = result.confirmed[row.variant_id];
  if (confirmedSKU && confirmedSKU === row.target_sku) {
    return (
      <span className="inline-flex items-center gap-1 font-semibold text-[#059669]">
        <CheckCircle2 className="h-3.5 w-3.5" /> Terverifikasi
      </span>
    );
  }
  const status = item.status.toUpperCase();
  if (status === "FAILED" || status === "DEAD_LETTER") {
    return (
      <span className="inline-flex items-center gap-1 font-semibold text-[#DC2626]">
        <XCircle className="h-3.5 w-3.5" /> Gagal
      </span>
    );
  }
  if (isOpenStatus(status)) {
    return (
      <span className="inline-flex items-center gap-1 text-[#64748B]">
        <Clock className="h-3.5 w-3.5" /> Menunggu
      </span>
    );
  }
  return <span className="text-[#94A3B8]">—</span>;
}

function VariantSKUTable({ item, plan, result }: { item: SyncJobItemDetail; plan: ItemPlan; result: ItemResult }) {
  const [showAll, setShowAll] = useState(false);
  const changed = plan.variants.filter((v) => v.changed);
  const visible = showAll || changed.length === 0 ? plan.variants : changed;
  const confirmedCount = plan.variants.filter((v) => result.confirmed[v.variant_id] === v.target_sku).length;

  return (
    <div className="mt-3">
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2">
        <p className="text-[11px] font-bold text-[#334155] uppercase">
          SKU Variasi · {formatNumber(changed.length)} dari {formatNumber(plan.variants.length)} berubah
          {confirmedCount > 0 && (
            <span className="ml-1.5 font-semibold text-[#059669] normal-case">
              · {formatNumber(confirmedCount)} terverifikasi di Shopee
            </span>
          )}
        </p>
        {changed.length > 0 && changed.length < plan.variants.length && (
          <button
            type="button"
            onClick={() => setShowAll((v) => !v)}
            className="text-[11px] font-semibold text-[#007AFF] hover:underline"
          >
            {showAll ? "Tampilkan yang berubah saja" : `Tampilkan semua (${formatNumber(plan.variants.length)})`}
          </button>
        )}
      </div>
      <div className="max-h-72 overflow-auto rounded-lg border border-[#EEF2F7]">
        <table className="w-full text-left text-[11.5px]">
          <thead className="sticky top-0 bg-[#F8FAFC] text-[10.5px] font-bold text-[#64748B] uppercase">
            <tr>
              <th className="px-2.5 py-1.5">Variasi</th>
              <th className="px-2.5 py-1.5">SKU Shopee Sebelumnya</th>
              <th className="px-2.5 py-1.5">SKU Baru (SENTRIX)</th>
              <th className="px-2.5 py-1.5">Status</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F1F5F9]">
            {visible.slice(0, VARIANT_ROW_LIMIT).map((v) => (
              <tr key={v.variant_id} className={cn(v.changed && "bg-[#F0FDF4]/50")}>
                <td className="px-2.5 py-1.5 text-[#0F172A]">
                  {v.variant_name || "—"}
                  {v.shopee_model_id && (
                    <span className="block font-mono text-[10px] text-[#94A3B8]">model {v.shopee_model_id}</span>
                  )}
                </td>
                <td className="px-2.5 py-1.5 font-mono text-[#64748B]">
                  {v.current_sku || <span className="text-[#94A3B8] italic">(kosong)</span>}
                </td>
                <td className="px-2.5 py-1.5 font-mono font-semibold text-[#007AFF]">{v.target_sku}</td>
                <td className="px-2.5 py-1.5 whitespace-nowrap">
                  <VariantStatus row={v} item={item} result={result} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {visible.length > VARIANT_ROW_LIMIT && (
        <p className="mt-1 text-[10.5px] text-[#64748B]">
          Menampilkan {VARIANT_ROW_LIMIT} dari {formatNumber(visible.length)} baris. Data lengkap ada di Data mentah.
        </p>
      )}
    </div>
  );
}

function ProductItemCard({ item, jobFields }: { item: SyncJobItemDetail; jobFields: string[] }) {
  const plan = readPlan(item, jobFields);
  const result = readResult(item);
  // The per-variant table replaces the one-line variant_sku summary when it is available.
  const tableChanges = plan.variants.length ? plan.changes.filter((c) => c.field !== "variant_sku") : plan.changes;

  return (
    <div className="rounded-xl border border-[#E6ECF5] p-3 text-[12px]">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="font-semibold text-[#0F172A]">{item.product_name || item.internal_sku}</p>
          <p className="font-mono text-[11px] text-[#64748B]">
            SKU Induk SENTRIX: <strong className="text-[#007AFF]">{item.internal_sku}</strong>
          </p>
        </div>
        <div className="flex items-center gap-1.5">
          {plan.action && (
            <span className="rounded-md bg-[#F1F5F9] px-2 py-0.5 text-[10.5px] font-semibold text-[#334155]">
              {ACTION_LABELS[plan.action] ?? plan.action}
            </span>
          )}
          <EnterpriseStatusBadge status={item.status} />
        </div>
      </div>

      {item.error_message && (
        <p className="mt-1.5 rounded-lg bg-[#FEF2F2] px-2.5 py-1.5 text-[11.5px] text-[#B91C1C]">
          [{item.error_code || "SYNC_ERR"}] {item.error_message} (Attempt #{item.attempt_count})
        </p>
      )}

      {plan.legacy ? (
        <p className="mt-2 rounded-lg bg-[#FFFBEB] px-2.5 py-1.5 text-[11.5px] text-[#92400E]">
          Job ini dibuat sebelum rincian rencana perubahan disimpan. Field yang dipilih:{" "}
          <strong>{plan.fields.length ? plan.fields.map(fieldLabel).join(", ") : "semua field"}</strong>.
        </p>
      ) : (
        tableChanges.length > 0 && (
          <div className="mt-2 overflow-x-auto rounded-lg border border-[#EEF2F7]">
            <table className="w-full text-left text-[11.5px]">
              <thead className="bg-[#F8FAFC] text-[10.5px] font-bold text-[#64748B] uppercase">
                <tr>
                  <th className="px-2.5 py-1.5">Field</th>
                  <th className="px-2.5 py-1.5">Sebelum</th>
                  <th className="px-2.5 py-1.5">Sesudah</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {tableChanges.map((c) => (
                  <tr key={c.field} className={cn(c.changed && "bg-[#F0FDF4]/50")}>
                    <td className="px-2.5 py-1.5 font-semibold text-[#0F172A]">
                      {fieldLabel(c.field)}
                      {!c.changed && <span className="ml-1 text-[10px] font-normal text-[#94A3B8]">(sama)</span>}
                      {c.conflict && <span className="ml-1 text-[10px] font-bold text-[#B45309]">konflik</span>}
                    </td>
                    <td className="px-2.5 py-1.5 font-mono text-[#64748B]">{formatValue(c.before_value)}</td>
                    <td className="px-2.5 py-1.5 font-mono font-semibold text-[#007AFF]">{formatValue(c.after_value)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      )}

      {result.parentSKU && (
        <p className="mt-2 inline-flex items-center gap-1 text-[11.5px] text-[#059669]">
          <CheckCircle2 className="h-3.5 w-3.5" />
          SKU induk di marketplace sekarang <strong className="font-mono">{result.parentSKU}</strong>
        </p>
      )}

      {plan.variants.length > 0 && <VariantSKUTable item={item} plan={plan} result={result} />}

      <details className="mt-2">
        <summary className="cursor-pointer text-[11px] font-semibold text-[#64748B]">Data mentah (JSON)</summary>
        <div className="mt-1.5 grid gap-2 sm:grid-cols-2">
          <pre className="overflow-x-auto rounded-lg bg-[#F8FAFC] p-2 font-mono text-[10.5px] text-[#334155]">
            {JSON.stringify(item.before_data ?? {}, null, 2)}
          </pre>
          <pre className="overflow-x-auto rounded-lg bg-[#E6F2FF]/50 p-2 font-mono text-[10.5px] text-[#0F172A]">
            {JSON.stringify(item.after_data ?? {}, null, 2)}
          </pre>
        </div>
      </details>
    </div>
  );
}

/** "Produk yang Akan Diperbarui" for a product sync job in Sync History. */
export function ProductUpdatePlan({ detail }: { detail: SyncJobDetail }) {
  const jobFields = detail.job.selected_fields ?? [];
  const items = detail.items;
  const plans = items.map((it) => readPlan(it, jobFields));
  const results = items.map(readResult);

  const productsChanging = plans.filter((p) => p.changes.some((c) => c.changed)).length;
  const variantTotal = plans.reduce((s, p) => s + p.variants.length, 0);
  const variantChanging = plans.reduce((s, p) => s + p.variants.filter((v) => v.changed).length, 0);
  const variantConfirmed = plans.reduce(
    (s, p, i) => s + p.variants.filter((v) => results[i].confirmed[v.variant_id] === v.target_sku).length,
    0,
  );
  const open = isOpenStatus(detail.job.status);
  const hasPlans = plans.some((p) => !p.legacy);

  return (
    <div className="space-y-2.5">
      <div className="rounded-xl border border-[#CCE4FF] bg-[#E6F2FF] p-3 text-[12px] text-[#003D80]">
        <p className="text-[12px] font-bold uppercase">
          Produk yang Akan Diperbarui ({formatNumber(detail.job.total_items)} produk)
        </p>
        {hasPlans && (
          <p className="mt-1">
            {formatNumber(productsChanging)} produk punya perbedaan yang akan dikirim ke{" "}
            <strong>{detail.job.destination_channel}</strong>
            {variantTotal > 0 && (
              <>
                {" "}
                · {formatNumber(variantChanging)} dari {formatNumber(variantTotal)} SKU variasi berubah
                {!open && <> · {formatNumber(variantConfirmed)} terverifikasi di marketplace</>}
              </>
            )}
            .
          </p>
        )}
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] font-semibold">Field diperbarui:</span>
          {jobFields.length ? <SelectedFieldChips fields={jobFields} /> : <span className="text-[11px]">Semua field</span>}
        </div>
        {items.length < detail.job.total_items && (
          <p className="mt-1.5 text-[11px]">
            Menampilkan {formatNumber(items.length)} dari {formatNumber(detail.job.total_items)} produk.
          </p>
        )}
      </div>

      {items.map((it) => (
        <ProductItemCard key={it.id} item={it} jobFields={jobFields} />
      ))}
    </div>
  );
}
