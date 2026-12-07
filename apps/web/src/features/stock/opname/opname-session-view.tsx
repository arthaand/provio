"use client";

import { useApprovalPolicy } from "@/features/settings/approval-api";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  CheckCircle2,
  Download,
  EyeOff,
  Loader2,
  RefreshCw,
  ScanLine,
  Send,
  Undo2,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import { useMemo, useRef, useState } from "react";
import { ConfirmDialog, EnterpriseKpiCard, EnterpriseStatusBadge } from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { escapeCsvCell } from "@/lib/utils/csv-sanitize";
import { cn, formatNumber } from "@/lib/utils/format";
import {
  formatDateTime,
  formatRupiah,
  signed,
  STATUS_LABEL,
  TYPE_LABEL,
  type OpnameDetail,
  type OpnameItem,
  type OpnameSummary,
} from "./types";

type Filter = "ALL" | "UNCOUNTED" | "COUNTED" | "VARIANCE";
type Dialog = "submit" | "approve" | "reject" | "cancel" | null;

const PAGE_SIZE = 100;

function systemOf(it: OpnameItem): number | null {
  return it.system_qty_at_count ?? it.system_qty;
}

function omit<T>(obj: Record<string, T>, key: string): Record<string, T> {
  const next = { ...obj };
  delete next[key];
  return next;
}

function csvCell(v: string | number | null): string {
  return escapeCsvCell(v);
}

export function OpnameSessionView({ id }: { id: string }) {
  const queryClient = useQueryClient();
  const canWrite = useCan("inventory:write");
  const canApprove = useCan("reconciliation:approve");
  const key = ["stock-opname", id];
  const query = useQuery({ queryKey: key, queryFn: () => api<OpnameDetail>(`/stock-opnames/${id}`) });
  const op = query.data;

  const [filter, setFilter] = useState<Filter>("ALL");
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState<Record<string, boolean>>({});
  const [rowError, setRowError] = useState<Record<string, string>>({});
  const [scanCode, setScanCode] = useState("");
  const [scanQty, setScanQty] = useState(1);
  const [scanBusy, setScanBusy] = useState(false);
  const [lastScan, setLastScan] = useState<{ tone: "ok" | "err"; text: string; itemId?: string } | null>(null);
  const [dialog, setDialog] = useState<Dialog>(null);
  const [busy, setBusy] = useState(false);
  const opnamePolicy = useApprovalPolicy("STOCK_OPNAME");
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);
  const inputs = useRef<Record<string, HTMLInputElement | null>>({});
  const scanRef = useRef<HTMLInputElement>(null);
  // Enter saves and moves focus; the blur that follows must not save twice.
  const inflight = useRef(new Set<string>());

  const counting = op?.status === "IN_PROGRESS" && canWrite;
  const hidden = op?.variance_hidden ?? true;
  const items = useMemo(() => op?.items ?? [], [op]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return items.filter((it) => {
      if (filter === "UNCOUNTED" && it.counted_qty !== null) return false;
      if (filter === "COUNTED" && it.counted_qty === null) return false;
      if (filter === "VARIANCE" && !(it.variance !== null && it.variance !== 0)) return false;
      if (!q) return true;
      return (
        it.sku.toLowerCase().includes(q) ||
        it.barcode.toLowerCase().includes(q) ||
        it.product_name.toLowerCase().includes(q) ||
        it.variant_name.toLowerCase().includes(q)
      );
    });
  }, [items, filter, search]);
  const pages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
  const currentPage = Math.min(page, pages);
  const visible = filtered.slice((currentPage - 1) * PAGE_SIZE, currentPage * PAGE_SIZE);

  const counted = items.filter((it) => it.counted_qty !== null).length;
  // Variance figures follow every saved count (not shown during a blind count).
  const stats = useMemo(() => {
    let surplus = 0,
      shortage = 0,
      varianceItems = 0,
      value = 0,
      missingCost = 0;
    for (const it of items) {
      if (!it.variance) continue;
      varianceItems++;
      if (it.variance > 0) surplus += it.variance;
      else shortage -= it.variance;
      value += it.variance * it.cost_price;
      if (it.cost_price === 0) missingCost++;
    }
    return { surplus, shortage, varianceItems, value, missingCost };
  }, [items]);
  const pct = items.length ? Math.round((counted / items.length) * 100) : 0;

  // Keeps the cached session in step with a saved or scanned item.
  function applyItem(item: OpnameItem) {
    queryClient.setQueryData<OpnameDetail>(key, (prev) => {
      if (!prev) return prev;
      const exists = prev.items.some((x) => x.id === item.id);
      const next = exists ? prev.items.map((x) => (x.id === item.id ? item : x)) : [...prev.items, item];
      return {
        ...prev,
        items: next,
        total_items: next.length,
        counted_items: next.filter((x) => x.counted_qty !== null).length,
      };
    });
  }

  async function saveCount(it: OpnameItem) {
    const raw = drafts[it.id];
    if (raw === undefined) return;
    const trimmed = raw.trim();
    const value = trimmed === "" ? null : Number(trimmed);
    if (value !== null && (!Number.isInteger(value) || value < 0)) {
      setRowError((e) => ({ ...e, [it.id]: "Isi bilangan bulat ≥ 0" }));
      return;
    }
    if (value === it.counted_qty) {
      setDrafts((d) => omit(d, it.id));
      return;
    }
    if (inflight.current.has(it.id)) return;
    inflight.current.add(it.id);
    setSaving((s) => ({ ...s, [it.id]: true }));
    setRowError((e) => omit(e, it.id));
    try {
      const saved = await api<OpnameItem>(`/stock-opnames/${id}/items/${it.id}`, {
        method: "PUT",
        body: { counted_qty: value, note: it.note },
      });
      applyItem(saved);
      setDrafts((d) => omit(d, it.id));
    } catch (err) {
      setRowError((e) => ({ ...e, [it.id]: errorMessage(err) }));
    } finally {
      inflight.current.delete(it.id);
      setSaving((v) => omit(v, it.id));
    }
  }

  function focusNext(index: number) {
    const next = visible[index + 1];
    if (next) inputs.current[next.id]?.focus();
  }

  async function scan(e: React.FormEvent) {
    e.preventDefault();
    const code = scanCode.trim();
    if (!code || scanBusy) return;
    setScanBusy(true);
    try {
      const res = await api<{ item: OpnameItem; added: boolean }>(`/stock-opnames/${id}/scan`, {
        method: "POST",
        body: { code, qty: scanQty },
      });
      applyItem(res.item);
      setLastScan({
        tone: "ok",
        itemId: res.item.id,
        text: `${res.item.sku} +${scanQty} → ${formatNumber(res.item.counted_qty ?? 0)}${
          res.added ? " · SKU ini belum ada di lembar hitung dan sudah ditambahkan" : ""
        }`,
      });
      setScanQty(1);
    } catch (err) {
      setLastScan({ tone: "err", text: `${code}: ${errorMessage(err)}` });
    } finally {
      setScanCode("");
      setScanBusy(false);
      scanRef.current?.focus();
    }
  }

  async function act(action: Exclude<Dialog, null>, note: string) {
    setBusy(true);
    try {
      const res = await api<OpnameSummary>(`/stock-opnames/${id}/${action}`, { method: "POST", body: { note } });
      setDialog(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: key }),
        queryClient.invalidateQueries({ queryKey: ["stock-opnames"] }),
        queryClient.invalidateQueries({ queryKey: ["inventory"] }),
      ]);
      const msg: Record<string, string> = {
        submit: "Hasil hitung diajukan. Selisih sekarang terlihat dan menunggu persetujuan.",
        approve: `Disetujui: selisih ${res.variance_items} SKU diposting ke ledger dan stok baru dikirim ke channel.`,
        reject: "Dikembalikan untuk hitung ulang.",
        cancel: "Sesi dibatalkan. Stok tidak berubah.",
      };
      setToast({ tone: "ok", msg: msg[action] });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  function downloadSheet() {
    if (!op) return;
    const header = ["SKU", "Barcode", "Produk", "Variasi", "Kategori"];
    if (!hidden) header.push("Stok sistem");
    header.push("Hasil hitung");
    if (!hidden) header.push("Selisih");
    header.push("Catatan");
    const lines = [header.join(",")];
    for (const it of items) {
      const row: (string | number | null)[] = [it.sku, it.barcode, it.product_name, it.variant_name, it.category];
      if (!hidden) row.push(systemOf(it));
      row.push(it.counted_qty);
      if (!hidden) row.push(it.variance);
      row.push(it.note);
      lines.push(row.map(csvCell).join(","));
    }
    const blob = new Blob(["﻿" + lines.join("\n")], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${op.opname_no}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }

  if (query.isLoading) {
    return (
      <p className="flex items-center gap-2 p-6 text-[13px] text-[#64748B]">
        <Loader2 className="h-4 w-4 animate-spin" /> Memuat lembar hitung…
      </p>
    );
  }
  if (query.isError || !op) {
    return (
      <div className="space-y-3 p-2">
        <Link href="/stock-opname" className="inline-flex items-center gap-1 text-[12.5px] font-semibold text-[#007AFF]">
          <ArrowLeft className="h-4 w-4" /> Stock Opname
        </Link>
        <p className="rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-[13px] text-[#991B1B]">
          Gagal memuat sesi: {errorMessage(query.error)}
        </p>
      </div>
    );
  }

  const uncounted = items.length - counted;

  return (
    <div className="space-y-5">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <Link href="/stock-opname" className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]">
            <ArrowLeft className="h-3.5 w-3.5" /> Stock Opname
          </Link>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <h1 className="font-mono text-[20px] font-extrabold text-[#0F172A]">{op.opname_no}</h1>
            <EnterpriseStatusBadge status={op.status} label={STATUS_LABEL[op.status]} />
            {op.blind_count && (
              <span className="inline-flex items-center gap-1 rounded-full bg-[#F1F5F9] px-2 py-0.5 text-[11px] font-semibold text-[#475569]">
                <EyeOff className="h-3 w-3" /> Hitung buta
              </span>
            )}
          </div>
          <p className="mt-0.5 text-[12.5px] text-[#64748B]">
            {TYPE_LABEL[op.opname_type]} · {op.warehouse_code} {op.warehouse_name}
            {op.category_filter ? ` · ${op.category_filter}` : ""} · dibuka {formatDateTime(op.started_at)}
            {op.created_by ? ` oleh ${op.created_by}` : ""}
          </p>
          {op.notes && <p className="mt-0.5 text-[12.5px] text-[#475569]">Catatan: {op.notes}</p>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={() => void query.refetch()}
            title="Muat ulang"
            aria-label="Muat ulang"
            className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#F8FAFC]"
          >
            <RefreshCw className={cn("h-4 w-4", query.isFetching && "animate-spin")} />
          </button>
          <button
            type="button"
            onClick={downloadSheet}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#E2E8F0] bg-white px-3 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            <Download className="h-4 w-4" /> Lembar hitung
          </button>
          {canWrite && (op.status === "IN_PROGRESS" || op.status === "PENDING_APPROVAL") && (
            <button
              type="button"
              onClick={() => setDialog("cancel")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FECACA] bg-white px-3 text-[12.5px] font-semibold text-[#B91C1C] hover:bg-[#FEF2F2]"
            >
              <XCircle className="h-4 w-4" /> Batalkan
            </button>
          )}
          {counting && (
            <button
              type="button"
              disabled={counted === 0}
              onClick={() => setDialog("submit")}
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              <Send className="h-4 w-4" /> {opnamePolicy.enabled ? "Ajukan persetujuan" : "Selesaikan & posting selisih"}
            </button>
          )}
          {op.status === "PENDING_APPROVAL" && canApprove && (
            <>
              <button
                type="button"
                onClick={() => setDialog("reject")}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#E2E8F0] bg-white px-3 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
              >
                <Undo2 className="h-4 w-4" /> Hitung ulang
              </button>
              <button
                type="button"
                onClick={() => setDialog("approve")}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#34C759] px-4 text-[12.5px] font-semibold text-white hover:bg-[#2DB14F]"
              >
                <CheckCircle2 className="h-4 w-4" /> Setujui & posting
              </button>
            </>
          )}
        </div>
      </div>

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{toast.msg}</span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {op.decision_note && (
        <p className="rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-4 py-2.5 text-[12.5px] text-[#334155]">
          <strong>
            {op.status === "COMPLETED" ? "Catatan persetujuan" : op.status === "CANCELLED" ? "Alasan pembatalan" : "Alasan hitung ulang"}:
          </strong>{" "}
          {op.decision_note}
          {op.status === "COMPLETED" && op.approved_by ? ` — ${op.approved_by}, ${formatDateTime(op.completed_at)}` : ""}
        </p>
      )}

      {/* Summary */}
      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard
          label="Progres hitung"
          value={`${pct}%`}
          subtext={`${formatNumber(counted)} dari ${formatNumber(items.length)} SKU`}
          tone={pct === 100 ? "emerald" : "blue"}
        />
        <EnterpriseKpiCard
          label="Selisih lebih"
          value={hidden ? "—" : `+${formatNumber(stats.surplus)}`}
          subtext={hidden ? "Terlihat setelah diajukan" : "unit ditemukan lebih"}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label="Selisih kurang"
          value={hidden ? "—" : `−${formatNumber(stats.shortage)}`}
          subtext={hidden ? "Terlihat setelah diajukan" : "unit hilang / kurang"}
          tone="red"
        />
        <EnterpriseKpiCard
          label="Nilai selisih (HPP)"
          value={hidden ? "—" : formatRupiah(stats.value)}
          subtext={
            hidden
              ? "Hitung buta"
              : stats.missingCost > 0
                ? `${formatNumber(stats.missingCost)} SKU berselisih tanpa HPP`
                : `${formatNumber(stats.varianceItems)} SKU berselisih`
          }
        />
      </div>

      {op.status === "PENDING_APPROVAL" && (
        <div className="rounded-2xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-3 text-[12.5px] text-[#92400E]">
          Persetujuan memposting selisih {formatNumber(stats.varianceItems)} SKU sebagai <code>STOCK_COUNT_ADJUSTMENT</code>{" "}
          ke stok saat ini, lalu mengirim stok baru ke channel. Selisih diukur terhadap stok sistem pada saat SKU dihitung,
          jadi pesanan yang keluar selama penghitungan tidak dihitung sebagai selisih.
          {uncounted > 0 && ` ${formatNumber(uncounted)} SKU tidak dihitung dan tidak disesuaikan.`}
        </div>
      )}

      {/* Scan bar */}
      {counting && (
        <form
          onSubmit={(e) => void scan(e)}
          className="flex flex-col gap-2 rounded-2xl border border-[#CCE4FF] bg-[#F5FAFF] p-3 sm:flex-row sm:items-center"
        >
          <div className="relative flex-1">
            <ScanLine className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#007AFF]" />
            <input
              ref={scanRef}
              value={scanCode}
              onChange={(e) => setScanCode(e.target.value)}
              placeholder="Scan barcode atau ketik SKU, lalu Enter"
              autoComplete="off"
              className="h-10 w-full rounded-xl border border-[#B3D7FF] bg-white pr-3 pl-9 font-mono text-[13px]"
            />
          </div>
          <label className="flex items-center gap-2 text-[12px] font-semibold text-[#334155]">
            Qty
            <input
              type="number"
              min={1}
              value={scanQty}
              onChange={(e) => setScanQty(Math.max(1, Number(e.target.value) || 1))}
              className="h-10 w-20 rounded-xl border border-[#B3D7FF] bg-white px-2 text-[13px]"
            />
          </label>
          <button
            type="submit"
            disabled={scanBusy || !scanCode.trim()}
            className="h-10 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            {scanBusy ? "Mencatat…" : "Tambah"}
          </button>
          {lastScan && (
            <p
              className={cn(
                "text-[12px] font-semibold sm:max-w-[40%]",
                lastScan.tone === "ok" ? "text-[#047857]" : "text-[#B91C1C]",
              )}
            >
              {lastScan.text}
            </p>
          )}
        </form>
      )}

      {/* Count sheet */}
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
        <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <div className="inline-flex flex-wrap rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] p-1">
            {(
              [
                { v: "ALL", label: `Semua (${formatNumber(items.length)})` },
                { v: "UNCOUNTED", label: `Belum dihitung (${formatNumber(uncounted)})` },
                { v: "COUNTED", label: `Sudah dihitung (${formatNumber(counted)})` },
                ...(hidden ? [] : [{ v: "VARIANCE", label: `Selisih (${formatNumber(stats.varianceItems)})` }]),
              ] as { v: Filter; label: string }[]
            ).map((t) => (
              <button
                key={t.v}
                type="button"
                onClick={() => {
                  setFilter(t.v);
                  setPage(1);
                }}
                className={cn(
                  "rounded-lg px-3 py-1.5 text-[12px] font-semibold",
                  filter === t.v ? "bg-[#007AFF] text-white" : "text-[#475569] hover:text-[#0F172A]",
                )}
              >
                {t.label}
              </button>
            ))}
          </div>
          <input
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            placeholder="Cari SKU, barcode, produk…"
            className="h-9 w-full rounded-xl border border-[#DCE3EE] px-3 text-[12.5px] sm:w-64"
          />
        </div>

        <div className="overflow-x-auto">
          <table className="w-full min-w-[820px] text-[12.5px]">
            <thead>
              <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                <th className="py-2 pr-3 font-semibold">SKU & produk</th>
                {!hidden && <th className="py-2 pr-3 text-right font-semibold">Stok sistem</th>}
                <th className="py-2 pr-3 text-right font-semibold">Hasil hitung</th>
                {!hidden && <th className="py-2 pr-3 text-right font-semibold">Selisih</th>}
                {!hidden && <th className="py-2 pr-3 text-right font-semibold">Nilai</th>}
                {op.status === "COMPLETED" && <th className="py-2 pr-3 text-right font-semibold">Diposting</th>}
                <th className="py-2 font-semibold">Dihitung</th>
              </tr>
            </thead>
            <tbody>
              {visible.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-8 text-center text-[12.5px] text-[#94A3B8]">
                    Tidak ada SKU untuk filter ini.
                  </td>
                </tr>
              ) : (
                visible.map((it, idx) => {
                  const draft = drafts[it.id];
                  const sys = systemOf(it);
                  const variance = it.variance;
                  return (
                    <tr
                      key={it.id}
                      className={cn(
                        "border-b border-[#F1F5F9] last:border-0",
                        lastScan?.itemId === it.id && "bg-[#F0F7FF]",
                        variance !== null && variance !== 0 && !hidden && "bg-[#FFFBEB]/60",
                      )}
                    >
                      <td className="py-2 pr-3">
                        <p className="font-mono font-bold text-[#0F172A]">{it.sku}</p>
                        <p className="max-w-[360px] truncate text-[11.5px] text-[#64748B]" title={it.product_name}>
                          {it.product_name}
                          {it.variant_name ? ` · ${it.variant_name}` : ""}
                          {it.barcode ? ` · ${it.barcode}` : ""}
                        </p>
                      </td>
                      {!hidden && (
                        <td className="py-2 pr-3 text-right text-[#475569]">
                          {sys === null ? "—" : formatNumber(sys)}
                          {it.system_qty_at_count !== null && it.system_qty !== null && it.system_qty_at_count !== it.system_qty && (
                            <span className="block text-[10.5px] text-[#94A3B8]" title="Stok saat sesi dibuka">
                              awal {formatNumber(it.system_qty)}
                            </span>
                          )}
                        </td>
                      )}
                      <td className="py-2 pr-3 text-right">
                        {counting ? (
                          <div className="inline-flex flex-col items-end">
                            <div className="inline-flex items-center gap-1.5">
                              {saving[it.id] && <Loader2 className="h-3.5 w-3.5 animate-spin text-[#94A3B8]" />}
                              <input
                                ref={(el) => {
                                  inputs.current[it.id] = el;
                                }}
                                inputMode="numeric"
                                aria-label={`Hasil hitung ${it.sku}`}
                                value={draft ?? (it.counted_qty === null ? "" : String(it.counted_qty))}
                                placeholder="—"
                                onChange={(e) => setDrafts((d) => ({ ...d, [it.id]: e.target.value.replace(/[^\d]/g, "") }))}
                                onBlur={() => void saveCount(it)}
                                onKeyDown={(e) => {
                                  if (e.key === "Enter") {
                                    e.preventDefault();
                                    void saveCount(it);
                                    focusNext(idx);
                                  }
                                }}
                                className={cn(
                                  "h-8 w-24 rounded-lg border px-2 text-right font-semibold",
                                  rowError[it.id]
                                    ? "border-[#FCA5A5] bg-[#FEF2F2]"
                                    : it.counted_qty !== null && draft === undefined
                                      ? "border-[#BBF7D0] bg-[#F0FDF4]"
                                      : "border-[#CBD5E1]",
                                )}
                              />
                            </div>
                            {rowError[it.id] && <span className="text-[10.5px] text-[#B91C1C]">{rowError[it.id]}</span>}
                          </div>
                        ) : (
                          <span className="font-semibold text-[#0F172A]">
                            {it.counted_qty === null ? "—" : formatNumber(it.counted_qty)}
                          </span>
                        )}
                      </td>
                      {!hidden && (
                        <td
                          className={cn(
                            "py-2 pr-3 text-right font-bold",
                            variance === null || variance === 0
                              ? "text-[#94A3B8]"
                              : variance > 0
                                ? "text-[#059669]"
                                : "text-[#DC2626]",
                          )}
                        >
                          {variance === null ? "—" : variance === 0 ? "0" : signed(variance)}
                        </td>
                      )}
                      {!hidden && (
                        <td className="py-2 pr-3 text-right text-[12px] text-[#475569]">
                          {variance && it.cost_price > 0 ? formatRupiah(variance * it.cost_price) : "—"}
                        </td>
                      )}
                      {op.status === "COMPLETED" && (
                        <td className="py-2 pr-3 text-right text-[12px] font-semibold text-[#334155]">
                          {it.adjusted_qty === null ? "—" : it.adjusted_qty === 0 ? "0" : signed(it.adjusted_qty)}
                        </td>
                      )}
                      <td className="py-2 text-[11.5px] text-[#64748B]">
                        {it.counted_at ? (
                          <>
                            {formatDateTime(it.counted_at)}
                            {it.counted_by ? <span className="block text-[10.5px]">{it.counted_by}</span> : null}
                          </>
                        ) : (
                          "—"
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {pages > 1 && (
          <div className="mt-3 flex items-center justify-between text-[12px] text-[#64748B]">
            <span>
              {formatNumber((currentPage - 1) * PAGE_SIZE + 1)}–{formatNumber(Math.min(currentPage * PAGE_SIZE, filtered.length))} dari{" "}
              {formatNumber(filtered.length)} SKU
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={currentPage <= 1}
                onClick={() => setPage(currentPage - 1)}
                className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
              >
                Sebelumnya
              </button>
              <span className="font-mono">
                {currentPage} / {pages}
              </span>
              <button
                type="button"
                disabled={currentPage >= pages}
                onClick={() => setPage(currentPage + 1)}
                className="rounded-lg border border-[#DCE3EE] px-2.5 py-1 font-semibold disabled:opacity-40"
              >
                Berikutnya
              </button>
            </div>
          </div>
        )}
      </div>

      <ConfirmDialog
        open={dialog === "submit"}
        onClose={() => !busy && setDialog(null)}
        onConfirm={(note) => void act("submit", note)}
        title={opnamePolicy.enabled ? "Ajukan hasil hitung?" : "Selesaikan & posting selisih?"}
        description={
          (uncounted > 0 ? `${formatNumber(uncounted)} SKU belum dihitung dan tidak akan disesuaikan. ` : "Semua SKU sudah dihitung. ") +
          (opnamePolicy.enabled
            ? opnamePolicy.separate_approver
              ? "Setelah diajukan, penghitungan dikunci sampai disetujui user lain atau dikembalikan."
              : "Setelah diajukan, penghitungan dikunci sampai disetujui atau dikembalikan."
            : "Approval stock opname tidak diwajibkan (Settings), jadi selisih langsung diposting ke stok dan dikirim ke channel.")
        }
        confirmLabel={busy ? "Memproses…" : opnamePolicy.enabled ? "Ajukan" : "Selesaikan"}
      />
      <ConfirmDialog
        open={dialog === "approve"}
        onClose={() => !busy && setDialog(null)}
        onConfirm={(note) => void act("approve", note)}
        title="Setujui & posting selisih?"
        description={`Selisih ${formatNumber(stats.varianceItems)} SKU (+${formatNumber(stats.surplus)} / −${formatNumber(stats.shortage)} unit) diposting ke ledger dan stok baru dikirim ke channel. Tidak bisa dibatalkan; koreksi berikutnya lewat opname baru atau stock adjustment.`}
        confirmLabel={busy ? "Memposting…" : "Setujui"}
      />
      <ConfirmDialog
        open={dialog === "reject"}
        onClose={() => !busy && setDialog(null)}
        onConfirm={(note) => void act("reject", note)}
        title="Kembalikan untuk hitung ulang?"
        description="Sesi dibuka lagi untuk dihitung. Stok tidak berubah."
        confirmLabel={busy ? "Menyimpan…" : "Kembalikan"}
        requireNote
        notePlaceholder="Contoh: rak B3 dihitung ulang, selisih terlalu besar"
      />
      <ConfirmDialog
        open={dialog === "cancel"}
        onClose={() => !busy && setDialog(null)}
        onConfirm={(note) => void act("cancel", note)}
        title="Batalkan sesi opname?"
        description="Hasil hitung disimpan untuk arsip, tetapi stok tidak diubah."
        confirmLabel={busy ? "Membatalkan…" : "Batalkan sesi"}
        tone="danger"
        requireNote
        notePlaceholder="Alasan pembatalan"
      />
    </div>
  );
}
