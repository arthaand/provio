"use client";

import { useQuery } from "@tanstack/react-query";
import { ChevronRight, ClipboardCheck, ClipboardList, Eye, EyeOff, Plus, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { SkuAutocomplete, type SkuOption } from "@/components/enterprise/sku-autocomplete";
import { api, errorMessage } from "@/lib/api/client";
import type { Warehouse } from "@/lib/api/types";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import {
  formatDateTime,
  formatRupiah,
  STATUS_LABEL,
  STATUS_LABEL_EN,
  TYPE_LABEL,
  type OpnameSummary,
  type OpnameType,
} from "./opname/types";

type T = (id: string, en: string, vars?: Record<string, string | number>) => string;

const TYPES: { value: OpnameType; title: string; desc: (t: T) => string }[] = [
  {
    value: "CYCLE_COUNT",
    title: "Cycle Count (ABC)",
    desc: (t) =>
      t(
        "SKU paling laku yang paling lama belum dihitung. Cocok untuk hitung harian tanpa menghentikan operasional.",
        "Best-selling SKUs not counted for the longest time. Good for daily counts without stopping operations.",
      ),
  },
  {
    value: "FULL_OPNAME",
    title: "Full Opname",
    desc: (t) => t("Semua SKU yang punya stok di gudang (atau satu kategori).", "Every SKU with stock in the warehouse (or one category)."),
  },
  {
    value: "SPOT_CHECK",
    title: "Spot Check",
    desc: (t) =>
      t(
        "SKU pilihan, misalnya barang bernilai tinggi atau yang dicurigai selisih.",
        "Chosen SKUs, e.g. high-value items or ones suspected of a difference.",
      ),
  },
];

export function StockOpnameView() {
  const { t, tr, locale } = useLocale();
  const statusLabel = (st: keyof typeof STATUS_LABEL) => (locale === "en" ? STATUS_LABEL_EN : STATUS_LABEL)[st];
  const router = useRouter();
  const canWrite = useCan("inventory:write");
  const query = useQuery({
    queryKey: ["stock-opnames"],
    queryFn: () => api<{ items: OpnameSummary[] }>("/stock-opnames?limit=500"),
  });
  const warehousesQuery = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => api<{ items: Warehouse[] }>("/warehouses"),
  });
  const rows = useMemo(() => query.data?.items ?? [], [query.data]);
  const warehouses = (warehousesQuery.data?.items ?? []).filter((w) => w.status === "ACTIVE");

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({
    warehouseId: "",
    type: "CYCLE_COUNT" as OpnameType,
    category: "",
    skuLimit: 50,
    blind: true,
    notes: "",
  });
  const [spot, setSpot] = useState<SkuOption[]>([]);
  const [spotText, setSpotText] = useState("");
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const categoriesQuery = useQuery({
    queryKey: ["stock-opnames", "categories", form.warehouseId],
    queryFn: () => api<{ items: { name: string; skus: number }[] }>(`/stock-opnames/categories?warehouse_id=${form.warehouseId}`),
    enabled: createOpen && !!form.warehouseId,
  });
  const categories = categoriesQuery.data?.items ?? [];
  const totalSKUs = categories.reduce((s, c) => s + c.skus, 0);

  const active = rows.filter((r) => r.status === "IN_PROGRESS");
  const pending = rows.filter((r) => r.status === "PENDING_APPROVAL");
  const completed = rows.filter((r) => r.status === "COMPLETED");
  const postedValue = completed.reduce((s, r) => s + r.variance_value, 0);

  function openCreate() {
    setForm((f) => ({ ...f, warehouseId: f.warehouseId || warehouses[0]?.id || "" }));
    setSpot([]);
    setError(null);
    setCreateOpen(true);
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setCreating(true);
    setError(null);
    try {
      const op = await api<OpnameSummary>("/stock-opnames", {
        method: "POST",
        body: {
          warehouse_id: form.warehouseId,
          opname_type: form.type,
          category: form.type === "SPOT_CHECK" ? "" : form.category,
          sku_limit: form.type === "CYCLE_COUNT" ? form.skuLimit : 0,
          variant_ids: form.type === "SPOT_CHECK" ? spot.map((s) => s.variant_id) : [],
          blind_count: form.blind,
          notes: form.notes,
        },
      });
      router.push(`/stock-opname/${op.id}`);
    } catch (err) {
      setError(errorMessage(err));
      setCreating(false);
    }
  }

  const columns: TableColumn<OpnameSummary>[] = [
    {
      key: "no",
      header: t("Sesi", "Session"),
      sortValue: (r) => r.started_at,
      csvValue: (r) => r.opname_no,
      render: (r) => (
        <div>
          <p className="font-mono text-[12.5px] font-bold text-[#0F172A]">{r.opname_no}</p>
          <p className="text-[11px] text-[#64748B]">
            {TYPE_LABEL[r.opname_type]}
            {r.blind_count ? ` · ${t("hitung buta", "blind count")}` : ""} · {formatDateTime(r.started_at, locale)}
          </p>
        </div>
      ),
    },
    {
      key: "scope",
      header: t("Gudang & cakupan", "Warehouse & scope"),
      sortValue: (r) => r.warehouse_code,
      csvValue: (r) => `${r.warehouse_code} ${r.category_filter}`,
      render: (r) => (
        <div>
          <p className="font-semibold text-[#0F172A]">{r.warehouse_code}</p>
          <p className="text-[11.5px] text-[#64748B]">{r.category_filter || t("Semua kategori", "All categories")}</p>
        </div>
      ),
    },
    {
      key: "progress",
      header: t("Progres hitung", "Count progress"),
      sortValue: (r) => (r.total_items ? r.counted_items / r.total_items : 0),
      csvValue: (r) => `${r.counted_items}/${r.total_items}`,
      render: (r) => {
        const pct = r.total_items ? Math.round((r.counted_items / r.total_items) * 100) : 0;
        return (
          <div className="w-40">
            <div className="mb-1 flex justify-between text-[11.5px] font-semibold text-[#334155]">
              <span>
                {t("{a} / {b} SKU", "{a} / {b} SKUs", { a: formatNumber(r.counted_items), b: formatNumber(r.total_items) })}
              </span>
              <span>{pct}%</span>
            </div>
            <div className="h-1.5 overflow-hidden rounded-full bg-[#E2E8F0]">
              <div className={cn("h-full rounded-full", pct === 100 ? "bg-[#34C759]" : "bg-[#007AFF]")} style={{ width: `${pct}%` }} />
            </div>
          </div>
        );
      },
    },
    {
      key: "variance",
      header: t("Selisih", "Variance"),
      align: "right",
      sortValue: (r) => Math.abs(r.variance_value) + r.surplus_units + r.shortage_units,
      csvValue: (r) => (r.variance_hidden ? "hidden" : `+${r.surplus_units}/-${r.shortage_units} ${r.variance_value}`),
      render: (r) =>
        r.variance_hidden ? (
          <span className="inline-flex items-center gap-1 text-[11.5px] text-[#94A3B8]">
            <EyeOff className="h-3.5 w-3.5" /> {t("Tersembunyi", "Hidden")}
          </span>
        ) : r.variance_items === 0 ? (
          <span className="text-[12px] font-semibold text-[#059669]">{t("Cocok", "Matches")}</span>
        ) : (
          <div className="text-right">
            <p className="text-[12px] font-bold">
              <span className="text-[#059669]">+{formatNumber(r.surplus_units)}</span> /{" "}
              <span className="text-[#DC2626]">−{formatNumber(r.shortage_units)}</span>
            </p>
            <p className="text-[11px] text-[#64748B]">
              {r.missing_cost_skus === r.variance_items ? t("HPP belum diisi", "No COGS yet") : formatRupiah(r.variance_value)}
            </p>
          </div>
        ),
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} label={statusLabel(r.status)} />,
    },
  ];

  // Phone layout of one session: what is counted, how far along, and the variance.
  function mobileCard(r: OpnameSummary) {
    const pct = r.total_items ? Math.round((r.counted_items / r.total_items) * 100) : 0;
    return (
      <div className="space-y-2.5">
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="font-mono text-[13px] font-bold text-[#0F172A]">{r.opname_no}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-semibold text-[#1D4ED8]">{r.warehouse_code}</span>
              <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 font-semibold text-[#334155]">{TYPE_LABEL[r.opname_type]}</span>
              {r.blind_count && (
                <span className="inline-flex items-center gap-0.5 rounded-md bg-[#F5F3FF] px-1.5 py-0.5 font-semibold text-[#6D28D9]">
                  <EyeOff className="h-3 w-3" />
                  {t("Buta", "Blind")}
                </span>
              )}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <EnterpriseStatusBadge status={r.status} label={statusLabel(r.status)} />
            <ChevronRight className="h-4 w-4 text-[#CBD5E1]" />
          </div>
        </div>

        <div>
          <div className="mb-1 flex items-baseline justify-between text-[11.5px]">
            <span className="text-[#64748B]">
              {t("{a} dari {b} SKU dihitung", "{a} of {b} SKUs counted", {
                a: formatNumber(r.counted_items),
                b: formatNumber(r.total_items),
              })}
            </span>
            <span className="font-bold text-[#0F172A] tabular-nums">{pct}%</span>
          </div>
          <div className="h-2 overflow-hidden rounded-full bg-[#E2E8F0]">
            <div className={cn("h-full rounded-full", pct === 100 ? "bg-[#34C759]" : "bg-[#007AFF]")} style={{ width: `${pct}%` }} />
          </div>
        </div>

        <div className="flex items-center justify-between gap-2 text-[11.5px]">
          <span className="min-w-0 truncate text-[#94A3B8]">
            {(r.category_filter || t("Semua kategori", "All categories")) + " · " + formatDateTime(r.started_at, locale)}
          </span>
          {r.variance_hidden ? (
            <span className="inline-flex shrink-0 items-center gap-1 text-[#94A3B8]">
              <EyeOff className="h-3.5 w-3.5" /> {t("Tersembunyi", "Hidden")}
            </span>
          ) : r.variance_items === 0 ? (
            <span className="shrink-0 rounded-full bg-[#DCFCE7] px-2 py-0.5 font-semibold text-[#047857]">{t("Cocok", "Matches")}</span>
          ) : (
            <span className="shrink-0 font-bold tabular-nums">
              <span className="text-[#059669]">+{formatNumber(r.surplus_units)}</span>
              <span className="text-[#CBD5E1]"> / </span>
              <span className="text-[#DC2626]">−{formatNumber(r.shortage_units)}</span>
            </span>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4 sm:space-y-5">
      <EnterprisePageHeader
        category={tr("inventory.opnameCategory")}
        title={tr("inventory.opnameTitle")}
        description={tr("inventory.opnameDesc")}
        actions={
          canWrite ? (
            <button
              type="button"
              onClick={openCreate}
              className="inline-flex h-10 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] sm:h-9 sm:w-auto sm:text-[12.5px]"
            >
              <Plus className="h-4 w-4" />
              <span>{t("Mulai Stock Opname", "Start Stock Opname")}</span>
            </button>
          ) : undefined
        }
      />

      <div className="grid grid-cols-2 gap-2.5 sm:gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label={tr("inventory.opnameKpiCounting")}
          value={formatNumber(active.length)}
          subtext={t("{n} SKU belum dihitung", "{n} SKUs not counted", {
            n: formatNumber(active.reduce((s, r) => s + r.total_items - r.counted_items, 0)),
          })}
          icon={<ClipboardList className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.opnameKpiPending")}
          value={formatNumber(pending.length)}
          subtext={t("{n} SKU berselisih", "{n} SKUs differ", { n: formatNumber(pending.reduce((s, r) => s + r.variance_items, 0)) })}
          tone="amber"
        />
        <EnterpriseKpiCard
          label={tr("inventory.opnameKpiDone")}
          value={formatNumber(completed.length)}
          subtext={t("{n} SKU dihitung", "{n} SKUs counted", { n: formatNumber(completed.reduce((s, r) => s + r.counted_items, 0)) })}
          tone="emerald"
          icon={<ClipboardCheck className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label={tr("inventory.opnameKpiVarianceValue")}
          value={formatRupiah(postedValue)}
          subtext={t("Dari sesi yang disetujui (HPP)", "From approved sessions (COGS)")}
          tone={postedValue < 0 ? "red" : "default"}
        />
      </div>

      {query.isError ? (
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#991B1B]">
          {t("Gagal memuat sesi:", "Could not load sessions:")} {errorMessage(query.error)}
        </p>
      ) : (
        <EnterpriseDataTable
          data={rows}
          columns={columns}
          getRowId={(r) => r.id}
          onRowClick={(r) => router.push(`/stock-opname/${r.id}`)}
          searchMatcher={(r, q) =>
            r.opname_no.toLowerCase().includes(q) ||
            r.warehouse_code.toLowerCase().includes(q) ||
            r.category_filter.toLowerCase().includes(q)
          }
          filters={[
            {
              key: "status",
              label: "Status",
              options: (Object.keys(STATUS_LABEL) as (keyof typeof STATUS_LABEL)[]).map((s) => ({
                value: s,
                label: statusLabel(s),
              })),
            },
          ]}
          filterMatcher={(r, f) => !f.status || f.status === "ALL" || r.status === f.status}
          exportFilename="PROVIO-stock-opname.csv"
          mobileCard={mobileCard}
        />
      )}

      <DetailDrawer
        open={createOpen}
        onClose={() => {
          if (!creating) setCreateOpen(false);
        }}
        title={t("Mulai Stock Opname", "Start Stock Opname")}
        subtitle={t(
          "Stok sistem setiap SKU dicatat saat sesi dibuka. SKU yang sedang dihitung di sesi lain gudang yang sama tidak diikutkan.",
          "Each SKU's system stock is recorded when the session opens. SKUs being counted in another session of the same warehouse are left out.",
        )}
      >
        <form onSubmit={(e) => void create(e)} className="space-y-4 text-[13px]">
          <label className="block space-y-1">
            <span className="text-[12px] font-semibold text-[#1E293B]">{t("Gudang *", "Warehouse *")}</span>
            <select
              required
              value={form.warehouseId}
              onChange={(e) => setForm({ ...form, warehouseId: e.target.value, category: "" })}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
            >
              <option value="">{t("Pilih gudang", "Choose a warehouse")}</option>
              {warehouses.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.code} · {w.name}
                </option>
              ))}
            </select>
          </label>

          <div className="space-y-1.5">
            <span className="text-[12px] font-semibold text-[#1E293B]">{t("Metode hitung *", "Count method *")}</span>
            {TYPES.map((tp) => (
              <button
                key={tp.value}
                type="button"
                aria-pressed={form.type === tp.value}
                onClick={() => setForm({ ...form, type: tp.value })}
                className={cn(
                  "block w-full rounded-xl border px-3 py-2 text-left transition",
                  form.type === tp.value ? "border-[#007AFF] bg-[#E6F2FF]" : "border-[#E2E8F0] hover:bg-[#F8FAFC]",
                )}
              >
                <span className={cn("block text-[12.5px] font-bold", form.type === tp.value ? "text-[#007AFF]" : "text-[#0F172A]")}>
                  {tp.title}
                </span>
                <span className="block text-[11.5px] text-[#64748B]">{tp.desc(t)}</span>
              </button>
            ))}
          </div>

          {form.type !== "SPOT_CHECK" && (
            <div className="grid grid-cols-2 gap-3">
              <label className={cn("block space-y-1", form.type === "FULL_OPNAME" && "col-span-2")}>
                <span className="text-[12px] font-semibold text-[#1E293B]">{t("Kategori", "Category")}</span>
                <select
                  value={form.category}
                  onChange={(e) => setForm({ ...form, category: e.target.value })}
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3"
                >
                  <option value="">
                    {t("Semua kategori", "All categories")}
                    {totalSKUs ? ` (${formatNumber(totalSKUs)} SKU)` : ""}
                  </option>
                  {categories.map((c) => (
                    <option key={c.name} value={c.name}>
                      {c.name} ({formatNumber(c.skus)} SKU)
                    </option>
                  ))}
                </select>
              </label>
              {form.type === "CYCLE_COUNT" && (
                <label className="block space-y-1">
                  <span className="text-[12px] font-semibold text-[#1E293B]">{t("Jumlah SKU", "Number of SKUs")}</span>
                  <input
                    type="number"
                    min={1}
                    max={1000}
                    value={form.skuLimit}
                    onChange={(e) => setForm({ ...form, skuLimit: Math.min(1000, Math.max(1, Number(e.target.value) || 1)) })}
                    className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3"
                  />
                </label>
              )}
            </div>
          )}

          {form.type === "SPOT_CHECK" && (
            <div className="space-y-1.5">
              <span className="text-[12px] font-semibold text-[#1E293B]">{t("SKU yang dihitung *", "SKUs to count *")}</span>
              <SkuAutocomplete
                value={spotText}
                onChange={setSpotText}
                onSelect={(row) => {
                  setSpot((prev) => (prev.some((p) => p.variant_id === row.variant_id) ? prev : [...prev, row]));
                  setSpotText("");
                }}
                placeholder={t("Cari lalu pilih SKU…", "Search and pick a SKU…")}
              />
              {spot.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {spot.map((s) => (
                    <span
                      key={s.variant_id}
                      className="inline-flex items-center gap-1 rounded-lg bg-[#F1F5F9] px-2 py-1 font-mono text-[11.5px] font-semibold text-[#334155]"
                    >
                      {s.master_sku}
                      <button
                        type="button"
                        aria-label={t("Hapus {sku}", "Remove {sku}", { sku: s.master_sku })}
                        onClick={() => setSpot((prev) => prev.filter((p) => p.variant_id !== s.variant_id))}
                        className="text-[#94A3B8] hover:text-[#DC2626]"
                      >
                        <X className="h-3 w-3" />
                      </button>
                    </span>
                  ))}
                </div>
              )}
            </div>
          )}

          <button
            type="button"
            onClick={() => setForm({ ...form, blind: !form.blind })}
            aria-pressed={form.blind}
            className="flex w-full items-start gap-3 rounded-xl border border-[#E2E8F0] px-3 py-2.5 text-left hover:bg-[#F8FAFC]"
          >
            <span
              className={cn(
                "mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-white",
                form.blind ? "bg-[#007AFF]" : "bg-[#94A3B8]",
              )}
            >
              {form.blind ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </span>
            <span>
              <span className="block text-[12.5px] font-bold text-[#0F172A]">
                {form.blind ? t("Hitung buta aktif", "Blind count on") : t("Hitung buta nonaktif", "Blind count off")}
              </span>
              <span className="block text-[11.5px] text-[#64748B]">
                {t(
                  "Penghitung tidak melihat stok sistem, sehingga hasil hitung tidak terpengaruh. Selisih terlihat setelah diajukan.",
                  "Counters do not see the system stock, so the count is not influenced. Differences show after submitting.",
                )}
              </span>
            </span>
          </button>

          <label className="block space-y-1">
            <span className="text-[12px] font-semibold text-[#1E293B]">{t("Catatan", "Notes")}</span>
            <textarea
              rows={2}
              maxLength={500}
              value={form.notes}
              onChange={(e) => setForm({ ...form, notes: e.target.value })}
              placeholder={t("Contoh: rak A1–A5, tim pagi", "E.g. racks A1–A5, morning team")}
              className="w-full rounded-xl border border-[#CBD5E1] px-3 py-2"
            />
          </label>

          {error && <p className="rounded-lg bg-[#FEF2F2] px-3 py-2 text-[12px] text-[#991B1B]">{error}</p>}

          <button
            type="submit"
            disabled={creating || !form.warehouseId || (form.type === "SPOT_CHECK" && spot.length === 0)}
            className="h-11 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50 sm:h-10"
          >
            {creating ? t("Menyiapkan lembar hitung…", "Preparing the count sheet…") : t("Buat sesi & buka lembar hitung", "Create session & open the count sheet")}
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
