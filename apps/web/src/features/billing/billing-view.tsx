"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, CreditCard, Gift, RefreshCw, ShieldCheck } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  ConfirmDialog,
  EnterpriseDataTable,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import {
  BILLING_PERIODS,
  formatRupiah,
  invoiceMethod,
  periodInfo,
  periodPrice,
  type BillingPeriod,
} from "@/features/backoffice/api";
import { TokenTab } from "./token-tab";
import { BoStatus, SectionCard } from "@/features/backoffice/ui";

type Gateway = {
  enabled: boolean;
  client_key: string;
  snap_js_url: string;
  is_production: boolean;
};
type PublicPlan = {
  id: string;
  code: string;
  name: string;
  description: string;
  price_monthly: number;
  price_yearly: number;
  price_quarterly: number;
  price_semiannual: number;
  max_users: number;
  max_stores: number;
  max_orders_monthly: number;
  retention_months: number;
  modules: string[];
};
type Entitlement = {
  has_plan: boolean;
  plan_code: string;
  plan_name: string;
  status: string;
  billing_period: string;
  expires_at: string | null;
  used_users: number;
  used_stores: number;
  max_orders_monthly: number;
  used_orders_month: number;
  orders_exceeded: boolean;
  orders_included: boolean;
};
type Invoice = {
  invoice_no: string;
  plan_name: string;
  type: string;
  description: string;
  amount: number;
  payment_provider: string;
  payment_method: string;
  status: "PENDING" | "PAID" | "FAILED" | "REFUNDED" | "CANCELLED";
  snap_token: string;
  redirect_url: string;
  paid_at: string | null;
  created_at: string;
};
type CheckoutResult = {
  invoice_no: string;
  amount: number;
  snap_token: string;
  redirect_url: string;
  client_key: string;
  snap_js_url: string;
};

type SnapCallbacks = {
  onSuccess?: () => void;
  onPending?: () => void;
  onError?: () => void;
  onClose?: () => void;
};
declare global {
  interface Window {
    snap?: { pay: (token: string, cb: SnapCallbacks) => void };
  }
}

const MODULE_LABEL: Record<string, string> = {
  SENTRIX: "Inventori",
  COMMERCE: "Commerce & pesanan",
  PROCURE: "Procure (pembelian)",
  INSIGHT: "Insight analitik",
  GROWTH: "Growth (iklan & promo)",
  FINANCE: "Finance (laba rugi)",
};

/** Loads Midtrans snap.js once, with the merchant's client key. */
function loadSnap(src: string, clientKey: string): Promise<void> {
  if (window.snap) return Promise.resolve();
  const existing = document.getElementById(
    "midtrans-snap",
  ) as HTMLScriptElement | null;
  return new Promise((resolve, reject) => {
    const s = existing ?? document.createElement("script");
    s.addEventListener("load", () => resolve(), { once: true });
    s.addEventListener(
      "error",
      () => reject(new Error("Gagal memuat Midtrans")),
      { once: true },
    );
    if (!existing) {
      s.id = "midtrans-snap";
      s.src = src;
      s.async = true;
      s.setAttribute("data-client-key", clientKey);
      document.body.appendChild(s);
    }
  });
}

export function BillingView() {
  const qc = useQueryClient();
  const canManage = useCan("merchant:manage");
  const params = useSearchParams();
  const [tab, setTab] = useState<"plans" | "token">(
    params.get("tab") === "token" ? "token" : "plans",
  );
  // Each plan card has its own billing period and optional quota add-on.
  const [periodOf, setPeriodOf] = useState<Record<string, BillingPeriod>>({});
  const [addOnOf, setAddOnOf] = useState<Record<string, string>>({});
  const planPeriod = (id: string): BillingPeriod => periodOf[id] ?? "MONTHLY";
  const [paying, setPaying] = useState<string | null>(null);
  const [notice, setNotice] = useState<{
    tone: "success" | "error" | "info" | "warning";
    text: string;
  } | null>(null);

  const gateway = useQuery({
    queryKey: ["billing", "config"],
    queryFn: () => api<Gateway>("/billing/config"),
  });
  // Order-quota packages that can be bought together with a paid plan (one payment).
  const quotaPackages = useQuery({
    queryKey: ["billing", "tokens"],
    queryFn: () =>
      api<{
        packages: {
          id: string;
          name: string;
          tokens: number;
          bonus: number;
          price: number;
        }[];
      }>("/billing/tokens"),
    select: (d) => d.packages,
  });
  const plans = useQuery({
    queryKey: ["billing", "plans"],
    queryFn: async () =>
      (await api<{ data: PublicPlan[] }>("/billing/plans")).data,
  });
  const sub = useQuery({
    queryKey: ["subscription"],
    queryFn: () => api<Entitlement>("/subscription"),
  });
  const invoices = useQuery({
    queryKey: ["billing", "transactions"],
    queryFn: async () =>
      (await api<{ data: Invoice[] }>("/billing/transactions")).data,
    enabled: canManage,
  });

  const refreshAll = useCallback(() => {
    qc.invalidateQueries({ queryKey: ["billing"] });
    qc.invalidateQueries({ queryKey: ["subscription"] });
    qc.invalidateQueries({ queryKey: ["me"] });
  }, [qc]);

  // Ask Midtrans for the final status (the webhook cannot reach localhost, and
  // it can arrive after the buyer is back on this page).
  const checkStatus = useCallback(
    async (invoiceNo: string, quiet = false) => {
      try {
        const { status } = await api<{ status: string }>(
          `/billing/transactions/${encodeURIComponent(invoiceNo)}/refresh`,
          { method: "POST" },
        );
        const isTopup = invoiceNo.startsWith("INV-TKN-");
        if (status === "PAID")
          setNotice({
            tone: "success",
            text: isTopup
              ? `Pembayaran ${invoiceNo} berhasil. Kuota pesanan sudah ditambahkan ke akun Anda.`
              : `Pembayaran ${invoiceNo} berhasil. Paket Anda sudah aktif.`,
          });
        else if (status === "PENDING") {
          if (!quiet)
            setNotice({
              tone: "info",
              text: `${invoiceNo} menunggu pembayaran. Selesaikan sesuai instruksi Midtrans, status akan diperbarui otomatis.`,
            });
        } else if (!quiet)
          setNotice({
            tone: "warning",
            text: `${invoiceNo}: pembayaran ${status === "CANCELLED" ? "dibatalkan/kedaluwarsa" : "gagal"}.`,
          });
        refreshAll();
        if (status === "PAID" && !isTopup)
          setTimeout(() => window.location.reload(), 1500); // menus follow the new plan
      } catch (err) {
        if (!quiet) setNotice({ tone: "error", text: errorMessage(err) });
      }
    },
    [refreshAll],
  );

  // Back from a Snap redirect: /billing?order_id=INV-...&transaction_status=...
  const handledReturn = useRef(false);
  useEffect(() => {
    const order = params.get("order_id");
    if (order && canManage && !handledReturn.current) {
      handledReturn.current = true;
      checkStatus(order);
    }
  }, [params, canManage, checkStatus]);

  async function openSnap(
    token: string,
    redirectURL: string,
    invoiceNo: string,
  ) {
    const g = gateway.data;
    try {
      if (!g?.enabled) throw new Error("gateway");
      await loadSnap(g.snap_js_url, g.client_key);
      window.snap!.pay(token, {
        onSuccess: () => checkStatus(invoiceNo),
        onPending: () => checkStatus(invoiceNo),
        onError: () => checkStatus(invoiceNo),
        onClose: () => checkStatus(invoiceNo, true),
      });
    } catch {
      // Popup unavailable (blocked script, CSP, …): use the hosted payment page.
      if (redirectURL) window.location.assign(redirectURL);
    }
  }

  const [freeConfirm, setFreeConfirm] = useState<PublicPlan | null>(null);
  const currentIsFree =
    !!sub.data?.has_plan &&
    !!plans.data?.some(
      (x) =>
        x.code === sub.data?.plan_code &&
        x.price_monthly <= 0 &&
        x.price_yearly <= 0,
    );
  const isFree = (p: PublicPlan) => p.price_monthly <= 0 && p.price_yearly <= 0;

  async function activateFree(plan: PublicPlan) {
    setNotice(null);
    setPaying(plan.id);
    try {
      await api("/billing/free-plan", {
        method: "POST",
        body: { plan_id: plan.id },
      });
      setNotice({
        tone: "success",
        text: `Paket ${plan.name} aktif. Menu menyesuaikan paket baru…`,
      });
      refreshAll();
      setTimeout(() => window.location.reload(), 1500); // menus follow the new plan
    } catch (err) {
      setNotice({ tone: "error", text: errorMessage(err) });
    } finally {
      setPaying(null);
      setFreeConfirm(null);
    }
  }

  function choose(plan: PublicPlan) {
    if (!isFree(plan)) return buy(plan);
    // Leaving a running paid plan gives up its remaining period: confirm first.
    const paidRunning =
      s?.has_plan &&
      s.status === "ACTIVE" &&
      plans.data?.some((x) => x.code === s.plan_code && !isFree(x));
    if (paidRunning) setFreeConfirm(plan);
    else activateFree(plan);
  }

  async function buy(plan: PublicPlan) {
    setNotice(null);
    setPaying(plan.id);
    try {
      const res = await api<CheckoutResult>("/billing/checkout", {
        method: "POST",
        body: {
          plan_id: plan.id,
          billing_period: planPeriod(plan.id),
          ...(addOnOf[plan.id] ? { package_id: addOnOf[plan.id] } : {}),
        },
      });
      refreshAll();
      await openSnap(res.snap_token, res.redirect_url, res.invoice_no);
    } catch (err) {
      setNotice({ tone: "error", text: errorMessage(err) });
    } finally {
      setPaying(null);
    }
  }

  const s = sub.data;
  const g = gateway.data;
  // Discount of a period versus paying monthly for the same months.
  const periodSaving = (p: PublicPlan, period: BillingPeriod) =>
    p.price_monthly > 0
      ? Math.round(
          (1 -
            periodPrice(p, period) /
              (p.price_monthly * periodInfo(period).months)) *
            100,
        )
      : 0;

  const columns: TableColumn<Invoice>[] = [
    {
      key: "invoice",
      header: "Invoice",
      sortValue: (i) => i.invoice_no,
      render: (i) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-navy-900">
            {i.invoice_no}
          </p>
          <p className="text-[11.5px] text-navy-500">
            {i.description || i.plan_name}
          </p>
        </div>
      ),
    },
    {
      key: "amount",
      header: "Nominal",
      align: "right",
      sortValue: (i) => i.amount,
      render: (i) => (
        <span className="font-semibold tabular-nums">
          {formatRupiah(i.amount)}
        </span>
      ),
    },
    {
      key: "method",
      header: "Metode",
      sortValue: (i) => invoiceMethod(i),
      csvValue: (i) => invoiceMethod(i),
      render: (i) => <span className="text-[12px]">{invoiceMethod(i)}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (i) => i.status,
      csvValue: (i) => i.status,
      render: (i) => <BoStatus status={i.status} />,
    },
    {
      key: "date",
      header: "Tanggal",
      sortValue: (i) => i.created_at,
      csvValue: (i) => i.created_at,
      render: (i) => (
        <span className="text-[12px]">
          {formatDateTime(i.paid_at ?? i.created_at)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Aksi",
      align: "right",
      render: (i) =>
        i.status === "PENDING" && i.payment_provider === "MIDTRANS" ? (
          <div className="flex justify-end gap-1.5">
            {i.snap_token && (
              <Button
                size="sm"
                onClick={() =>
                  openSnap(i.snap_token, i.redirect_url, i.invoice_no)
                }
              >
                Lanjutkan bayar
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() => checkStatus(i.invoice_no)}
              aria-label={`Cek status ${i.invoice_no}`}
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </Button>
          </div>
        ) : null,
    },
  ];

  return (
    <div>
      <EnterprisePageHeader
        category="Akun"
        title="Langganan & Pembayaran"
        description="Pilih paket PROViO atau top up kuota pesanan, lalu bayar langsung melalui Midtrans: kartu, transfer bank/VA, QRIS, dan e-wallet."
      />

      {notice && (
        <Alert tone={notice.tone} className="mb-4">
          {notice.text}
        </Alert>
      )}
      {g && !g.enabled && (
        <Alert tone="warning" className="mb-4">
          Pembayaran online belum diaktifkan. Hubungi tim PROViO lewat menu
          Bantuan &amp; Feedback untuk aktivasi paket.
        </Alert>
      )}
      {g?.enabled && !g.is_production && (
        <Alert tone="info" className="mb-4">
          Mode sandbox Midtrans: tidak ada uang sungguhan yang ditagih.
        </Alert>
      )}
      {!canManage && (
        <Alert tone="info" className="mb-4">
          Hanya Owner atau admin seller yang dapat membeli atau memperpanjang
          paket.
        </Alert>
      )}

      <div
        className="mb-4 inline-flex rounded-xl bg-black/[0.05] p-1"
        role="tablist"
        aria-label="Jenis pembelian"
      >
        {(
          [
            ["plans", "Paket Langganan"],
            ["token", "Top Up Kuota Pesanan"],
          ] as const
        ).map(([v, l]) => (
          <button
            key={v}
            role="tab"
            aria-selected={tab === v}
            onClick={() => {
              setTab(v);
              window.history.replaceState(
                null,
                "",
                v === "token" ? "/billing?tab=token" : "/billing",
              );
            }}
            className={cn(
              "rounded-lg px-4 py-1.5 text-[13px] font-medium transition",
              tab === v
                ? "bg-white text-navy-900 shadow-sm"
                : "text-navy-500 hover:text-navy-900",
            )}
          >
            {l}
          </button>
        ))}
      </div>

      {tab === "token" && (
        <TokenTab
          canManage={canManage}
          gatewayEnabled={!!g?.enabled}
          openSnap={openSnap}
          onError={(text) => setNotice({ tone: "error", text })}
        />
      )}

      {tab === "plans" && (
        <>
          <SectionCard title="Paket saat ini" className="mb-4">
            {s?.has_plan ? (
              <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-[13px]">
                <span className="text-[16px] font-semibold text-navy-900">
                  {s.plan_name}
                </span>
                <BoStatus status={s.status} />
                {currentIsFree ? (
                  <span className="text-navy-500">Gratis</span>
                ) : (
                  <>
                    <span className="text-navy-500">
                      {periodInfo(s.billing_period).label}
                    </span>
                    <span className="text-navy-500">
                      Berlaku sampai {formatDateTime(s.expires_at)}
                    </span>
                  </>
                )}
                <span
                  className={cn(
                    "text-navy-500",
                    s.orders_exceeded && "font-semibold text-red-600",
                  )}
                >
                  {s.orders_included
                    ? "Kuota gratis terpakai"
                    : "Pesanan bulan ini"}{" "}
                  {formatNumber(s.used_orders_month)}
                  {s.max_orders_monthly > 0
                    ? ` / ${formatNumber(s.max_orders_monthly)}`
                    : ""}
                </span>
              </div>
            ) : (
              <p className="text-[13px] text-navy-500">
                Belum ada paket. Akun Anda saat ini dapat memakai semua modul.
              </p>
            )}
            {s?.orders_exceeded &&
              (s.orders_included ? (
                <Alert tone="info" className="mt-3">
                  Kuota gratis {formatNumber(s.max_orders_monthly)} pesanan
                  bulan ini sudah habis. Pesanan berikutnya memakai kuota
                  pesanan hasil top up, lihat tab Top Up Kuota Pesanan.
                </Alert>
              ) : (
                <Alert tone="warning" className="mt-3">
                  Batas maksimum {formatNumber(s.max_orders_monthly)}{" "}
                  pesanan/bulan paket {s.plan_name} sudah tercapai. Pesanan
                  tetap tersinkron agar stok marketplace aman, tetapi silakan
                  upgrade paket.
                </Alert>
              ))}
          </SectionCard>

          <h2 className="mb-3 text-[15px] font-semibold text-navy-900">
            Pilih paket
          </h2>

          {/* All plans in one row on desktop; stacked on phones, 2 per row on tablets. */}
          <div
            className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:[grid-template-columns:repeat(var(--plan-cols),minmax(0,1fr))]"
            style={
              {
                "--plan-cols": Math.max(1, plans.data?.length ?? 1),
              } as React.CSSProperties
            }
          >
            {(plans.data ?? []).map((p) => {
              const current = s?.has_plan && s.plan_code === p.code;
              const period = planPeriod(p.id);
              const price = periodPrice(p, period);
              const saving = periodSaving(p, period);
              const addOnPkg = quotaPackages.data?.find(
                (x) => x.id === addOnOf[p.id],
              );
              return (
                <div
                  key={p.id}
                  className={cn(
                    "flex flex-col rounded-2xl border bg-white p-5 shadow-xs",
                    current
                      ? "border-[#007aff] ring-1 ring-[#007aff]"
                      : "border-black/[0.06]",
                  )}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="text-[16px] font-semibold text-navy-900">
                        {p.name}
                      </p>
                      <p className="mt-0.5 text-[12.5px] text-navy-500">
                        {p.description}
                      </p>
                    </div>
                    {current && (
                      <span className="rounded-full bg-[#007aff] px-2 py-0.5 text-[10.5px] font-semibold text-white">
                        Paket Anda
                      </span>
                    )}
                  </div>
                  {!isFree(p) && (
                    <div
                      className="mt-4 grid grid-cols-4 gap-1 rounded-xl bg-black/[0.05] p-1"
                      role="radiogroup"
                      aria-label={`Periode paket ${p.name}`}
                    >
                      {BILLING_PERIODS.map(({ value: v, label: l }) => {
                        const off = periodSaving(p, v);
                        return (
                          <button
                            key={v}
                            type="button"
                            role="radio"
                            aria-checked={period === v}
                            onClick={() =>
                              setPeriodOf((x) => ({ ...x, [p.id]: v }))
                            }
                            className={cn(
                              "rounded-lg px-1 py-1.5 text-center text-[11.5px] leading-tight font-medium transition",
                              period === v
                                ? "bg-white text-navy-900 shadow-sm"
                                : "text-navy-500 hover:text-navy-900",
                            )}
                          >
                            {l}
                            {off > 0 && (
                              <span className="block text-[10px] font-semibold text-emerald-700">
                                -{off}%
                              </span>
                            )}
                          </button>
                        );
                      })}
                    </div>
                  )}
                  <p className="mt-4 text-[26px] font-bold tracking-[-0.02em] text-navy-900 tabular-nums">
                    {isFree(p) ? (
                      <>Gratis</>
                    ) : (
                      <>
                        {formatRupiah(price)}
                        <span className="text-[13px] font-medium text-navy-500">
                          /{periodInfo(period).unit}
                        </span>
                      </>
                    )}
                  </p>
                  {!isFree(p) && period !== "MONTHLY" && (
                    <p className="text-[12px] text-navy-500 tabular-nums">
                      setara{" "}
                      {formatRupiah(
                        Math.round(price / periodInfo(period).months),
                      )}
                      /bulan
                      {saving > 0 && (
                        <span className="font-medium text-emerald-700">
                          {" "}
                          · hemat {saving}%
                        </span>
                      )}
                    </p>
                  )}
                  <ul className="mt-4 flex-1 space-y-1.5 text-[13px] text-navy-700">
                    <li className="flex gap-2">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      {p.max_users
                        ? `${formatNumber(p.max_users)} user`
                        : "User tanpa batas"}
                    </li>
                    <li className="flex gap-2">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      {p.max_stores
                        ? `${formatNumber(p.max_stores)} toko`
                        : "Toko tanpa batas"}
                    </li>
                    {p.retention_months > 0 && (
                      <li className="flex gap-2">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                        {`Riwayat data disimpan ${p.retention_months % 12 === 0 ? `${p.retention_months / 12} tahun` : `${p.retention_months} bulan`}`}
                      </li>
                    )}
                    {isFree(p) && p.max_orders_monthly > 0 && (
                      <li className="flex gap-2">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                        {`Maks. ${formatNumber(p.max_orders_monthly)} pesanan/bulan`}
                      </li>
                    )}
                    {p.modules.map((m) => (
                      <li key={m} className="flex gap-2">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                        {MODULE_LABEL[m] ?? m}
                      </li>
                    ))}
                  </ul>
                  {isFree(p) ? (
                    <Button
                      className="mt-5 w-full"
                      variant={current ? "outline" : "primary"}
                      disabled={!canManage || !!current}
                      loading={paying === p.id}
                      onClick={() => choose(p)}
                    >
                      <Gift className="h-4 w-4" />
                      {current ? "Paket aktif" : `Pilih paket ${p.name}`}
                    </Button>
                  ) : (
                    <>
                      {canManage &&
                        g?.enabled &&
                        (quotaPackages.data?.length ?? 0) > 0 && (
                          <label className="mt-5 block">
                            <span className="mb-1 block text-[12px] font-medium text-navy-700">
                              Tambah kuota pesanan (opsional)
                            </span>
                            <select
                              aria-label={`Kuota pesanan tambahan untuk paket ${p.name}`}
                              value={addOnOf[p.id] ?? ""}
                              onChange={(e) =>
                                setAddOnOf((x) => ({
                                  ...x,
                                  [p.id]: e.target.value,
                                }))
                              }
                              className="h-9 w-full rounded-lg border border-line bg-white px-2.5 text-[12.5px] text-navy-900 focus:border-brand-500 focus:outline-none"
                            >
                              <option value="">Tanpa kuota tambahan</option>
                              {(quotaPackages.data ?? []).map((q) => (
                                <option key={q.id} value={q.id}>
                                  +{formatNumber(q.tokens + q.bonus)} pesanan ·{" "}
                                  {formatRupiah(q.price)}
                                </option>
                              ))}
                            </select>
                          </label>
                        )}
                      <Button
                        className="mt-3 w-full"
                        disabled={!canManage || !g?.enabled || price <= 0}
                        loading={paying === p.id}
                        onClick={() => choose(p)}
                      >
                        <CreditCard className="h-4 w-4" />
                        {current
                          ? "Perpanjang"
                          : s?.has_plan
                            ? "Ganti ke paket ini"
                            : "Langganan"}
                      </Button>
                    </>
                  )}
                  {!isFree(p) && addOnPkg && (
                    <p className="mt-2 text-center text-[11.5px] text-navy-500 tabular-nums">
                      Total {formatRupiah(price + addOnPkg.price)} (+ kuota{" "}
                      {formatNumber(addOnPkg.tokens + addOnPkg.bonus)} pesanan)
                    </p>
                  )}
                </div>
              );
            })}
          </div>
        </>
      )}

      <ConfirmDialog
        open={!!freeConfirm}
        onClose={() => setFreeConfirm(null)}
        onConfirm={() => freeConfirm && activateFree(freeConfirm)}
        title={`Pindah ke paket ${freeConfirm?.name ?? ""}?`}
        description={`Sisa masa aktif paket ${s?.plan_name ?? ""} akan hangus dan modul di luar paket ${freeConfirm?.name ?? ""} tidak bisa dibuka lagi.`}
        confirmLabel="Pindah paket"
        tone="danger"
      />

      {canManage && (
        <SectionCard
          title="Riwayat pembayaran"
          description="Invoice dari checkout Midtrans dan transaksi yang dicatat tim PROViO."
        >
          <EnterpriseDataTable
            data={invoices.data ?? []}
            columns={columns}
            getRowId={(i) => i.invoice_no}
            isLoading={invoices.isLoading}
            error={invoices.error}
            onRetry={() => invoices.refetch()}
            searchPlaceholder="Cari no. invoice…"
            searchMatcher={(i, q) =>
              i.invoice_no.toLowerCase().includes(q.toLowerCase())
            }
            exportFilename="riwayat-pembayaran-provio.csv"
            emptyTitle="Belum ada pembayaran"
          />
          <p className="mt-3 flex items-center gap-1.5 text-[11.5px] text-navy-500">
            <ShieldCheck className="h-3.5 w-3.5" /> Pembayaran diproses oleh
            Midtrans. PROViO tidak menyimpan data kartu Anda.
          </p>
        </SectionCard>
      )}
    </div>
  );
}
