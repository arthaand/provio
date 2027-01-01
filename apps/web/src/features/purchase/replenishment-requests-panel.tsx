"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  CheckSquare,
  Eye,
  Layers,
  Package,
  Search,
  Sparkles,
  X,
  XCircle,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { PROFIT_IMPACT_HELP, ProfitImpact } from "@/features/demand/profit-priority";
import type { ProcureReplenishmentItem, ProcureReplenishmentRequest } from "@/features/demand/types";
import { ProductThumb } from "@/features/purchase/ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { formatIDR } from "@/lib/enterprise/mock-data";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";
import { StackTableWrap } from "@/components/ui/stack-table-wrap";

type StatusTab = "PENDING_PROCURE_REVIEW" | "CONVERTED_TO_PO" | "REJECTED";

const REJECT_PRESETS = [
  "Stok fisik di gudang masih mencukupi",
  "Supplier sedang kosong / lead time tertunda",
  "Menunggu negosiasi ulang harga beli supplier",
  "Duplikat request pengadaan sebelumnya",
];

function formatDateTimeWIB(iso: string): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function ReplenishmentRequestsPanel({ compact = false }: { compact?: boolean }) {
  const queryClient = useQueryClient();
  const canWrite = useCan("inventory:write");
  const { selectedStoreScope, activeStore } = useSellerStores();

  const [statusTab, setStatusTab] = useState<StatusTab>("PENDING_PROCURE_REVIEW");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [detailReq, setDetailReq] = useState<ProcureReplenishmentRequest | null>(null);
  const [popupSearch, setPopupSearch] = useState("");
  const [rejectTargetReqs, setRejectTargetReqs] = useState<ProcureReplenishmentRequest[]>([]);
  const [rejectReason, setRejectReason] = useState("");
  const [feedback, setFeedback] = useState<{ tone: "ok" | "err"; text: string } | null>(null);

  const storeQueryParam =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : undefined;

  const replQuery = useQuery({
    queryKey: ["procure-demand-replenishments", statusTab, selectedStoreScope],
    queryFn: () =>
      api<{
        requests: ProcureReplenishmentRequest[];
        replenishments: ProcureReplenishmentItem[];
      }>("/demand/replenishments", {
        query: { status: statusTab, store_id: storeQueryParam },
      }),
    enabled: selectedStoreScope !== "NONE",
  });

  // Keep pending count visible on badge even when inspecting Converted / Rejected tabs
  const pendingCountQuery = useQuery({
    queryKey: ["procure-demand-replenishments", "PENDING_PROCURE_REVIEW", selectedStoreScope],
    queryFn: () =>
      api<{
        requests: ProcureReplenishmentRequest[];
        replenishments: ProcureReplenishmentItem[];
      }>("/demand/replenishments", {
        query: { status: "PENDING_PROCURE_REVIEW", store_id: storeQueryParam },
      }),
    enabled: statusTab !== "PENDING_PROCURE_REVIEW" && selectedStoreScope !== "NONE",
  });

  const requests = useMemo(() => replQuery.data?.requests ?? [], [replQuery.data?.requests]);
  const pendingRequests = useMemo(
    () => (statusTab === "PENDING_PROCURE_REVIEW" ? requests : (pendingCountQuery.data?.requests ?? [])),
    [statusTab, requests, pendingCountQuery.data?.requests],
  );

  // Keep selection synced with currently available pending requests
  useEffect(() => {
    if (statusTab !== "PENDING_PROCURE_REVIEW") {
      setSelectedIds((prev) => (prev.length === 0 ? prev : []));
      return;
    }
    const valid = new Set(requests.map((r) => r.request_id));
    setSelectedIds((prev) => {
      const next = prev.filter((id) => valid.has(id));
      return next.length === prev.length ? prev : next;
    });
  }, [statusTab, requests]);

  // Close modals on Escape key
  useEffect(() => {
    if (!detailReq && rejectTargetReqs.length === 0) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (rejectTargetReqs.length > 0) {
          setRejectTargetReqs([]);
        } else {
          setDetailReq(null);
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [detailReq, rejectTargetReqs.length]);

  const rejectMut = useMutation({
    mutationFn: (payload: { requestIds: string[]; reason: string }) =>
      api<{ rejected_count: number }>("/demand/replenishments/reject", {
        method: "POST",
        body: {
          request_ids: payload.requestIds,
          reason: payload.reason,
        },
      }),
    onSuccess: (res, vars) => {
      setFeedback({
        tone: "ok",
        text: `${vars.requestIds.length} request rekomendasi (${formatNumber(res.rejected_count)} SKU) berhasil di-reject.`,
      });
      setSelectedIds((prev) => prev.filter((id) => !vars.requestIds.includes(id)));
      if (detailReq && vars.requestIds.includes(detailReq.request_id)) {
        setDetailReq(null);
      }
      setRejectTargetReqs([]);
      setRejectReason("");
      queryClient.invalidateQueries({ queryKey: ["procure-demand-replenishments"] });
      queryClient.invalidateQueries({ queryKey: ["PROVIO-demand-report"] });
    },
    onError: (err) => {
      setFeedback({ tone: "err", text: errorMessage(err) });
    },
  });

  const allPendingSelected =
    statusTab === "PENDING_PROCURE_REVIEW" &&
    requests.length > 0 &&
    requests.every((r) => selectedIds.includes(r.request_id));

  const selectedRequests = useMemo(
    () => requests.filter((r) => selectedIds.includes(r.request_id)),
    [requests, selectedIds],
  );

  const selectedSummary = useMemo(() => {
    const skuMap = new Set<string>();
    let units = 0;
    let amount = 0;
    for (const r of selectedRequests) {
      units += r.total_recommended_qty;
      amount += r.total_estimated_amount;
      for (const it of r.items) {
        skuMap.add(it.variant_id);
      }
    }
    return {
      reqCount: selectedRequests.length,
      uniqueSkuCount: skuMap.size,
      units,
      amount,
    };
  }, [selectedRequests]);

  const filteredPopupItems = useMemo(() => {
    if (!detailReq) return [];
    const q = popupSearch.trim().toLowerCase();
    if (!q) return detailReq.items;
    return detailReq.items.filter(
      (it) =>
        it.sku.toLowerCase().includes(q) ||
        it.product_name.toLowerCase().includes(q) ||
        (it.variant_name ?? "").toLowerCase().includes(q) ||
        it.recommendation_code.toLowerCase().includes(q),
    );
  }, [detailReq, popupSearch]);

  function toggleRow(reqId: string) {
    setSelectedIds((prev) => (prev.includes(reqId) ? prev.filter((x) => x !== reqId) : [...prev, reqId]));
  }

  function toggleSelectAll() {
    if (allPendingSelected) {
      setSelectedIds([]);
    } else {
      setSelectedIds(requests.map((r) => r.request_id));
    }
  }

  function openRejectModal(targets: ProcureReplenishmentRequest[]) {
    setRejectReason("");
    setRejectTargetReqs(targets);
  }

  // Hide panel completely only when there are zero pending requests AND user hasn't switched tabs or triggered feedback
  if (
    statusTab === "PENDING_PROCURE_REVIEW" &&
    !replQuery.isLoading &&
    requests.length === 0 &&
    !feedback
  ) {
    return null;
  }

  const buildPoHref = (reqIds: string[]) =>
    `/purchase/orders/new?from=demand&requests=${encodeURIComponent(reqIds.join(","))}`;

  return (
    <section className="rounded-2xl border border-[#CCE4FF] bg-white p-5 shadow-2xs">
      {/* Header & Multi-Select Toolbar */}
      <div className="mb-3.5 flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <div className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#007AFF]/10 text-[#007AFF]">
            <Sparkles className="h-4 w-4" />
          </div>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-[14.5px] font-bold text-[#0B132B]">
                Rekomendasi Replenishment dari PROViO Inventory · Demand Engine ({pendingRequests.length} Request)
              </h2>
            </div>
            <p className="text-[11.5px] text-[#64748B]">
              Satu baris mewakili 1 request pengiriman dari Demand Engine. Klik <strong>Kode</strong> untuk melihat daftar SKU, centang satu atau beberapa rekomendasi untuk digabung ke Purchase Order, atau klik <strong>Reject</strong>. Diurutkan dari dampak profit terbesar.
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Status Filter Tabs */}
          <div className="inline-flex rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] p-0.5 text-[11.5px] font-semibold">
            <button
              type="button"
              onClick={() => setStatusTab("PENDING_PROCURE_REVIEW")}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                statusTab === "PENDING_PROCURE_REVIEW"
                  ? "bg-white text-[#007AFF] shadow-2xs"
                  : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              Menunggu ({pendingRequests.length})
            </button>
            <button
              type="button"
              onClick={() => setStatusTab("CONVERTED_TO_PO")}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                statusTab === "CONVERTED_TO_PO"
                  ? "bg-white text-[#059669] shadow-2xs"
                  : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              Sudah Jadi PO
            </button>
            <button
              type="button"
              onClick={() => setStatusTab("REJECTED")}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                statusTab === "REJECTED"
                  ? "bg-white text-[#DC2626] shadow-2xs"
                  : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              Rejected
            </button>
          </div>

          {canWrite && statusTab === "PENDING_PROCURE_REVIEW" && requests.length > 0 && (
            <>
              {selectedSummary.reqCount > 0 ? (
                <>
                  <button
                    type="button"
                    onClick={() => openRejectModal(selectedRequests)}
                    className="inline-flex h-8.5 items-center gap-1.5 rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3 text-[12px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
                  >
                    <XCircle className="h-3.5 w-3.5" />
                    <span>Reject ({selectedSummary.reqCount})</span>
                  </button>
                  <a
                    href={buildPoHref(selectedIds)}
                    className="inline-flex h-8.5 items-center gap-1.5 rounded-xl bg-[#007AFF] px-3.5 text-[12px] font-semibold text-white shadow-2xs hover:bg-[#0062CC]"
                  >
                    <span>
                      Buat PO ({selectedSummary.reqCount} Request · {selectedSummary.uniqueSkuCount} SKU)
                    </span>
                    <ArrowRight className="h-3.5 w-3.5" />
                  </a>
                </>
              ) : (
                <button
                  type="button"
                  onClick={toggleSelectAll}
                  className="inline-flex h-8.5 items-center gap-1.5 rounded-xl border border-[#B3D7FF] bg-[#F0F7FF] px-3 text-[12px] font-semibold text-[#007AFF] hover:bg-[#E0EFFF]"
                >
                  <CheckSquare className="h-3.5 w-3.5" />
                  <span>Pilih Semua ({requests.length})</span>
                </button>
              )}
            </>
          )}
        </div>
      </div>

      {/* Feedback Banner */}
      {feedback && (
        <div
          className={cn(
            "mb-3 flex items-center justify-between rounded-xl border px-3.5 py-2 text-[12.5px] font-medium",
            feedback.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span>{feedback.text}</span>
          <button type="button" onClick={() => setFeedback(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {/* Multi-Select Summary Strip */}
      {canWrite && statusTab === "PENDING_PROCURE_REVIEW" && selectedSummary.reqCount > 0 && (
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[#BFDBFE] bg-[#EFF6FF] px-3.5 py-2 text-[12px] text-[#1E3A8A]">
          <div>
            <strong>{selectedSummary.reqCount} Request</strong> dipilih ·{" "}
            <strong>{formatNumber(selectedSummary.uniqueSkuCount)} SKU unik</strong> · Total order{" "}
            <strong>+{formatNumber(selectedSummary.units)} unit</strong> · Estimasi nilai{" "}
            <strong>{formatIDR(selectedSummary.amount)}</strong>
          </div>
          <button
            type="button"
            onClick={() => setSelectedIds([])}
            className="text-[11.5px] font-semibold text-[#007AFF] hover:underline"
          >
            Reset Pilihan
          </button>
        </div>
      )}

      {/* Summary Table (1 Row = 1 Request) */}
      <StackTableWrap className="overflow-x-auto rounded-xl border border-[#E6ECF5]">
        <table className="w-full text-left text-[12px]">
          <thead>
            <tr className="border-b border-[#E6ECF5] bg-[#F8FAFC] text-[11px] font-bold text-[#64748B] uppercase">
              {canWrite && statusTab === "PENDING_PROCURE_REVIEW" && (
                <th className="w-10 py-2.5 pl-3.5 pr-2">
                  <input
                    type="checkbox"
                    checked={allPendingSelected}
                    onChange={toggleSelectAll}
                    aria-label="Pilih semua request rekomendasi"
                    className="h-4 w-4 cursor-pointer rounded border-[#CBD5E1] text-[#007AFF] focus:ring-[#007AFF]"
                  />
                </th>
              )}
              <th className="py-2.5 pl-3 pr-3">Kode Request</th>
              <th className="py-2.5 pr-3">Ringkasan Produk & Waktu</th>
              {!compact && <th className="py-2.5 pr-3">Store / Gudang / Supplier</th>}
              <th className="py-2.5 pr-3" title={PROFIT_IMPACT_HELP}>Prioritas Profit</th>
              <th className="py-2.5 pr-3 text-right">Cakupan SKU</th>
              <th className="py-2.5 pr-3 text-right">Total Qty Order</th>
              <th className="py-2.5 pr-3 text-right">Est. Nilai PO</th>
              <th className="py-2.5 pr-3 text-right">
                {statusTab === "CONVERTED_TO_PO"
                  ? "No. PO"
                  : statusTab === "REJECTED"
                    ? "Alasan Reject"
                    : "Batas Order"}
              </th>
              <th className="py-2.5 pr-3.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F1F5F9]">
            {replQuery.isLoading ? (
              <tr>
                <td colSpan={10} className="py-8 text-center text-[12.5px] text-[#64748B]">
                  Memuat daftar request rekomendasi...
                </td>
              </tr>
            ) : requests.length === 0 ? (
              <tr>
                <td colSpan={10} className="py-8 text-center text-[12.5px] text-[#64748B]">
                  Tidak ada request rekomendasi pada status ini.
                </td>
              </tr>
            ) : (
              requests.map((r) => {
                const checked = selectedIds.includes(r.request_id);
                const extraProducts = Math.max(0, r.product_count - 1);
                return (
                  <tr
                    key={`${r.request_id}-${r.status}`}
                    className={cn(
                      "transition-colors hover:bg-[#F8FAFC]",
                      checked && "bg-[#F0F7FF]/70",
                    )}
                  >
                    {canWrite && statusTab === "PENDING_PROCURE_REVIEW" && (
                      <td className="py-2.5 pl-3.5 pr-2 align-middle">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleRow(r.request_id)}
                          aria-label={`Pilih request ${r.request_code}`}
                          className="h-4 w-4 cursor-pointer rounded border-[#CBD5E1] text-[#007AFF] focus:ring-[#007AFF]"
                        />
                      </td>
                    )}
                    <td className="py-2.5 pl-3 pr-3 align-middle">
                      <button
                        type="button"
                        onClick={() => {
                          setPopupSearch("");
                          setDetailReq(r);
                        }}
                        title="Klik untuk melihat seluruh SKU pada request ini"
                        className="group inline-flex items-center gap-1.5 rounded-lg border border-[#B3D7FF] bg-[#F0F7FF] px-2.5 py-1 font-mono text-[11.5px] font-bold text-[#007AFF] transition hover:border-[#007AFF] hover:bg-[#007AFF] hover:text-white"
                      >
                        <Layers className="h-3.5 w-3.5 shrink-0" />
                        <span className="underline decoration-dotted underline-offset-2 group-hover:no-underline">
                          {r.request_code}
                        </span>
                      </button>
                    </td>
                    <td className="py-2.5 pr-3 align-middle">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="max-w-[280px] truncate font-semibold text-[#0F172A]">
                          {r.primary_product_name}
                        </span>
                        {extraProducts > 0 && (
                          <span className="rounded-md bg-[#F1F5F9] px-1.5 py-0.5 text-[10.5px] font-bold text-[#475569]">
                            +{extraProducts} produk lain
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 text-[11px] text-[#64748B]">
                        {formatDateTimeWIB(r.created_at)}
                        {r.created_by_email ? ` · oleh ${r.created_by_email}` : ""}
                      </p>
                    </td>
                    {!compact && (
                      <td className="py-2.5 pr-3 align-middle text-[#475569]">
                        <p className="font-medium text-[#1E293B]">
                          {r.store_name || "Semua Store"} · {r.warehouse_name || "Gudang Utama"}
                        </p>
                        <p className="text-[11px] text-[#64748B]">
                          {r.supplier_name || "Belum Ditentukan"} (Lead Time {r.max_lead_time_days}h)
                        </p>
                      </td>
                    )}
                    <td className="py-2.5 pr-3 align-middle">
                      <ProfitImpact
                        priority={r.profit_priority}
                        impact={r.profit_impact}
                        note={[
                          r.high_priority_skus > 0 && `${formatNumber(r.high_priority_skus)} SKU tinggi`,
                          r.unknown_profit_skus > 0 && `${formatNumber(r.unknown_profit_skus)} tanpa HPP`,
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                        muted="text-[#64748B]"
                      />
                    </td>
                    <td className="py-2.5 pr-3 text-right align-middle tabular-nums">
                      <button
                        type="button"
                        onClick={() => {
                          setPopupSearch("");
                          setDetailReq(r);
                        }}
                        className="inline-flex items-center gap-1 font-bold text-[#0F172A] hover:text-[#007AFF] hover:underline"
                      >
                        <span>{formatNumber(r.sku_count)} SKU</span>
                        <Eye className="h-3 w-3 text-[#64748B]" />
                      </button>
                      <p className="text-[10.5px] text-[#64748B]">
                        Stok {formatNumber(r.total_available_stock)} / ROP {formatNumber(r.total_reorder_point)}
                      </p>
                    </td>
                    <td className="py-2.5 pr-3 text-right align-middle font-extrabold text-[#007AFF] tabular-nums">
                      +{formatNumber(r.total_recommended_qty)} unit
                    </td>
                    <td className="py-2.5 pr-3 text-right align-middle font-bold text-[#0F172A] tabular-nums">
                      {formatIDR(r.total_estimated_amount)}
                    </td>
                    <td className="py-2.5 pr-3 text-right align-middle">
                      {statusTab === "CONVERTED_TO_PO" ? (
                        <span className="inline-flex rounded-md bg-[#ECFDF5] px-2 py-0.5 font-mono text-[11px] font-bold text-[#059669]">
                          {r.po_number || "CONVERTED"}
                        </span>
                      ) : statusTab === "REJECTED" ? (
                        <span
                          className="inline-block max-w-[190px] truncate text-[11px] font-medium text-[#DC2626]"
                          title={r.rejected_reason}
                        >
                          {r.rejected_reason || "Ditolak"}
                        </span>
                      ) : (
                        <span className="font-semibold text-[#B45309]">
                          {r.earliest_required_date || "-"}
                        </span>
                      )}
                    </td>
                    <td className="py-2.5 pr-3.5 text-right align-middle">
                      <div className="inline-flex items-center justify-end gap-1.5">
                        {canWrite && r.status === "PENDING_PROCURE_REVIEW" ? (
                          <>
                            <a
                              href={buildPoHref([r.request_id])}
                              className="inline-flex items-center gap-1 rounded-lg bg-[#007AFF] px-2.5 py-1 text-[11.5px] font-semibold text-white hover:bg-[#0062CC]"
                            >
                              <span>Buat PO</span>
                              <ArrowRight className="h-3 w-3" />
                            </a>
                            <button
                              type="button"
                              onClick={() => openRejectModal([r])}
                              className="inline-flex items-center gap-1 rounded-lg border border-[#FECACA] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#DC2626] hover:bg-[#FEF2F2]"
                            >
                              <XCircle className="h-3 w-3" />
                              <span>Reject</span>
                            </button>
                          </>
                        ) : (
                          <button
                            type="button"
                            onClick={() => {
                              setPopupSearch("");
                              setDetailReq(r);
                            }}
                            className="inline-flex items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
                          >
                            <Eye className="h-3 w-3" />
                            <span>Lihat SKU</span>
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </StackTableWrap>

      {/* ===================================================================== */}
      {/* POPUP MODAL: DAFTAR SKU DALAM 1 REQUEST (KLIK KODE)                   */}
      {/* ===================================================================== */}
      {detailReq && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
          onClick={() => setDetailReq(null)}
        >
          <div
            className="flex max-h-[88vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-[#DCE3EE] bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            {/* Modal Header */}
            <div className="flex items-start justify-between gap-4 border-b border-[#E6ECF5] bg-[#F8FAFF] px-5 py-4">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex items-center gap-1.5 rounded-lg bg-[#007AFF] px-2.5 py-0.5 font-mono text-[12px] font-bold text-white">
                    <Package className="h-3.5 w-3.5" />
                    {detailReq.request_code}
                  </span>
                  <span
                    className={cn(
                      "rounded-full px-2.5 py-0.5 text-[10.5px] font-bold uppercase",
                      detailReq.status === "PENDING_PROCURE_REVIEW"
                        ? "bg-[#EFF6FF] text-[#007AFF]"
                        : detailReq.status === "CONVERTED_TO_PO"
                          ? "bg-[#ECFDF5] text-[#059669]"
                          : "bg-[#FEF2F2] text-[#DC2626]",
                    )}
                  >
                    {detailReq.status === "PENDING_PROCURE_REVIEW"
                      ? "Menunggu Review Procure"
                      : detailReq.status === "CONVERTED_TO_PO"
                        ? `Sudah Jadi PO (${detailReq.po_number || "-"})`
                        : "Rejected"}
                  </span>
                  <span className="text-[11.5px] text-[#64748B]">
                    Dibuat {formatDateTimeWIB(detailReq.created_at)}
                  </span>
                </div>
                <p className="mt-1.5 text-[12.5px] text-[#334155]">
                  <strong>{formatNumber(detailReq.sku_count)} SKU</strong> ({formatNumber(detailReq.product_count)} produk) ·{" "}
                  Gudang <strong>{detailReq.warehouse_name}</strong> · Supplier{" "}
                  <strong>{detailReq.supplier_name}</strong> (Lead Time {detailReq.max_lead_time_days} hari) · Total Order{" "}
                  <strong className="text-[#007AFF]">+{formatNumber(detailReq.total_recommended_qty)} unit</strong> · Est. Nilai{" "}
                  <strong>{formatIDR(detailReq.total_estimated_amount)}</strong>
                </p>
                {detailReq.rejected_reason && (
                  <p className="mt-1 text-[11.5px] font-semibold text-[#DC2626]">
                    Alasan Reject: {detailReq.rejected_reason}
                  </p>
                )}
              </div>
              <button
                type="button"
                onClick={() => setDetailReq(null)}
                className="rounded-lg p-1.5 text-[#64748B] hover:bg-[#E2E8F0]/60 hover:text-[#0F172A]"
                aria-label="Tutup popup"
              >
                <X className="h-5 w-5" />
              </button>
            </div>

            {/* Search bar inside popup */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#F1F5F9] px-5 py-3">
              <div className="relative w-full max-w-sm">
                <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[#94A3B8]" />
                <input
                  type="text"
                  value={popupSearch}
                  onChange={(e) => setPopupSearch(e.target.value)}
                  placeholder="Cari SKU, produk, atau variasi..."
                  className="h-8.5 w-full rounded-xl border border-[#DCE3EE] bg-[#F8FAFC] pr-3 pl-8.5 text-[12px] text-[#0F172A] outline-none focus:border-[#007AFF] focus:bg-white"
                />
              </div>
              <span className="text-[11.5px] font-medium text-[#64748B]">
                Menampilkan {formatNumber(filteredPopupItems.length)} dari {formatNumber(detailReq.items.length)} SKU
              </span>
            </div>

            {/* Scrollable SKU Table */}
            <div className="flex-1 overflow-y-auto px-3 py-3 sm:px-5">
              <StackTableWrap>
              <table className="w-full text-left text-[12px]">
                <thead className="sticky top-0 bg-white">
                  <tr className="border-b border-[#E6ECF5] text-[10.5px] font-bold text-[#64748B] uppercase">
                    <th className="py-2 pr-3">SKU & Variasi Produk</th>
                    <th className="py-2 pr-3" title={PROFIT_IMPACT_HELP}>Prioritas Profit</th>
                    <th className="py-2 pr-3 text-right">Available</th>
                    <th className="py-2 pr-3 text-right">Incoming</th>
                    <th className="py-2 pr-3 text-right">Safety / ROP</th>
                    <th className="py-2 pr-3 text-right">Recommended Qty</th>
                    <th className="py-2 pr-3 text-right">Est. HPP</th>
                    <th className="py-2 pr-3 text-right">Subtotal</th>
                    <th className="py-2 text-right">Batas Order</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {filteredPopupItems.map((it) => (
                    <tr key={it.id} className="hover:bg-[#F8FAFC]">
                      <td className="py-2.5 pr-3">
                        <div className="flex items-center gap-2.5">
                          <ProductThumb src={it.image_url} alt={it.product_name} size={34} />
                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono text-[11.5px] font-bold text-[#0F172A]">{it.sku}</span>
                              <span className="rounded bg-[#F1F5F9] px-1.5 py-0.2 font-mono text-[10px] text-[#64748B]">
                                {it.recommendation_code}
                              </span>
                            </div>
                            <p className="max-w-[280px] truncate text-[11.5px] text-[#334155]">{it.product_name}</p>
                            <p className="text-[10.5px] text-[#64748B]">Variasi: {it.variant_name || "Default"}</p>
                          </div>
                        </div>
                      </td>
                      <td className="py-2.5 pr-3">
                        <ProfitImpact
                          priority={it.profit_priority}
                          impact={it.profit_impact}
                          unitProfit={it.unit_profit}
                          marginPct={it.margin_pct}
                          returnOnHppPct={it.return_on_hpp_pct}
                          muted="text-[#64748B]"
                        />
                      </td>
                      <td className="py-2.5 pr-3 text-right tabular-nums">{formatNumber(it.available_stock)}</td>
                      <td className="py-2.5 pr-3 text-right text-[#64748B] tabular-nums">
                        {formatNumber(it.incoming_stock)}
                      </td>
                      <td className="py-2.5 pr-3 text-right tabular-nums">
                        {formatNumber(it.safety_stock)} / <strong>{formatNumber(it.reorder_point)}</strong>
                      </td>
                      <td className="py-2.5 pr-3 text-right font-extrabold text-[#007AFF] tabular-nums">
                        +{formatNumber(it.recommended_qty)} unit
                      </td>
                      <td className="py-2.5 pr-3 text-right tabular-nums">{formatIDR(it.estimated_unit_cost)}</td>
                      <td className="py-2.5 pr-3 text-right font-semibold text-[#0F172A] tabular-nums">
                        {formatIDR(it.recommended_qty * it.estimated_unit_cost)}
                      </td>
                      <td className="py-2.5 text-right font-medium text-[#B45309]">
                        {it.required_purchase_date || "-"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              </StackTableWrap>
            </div>

            {/* Modal Footer */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[#E6ECF5] bg-[#F8FAFC] px-5 py-3.5">
              <p className="text-[11.5px] text-[#64748B]">
                {detailReq.notes || "Rekomendasi dihitung otomatis oleh PROViO Inventory · Demand Engine."}
              </p>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => setDetailReq(null)}
                  className="inline-flex h-9 items-center rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12px] font-semibold text-[#334155] hover:bg-[#F1F5F9]"
                >
                  Tutup
                </button>
                {canWrite && detailReq.status === "PENDING_PROCURE_REVIEW" && (
                  <>
                    <button
                      type="button"
                      onClick={() => openRejectModal([detailReq])}
                      className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#FECACA] bg-[#FEF2F2] px-3.5 text-[12px] font-semibold text-[#DC2626] hover:bg-[#FEE2E2]"
                    >
                      <XCircle className="h-3.5 w-3.5" />
                      <span>Reject Rekomendasi</span>
                    </button>
                    <a
                      href={buildPoHref([detailReq.request_id])}
                      onClick={() => setDetailReq(null)}
                      className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12px] font-semibold text-white hover:bg-[#0062CC]"
                    >
                      <span>Buat PO ({detailReq.sku_count} SKU)</span>
                      <ArrowRight className="h-3.5 w-3.5" />
                    </a>
                  </>
                )}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* ===================================================================== */}
      {/* REJECT CONFIRMATION MODAL                                             */}
      {/* ===================================================================== */}
      {rejectTargetReqs.length > 0 && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
          onClick={() => !rejectMut.isPending && setRejectTargetReqs([])}
        >
          <div
            className="w-full max-w-lg overflow-hidden rounded-2xl border border-[#FECACA] bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-3 border-b border-[#FEE2E2] bg-[#FEF2F2] px-5 py-4">
              <div className="flex items-center gap-2.5">
                <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-[#DC2626]/10 text-[#DC2626]">
                  <AlertTriangle className="h-4.5 w-4.5" />
                </div>
                <div>
                  <h3 className="text-[14.5px] font-bold text-[#991B1B]">
                    Reject {rejectTargetReqs.length} Request Rekomendasi Replenishment
                  </h3>
                  <p className="text-[11.5px] text-[#B91C1C]">
                    Kode: {rejectTargetReqs.map((r) => r.request_code).join(", ")} (
                    {formatNumber(rejectTargetReqs.reduce((s, r) => s + r.sku_count, 0))} SKU)
                  </p>
                </div>
              </div>
              <button
                type="button"
                disabled={rejectMut.isPending}
                onClick={() => setRejectTargetReqs([])}
                className="rounded-lg p-1 text-[#991B1B] hover:bg-[#FEE2E2]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-3 p-5">
              <div>
                <p className="mb-1.5 text-[11.5px] font-bold text-[#334155]">Pilih Cepat Alasan Reject:</p>
                <div className="flex flex-wrap gap-1.5">
                  {REJECT_PRESETS.map((preset) => (
                    <button
                      key={preset}
                      type="button"
                      onClick={() => setRejectReason(preset)}
                      className={cn(
                        "rounded-lg border px-2.5 py-1 text-[11px] font-medium transition",
                        rejectReason === preset
                          ? "border-[#DC2626] bg-[#FEF2F2] font-semibold text-[#DC2626]"
                          : "border-[#E2E8F0] bg-[#F8FAFC] text-[#475569] hover:bg-[#F1F5F9]",
                      )}
                    >
                      {preset}
                    </button>
                  ))}
                </div>
              </div>

              <div>
                <label className="mb-1 block text-[11.5px] font-bold text-[#334155]">
                  Catatan / Alasan Penolakan
                </label>
                <textarea
                  rows={3}
                  value={rejectReason}
                  onChange={(e) => setRejectReason(e.target.value)}
                  placeholder="Masukkan alasan penolakan rekomendasi untuk dicatat pada audit log..."
                  className="w-full rounded-xl border border-[#DCE3EE] px-3 py-2 text-[12.5px] text-[#0F172A] outline-none focus:border-[#DC2626]"
                />
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 border-t border-[#F1F5F9] bg-[#F8FAFC] px-5 py-3">
              <button
                type="button"
                disabled={rejectMut.isPending}
                onClick={() => setRejectTargetReqs([])}
                className="inline-flex h-9 items-center rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12px] font-semibold text-[#334155] hover:bg-[#F1F5F9]"
              >
                Batal
              </button>
              <button
                type="button"
                disabled={rejectMut.isPending}
                onClick={() =>
                  rejectMut.mutate({
                    requestIds: rejectTargetReqs.map((r) => r.request_id),
                    reason: rejectReason.trim() || "Ditolak oleh tim pengadaan (PROViO Procure)",
                  })
                }
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#DC2626] px-4 text-[12px] font-semibold text-white hover:bg-[#B91C1C] disabled:opacity-60"
              >
                <XCircle className="h-3.5 w-3.5" />
                <span>{rejectMut.isPending ? "Memproses..." : "Konfirmasi Reject"}</span>
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
