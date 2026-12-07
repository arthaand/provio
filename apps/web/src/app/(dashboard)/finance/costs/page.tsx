"use client";

import {
  AlertCircle,
  Calculator,
  CheckCircle2,
  Coins,
  Edit3,
  Layers,
  Plus,
  Receipt,
  Search,
  Sparkles,
  Store,
  Trash2,
  Wallet,
} from "lucide-react";
import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { dateRangeBounds } from "@/components/enterprise/date-range-filter";
import {
  ConfirmDialog,
  DetailDrawer,
  EnterpriseKpiCard,
  EnterprisePageHeader,
} from "@/components/enterprise/enterprise-ui";
import { useAuth } from "@/features/insight/auth-context";
import { useCan } from "@/lib/auth/session";
import { formatIDR, formatIDRCompact } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

type Lookup = { id: number; name: string; code?: string };

type Cost = {
  id: number;
  name: string;
  category_id: number;
  category_name: string;
  calculation_type_id: number;
  calculation_type_name: string;
  cost_source_type_id: number | null;
  cost_source_type_name: string | null;
  value: number;
  value_type: "amount" | "percentage";
  seller_store_id: string | null;
  store_code: string | null;
  store_name: string | null;
  notes: string | null;
  is_active: boolean;
  updated_at: string | null;
};

type CalcCode = "PER_ORDER" | "PER_MONTH" | "TOTAL_REVENUE";

type Draft = {
  id: number | null;
  name: string;
  category_id: number | "";
  calc: CalcCode;
  source_id: number | "";
  value: string;
  notes: string;
  is_active: boolean;
};

type Period = { orders: number; revenue: number; days: number; from: string; to: string };

const CALCS: { code: CalcCode; label: string; badgeClass: string; hint: string }[] = [
  {
    code: "PER_ORDER",
    label: "Per Pesanan",
    badgeClass: "border-[#BAE6FD] bg-[#F0F9FF] text-[#0369A1]",
    hint: "Dikalikan jumlah pesanan aktif pada periode berjalan.",
  },
  {
    code: "PER_MONTH",
    label: "Per Bulan",
    badgeClass: "border-[#DDD6FE] bg-[#F5F3FF] text-[#6D28D9]",
    hint: "Biaya tetap bulanan, diprorata berdasarkan jumlah hari periode (÷ 30).",
  },
  {
    code: "TOTAL_REVENUE",
    label: "% Pendapatan",
    badgeClass: "border-[#FDE68A] bg-[#FFFBEB] text-[#B45309]",
    hint: "Persentase langsung dari penjualan bersih (Net Sales) periode.",
  },
];

const TEMPLATES: {
  name: string;
  category: string;
  source: "INTERNAL" | "SHOPEE";
  calc: CalcCode;
  value: number;
  notes: string;
}[] = [
  {
    name: "Biaya Packing",
    category: "Biaya Pengemasan",
    source: "INTERNAL",
    calc: "PER_ORDER",
    value: 1000,
    notes: "Plastik polymailer, bubble wrap, lakban per pesanan",
  },
  {
    name: "Biaya Proses Pesanan Shopee",
    category: "Biaya Marketplace",
    source: "SHOPEE",
    calc: "PER_ORDER",
    value: 1250,
    notes: "Biaya pemrosesan per pesanan dari platform Shopee",
  },
  {
    name: "Gaji Karyawan",
    category: "Biaya Operasional",
    source: "INTERNAL",
    calc: "PER_MONTH",
    value: 0,
    notes: "Gaji tim operasional toko & admin gudang",
  },
  {
    name: "Sewa Gudang / Toko",
    category: "Biaya Operasional",
    source: "INTERNAL",
    calc: "PER_MONTH",
    value: 0,
    notes: "Biaya sewa ruang operasional bulanan",
  },
  {
    name: "Langganan Aplikasi",
    category: "Biaya Teknologi",
    source: "INTERNAL",
    calc: "PER_MONTH",
    value: 0,
    notes: "Langganan SaaS, server, & tools operasional",
  },
];

const numFmt = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 });
const dateFmt = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric" });

function calcCode(c: Cost, calcs: Lookup[]): CalcCode {
  const code = calcs.find((x) => x.id === c.calculation_type_id)?.code;
  if (code === "PER_ORDER" || code === "PER_MONTH" || code === "TOTAL_REVENUE") return code;
  if (c.value_type === "percentage") return "TOTAL_REVENUE";
  return /order|pesanan/i.test(c.calculation_type_name) ? "PER_ORDER" : "PER_MONTH";
}

function periodAmount(calc: CalcCode, value: number, isPct: boolean, p: Period | null): number | null {
  if (!p) return null;
  if (isPct || calc === "TOTAL_REVENUE") {
    const rate = value > 1 ? value / 100 : value;
    return rate * p.revenue;
  }
  if (calc === "PER_ORDER") return value * p.orders;
  return (value * p.days) / 30;
}

function valueText(c: Cost): string {
  if (c.value_type === "percentage") {
    return `${numFmt.format(c.value > 1 ? c.value : c.value * 100)}%`;
  }
  return formatIDR(c.value);
}

const emptyDraft = (): Draft => ({
  id: null,
  name: "",
  category_id: "",
  calc: "PER_ORDER",
  source_id: "",
  value: "",
  notes: "",
  is_active: true,
});

export default function FinanceCostManagementPage() {
  const { authFetch, storeId, storeName } = useAuth();
  const { activeStore, visibleStores, canViewAllStores, selectedStoreScope } = useSellerStores();
  const canWrite = useCan("catalog:write") || useCan("integrations:write");

  const [costs, setCosts] = useState<Cost[]>([]);
  const [categories, setCategories] = useState<Lookup[]>([]);
  const [calcs, setCalcs] = useState<Lookup[]>([]);
  const [sources, setSources] = useState<Lookup[]>([]);
  const [period, setPeriod] = useState<Period | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [categoryFilter, setCategoryFilter] = useState<number | "all">("all");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<Cost | null>(null);

  const load = useCallback(async () => {
    const last30 = dateRangeBounds("LAST_30_DAYS");
    setLoading(true);
    setError(null);
    try {
      let ov = await authFetch(`/api/v1/finance/overview?from=${last30.from}&to=${last30.to}`).then((r) =>
        r.ok ? r.json() : null,
      );
      if (!ov || !ov.total_orders) {
        const allOv = await authFetch("/api/v1/finance/overview").then((r) => (r.ok ? r.json() : null));
        if (allOv && allOv.total_orders > 0) ov = allOv;
      }
      const [c, cat, calc, src] = await Promise.all([
        authFetch("/api/v1/finance/costs?limit=500&page=1&sortBy=name&direction=asc").then((r) =>
          r.ok ? r.json() : Promise.reject(),
        ),
        authFetch("/api/v1/finance/costs/categories").then((r) => (r.ok ? r.json() : [])),
        authFetch("/api/v1/finance/costs/calculation-types").then((r) => (r.ok ? r.json() : [])),
        authFetch("/api/v1/finance/costs/cost-source-types").then((r) => (r.ok ? r.json() : [])),
      ]);
      setCosts(Array.isArray(c?.data) ? c.data : []);
      setCategories(Array.isArray(cat) ? cat : []);
      setCalcs(Array.isArray(calc) ? calc : []);
      setSources(Array.isArray(src) ? src : []);
      if (ov && typeof ov.total_orders === "number") {
        setPeriod({
          orders: ov.total_orders,
          revenue: ov.net_sales,
          days: ov.days || 30,
          from: ov.from,
          to: ov.to,
        });
      }
    } catch {
      setError("Daftar aturan biaya PROViO Finance tidak dapat dimuat.");
    } finally {
      setLoading(false);
    }
  }, [authFetch]);

  useEffect(() => {
    void load();
  }, [load]);

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return costs
      .filter((c) => categoryFilter === "all" || c.category_id === categoryFilter)
      .filter(
        (c) =>
          !q ||
          c.name.toLowerCase().includes(q) ||
          c.category_name.toLowerCase().includes(q) ||
          (c.notes ?? "").toLowerCase().includes(q),
      );
  }, [costs, search, categoryFilter]);

  const activeCosts = useMemo(() => costs.filter((c) => c.is_active), [costs]);
  const impact = useCallback(
    (c: Cost) => periodAmount(calcCode(c, calcs), c.value, c.value_type === "percentage", period),
    [calcs, period],
  );

  const totals = useMemo(() => {
    let periodTotal = 0;
    let monthly = 0;
    let perOrder = 0;
    for (const c of activeCosts) {
      const code = calcCode(c, calcs);
      periodTotal += periodAmount(code, c.value, c.value_type === "percentage", period) ?? 0;
      if (code === "PER_MONTH") monthly += c.value;
      if (code === "PER_ORDER") perOrder += c.value;
    }
    return { periodTotal, monthly, perOrder };
  }, [activeCosts, calcs, period]);

  function openNew(t?: (typeof TEMPLATES)[number]) {
    if (!storeId) {
      setNotice("Pilih satu Store spesifik pada switcher Store di atas sebelum menambahkan aturan biaya.");
      return;
    }
    setFormError(null);
    const d = emptyDraft();
    if (t) {
      d.name = t.name;
      d.category_id = categories.find((c) => c.name === t.category)?.id ?? "";
      d.source_id = sources.find((s) => s.code === t.source)?.id ?? "";
      d.calc = t.calc;
      d.value = t.value > 0 ? String(t.value) : "";
      d.notes = t.notes;
    } else {
      d.category_id = categories[0]?.id ?? "";
      d.source_id = sources.find((s) => s.code === "INTERNAL")?.id ?? sources[0]?.id ?? "";
    }
    setDraft(d);
  }

  function openEdit(c: Cost) {
    if (!storeId) {
      setNotice("Pilih satu Store spesifik pada switcher Store di atas sebelum mengubah aturan biaya.");
      return;
    }
    setFormError(null);
    const pctValue = c.value_type === "percentage";
    setDraft({
      id: c.id,
      name: c.name,
      category_id: c.category_id,
      calc: calcCode(c, calcs),
      source_id: c.cost_source_type_id ?? "",
      value: String(pctValue ? (c.value > 1 ? c.value : Math.round(c.value * 10000) / 100) : c.value),
      notes: c.notes ?? "",
      is_active: c.is_active,
    });
  }

  async function save() {
    if (!draft) return;
    const value = Number(draft.value.replace(",", "."));
    if (!draft.name.trim()) return setFormError("Nama biaya wajib diisi.");
    if (!draft.category_id) return setFormError("Pilih kategori biaya.");
    if (!(value > 0)) return setFormError("Nilai biaya harus lebih dari 0.");
    const isPct = draft.calc === "TOTAL_REVENUE";
    if (isPct && value > 100) return setFormError("Persentase maksimal 100%.");
    const calcId = calcs.find((x) => x.code === draft.calc)?.id;
    if (!calcId) return setFormError("Jenis perhitungan tidak ditemukan.");

    setSaving(true);
    setFormError(null);
    const payload = {
      name: draft.name.trim(),
      category_id: Number(draft.category_id),
      calculation_type_id: calcId,
      cost_source_type_id: draft.source_id === "" ? null : Number(draft.source_id),
      value: isPct ? value / 100 : value,
      value_type: isPct ? "percentage" : "amount",
      notes: draft.notes.trim(),
      is_active: draft.is_active,
    };
    try {
      const res = await authFetch(draft.id ? `/api/v1/finance/costs/${draft.id}` : "/api/v1/finance/costs", {
        method: draft.id ? "PUT" : "POST",
        body: JSON.stringify(payload),
      });
      if (!res.ok) {
        const b = await res.json().catch(() => null);
        throw new Error(b?.error?.message ?? b?.error ?? "Gagal menyimpan aturan biaya");
      }
      setNotice(
        draft.id
          ? "Aturan biaya diperbarui di schema finance & langsung diterapkan ke P&L / ProfitOS."
          : "Aturan biaya baru ditambahkan ke schema finance & langsung diperhitungkan.",
      );
      setDraft(null);
      await load();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : "Gagal menyimpan biaya");
    } finally {
      setSaving(false);
    }
  }

  async function toggleActive(c: Cost) {
    const res = await authFetch(`/api/v1/finance/costs/${c.id}`, {
      method: "PUT",
      body: JSON.stringify({
        name: c.name,
        category_id: c.category_id,
        calculation_type_id: c.calculation_type_id,
        cost_source_type_id: c.cost_source_type_id,
        value: c.value,
        value_type: c.value_type,
        notes: c.notes ?? "",
        is_active: !c.is_active,
      }),
    });
    if (res.ok) {
      setNotice(`Status "${c.name}" berhasil ${c.is_active ? "dinonaktifkan" : "diaktifkan"}.`);
      await load();
    } else {
      setError("Status biaya gagal diperbarui.");
    }
  }

  async function remove() {
    if (!removing) return;
    const res = await authFetch(`/api/v1/finance/costs/${removing.id}`, { method: "DELETE" });
    if (res.ok) {
      setNotice(`Aturan biaya "${removing.name}" telah dihapus.`);
      setRemoving(null);
      await load();
    } else {
      setError("Biaya gagal dihapus.");
    }
  }

  const draftValue = draft ? Number(draft.value.replace(",", ".")) || 0 : 0;
  const draftImpact = draft
    ? periodAmount(
        draft.calc,
        draft.calc === "TOTAL_REVENUE" ? draftValue / 100 : draftValue,
        draft.calc === "TOTAL_REVENUE",
        period,
      )
    : null;

  const periodLabel = period
    ? `${dateFmt.format(new Date(`${period.from}T00:00:00`))} – ${dateFmt.format(new Date(`${period.to}T00:00:00`))}`
    : "30 hari terakhir";

  const scopeBadgeLabel =
    selectedStoreScope === "NONE"
      ? "Belum Ada Akses Store"
      : activeStore
        ? `${activeStore.storeCode} · ${activeStore.storeName}`
        : !canViewAllStores
          ? `Semua Store Diizinkan (${visibleStores.length} Store)`
          : `Semua Store Seller (${visibleStores.length} Store)`;

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="PROVIO FINANCE · COST MANAGEMENT (SCHEMA FINANCE)"
        title="Cost Management"
        description="Kelola struktur biaya operasional rutin (per pesanan, tetap bulanan, atau persentase penjualan) yang otomatis menjadi pengurang laba bersih di Finance Overview & ProfitOS."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#A7F3D0] bg-[#ECFDF5] px-3 text-[12px] font-semibold text-[#065F46]">
              <Store className="h-3.5 w-3.5" />
              <span>{scopeBadgeLabel}</span>
            </span>
            {canWrite && (
              <button
                type="button"
                onClick={() => openNew()}
                disabled={!storeId}
                title={!storeId ? "Pilih satu Store spesifik pada top bar terlebih dahulu" : undefined}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#059669] px-4 text-[12.5px] font-semibold text-white shadow-2xs transition hover:bg-[#047857] disabled:cursor-not-allowed disabled:opacity-50"
              >
                <Plus className="h-4 w-4" />
                <span>Tambah Biaya</span>
              </button>
            )}
          </div>
        }
      />

      {/* Store Scope & Accounting Note Banner */}
      <div
        className={cn(
          "flex flex-col gap-2 rounded-2xl border px-4 py-3.5 text-[12.5px] sm:flex-row sm:items-center sm:justify-between",
          storeId
            ? "border-[#A7F3D0] bg-[#ECFDF5]/70 text-[#065F46]"
            : "border-[#BAE6FD] bg-[#F0F9FF]/80 text-[#0C4A6E]",
        )}
      >
        <div className="flex items-start gap-2.5">
          <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
          <p className="leading-relaxed">
            {storeId ? (
              <>
                Mengelola aturan biaya khusus untuk <strong>{storeName || scopeBadgeLabel}</strong>. HPP, biaya iklan Shopee Ads, serta komisi/layanan marketplace sudah dihitung otomatis — cukup tambahkan komponen seperti packing, gaji, sewa, atau biaya proses per pesanan.
              </>
            ) : (
              <>
                Menampilkan gabungan aturan biaya sesuai cakupan Store Anda. <strong>Pilih satu Store spesifik</strong> pada pemilih Store di bar atas untuk menambah, mengubah, atau menghapus aturan biaya.
              </>
            )}
          </p>
        </div>
        <Link
          href="/finance"
          className="shrink-0 font-semibold underline decoration-current/40 underline-offset-4 hover:opacity-80"
        >
          Lihat Dampak di P&amp;L →
        </Link>
      </div>

      {notice && (
        <div className="flex items-center justify-between rounded-2xl border border-[#A7F3D0] bg-[#ECFDF5] px-4 py-3 text-[12.5px] font-semibold text-[#065F46]">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>{notice}</span>
          </span>
          <button type="button" onClick={() => setNotice(null)} className="text-[11.5px] underline">
            Tutup
          </button>
        </div>
      )}

      {error && (
        <div className="rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[12.5px] font-semibold text-[#B91C1C]">
          {error}
        </div>
      )}

      {/* 4 Crisp KPI Cards */}
      <section className="grid grid-cols-2 gap-3.5 xl:grid-cols-4">
        <EnterpriseKpiCard
          label="Aturan Biaya Aktif"
          value={`${formatNumber(activeCosts.length)} Biaya`}
          subtext={`Dari ${formatNumber(costs.length)} aturan di finance.costs`}
          icon={<CheckCircle2 className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Estimasi Dampak Periode"
          value={period ? formatIDRCompact(totals.periodTotal) : "—"}
          subtext={
            period
              ? `${formatNumber(period.orders)} pesanan · ${period.revenue > 0 ? numFmt.format((totals.periodTotal / period.revenue) * 100) : "0"}% Net Sales`
              : "Menunggu data periode"
          }
          icon={<Calculator className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Biaya Tetap Bulanan"
          value={formatIDRCompact(totals.monthly)}
          subtext="Gaji, sewa gudang, langganan SaaS"
          icon={<Wallet className="h-4 w-4" />}
        />
        <EnterpriseKpiCard
          label="Biaya Variabel / Pesanan"
          value={formatIDR(totals.perOrder)}
          subtext="Packing, lakban, processing fee"
          icon={<Receipt className="h-4 w-4" />}
        />
      </section>

      {/* Quick Templates Strip */}
      {canWrite && (
        <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
          <div className="mb-3.5 flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="inline-flex items-center gap-1.5 text-[13.5px] font-bold text-[#0F172A]">
                <Sparkles className="h-4 w-4 text-[#059669]" />
                <span>Template Cepat Komponen Biaya</span>
              </div>
              <p className="text-[12px] text-[#64748B]">
                Klik salah satu template standar e-commerce di bawah untuk mengisi formulir biaya secara instan.
              </p>
            </div>
            {!storeId && (
              <span className="rounded-lg bg-[#FFFBEB] px-2.5 py-1 text-[11px] font-semibold text-[#B45309] ring-1 ring-[#FDE68A]">
                Pilih 1 Store di atas untuk mengaktifkan template
              </span>
            )}
          </div>

          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-5">
            {TEMPLATES.map((t) => {
              const exists = costs.some((c) => c.name.toLowerCase() === t.name.toLowerCase());
              const calcMeta = CALCS.find((x) => x.code === t.calc);
              return (
                <button
                  key={t.name}
                  type="button"
                  onClick={() => openNew(t)}
                  disabled={!storeId || exists}
                  className={cn(
                    "group flex flex-col justify-between rounded-xl border p-3.5 text-left transition",
                    exists
                      ? "cursor-default border-[#E2E8F0] bg-[#F8FAFC] opacity-65"
                      : storeId
                        ? "border-[#E6ECF5] bg-[#FCFDFE] hover:border-[#059669] hover:bg-[#ECFDF5]/35 hover:shadow-2xs"
                        : "cursor-not-allowed border-[#E2E8F0] bg-[#F8FAFC] opacity-60",
                  )}
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <p className="text-[12.5px] font-bold text-[#0F172A] group-hover:text-[#059669]">{t.name}</p>
                      {exists ? (
                        <span className="shrink-0 rounded-md bg-[#E2E8F0] px-1.5 py-0.5 text-[10px] font-bold text-[#475569]">
                          Aktif
                        </span>
                      ) : (
                        <Plus className="h-3.5 w-3.5 shrink-0 text-[#94A3B8] group-hover:text-[#059669]" />
                      )}
                    </div>
                    <p className="mt-1 line-clamp-2 text-[11px] leading-snug text-[#64748B]">
                      {t.notes || t.category}
                    </p>
                  </div>
                  <div className="mt-3 flex items-center justify-between gap-1.5 border-t border-[#F1F5F9] pt-2">
                    <span className={cn("rounded-md border px-1.5 py-0.5 text-[10px] font-bold", calcMeta?.badgeClass)}>
                      {calcMeta?.label}
                    </span>
                    <span className="font-mono text-[11px] font-bold text-[#334155]">
                      {t.value > 0 ? formatIDR(t.value) : "Atur nilai"}
                    </span>
                  </div>
                </button>
              );
            })}
          </div>
        </section>
      )}

      {/* Filter & Cost Rules Table Card */}
      <section className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
        <div className="flex flex-col gap-3 border-b border-[#EEF2F6] p-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              onClick={() => setCategoryFilter("all")}
              className={cn(
                "rounded-xl px-3 py-1.5 text-[12px] font-semibold transition",
                categoryFilter === "all"
                  ? "bg-[#059669] text-white"
                  : "bg-[#F1F5F9] text-[#475569] hover:bg-[#E2E8F0]",
              )}
            >
              Semua Kategori ({costs.length})
            </button>
            {categories.map((cat) => {
              const count = costs.filter((c) => c.category_id === cat.id).length;
              if (count === 0 && categoryFilter !== cat.id) return null;
              return (
                <button
                  key={cat.id}
                  type="button"
                  onClick={() => setCategoryFilter(cat.id)}
                  className={cn(
                    "rounded-xl px-3 py-1.5 text-[12px] font-semibold transition",
                    categoryFilter === cat.id
                      ? "bg-[#059669] text-white"
                      : "bg-[#F1F5F9] text-[#475569] hover:bg-[#E2E8F0]",
                  )}
                >
                  {cat.name} ({count})
                </button>
              );
            })}
          </div>

          <div className="relative min-w-[250px]">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Cari nama, kategori, atau catatan biaya…"
              className="h-9 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-8 text-[12.5px] text-[#0F172A] transition focus:border-[#059669] focus:bg-white focus:outline-none"
            />
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-[12.5px]">
            <thead>
              <tr className="border-b border-[#EEF2F6] bg-[#F8FAFC] text-[11px] font-bold tracking-wider text-[#64748B] uppercase">
                <th className="px-4 py-3">Komponen Biaya</th>
                <th className="px-4 py-3">Store</th>
                <th className="px-4 py-3">Kategori</th>
                <th className="px-4 py-3">Metode Hitung</th>
                <th className="px-4 py-3 text-right">Tarif / Nilai</th>
                <th className="px-4 py-3 text-right" title={`Dampak pada periode ${periodLabel}`}>
                  Estimasi Dampak
                </th>
                <th className="px-4 py-3 text-center">Aktif</th>
                {canWrite && <th className="px-4 py-3 text-right">Aksi</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F5F9]">
              {rows.length === 0 ? (
                <tr>
                  <td colSpan={canWrite ? 8 : 7} className="px-4 py-12 text-center">
                    <div className="mx-auto flex max-w-sm flex-col items-center gap-1.5">
                      <Coins className="h-7 w-7 text-[#94A3B8]" />
                      <p className="font-semibold text-[#334155]">
                        {loading
                          ? "Memuat aturan biaya dari schema finance…"
                          : costs.length === 0
                            ? "Belum ada aturan biaya tercatat"
                            : "Tidak ada biaya yang sesuai filter pencarian"}
                      </p>
                      {!loading && costs.length === 0 && (
                        <p className="text-[12px] text-[#64748B]">
                          Pilih satu Store di atas lalu gunakan Template Cepat atau tombol Tambah Biaya.
                        </p>
                      )}
                    </div>
                  </td>
                </tr>
              ) : (
                rows.map((c) => {
                  const code = calcCode(c, calcs);
                  const calcMeta = CALCS.find((x) => x.code === code);
                  const amount = impact(c);
                  const rowEditable = Boolean(canWrite && storeId && c.seller_store_id);
                  return (
                    <tr
                      key={c.id}
                      className={cn(
                        "transition hover:bg-[#F8FAFC]/80",
                        !c.is_active && "bg-[#F8FAFC]/50 opacity-60",
                      )}
                    >
                      <td className="px-4 py-3.5">
                        <p className="font-bold text-[#0F172A]">{c.name}</p>
                        <p className="mt-0.5 text-[11px] text-[#64748B]">
                          {c.cost_source_type_name || "Biaya Internal"}
                          {c.notes ? ` · ${c.notes}` : ""}
                        </p>
                      </td>
                      <td className="px-4 py-3.5">
                        <span className="inline-flex items-center gap-1 rounded-lg bg-[#F1F5F9] px-2 py-0.5 text-[11px] font-semibold text-[#334155]">
                          {c.store_code ? `${c.store_code} · ${c.store_name ?? ""}` : "Semua Store"}
                        </span>
                      </td>
                      <td className="px-4 py-3.5">
                        <span className="inline-flex items-center gap-1 text-[12px] font-medium text-[#334155]">
                          <Layers className="h-3.5 w-3.5 text-[#94A3B8]" />
                          <span>{c.category_name}</span>
                        </span>
                      </td>
                      <td className="px-4 py-3.5">
                        <span
                          className={cn(
                            "inline-flex rounded-lg border px-2 py-0.5 text-[11px] font-bold",
                            calcMeta?.badgeClass,
                          )}
                        >
                          {calcMeta?.label}
                        </span>
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono font-bold text-[#0F172A]">
                        {valueText(c)}
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono">
                        {amount !== null && c.is_active ? (
                          <span className="font-semibold text-[#059669]">{formatIDR(amount)}</span>
                        ) : (
                          <span className="text-[#94A3B8]">—</span>
                        )}
                      </td>
                      <td className="px-4 py-3.5 text-center">
                        <button
                          type="button"
                          role="switch"
                          aria-checked={c.is_active}
                          aria-label={`Aktifkan ${c.name}`}
                          disabled={!rowEditable}
                          onClick={() => void toggleActive(c)}
                          title={!storeId ? "Pilih satu Store untuk mengubah status" : undefined}
                          className={cn(
                            "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-50",
                            c.is_active ? "bg-[#059669]" : "bg-[#CBD5E1]",
                          )}
                        >
                          <span
                            className={cn(
                              "inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-xs transition",
                              c.is_active ? "translate-x-4.5" : "translate-x-1",
                            )}
                          />
                        </button>
                      </td>
                      {canWrite && (
                        <td className="px-4 py-3.5 text-right">
                          <div className="inline-flex items-center gap-1.5">
                            <button
                              type="button"
                              disabled={!rowEditable}
                              onClick={() => openEdit(c)}
                              title={!storeId ? "Pilih satu Store terlebih dahulu" : undefined}
                              className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#334155] transition hover:bg-[#F8FAFC] disabled:cursor-not-allowed disabled:opacity-45"
                            >
                              <Edit3 className="h-3.5 w-3.5" />
                              <span>Ubah</span>
                            </button>
                            <button
                              type="button"
                              disabled={!rowEditable}
                              onClick={() => setRemoving(c)}
                              title={!storeId ? "Pilih satu Store terlebih dahulu" : undefined}
                              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-2 py-1 text-[11.5px] font-semibold text-[#B91C1C] transition hover:bg-[#FEE2E2] disabled:cursor-not-allowed disabled:opacity-45"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </button>
                          </div>
                        </td>
                      )}
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        <div className="border-t border-[#EEF2F6] bg-[#FAFBFD] px-4 py-2.5 text-[11.5px] text-[#64748B]">
          Rumus dampak biaya untuk periode <strong>{periodLabel}</strong>: <em>Per Pesanan × jumlah pesanan aktif</em>,{" "}
          <em>Per Bulan × jumlah hari ÷ 30</em>, dan <em>% Pendapatan × Net Sales</em>.
        </div>
      </section>

      {/* Create / Edit Cost Rule Drawer */}
      <DetailDrawer
        open={draft !== null}
        onClose={() => !saving && setDraft(null)}
        title={draft?.id ? "Ubah Aturan Biaya" : "Tambah Aturan Biaya Baru"}
        subtitle="Tersimpan pada tabel finance.costs dan langsung diperhitungkan pada P&L & ProfitOS."
        footer={
          <div className="flex w-full gap-2">
            <button
              type="button"
              disabled={saving}
              onClick={() => void save()}
              className="inline-flex h-10 min-w-0 flex-1 items-center justify-center rounded-xl bg-[#059669] px-4 text-[13px] font-semibold text-white hover:bg-[#047857] disabled:opacity-60"
            >
              {saving ? "Menyimpan…" : "Simpan Biaya"}
            </button>
            <button
              type="button"
              disabled={saving}
              onClick={() => setDraft(null)}
              className="inline-flex h-10 items-center justify-center rounded-xl border border-[#CBD5E1] px-4 text-[13px] font-semibold text-[#334155]"
            >
              Batal
            </button>
          </div>
        }
      >
        {draft && (
          <div className="space-y-4 text-[13px]">
            {formError && (
              <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 py-2 font-medium text-[#B91C1C]">
                {formError}
              </p>
            )}
            <label className="block space-y-1">
              <span className="font-semibold text-[#334155]">Nama Komponen Biaya</span>
              <input
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 focus:border-[#059669] focus:outline-none"
                value={draft.name}
                maxLength={120}
                placeholder="mis. Biaya Packing Bubble Wrap"
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
              />
            </label>

            <div className="grid grid-cols-2 gap-3">
              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Kategori</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 focus:border-[#059669] focus:outline-none"
                  value={draft.category_id}
                  onChange={(e) => setDraft({ ...draft, category_id: e.target.value ? Number(e.target.value) : "" })}
                >
                  <option value="">Pilih kategori</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>

              <label className="block space-y-1">
                <span className="font-semibold text-[#334155]">Sumber Biaya</span>
                <select
                  className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 focus:border-[#059669] focus:outline-none"
                  value={draft.source_id}
                  onChange={(e) => setDraft({ ...draft, source_id: e.target.value ? Number(e.target.value) : "" })}
                >
                  {sources.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>

            <div className="space-y-1.5">
              <span className="font-semibold text-[#334155]">Metode Perhitungan</span>
              <div className="grid grid-cols-3 gap-1 rounded-xl bg-[#F1F5F9] p-1">
                {CALCS.map((c) => (
                  <button
                    key={c.code}
                    type="button"
                    onClick={() => setDraft({ ...draft, calc: c.code })}
                    className={cn(
                      "rounded-lg px-2 py-1.5 text-[12px] font-semibold transition",
                      draft.calc === c.code ? "bg-white text-[#059669] shadow-xs" : "text-[#64748B] hover:text-[#0F172A]",
                    )}
                  >
                    {c.label}
                  </button>
                ))}
              </div>
              <p className="text-[11.5px] text-[#64748B]">{CALCS.find((c) => c.code === draft.calc)?.hint}</p>
            </div>

            <label className="block space-y-1">
              <span className="font-semibold text-[#334155]">
                {draft.calc === "TOTAL_REVENUE"
                  ? "Persentase dari Penjualan Bersih (%)"
                  : draft.calc === "PER_ORDER"
                    ? "Nominal per Pesanan (Rp)"
                    : "Nominal Tetap per Bulan (Rp)"}
              </span>
              <input
                inputMode="decimal"
                className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-right font-mono font-semibold focus:border-[#059669] focus:outline-none"
                value={draft.value}
                placeholder={draft.calc === "TOTAL_REVENUE" ? "2,5" : "1250"}
                onChange={(e) => setDraft({ ...draft, value: e.target.value.replace(/[^\d.,]/g, "") })}
              />
            </label>

            {draftImpact !== null && draftValue > 0 && (
              <div className="rounded-xl border border-[#A7F3D0] bg-[#ECFDF5]/70 px-3.5 py-2.5 text-[12px] text-[#065F46]">
                Estimasi dampak pada periode berjalan: <strong className="font-mono">{formatIDR(draftImpact)}</strong>
                {period ? ` (${formatNumber(period.orders)} pesanan · Net Sales ${formatIDR(period.revenue)})` : ""}
              </div>
            )}

            <label className="block space-y-1">
              <span className="font-semibold text-[#334155]">Catatan</span>
              <textarea
                className="min-h-[76px] w-full rounded-xl border border-[#CBD5E1] p-3 focus:border-[#059669] focus:outline-none"
                value={draft.notes}
                maxLength={500}
                placeholder="Keterangan opsional"
                onChange={(e) => setDraft({ ...draft, notes: e.target.value })}
              />
            </label>

            <label className="flex items-center gap-2.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2.5">
              <input
                type="checkbox"
                className="h-4 w-4 accent-[#059669]"
                checked={draft.is_active}
                onChange={(e) => setDraft({ ...draft, is_active: e.target.checked })}
              />
              <span className="font-medium text-[#334155]">Aktifkan aturan biaya ini pada perhitungan laba bersih</span>
            </label>
          </div>
        )}
      </DetailDrawer>

      <ConfirmDialog
        open={removing !== null}
        onClose={() => setRemoving(null)}
        onConfirm={() => void remove()}
        title="Hapus aturan biaya?"
        description={
          removing
            ? `"${removing.name}" akan dihapus permanen dari finance.costs. Untuk menghentikan sementara tanpa menghapus riwayat, gunakan tombol switch Aktif.`
            : ""
        }
        confirmLabel="Hapus Permanen"
        tone="danger"
      />
    </div>
  );
}
