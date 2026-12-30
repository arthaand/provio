"use client";

import { FormEvent, useEffect, useState } from "react";
import Link from "next/link";
import { Eye, EyeOff, Loader2, ShieldCheck } from "lucide-react";
import {
  aff,
  affErrorMessage,
  formatDateID,
  formatIDR,
  type AffiliateDashboardResponse,
  type AffiliatePayout,
} from "@/features/affiliate/api";
import { Pagination, usePaged } from "@/features/affiliate/pagination";

function maskAccountNo(raw: string): string {
  const s = (raw || "").trim();
  if (s.length <= 4) return "•".repeat(s.length);
  return `••••${s.slice(-4)}`;
}

function payoutStatusClass(status: string) {
  return status === "PAID"
    ? "border-emerald-200 bg-emerald-50 text-emerald-700"
    : status === "REJECTED"
      ? "border-rose-200 bg-rose-50 text-rose-700"
      : "border-amber-200 bg-amber-50 text-amber-700";
}

export default function AffiliatePayoutsPage() {
  const [payouts, setPayouts] = useState<AffiliatePayout[]>([]);
  const [dash, setDash] = useState<AffiliateDashboardResponse | null>(null);
  const [amount, setAmount] = useState("50000");
  const [currentPassword, setCurrentPassword] = useState("");
  const [showPw, setShowPw] = useState(false);
  const [showActiveBank, setShowActiveBank] = useState(false);
  const [revealedPayoutBanks, setRevealedPayoutBanks] = useState<Record<string, string>>({});
  const [revealingPayoutId, setRevealingPayoutId] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const paged = usePaged(payouts);

  async function togglePayoutBank(payoutId: string) {
    if (revealedPayoutBanks[payoutId]) {
      setRevealedPayoutBanks((prev) => {
        const next = { ...prev };
        delete next[payoutId];
        return next;
      });
      return;
    }
    setRevealingPayoutId(payoutId);
    try {
      const res = await aff<{ bank_account_no: string }>(
        `/payouts/${payoutId}/reveal-bank`,
        { method: "POST" },
      );
      if (res.bank_account_no) {
        setRevealedPayoutBanks((prev) => ({
          ...prev,
          [payoutId]: res.bank_account_no,
        }));
      }
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setRevealingPayoutId((curr) => (curr === payoutId ? null : curr));
    }
  }

  async function loadAll() {
    try {
      const [d, p] = await Promise.all([
        aff<AffiliateDashboardResponse>("/dashboard"),
        aff<{ data: AffiliatePayout[]; min_payout_amount: number }>(
          "/payouts?limit=200",
        ),
      ]);
      setDash(d);
      setPayouts(p.data || []);
    } catch (err) {
      setError(affErrorMessage(err));
    }
  }

  useEffect(() => {
    loadAll();
  }, []);

  async function onRequest(e: FormEvent) {
    e.preventDefault();
    setError("");
    setSuccess("");
    const n = Number(amount.replace(/\D/g, ""));
    if (!Number.isFinite(n) || n <= 0) {
      setError("Masukkan nominal penarikan yang valid.");
      return;
    }
    if (!currentPassword) {
      setError("Masukkan password saat ini untuk mengajukan pencairan dana.");
      return;
    }
    setSubmitting(true);
    try {
      await aff("/payouts", {
        method: "POST",
        body: { amount: n, current_password: currentPassword },
      });
      setCurrentPassword("");
      setSuccess(
        "Permintaan penarikan berhasil dikirim dan menunggu proses tim finance.",
      );
      await loadAll();
    } catch (err) {
      setError(affErrorMessage(err));
    } finally {
      setSubmitting(false);
    }
  }

  const bankComplete =
    dash?.partner.bank_name &&
    dash?.partner.bank_account_no &&
    dash?.partner.bank_account_holder;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Pencairan Komisi</h1>
        <p className="mt-1 text-sm text-slate-500">
          Ajukan penarikan saldo komisi yang sudah disetujui (minimal{" "}
          {formatIDR(dash?.min_payout_amount ?? 50000)}).
        </p>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-sm text-rose-700">
          {error}
        </div>
      )}
      {success && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-3.5 text-sm text-emerald-700">
          {success}
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm lg:col-span-1">
          <div className="text-xs font-medium text-slate-500">
            Saldo Siap Tarik
          </div>
          <div className="mt-1 text-2xl font-bold text-emerald-700">
            {formatIDR(dash?.stats.available_balance ?? 0)}
          </div>

          {!bankComplete ? (
            <div className="mt-4 rounded-lg border border-amber-200 bg-amber-50 p-3 text-xs text-amber-800">
              Lengkapi data rekening bank Anda terlebih dahulu di halaman{" "}
              <Link
                href="/affiliate/profile"
                className="font-semibold underline"
              >
                Profil &amp; Bank
              </Link>
              .
            </div>
          ) : (
            <div className="mt-3 rounded-lg bg-slate-50 p-3 text-xs text-slate-600">
              <div className="font-semibold text-slate-800">
                {dash?.partner.bank_name}
              </div>
              <div className="mt-0.5 flex items-center gap-1.5">
                <span className="font-mono text-slate-700">
                  {showActiveBank
                    ? (dash?.partner.bank_account_no ?? "")
                    : maskAccountNo(dash?.partner.bank_account_no ?? "")}
                </span>
                <button
                  type="button"
                  onClick={() => setShowActiveBank((v) => !v)}
                  title={
                    showActiveBank
                      ? "Sembunyikan nomor rekening"
                      : "Tampilkan nomor rekening"
                  }
                  aria-label={
                    showActiveBank
                      ? "Sembunyikan nomor rekening"
                      : "Tampilkan nomor rekening"
                  }
                  className="inline-flex h-5 w-5 items-center justify-center rounded text-slate-400 transition hover:bg-slate-200/70 hover:text-slate-700"
                >
                  {showActiveBank ? (
                    <EyeOff className="h-3.5 w-3.5 text-brand-600" />
                  ) : (
                    <Eye className="h-3.5 w-3.5" />
                  )}
                </button>
              </div>
              <div>a.n. {dash?.partner.bank_account_holder}</div>
            </div>
          )}

          <form onSubmit={onRequest} className="mt-4 space-y-3">
            <div>
              <label className="mb-1 block text-xs font-medium text-slate-700">
                Nominal Penarikan (Rp)
              </label>
              <input
                type="number"
                min={dash?.min_payout_amount ?? 50000}
                step={1000}
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
              />
            </div>

            <div>
              <label className="mb-1 flex items-center gap-1.5 text-xs font-medium text-slate-700">
                <ShieldCheck className="h-3.5 w-3.5 text-brand-500" />
                Password Saat Ini
              </label>
              <div className="relative">
                <input
                  type={showPw ? "text" : "password"}
                  required
                  value={currentPassword}
                  onChange={(e) => setCurrentPassword(e.target.value)}
                  placeholder="Verifikasi password akun"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 pr-10 text-sm outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-100"
                />
                <button
                  type="button"
                  onClick={() => setShowPw((v) => !v)}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-slate-400 hover:text-slate-600"
                  aria-label="Toggle password verifikasi pencairan"
                >
                  {showPw ? (
                    <EyeOff className="h-4 w-4" />
                  ) : (
                    <Eye className="h-4 w-4" />
                  )}
                </button>
              </div>
            </div>

            <button
              type="submit"
              disabled={submitting || !bankComplete}
              className="w-full rounded-lg bg-brand-500 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-brand-600 disabled:opacity-50"
            >
              {submitting ? "Mengirim..." : "Ajukan Pencairan"}
            </button>
          </form>
        </div>

        <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-2">
          <div className="border-b border-slate-100 px-5 py-3.5 text-sm font-semibold text-slate-900">
            Riwayat Penarikan
          </div>
          {/* Phones: one card per withdrawal, nothing to scroll sideways. */}
          <ul className="divide-y divide-slate-100 md:hidden">
            {payouts.length === 0 ? (
              <li className="px-4 py-10 text-center text-sm text-slate-400">
                Belum ada riwayat penarikan dana.
              </li>
            ) : (
              paged.rows.map((p) => {
                const revealedNo = revealedPayoutBanks[p.id];
                const isRevealing = revealingPayoutId === p.id;
                return (
                  <li
                    key={p.id}
                    className="flex items-start justify-between gap-3 px-4 py-3.5"
                  >
                    <div className="min-w-0 space-y-0.5">
                      <p className="text-base font-semibold text-slate-900 tabular-nums">
                        {formatIDR(p.amount)}
                      </p>
                      <p className="text-xs text-slate-500">
                        {formatDateID(p.requested_at)}
                      </p>
                      <div className="flex items-center gap-1 text-xs text-slate-600">
                        <span className="truncate">
                          {p.bank_name} ·{" "}
                          <span className="font-mono">
                            {revealedNo ?? p.bank_account_no}
                          </span>
                        </span>
                        {p.bank_account_no && (
                          <button
                            type="button"
                            disabled={isRevealing}
                            onClick={() => void togglePayoutBank(p.id)}
                            title={
                              revealedNo
                                ? "Sembunyikan nomor rekening"
                                : "Tampilkan nomor rekening"
                            }
                            aria-label={
                              revealedNo
                                ? "Sembunyikan nomor rekening"
                                : "Tampilkan nomor rekening"
                            }
                            className="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-slate-400 transition hover:bg-slate-200/70 hover:text-slate-700 disabled:opacity-50"
                          >
                            {isRevealing ? (
                              <Loader2 className="h-3 w-3 animate-spin" />
                            ) : revealedNo ? (
                              <EyeOff className="h-3.5 w-3.5 text-brand-600" />
                            ) : (
                              <Eye className="h-3.5 w-3.5" />
                            )}
                          </button>
                        )}
                      </div>
                    </div>
                    <span
                      className={`inline-flex shrink-0 rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${payoutStatusClass(p.status)}`}
                    >
                      {p.status}
                    </span>
                  </li>
                );
              })
            )}
          </ul>

          <div className="hidden overflow-x-auto md:block">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-slate-200 bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-4 py-3">Tanggal</th>
                  <th className="px-4 py-3">Rekening Tujuan</th>
                  <th className="px-4 py-3 text-right">Nominal</th>
                  <th className="px-4 py-3">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {payouts.length === 0 ? (
                  <tr>
                    <td
                      colSpan={4}
                      className="px-4 py-10 text-center text-slate-400"
                    >
                      Belum ada riwayat penarikan dana.
                    </td>
                  </tr>
                ) : (
                  paged.rows.map((p) => {
                    const revealedNo = revealedPayoutBanks[p.id];
                    const isRevealing = revealingPayoutId === p.id;
                    return (
                      <tr key={p.id} className="hover:bg-slate-50/60">
                        <td className="px-4 py-3 text-slate-600">
                          {formatDateID(p.requested_at)}
                        </td>
                        <td className="px-4 py-3 text-xs text-slate-600">
                          <div className="font-medium text-slate-800">
                            {p.bank_name}
                          </div>
                          <div className="mt-0.5 flex items-center gap-1">
                            <span className="font-mono text-slate-700">
                              {revealedNo ?? p.bank_account_no}
                            </span>
                            {p.bank_account_no && (
                              <button
                                type="button"
                                disabled={isRevealing}
                                onClick={() => void togglePayoutBank(p.id)}
                                title={
                                  revealedNo
                                    ? "Sembunyikan nomor rekening"
                                    : "Tampilkan nomor rekening"
                                }
                                aria-label={
                                  revealedNo
                                    ? "Sembunyikan nomor rekening"
                                    : "Tampilkan nomor rekening"
                                }
                                className="inline-flex h-5 w-5 items-center justify-center rounded text-slate-400 transition hover:bg-slate-200/70 hover:text-slate-700 disabled:opacity-50"
                              >
                                {isRevealing ? (
                                  <Loader2 className="h-3 w-3 animate-spin" />
                                ) : revealedNo ? (
                                  <EyeOff className="h-3.5 w-3.5 text-brand-600" />
                                ) : (
                                  <Eye className="h-3.5 w-3.5" />
                                )}
                              </button>
                            )}
                          </div>
                          {p.bank_account_holder && (
                            <div className="text-[11px] text-slate-400">
                              a.n. {p.bank_account_holder}
                            </div>
                          )}
                        </td>
                        <td className="px-4 py-3 text-right font-semibold text-slate-900">
                          {formatIDR(p.amount)}
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className={`inline-flex rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${payoutStatusClass(p.status)}`}
                          >
                            {p.status}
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
    </div>
  );
}
