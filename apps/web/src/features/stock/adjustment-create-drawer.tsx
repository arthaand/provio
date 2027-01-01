"use client";

import { useQuery } from "@tanstack/react-query";
import { ImageOff, Loader2, Plus, Search, Trash2, X } from "lucide-react";
import Link from "next/link";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";

export type AdjustmentType = "CORRECTION" | "RECOUNT_GAIN" | "FOUND" | "RECOUNT_LOSS" | "DAMAGE" | "EXPIRED_WRITEOFF";

type InventoryLookupRow = {
  id: string;
  sku: string;
  parent_sku: string;
  product_name: string;
  image_url?: string;
  variant: string;
  warehouse_id: string;
  warehouse: string;
  physical_stock: number;
  reserved_stock: number;
  damaged_stock: number;
  available_stock: number;
  cost_price: number;
};

type CreatedAdjustment = { adjustment_no: string; sku: string; status: string; system_qty: number; adjusted_qty: number };

type Line = { key: string; picked: InventoryLookupRow | null; qtyText: string };

const MAX_LINES = 50;

let lineSeq = 0;
const newLine = (): Line => ({ key: `l-${++lineSeq}`, picked: null, qtyText: "" });

/** Stock on hand of a lookup row in the chosen warehouse (a row of another warehouse counts as 0). */
function systemQtyOf(item: InventoryLookupRow, warehouseId: string): number {
  return warehouseId && item.warehouse_id && item.warehouse_id !== warehouseId ? 0 : item.physical_stock;
}

function Thumb({ url, className }: { url?: string; className?: string }) {
  const [broken, setBroken] = useState(false);
  if (!url || broken) {
    return (
      <span className={cn("flex shrink-0 items-center justify-center rounded-lg border border-[#E2E8F0] bg-[#F8FAFC] text-[#94A3B8]", className)}>
        <ImageOff className="h-4 w-4" />
      </span>
    );
  }
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src={url}
      alt=""
      loading="lazy"
      onError={() => setBroken(true)}
      className={cn("shrink-0 rounded-lg border border-[#E2E8F0] bg-white object-cover", className)}
    />
  );
}

/** SKU search with product photos; skips SKUs already on another line. */
function SkuAutocomplete({
  warehouseId,
  excluded,
  onPick,
  autoFocus,
}: {
  warehouseId: string;
  excluded: Set<string>;
  onPick: (item: InventoryLookupRow) => void;
  autoFocus?: boolean;
}) {
  const { t } = useLocale();
  const [text, setText] = useState("");
  const [debounced, setDebounced] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(0);
  const box = useRef<HTMLDivElement>(null);
  const listId = useId();

  useEffect(() => {
    const id = setTimeout(() => setDebounced(text.trim()), 200);
    return () => clearTimeout(id);
  }, [text]);

  useEffect(() => {
    const close = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, []);

  const lookup = useQuery({
    queryKey: ["inventory-intelligence", "adj-lookup", debounced],
    queryFn: () => api<{ items: InventoryLookupRow[] }>("/inventory/intelligence", { query: { q: debounced, limit: 25 } }),
    enabled: open,
    staleTime: 30_000,
  });

  const options = useMemo(() => {
    // One row per SKU, preferring the balance of the chosen warehouse.
    const bySku = new Map<string, InventoryLookupRow>();
    for (const item of lookup.data?.items ?? []) {
      const key = item.sku.toUpperCase();
      if (excluded.has(key)) continue;
      const cur = bySku.get(key);
      if (!cur || (warehouseId && item.warehouse_id === warehouseId && cur.warehouse_id !== warehouseId)) bySku.set(key, item);
    }
    return [...bySku.values()].slice(0, 12);
  }, [lookup.data, excluded, warehouseId]);

  function pick(item: InventoryLookupRow) {
    onPick(item);
    setText("");
    setOpen(false);
  }

  return (
    <div ref={box} className="relative">
      <Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-[#64748B]" />
      <input
        autoFocus={autoFocus}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
          setOpen(true);
          setActive(0);
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown") {
            e.preventDefault();
            setOpen(true);
            setActive((i) => Math.min(i + 1, options.length - 1));
          } else if (e.key === "ArrowUp") {
            e.preventDefault();
            setActive((i) => Math.max(i - 1, 0));
          } else if (e.key === "Enter") {
            if (open && options[active]) {
              e.preventDefault();
              pick(options[active]);
            }
          } else if (e.key === "Escape") {
            setOpen(false);
          }
        }}
        role="combobox"
        aria-expanded={open}
        aria-controls={listId}
        aria-label={t("Cari kode SKU atau nama produk", "Search a SKU code or product name")}
        placeholder={t("Ketik kode SKU atau nama produk…", "Type a SKU code or product name…")}
        className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white pl-9 pr-3 text-[13px] focus:border-[#007AFF] focus:outline-none"
      />
      {open && (
        <div id={listId} role="listbox" className="absolute left-0 right-0 top-[calc(100%+4px)] z-30 max-h-72 overflow-y-auto rounded-xl border border-[#E2E8F0] bg-white shadow-lg">
          {lookup.isLoading ? (
            <p className="flex items-center gap-2 px-3 py-3 text-[12px] text-[#64748B]">
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              {t("Mencari…", "Searching…")}
            </p>
          ) : options.length === 0 ? (
            <p className="px-3 py-3 text-[12px] text-[#64748B]">{t("SKU tidak ditemukan.", "No SKU found.")}</p>
          ) : (
            options.map((item, i) => (
              <button
                key={`${item.id}-${item.warehouse_id}`}
                type="button"
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onClick={() => pick(item)}
                className={cn(
                  "flex w-full items-center gap-2.5 border-b border-[#F1F5F9] px-3 py-2 text-left text-[12px] last:border-b-0",
                  i === active ? "bg-[#EFF6FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <Thumb url={item.image_url} className="h-10 w-10" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-mono font-semibold text-[#0F172A]">{item.sku}</span>
                  <span className="block truncate text-[11px] text-[#64748B]">
                    {item.product_name}
                    {item.variant && item.variant !== "Default" ? ` · ${item.variant}` : ""}
                  </span>
                </span>
                <span className="shrink-0 text-right font-mono text-[11.5px] font-bold text-[#0F172A]">
                  {formatNumber(systemQtyOf(item, warehouseId))}
                  <span className="block text-[10px] font-medium text-[#94A3B8]">On-Hand</span>
                </span>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}

export function CreateAdjustmentDrawer({
  open,
  onClose,
  warehouses,
  approvalEnabled,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  warehouses: { id: string; code: string; name: string }[];
  approvalEnabled: boolean;
  /** Called after the submit with what was saved; failed lines stay in the form. */
  onCreated: (created: CreatedAdjustment[], failed: number) => Promise<void> | void;
}) {
  const { t } = useLocale();
  const [warehouseId, setWarehouseId] = useState("");
  const [adjType, setAdjType] = useState<AdjustmentType>("CORRECTION");
  const [reason, setReason] = useState("");
  const [lines, setLines] = useState<Line[]>([]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [progress, setProgress] = useState<string | null>(null);

  useEffect(() => {
    if (!warehouseId && warehouses.length > 0) setWarehouseId(warehouses[0].id);
  }, [warehouseId, warehouses]);

  const picked = lines.filter((l) => l.picked);
  const excluded = useMemo(() => new Set(picked.map((l) => l.picked!.sku.toUpperCase())), [picked]);
  const busy = progress !== null;

  const typeOptions: [AdjustmentType, string][] = [
    ["CORRECTION", t("Koreksi Hitung (±)", "Count Correction (±)")],
    ["RECOUNT_GAIN", t("Surplus / Selisih Lebih (+)", "Surplus / Recount Gain (+)")],
    ["FOUND", t("Stok Ditemukan (+)", "Found Stock (+)")],
    ["RECOUNT_LOSS", t("Susut / Hilang (-)", "Shrinkage / Loss (-)")],
    ["DAMAGE", t("Rusak di Gudang (-)", "Warehouse Damage (-)")],
    ["EXPIRED_WRITEOFF", t("Penghapusan Stok (-)", "Inventory Write-Off (-)")],
  ];

  function addItem(item: InventoryLookupRow) {
    setFormError(null);
    setLines((prev) => (prev.length >= MAX_LINES ? prev : [...prev, { ...newLine(), picked: item, qtyText: String(systemQtyOf(item, warehouseId)) }]));
  }

  function updateLine(key: string, patch: Partial<Line>) {
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));
    setErrors((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
  }

  function reset() {
    setLines([]);
    setErrors({});
    setReason("");
    setFormError(null);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setFormError(null);
    if (picked.length === 0) return setFormError(t("Tambahkan minimal satu SKU.", "Add at least one SKU."));
    const bad = picked.find((l) => {
      const n = Number(l.qtyText);
      return l.qtyText.trim() === "" || !Number.isInteger(n) || n < 0;
    });
    if (bad) {
      return setFormError(
        t("Hasil hitung fisik {sku} harus angka bulat minimal 0.", "The physical count of {sku} must be a whole number of at least 0.", {
          sku: bad.picked!.sku,
        }),
      );
    }
    if (!reason.trim()) return setFormError(t("Alasan wajib diisi.", "A reason is required."));

    const created: CreatedAdjustment[] = [];
    const failed: Record<string, string> = {};
    for (let i = 0; i < picked.length; i++) {
      const line = picked[i];
      setProgress(t("Menyimpan {done}/{total}…", "Saving {done}/{total}…", { done: i + 1, total: picked.length }));
      try {
        created.push(
          await api<CreatedAdjustment>("/stock-adjustments", {
            method: "POST",
            body: {
              warehouse_id: warehouseId,
              sku: line.picked!.sku,
              adjustment_type: adjType,
              adjusted_qty: Number(line.qtyText),
              reason: reason.trim(),
            },
          }),
        );
      } catch (err) {
        failed[line.key] = errorMessage(err);
      }
    }
    setProgress(null);
    const failedCount = Object.keys(failed).length;
    await onCreated(created, failedCount);
    if (failedCount === 0) {
      reset();
      onClose();
    } else {
      // Saved lines leave the form; failed ones stay with their error.
      setLines((prev) => prev.filter((l) => failed[l.key]));
      setErrors(failed);
      setFormError(
        t("{n} SKU gagal disimpan. Periksa pesan di tiap baris.", "{n} SKUs could not be saved. Check the message on each line.", { n: failedCount }),
      );
    }
  }

  const totals = picked.reduce(
    (acc, l) => {
      const n = Number(l.qtyText);
      if (l.qtyText.trim() === "" || !Number.isInteger(n) || n < 0) return acc;
      const d = n - systemQtyOf(l.picked!, warehouseId);
      return { plus: acc.plus + Math.max(0, d), minus: acc.minus + Math.min(0, d), value: acc.value + d * (l.picked!.cost_price || 0) };
    },
    { plus: 0, minus: 0, value: 0 },
  );

  return (
    <DetailDrawer
      open={open}
      onClose={() => !busy && onClose()}
      title={t("Buat Pengajuan Stock Adjustment", "Create Stock Adjustment Request")}
      subtitle={
        approvalEnabled
          ? t(
              "Pengajuan tersimpan sebagai PENDING_APPROVAL hingga disetujui (dapat diatur di Settings > Approval)",
              "Requests are saved as PENDING_APPROVAL until approved (configurable in Settings > Approval)",
            )
          : t(
              "Approval dinonaktifkan: pengajuan langsung diposting ke Ledger & disinkronkan ke channel",
              "Approval is off: requests are posted to the Ledger right away & synced to the channels",
            )
      }
    >
      <form onSubmit={submit} className="space-y-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">{t("Gudang", "Warehouse")} *</label>
            <select
              required
              value={warehouseId}
              disabled={busy}
              onChange={(e) => {
                const id = e.target.value;
                setWarehouseId(id);
                // The counts were prefilled for the old warehouse.
                setLines((prev) => prev.map((l) => (l.picked ? { ...l, qtyText: String(systemQtyOf(l.picked, id)) } : l)));
              }}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {warehouses.length === 0 ? (
                <option value="">{t("Memuat gudang…", "Loading warehouses…")}</option>
              ) : (
                warehouses.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.code} — {w.name}
                  </option>
                ))
              )}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">{t("Tipe Penyesuaian", "Adjustment Type")}</label>
            <select
              value={adjType}
              disabled={busy}
              onChange={(e) => setAdjType(e.target.value as AdjustmentType)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              {typeOptions.map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </div>
        </div>

        <div>
          <div className="mb-1 flex items-center justify-between">
            <label className="block text-[12px] font-semibold text-[#0F172A]">{t("Cari / Masukkan Kode SKU", "Search / Enter SKU Code")} *</label>
            <span className="text-[11px] text-[#64748B]">
              {t("{n} SKU dipilih", "{n} SKUs picked", { n: picked.length })}
            </span>
          </div>
          {lines.length < MAX_LINES ? (
            <SkuAutocomplete warehouseId={warehouseId} excluded={excluded} onPick={addItem} autoFocus={open && lines.length === 0} />
          ) : (
            <p className="rounded-xl bg-[#FFFBEB] px-3 py-2 text-[12px] font-semibold text-[#B45309]">
              {t("Maksimal {n} SKU per pengajuan.", "Up to {n} SKUs per request.", { n: MAX_LINES })}
            </p>
          )}
          <p className="mt-1 text-[11px] text-[#64748B]">
            {t("Pilih SKU satu per satu; tiap SKU dibuat sebagai pengajuan terpisah.", "Pick SKUs one by one; each SKU becomes its own request.")}
          </p>
        </div>

        {picked.length > 0 && (
          <div className="space-y-2">
            {picked.map((l, idx) => {
              const item = l.picked!;
              const sys = systemQtyOf(item, warehouseId);
              const n = Number(l.qtyText);
              const valid = l.qtyText.trim() !== "" && Number.isInteger(n) && n >= 0;
              const delta = valid ? n - sys : null;
              return (
                <div
                  key={l.key}
                  className={cn("rounded-xl border bg-white p-2.5", errors[l.key] ? "border-[#FCA5A5] bg-[#FEF2F2]" : "border-[#E2E8F0]")}
                >
                  <div className="flex items-start gap-2.5">
                    <Thumb url={item.image_url} className="h-12 w-12" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-mono text-[12px] font-bold text-[#0F172A]">
                        <span className="mr-1 text-[#94A3B8]">{idx + 1}.</span>
                        {item.sku}
                      </p>
                      <p className="truncate text-[11.5px] text-[#475569]">
                        {item.product_name}
                        {item.variant && item.variant !== "Default" ? ` · ${item.variant}` : ""}
                      </p>
                      <p className="text-[10.5px] text-[#64748B]">
                        Reserved {formatNumber(item.reserved_stock)} · Available {formatNumber(item.available_stock)} · HPP {formatIDR(item.cost_price)}
                      </p>
                    </div>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => setLines((prev) => prev.filter((x) => x.key !== l.key))}
                      aria-label={t("Hapus {sku}", "Remove {sku}", { sku: item.sku })}
                      title={t("Hapus", "Remove")}
                      className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-[#94A3B8] hover:bg-[#FEF2F2] hover:text-[#DC2626]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-2 pl-[58px] text-[12px]">
                    <span className="text-[#64748B]">
                      {t("Sistem", "System")} <strong className="font-mono text-[#0F172A]">{formatNumber(sys)}</strong> →
                    </span>
                    <input
                      type="number"
                      min={0}
                      step={1}
                      value={l.qtyText}
                      disabled={busy}
                      onChange={(e) => updateLine(l.key, { qtyText: e.target.value })}
                      aria-label={t("Hasil hitung fisik {sku}", "Physical count of {sku}", { sku: item.sku })}
                      className="h-8 w-24 rounded-lg border border-[#CBD5E1] bg-white px-2 text-right font-mono text-[12.5px] focus:border-[#007AFF] focus:outline-none"
                    />
                    <span className="text-[#64748B]">pcs</span>
                    {delta !== null && (
                      <span
                        className={cn(
                          "ml-auto rounded-md px-1.5 py-0.5 font-mono text-[11.5px] font-bold",
                          delta > 0 ? "bg-[#ECFDF5] text-[#059669]" : delta < 0 ? "bg-[#FEF2F2] text-[#DC2626]" : "bg-[#F1F5F9] text-[#64748B]",
                        )}
                      >
                        {delta > 0 ? `+${formatNumber(delta)}` : formatNumber(delta)}
                      </span>
                    )}
                  </div>
                  {errors[l.key] && <p className="mt-1.5 pl-[58px] text-[11.5px] font-semibold text-[#B91C1C]">{errors[l.key]}</p>}
                </div>
              );
            })}
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2 text-[12px] text-[#475569]">
              <span>
                {t("Total perubahan", "Total change")}: <strong className="text-[#059669]">+{formatNumber(totals.plus)}</strong> /{" "}
                <strong className="text-[#DC2626]">{formatNumber(totals.minus)}</strong> unit
              </span>
              <span>
                {t("Dampak nilai", "Value impact")}: <strong className="text-[#0F172A]">{formatIDR(totals.value)}</strong>
              </span>
            </div>
            <button
              type="button"
              disabled={busy}
              onClick={() => setLines([])}
              className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-[#64748B] hover:text-[#DC2626]"
            >
              <X className="h-3 w-3" />
              {t("Kosongkan daftar", "Clear the list")}
            </button>
          </div>
        )}

        <div>
          <label className="mb-1 block text-[12px] font-semibold text-[#0F172A]">{t("Alasan & Bukti Investigasi", "Reason & Investigation Evidence")} *</label>
          <textarea
            required
            rows={3}
            value={reason}
            disabled={busy}
            onChange={(e) => setReason(e.target.value)}
            placeholder={t("Jelaskan penyebab selisih & nomor berita acara gudang…", "Explain the cause of the difference & the warehouse report number…")}
            className="w-full rounded-xl border border-[#CBD5E1] bg-white p-3 text-[13px]"
          />
          <p className="mt-0.5 text-[11px] text-[#64748B]">{t("Alasan ini dipakai untuk semua SKU di atas.", "This reason applies to every SKU above.")}</p>
        </div>

        {formError && <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 py-2 text-[12px] font-semibold text-[#B91C1C]">{formError}</p>}

        <button
          type="submit"
          disabled={busy || warehouses.length === 0 || picked.length === 0}
          className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:cursor-not-allowed disabled:opacity-50"
        >
          {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
          <span>
            {progress ??
              (approvalEnabled
                ? t("Kirim {n} SKU untuk Approval", "Send {n} SKUs for Approval", { n: picked.length })
                : t("Simpan & Posting {n} SKU ke Ledger", "Save & Post {n} SKUs to the Ledger", { n: picked.length }))}
          </span>
        </button>

        <p className="text-center text-[11.5px] text-[#64748B]">
          {t("Kebijakan persetujuan dapat diatur di", "The approval policy can be set in")}{" "}
          <Link href="/settings" className="font-semibold text-[#007AFF] hover:underline">
            Settings &gt; Approval
          </Link>
          .
        </p>
      </form>
    </DetailDrawer>
  );
}
