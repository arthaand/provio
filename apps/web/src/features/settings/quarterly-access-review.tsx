"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarCheck2, CheckCircle2, ClipboardCheck, Clock, ShieldAlert } from "lucide-react";
import { useState } from "react";
import { api, errorMessage } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";

type AccessReviewSnapshotMember = {
  user_id: string;
  email: string;
  role_code: string;
  role_name: string;
  store_access_scope: string;
  allowed_store_codes: string[];
};

type AccessReviewItem = {
  id: string;
  merchant_id: string;
  quarter_label: string;
  reviewed_by: string;
  reviewer_email: string;
  total_members: number;
  owners_count: number;
  revoked_count: number;
  notes: string;
  member_snapshot: AccessReviewSnapshotMember[];
  next_due_at: string;
  reviewed_at: string;
};

type AccessReviewSummary = {
  status: "COMPLIANT" | "DUE_SOON" | "OVERDUE" | "NEVER_REVIEWED";
  current_quarter: string;
  last_reviewed_at?: string;
  next_due_at?: string;
  days_remaining: number;
  items: AccessReviewItem[];
};

export function QuarterlyAccessReviewCard({ activeMembersCount }: { activeMembersCount: number }) {
  const me = useSession();
  const canManage = useCan("merchant:manage");
  const queryClient = useQueryClient();

  const [notes, setNotes] = useState("");
  const [revokedCount, setRevokedCount] = useState(0);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const reviewQuery = useQuery({
    queryKey: ["seller-access-reviews", me.merchant_id],
    queryFn: () => api<AccessReviewSummary>("/seller/access-reviews"),
  });

  const submitMutation = useMutation({
    mutationFn: () =>
      api<AccessReviewItem>("/seller/access-reviews", {
        method: "POST",
        body: {
          notes:
            notes.trim() ||
            `Attestasi review hak akses triwulanan (${reviewQuery.data?.current_quarter ?? "berjalan"}): seluruh role & cakupan store anggota telah diverifikasi sesuai prinsip least-privilege.`,
          revoked_count: Math.max(0, revokedCount),
        },
      }),
    onSuccess: async (rec) => {
      setNotes("");
      setRevokedCount(0);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["seller-access-reviews"] }),
        queryClient.invalidateQueries({ queryKey: ["seller-members"] }),
      ]);
      setToast({
        tone: "ok",
        msg: `Review Akses Triwulanan (${rec.quarter_label}) berhasil disahkan dan dicatat ke Audit Log. Jatuh tempo berikutnya: ${new Date(rec.next_due_at).toLocaleDateString("id-ID")}.`,
      });
    },
    onError: (err) => {
      setToast({ tone: "err", msg: errorMessage(err) });
    },
  });

  const data = reviewQuery.data;
  const status = data?.status ?? "NEVER_REVIEWED";
  const history = data?.items ?? [];

  const statusMeta =
    status === "COMPLIANT"
      ? {
          label: "Tersertifikasi Triwulan Ini",
          cls: "border-[#A7F3D0] bg-[#ECFDF5] text-[#059669]",
          icon: <CheckCircle2 className="h-3.5 w-3.5" />,
        }
      : status === "DUE_SOON"
        ? {
            label: `Jatuh Tempo ${data?.days_remaining ?? 0} Hari Lagi`,
            cls: "border-[#FDE68A] bg-[#FFFBEB] text-[#B45309]",
            icon: <Clock className="h-3.5 w-3.5" />,
          }
        : {
            label: status === "OVERDUE" ? "Melewati Jadwal Triwulanan" : "Wajib Review Triwulanan Pertama",
            cls: "border-[#FECACA] bg-[#FEF2F2] text-[#DC2626]",
            icon: <ShieldAlert className="h-3.5 w-3.5" />,
          };

  return (
    <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[#EEF2F7] px-5 py-4">
        <div className="max-w-2xl">
          <div className="flex items-center gap-2">
            <CalendarCheck2 className="h-4 w-4 text-[#007AFF]" />
            <h2 className="text-[15.5px] font-bold text-[#0B132B]">
              Review Hak Akses Triwulanan (ISO/IEC 27001:2022 Annex A.5.18)
            </h2>
          </div>
          <p className="mt-1 text-[12.5px] text-[#64748B]">
            Verifikasi berkala setiap 90 hari atas daftar anggota aktif, role RBAC, dan pembatasan akses per Store.
            Setiap pengesahan menyimpan snapshot anggota secara permanen ke tabel kepatuhan dan Audit Trail.
          </p>
        </div>
        <span
          className={cn(
            "inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[11.5px] font-bold",
            statusMeta.cls,
          )}
        >
          {statusMeta.icon}
          <span>{statusMeta.label}</span>
        </span>
      </div>

      <div className="space-y-4 p-5">
        {toast && (
          <div
            className={cn(
              "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[12.5px] font-medium",
              toast.tone === "ok"
                ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
                : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
            )}
          >
            <span>{toast.msg}</span>
            <button type="button" onClick={() => setToast(null)} className="ml-3 text-xs underline">
              Tutup
            </button>
          </div>
        )}

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
            <p className="text-[11px] font-semibold text-[#64748B] uppercase">Periode Berjalan</p>
            <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#0F172A]">
              {data?.current_quarter ?? "—"}
            </p>
          </div>
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
            <p className="text-[11px] font-semibold text-[#64748B] uppercase">Anggota Ditinjau</p>
            <p className="mt-0.5 font-mono text-[15px] font-extrabold text-[#007AFF]">
              {formatNumber(activeMembersCount)} Akun
            </p>
          </div>
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
            <p className="text-[11px] font-semibold text-[#64748B] uppercase">Review Terakhir</p>
            <p className="mt-0.5 text-[13px] font-bold text-[#0F172A]">
              {data?.last_reviewed_at
                ? new Date(data.last_reviewed_at).toLocaleDateString("id-ID", {
                    day: "2-digit",
                    month: "short",
                    year: "numeric",
                  })
                : "Belum pernah"}
            </p>
          </div>
          <div className="rounded-xl border border-[#E6ECF5] bg-[#F8FAFC] p-3">
            <p className="text-[11px] font-semibold text-[#64748B] uppercase">Jatuh Tempo (+90 Hari)</p>
            <p className="mt-0.5 text-[13px] font-bold text-[#0F172A]">
              {data?.next_due_at
                ? new Date(data.next_due_at).toLocaleDateString("id-ID", {
                    day: "2-digit",
                    month: "short",
                    year: "numeric",
                  })
                : "Segera disahkan"}
            </p>
          </div>
        </div>

        {canManage && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              submitMutation.mutate();
            }}
            className="grid gap-3 rounded-xl border border-[#DBEAFE] bg-[#F8FAFF] p-4 sm:grid-cols-[1fr_160px_auto]"
          >
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#1E293B]">
                Catatan Attestasi Review Triwulanan
              </label>
              <input
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Contoh: Seluruh hak akses staf gudang & finance telah ditinjau sesuai jobdesc Q4..."
                className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 text-[12.5px]"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11.5px] font-semibold text-[#1E293B]">
                Akun Dicabut Kuartal Ini
              </label>
              <input
                type="number"
                min={0}
                value={revokedCount}
                onChange={(e) => setRevokedCount(Math.max(0, Number(e.target.value) || 0))}
                className="h-9 w-full rounded-lg border border-[#CBD5E1] bg-white px-3 font-mono text-[12.5px]"
              />
            </div>
            <div className="flex items-end">
              <button
                type="submit"
                disabled={submitMutation.isPending}
                className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60 sm:w-auto"
              >
                <ClipboardCheck className="h-4 w-4" />
                <span>{submitMutation.isPending ? "Menyimpan..." : "Sahkan Review Triwulanan"}</span>
              </button>
            </div>
          </form>
        )}

        {history.length > 0 && (
          <div className="overflow-x-auto rounded-xl border border-[#EEF2F7]">
            <table className="w-full min-w-[680px] border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-[#EEF2F7] bg-[#F8FAFC] text-[11px] font-bold text-[#475569] uppercase">
                  <th className="px-3.5 py-2.5">Kuartal</th>
                  <th className="px-3.5 py-2.5">Tanggal Pengesahan</th>
                  <th className="px-3.5 py-2.5">Peninjau (Reviewer)</th>
                  <th className="px-3.5 py-2.5">Anggota / Dicabut</th>
                  <th className="px-3.5 py-2.5">Catatan Kepatuhan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {history.slice(0, 5).map((item) => (
                  <tr key={item.id} className="hover:bg-[#FAFBFD]">
                    <td className="px-3.5 py-2.5 font-mono font-bold text-[#007AFF]">{item.quarter_label}</td>
                    <td className="px-3.5 py-2.5 text-[#334155]">
                      {new Date(item.reviewed_at).toLocaleString("id-ID")}
                    </td>
                    <td className="px-3.5 py-2.5 font-medium text-[#0F172A]">{item.reviewer_email}</td>
                    <td className="px-3.5 py-2.5 font-mono text-[#334155]">
                      {item.total_members} aktif · {item.revoked_count} dicabut
                    </td>
                    <td className="max-w-xs truncate px-3.5 py-2.5 text-[#64748B]" title={item.notes}>
                      {item.notes || "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
