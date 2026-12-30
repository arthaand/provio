"use client";

import { ChevronDown, Clock, Repeat } from "lucide-react";
import { useEffect, useState } from "react";
import {
  aff,
  affErrorMessage,
  formatDateTimeID,
  formatIDR,
  type AffiliateCommission,
} from "@/features/affiliate/api";
import { Pagination, usePaged } from "@/features/affiliate/pagination";

const DEFAULT_MAX_COMMISSIONS = 50;

function statusClass(status: string) {
  return status === "APPROVED" || status === "PAID"
    ? "border-emerald-200 bg-emerald-50 text-emerald-700"
    : status === "PENDING"
      ? "border-amber-200 bg-amber-50 text-amber-700"
      : "border-rose-200 bg-rose-50 text-rose-700";
}

function SeqBadge({ c }: { c: AffiliateCommission }) {
  const maxCap = c.max_commissions || DEFAULT_MAX_COMMISSIONS;
  const seq = c.commission_seq ?? 0;
  if (c.status === "CANCELLED" || seq <= 0)
    return <span className="text-xs text-slate-400">-</span>;
  return (
    <span
      title={`Komisi ke-${seq} dari maksimal ${maxCap}x per merchant`}
      className="inline-flex items-center rounded-full border border-brand-200 bg-brand-50 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-brand-600 tabular-nums"
    >
      Ke-{seq} / {maxCap}
    </span>
  );
}

export default function AffiliateCommissionsPage() {
  const [items, setItems] = useState<AffiliateCommission[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  // The commission rules box starts collapsed; the partner can open it.
  const [showRules, setShowRules] = useState(false);

  useEffect(() => {
    aff<{ data: AffiliateCommission[] }>("/commissions?limit=200")
      .then((res) => setItems(res.data || []))
      .catch((err) => setError(affErrorMessage(err)))
      .finally(() => setLoading(false));
  }, []);
  const paged = usePaged(items);

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold text-slate-900">Riwayat Komisi</h1>
          <p className="mt-1 text-sm text-slate-500">
            Rincian komisi dari setiap transaksi langganan merchant referral
            Anda.
          </p>
        </div>
        <span className="inline-flex w-fit items-center gap-1.5 rounded-full border border-brand-200 bg-brand-50 px-3 py-1 text-xs font-semibold text-brand-600">
          <Repeat className="h-3.5 w-3.5" />
          Maks. 50x komisi berulang setiap merchant
        </span>
      </div>

      <div className="rounded-xl border border-slate-200 bg-white shadow-sm">
        <button
          type="button"
          onClick={() => setShowRules((v) => !v)}
          aria-expanded={showRules}
          aria-controls="commission-rules"
          className="flex w-full items-center gap-2.5 rounded-xl px-4 py-3 text-left transition hover:bg-slate-50"
        >
          <Clock className="h-4 w-4 shrink-0 text-brand-500" />
          <span className="flex-1 text-[13px] font-medium text-slate-900">
            Aturan status komisi
          </span>
          <span className="text-xs text-slate-500">
            {showRules ? "Sembunyikan" : "Tampilkan"}
          </span>
          <ChevronDown
            className={`h-4 w-4 shrink-0 text-slate-400 transition-transform duration-200 ${showRules ? "rotate-180" : ""}`}
            aria-hidden
          />
        </button>
        <p
          id="commission-rules"
          hidden={!showRules}
          className="border-t border-slate-100 px-4 py-3 pl-[2.6rem] text-xs leading-relaxed text-slate-600"
        >
          Komisi baru berstatus{" "}
          <span className="font-semibold text-slate-900">PENDING</span> selama{" "}
          <span className="font-semibold text-slate-900">24 jam</span> (masa
          batas pengajuan refund sesuai Syarat &amp; Ketentuan PROViO). Setelah
          melewati 24 jam tanpa refund, status otomatis berubah menjadi{" "}
          <span className="font-semibold text-emerald-700">APPROVED</span> dan
          langsung masuk ke{" "}
          <span className="font-semibold text-slate-900">Saldo Siap Tarik</span>
          . Setiap merchant referral memberikan komisi berulang maksimal{" "}
          <span className="font-semibold text-slate-900">50x transaksi</span>.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
        {/* Phones: one card per commission, nothing to scroll sideways. */}
        <ul className="divide-y divide-slate-100 md:hidden">
          {loading ? (
            <li className="px-4 py-8 text-center text-sm text-slate-400">
              Memuat data komisi...
            </li>
          ) : items.length === 0 ? (
            <li className="px-4 py-10 text-center text-sm text-slate-400">
              Belum ada komisi yang tercatat.
            </li>
          ) : (
            paged.rows.map((c) => (
              <li key={c.id} className="space-y-2 px-4 py-3.5">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold text-slate-900">
                      {c.merchant_name && c.merchant_name !== "-"
                        ? c.merchant_name
                        : "-"}
                    </p>
                    <p className="truncate font-mono text-[11px] text-slate-500">
                      {c.invoice_no || "-"}
                    </p>
                  </div>
                  <span
                    className={`inline-flex shrink-0 rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${statusClass(c.status)}`}
                  >
                    {c.status}
                  </span>
                </div>
                <div className="flex items-end justify-between gap-3">
                  <div className="min-w-0 space-y-1 text-xs text-slate-500">
                    <p>{formatDateTimeID(c.transaction_at || c.created_at)}</p>
                    <p className="tabular-nums">
                      {formatIDR(c.gross_amount)} × {c.commission_pct}%
                    </p>
                    <SeqBadge c={c} />
                  </div>
                  <p className="shrink-0 text-right text-base font-semibold text-emerald-700 tabular-nums">
                    {formatIDR(c.commission_amount)}
                  </p>
                </div>
              </li>
            ))
          )}
        </ul>

        <div className="hidden overflow-x-auto md:block">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs font-semibold tracking-wide text-slate-500 uppercase">
              <tr>
                <th className="px-4 py-3">Invoice</th>
                <th className="px-4 py-3">Merchant</th>
                <th className="px-4 py-3 text-center">Komisi Ke</th>
                <th className="px-4 py-3">Tanggal Transaksi</th>
                <th className="px-4 py-3 text-right">Nilai Transaksi</th>
                <th className="px-4 py-3 text-right">Rate</th>
                <th className="px-4 py-3 text-right">Komisi</th>
                <th className="px-4 py-3">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td
                    colSpan={8}
                    className="px-4 py-8 text-center text-slate-400"
                  >
                    Memuat data komisi...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td
                    colSpan={8}
                    className="px-4 py-10 text-center text-slate-400"
                  >
                    Belum ada komisi yang tercatat.
                  </td>
                </tr>
              ) : (
                paged.rows.map((c) => {
                  const txDate = c.transaction_at || c.created_at;
                  return (
                    <tr key={c.id} className="hover:bg-slate-50/60">
                      <td className="px-4 py-3 font-mono text-xs whitespace-nowrap text-slate-700">
                        {c.invoice_no || "-"}
                      </td>
                      <td className="px-4 py-3 font-medium text-slate-900">
                        {c.merchant_name && c.merchant_name !== "-" ? (
                          c.merchant_name
                        ) : (
                          <span className="text-slate-400">-</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-center whitespace-nowrap">
                        <SeqBadge c={c} />
                      </td>
                      <td className="px-4 py-3 text-xs whitespace-nowrap text-slate-600">
                        {formatDateTimeID(txDate)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap text-slate-600 tabular-nums">
                        {formatIDR(c.gross_amount)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap text-slate-600 tabular-nums">
                        {c.commission_pct}%
                      </td>
                      <td className="px-4 py-3 text-right font-semibold whitespace-nowrap text-emerald-700 tabular-nums">
                        {formatIDR(c.commission_amount)}
                      </td>
                      <td className="px-4 py-3 whitespace-nowrap">
                        <span
                          className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${statusClass(c.status)}`}
                        >
                          {c.status}
                        </span>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <Pagination
          page={paged.page}
          pages={paged.pages}
          total={paged.total}
          onPage={paged.setPage}
        />
      </div>
    </div>
  );
}
