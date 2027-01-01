"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { FlaskConical, Pencil, Plus, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Field, Input, Select } from "@/components/ui/form";
import { EnterpriseDataTable, EnterpriseKpiCard, EnterprisePageHeader, type TableColumn } from "@/components/enterprise/enterprise-ui";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { bo } from "../api";
import { Modal, useToast } from "../ui";

type Word = {
  id: string;
  word: string;
  language_code: "id" | "en";
  category: string;
  match_type: "word" | "phrase";
  action: "mask" | "block";
  severity: number;
  status: "ACTIVE" | "INACTIVE";
  created_at: string;
};
type Category = { code: string; label: string; label_en: string; sort_order: number; status: string };
type Setting = { key: string; value: number; description: string; updated_at: string };
type Overview = { words: Word[]; categories: Category[]; settings: Setting[]; setting_limits: Record<string, [number, number]> };

type Draft = { id: string; word: string; language_code: string; category: string; action: string; severity: number; status: string };
const emptyDraft: Draft = { id: "", word: "", language_code: "id", category: "profanity", action: "mask", severity: 1, status: "ACTIVE" };

/** Backoffice > Moderasi Chat: the banned-word dictionary and anti-spam limits used by Live Chat. */
export function ModerationView() {
  const { t, locale } = useLocale();
  const qc = useQueryClient();
  const toast = useToast();
  const data = useQuery({ queryKey: ["backoffice", "moderation"], queryFn: () => bo<Overview>("/moderation") });
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);
  const [settingDraft, setSettingDraft] = useState<Record<string, string>>({});
  const [testText, setTestText] = useState("");
  const [testResult, setTestResult] = useState<{ allowed: boolean; result?: string; masked?: boolean; reason?: string; category?: string } | null>(null);

  const words = useMemo(() => data.data?.words ?? [], [data.data]);
  const cats = data.data?.categories ?? [];
  const catLabel = (code: string) => {
    const c = cats.find((x) => x.code === code);
    return c ? (locale === "en" ? c.label_en : c.label) : code;
  };
  const kpi = {
    total: words.length,
    active: words.filter((w) => w.status === "ACTIVE").length,
    block: words.filter((w) => w.action === "block" && w.status === "ACTIVE").length,
    mask: words.filter((w) => w.action === "mask" && w.status === "ACTIVE").length,
  };

  const settingText: Record<string, string> = {
    rate_limit_messages: t("Maks. pesan per jendela waktu", "Max messages per window"),
    rate_limit_window_seconds: t("Jendela batas pesan (detik)", "Rate-limit window (seconds)"),
    duplicate_limit: t("Maks. pesan sama berulang", "Max repeated identical messages"),
    duplicate_window_seconds: t("Jendela pesan berulang (detik)", "Duplicate window (seconds)"),
    max_links_per_message: t("Maks. link per pesan", "Max links per message"),
    new_conversations_per_hour: t("Maks. percakapan baru per jam", "Max new conversations per hour"),
  };

  async function refresh() {
    await qc.invalidateQueries({ queryKey: ["backoffice", "moderation"] });
  }

  async function saveWord() {
    if (!draft) return;
    setSaving(true);
    try {
      const body = { word: draft.word, language_code: draft.language_code, category: draft.category, action: draft.action, severity: Number(draft.severity), status: draft.status };
      await bo(draft.id ? `/moderation/words/${draft.id}` : "/moderation/words", { method: draft.id ? "PUT" : "POST", body });
      toast.success(draft.id ? t("Kata diperbarui.", "Word updated.") : t("Kata ditambahkan.", "Word added."));
      setDraft(null);
      await refresh();
    } catch (err) {
      toast.error(err);
    } finally {
      setSaving(false);
    }
  }

  async function removeWord(w: Word) {
    if (!window.confirm(t("Hapus \"{w}\" dari daftar?", "Remove \"{w}\" from the list?", { w: w.word }))) return;
    try {
      await bo(`/moderation/words/${w.id}`, { method: "DELETE" });
      toast.success(t("Kata dihapus.", "Word removed."));
      await refresh();
    } catch (err) {
      toast.error(err);
    }
  }

  async function saveSetting(key: string) {
    const raw = settingDraft[key];
    if (raw === undefined) return;
    try {
      await bo(`/moderation/settings/${key}`, { method: "PUT", body: { value: Number(raw) } });
      toast.success(t("Pengaturan disimpan.", "Setting saved."));
      setSettingDraft((d) => {
        const next = { ...d };
        delete next[key];
        return next;
      });
      await refresh();
    } catch (err) {
      toast.error(err);
    }
  }

  async function runTest() {
    if (!testText.trim()) return;
    try {
      setTestResult(await bo("/moderation/test", { method: "POST", body: { content: testText } }));
    } catch (err) {
      toast.error(err);
    }
  }

  const columns: TableColumn<Word>[] = [
    {
      key: "word",
      header: t("Kata / frasa", "Word / phrase"),
      sortValue: (w) => w.word,
      csvValue: (w) => w.word,
      render: (w) => (
        <div>
          <p className="font-mono text-[12.5px] font-semibold text-navy-900">{w.word}</p>
          <p className="text-[11px] text-navy-500">{w.match_type === "phrase" ? t("Frasa", "Phrase") : t("Kata", "Word")}</p>
        </div>
      ),
    },
    { key: "lang", header: t("Bahasa", "Language"), sortValue: (w) => w.language_code, csvValue: (w) => w.language_code, render: (w) => <span className="rounded bg-surface px-1.5 py-0.5 text-[11px] font-bold uppercase">{w.language_code}</span> },
    { key: "category", header: t("Kategori", "Category"), sortValue: (w) => w.category, csvValue: (w) => w.category, render: (w) => <span className="text-[12px]">{catLabel(w.category)}</span> },
    {
      key: "action",
      header: t("Tindakan", "Action"),
      sortValue: (w) => w.action,
      csvValue: (w) => w.action,
      render: (w) => (
        <span className={cn("rounded-full px-2 py-0.5 text-[11px] font-bold", w.action === "block" ? "bg-red-50 text-red-700" : "bg-amber-50 text-amber-700")}>
          {w.action === "block" ? t("Tolak pesan", "Block message") : t("Sensor kata", "Mask word")}
        </span>
      ),
    },
    { key: "severity", header: t("Tingkat", "Severity"), align: "right", sortValue: (w) => w.severity, render: (w) => <span className="tabular-nums">{w.severity}</span> },
    {
      key: "status",
      header: "Status",
      sortValue: (w) => w.status,
      csvValue: (w) => w.status,
      render: (w) => <span className={cn("text-[11.5px] font-semibold", w.status === "ACTIVE" ? "text-emerald-700" : "text-navy-400")}>{w.status === "ACTIVE" ? t("Aktif", "Active") : t("Nonaktif", "Inactive")}</span>,
    },
    {
      key: "actions",
      header: "",
      align: "right",
      render: (w) => (
        <div className="inline-flex gap-1">
          <button
            type="button"
            aria-label={t("Ubah", "Edit")}
            onClick={(e) => {
              e.stopPropagation();
              setDraft({ id: w.id, word: w.word, language_code: w.language_code, category: w.category, action: w.action, severity: w.severity, status: w.status });
            }}
            className="rounded-lg p-1.5 text-navy-500 hover:bg-surface hover:text-navy-900"
          >
            <Pencil className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            aria-label={t("Hapus", "Delete")}
            onClick={(e) => {
              e.stopPropagation();
              void removeWord(w);
            }}
            className="rounded-lg p-1.5 text-navy-500 hover:bg-red-50 hover:text-red-700"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-4">
      <EnterprisePageHeader
        category={t("Layanan", "Service")}
        title={t("Moderasi chat", "Chat moderation")}
        description={t(
          "Daftar kata terlarang dan batas anti-spam untuk Live Chat. Kata bertindakan \"sensor\" diganti bintang, \"tolak\" membuat pesan tidak terkirim. Perubahan langsung berlaku.",
          "Banned words and anti-spam limits for Live Chat. \"Mask\" words are replaced by asterisks, \"block\" stops the message. Changes apply immediately.",
        )}
        actions={
          <Button onClick={() => setDraft({ ...emptyDraft })}>
            <Plus className="h-4 w-4" /> {t("Tambah kata", "Add word")}
          </Button>
        }
      />

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <EnterpriseKpiCard label={t("Total kata", "Total words")} value={formatNumber(kpi.total)} />
        <EnterpriseKpiCard label={t("Aktif", "Active")} value={formatNumber(kpi.active)} tone="emerald" />
        <EnterpriseKpiCard label={t("Tolak pesan", "Block message")} value={formatNumber(kpi.block)} tone="red" />
        <EnterpriseKpiCard label={t("Sensor kata", "Mask word")} value={formatNumber(kpi.mask)} tone="amber" />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        {/* Anti-spam settings */}
        <div className="rounded-2xl border border-line bg-white p-4">
          <p className="text-[14px] font-bold text-navy-900">{t("Batas anti-spam", "Anti-spam limits")}</p>
          <p className="mb-3 text-[12px] text-navy-500">{t("Berlaku untuk setiap pengirim.", "Applied to every sender.")}</p>
          <div className="grid gap-2.5 sm:grid-cols-2">
            {(data.data?.settings ?? []).map((s) => {
              const lim = data.data?.setting_limits?.[s.key];
              const value = settingDraft[s.key] ?? String(s.value);
              const changed = settingDraft[s.key] !== undefined && settingDraft[s.key] !== String(s.value);
              return (
                <div key={s.key}>
                  <label htmlFor={`ms-${s.key}`} className="mb-1 block text-[12px] font-medium text-navy-700">
                    {settingText[s.key] ?? s.key}
                  </label>
                  <div className="flex gap-1.5">
                    <Input
                      id={`ms-${s.key}`}
                      type="number"
                      min={lim?.[0]}
                      max={lim?.[1]}
                      value={value}
                      onChange={(e) => setSettingDraft((d) => ({ ...d, [s.key]: e.target.value }))}
                    />
                    {changed && (
                      <Button onClick={() => void saveSetting(s.key)} className="shrink-0">
                        {t("Simpan", "Save")}
                      </Button>
                    )}
                  </div>
                  {lim && <p className="mt-0.5 text-[10.5px] text-navy-400">{t("Rentang {a}–{b}", "Range {a}–{b}", { a: lim[0], b: lim[1] })}</p>}
                </div>
              );
            })}
          </div>
        </div>

        {/* Try a sentence */}
        <div className="rounded-2xl border border-line bg-white p-4">
          <p className="flex items-center gap-1.5 text-[14px] font-bold text-navy-900">
            <FlaskConical className="h-4 w-4 text-indigo-600" /> {t("Uji kalimat", "Try a sentence")}
          </p>
          <p className="mb-3 text-[12px] text-navy-500">{t("Lihat hasil moderasi tanpa mengirim pesan.", "See the moderation result without sending a message.")}</p>
          <div className="flex gap-2">
            <Input value={testText} onChange={(e) => setTestText(e.target.value)} placeholder={t("Ketik kalimat…", "Type a sentence…")} onKeyDown={(e) => e.key === "Enter" && void runTest()} />
            <Button onClick={() => void runTest()} className="shrink-0">
              {t("Uji", "Test")}
            </Button>
          </div>
          {testResult && (
            <div className={cn("mt-3 rounded-xl border p-3 text-[12.5px]", testResult.allowed ? "border-emerald-200 bg-emerald-50" : "border-red-200 bg-red-50")}>
              {testResult.allowed ? (
                <>
                  <p className="font-semibold text-emerald-800">{testResult.masked ? t("Boleh dikirim, dengan sensor:", "Allowed, with masking:") : t("Boleh dikirim.", "Allowed.")}</p>
                  {testResult.masked && <p className="mt-1 font-mono text-navy-900">{testResult.result}</p>}
                </>
              ) : (
                <p className="font-semibold text-red-800">
                  {t("Ditolak", "Blocked")}: {testResult.reason}
                  {testResult.category ? ` · ${catLabel(testResult.category)}` : ""}
                </p>
              )}
            </div>
          )}
        </div>
      </div>

      <EnterpriseDataTable
        data={words}
        columns={columns}
        getRowId={(w) => w.id}
        isLoading={data.isLoading}
        error={data.error}
        onRetry={() => data.refetch()}
        searchPlaceholder={t("Cari kata…", "Search words…")}
        searchMatcher={(w, q) => w.word.toLowerCase().includes(q.toLowerCase())}
        filters={[
          { key: "language", label: t("Bahasa", "Language"), options: [{ value: "id", label: "ID" }, { value: "en", label: "EN" }] },
          { key: "category", label: t("Kategori", "Category"), options: cats.map((c) => ({ value: c.code, label: locale === "en" ? c.label_en : c.label })) },
          { key: "action", label: t("Tindakan", "Action"), options: [{ value: "block", label: t("Tolak pesan", "Block message") }, { value: "mask", label: t("Sensor kata", "Mask word") }] },
        ]}
        filterMatcher={(w, f) => (!f.language || w.language_code === f.language) && (!f.category || w.category === f.category) && (!f.action || w.action === f.action)}
        exportFilename="provio-banned-words.csv"
        emptyTitle={t("Belum ada kata", "No words yet")}
        emptyDescription={t("Tambahkan kata atau frasa yang ingin disaring.", "Add words or phrases to filter.")}
      />

      <Modal
        open={!!draft}
        onClose={() => setDraft(null)}
        title={draft?.id ? t("Ubah kata", "Edit word") : t("Tambah kata", "Add word")}
        description={t("Beberapa kata sekaligus disimpan sebagai frasa.", "Several words are saved as a phrase.")}
        footer={
          <Button onClick={() => void saveWord()} loading={saving} disabled={!draft?.word.trim()}>
            {t("Simpan", "Save")}
          </Button>
        }
      >
        {draft && (
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <Field label={t("Kata / frasa", "Word / phrase")} htmlFor="bw-word">
                <Input id="bw-word" value={draft.word} onChange={(e) => setDraft({ ...draft, word: e.target.value })} maxLength={120} />
              </Field>
            </div>
            <Field label={t("Bahasa", "Language")} htmlFor="bw-lang">
              <Select id="bw-lang" value={draft.language_code} onChange={(e) => setDraft({ ...draft, language_code: e.target.value })}>
                <option value="id">Indonesia</option>
                <option value="en">English</option>
              </Select>
            </Field>
            <Field label={t("Kategori", "Category")} htmlFor="bw-cat">
              <Select id="bw-cat" value={draft.category} onChange={(e) => setDraft({ ...draft, category: e.target.value })}>
                {cats.map((c) => (
                  <option key={c.code} value={c.code}>
                    {locale === "en" ? c.label_en : c.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t("Tindakan", "Action")} htmlFor="bw-action">
              <Select id="bw-action" value={draft.action} onChange={(e) => setDraft({ ...draft, action: e.target.value })}>
                <option value="mask">{t("Sensor kata (pesan tetap terkirim)", "Mask word (message still sent)")}</option>
                <option value="block">{t("Tolak pesan", "Block message")}</option>
              </Select>
            </Field>
            <Field label={t("Tingkat (1 ringan – 3 berat)", "Severity (1 mild – 3 severe)")} htmlFor="bw-sev">
              <Select id="bw-sev" value={String(draft.severity)} onChange={(e) => setDraft({ ...draft, severity: Number(e.target.value) })}>
                {[1, 2, 3].map((n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Status" htmlFor="bw-status">
              <Select id="bw-status" value={draft.status} onChange={(e) => setDraft({ ...draft, status: e.target.value })}>
                <option value="ACTIVE">{t("Aktif", "Active")}</option>
                <option value="INACTIVE">{t("Nonaktif", "Inactive")}</option>
              </Select>
            </Field>
          </div>
        )}
      </Modal>
    </div>
  );
}
