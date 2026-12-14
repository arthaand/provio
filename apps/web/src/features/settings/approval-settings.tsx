"use client";

import { useQueryClient } from "@tanstack/react-query";
import { ClipboardCheck, Loader2, ShieldCheck } from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";
import { errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { cn, formatNumber } from "@/lib/utils/format";
import {
  approvalKeys,
  DEFAULT_POLICIES,
  saveApprovalPolicy,
  useApprovalPolicies,
  type ApprovalModule,
  type ApprovalPolicy,
} from "./approval-api";

const MODULES: { module: ApprovalModule; title: string; href: string; what: string; on: string; off: string }[] = [
  {
    module: "PURCHASE_ORDER",
    title: "Purchase Order (Procure)",
    href: "/purchase/orders",
    what: "PO yang diajukan menunggu persetujuan sebelum bisa dikirim ke supplier.",
    on: "PO menunggu persetujuan sebelum dikirim ke supplier.",
    off: "PO langsung disetujui saat diajukan, lalu bisa dikirim ke supplier.",
  },
  {
    module: "STOCK_OPNAME",
    title: "Stock Opname",
    href: "/stock-opname",
    what: "Selisih hasil hitung baru diposting ke stok setelah disetujui.",
    on: "Hasil hitung menunggu persetujuan sebelum selisihnya diposting ke stok.",
    off: "Selisih langsung diposting ke stok saat hasil hitung diajukan.",
  },
  {
    module: "STOCK_ADJUSTMENT",
    title: "Stock Adjustment & Write-Off",
    href: "/stock-adjustment",
    what: "Koreksi stok, kerusakan, dan penghapusan buku diposting ke stok & channel setelah disetujui.",
    on: "Pengajuan adjustment menunggu persetujuan sebelum diposting ke ledger & disinkronkan ke channel.",
    off: "Adjustment langsung diposting ke ledger & disinkronkan ke channel saat diajukan.",
  },
  {
    module: "RECONCILIATION",
    title: "Rekonsiliasi Stok",
    href: "/reconciliation",
    what: "Aksi push alokasi stok ke marketplace perlu persetujuan.",
    on: "Push alokasi stok ke marketplace menunggu persetujuan.",
    off: "Push alokasi stok langsung dijalankan saat diminta.",
  },
];

const dateTime = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

function Toggle({ checked, disabled, onChange, label }: { checked: boolean; disabled?: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-50",
        checked ? "bg-[#34C759]" : "bg-[#CBD5E1]",
      )}
    >
      <span className={cn("inline-block h-5 w-5 rounded-full bg-white shadow transition", checked ? "translate-x-[22px]" : "translate-x-0.5")} />
    </button>
  );
}

function ModuleRow({ meta, policy, canEdit }: { meta: (typeof MODULES)[number]; policy: ApprovalPolicy; canEdit: boolean }) {
  const qc = useQueryClient();
  const [draft, setDraft] = useState(policy);
  const [thresholdText, setThresholdText] = useState(policy.threshold > 0 ? formatNumber(policy.threshold) : "");
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    setDraft(policy);
    setThresholdText(policy.threshold > 0 ? formatNumber(policy.threshold) : "");
  }, [policy]);

  const isPO = meta.module === "PURCHASE_ORDER";
  const dirty =
    draft.enabled !== policy.enabled || draft.separate_approver !== policy.separate_approver || (isPO && draft.threshold !== policy.threshold);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  async function save() {
    setSaving(true);
    setMsg(null);
    try {
      await saveApprovalPolicy(draft);
      await qc.invalidateQueries({ queryKey: approvalKeys.all });
      setMsg({ ok: true, text: "Pengaturan disimpan." });
    } catch (err) {
      setMsg({ ok: false, text: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  const summary = !draft.enabled
    ? meta.off
    : isPO && draft.threshold > 0
      ? `PO senilai Rp${formatNumber(draft.threshold)} atau lebih menunggu persetujuan; di bawahnya langsung disetujui saat diajukan.`
      : meta.on;

  return (
    <div className="grid gap-4 border-t border-[#EEF2F7] px-5 py-4 first:border-t-0 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1.4fr)_auto] lg:items-start">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <Link href={meta.href} className="text-[14px] font-bold text-[#0B132B] hover:text-[#007AFF]">
            {meta.title}
          </Link>
          <span
            className={cn(
              "rounded-full px-2 py-0.5 text-[11px] font-bold",
              policy.enabled ? "bg-[#DCFCE7] text-[#15803D]" : "bg-[#F1F5F9] text-[#475569]",
            )}
          >
            {policy.enabled ? "Wajib approval" : "Tanpa approval"}
          </span>
        </div>
        <p className="mt-1 text-[12.5px] text-[#64748B]">{meta.what}</p>
        {policy.custom && policy.updated_at && (
          <p className="mt-1 text-[11.5px] text-[#94A3B8]">
            Diubah {policy.updated_by ? `oleh ${policy.updated_by} ` : ""}· {dateTime.format(new Date(policy.updated_at))}
          </p>
        )}
      </div>

      <div className="space-y-3">
        <label className="flex items-start justify-between gap-3">
          <span>
            <span className="block text-[13px] font-semibold text-[#0F172A]">Wajib approval</span>
            <span className="block text-[12px] text-[#64748B]">Matikan bila dokumen boleh langsung diproses oleh yang mengajukan.</span>
          </span>
          <Toggle
            label={`Wajib approval ${meta.title}`}
            checked={draft.enabled}
            disabled={!canEdit}
            onChange={(v) => setDraft((d) => ({ ...d, enabled: v, separate_approver: v ? d.separate_approver : false }))}
          />
        </label>
        <label className="flex items-start justify-between gap-3">
          <span>
            <span className={cn("block text-[13px] font-semibold", draft.enabled ? "text-[#0F172A]" : "text-[#94A3B8]")}>
              Approver harus user lain
            </span>
            <span className="block text-[12px] text-[#64748B]">Dual control: yang mengajukan tidak bisa menyetujui sendiri.</span>
          </span>
          <Toggle
            label={`Approver harus user lain untuk ${meta.title}`}
            checked={draft.enabled && draft.separate_approver}
            disabled={!canEdit || !draft.enabled}
            onChange={(v) => setDraft((d) => ({ ...d, separate_approver: v }))}
          />
        </label>
        {isPO && (
          <label className="block">
            <span className={cn("block text-[13px] font-semibold", draft.enabled ? "text-[#0F172A]" : "text-[#94A3B8]")}>
              Approval hanya untuk PO mulai nilai
            </span>
            <span className="mt-1 flex items-center gap-2">
              <span className="relative">
                <span className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-[12.5px] text-[#64748B]">Rp</span>
                <input
                  inputMode="numeric"
                  value={thresholdText}
                  disabled={!canEdit || !draft.enabled}
                  placeholder="0"
                  onChange={(e) => {
                    const n = Number(e.target.value.replace(/\D/g, "")) || 0;
                    setThresholdText(n > 0 ? formatNumber(n) : "");
                    setDraft((d) => ({ ...d, threshold: n }));
                  }}
                  className="h-9 w-44 rounded-lg border border-[#CBD5E1] pr-2 pl-8 text-right text-[13px] disabled:bg-[#F1F5F9]"
                />
              </span>
              <span className="text-[12px] text-[#64748B]">Kosong = semua PO perlu approval.</span>
            </span>
          </label>
        )}
        <p className="rounded-lg bg-[#F8FAFC] px-3 py-2 text-[12px] text-[#475569]">{summary}</p>
      </div>

      <div className="flex flex-col items-start gap-1.5 lg:items-end">
        {dirty && (
          <span className="rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-0.5 text-[11px] font-bold text-[#B45309]">
            Belum disimpan
          </span>
        )}
        {canEdit && (
          <button
            type="button"
            disabled={!dirty || saving}
            onClick={save}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-40"
          >
            {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            Simpan
          </button>
        )}
        {msg && <p className={cn("text-[12px]", msg.ok ? "text-[#15803D]" : "text-[#B91C1C]")}>{msg.text}</p>}
      </div>
    </div>
  );
}

/** Settings > Approval: per-module approval workflow. */
export function ApprovalSettingsCard() {
  const canEdit = useCan("merchant:manage");
  const q = useApprovalPolicies();
  const byModule = new Map((q.data ?? []).map((p) => [p.module, p]));

  return (
    <div className="overflow-hidden rounded-2xl border border-[#E6ECF5] bg-white">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[#EEF2F7] px-5 py-4">
        <div className="max-w-2xl">
          <div className="flex items-center gap-2">
            <ClipboardCheck className="h-4 w-4 text-[#007AFF]" />
            <h2 className="text-[15.5px] font-bold text-[#0B132B]">Pengaturan Approval</h2>
          </div>
          <p className="mt-1 text-[12.5px] text-[#64748B]">
            Tentukan modul mana yang dokumennya harus disetujui sebelum diproses, dan apakah penyetujunya harus user lain.
          </p>
        </div>
        {!canEdit && (
          <span className="inline-flex items-center gap-1.5 rounded-lg bg-[#F1F5F9] px-2.5 py-1.5 text-[12px] text-[#475569]">
            <ShieldCheck className="h-3.5 w-3.5" /> Hanya pemilik / admin merchant yang bisa mengubah
          </span>
        )}
      </div>
      {q.isError ? (
        <p className="px-5 py-4 text-[12.5px] text-[#B91C1C]">{errorMessage(q.error)}</p>
      ) : q.isLoading ? (
        <p className="flex items-center gap-2 px-5 py-4 text-[12.5px] text-[#64748B]">
          <Loader2 className="h-4 w-4 animate-spin" /> Memuat pengaturan…
        </p>
      ) : (
        MODULES.map((m) => <ModuleRow key={m.module} meta={m} policy={byModule.get(m.module) ?? DEFAULT_POLICIES[m.module]} canEdit={canEdit} />)
      )}
    </div>
  );
}
