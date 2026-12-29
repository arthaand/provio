"use client";

import { Clock } from "lucide-react";
import { useEffect, useState } from "react";
import {
  aff,
  affErrorMessage,
  formatDateID,
  formatIDR,
  type AffiliateCommission,
} from "@/features/affiliate/api";

export default function AffiliateCommissionsPage() {
  const [items, setItems] = useState<AffiliateCommission[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    aff<{ data: AffiliateCommission[] }>("/commissions")
      .then((res) => setItems(res.data || []))
      .catch((err) => setError(affErrorMessage(err)))
      .finally(() => setLoading(false));
  }, []);

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Riwayat Komisi</h1>
        <p className="mt-1 text-sm text-slate-500">
          Rincian komisi dari setiap transaksi langganan merchant referral Anda.
        </p>
      </div>

      <div className="flex items-start gap-2.5 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs leading-relaxed text-slate-600 shadow-sm">
        <Clock className="mt-0.5 h-4 w-4 shrink-0 text-blue-600" />
        <p>
          Komisi baru berstatus <span className="font-semibold text-slate-900">PENDING</span> selama{" "}
          <span className="font-semibold text-slate-900">24 jam</span> (masa batas pengajuan refund
          sesuai Syarat &amp; Ketentuan PROViO). Setelah melewati 24 jam tanpa refund, status
          otomatis berubah menjadi <span className="font-semibold text-emerald-700">APPROVED</span>{" "}
          dan langsung masuk ke <span className="font-semibold text-slate-900">Saldo Siap Tarik</span>.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-3">Invoice</th>
                <th className="px-4 py-3 text-right">Nilai Transaksi</th>
                <th className="px-4 py-3 text-right">Rate</th>
                <th className="px-4 py-3 text-right">Komisi</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">Tanggal</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={6} className="px-4 py-8 text-center text-slate-400">
                    Memuat data komisi...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-4 py-10 text-center text-slate-400">
                    Belum ada komisi yang tercatat.
                  </td>
                </tr>
              ) : (
                items.map((c) => (
                  <tr key={c.id} className="hover:bg-slate-50/60">
                    <td className="px-4 py-3 font-mono text-xs text-slate-700">
                      {c.invoice_no || "-"}
                    </td>
                    <td className="px-4 py-3 text-right text-slate-600">
                      {formatIDR(c.gross_amount)}
                    </td>
                    <td className="px-4 py-3 text-right text-slate-600">{c.commission_pct}%</td>
                    <td className="px-4 py-3 text-right font-semibold text-emerald-700">
                      {formatIDR(c.commission_amount)}
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${
                          c.status === "APPROVED" || c.status === "PAID"
                            ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                            : c.status === "PENDING"
                              ? "border-amber-200 bg-amber-50 text-amber-700"
                              : "border-rose-200 bg-rose-50 text-rose-700"
                        }`}
                      >
                        {c.status}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-slate-500">{formatDateID(c.created_at)}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
