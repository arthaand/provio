"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Star } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { DetailDrawer, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, type Feedback, type FeedbackSummary } from "../api";
import { useToast } from "../ui";

function Stars({ value }: { value: number }) {
  return (
    <span className="inline-flex items-center gap-0.5" aria-label={`${value} dari 5`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <Star key={i} className={`h-3.5 w-3.5 ${i <= value ? "fill-amber-400 text-amber-400" : "text-slate-300"}`} />
      ))}
    </span>
  );
}

function NpsTag({ score }: { score: number }) {
  const [label, cls] =
    score >= 9 ? ["Promoter", "bg-emerald-50 text-emerald-700 ring-emerald-200"] : score >= 7 ? ["Passive", "bg-slate-100 text-slate-600 ring-slate-200"] : ["Detractor", "bg-red-50 text-red-700 ring-red-200"];
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className="font-semibold tabular-nums">{score}</span>
      <span className={`rounded-full px-1.5 py-0.5 text-[10.5px] font-medium ring-1 ring-inset ${cls}`}>{label}</span>
    </span>
  );
}

export function FeedbackView() {
  const qc = useQueryClient();
  const toast = useToast();
  const q = useQuery({
    queryKey: ["backoffice", "feedback"],
    queryFn: () => bo<{ data: Feedback[]; summary: FeedbackSummary }>("/feedback"),
  });
  const [selected, setSelected] = useState<Feedback | null>(null);
  const s = q.data?.summary;

  async function review(f: Feedback) {
    try {
      await bo(`/feedback/${f.id}/review`, { method: "POST" });
      toast.success("Feedback ditandai sudah ditinjau.");
      setSelected(null);
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    }
  }

  const columns: TableColumn<Feedback>[] = [
    { key: "date", header: "Tanggal", sortValue: (f) => f.created_at, csvValue: (f) => f.created_at, render: (f) => <span className="text-[12px]">{formatDateTime(f.created_at)}</span> },
    {
      key: "user",
      header: "Pengguna",
      sortValue: (f) => f.user_email,
      csvValue: (f) => `${f.merchant_name} ${f.user_email}`,
      render: (f) => (
        <div>
          <p className="font-medium text-navy-900">{f.merchant_name || "—"}</p>
          <p className="text-[11.5px] text-navy-500">{f.user_email}</p>
        </div>
      ),
    },
    { key: "csat", header: "CSAT", sortValue: (f) => f.csat_score, render: (f) => <Stars value={f.csat_score} /> },
    { key: "nps", header: "NPS", sortValue: (f) => f.nps_score, render: (f) => <NpsTag score={f.nps_score} /> },
    { key: "ux", header: "UX", sortValue: (f) => f.ux_score, render: (f) => <Stars value={f.ux_score} /> },
    {
      key: "comment",
      header: "Komentar",
      csvValue: (f) => f.general_comment || f.csat_comment,
      render: (f) => <p className="line-clamp-2 max-w-[320px] text-[12.5px] whitespace-normal text-navy-700">{f.general_comment || f.csat_comment || "—"}</p>,
    },
    {
      key: "reviewed",
      header: "Ditinjau",
      sortValue: (f) => (f.reviewed_at ? 1 : 0),
      csvValue: (f) => f.reviewed_at ?? "",
      render: (f) =>
        f.reviewed_at ? <CheckCircle2 className="h-4 w-4 text-emerald-600" aria-label="Sudah ditinjau" /> : <span className="text-[11.5px] font-medium text-amber-700">Baru</span>,
    },
  ];

  return (
    <div>
      <EnterprisePageHeader category="Layanan" title="Feedback User" description="Kepuasan (CSAT), Net Promoter Score, dan pengalaman penggunaan (UX) dari merchant." />
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label="Net Promoter Score" value={s ? s.nps.toFixed(0) : "—"} subtext={s ? `${s.promoters} promoter · ${s.passives} passive · ${s.detractors} detractor` : undefined} tone={s && s.nps < 0 ? "red" : "emerald"} />
        <EnterpriseKpiCard label="Rata-rata CSAT" value={s && s.total ? `${s.avg_csat.toFixed(2)} / 5` : "—"} />
        <EnterpriseKpiCard label="Rata-rata UX" value={s && s.total ? `${s.avg_ux.toFixed(2)} / 5` : "—"} />
        <EnterpriseKpiCard label="Belum ditinjau" value={s ? formatNumber(s.unreviewed) : "—"} subtext={s ? `dari ${formatNumber(s.total)} feedback` : undefined} tone={s?.unreviewed ? "amber" : "default"} />
      </div>
      <EnterpriseDataTable
        data={q.data?.data ?? []}
        columns={columns}
        getRowId={(f) => f.id}
        isLoading={q.isLoading}
        error={q.error}
        onRetry={() => q.refetch()}
        onRowClick={setSelected}
        searchPlaceholder="Cari merchant, email, atau isi komentar…"
        searchMatcher={(f, x) => `${f.merchant_name} ${f.user_email} ${f.general_comment} ${f.csat_comment}`.toLowerCase().includes(x.toLowerCase())}
        filters={[
          { key: "nps", label: "Kategori NPS", options: [{ value: "P", label: "Promoter (9-10)" }, { value: "N", label: "Passive (7-8)" }, { value: "D", label: "Detractor (0-6)" }] },
          { key: "rev", label: "Tinjauan", options: [{ value: "NEW", label: "Belum ditinjau" }, { value: "DONE", label: "Sudah ditinjau" }] },
        ]}
        filterMatcher={(f, a) =>
          (!a.nps || (a.nps === "P" ? f.nps_score >= 9 : a.nps === "N" ? f.nps_score >= 7 && f.nps_score <= 8 : f.nps_score <= 6)) &&
          (!a.rev || (a.rev === "NEW") === !f.reviewed_at)
        }
        exportFilename="provio-feedback.csv"
        emptyTitle="Belum ada feedback"
        emptyDescription="Feedback yang dikirim merchant lewat POST /api/v1/support/feedback akan muncul di sini."
      />

      <DetailDrawer
        open={!!selected}
        onClose={() => setSelected(null)}
        title={selected?.merchant_name || "Feedback"}
        subtitle={selected ? `${selected.user_email} · ${formatDateTime(selected.created_at)}` : undefined}
        footer={
          selected && !selected.reviewed_at ? (
            <Button onClick={() => review(selected)}>
              <CheckCircle2 className="h-4 w-4" /> Tandai sudah ditinjau
            </Button>
          ) : undefined
        }
      >
        {selected && (
          <>
            <div className="grid grid-cols-3 gap-3">
              <div className="rounded-xl border border-line p-3">
                <p className="text-[11px] font-semibold text-navy-500 uppercase">CSAT</p>
                <Stars value={selected.csat_score} />
              </div>
              <div className="rounded-xl border border-line p-3">
                <p className="text-[11px] font-semibold text-navy-500 uppercase">NPS</p>
                <NpsTag score={selected.nps_score} />
              </div>
              <div className="rounded-xl border border-line p-3">
                <p className="text-[11px] font-semibold text-navy-500 uppercase">UX</p>
                <Stars value={selected.ux_score} />
              </div>
            </div>
            <div>
              <h3 className="mb-1 text-[12px] font-semibold text-navy-500 uppercase">Komentar kepuasan</h3>
              <p className="text-[13px] whitespace-pre-wrap text-navy-900">{selected.csat_comment || "—"}</p>
            </div>
            <div>
              <h3 className="mb-1 text-[12px] font-semibold text-navy-500 uppercase">Komentar umum</h3>
              <p className="text-[13px] whitespace-pre-wrap text-navy-900">{selected.general_comment || "—"}</p>
            </div>
            {selected.reviewed_at && <p className="text-[12px] text-emerald-700">Ditinjau {formatDateTime(selected.reviewed_at)}</p>}
          </>
        )}
      </DetailDrawer>
    </div>
  );
}
