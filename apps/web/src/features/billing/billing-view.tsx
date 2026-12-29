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
import { useSession } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n/locale-context";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import {
  BILLING_PERIODS,
  formatRupiah,
  invoiceMethod,
  periodInfo,
  periodPrice,
  retentionLabel,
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

const PPN_RATE = 0.11;

const MODULE_LABEL: Record<string, { id: string; en: string }> = {
  SENTRIX: { id: "Inventori", en: "Inventory" },
  COMMERCE: { id: "Commerce & pesanan", en: "Commerce & orders" },
  PROCURE: { id: "Procure (pembelian)", en: "Procure (purchasing)" },
  INSIGHT: { id: "Insight analitik", en: "Insight analytics" },
  GROWTH: { id: "Growth (iklan & promo)", en: "Growth (ads & promos)" },
  FINANCE: { id: "Finance (laba rugi)", en: "Finance (profit & loss)" },
};

const PERIOD_UNIT_EN: Record<string, string> = {
  bulan: "month",
  "3 bulan": "3 months",
  "6 bulan": "6 months",
  tahun: "year",
};

const PERIOD_LABEL_EN: Record<string, string> = {
  Bulanan: "Monthly",
  "Per 3 bulan": "Quarterly",
  "Per 6 bulan": "Semiannual",
  Tahunan: "Yearly",
};

const RETENTION_EN = (months: number) => {
  if (!months) return "unlimited";
  if (months % 12 === 0) {
    const y = months / 12;
    return `${y} ${y === 1 ? "year" : "years"}`;
  }
  return `${months} ${months === 1 ? "month" : "months"}`;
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
  const { locale, t } = useLocale();
  const me = useSession();
  const roleCode = (me.role_code || "").toUpperCase();
  const canManage =
    !!me.is_owner ||
    roleCode === "OWNER" ||
    roleCode === "MERCHANT" ||
    roleCode === "MERCHANT_OWNER" ||
    roleCode === "SELLER_OWNER";
  const qc = useQueryClient();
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
              ? t(
                  `Pembayaran ${invoiceNo} berhasil. Kuota pesanan sudah ditambahkan ke akun Anda.`,
                  `Payment ${invoiceNo} succeeded. Order quota has been added to your account.`,
                )
              : t(
                  `Pembayaran ${invoiceNo} berhasil. Paket Anda sudah aktif.`,
                  `Payment ${invoiceNo} succeeded. Your plan is now active.`,
                ),
          });
        else if (status === "PENDING") {
          if (!quiet)
            setNotice({
              tone: "info",
              text: t(
                `${invoiceNo} menunggu pembayaran. Selesaikan sesuai instruksi Midtrans, status akan diperbarui otomatis.`,
                `${invoiceNo} is awaiting payment. Complete the Midtrans instructions and the status will update automatically.`,
              ),
            });
        } else if (!quiet)
          setNotice({
            tone: "warning",
            text: t(
              `${invoiceNo}: pembayaran ${status === "CANCELLED" ? "dibatalkan/kedaluwarsa" : "gagal"}.`,
              `${invoiceNo}: payment ${status === "CANCELLED" ? "cancelled/expired" : "failed"}.`,
            ),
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
        text: t(
          `Paket ${plan.name} aktif. Menu menyesuaikan paket baru…`,
          `${plan.name} plan activated. Updating menus for your new plan…`,
        ),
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
      header: t("Nominal", "Amount"),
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
      header: t("Metode", "Method"),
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
      header: t("Tanggal", "Date"),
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
      header: t("Aksi", "Actions"),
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
                {t("Lanjutkan bayar", "Continue payment")}
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() => checkStatus(i.invoice_no)}
              aria-label={t(
                `Cek status ${i.invoice_no}`,
                `Check status ${i.invoice_no}`,
              )}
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
        category={t("Akun", "Account")}
        title={t("Langganan & Pembayaran", "Subscription & Billing")}
        description={t(
          "Pilih paket PROViO atau top up kuota pesanan, lalu bayar langsung melalui Midtrans: kartu, transfer bank/VA, QRIS, dan e-wallet.",
          "Choose a PROViO plan or top up order quota, then pay directly via Midtrans: cards, bank transfer/VA, QRIS, and e-wallets.",
        )}
      />

      {notice && (
        <Alert tone={notice.tone} className="mb-4">
          {notice.text}
        </Alert>
      )}
      {g && !g.enabled && (
        <Alert tone="warning" className="mb-4">
          {t(
            "Pembayaran online belum diaktifkan. Hubungi tim PROViO lewat menu Bantuan & Feedback untuk aktivasi paket.",
            "Online payments are not enabled yet. Contact the PROViO team via Help & Feedback to activate a plan.",
          )}
        </Alert>
      )}
      {g?.enabled && !g.is_production && (
        <Alert tone="info" className="mb-4">
          {t(
            "Mode sandbox Midtrans: tidak ada uang sungguhan yang ditagih.",
            "Midtrans sandbox mode: no real money will be charged.",
          )}
        </Alert>
      )}
      {!canManage && (
        <Alert tone="info" className="mb-4">
          {t(
            "Hanya Owner atau admin seller yang dapat membeli atau memperpanjang paket.",
            "Only the Owner or seller admin can purchase or renew a plan.",
          )}
        </Alert>
      )}

      <div
        className="mb-4 inline-flex rounded-xl bg-black/[0.05] p-1"
        role="tablist"
        aria-label={t("Jenis pembelian", "Purchase type")}
      >
        {(
          [
            ["plans", t("Paket Langganan", "Subscription Plans")],
            ["token", t("Top Up Kuota Pesanan", "Order Quota Top Up")],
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
          <SectionCard title={t("Paket saat ini", "Current plan")} className="mb-4">
            {s?.has_plan ? (
              <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-[13px]">
                <span className="text-[16px] font-semibold text-navy-900">
                  {s.plan_name}
                </span>
                <BoStatus status={s.status} />
                {currentIsFree ? (
                  <span className="text-navy-500">{t("Gratis", "Free")}</span>
                ) : (
                  <>
                    <span className="text-navy-500">
                      {locale === "en"
                        ? (PERIOD_LABEL_EN[periodInfo(s.billing_period).label] ??
                            periodInfo(s.billing_period).label)
                        : periodInfo(s.billing_period).label}
                    </span>
                    <span className="text-navy-500">
                      {t("Berlaku sampai", "Valid until")}{" "}
                      {formatDateTime(s.expires_at)}
                    </span>
                  </>
                )}
                <span
                  className={cn(
                    "text-navy-500",
                    s.orders_exceeded && "font-semibold text-red-600",
                  )}
                >
                  {currentIsFree
                    ? t("Kuota gratis terpakai", "Free quota used")
                    : t("Pesanan bulan ini", "Orders this month")}{" "}
                  {formatNumber(s.used_orders_month)}
                  {s.max_orders_monthly > 0
                    ? ` / ${formatNumber(s.max_orders_monthly)}`
                    : ""}
                </span>
              </div>
            ) : (
              <p className="text-[13px] text-navy-500">
                {t(
                  "Belum ada paket. Akun Anda saat ini dapat memakai semua modul.",
                  "No active plan yet. Your account currently has access to all modules.",
                )}
              </p>
            )}
            {s?.orders_exceeded &&
              (currentIsFree ? (
                <Alert tone="info" className="mt-3">
                  {t(
                    `Kuota gratis ${formatNumber(s.max_orders_monthly)} pesanan bulan ini sudah habis. Pesanan berikutnya memakai kuota pesanan hasil top up, lihat tab Top Up Kuota Pesanan.`,
                    `Your free quota of ${formatNumber(s.max_orders_monthly)} orders this month is used up. Subsequent orders use your topped-up order quota — see the Order Quota Top Up tab.`,
                  )}
                </Alert>
              ) : (
                <Alert tone="warning" className="mt-3">
                  {t(
                    `Kuota ${formatNumber(s.max_orders_monthly)} pesanan/bulan paket ${s.plan_name} sudah tercapai. Pesanan tetap tersinkron agar stok marketplace aman — silakan top up kuota atau upgrade paket.`,
                    `The ${formatNumber(s.max_orders_monthly)} orders/month quota for the ${s.plan_name} plan has been reached. Orders keep syncing to keep marketplace stock safe — please top up quota or upgrade your plan.`,
                  )}
                </Alert>
              ))}
          </SectionCard>

          <h2 className="mb-3 text-[15px] font-semibold text-navy-900">
            {t("Pilih paket", "Choose a plan")}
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
                        {t("Paket Anda", "Current plan")}
                      </span>
                    )}
                  </div>
                  {!isFree(p) && (
                    <div
                      className="mt-4 grid grid-cols-4 gap-1 rounded-xl bg-black/[0.05] p-1"
                      role="radiogroup"
                      aria-label={t(
                        `Periode paket ${p.name}`,
                        `Billing period for ${p.name}`,
                      )}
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
                            {locale === "en"
                              ? l.replace("bln", "mo").replace("thn", "yr")
                              : l}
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
                      <>{t("Gratis", "Free")}</>
                    ) : (
                      <>
                        {formatRupiah(price)}
                        <span className="text-[13px] font-medium text-navy-500">
                          /
                          {locale === "en"
                            ? (PERIOD_UNIT_EN[periodInfo(period).unit] ??
                                periodInfo(period).unit)
                            : periodInfo(period).unit}
                        </span>
                      </>
                    )}
                  </p>
                  {!isFree(p) && period !== "MONTHLY" && (
                    <p className="text-[12px] text-navy-500 tabular-nums">
                      {t("setara", "equivalent to")}{" "}
                      {formatRupiah(
                        Math.round(price / periodInfo(period).months),
                      )}
                      /{t("bulan", "month")}
                      {saving > 0 && (
                        <span className="font-medium text-emerald-700">
                          {" "}
                          · {t("hemat", "save")} {saving}%
                        </span>
                      )}
                    </p>
                  )}
                  <ul className="mt-4 flex-1 space-y-1.5 text-[13px] text-navy-700">
                    <li className="flex gap-2">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      {p.max_users
                        ? t(
                            `${formatNumber(p.max_users)} user`,
                            `${formatNumber(p.max_users)} users`,
                          )
                        : t("User tanpa batas", "Unlimited users")}
                    </li>
                    <li className="flex gap-2">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      {p.max_stores
                        ? t(
                            `${formatNumber(p.max_stores)} toko`,
                            `${formatNumber(p.max_stores)} stores`,
                          )
                        : t("Toko tanpa batas", "Unlimited stores")}
                    </li>
                    <li className="flex gap-2">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                      {locale === "en"
                        ? `Data history retained for ${RETENTION_EN(p.retention_months)}`
                        : `Riwayat data disimpan ${retentionLabel(p.retention_months)}`}
                    </li>
                    {isFree(p) && p.max_orders_monthly > 0 && (
                      <li className="flex gap-2">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                        {t(
                          `Maks. ${formatNumber(p.max_orders_monthly)} pesanan/bulan`,
                          `Up to ${formatNumber(p.max_orders_monthly)} orders/month`,
                        )}
                      </li>
                    )}
                    {p.modules.map((m) => (
                      <li key={m} className="flex gap-2">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
                        {MODULE_LABEL[m]
                          ? MODULE_LABEL[m][locale === "en" ? "en" : "id"]
                          : m}
                      </li>
                    ))}
                    {(p.code.toUpperCase().includes("GROWTH") ||
                      p.name.toUpperCase().includes("GROWTH")) && (
                      <li className="flex gap-2 font-medium text-[#007aff]">
                        <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#007aff]" />
                        AI Copilot
                      </li>
                    )}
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
                      {current
                        ? t("Paket aktif", "Active plan")
                        : t(`Pilih paket ${p.name}`, `Choose ${p.name}`)}
                    </Button>
                  ) : (
                    <>
                      {canManage &&
                        g?.enabled &&
                        (quotaPackages.data?.length ?? 0) > 0 && (
                          <label className="mt-5 block">
                            <span className="mb-1 block text-[12px] font-medium text-navy-700">
                              {t(
                                "Tambah kuota pesanan (opsional)",
                                "Add order quota (optional)",
                              )}
                            </span>
                            <select
                              aria-label={t(
                                `Kuota pesanan tambahan untuk paket ${p.name}`,
                                `Extra order quota for ${p.name}`,
                              )}
                              value={addOnOf[p.id] ?? ""}
                              onChange={(e) =>
                                setAddOnOf((x) => ({
                                  ...x,
                                  [p.id]: e.target.value,
                                }))
                              }
                              className="h-9 w-full rounded-lg border border-line bg-white px-2.5 text-[12.5px] text-navy-900 focus:border-brand-500 focus:outline-none"
                            >
                              <option value="">
                                {t(
                                  "Tanpa kuota tambahan",
                                  "No extra quota",
                                )}
                              </option>
                              {(quotaPackages.data ?? []).map((q) => (
                                <option key={q.id} value={q.id}>
                                  +{formatNumber(q.tokens + q.bonus)}{" "}
                                  {t("pesanan", "orders")} ·{" "}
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
                          ? t("Perpanjang", "Renew")
                          : s?.has_plan
                            ? t("Ganti ke paket ini", "Switch to this plan")
                            : t("Langganan", "Subscribe")}
                      </Button>
                    </>
                  )}
                  {!isFree(p) && (() => {
                    const subtotal = price + (addOnPkg?.price ?? 0);
                    const tax = Math.round(subtotal * PPN_RATE);
                    const total = subtotal + tax;
                    return (
                      <div className="mt-3 space-y-1 rounded-xl border border-black/[0.06] bg-slate-50/70 px-3 py-2 text-[11.5px] text-navy-600 tabular-nums">
                        <div className="flex items-center justify-between gap-2">
                          <span>
                            Subtotal
                            {addOnPkg
                              ? ` (+ ${formatNumber(addOnPkg.tokens + addOnPkg.bonus)} ${t("pesanan", "orders")})`
                              : ""}
                          </span>
                          <span className="font-medium text-navy-800">
                            {formatRupiah(subtotal)}
                          </span>
                        </div>
                        <div className="flex items-center justify-between gap-2">
                          <span>{t("PPN 11%", "VAT 11%")}</span>
                          <span className="font-medium text-navy-800">
                            {formatRupiah(tax)}
                          </span>
                        </div>
                        <div className="flex items-center justify-between gap-2 border-t border-black/[0.06] pt-1 font-semibold text-navy-900">
                          <span>Total</span>
                          <span>{formatRupiah(total)}</span>
                        </div>
                      </div>
                    );
                  })()}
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
        title={t(
          `Pindah ke paket ${freeConfirm?.name ?? ""}?`,
          `Switch to ${freeConfirm?.name ?? ""} plan?`,
        )}
        description={t(
          `Sisa masa aktif paket ${s?.plan_name ?? ""} akan hangus dan modul di luar paket ${freeConfirm?.name ?? ""} tidak bisa dibuka lagi.`,
          `Remaining time on your ${s?.plan_name ?? ""} plan will be forfeited and modules outside ${freeConfirm?.name ?? ""} will no longer be accessible.`,
        )}
        confirmLabel={t("Pindah paket", "Switch plan")}
        tone="danger"
      />

      {canManage && (
        <SectionCard
          title={t("Riwayat pembayaran", "Payment history")}
          description={t(
            "Invoice dari checkout Midtrans dan transaksi yang dicatat tim PROViO.",
            "Invoices from Midtrans checkout and transactions recorded by the PROViO team.",
          )}
        >
          <EnterpriseDataTable
            data={invoices.data ?? []}
            columns={columns}
            getRowId={(i) => i.invoice_no}
            isLoading={invoices.isLoading}
            error={invoices.error}
            onRetry={() => invoices.refetch()}
            searchPlaceholder={t("Cari no. invoice…", "Search invoice no.…")}
            searchMatcher={(i, q) =>
              i.invoice_no.toLowerCase().includes(q.toLowerCase())
            }
            exportFilename="riwayat-pembayaran-provio.csv"
            emptyTitle={t("Belum ada pembayaran", "No payments yet")}
          />
          <p className="mt-3 flex items-center gap-1.5 text-[11.5px] text-navy-500">
            <ShieldCheck className="h-3.5 w-3.5" />{" "}
            {t(
              "Pembayaran diproses oleh Midtrans. PROViO tidak menyimpan data kartu Anda.",
              "Payments are processed by Midtrans. PROViO does not store your card details.",
            )}
          </p>
        </SectionCard>
      )}
    </div>
  );
}
