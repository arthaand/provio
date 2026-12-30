"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  Ban,
  Check,
  CheckCircle2,
  Coins,
  Copy,
  Eye,
  EyeOff,
  Handshake,
  Loader2,
  MousePointerClick,
  RefreshCw,
  Search,
  Users,
  Wallet,
  X,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { bo, boErrorMessage, type ListResponse } from "@/features/backoffice/api";
import { SectionCard } from "@/features/backoffice/ui";
import { cn, formatDateTime } from "@/lib/utils/format";

type Summary = {
  total_partners: number;
  active_partners: number;
  total_clicks: number;
  total_referrals: number;
  pending_commission: number;
  pending_payouts: number;
  pending_payout_amount: number;
  total_paid_out: number;
};

type PartnerRow = {
  id: string;
  email: string;
  full_name: string;
  phone: string;
  referral_code: string;
  commission_pct: number;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  status: "ACTIVE" | "SUSPENDED";
  total_clicks: number;
  total_referrals: number;
  total_commission: number;
  total_paid_out: number;
  last_login_at: string | null;
  created_at: string;
};

type RevealedBank = {
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
};

type CommissionRow = {
  id: string;
  partner_id: string;
  partner_name: string;
  partner_email: string;
  referral_code: string;
  invoice_no: string;
  gross_amount: number;
  commission_pct: number;
  commission_amount: number;
  status: "PENDING" | "APPROVED" | "CANCELLED";
  created_at: string;
};

type PayoutRow = {
  id: string;
  partner_id: string;
  partner_name: string;
  partner_email: string;
  amount: number;
  bank_name: string;
  bank_account_no: string;
  bank_account_holder: string;
  status: "REQUESTED" | "PROCESSING" | "PAID" | "REJECTED";
  notes: string;
  requested_at: string;
  paid_at: string | null;
};

type TabKey = "partners" | "commissions" | "payouts";

const PARTNER_STATUS_STYLE: Record<string, string> = {
  ACTIVE: "bg-emerald-50 text-emerald-700 border-emerald-200",
  SUSPENDED: "bg-rose-50 text-rose-700 border-rose-200",
};

const COMMISSION_STATUS_STYLE: Record<string, string> = {
  PENDING: "bg-amber-50 text-amber-700 border-amber-200",
  APPROVED: "bg-emerald-50 text-emerald-700 border-emerald-200",
  CANCELLED: "bg-slate-100 text-slate-600 border-slate-200",
};

const PAYOUT_STATUS_STYLE: Record<string, string> = {
  REQUESTED: "bg-amber-50 text-amber-700 border-amber-200",
  PROCESSING: "bg-blue-50 text-blue-700 border-blue-200",
  PAID: "bg-emerald-50 text-emerald-700 border-emerald-200",
  REJECTED: "bg-rose-50 text-rose-700 border-rose-200",
};

function fmtNum(n: number) {
  return new Intl.NumberFormat("id-ID").format(n || 0);
}

function formatIDR(n: number) {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(n || 0);
}

export default function BackofficeAffiliatesPage() {
  const qc = useQueryClient();
  const [tab, setTab] = useState<TabKey>("partners");
  const [search, setSearch] = useState("");
  const [commissionFilter, setCommissionFilter] = useState("ALL");
  const [payoutFilter, setPayoutFilter] = useState("ALL");
  const [notice, setNotice] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const [pctDraft, setPctDraft] = useState<Record<string, string>>({});
  const [payoutDraft, setPayoutDraft] = useState<Record<string, { status: string; notes: string }>>({});
  const [suspendTarget, setSuspendTarget] = useState<{ partner: PartnerRow; nextPct: number } | null>(null);
  const [revealedBanks, setRevealedBanks] = useState<Record<string, string>>({});
  const [revealingKey, setRevealingKey] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  async function toggleBankReveal(scope: "partners" | "payouts", id: string) {
    const key = `${scope}:${id}`;
    if (revealedBanks[key]) {
      setRevealedBanks((prev) => {
        const next = { ...prev };
        delete next[key];
        return next;
      });
      return;
    }
    setRevealingKey(key);
    try {
      const res = await bo<RevealedBank>(`/affiliates/${scope}/${id}/reveal-bank`, {
        method: "POST",
      });
      if (res.bank_account_no) {
        setRevealedBanks((prev) => ({ ...prev, [key]: res.bank_account_no }));
      }
    } catch (err) {
      setNotice({ tone: "error", text: boErrorMessage(err) });
    } finally {
      setRevealingKey((curr) => (curr === key ? null : curr));
    }
  }

  async function copyAccountNo(key: string, accountNo: string) {
    try {
      await navigator.clipboard.writeText(accountNo);
      setCopiedKey(key);
      window.setTimeout(() => {
        setCopiedKey((curr) => (curr === key ? null : curr));
      }, 1600);
    } catch {
      // Ignore clipboard permission errors
    }
  }

  const summaryQ = useQuery({
    queryKey: ["backoffice", "affiliates", "summary"],
    queryFn: () => bo<Summary>("/affiliates/summary"),
  });

  const partnersQ = useQuery({
    queryKey: ["backoffice", "affiliates", "partners"],
    queryFn: () => bo<ListResponse<PartnerRow>>("/affiliates/partners"),
  });

  const commissionsQ = useQuery({
    queryKey: ["backoffice", "affiliates", "commissions"],
    queryFn: () => bo<ListResponse<CommissionRow>>("/affiliates/commissions"),
  });

  const payoutsQ = useQuery({
    queryKey: ["backoffice", "affiliates", "payouts"],
    queryFn: () => bo<ListResponse<PayoutRow>>("/affiliates/payouts"),
  });

  const invalidateAll = () => {
    setRevealedBanks({});
    void qc.invalidateQueries({ queryKey: ["backoffice", "affiliates"] });
  };

  const updatePartner = useMutation({
    mutationFn: (v: { id: string; status: "ACTIVE" | "SUSPENDED"; commission_pct: number }) =>
      bo(`/affiliates/partners/${v.id}`, {
        method: "PUT",
        body: { status: v.status, commission_pct: v.commission_pct },
      }),
    onSuccess: (_d, v) => {
      setNotice({
        tone: "success",
        text: `Partner diperbarui (Status: ${v.status}, Komisi: ${v.commission_pct}%).`,
      });
      setPctDraft((prev) => {
        const next = { ...prev };
        delete next[v.id];
        return next;
      });
      setSuspendTarget(null);
      invalidateAll();
    },
    onError: (err) => setNotice({ tone: "error", text: boErrorMessage(err) }),
  });

  useEffect(() => {
    if (!suspendTarget) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !updatePartner.isPending) {
        setSuspendTarget(null);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [suspendTarget, updatePartner.isPending]);

  const updateCommission = useMutation({
    mutationFn: (v: { id: string; status: string }) =>
      bo(`/affiliates/commissions/${v.id}`, {
        method: "PUT",
        body: { status: v.status },
      }),
    onSuccess: (_d, v) => {
      setNotice({ tone: "success", text: `Status komisi diperbarui menjadi ${v.status}.` });
      invalidateAll();
    },
    onError: (err) => setNotice({ tone: "error", text: boErrorMessage(err) }),
  });

  const updatePayout = useMutation({
    mutationFn: (v: { id: string; status: string; notes: string }) =>
      bo(`/affiliates/payouts/${v.id}`, {
        method: "PUT",
        body: { status: v.status, notes: v.notes },
      }),
    onSuccess: (_d, v) => {
      setNotice({ tone: "success", text: `Permintaan pencairan diperbarui menjadi ${v.status}.` });
      setPayoutDraft((prev) => {
        const next = { ...prev };
        delete next[v.id];
        return next;
      });
      invalidateAll();
    },
    onError: (err) => setNotice({ tone: "error", text: boErrorMessage(err) }),
  });

  const partners = useMemo(() => {
    const items = partnersQ.data?.data ?? [];
    const q = search.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (p) =>
        p.full_name.toLowerCase().includes(q) ||
        p.email.toLowerCase().includes(q) ||
        p.referral_code.toLowerCase().includes(q) ||
        p.bank_name.toLowerCase().includes(q) ||
        p.bank_account_holder.toLowerCase().includes(q),
    );
  }, [partnersQ.data?.data, search]);

  const commissions = useMemo(() => {
    const items = commissionsQ.data?.data ?? [];
    const q = search.trim().toLowerCase();
    return items.filter((c) => {
      if (commissionFilter !== "ALL" && c.status !== commissionFilter) return false;
      if (!q) return true;
      return (
        c.partner_name.toLowerCase().includes(q) ||
        c.partner_email.toLowerCase().includes(q) ||
        c.invoice_no.toLowerCase().includes(q) ||
        c.referral_code.toLowerCase().includes(q)
      );
    });
  }, [commissionsQ.data?.data, commissionFilter, search]);

  const payouts = useMemo(() => {
    const items = payoutsQ.data?.data ?? [];
    const q = search.trim().toLowerCase();
    return items.filter((p) => {
      if (payoutFilter !== "ALL" && p.status !== payoutFilter) return false;
      if (!q) return true;
      return (
        p.partner_name.toLowerCase().includes(q) ||
        p.partner_email.toLowerCase().includes(q) ||
        p.bank_name.toLowerCase().includes(q) ||
        p.bank_account_holder.toLowerCase().includes(q)
      );
    });
  }, [payoutsQ.data?.data, payoutFilter, search]);

  const s = summaryQ.data;
  const kpis = [
    {
      label: "Total Partner",
      value: fmtNum(s?.total_partners ?? 0),
      sub: "Partner terdaftar",
      icon: Users,
      tone: "bg-indigo-50 text-indigo-600",
    },
    {
      label: "Partner Aktif",
      value: fmtNum(s?.active_partners ?? 0),
      sub: "Siap bertransaksi",
      icon: CheckCircle2,
      tone: "bg-emerald-50 text-emerald-600",
    },
    {
      label: "Total Klik",
      value: fmtNum(s?.total_clicks ?? 0),
      sub: "Link undangan unik",
      icon: MousePointerClick,
      tone: "bg-sky-50 text-sky-600",
    },
    {
      label: "Total Referral",
      value: fmtNum(s?.total_referrals ?? 0),
      sub: "Merchant bergabung",
      icon: Handshake,
      tone: "bg-violet-50 text-violet-600",
    },
    {
      label: "Komisi Pending",
      value: formatIDR(s?.pending_commission ?? 0),
      sub: `Dibayar: ${formatIDR(s?.total_paid_out ?? 0)}`,
      icon: Coins,
      tone: "bg-amber-50 text-amber-600",
    },
    {
      label: "Permintaan Pencairan",
      value: fmtNum(s?.pending_payouts ?? 0),
      sub: formatIDR(s?.pending_payout_amount ?? 0),
      icon: Wallet,
      tone: "bg-rose-50 text-rose-600",
    },
  ];

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <EnterprisePageHeader
          category="Bisnis"
          title="Affiliate Partner"
          description="Kelola partner affiliate, persentase komisi, validasi transaksi, dan pencairan dana."
        />
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            setNotice(null);
            invalidateAll();
          }}
        >
          <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
          Muat Ulang
        </Button>
      </div>

      {notice && (
        <Alert tone={notice.tone} className="text-sm">
          {notice.text}
        </Alert>
      )}

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-3 xl:grid-cols-6">
        {kpis.map((k) => {
          const Icon = k.icon;
          return (
            <div
              key={k.label}
              className="rounded-2xl border border-slate-200/80 bg-white p-4 shadow-xs"
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-[11.5px] font-medium text-navy-500">{k.label}</p>
                <span className={cn("flex h-7 w-7 items-center justify-center rounded-lg", k.tone)}>
                  <Icon className="h-3.5 w-3.5" />
                </span>
              </div>
              <p className="mt-2 truncate text-[19px] font-bold tracking-tight text-navy-900">
                {summaryQ.isLoading ? "…" : k.value}
              </p>
              <p className="mt-0.5 truncate text-[11px] text-navy-400">{k.sub}</p>
            </div>
          );
        })}
      </div>

      <SectionCard
        title="Manajemen Affiliate"
        description="Nomor rekening disamarkan secara default. Klik ikon mata pada kolom Rekening untuk menampilkan atau menyembunyikan nomor rekening lengkap."
      >
        <div className="mb-4 flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div className="inline-flex rounded-xl bg-slate-100 p-1">
            {(
              [
                ["partners", "Partner", partnersQ.data?.data.length ?? 0],
                ["commissions", "Komisi", commissionsQ.data?.data.length ?? 0],
                ["payouts", "Pencairan", payoutsQ.data?.data.length ?? 0],
              ] as const
            ).map(([key, label, count]) => (
              <button
                key={key}
                type="button"
                onClick={() => {
                  setTab(key);
                  setRevealedBanks({});
                }}
                className={cn(
                  "flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 text-[12.5px] font-semibold transition",
                  tab === key
                    ? "bg-white text-navy-900 shadow-xs"
                    : "text-navy-500 hover:text-navy-800",
                )}
              >
                {label}
                <span
                  className={cn(
                    "rounded-full px-1.5 py-0.5 text-[10.5px]",
                    tab === key ? "bg-indigo-50 text-indigo-700" : "bg-slate-200/80 text-navy-600",
                  )}
                >
                  {count}
                </span>
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {tab === "commissions" && (
              <select
                value={commissionFilter}
                onChange={(e) => setCommissionFilter(e.target.value)}
                className="h-9 rounded-lg border border-slate-200 bg-white px-3 text-[12.5px] text-navy-800 outline-none focus:border-indigo-500"
              >
                <option value="ALL">Semua Status</option>
                <option value="PENDING">PENDING</option>
                <option value="APPROVED">APPROVED</option>
                <option value="CANCELLED">CANCELLED</option>
              </select>
            )}
            {tab === "payouts" && (
              <select
                value={payoutFilter}
                onChange={(e) => setPayoutFilter(e.target.value)}
                className="h-9 rounded-lg border border-slate-200 bg-white px-3 text-[12.5px] text-navy-800 outline-none focus:border-indigo-500"
              >
                <option value="ALL">Semua Status</option>
                <option value="REQUESTED">REQUESTED</option>
                <option value="PROCESSING">PROCESSING</option>
                <option value="PAID">PAID</option>
                <option value="REJECTED">REJECTED</option>
              </select>
            )}
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-navy-400" />
              <input
                type="search"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Cari partner, email, kode…"
                className="h-9 w-56 rounded-lg border border-slate-200 bg-white pr-3 pl-8 text-[12.5px] text-navy-900 outline-none focus:border-indigo-500"
              />
            </div>
          </div>
        </div>

        {tab === "partners" && (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[940px] text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-slate-200 text-[11px] font-semibold tracking-wider text-navy-500 uppercase">
                  <th className="pb-2.5 pr-3">Partner</th>
                  <th className="pb-2.5 pr-3">Kode</th>
                  <th className="pb-2.5 pr-3">Rekening</th>
                  <th className="pb-2.5 pr-3 text-right">Klik</th>
                  <th className="pb-2.5 pr-3 text-right">Referral</th>
                  <th className="pb-2.5 pr-3 text-right">Komisi</th>
                  <th className="pb-2.5 pr-3">Komisi %</th>
                  <th className="pb-2.5 pr-3">Status</th>
                  <th className="pb-2.5 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {partnersQ.isLoading ? (
                  <tr>
                    <td colSpan={9} className="py-8 text-center text-navy-400">
                      Memuat data partner…
                    </td>
                  </tr>
                ) : partners.length === 0 ? (
                  <tr>
                    <td colSpan={9} className="py-8 text-center text-navy-400">
                      Belum ada partner affiliate.
                    </td>
                  </tr>
                ) : (
                  partners.map((p) => {
                    const draftPct = pctDraft[p.id] ?? String(p.commission_pct);
                    const nextPct = Number(draftPct);
                    const pctChanged = Number.isFinite(nextPct) && nextPct !== p.commission_pct;
                    const busy = updatePartner.isPending && updatePartner.variables?.id === p.id;
                    const bankKey = `partners:${p.id}`;
                    const revealedNo = revealedBanks[bankKey];
                    const isRevealing = revealingKey === bankKey;
                    const hasBank = Boolean(p.bank_name || p.bank_account_no);
                    return (
                      <tr key={p.id} className="hover:bg-slate-50/70">
                        <td className="py-3 pr-3">
                          <p className="font-semibold text-navy-900">{p.full_name}</p>
                          <p className="text-[11.5px] text-navy-500">{p.email}</p>
                          <p className="text-[10.5px] text-navy-400">
                            Gabung: {formatDateTime(p.created_at)}
                          </p>
                        </td>
                        <td className="py-3 pr-3">
                          <code className="rounded bg-slate-100 px-1.5 py-0.5 text-[11.5px] font-semibold text-navy-800">
                            {p.referral_code}
                          </code>
                        </td>
                        <td className="py-3 pr-3">
                          {!hasBank ? (
                            <span className="text-[11.5px] text-navy-400">Belum diisi</span>
                          ) : (
                            <div>
                              <p className="font-medium text-navy-900">{p.bank_name || "—"}</p>
                              <div className="mt-0.5 flex items-center gap-1">
                                <span className="font-mono text-[11.5px] text-navy-700">
                                  {revealedNo ?? (p.bank_account_no || "—")}
                                </span>
                                {p.bank_account_no && (
                                  <button
                                    type="button"
                                    disabled={isRevealing}
                                    onClick={() => void toggleBankReveal("partners", p.id)}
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
                                    className="inline-flex h-5 w-5 items-center justify-center rounded-md text-navy-400 transition hover:bg-slate-200/70 hover:text-navy-800 disabled:opacity-50"
                                  >
                                    {isRevealing ? (
                                      <Loader2 className="h-3 w-3 animate-spin" />
                                    ) : revealedNo ? (
                                      <EyeOff className="h-3.5 w-3.5 text-indigo-600" />
                                    ) : (
                                      <Eye className="h-3.5 w-3.5" />
                                    )}
                                  </button>
                                )}
                                {revealedNo && (
                                  <button
                                    type="button"
                                    onClick={() => void copyAccountNo(bankKey, revealedNo)}
                                    title="Salin nomor rekening"
                                    aria-label="Salin nomor rekening"
                                    className="inline-flex h-5 w-5 items-center justify-center rounded-md text-navy-400 transition hover:bg-slate-200/70 hover:text-navy-800"
                                  >
                                    {copiedKey === bankKey ? (
                                      <Check className="h-3 w-3 text-emerald-600" />
                                    ) : (
                                      <Copy className="h-3 w-3" />
                                    )}
                                  </button>
                                )}
                              </div>
                              <p className="text-[11px] text-navy-400">
                                a.n. {p.bank_account_holder || "—"}
                              </p>
                            </div>
                          )}
                        </td>
                        <td className="py-3 pr-3 text-right tabular-nums text-navy-700">
                          {fmtNum(p.total_clicks)}
                        </td>
                        <td className="py-3 pr-3 text-right tabular-nums text-navy-700">
                          {fmtNum(p.total_referrals)}
                        </td>
                        <td className="py-3 pr-3 text-right">
                          <p className="font-semibold tabular-nums text-navy-900">
                            {formatIDR(p.total_commission)}
                          </p>
                          <p className="text-[10.5px] text-navy-400">
                            Cair: {formatIDR(p.total_paid_out)}
                          </p>
                        </td>
                        <td className="py-3 pr-3">
                          <div className="flex items-center gap-1">
                            <input
                              type="number"
                              min={0}
                              max={100}
                              step="0.5"
                              value={draftPct}
                              onChange={(e) =>
                                setPctDraft((prev) => ({ ...prev, [p.id]: e.target.value }))
                              }
                              className="h-8 w-16 rounded-lg border border-slate-200 px-2 text-right text-[12px] tabular-nums outline-none focus:border-indigo-500"
                            />
                            <span className="text-[11.5px] text-navy-400">%</span>
                          </div>
                        </td>
                        <td className="py-3 pr-3">
                          <span
                            className={cn(
                              "inline-flex rounded-full border px-2 py-0.5 text-[10.5px] font-semibold",
                              PARTNER_STATUS_STYLE[p.status] ?? "bg-slate-100 text-slate-600",
                            )}
                          >
                            {p.status}
                          </span>
                        </td>
                        <td className="py-3 text-right">
                          <div className="flex items-center justify-end gap-1.5">
                            {pctChanged && (
                              <Button
                                size="sm"
                                disabled={busy || !Number.isFinite(nextPct) || nextPct < 0 || nextPct > 100}
                                onClick={() =>
                                  updatePartner.mutate({
                                    id: p.id,
                                    status: p.status,
                                    commission_pct: nextPct,
                                  })
                                }
                              >
                                Simpan %
                              </Button>
                            )}
                            <Button
                              size="sm"
                              variant={p.status === "ACTIVE" ? "secondary" : "primary"}
                              disabled={busy}
                              onClick={() => {
                                const targetPct = Number.isFinite(nextPct) ? nextPct : p.commission_pct;
                                if (p.status === "ACTIVE") {
                                  setSuspendTarget({ partner: p, nextPct: targetPct });
                                  return;
                                }
                                updatePartner.mutate({
                                  id: p.id,
                                  status: "ACTIVE",
                                  commission_pct: targetPct,
                                });
                              }}
                            >
                              {p.status === "ACTIVE" ? (
                                <>
                                  <Ban className="mr-1 h-3 w-3" />
                                  Suspend
                                </>
                              ) : (
                                <>
                                  <CheckCircle2 className="mr-1 h-3 w-3" />
                                  Aktifkan
                                </>
                              )}
                            </Button>
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        )}

        {tab === "commissions" && (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[780px] text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-slate-200 text-[11px] font-semibold tracking-wider text-navy-500 uppercase">
                  <th className="pb-2.5 pr-3">Tanggal</th>
                  <th className="pb-2.5 pr-3">Partner</th>
                  <th className="pb-2.5 pr-3">Invoice</th>
                  <th className="pb-2.5 pr-3 text-right">Nilai Transaksi</th>
                  <th className="pb-2.5 pr-3 text-right">Komisi</th>
                  <th className="pb-2.5 text-right">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {commissionsQ.isLoading ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-navy-400">
                      Memuat data komisi…
                    </td>
                  </tr>
                ) : commissions.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-8 text-center text-navy-400">
                      Belum ada data komisi.
                    </td>
                  </tr>
                ) : (
                  commissions.map((c) => (
                    <tr key={c.id} className="hover:bg-slate-50/70">
                      <td className="py-3 pr-3 whitespace-nowrap text-navy-500">
                        {formatDateTime(c.created_at)}
                      </td>
                      <td className="py-3 pr-3">
                        <p className="font-semibold text-navy-900">{c.partner_name}</p>
                        <p className="text-[11.5px] text-navy-500">
                          {c.partner_email} · {c.referral_code}
                        </p>
                      </td>
                      <td className="py-3 pr-3 font-mono text-[12px] text-navy-800">
                        {c.invoice_no || "—"}
                      </td>
                      <td className="py-3 pr-3 text-right tabular-nums text-navy-700">
                        {formatIDR(c.gross_amount)}
                      </td>
                      <td className="py-3 pr-3 text-right">
                        <p className="font-semibold tabular-nums text-navy-900">
                          {formatIDR(c.commission_amount)}
                        </p>
                        <p className="text-[10.5px] text-navy-400">{c.commission_pct}%</p>
                      </td>
                      <td className="py-3 text-right">
                        <select
                          value={c.status}
                          disabled={updateCommission.isPending && updateCommission.variables?.id === c.id}
                          onChange={(e) =>
                            updateCommission.mutate({ id: c.id, status: e.target.value })
                          }
                          className={cn(
                            "h-8 rounded-lg border px-2 text-[11.5px] font-semibold outline-none",
                            COMMISSION_STATUS_STYLE[c.status] ?? "border-slate-200 bg-white",
                          )}
                        >
                          <option value="PENDING">PENDING</option>
                          <option value="APPROVED">APPROVED</option>
                          <option value="CANCELLED">CANCELLED</option>
                        </select>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}

        {tab === "payouts" && (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[880px] text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-slate-200 text-[11px] font-semibold tracking-wider text-navy-500 uppercase">
                  <th className="pb-2.5 pr-3">Diajukan</th>
                  <th className="pb-2.5 pr-3">Partner</th>
                  <th className="pb-2.5 pr-3">Rekening</th>
                  <th className="pb-2.5 pr-3 text-right">Nominal</th>
                  <th className="pb-2.5 pr-3">Status</th>
                  <th className="pb-2.5 pr-3">Catatan Admin</th>
                  <th className="pb-2.5 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {payoutsQ.isLoading ? (
                  <tr>
                    <td colSpan={7} className="py-8 text-center text-navy-400">
                      Memuat permintaan pencairan…
                    </td>
                  </tr>
                ) : payouts.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-8 text-center text-navy-400">
                      Belum ada permintaan pencairan.
                    </td>
                  </tr>
                ) : (
                  payouts.map((py) => {
                    const draft = payoutDraft[py.id] ?? { status: py.status, notes: py.notes ?? "" };
                    const changed = draft.status !== py.status || draft.notes !== (py.notes ?? "");
                    const busy = updatePayout.isPending && updatePayout.variables?.id === py.id;
                    const bankKey = `payouts:${py.id}`;
                    const revealedNo = revealedBanks[bankKey];
                    const isRevealing = revealingKey === bankKey;
                    return (
                      <tr key={py.id} className="hover:bg-slate-50/70">
                        <td className="py-3 pr-3 whitespace-nowrap text-navy-500">
                          <p>{formatDateTime(py.requested_at)}</p>
                          {py.paid_at && (
                            <p className="text-[10.5px] text-emerald-600">
                              Dibayar: {formatDateTime(py.paid_at)}
                            </p>
                          )}
                        </td>
                        <td className="py-3 pr-3">
                          <p className="font-semibold text-navy-900">{py.partner_name}</p>
                          <p className="text-[11.5px] text-navy-500">{py.partner_email}</p>
                        </td>
                        <td className="py-3 pr-3">
                          <p className="font-medium text-navy-900">{py.bank_name || "—"}</p>
                          <div className="mt-0.5 flex items-center gap-1">
                            <span className="font-mono text-[11.5px] text-navy-700">
                              {revealedNo ?? (py.bank_account_no || "—")}
                            </span>
                            {py.bank_account_no && (
                              <button
                                type="button"
                                disabled={isRevealing}
                                onClick={() => void toggleBankReveal("payouts", py.id)}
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
                                className="inline-flex h-5 w-5 items-center justify-center rounded-md text-navy-400 transition hover:bg-slate-200/70 hover:text-navy-800 disabled:opacity-50"
                              >
                                {isRevealing ? (
                                  <Loader2 className="h-3 w-3 animate-spin" />
                                ) : revealedNo ? (
                                  <EyeOff className="h-3.5 w-3.5 text-indigo-600" />
                                ) : (
                                  <Eye className="h-3.5 w-3.5" />
                                )}
                              </button>
                            )}
                            {revealedNo && (
                              <button
                                type="button"
                                onClick={() => void copyAccountNo(bankKey, revealedNo)}
                                title="Salin nomor rekening"
                                aria-label="Salin nomor rekening"
                                className="inline-flex h-5 w-5 items-center justify-center rounded-md text-navy-400 transition hover:bg-slate-200/70 hover:text-navy-800"
                              >
                                {copiedKey === bankKey ? (
                                  <Check className="h-3 w-3 text-emerald-600" />
                                ) : (
                                  <Copy className="h-3 w-3" />
                                )}
                              </button>
                            )}
                          </div>
                          <p className="text-[11px] text-navy-400">
                            a.n. {py.bank_account_holder || "—"}
                          </p>
                        </td>
                        <td className="py-3 pr-3 text-right font-bold tabular-nums text-navy-900">
                          {formatIDR(py.amount)}
                        </td>
                        <td className="py-3 pr-3">
                          <select
                            value={draft.status}
                            onChange={(e) =>
                              setPayoutDraft((prev) => ({
                                ...prev,
                                [py.id]: { ...draft, status: e.target.value },
                              }))
                            }
                            className={cn(
                              "h-8 rounded-lg border px-2 text-[11.5px] font-semibold outline-none",
                              PAYOUT_STATUS_STYLE[draft.status] ?? "border-slate-200 bg-white",
                            )}
                          >
                            <option value="REQUESTED">REQUESTED</option>
                            <option value="PROCESSING">PROCESSING</option>
                            <option value="PAID">PAID</option>
                            <option value="REJECTED">REJECTED</option>
                          </select>
                        </td>
                        <td className="py-3 pr-3">
                          <input
                            type="text"
                            value={draft.notes}
                            onChange={(e) =>
                              setPayoutDraft((prev) => ({
                                ...prev,
                                [py.id]: { ...draft, notes: e.target.value },
                              }))
                            }
                            placeholder="Catatan transfer / alasan…"
                            className="h-8 w-44 rounded-lg border border-slate-200 px-2.5 text-[12px] outline-none focus:border-indigo-500"
                          />
                        </td>
                        <td className="py-3 text-right">
                          <Button
                            size="sm"
                            disabled={busy || !changed}
                            onClick={() =>
                              updatePayout.mutate({
                                id: py.id,
                                status: draft.status,
                                notes: draft.notes,
                              })
                            }
                          >
                            Simpan
                          </Button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        )}
      </SectionCard>

      {suspendTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-[2px]"
          role="dialog"
          aria-modal="true"
          aria-labelledby="suspend-partner-title"
          onClick={() => {
            if (!updatePartner.isPending) setSuspendTarget(null);
          }}
        >
          <div
            className="w-full max-w-md overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-3 border-b border-slate-100 px-5 pt-5 pb-4">
              <div className="flex items-start gap-3">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-rose-50 text-rose-600 ring-1 ring-rose-100">
                  <AlertTriangle className="h-5 w-5" />
                </span>
                <div>
                  <h3
                    id="suspend-partner-title"
                    className="text-[15.5px] font-bold tracking-tight text-navy-900"
                  >
                    Nonaktifkan Partner?
                  </h3>
                  <p className="mt-0.5 text-[12.5px] text-navy-500">
                    Tindakan ini dapat diaktifkan kembali kapan saja.
                  </p>
                </div>
              </div>
              <button
                type="button"
                aria-label="Tutup popup"
                disabled={updatePartner.isPending}
                onClick={() => setSuspendTarget(null)}
                className="rounded-lg p-1.5 text-navy-400 transition hover:bg-slate-100 hover:text-navy-700 disabled:opacity-50"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="space-y-3.5 px-5 py-4">
              <div className="rounded-xl border border-slate-200/80 bg-slate-50/80 px-3.5 py-3">
                <div className="flex items-center justify-between gap-2">
                  <p className="truncate text-[13.5px] font-semibold text-navy-900">
                    {suspendTarget.partner.full_name}
                  </p>
                  <code className="shrink-0 rounded-md bg-white px-2 py-0.5 text-[11px] font-semibold text-navy-700 ring-1 ring-slate-200">
                    {suspendTarget.partner.referral_code}
                  </code>
                </div>
                <p className="mt-0.5 truncate text-[12px] text-navy-500">
                  {suspendTarget.partner.email}
                </p>
              </div>

              <div className="rounded-xl border border-rose-100 bg-rose-50/70 px-3.5 py-2.5 text-[12.5px] leading-relaxed text-rose-800">
                <p>
                  Semua sesi login aktif milik{" "}
                  <span className="font-semibold">{suspendTarget.partner.full_name}</span> akan
                  langsung dicabut dan partner tidak dapat mengakses Affiliate Portal hingga
                  diaktifkan kembali.
                </p>
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 border-t border-slate-100 bg-slate-50/60 px-5 py-3.5">
              <Button
                variant="secondary"
                size="sm"
                disabled={updatePartner.isPending}
                onClick={() => setSuspendTarget(null)}
              >
                Batal
              </Button>
              <button
                type="button"
                disabled={updatePartner.isPending}
                onClick={() =>
                  updatePartner.mutate({
                    id: suspendTarget.partner.id,
                    status: "SUSPENDED",
                    commission_pct: suspendTarget.nextPct,
                  })
                }
                className="inline-flex h-8 items-center justify-center gap-1.5 rounded-lg bg-rose-600 px-3.5 text-[12.5px] font-semibold text-white shadow-xs transition hover:bg-rose-700 focus:ring-2 focus:ring-rose-500/30 focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
              >
                {updatePartner.isPending ? (
                  <>
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    Menonaktifkan…
                  </>
                ) : (
                  <>
                    <Ban className="h-3.5 w-3.5" />
                    Ya, Nonaktifkan
                  </>
                )}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
