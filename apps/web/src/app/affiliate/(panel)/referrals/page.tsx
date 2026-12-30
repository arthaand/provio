"use client";

import { useEffect, useState } from "react";
import {
  aff,
  affErrorMessage,
  formatDateID,
  type AffiliateReferral,
} from "@/features/affiliate/api";
import { Pagination, usePaged } from "@/features/affiliate/pagination";

export default function AffiliateReferralsPage() {
  const [items, setItems] = useState<AffiliateReferral[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    aff<{ data: AffiliateReferral[] }>("/referrals?limit=200")
      .then((res) => setItems(res.data || []))
      .catch((err) => setError(affErrorMessage(err)))
      .finally(() => setLoading(false));
  }, []);
  const paged = usePaged(items);

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Daftar Referral</h1>
        <p className="mt-1 text-sm text-slate-500">
          Merchant yang mendaftar menggunakan kode atau link referral Anda.
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700">
          {error}
        </div>
      )}

      <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
        {/* Phones: one row per referral with name, date and status. */}
        <ul className="divide-y divide-slate-100 md:hidden">
          {loading ? (
            <li className="px-4 py-8 text-center text-sm text-slate-400">
              Memuat data referral...
            </li>
          ) : items.length === 0 ? (
            <li className="px-4 py-10 text-center text-sm text-slate-400">
              Belum ada referral yang terdaftar.
            </li>
          ) : (
            paged.rows.map((r) => (
              <li
                key={r.id}
                className="flex items-center justify-between gap-3 px-4 py-3.5"
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-slate-900">
                    {r.merchant_name}
                  </p>
                  <p className="text-xs text-slate-500">
                    Daftar {formatDateID(r.created_at)}
                  </p>
                </div>
                <span
                  className={`inline-flex shrink-0 rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${
                    r.status === "SUBSCRIBED"
                      ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                      : "border-amber-200 bg-amber-50 text-amber-700"
                  }`}
                >
                  {r.status}
                </span>
              </li>
            ))
          )}
        </ul>

        <div className="hidden overflow-x-auto md:block">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-3">Merchant</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">Tanggal Daftar</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td
                    colSpan={3}
                    className="px-4 py-8 text-center text-slate-400"
                  >
                    Memuat data referral...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td
                    colSpan={3}
                    className="px-4 py-10 text-center text-slate-400"
                  >
                    Belum ada referral yang terdaftar.
                  </td>
                </tr>
              ) : (
                paged.rows.map((r) => (
                  <tr key={r.id} className="hover:bg-slate-50/60">
                    <td className="px-4 py-3 font-medium text-slate-900">
                      {r.merchant_name}
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${
                          r.status === "SUBSCRIBED"
                            ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                            : "border-amber-200 bg-amber-50 text-amber-700"
                        }`}
                      >
                        {r.status}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-slate-500">
                      {formatDateID(r.created_at)}
                    </td>
                  </tr>
                ))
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
