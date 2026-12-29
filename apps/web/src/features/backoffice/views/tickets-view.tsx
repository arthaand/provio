"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Send } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Select, Textarea } from "@/components/ui/form";
import { DetailDrawer, EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, type Ticket, type TicketDetail } from "../api";
import { BoStatus, statusText, useBoList, useToast } from "../ui";

export function TicketsView() {
  const qc = useQueryClient();
  const toast = useToast();
  const tickets = useBoList<Ticket>(["tickets"], "/tickets");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [status, setStatus] = useState<Ticket["status"]>("OPEN");
  const [priority, setPriority] = useState<Ticket["priority"]>("MEDIUM");
  const [reply, setReply] = useState("");
  const [saving, setSaving] = useState(false);

  const detail = useQuery({
    queryKey: ["backoffice", "ticket", selectedId],
    queryFn: () => bo<TicketDetail>(`/tickets/${selectedId}`),
    enabled: !!selectedId,
  });

  useEffect(() => {
    if (detail.data) {
      setStatus(detail.data.status);
      setPriority(detail.data.priority);
    }
  }, [detail.data]);

  const rows = useMemo(() => tickets.data ?? [], [tickets.data]);
  const kpi = useMemo(
    () => ({
      open: rows.filter((t) => t.status === "OPEN").length,
      progress: rows.filter((t) => t.status === "IN_PROGRESS").length,
      high: rows.filter((t) => t.priority === "HIGH" && (t.status === "OPEN" || t.status === "IN_PROGRESS")).length,
      resolved: rows.filter((t) => t.status === "RESOLVED" || t.status === "CLOSED").length,
    }),
    [rows],
  );

  async function save() {
    if (!selectedId) return;
    setSaving(true);
    try {
      // A reply to an open ticket moves it to "in progress" unless the admin picked another status.
      const nextStatus = reply.trim() && status === "OPEN" && detail.data?.status === "OPEN" ? "IN_PROGRESS" : status;
      await bo(`/tickets/${selectedId}`, { method: "PUT", body: { status: nextStatus, priority, reply } });
      toast.success(reply.trim() ? "Balasan terkirim." : "Tiket diperbarui.");
      setReply("");
      qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  const columns: TableColumn<Ticket>[] = [
    {
      key: "ticket",
      header: "Tiket & Pelapor",
      sortValue: (t) => t.ticket_no,
      csvValue: (t) => `${t.ticket_no} ${t.user_email}`,
      render: (t) => (
        <div>
          <p className="font-mono text-[12px] font-semibold text-navy-900">{t.ticket_no}</p>
          <p className="text-[11.5px] text-navy-500">{t.merchant_name || "—"}</p>
          <p className="text-[11px] text-navy-500">{t.user_email}</p>
        </div>
      ),
    },
    {
      key: "subject",
      header: "Subjek & Pesan",
      sortValue: (t) => t.subject,
      csvValue: (t) => t.subject,
      render: (t) => (
        <div className="max-w-[340px] whitespace-normal">
          <p className="font-medium text-navy-900">{t.subject}</p>
          <p className="line-clamp-1 text-[12px] text-navy-500">{t.message}</p>
        </div>
      ),
    },
    { key: "category", header: "Kategori", sortValue: (t) => t.category, render: (t) => <span className="text-[12px]">{t.category}</span> },
    { key: "priority", header: "Prioritas", sortValue: (t) => ({ HIGH: 0, MEDIUM: 1, LOW: 2 })[t.priority], csvValue: (t) => t.priority, render: (t) => <BoStatus status={t.priority} /> },
    { key: "status", header: "Status", sortValue: (t) => t.status, csvValue: (t) => t.status, render: (t) => <BoStatus status={t.status} /> },
    { key: "replies", header: "Balasan", align: "right", sortValue: (t) => t.reply_count, render: (t) => <span className="tabular-nums">{t.reply_count}</span> },
    { key: "created", header: "Dilaporkan", sortValue: (t) => t.created_at, csvValue: (t) => t.created_at, render: (t) => <span className="text-[12px]">{formatDateTime(t.created_at)}</span> },
  ];

  const d = detail.data;

  return (
    <div>
      <EnterprisePageHeader category="Layanan" title="Bantuan & Tiket" description="Pantau dan tangani kendala yang dilaporkan merchant, lalu balas langsung dari sini." />
      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label="Terbuka" value={formatNumber(kpi.open)} tone={kpi.open ? "amber" : "default"} />
        <EnterpriseKpiCard label="Diproses" value={formatNumber(kpi.progress)} />
        <EnterpriseKpiCard label="Prioritas tinggi aktif" value={formatNumber(kpi.high)} tone={kpi.high ? "red" : "default"} />
        <EnterpriseKpiCard label="Selesai / ditutup" value={formatNumber(kpi.resolved)} tone="emerald" />
      </div>

      <EnterpriseDataTable
        data={rows}
        columns={columns}
        getRowId={(t) => t.id}
        isLoading={tickets.isLoading}
        error={tickets.error}
        onRetry={() => tickets.refetch()}
        onRowClick={(t) => setSelectedId(t.id)}
        searchPlaceholder="Cari no. tiket, subjek, merchant, atau email…"
        searchMatcher={(t, q) => `${t.ticket_no} ${t.subject} ${t.merchant_name} ${t.user_email}`.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "status", label: "Status", options: ["OPEN", "IN_PROGRESS", "RESOLVED", "CLOSED"].map((s) => ({ value: s, label: statusText(s) })) },
          { key: "priority", label: "Prioritas", options: ["HIGH", "MEDIUM", "LOW"].map((s) => ({ value: s, label: statusText(s) })) },
        ]}
        filterMatcher={(t, f) => (!f.status || t.status === f.status) && (!f.priority || t.priority === f.priority)}
        exportFilename="provio-tiket.csv"
        emptyTitle="Belum ada tiket"
        emptyDescription="Tiket yang dikirim merchant lewat POST /api/v1/support/tickets akan muncul di sini."
      />

      <DetailDrawer
        open={!!selectedId}
        onClose={() => {
          setSelectedId(null);
          setReply("");
        }}
        title={d?.subject ?? "Memuat…"}
        subtitle={d ? `${d.ticket_no} · ${d.merchant_name || "—"} · ${d.user_email}` : undefined}
        badge={d ? <BoStatus status={d.status} /> : undefined}
        footer={
          <Button onClick={save} loading={saving} disabled={!d}>
            <Send className="h-4 w-4" /> {reply.trim() ? "Kirim balasan" : "Simpan perubahan"}
          </Button>
        }
      >
        {d && (
          <>
            <div className="space-y-3">
              <div className="rounded-xl border border-line bg-surface/60 p-3">
                <p className="mb-1 text-[11px] font-semibold text-navy-500">
                  {d.user_email || "Pelapor"} · {formatDateTime(d.created_at)}
                </p>
                <p className="text-[13px] whitespace-pre-wrap text-navy-900">{d.message}</p>
              </div>
              {d.replies.map((r) => (
                <div
                  key={r.id}
                  className={cn("rounded-xl border p-3", r.author_type === "ADMIN" ? "ml-6 border-indigo-100 bg-indigo-50/60" : "mr-6 border-line bg-surface/60")}
                >
                  <p className="mb-1 text-[11px] font-semibold text-navy-500">
                    {r.author_type === "ADMIN" ? `Admin · ${r.author_name}` : r.author_name || "Pelapor"} · {formatDateTime(r.created_at)}
                  </p>
                  <p className="text-[13px] whitespace-pre-wrap text-navy-900">{r.message}</p>
                </div>
              ))}
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Status" htmlFor="tk-status">
                <Select id="tk-status" value={status} onChange={(e) => setStatus(e.target.value as Ticket["status"])}>
                  {["OPEN", "IN_PROGRESS", "RESOLVED", "CLOSED"].map((s) => (
                    <option key={s} value={s}>
                      {statusText(s)}
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="Prioritas" htmlFor="tk-prio">
                <Select id="tk-prio" value={priority} onChange={(e) => setPriority(e.target.value as Ticket["priority"])}>
                  {["HIGH", "MEDIUM", "LOW"].map((s) => (
                    <option key={s} value={s}>
                      {statusText(s)}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <Field label="Balasan untuk merchant" htmlFor="tk-reply" hint="Tiket berstatus Terbuka otomatis menjadi Diproses saat dibalas.">
              <Textarea id="tk-reply" rows={4} value={reply} onChange={(e) => setReply(e.target.value)} placeholder="Tulis tanggapan…" />
            </Field>
          </>
        )}
      </DetailDrawer>
    </div>
  );
}
