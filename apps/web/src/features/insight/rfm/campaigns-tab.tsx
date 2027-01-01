"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, Loader2, Megaphone, ShieldCheck } from "lucide-react";
import { useEffect, useState } from "react";
import { SEGMENT_ORDER, segmentAdvice, segmentLabel, type Translate } from "@/features/insight/rfm/segments";
import type { RFMCampaign, RFMDashboard, RFMSegment } from "@/features/insight/rfm/types";
import { CARD, CONTROL, EmptyState, money, num, SectionTitle, SegmentBadge, shortDate, Skeleton } from "@/features/insight/rfm/ui";
import { api, apiDownload } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

type Props = {
  data: RFMDashboard;
  canWrite: boolean;
  preset: RFMSegment | "";
  onError: (status: number) => string;
  t: Translate;
  locale: string;
};

function todayWIB(offsetDays = 0): string {
  const d = new Date(Date.now() + 7 * 3600_000 + offsetDays * 86400_000);
  return d.toISOString().slice(0, 10);
}

export function CampaignsTab({ data, canWrite, preset, onError, t, locale }: Props) {
  const qc = useQueryClient();
  const [segment, setSegment] = useState<RFMSegment | "">(preset);
  const [name, setName] = useState("");
  const [offer, setOffer] = useState("");
  const [voucher, setVoucher] = useState("");
  const [note, setNote] = useState("");
  const [start, setStart] = useState(todayWIB());
  const [end, setEnd] = useState(todayWIB(13));
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (!preset) return;
    setSegment(preset);
    setOffer(segmentAdvice(preset, t).offer);
    setName(`${segmentLabel(preset, t)} · ${todayWIB()}`);
  }, [preset, t]);

  const list = useQuery({
    queryKey: ["insight-rfm-campaigns"],
    queryFn: () => api<{ data: RFMCampaign[] }>("/insight/rfm/campaigns"),
  });
  const create = useMutation({
    mutationFn: () =>
      api<RFMCampaign>("/insight/rfm/campaigns", {
        method: "POST",
        body: { name, segment, run_id: data.run.id, offer, voucher_code: voucher, channel_note: note, starts_on: start, ends_on: end },
      }),
    onSuccess: (c) => {
      setMsg({ ok: true, text: t("Campaign dibuat untuk {n} pelanggan.", "Campaign created for {n} customers.", { n: num(c.audience, locale) }) });
      setName("");
      setVoucher("");
      setNote("");
      void qc.invalidateQueries({ queryKey: ["insight-rfm-campaigns"] });
    },
    onError: (err) => setMsg({ ok: false, text: onError((err as { status?: number }).status ?? 0) }),
  });

  const audience = data.segments.find((s) => s.segment === segment)?.customers ?? 0;
  const valid = name.trim() !== "" && segment !== "" && audience > 0 && start !== "" && end >= start;

  async function exportMembers(id: string) {
    try {
      await apiDownload(`/insight/rfm/campaigns/${id}/export`, { lang: locale === "en" ? "en" : undefined }, "rfm-campaign.csv");
    } catch (err) {
      setMsg({ ok: false, text: onError((err as { status?: number }).status ?? 0) });
    }
  }

  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-[380px_minmax(0,1fr)]">
      <div className={cn(CARD, "h-fit")}>
        <SectionTitle
          title={t("Buat Campaign dari Segmen", "Create a Segment Campaign")}
          hint={t("Audiens diambil dari hasil perhitungan yang sedang tampil.", "The audience is taken from the calculation on screen.")}
        />
        <div className="space-y-3 p-4">
          <div className="flex gap-2 rounded-xl bg-[#007AFF]/[0.06] p-3 text-[12px] leading-relaxed text-[#3A3A3C]">
            <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" />
            <span>
              {t(
                "Data pembeli marketplace disamarkan sesuai kebijakan channel, jadi PROViO tidak mengirim pesan langsung. Gunakan kode voucher di Seller Center (voucher khusus pembeli/follower) dan ekspor daftar untuk pelanggan offline yang sudah memberi izin.",
                "Marketplace buyer data is masked under channel policy, so PROViO does not message buyers directly. Use the voucher code in Seller Center (buyer/follower vouchers) and export the list for offline customers who gave consent.",
              )}
            </span>
          </div>
          {!canWrite && (
            <p className="rounded-xl bg-amber-50 p-3 text-[12px] text-amber-800">
              {t("Anda hanya punya akses lihat. Pembuatan campaign membutuhkan izin ubah integrasi.", "You have view access only. Creating campaigns needs the integrations write permission.")}
            </p>
          )}
          <Field label={t("Segmen target", "Target segment")}>
            <select value={segment} onChange={(e) => setSegment(e.target.value as RFMSegment | "")} disabled={!canWrite} className={cn(CONTROL, "w-full")}>
              <option value="">{t("Pilih segmen", "Choose a segment")}</option>
              {SEGMENT_ORDER.map((s) => (
                <option key={s} value={s}>
                  {segmentLabel(s, t)} ({num(data.segments.find((x) => x.segment === s)?.customers ?? 0, locale)})
                </option>
              ))}
            </select>
          </Field>
          <Field label={t("Nama campaign", "Campaign name")}>
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={160} disabled={!canWrite} className={cn(CONTROL, "w-full")} />
          </Field>
          <Field label={t("Penawaran", "Offer")}>
            <input
              value={offer}
              onChange={(e) => setOffer(e.target.value)}
              placeholder={t("mis. Diskon 10% min. belanja Rp150 rb", "e.g. 10% off, min. spend Rp150k")}
              disabled={!canWrite}
              className={cn(CONTROL, "w-full")}
            />
          </Field>
          <div className="grid grid-cols-2 gap-2">
            <Field label={t("Kode voucher", "Voucher code")}>
              <input value={voucher} onChange={(e) => setVoucher(e.target.value.toUpperCase())} maxLength={60} disabled={!canWrite} className={cn(CONTROL, "w-full font-mono")} />
            </Field>
            <Field label={t("Kanal", "Channel")}>
              <input
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder={t("mis. Shopee voucher", "e.g. Shopee voucher")}
                disabled={!canWrite}
                className={cn(CONTROL, "w-full")}
              />
            </Field>
            <Field label={t("Mulai", "Starts")}>
              <input type="date" value={start} onChange={(e) => setStart(e.target.value)} disabled={!canWrite} className={cn(CONTROL, "w-full")} />
            </Field>
            <Field label={t("Selesai", "Ends")}>
              <input type="date" value={end} min={start} onChange={(e) => setEnd(e.target.value)} disabled={!canWrite} className={cn(CONTROL, "w-full")} />
            </Field>
          </div>
          {segment && (
            <p className="text-[12px] text-[#6E6E73]">{t("Audiens: {n} pelanggan", "Audience: {n} customers", { n: num(audience, locale) })}</p>
          )}
          {msg && <p className={cn("text-[12.5px]", msg.ok ? "text-[#059669]" : "text-[#DC2626]")}>{msg.text}</p>}
          <button
            type="button"
            disabled={!canWrite || !valid || create.isPending}
            onClick={() => {
              setMsg(null);
              create.mutate();
            }}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            {create.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Megaphone className="h-4 w-4" />}
            {t("Buat campaign", "Create campaign")}
          </button>
        </div>
      </div>

      <div className={cn(CARD, "h-fit")}>
        <SectionTitle
          title={t("Hasil Campaign", "Campaign Results")}
          tip={t(
            "Konversi = anggota audiens yang punya pesanan valid selama campaign ÷ jumlah audiens. Pembanding (sebelum) = periode dengan panjang sama tepat sebelum campaign dimulai.",
            "Conversion = audience members with a valid order during the campaign ÷ audience size. Baseline (before) = the same-length period right before the campaign started.",
          )}
          tipLabel={t("Cara menghitung hasil", "How results are measured")}
        />
        {list.isError ? (
          <EmptyState
            icon={<Megaphone className="h-5 w-5" />}
            title={t("Campaign tidak dapat dimuat", "Could not load campaigns")}
            text={onError((list.error as { status?: number }).status ?? 0)}
          />
        ) : !list.data ? (
          <div className="space-y-2 p-4">
            <Skeleton className="h-20" />
            <Skeleton className="h-20" />
          </div>
        ) : list.data.data.length === 0 ? (
          <EmptyState
            icon={<Megaphone className="h-5 w-5" />}
            title={t("Belum ada campaign", "No campaigns yet")}
            text={t("Pilih segmen lalu buat campaign untuk mengukur konversi dan omsetnya.", "Pick a segment and create a campaign to measure its conversion and revenue.")}
          />
        ) : (
          <ul className="divide-y divide-black/[0.05] dark:divide-white/10">
            {list.data.data.map((c) => (
              <CampaignRow key={c.id} c={c} t={t} locale={locale} onExport={() => void exportMembers(c.id)} />
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1 block text-[12px] font-medium text-[#6E6E73]">{label}</span>
      {children}
    </label>
  );
}

function CampaignRow({ c, t, locale, onExport }: { c: RFMCampaign; t: Translate; locale: string; onExport: () => void }) {
  const status =
    c.status === "RUNNING"
      ? { text: t("Berjalan", "Running"), cls: "bg-[#DCFCE7] text-[#15803D]" }
      : c.status === "SCHEDULED"
        ? { text: t("Terjadwal", "Scheduled"), cls: "bg-[#CCE4FF] text-[#0062CC]" }
        : { text: t("Selesai", "Ended"), cls: "bg-slate-100 text-slate-600" };
  const lift = c.baseline_revenue > 0 ? `${c.revenue_lift >= 0 ? "+" : ""}${num(c.revenue_lift, locale, 1)}%` : "—";
  return (
    <li className="p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="truncate text-[13.5px] font-semibold text-[#1D1D1F]">{c.name}</p>
          <p className="mt-0.5 text-[11.5px] text-[#8E8E93]">
            {shortDate(c.starts_on, locale)} – {shortDate(c.ends_on, locale)}
            {c.created_by ? ` · ${c.created_by}` : ""}
          </p>
        </div>
        <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-semibold", status.cls)}>{status.text}</span>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-2 text-[12px] text-[#6E6E73]">
        <SegmentBadge segment={c.segment} t={t} />
        {c.offer && <span>{c.offer}</span>}
        {c.voucher_code && <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-[#1D1D1F]">{c.voucher_code}</span>}
        {c.channel_note && <span>· {c.channel_note}</span>}
      </div>
      <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
        <Metric label={t("Audiens", "Audience")} value={num(c.audience, locale)} />
        <Metric
          label={t("Konversi", "Conversion")}
          value={`${num(c.conversion_rate, locale, 1)}%`}
          sub={t("sebelum {p}%", "before {p}%", { p: num(c.baseline_rate, locale, 1) })}
        />
        <Metric label={t("Omset campaign", "Campaign revenue")} value={money(c.revenue, locale)} sub={t("{n} order", "{n} orders", { n: num(c.orders, locale) })} />
        <Metric label={t("vs. sebelum", "vs. before")} value={lift} sub={money(c.baseline_revenue, locale)} />
      </div>
      <button
        type="button"
        onClick={onExport}
        className="mt-3 inline-flex h-8 items-center gap-1.5 rounded-lg border border-black/[0.1] bg-white px-3 text-[12.5px] font-medium text-[#1D1D1F] hover:bg-slate-50 dark:border-white/15"
      >
        <Download className="h-3.5 w-3.5" />
        {t("Ekspor audiens", "Export audience")}
      </button>
    </li>
  );
}

function Metric({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="rounded-xl bg-slate-50 p-2.5">
      <p className="text-[11px] text-[#6E6E73]">{label}</p>
      <p className="text-[13.5px] font-semibold text-[#1D1D1F] tabular-nums">{value}</p>
      {sub && <p className="truncate text-[11px] text-[#8E8E93]">{sub}</p>}
    </div>
  );
}
