"use client";

import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CalendarClock, Database, Eye, Loader2, Mail, Package, Pencil, Plus, Send, Store, Trash2, X } from "lucide-react";
import { useRouter } from "next/navigation";
import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ConfirmDialog, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import {
  deleteReport,
  previewReport,
  reportError,
  reportKeys,
  saveReport,
  testReport,
  useReports,
  type ReportConfig,
  type ReportDelivery,
  type ReportFrequency,
  type ReportSection,
  type ReportsState,
  type SavedReport,
} from "@/features/settings/reports-api";
import { ReportProducts } from "@/features/settings/report-products";
import { SettingsNav } from "@/features/settings/settings-nav";
import { ApiError } from "@/lib/api/client";
import { useCan, useSession } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import Link from "next/link";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn, formatNumber } from "@/lib/utils/format";

const DAYS = ["Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"];
// The days a report covers follow its schedule; same rules as periodAt in services/api/internal/reports.
const FREQUENCIES: { value: ReportFrequency; label: string; data: string; rule: string }[] = [
  { value: "DAILY", label: "Harian", data: "kemarin (H-1)", rule: "Berisi data sehari sebelumnya (H-1). Contoh: dikirim tanggal 10, isinya data tanggal 9." },
  { value: "WEEKLY", label: "Mingguan", data: "7 hari terakhir sampai H-1", rule: "Berisi data 7 hari sampai H-1. Contoh: dikirim tanggal 10, isinya data tanggal 3 sampai 9." },
  { value: "MONTHLY", label: "Bulanan", data: "bulan sebelumnya", rule: "Selalu dikirim tanggal 1, berisi data bulan sebelumnya. Contoh: dikirim 1 Januari, isinya data Desember." },
];
const frequencyOf = (f: ReportFrequency) => FREQUENCIES.find((x) => x.value === f)!;
const EMAIL = /^[^\s@<>,;]+@[^\s@<>,;]+\.[^\s@<>,;]+$/;

const hour = (h: number) => `${String(h).padStart(2, "0")}:00 WIB`;
const moment = new Intl.DateTimeFormat("id-ID", { weekday: "long", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "Asia/Jakarta" });
const at = (iso: string) => `${moment.format(new Date(iso))} WIB`;

function scheduleText(r: ReportConfig): string {
  if (r.frequency === "WEEKLY") return `Setiap ${DAYS[r.weekday - 1]}, ${hour(r.send_hour)}`;
  if (r.frequency === "MONTHLY") return `Setiap tanggal 1, ${hour(r.send_hour)}`;
  return `Setiap hari, ${hour(r.send_hour)}`;
}

const card = "rounded-2xl border border-[#E6ECF5] bg-white";
const input = "h-10 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] text-[#0F172A] focus:border-[#007AFF] focus:outline-none";
const primary =
  "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50";
const secondary =
  "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl border border-[#CBD5E1] bg-white px-4 text-[13px] font-semibold text-[#334155] hover:bg-[#F8FAFC] disabled:opacity-50";

/** The catalog item whose alert window is configurable. */
const LOSS_STREAK_ITEM = "growth.loss_streak";

export function ReportsSettingsView() {
  const canManage = useCan("merchant:manage");
  const router = useRouter();
  const qc = useQueryClient();
  const query = useReports(canManage);
  const [editing, setEditing] = useState<ReportConfig | SavedReport | null>(null);
  const [testing, setTesting] = useState<ReportConfig | null>(null);
  const [removing, setRemoving] = useState<SavedReport | null>(null);
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null);
  const state = query.data;
  const { t } = useLocale();
  // The API answers plan_required below Enterprise: the e-mails are an Enterprise feature.
  const planLocked = query.error instanceof ApiError && query.error.code === "plan_required";

  useEffect(() => {
    if (!canManage) router.replace("/profile");
  }, [canManage, router]);
  if (!canManage) return null;

  const refresh = () => qc.invalidateQueries({ queryKey: reportKeys.all });

  async function run(action: () => Promise<unknown>, done: string) {
    setMessage(null);
    try {
      await action();
      setMessage({ ok: true, text: done });
    } catch (err) {
      setMessage({ ok: false, text: reportError(err) });
    }
    await refresh();
  }

  const blank = (s: ReportsState): ReportConfig => ({
    id: "",
    name: "Business Performance Summary",
    enabled: true,
    frequency: "DAILY",
    send_hour: 7,
    weekday: 1,
    store_ids: [],
    product_ids: [],
    items: s.catalog.filter((x) => !x.products_only).flatMap((x) => x.items.map((i) => i.key)),
    recipients: [],
    loss_streak_days: 3,
  });

  function startNew(s: ReportsState) {
    setMessage(null);
    setEditing(blank(s));
  }

  return (
    // relative: hidden labels and inputs stay in this page instead of stretching the app window.
    <div className="relative space-y-6">
      <SettingsNav />
      <EnterprisePageHeader
        category="SETTINGS · LAPORAN EMAIL"
        title="Business Performance Summary"
        description="Ringkasan kinerja bisnis yang dikirim otomatis lewat email. Buat satu atau beberapa laporan dengan jadwal, toko, isi, dan penerima yang berbeda."
        actions={
          state &&
          !editing && (
            <button type="button" className={primary} onClick={() => startNew(state)}>
              <Plus className="h-4 w-4" /> Buat Laporan
            </button>
          )
        }
      />

      {state && !state.email_ready && (
        <Notice>Server belum bisa mengirim email karena SMTP_USERNAME dan SMTP_PASSWORD belum diisi. Laporan tetap bisa disusun dan dipratinjau.</Notice>
      )}
      {state?.email_ready && !state.scheduler_running && (
        <Notice>Penjadwal tidak sedang berjalan di server ini, jadi laporan belum terkirim otomatis. Email tes tetap bisa dikirim. Di server produksi, pengiriman dijalankan oleh provio-worker.</Notice>
      )}
      {message && (
        <p role="status" className={cn("rounded-xl border px-4 py-2.5 text-[13px] font-medium", message.ok ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]" : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C]")}>
          {message.text}
        </p>
      )}

      {planLocked ? (
        <div className={cn(card, "px-6 py-12 text-center")}>
          <Mail className="mx-auto h-8 w-8 text-[#007AFF]" />
          <h2 className="mt-3 text-[15px] font-bold text-[#0F172A]">
            {t("Tersedia di paket Enterprise", "Available on the Enterprise plan")}
          </h2>
          <p className="mx-auto mt-1 max-w-md text-[13px] text-[#64748B]">
            {t(
              "Email Business Performance Summary (harian, mingguan, bulanan) hanya ada di paket Enterprise. Upgrade paket untuk membuat dan menjadwalkan laporan.",
              "Business Performance Summary e-mails (daily, weekly, monthly) are part of the Enterprise plan. Upgrade to create and schedule reports.",
            )}
          </p>
          <Link href="/billing" className={cn(primary, "mt-4")}>
            {t("Lihat paket", "View plans")}
          </Link>
        </div>
      ) : query.isError ? (
        <div className={cn(card, "p-5 text-[13px] text-[#B91C1C]")}>
          {reportError(query.error)}{" "}
          <button type="button" className="font-semibold underline" onClick={() => void query.refetch()}>
            Coba lagi
          </button>
        </div>
      ) : !state ? (
        <div className={cn(card, "h-48 animate-pulse bg-[#F1F5F9]")} aria-label="Memuat laporan" />
      ) : editing ? (
        <Editor
          key={editing.id || "new"}
          initial={editing}
          catalog={state.catalog}
          periods={state.periods_today}
          canSend={state.email_ready}
          onTest={setTesting}
          onCancel={() => setEditing(null)}
          onSaved={(name) => {
            setEditing(null);
            setMessage({ ok: true, text: `Laporan "${name}" disimpan.` });
            void refresh();
          }}
        />
      ) : state.reports.length === 0 ? (
        <div className={cn(card, "px-6 py-12 text-center")}>
          <Mail className="mx-auto h-8 w-8 text-[#007AFF]" />
          <h2 className="mt-3 text-[15px] font-bold text-[#0F172A]">Belum ada laporan</h2>
          <p className="mx-auto mt-1 max-w-md text-[13px] text-[#64748B]">Buat laporan pertama, pratinjau isinya, lalu kirim tes ke email Anda sebelum dijadwalkan.</p>
          <button type="button" className={cn(primary, "mt-4")} onClick={() => startNew(state)}>
            <Plus className="h-4 w-4" /> Buat Laporan
          </button>
        </div>
      ) : (
        <ul className="space-y-3">
          {state.reports.map((r) => (
            <ReportCard
              key={r.id}
              report={r}
              catalog={state.catalog}
              canSend={state.email_ready}
              onToggle={(enabled) => run(() => saveReport({ ...r, enabled }), enabled ? `"${r.name}" diaktifkan.` : `"${r.name}" dinonaktifkan.`)}
              onEdit={() => {
                setMessage(null);
                setEditing(r);
              }}
              onTest={() => setTesting(r)}
              onDelete={() => setRemoving(r)}
            />
          ))}
        </ul>
      )}

      {testing && (
        <TestDialog
          report={testing}
          onClose={() => {
            setTesting(null);
            void refresh();
          }}
        />
      )}
      <ConfirmDialog
        open={Boolean(removing)}
        tone="danger"
        title={`Hapus "${removing?.name ?? ""}"?`}
        description="Laporan ini tidak akan dikirim lagi dan riwayat pengirimannya ikut terhapus."
        confirmLabel="Hapus"
        onClose={() => setRemoving(null)}
        onConfirm={() => {
          const r = removing!;
          setRemoving(null);
          void run(() => deleteReport(r.id), `Laporan "${r.name}" dihapus.`);
        }}
      />
    </div>
  );
}

function Notice({ children }: { children: ReactNode }) {
  return (
    <p className="flex items-start gap-2 rounded-xl border border-[#FDE68A] bg-[#FFFBEB] px-4 py-2.5 text-[13px] text-[#92400E]">
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
      <span>{children}</span>
    </p>
  );
}

function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={cn("relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition", checked ? "bg-[#34C759]" : "bg-[#CBD5E1]")}
    >
      <span className={cn("inline-block h-5 w-5 rounded-full bg-white shadow transition", checked ? "translate-x-[22px]" : "translate-x-0.5")} />
    </button>
  );
}

// ---------------------------------------------------------------------------
// Saved reports
// ---------------------------------------------------------------------------

function deliveryText(d: ReportDelivery): { text: string; tone: string } {
  const kind = d.kind === "TEST" ? "Tes" : "Terkirim otomatis";
  if (d.status === "SENT") return { text: `${kind}: ${at(d.at)}, ${d.sent_to.length} penerima`, tone: "text-[#15803D]" };
  if (d.status === "SENDING") return { text: `Sedang dikirim sejak ${at(d.at)}`, tone: "text-[#334155]" };
  const who = d.failed_to.length > 0 ? ` ke ${d.failed_to.join(", ")}` : "";
  return { text: `${d.kind === "TEST" ? "Tes gagal" : "Gagal terkirim"}${who}: ${d.error || "sebab tidak diketahui"} (${at(d.at)})`, tone: "text-[#B91C1C]" };
}

function ReportCard({ report: r, catalog, canSend, onToggle, onEdit, onTest, onDelete }: {
  report: SavedReport;
  catalog: ReportSection[];
  canSend: boolean;
  onToggle: (enabled: boolean) => void;
  onEdit: () => void;
  onTest: () => void;
  onDelete: () => void;
}) {
  const { stores } = useSellerStores();
  const sections = catalog.filter((s) => s.items.some((i) => r.items.includes(i.key)));
  const storeNames = r.store_ids.map((id) => stores.find((s) => s.id === id)?.storeName ?? "Toko terhapus");
  const productNames = r.product_ids.map((id) => r.product_names[id]).filter(Boolean);
  const last = r.last_delivery && deliveryText(r.last_delivery);
  return (
    <li className={cn(card, "p-5")}>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          <h2 className="text-[15px] font-bold text-[#0B132B]">{r.name}</h2>
          <dl className="mt-2 space-y-1 text-[12.5px] text-[#475569]">
            <div className="flex items-start gap-2">
              <CalendarClock className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
              <dt className="sr-only">Jadwal</dt>
              <dd>
                {scheduleText(r)}
                {r.next_send_at ? `. Berikutnya ${at(r.next_send_at)}` : ". Dinonaktifkan"}
              </dd>
            </div>
            <div className="flex items-start gap-2">
              <Database className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
              <dt className="sr-only">Isi data</dt>
              <dd>Data {frequencyOf(r.frequency).data}</dd>
            </div>
            <div className="flex items-start gap-2">
              <Store className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
              <dt className="sr-only">Toko</dt>
              <dd>{storeNames.length > 0 ? storeNames.join(", ") : "Semua toko"}</dd>
            </div>
            {r.product_ids.length > 0 && (
              <div className="flex items-start gap-2">
                <Package className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
                <dt className="sr-only">Produk</dt>
                <dd>
                  {formatNumber(r.product_ids.length)} produk: {productNames.slice(0, 2).join(", ") || "sudah dihapus"}
                  {productNames.length > 2 && `, dan ${formatNumber(productNames.length - 2)} lainnya`}
                </dd>
              </div>
            )}
            <div className="flex items-start gap-2">
              <Mail className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
              <dt className="sr-only">Penerima</dt>
              <dd className="break-all">{r.recipients.join(", ")}</dd>
            </div>
          </dl>
          <p className="mt-2 text-[12px] text-[#64748B]">Isi: {sections.map((s) => s.label).join(", ")}</p>
          {last && <p className={cn("mt-1.5 text-[12px] font-medium", last.tone)}>{last.text}</p>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Toggle checked={r.enabled} onChange={onToggle} label={`Kirim otomatis ${r.name}`} />
          <button type="button" className={secondary} onClick={onTest} disabled={!canSend}>
            <Send className="h-4 w-4" /> Kirim Tes
          </button>
          <button type="button" className={secondary} onClick={onEdit}>
            <Pencil className="h-4 w-4" /> Edit
          </button>
          <button type="button" aria-label={`Hapus ${r.name}`} title="Hapus" className={cn(secondary, "w-10 px-0 text-[#B91C1C] hover:bg-[#FEF2F2]")} onClick={onDelete}>
            <Trash2 className="h-4 w-4" />
          </button>
        </div>
      </div>
    </li>
  );
}

// ---------------------------------------------------------------------------
// Editor
// ---------------------------------------------------------------------------

function Step({ title, text, children }: { title: string; text: string; children: ReactNode }) {
  return (
    <section className="grid gap-3 border-t border-[#EEF2F7] px-5 py-5 first:border-t-0 lg:grid-cols-[230px_minmax(0,1fr)] lg:gap-6">
      <div>
        <h3 className="text-[14px] font-bold text-[#0B132B]">{title}</h3>
        <p className="mt-1 text-[12.5px] leading-relaxed text-[#64748B]">{text}</p>
      </div>
      <div className="min-w-0">{children}</div>
    </section>
  );
}

function Editor({ initial, catalog, periods, canSend, onTest, onCancel, onSaved }: {
  initial: ReportConfig | SavedReport;
  catalog: ReportSection[];
  periods: ReportsState["periods_today"];
  canSend: boolean;
  onTest: (c: ReportConfig) => void;
  onCancel: () => void;
  onSaved: (name: string) => void;
}) {
  const { visibleStores } = useSellerStores();
  const [c, setC] = useState(initial);
  const [pendingEmail, setPendingEmail] = useState("");
  const [allStores, setAllStores] = useState(initial.store_ids.length === 0);
  const [allProducts, setAllProducts] = useState(initial.product_ids.length === 0);
  const [busy, setBusy] = useState<"save" | "preview" | null>(null);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState<{ subject: string; html: string } | null>(null);
  const set = (patch: Partial<ReportConfig>) => {
    setError("");
    setC((prev) => ({ ...prev, ...patch }));
  };
  const chooseAllStores = (all: boolean) => {
    setError("");
    setAllStores(all);
  };
  const chooseAllProducts = (all: boolean) => {
    setError("");
    setAllProducts(all);
    // Offered for chosen products only, and switched on with them.
    const extra = catalog.filter((s) => s.products_only).flatMap((s) => s.items.map((i) => i.key));
    if (!all && allProducts && !extra.some((k) => c.items.includes(k))) setC((prev) => ({ ...prev, items: [...prev.items, ...extra] }));
  };
  const sections = catalog.filter((s) => !s.products_only || !allProducts);
  const offered = new Set(sections.flatMap((s) => s.items.map((i) => i.key)));
  const chosen = new Set(c.items);

  /** The report as entered, including an address still in the input. */
  function current(): ReportConfig | string {
    const extra = pendingEmail.trim().toLowerCase();
    if (extra && !EMAIL.test(extra)) return `Alamat email "${pendingEmail.trim()}" tidak valid.`;
    if (!allStores && c.store_ids.length === 0) return "Pilih minimal satu toko, atau pilih Semua toko.";
    if (!allProducts && c.product_ids.length === 0) return "Pilih minimal satu produk, atau pilih Semua produk.";
    const items = c.items.filter((k) => offered.has(k));
    if (items.length === 0) return "Pilih minimal satu isi laporan.";
    return { ...c, items, store_ids: allStores ? [] : c.store_ids, product_ids: allProducts ? [] : c.product_ids, recipients: extra && !c.recipients.includes(extra) ? [...c.recipients, extra] : c.recipients };
  }

  async function act(kind: "save" | "preview") {
    const report = current();
    if (typeof report === "string") return setError(report);
    if (kind === "save" && !report.name.trim()) return setError("Isi nama laporan.");
    if (kind === "save" && report.recipients.length === 0) return setError("Tambahkan minimal satu email penerima.");
    setBusy(kind);
    setError("");
    try {
      if (kind === "preview") setPreview(await previewReport(report));
      else {
        await saveReport(report);
        onSaved(report.name.trim());
      }
    } catch (err) {
      setError(reportError(err));
    } finally {
      setBusy(null);
    }
  }

  function toggleItems(keys: string[], on: boolean) {
    const next = new Set(c.items);
    keys.forEach((k) => (on ? next.add(k) : next.delete(k)));
    set({ items: [...next] });
  }

  return (
    <div className={card}>
      <Step title="Nama dan jadwal" text="Seberapa sering dan jam berapa laporan dikirim.">
        <div className="space-y-4">
          <label className="block text-[12.5px] font-semibold text-[#334155]">
            Nama laporan
            <input value={c.name} maxLength={100} onChange={(e) => set({ name: e.target.value })} className={cn(input, "mt-1 block w-full max-w-lg font-normal")} />
          </label>
          <div className="flex flex-wrap items-end gap-3">
            <div role="group" aria-label="Frekuensi" className="inline-flex h-10 rounded-xl border border-[#CBD5E1] bg-[#F8FAFC] p-1">
              {FREQUENCIES.map((f) => (
                <button
                  key={f.value}
                  type="button"
                  aria-pressed={c.frequency === f.value}
                  onClick={() => set({ frequency: f.value })}
                  className={cn("rounded-lg px-3.5 text-[12.5px] font-bold transition", c.frequency === f.value ? "bg-[#007AFF] text-white" : "text-[#475569] hover:bg-white")}
                >
                  {f.label}
                </button>
              ))}
            </div>
            {c.frequency === "WEEKLY" && (
              <label className="text-[12.5px] font-semibold text-[#334155]">
                Hari
                <select aria-label="Hari" value={c.weekday} onChange={(e) => set({ weekday: Number(e.target.value) })} className={cn(input, "ml-2 font-normal")}>
                  {DAYS.map((d, i) => (
                    <option key={d} value={i + 1}>
                      {d}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label className="text-[12.5px] font-semibold text-[#334155]">
              Jam kirim
              <select aria-label="Jam kirim" value={c.send_hour} onChange={(e) => set({ send_hour: Number(e.target.value) })} className={cn(input, "ml-2 font-normal")}>
                {Array.from({ length: 24 }, (_, h) => (
                  <option key={h} value={h}>
                    {hour(h)}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <div className="max-w-xl space-y-1 rounded-xl bg-[#F8FAFC] px-3.5 py-3 text-[12.5px] leading-relaxed text-[#475569]">
            <p className="font-semibold text-[#0F172A]">{frequencyOf(c.frequency).rule}</p>
            <p>
              Pratinjau dan email tes yang dibuat hari ini berisi data <strong className="text-[#0F172A]">{periods[c.frequency]}</strong>.
            </p>
            <p>Stok, Outstanding PO, dan alert selalu memakai posisi saat laporan dibuat.</p>
          </div>
          <label className="flex items-center gap-2.5 text-[13px] text-[#334155]">
            <Toggle checked={c.enabled} onChange={(enabled) => set({ enabled })} label="Kirim otomatis sesuai jadwal" />
            Kirim otomatis sesuai jadwal
          </label>
        </div>
      </Step>

      <Step title="Toko" text="Angka laporan hanya dihitung dari toko yang dipilih. Stok dipakai bersama, jadi dihitung untuk SKU yang dijual toko itu.">
        <div className="flex flex-wrap gap-2">
          <Choice type="radio" checked={allStores} onChange={() => chooseAllStores(true)} label="Semua toko" />
          <Choice type="radio" checked={!allStores} onChange={() => chooseAllStores(false)} label="Toko tertentu" />
        </div>
        {!allStores && (
          <div className="mt-3 flex flex-wrap gap-2">
            {visibleStores.map((s) => (
              <Choice
                key={s.id}
                type="checkbox"
                checked={c.store_ids.includes(s.id)}
                onChange={(on) => set({ store_ids: on ? [...c.store_ids, s.id] : c.store_ids.filter((x) => x !== s.id) })}
                label={s.storeName}
              />
            ))}
            {visibleStores.length === 0 && <p className="text-[12.5px] text-[#64748B]">Belum ada toko yang terdaftar.</p>}
          </div>
        )}
      </Step>

      <Step title="Produk" text="Batasi laporan ke produk tertentu di toko yang dipilih. Penjualan, HPP, iklan, stok, dan PO hanya dihitung untuk produk itu.">
        <div className="flex flex-wrap gap-2">
          <Choice type="radio" checked={allProducts} onChange={() => chooseAllProducts(true)} label="Semua produk" />
          <Choice type="radio" checked={!allProducts} onChange={() => chooseAllProducts(false)} label="Produk tertentu" />
        </div>
        {!allProducts &&
          (!allStores && c.store_ids.length === 0 ? (
            <p className="mt-3 text-[12.5px] text-[#64748B]">Pilih toko dulu untuk melihat produknya.</p>
          ) : (
            <ReportProducts
              storeIds={allStores ? [] : c.store_ids}
              savedNames={"product_names" in initial ? initial.product_names : {}}
              value={c.product_ids}
              onChange={(product_ids) => set({ product_ids })}
            />
          ))}
      </Step>

      <Step title="Fitur dan isi laporan" text="Matikan satu fitur sekaligus, atau pilih angka mana saja yang ikut dikirim.">
        <div className="mb-3 flex gap-3 text-[12.5px] font-semibold text-[#007AFF]">
          <button type="button" onClick={() => set({ items: [...offered] })} className="hover:underline">
            Pilih semua
          </button>
          <button type="button" onClick={() => set({ items: [] })} className="hover:underline">
            Kosongkan
          </button>
        </div>
        <div className="grid gap-3 xl:grid-cols-2">
          {sections.map((s) => {
            const keys = s.items.map((i) => i.key);
            const count = keys.filter((k) => chosen.has(k)).length;
            return (
              <fieldset key={s.key} className={cn("min-w-0 rounded-xl border p-3.5", count > 0 ? "border-[#BFDBFE] bg-[#F8FBFF]" : "border-[#E2E8F0]")}>
                <legend className="sr-only">{s.label}</legend>
                <label className="flex cursor-pointer items-center gap-2 text-[13.5px] font-bold text-[#0F172A]">
                  <MixedCheckbox checked={count === keys.length} mixed={count > 0 && count < keys.length} onChange={(on) => toggleItems(keys, on)} />
                  <span className="flex-1">{s.label}</span>
                  <span className="text-[11.5px] font-medium text-[#64748B]">
                    {count} dari {keys.length}
                  </span>
                </label>
                <div className="mt-2.5 grid gap-x-3 gap-y-1.5 sm:grid-cols-2">
                  {s.items.map((i) => (
                    <div key={i.key} className={cn("min-w-0", i.key === LOSS_STREAK_ITEM && "sm:col-span-2")}>
                      <label className="flex cursor-pointer items-start gap-2 text-[12.5px] text-[#334155]">
                        <input type="checkbox" checked={chosen.has(i.key)} onChange={(e) => toggleItems([i.key], e.target.checked)} className="mt-0.5 h-3.5 w-3.5 accent-[#007AFF]" />
                        {i.label}
                      </label>
                      {i.key === LOSS_STREAK_ITEM && chosen.has(i.key) && (
                        <label className="ml-[22px] mt-1 flex flex-wrap items-center gap-1.5 text-[12px] text-[#64748B]">
                          Alert jika rugi
                          <select
                            aria-label="Jumlah hari rugi berturut-turut"
                            value={c.loss_streak_days || 3}
                            onChange={(e) => set({ loss_streak_days: Number(e.target.value) })}
                            className="rounded-md border border-[#DCE3EE] bg-white px-1.5 py-0.5 text-[12px] text-[#0F172A]"
                          >
                            {Array.from({ length: 13 }, (_, k) => k + 2).map((n) => (
                              <option key={n} value={n}>
                                {n}
                              </option>
                            ))}
                          </select>
                          hari berturut-turut
                        </label>
                      )}
                    </div>
                  ))}
                </div>
              </fieldset>
            );
          })}
        </div>
      </Step>

      <Step title="Penerima email" text="Laporan berisi data keuangan. Setiap penerima mendapat email terpisah dan tidak melihat alamat penerima lain.">
        <Recipients value={c.recipients} onChange={(recipients) => set({ recipients })} text={pendingEmail} setText={setPendingEmail} />
      </Step>

      <div className="bottom-0 rounded-b-2xl sm:sticky border-t border-[#E6ECF5] bg-white px-5 py-3.5">
        {error && (
          <p role="alert" className="mb-2.5 text-[12.5px] font-medium text-[#B91C1C]">
            {error}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" className={primary} disabled={busy !== null} onClick={() => void act("save")}>
            {busy === "save" && <Loader2 className="h-4 w-4 animate-spin" />} Simpan Laporan
          </button>
          <button type="button" className={secondary} disabled={busy !== null} onClick={() => void act("preview")}>
            {busy === "preview" ? <Loader2 className="h-4 w-4 animate-spin" /> : <Eye className="h-4 w-4" />} Pratinjau
          </button>
          <button
            type="button"
            className={secondary}
            disabled={busy !== null || !canSend}
            title={canSend ? undefined : "Email belum dikonfigurasi di server"}
            onClick={() => {
              const report = current();
              setError(typeof report === "string" ? report : "");
              if (typeof report !== "string") onTest(report);
            }}
          >
            <Send className="h-4 w-4" /> Kirim Tes
          </button>
          <button type="button" className={cn(secondary, "ml-auto border-transparent")} disabled={busy !== null} onClick={onCancel}>
            Batal
          </button>
        </div>
      </div>

      {preview && (
        <Modal title="Pratinjau email" onClose={() => setPreview(null)} wide>
          <p className="border-b border-[#E6ECF5] px-5 py-2.5 text-[12.5px] text-[#475569]">
            Subjek: <strong className="text-[#0F172A]">{preview.subject}</strong>
          </p>
          {/* No scripts, forms or navigation: it is an e-mail to look at. */}
          <iframe title="Isi email" sandbox="" srcDoc={preview.html} className="h-[70vh] w-full border-0 bg-[#EEF2F8]" />
        </Modal>
      )}
    </div>
  );
}

function Choice({ type, checked, onChange, label }: { type: "radio" | "checkbox"; checked: boolean; onChange: (on: boolean) => void; label: string }) {
  return (
    <label className={cn("flex h-10 cursor-pointer items-center gap-2 rounded-xl border px-3.5 text-[13px] font-semibold", checked ? "border-[#007AFF] bg-[#EFF6FF] text-[#004A99]" : "border-[#CBD5E1] text-[#334155] hover:bg-[#F8FAFC]")}>
      <input type={type} checked={checked} onChange={(e) => onChange(e.target.checked)} className="h-3.5 w-3.5 accent-[#007AFF]" />
      {label}
    </label>
  );
}

function MixedCheckbox({ checked, mixed, onChange }: { checked: boolean; mixed: boolean; onChange: (on: boolean) => void }) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current) ref.current.indeterminate = mixed;
  }, [mixed]);
  return <input ref={ref} type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="h-4 w-4 accent-[#007AFF]" />;
}

function Recipients({ value, onChange, text, setText }: { value: string[]; onChange: (v: string[]) => void; text: string; setText: (v: string) => void }) {
  const { userStoreAccessList } = useSellerStores();
  const [error, setError] = useState("");
  const members = [...new Set(userStoreAccessList.map((u) => u.email.toLowerCase()).filter((e) => EMAIL.test(e)))];
  const suggestions = members.filter((e) => !value.includes(e));

  function add(raw: string) {
    const parts = raw.toLowerCase().split(/[\s,;]+/).filter(Boolean);
    const bad = parts.filter((p) => !EMAIL.test(p));
    onChange([...new Set([...value, ...parts.filter((p) => EMAIL.test(p))])]);
    setText(bad.join(" "));
    setError(bad.length > 0 ? `Alamat email "${bad.join(", ")}" tidak valid.` : "");
  }

  return (
    <div>
      {value.length > 0 && (
        <ul className="mb-2.5 flex flex-wrap gap-2">
          {value.map((e) => (
            <li key={e} className="inline-flex min-h-8 items-center gap-1.5 rounded-lg border border-[#DCE3EE] bg-[#F8FAFC] py-1 pr-1 pl-2.5 text-[12.5px] text-[#0F172A]">
              <span className="break-all">{e}</span>
              {!members.includes(e) && <span className="rounded bg-[#FEF3C7] px-1.5 py-0.5 text-[10.5px] font-bold text-[#92400E]">bukan member</span>}
              <button type="button" aria-label={`Hapus ${e}`} onClick={() => onChange(value.filter((x) => x !== e))} className="rounded p-1 text-[#64748B] hover:bg-[#E2E8F0]">
                <X className="h-3.5 w-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex max-w-lg gap-2">
        <input
          type="email"
          multiple
          value={text}
          aria-label="Tambah email penerima"
          placeholder="nama@perusahaan.com"
          onChange={(e) => {
            setText(e.target.value);
            setError("");
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === ",") {
              e.preventDefault();
              add(text);
            }
          }}
          className={cn(input, "min-w-0 flex-1")}
        />
        <button type="button" className={secondary} disabled={!text.trim()} onClick={() => add(text)}>
          Tambah
        </button>
      </div>
      {error && <p className="mt-1.5 text-[12px] text-[#B91C1C]">{error}</p>}
      {suggestions.length > 0 && (
        <p className="mt-2.5 flex flex-wrap items-center gap-1.5 text-[12px] text-[#64748B]">
          Member:
          {suggestions.map((e) => (
            <button key={e} type="button" onClick={() => onChange([...value, e])} className="rounded-lg border border-dashed border-[#94A3B8] px-2 py-0.5 text-[12px] font-medium text-[#334155] hover:border-[#007AFF] hover:text-[#007AFF]">
              + {e}
            </button>
          ))}
        </p>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Dialogs
// ---------------------------------------------------------------------------

function Modal({ title, onClose, wide, children }: { title: string; onClose: () => void; wide?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useLayoutEffect(() => {
    if (!ref.current?.open) ref.current?.showModal();
  }, []);
  return (
    <dialog
      ref={ref}
      onClose={onClose}
      aria-labelledby={id}
      className={cn("fixed inset-0 m-auto h-fit max-h-[92dvh] w-[calc(100vw-1.5rem)] overflow-auto rounded-2xl border border-[#DCE3EE] bg-white p-0 text-[#0F172A] shadow-xl backdrop:bg-black/30", wide ? "max-w-[740px]" : "max-w-[460px]")}
    >
      <div className="flex items-center justify-between border-b border-[#E6ECF5] px-5 py-3.5">
        <h2 id={id} className="text-[15px] font-bold">
          {title}
        </h2>
        <button type="button" aria-label="Tutup" onClick={() => ref.current?.close()} className="rounded-lg p-1.5 text-[#64748B] hover:bg-[#F1F5F9]">
          <X className="h-4 w-4" />
        </button>
      </div>
      {children}
    </dialog>
  );
}

function TestDialog({ report, onClose }: { report: ReportConfig; onClose: () => void }) {
  const me = useSession();
  const [to, setTo] = useState<"SELF" | "RECIPIENTS">("SELF");
  const [sending, setSending] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null);

  async function send() {
    setSending(true);
    setResult(null);
    try {
      const r = await testReport(report, to);
      const sent = r.sent_to.length > 0 ? `Terkirim ke ${r.sent_to.join(", ")}.` : "";
      const failed = r.failed_to.length > 0 ? `Gagal ke ${r.failed_to.join(", ")}: ${r.error}.` : "";
      setResult({ ok: !failed, text: [sent, failed, sent && "Periksa juga folder spam."].filter(Boolean).join(" ") });
    } catch (err) {
      setResult({ ok: false, text: reportError(err) });
    } finally {
      setSending(false);
    }
  }

  return (
    <Modal title="Kirim email tes" onClose={onClose}>
      <div className="space-y-3 p-5">
        <p className="text-[12.5px] leading-relaxed text-[#475569]">
          Laporan &quot;{report.name}&quot; dikirim sekarang dengan data asli dan tanda [TES] di subjek. Jadwal otomatis tidak berubah.
        </p>
        <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-[#DCE3EE] p-3 text-[13px]">
          <input type="radio" name="test-to" checked={to === "SELF"} onChange={() => setTo("SELF")} className="mt-0.5 accent-[#007AFF]" />
          <span>
            <strong className="block">Hanya ke saya</strong>
            <span className="break-all text-[#64748B]">{me.email}</span>
          </span>
        </label>
        <label className={cn("flex items-start gap-2.5 rounded-xl border border-[#DCE3EE] p-3 text-[13px]", report.recipients.length === 0 ? "opacity-50" : "cursor-pointer")}>
          <input type="radio" name="test-to" disabled={report.recipients.length === 0} checked={to === "RECIPIENTS"} onChange={() => setTo("RECIPIENTS")} className="mt-0.5 accent-[#007AFF]" />
          <span>
            <strong className="block">Ke semua penerima ({report.recipients.length})</strong>
            <span className="break-all text-[#64748B]">{report.recipients.join(", ") || "Belum ada penerima"}</span>
          </span>
        </label>
        {result && (
          <p role="status" className={cn("rounded-xl px-3 py-2.5 text-[12.5px] font-medium", result.ok ? "bg-[#F0FDF4] text-[#166534]" : "bg-[#FEF2F2] text-[#B91C1C]")}>
            {result.text}
          </p>
        )}
        <button type="button" className={cn(primary, "w-full")} disabled={sending} onClick={() => void send()}>
          {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
          {sending ? "Mengirim…" : result ? "Kirim lagi" : "Kirim Tes"}
        </button>
      </div>
    </Modal>
  );
}
