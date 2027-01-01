"use client";

import { useQuery } from "@tanstack/react-query";
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { segmentAdvice, segmentDescription, type Translate } from "@/features/insight/rfm/segments";
import type { RFMCustomerDetail } from "@/features/insight/rfm/types";
import { chartInk, money, moneyShort, num, SegmentBadge, shortDate, Skeleton, useIsDark } from "@/features/insight/rfm/ui";
import { api } from "@/lib/api/client";

type Props = {
  runId: string;
  customerKey: string | null;
  onClose: () => void;
  onError: (status: number) => string;
  t: Translate;
  locale: string;
};

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl bg-slate-50 p-3">
      <p className="text-[11px] text-[#6E6E73]">{label}</p>
      <p className="mt-0.5 text-[14px] font-semibold text-[#1D1D1F] tabular-nums">{value}</p>
    </div>
  );
}

export function CustomerDrawer({ runId, customerKey, onClose, onError, t, locale }: Props) {
  const ink = chartInk(useIsDark());
  const query = useQuery({
    queryKey: ["insight-rfm-customer", runId, customerKey],
    queryFn: () => api<RFMCustomerDetail>("/insight/rfm/customers/detail", { query: { run_id: runId, key: customerKey } }),
    enabled: !!customerKey && !!runId,
  });
  const d = query.data;
  const c = d?.customer;
  const months = (d?.months ?? []).map((m) => ({
    ...m,
    label: new Date(`${m.month}-01T00:00:00+07:00`).toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", { month: "short" }),
  }));

  return (
    <DetailDrawer
      open={!!customerKey}
      onClose={onClose}
      title={c?.name ?? t("Detail pelanggan", "Customer detail")}
      subtitle={c ? `${c.key}${c.channel ? ` · ${c.channel}` : ""}${c.store ? ` · ${c.store}` : ""}` : undefined}
      badge={c ? <SegmentBadge segment={c.segment} t={t} /> : undefined}
    >
      {query.isError ? (
        <p className="text-[13px] text-[#DC2626]">{onError((query.error as { status?: number }).status ?? 0)}</p>
      ) : !d || !c ? (
        <div className="space-y-3">
          <Skeleton className="h-20" />
          <Skeleton className="h-40" />
          <Skeleton className="h-32" />
        </div>
      ) : (
        <>
          <section className="space-y-2">
            <p className="text-[12.5px] text-[#3A3A3C]">{segmentDescription(c.segment, t)}</p>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              <Stat label={t("Total transaksi", "Total orders")} value={num(c.orders, locale)} />
              <Stat label={t("Total nilai", "Total value")} value={money(c.monetary, locale)} />
              <Stat label={t("Rata-rata nilai", "Average value")} value={money(c.avg_order, locale)} />
              <Stat label={t("Transaksi pertama", "First order")} value={shortDate(c.first_order_at, locale)} />
              <Stat label={t("Transaksi terakhir", "Last order")} value={shortDate(c.last_order_at, locale)} />
              <Stat label={t("Hari sejak transaksi", "Days since order")} value={num(c.recency_days, locale)} />
            </div>
          </section>

          <section>
            <h4 className="mb-1.5 text-[13px] font-semibold text-[#1D1D1F]">{t("Ringkasan perilaku", "Behaviour summary")}</h4>
            <ul className="list-disc space-y-1 pl-5 text-[12.5px] text-[#3A3A3C]">
              <li>
                {d.avg_days_between > 0
                  ? t("Rata-rata belanja setiap {n} hari.", "Buys every {n} days on average.", { n: num(d.avg_days_between, locale, 1) })
                  : t("Baru satu kali belanja dalam data.", "Only one order in the data so far.")}
              </li>
              {d.top_products.length > 0 && (
                <li>
                  {t("Produk paling sering dibeli: {p}.", "Most bought products: {p}.", {
                    p: d.top_products.map((p) => `${p.label} (${p.value})`).join(", "),
                  })}
                </li>
              )}
              <li>
                {t("Rekomendasi: {a}.", "Recommendation: {a}.", { a: segmentAdvice(c.segment, t).goal })}
              </li>
            </ul>
          </section>

          <section>
            <h4 className="mb-1.5 text-[13px] font-semibold text-[#1D1D1F]">{t("Tren nilai belanja (12 bulan)", "Purchase value trend (12 months)")}</h4>
            <div className="h-44">
              <ResponsiveContainer width="100%" height="100%">
                <BarChart data={months} margin={{ top: 6, right: 4, left: -14, bottom: 0 }}>
                  <CartesianGrid vertical={false} stroke={ink.grid} />
                  <XAxis dataKey="label" tick={{ fontSize: 10.5, fill: ink.axis }} tickLine={false} axisLine={false} />
                  <YAxis tick={{ fontSize: 10.5, fill: ink.axis }} tickLine={false} axisLine={false} tickFormatter={(v: number) => moneyShort(v, locale)} width={60} />
                  <Tooltip
                    cursor={{ fill: ink.grid }}
                    formatter={(v: number) => [money(v, locale), t("Nilai", "Value")]}
                    labelFormatter={(_l, p) => {
                      const row = p?.[0]?.payload as (typeof months)[number] | undefined;
                      return row ? `${row.month} · ${t("{n} order", "{n} orders", { n: row.orders })}` : "";
                    }}
                    contentStyle={{ borderRadius: 12, fontSize: 12 }}
                  />
                  <Bar dataKey="amount" fill={ink.series} radius={[4, 4, 0, 0]} maxBarSize={28} />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </section>

          <section>
            <h4 className="mb-1.5 text-[13px] font-semibold text-[#1D1D1F]">{t("Perubahan segmen", "Segment changes")}</h4>
            {d.segment_history.length === 0 ? (
              <p className="text-[12.5px] text-[#6E6E73]">
                {t("Riwayat segmen tercatat dari perhitungan harian otomatis.", "Segment history is recorded by the automatic daily calculation.")}
              </p>
            ) : (
              <ol className="space-y-1.5">
                {d.segment_history
                  .filter((h, i, all) => i === 0 || h.segment !== all[i - 1].segment || i === all.length - 1)
                  .map((h) => (
                    <li key={h.as_of} className="flex items-center justify-between gap-2 text-[12.5px]">
                      <span className="text-[#6E6E73]">{shortDate(h.as_of, locale)}</span>
                      <SegmentBadge segment={h.segment} t={t} />
                    </li>
                  ))}
              </ol>
            )}
          </section>

          <section>
            <h4 className="mb-1.5 text-[13px] font-semibold text-[#1D1D1F]">
              {t("Riwayat transaksi ({n})", "Order history ({n})", { n: d.orders.length })}
            </h4>
            <ul className="divide-y divide-black/[0.05] rounded-xl border border-black/[0.06] dark:divide-white/10 dark:border-white/10">
              {d.orders.map((o) => (
                <li key={o.id} className="flex items-center justify-between gap-3 px-3 py-2 text-[12.5px]">
                  <span className="min-w-0">
                    <span className="block truncate font-mono text-[11.5px] font-semibold text-[#1D1D1F]">{o.order_sn || o.id.slice(0, 8)}</span>
                    <span className="block truncate text-[11px] text-[#8E8E93]">
                      {shortDate(o.date, locale)} · {o.channel}
                      {o.store ? ` · ${o.store}` : ""} · {t("{n} item", "{n} items", { n: o.items })}
                    </span>
                  </span>
                  <span className="shrink-0 font-semibold text-[#1D1D1F] tabular-nums">{money(o.amount, locale)}</span>
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </DetailDrawer>
  );
}
