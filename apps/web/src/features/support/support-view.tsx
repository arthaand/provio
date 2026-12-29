"use client";

import { moduleLabel, periodInfo } from "@/features/backoffice/api";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CheckCircle2,
  LifeBuoy,
  MessageSquareHeart,
  Plus,
  Send,
  Star,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/form";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterprisePageHeader,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { api, errorMessage } from "@/lib/api/client";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import type { Ticket, TicketDetail } from "@/features/backoffice/api";
import {
  BoStatus,
  Modal,
  SectionCard,
  statusText,
} from "@/features/backoffice/ui";

type Entitlement = {
  has_plan: boolean;
  plan_code: string;
  plan_name: string;
  status: "TRIAL" | "ACTIVE" | "EXPIRED" | "CANCELLED" | "";
  billing_period: string;
  expires_at: string | null;
  modules: string[];
  max_users: number;
  max_stores: number;
  used_users: number;
  used_stores: number;
  max_orders_monthly: number;
  used_orders_month: number;
  orders_exceeded: boolean;
  orders_included: boolean;
};

const CATEGORIES = [
  ["GENERAL", "Umum"],
  ["INTEGRATION", "Integrasi marketplace"],
  ["INVENTORY", "Stok & inventori"],
  ["ORDER", "Pesanan"],
  ["BILLING", "Tagihan & paket"],
  ["BUG", "Laporan bug"],
] as const;

/* ------------------------------------------------------------ subscription */

function Usage({
  label,
  used,
  max,
}: {
  label: string;
  used: number;
  max: number;
}) {
  const pct = max > 0 ? Math.min(100, (used / max) * 100) : 0;
  const full = max > 0 && used >= max;
  return (
    <div>
      <div className="mb-1 flex justify-between text-[12.5px]">
        <span className="text-navy-700">{label}</span>
        <span
          className={cn(
            "tabular-nums",
            full ? "font-semibold text-red-600" : "text-navy-500",
          )}
        >
          {formatNumber(used)} / {max > 0 ? formatNumber(max) : "∞"}
        </span>
      </div>
      <div className="h-2 rounded-full bg-surface">
        <div
          className={cn(
            "h-2 rounded-full",
            full ? "bg-red-500" : "bg-[#007aff]",
          )}
          style={{ width: max > 0 ? `${pct}%` : "0%" }}
        />
      </div>
    </div>
  );
}

function SubscriptionCard() {
  const q = useQuery({
    queryKey: ["subscription"],
    queryFn: () => api<Entitlement>("/subscription"),
  });
  const e = q.data;
  if (!e) return null;
  if (!e.has_plan) {
    return (
      <SectionCard title="Paket langganan" className="mb-4">
        <p className="text-[13px] text-navy-500">
          Akun Anda belum terhubung ke paket langganan. Semua modul tetap dapat
          digunakan.{" "}
          <Link
            href="/billing"
            className="font-medium text-[#007aff] hover:underline"
          >
            Lihat paket
          </Link>
        </p>
      </SectionCard>
    );
  }
  const expired = e.status === "EXPIRED" || e.status === "CANCELLED";
  return (
    <SectionCard
      title={`Paket ${e.plan_name}`}
      description={`Tagihan ${periodInfo(e.billing_period).label.toLowerCase()}`}
      actions={
        <div className="flex items-center gap-2">
          <BoStatus status={e.status} />
          <Link
            href="/billing"
            className="text-[12.5px] font-medium text-[#007aff] hover:underline"
          >
            Kelola langganan
          </Link>
        </div>
      }
      className="mb-4"
    >
      {expired && (
        <Alert tone="warning" className="mb-4">
          Langganan Anda{" "}
          {e.status === "EXPIRED" ? "telah berakhir" : "dibatalkan"}. Perpanjang
          di menu{" "}
          <Link href="/billing" className="font-medium underline">
            Langganan &amp; Pembayaran
          </Link>
          .
        </Alert>
      )}
      <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
        <div className="space-y-3 md:col-span-2">
          <Usage label="User / member" used={e.used_users} max={e.max_users} />
          <Usage label="Toko" used={e.used_stores} max={e.max_stores} />
          <Usage
            label={
              e.orders_included
                ? "Kuota gratis pesanan bulan ini"
                : "Pesanan bulan ini"
            }
            used={e.used_orders_month}
            max={e.max_orders_monthly}
          />
        </div>
        <div>
          <p className="mb-1.5 text-[12px] text-navy-500">
            Berlaku sampai {formatDateTime(e.expires_at)}
          </p>
          <div className="flex flex-wrap gap-1">
            {e.modules.map((m) => (
              <span
                key={m}
                className="rounded-md bg-surface px-1.5 py-0.5 text-[10.5px] font-semibold text-navy-700"
              >
                {moduleLabel(m)}
              </span>
            ))}
          </div>
        </div>
      </div>
    </SectionCard>
  );
}

/* ------------------------------------------------------------ tickets */

function TicketsPanel() {
  const qc = useQueryClient();
  const tickets = useQuery({
    queryKey: ["support", "tickets"],
    queryFn: async () =>
      (await api<{ data: Ticket[] }>("/support/tickets")).data,
  });
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState({
    subject: "",
    message: "",
    category: "GENERAL",
    priority: "MEDIUM",
  });
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [reply, setReply] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{
    tone: "success" | "error";
    text: string;
  } | null>(null);

  const detail = useQuery({
    queryKey: ["support", "ticket", selectedId],
    queryFn: () => api<TicketDetail>(`/support/tickets/${selectedId}`),
    enabled: !!selectedId,
  });

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await api<{ ticket_no: string }>("/support/tickets", {
        method: "POST",
        body: form,
      });
      setNotice({
        tone: "success",
        text: `Tiket ${res.ticket_no} terkirim. Tim PROViO akan membalas di sini.`,
      });
      setCreating(false);
      setForm({
        subject: "",
        message: "",
        category: "GENERAL",
        priority: "MEDIUM",
      });
      qc.invalidateQueries({ queryKey: ["support"] });
    } catch (err) {
      setNotice({ tone: "error", text: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  async function sendReply() {
    if (!selectedId || !reply.trim()) return;
    setBusy(true);
    try {
      await api(`/support/tickets/${selectedId}/reply`, {
        method: "POST",
        body: { message: reply },
      });
      setReply("");
      qc.invalidateQueries({ queryKey: ["support"] });
    } catch (err) {
      setNotice({ tone: "error", text: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  const columns: TableColumn<Ticket>[] = [
    {
      key: "no",
      header: "No. Tiket",
      sortValue: (t) => t.ticket_no,
      render: (t) => (
        <span className="font-mono text-[12px] font-semibold text-navy-900">
          {t.ticket_no}
        </span>
      ),
    },
    {
      key: "subject",
      header: "Subjek",
      sortValue: (t) => t.subject,
      render: (t) => (
        <div className="max-w-[360px] whitespace-normal">
          <p className="font-medium text-navy-900">{t.subject}</p>
          <p className="text-[11.5px] text-navy-500">
            {CATEGORIES.find(([c]) => c === t.category)?.[1] ?? t.category}
          </p>
        </div>
      ),
    },
    {
      key: "priority",
      header: "Prioritas",
      sortValue: (t) => t.priority,
      csvValue: (t) => t.priority,
      render: (t) => <BoStatus status={t.priority} />,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (t) => t.status,
      csvValue: (t) => t.status,
      render: (t) => <BoStatus status={t.status} />,
    },
    {
      key: "replies",
      header: "Balasan",
      align: "right",
      sortValue: (t) => t.reply_count,
      render: (t) => <span className="tabular-nums">{t.reply_count}</span>,
    },
    {
      key: "updated",
      header: "Terakhir diperbarui",
      sortValue: (t) => t.updated_at,
      csvValue: (t) => t.updated_at,
      render: (t) => (
        <span className="text-[12px]">{formatDateTime(t.updated_at)}</span>
      ),
    },
  ];

  const d = detail.data;

  return (
    <SectionCard
      title="Tiket bantuan"
      description="Laporkan kendala ke tim PROViO dan pantau balasannya."
      actions={
        <Button size="sm" onClick={() => setCreating(true)}>
          <Plus className="h-4 w-4" /> Buat Tiket
        </Button>
      }
      className="mb-4"
    >
      {notice && (
        <Alert tone={notice.tone} className="mb-3">
          {notice.text}
        </Alert>
      )}
      <EnterpriseDataTable
        data={tickets.data ?? []}
        columns={columns}
        getRowId={(t) => t.id}
        isLoading={tickets.isLoading}
        error={tickets.error}
        onRetry={() => tickets.refetch()}
        onRowClick={(t) => setSelectedId(t.id)}
        searchPlaceholder="Cari no. tiket atau subjek…"
        searchMatcher={(t, x) =>
          `${t.ticket_no} ${t.subject}`.toLowerCase().includes(x.toLowerCase())
        }
        filters={[
          {
            key: "status",
            label: "Status",
            options: ["OPEN", "IN_PROGRESS", "RESOLVED", "CLOSED"].map((s) => ({
              value: s,
              label: statusText(s),
            })),
          },
        ]}
        filterMatcher={(t, f) => !f.status || t.status === f.status}
        exportFilename="tiket-bantuan.csv"
        emptyTitle="Belum ada tiket"
        emptyDescription="Klik Buat Tiket bila Anda butuh bantuan tim PROViO."
      />

      <Modal
        open={creating}
        onClose={() => setCreating(false)}
        title="Buat Tiket Bantuan"
        description="Jelaskan kendala Anda selengkap mungkin: langkah, toko/SKU terkait, dan pesan error."
        footer={
          <>
            <Button variant="outline" onClick={() => setCreating(false)}>
              Batal
            </Button>
            <Button type="submit" form="ticket-form" loading={busy}>
              <Send className="h-4 w-4" /> Kirim tiket
            </Button>
          </>
        }
      >
        <form id="ticket-form" onSubmit={create} className="space-y-4">
          <Field label="Subjek" htmlFor="tk-subject">
            <Input
              id="tk-subject"
              required
              maxLength={200}
              value={form.subject}
              onChange={(e) => setForm({ ...form, subject: e.target.value })}
              placeholder="Stok Shopee tidak tersinkron"
            />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Kategori" htmlFor="tk-cat">
              <Select
                id="tk-cat"
                value={form.category}
                onChange={(e) => setForm({ ...form, category: e.target.value })}
              >
                {CATEGORIES.map(([v, l]) => (
                  <option key={v} value={v}>
                    {l}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Prioritas" htmlFor="tk-prio">
              <Select
                id="tk-prio"
                value={form.priority}
                onChange={(e) => setForm({ ...form, priority: e.target.value })}
              >
                <option value="LOW">Rendah</option>
                <option value="MEDIUM">Sedang</option>
                <option value="HIGH">Tinggi (operasional terhenti)</option>
              </Select>
            </Field>
          </div>
          <Field label="Pesan" htmlFor="tk-msg">
            <Textarea
              id="tk-msg"
              required
              rows={6}
              maxLength={10000}
              value={form.message}
              onChange={(e) => setForm({ ...form, message: e.target.value })}
            />
          </Field>
        </form>
      </Modal>

      <DetailDrawer
        open={!!selectedId}
        onClose={() => {
          setSelectedId(null);
          setReply("");
        }}
        title={d?.subject ?? "Memuat…"}
        subtitle={
          d
            ? `${d.ticket_no} · dibuat ${formatDateTime(d.created_at)}`
            : undefined
        }
        badge={d ? <BoStatus status={d.status} /> : undefined}
        footer={
          d && (
            <Button onClick={sendReply} loading={busy} disabled={!reply.trim()}>
              <Send className="h-4 w-4" /> Kirim balasan
            </Button>
          )
        }
      >
        {d && (
          <>
            <div className="space-y-3">
              <div className="mr-6 rounded-xl border border-line bg-surface/60 p-3">
                <p className="mb-1 text-[11px] font-semibold text-navy-500">
                  Anda · {formatDateTime(d.created_at)}
                </p>
                <p className="text-[13px] whitespace-pre-wrap text-navy-900">
                  {d.message}
                </p>
              </div>
              {d.replies.map((r) => (
                <div
                  key={r.id}
                  className={cn(
                    "rounded-xl border p-3",
                    r.author_type === "ADMIN"
                      ? "ml-6 border-blue-100 bg-blue-50/60"
                      : "mr-6 border-line bg-surface/60",
                  )}
                >
                  <p className="mb-1 text-[11px] font-semibold text-navy-500">
                    {r.author_type === "ADMIN"
                      ? `Tim PROViO · ${r.author_name}`
                      : r.author_name || "Anda"}{" "}
                    · {formatDateTime(r.created_at)}
                  </p>
                  <p className="text-[13px] whitespace-pre-wrap text-navy-900">
                    {r.message}
                  </p>
                </div>
              ))}
            </div>
            <Field
              label="Balas"
              htmlFor="tk-reply"
              hint={
                d.status === "RESOLVED" || d.status === "CLOSED"
                  ? "Membalas akan membuka kembali tiket ini."
                  : undefined
              }
            >
              <Textarea
                id="tk-reply"
                rows={4}
                value={reply}
                onChange={(e) => setReply(e.target.value)}
              />
            </Field>
          </>
        )}
      </DetailDrawer>
    </SectionCard>
  );
}

/* ------------------------------------------------------------ feedback */

function StarInput({
  value,
  onChange,
  label,
}: {
  value: number;
  onChange: (v: number) => void;
  label: string;
}) {
  return (
    <div>
      <p className="mb-1.5 text-sm font-medium text-navy-700">{label}</p>
      <div className="flex gap-1" role="radiogroup" aria-label={label}>
        {[1, 2, 3, 4, 5].map((i) => (
          <button
            key={i}
            type="button"
            role="radio"
            aria-checked={value === i}
            aria-label={`${i} bintang`}
            onClick={() => onChange(i)}
            className="rounded p-0.5 hover:scale-110"
          >
            <Star
              className={cn(
                "h-7 w-7",
                i <= value ? "fill-amber-400 text-amber-400" : "text-slate-300",
              )}
            />
          </button>
        ))}
      </div>
    </div>
  );
}

function FeedbackPanel() {
  const [csat, setCsat] = useState(0);
  const [ux, setUx] = useState(0);
  const [nps, setNps] = useState<number | null>(null);
  const [csatComment, setCsatComment] = useState("");
  const [general, setGeneral] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    if (!csat || !ux || nps === null)
      return setError(
        "Lengkapi penilaian kepuasan, pengalaman, dan rekomendasi.",
      );
    setBusy(true);
    try {
      await api("/support/feedback", {
        method: "POST",
        body: {
          csat_score: csat,
          ux_score: ux,
          nps_score: nps,
          csat_comment: csatComment,
          general_comment: general,
        },
      });
      setSent(true);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return (
      <SectionCard title="Feedback">
        <div className="flex flex-col items-center gap-2 py-6 text-center">
          <CheckCircle2 className="h-10 w-10 text-emerald-500" />
          <p className="text-[15px] font-semibold text-navy-900">
            Terima kasih atas masukan Anda!
          </p>
          <p className="text-[13px] text-navy-500">
            Masukan ini langsung diterima tim produk PROViO.
          </p>
          <Button
            variant="outline"
            size="sm"
            className="mt-2"
            onClick={() => {
              setSent(false);
              setCsat(0);
              setUx(0);
              setNps(null);
              setCsatComment("");
              setGeneral("");
            }}
          >
            Kirim feedback lain
          </Button>
        </div>
      </SectionCard>
    );
  }

  return (
    <SectionCard
      title="Beri feedback"
      description="Bantu kami meningkatkan PROViO. Hanya butuh 1 menit."
    >
      {error && (
        <Alert tone="error" className="mb-4">
          {error}
        </Alert>
      )}
      <form onSubmit={submit} className="space-y-5">
        <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
          <StarInput
            label="Seberapa puas Anda dengan PROViO?"
            value={csat}
            onChange={setCsat}
          />
          <StarInput
            label="Seberapa mudah PROViO digunakan?"
            value={ux}
            onChange={setUx}
          />
        </div>
        <div>
          <p className="mb-1.5 text-sm font-medium text-navy-700">
            Seberapa mungkin Anda merekomendasikan PROViO ke rekan bisnis?
            (0–10)
          </p>
          <div
            className="flex flex-wrap gap-1.5"
            role="radiogroup"
            aria-label="Skor rekomendasi"
          >
            {Array.from({ length: 11 }, (_, i) => (
              <button
                key={i}
                type="button"
                role="radio"
                aria-checked={nps === i}
                onClick={() => setNps(i)}
                className={cn(
                  "h-9 w-9 rounded-lg border text-[13px] font-semibold tabular-nums transition",
                  nps === i
                    ? "border-[#007aff] bg-[#007aff] text-white"
                    : "border-line bg-white text-navy-700 hover:bg-surface",
                )}
              >
                {i}
              </button>
            ))}
          </div>
          <div className="mt-1 flex max-w-[460px] justify-between text-[11px] text-navy-500">
            <span>Tidak mungkin</span>
            <span>Sangat mungkin</span>
          </div>
        </div>
        <Field label="Apa alasan utama penilaian Anda?" htmlFor="fb-csat">
          <Textarea
            id="fb-csat"
            rows={2}
            maxLength={5000}
            value={csatComment}
            onChange={(e) => setCsatComment(e.target.value)}
          />
        </Field>
        <Field label="Saran atau fitur yang Anda harapkan" htmlFor="fb-general">
          <Textarea
            id="fb-general"
            rows={3}
            maxLength={5000}
            value={general}
            onChange={(e) => setGeneral(e.target.value)}
          />
        </Field>
        <Button type="submit" loading={busy}>
          <MessageSquareHeart className="h-4 w-4" /> Kirim feedback
        </Button>
      </form>
    </SectionCard>
  );
}

export function SupportView() {
  return (
    <div>
      <EnterprisePageHeader
        category="Akun"
        title="Bantuan & Feedback"
        description="Paket langganan Anda, tiket bantuan ke tim PROViO, dan masukan untuk produk."
        actions={
          <LifeBuoy
            className="hidden h-6 w-6 text-[#FF9500] sm:block"
            aria-hidden
          />
        }
      />
      <SubscriptionCard />
      <TicketsPanel />
      <FeedbackPanel />
    </div>
  );
}
