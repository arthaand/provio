"use client";

import { useMutation } from "@tanstack/react-query";
import { Loader2, Save } from "lucide-react";
import { useState } from "react";
import { RULE_ORDER, segmentRule, type Translate } from "@/features/insight/rfm/segments";
import type { RFMSettings } from "@/features/insight/rfm/types";
import { CARD, CONTROL, num, SectionTitle, SegmentBadge, shortDate } from "@/features/insight/rfm/ui";
import { api } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

type Props = {
  settings: RFMSettings;
  canWrite: boolean;
  onSaved: () => void;
  onError: (status: number) => string;
  t: Translate;
  locale: string;
};

function ascending(v: number[]) {
  return v.every((x, i) => i === 0 || x > v[i - 1]);
}

export function SettingsTab({ settings, canWrite, onSaved, onError, t, locale }: Props) {
  const [s, setS] = useState<RFMSettings>(settings);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const save = useMutation({
    mutationFn: () => api<RFMSettings>("/insight/rfm/settings", { method: "PUT", body: s }),
    onSuccess: () => {
      setMsg({ ok: true, text: t("Pengaturan disimpan. Analisis dihitung ulang dengan parameter baru.", "Settings saved. The analysis is recalculated with the new parameters.") });
      onSaved();
    },
    onError: (err) => setMsg({ ok: false, text: onError((err as { status?: number }).status ?? 0) }),
  });

  const problems: string[] = [];
  if (s.window_days < 30 || s.window_days > 1095) problems.push(t("Periode analisis 30–1.095 hari.", "Analysis period must be 30–1,095 days."));
  if (!ascending(s.recency_days) || s.recency_days[0] < 1) problems.push(t("Ambang Recency harus naik, minimal 1 hari.", "Recency thresholds must increase, at least 1 day."));
  if (!ascending(s.frequency_min) || s.frequency_min[0] < 2) problems.push(t("Ambang Frequency harus naik, minimal 2 transaksi.", "Frequency thresholds must increase, at least 2 orders."));
  if (!ascending(s.monetary_min) || s.monetary_min[0] <= 0) problems.push(t("Ambang Monetary harus positif dan naik.", "Monetary thresholds must be positive and increase."));

  const setArr = (field: "recency_days" | "frequency_min" | "monetary_min", i: number, v: number) =>
    setS((p) => ({ ...p, [field]: p[field].map((x, j) => (j === i ? v : x)) }));

  const thresholdRows: { field: "recency_days" | "frequency_min" | "monetary_min"; title: string; labels: string[]; unit: string }[] = [
    {
      field: "recency_days",
      title: t("Recency: maksimal hari sejak transaksi terakhir", "Recency: max days since last order"),
      labels: ["R5 ≤", "R4 ≤", "R3 ≤", "R2 ≤"],
      unit: t("hari", "days"),
    },
    {
      field: "frequency_min",
      title: t("Frequency: minimal jumlah transaksi", "Frequency: minimum number of orders"),
      labels: ["F2 ≥", "F3 ≥", "F4 ≥", "F5 ≥"],
      unit: t("order", "orders"),
    },
    {
      field: "monetary_min",
      title: t("Monetary: minimal total belanja (Rp)", "Monetary: minimum total spend (Rp)"),
      labels: ["M2 ≥", "M3 ≥", "M4 ≥", "M5 ≥"],
      unit: "Rp",
    },
  ];

  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_380px]">
      <div className={CARD}>
        <SectionTitle
          title={t("Parameter Skor", "Scoring Parameters")}
          hint={
            settings.updated_at && settings.updated_by
              ? t("Terakhir diubah {d}", "Last changed {d}", { d: shortDate(settings.updated_at, locale) })
              : t("Memakai pengaturan bawaan.", "Using the default settings.")
          }
        />
        <fieldset disabled={!canWrite} className="space-y-5 p-4">
          <div>
            <p className="mb-2 text-[12.5px] font-semibold text-[#1D1D1F]">{t("Metode skor", "Scoring method")}</p>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {(
                [
                  {
                    v: "PERCENTILE",
                    title: t("Persentil (kuintil)", "Percentile (quintile)"),
                    text: t(
                      "Pelanggan diurutkan lalu dibagi lima kelompok sama besar. Menyesuaikan otomatis dengan data toko. F = 1 untuk satu kali belanja; pembeli berulang dibagi F 2–5.",
                      "Customers are ranked and split into five equal groups. Adapts to your data automatically. F = 1 for a single order; repeat buyers are split into F 2–5.",
                    ),
                  },
                  {
                    v: "THRESHOLD",
                    title: t("Ambang batas tetap", "Fixed thresholds"),
                    text: t("Skor dari batas angka yang Anda tentukan di bawah. Cocok untuk target bisnis yang jelas.", "Scores come from the limits you set below. Suits clear business targets."),
                  },
                ] as const
              ).map((o) => (
                <label
                  key={o.v}
                  className={cn(
                    "cursor-pointer rounded-xl border p-3 transition",
                    s.method === o.v ? "border-[#007AFF] bg-[#007AFF]/[0.05]" : "border-black/[0.08] dark:border-white/10",
                  )}
                >
                  <span className="flex items-center gap-2 text-[13px] font-semibold text-[#1D1D1F]">
                    <input type="radio" name="rfm-method" checked={s.method === o.v} onChange={() => setS((p) => ({ ...p, method: o.v }))} />
                    {o.title}
                  </span>
                  <span className="mt-1 block text-[12px] leading-relaxed text-[#6E6E73]">{o.text}</span>
                </label>
              ))}
            </div>
          </div>

          <label className="block max-w-xs">
            <span className="mb-1 block text-[12.5px] font-semibold text-[#1D1D1F]">{t("Periode analisis bawaan (hari)", "Default analysis period (days)")}</span>
            <input
              type="number"
              min={30}
              max={1095}
              value={s.window_days}
              onChange={(e) => setS((p) => ({ ...p, window_days: Number(e.target.value) }))}
              className={cn(CONTROL, "w-full")}
            />
            <span className="mt-1 block text-[11.5px] text-[#8E8E93]">
              {t("Dipakai perhitungan otomatis harian dan saat tanggal awal kosong.", "Used by the daily calculation and when no start date is set.")}
            </span>
          </label>

          <div className={cn("space-y-4", s.method !== "THRESHOLD" && "opacity-55")}>
            {thresholdRows.map((row) => (
              <div key={row.field}>
                <p className="mb-1.5 text-[12.5px] font-semibold text-[#1D1D1F]">{row.title}</p>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                  {row.labels.map((lab, i) => (
                    <label key={lab} className="block">
                      <span className="mb-0.5 block font-mono text-[11px] text-[#6E6E73]">
                        {lab} ({row.unit})
                      </span>
                      <input
                        type="number"
                        min={0}
                        value={s[row.field][i]}
                        onChange={(e) => setArr(row.field, i, Number(e.target.value))}
                        className={cn(CONTROL, "w-full tabular-nums")}
                      />
                    </label>
                  ))}
                </div>
              </div>
            ))}
            {s.method !== "THRESHOLD" && (
              <p className="text-[11.5px] text-[#8E8E93]">{t("Ambang batas hanya dipakai pada metode ambang batas tetap.", "Thresholds are only used by the fixed-threshold method.")}</p>
            )}
          </div>

          {problems.length > 0 && (
            <ul className="list-disc space-y-0.5 pl-5 text-[12px] text-[#DC2626]">
              {problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          )}
          {msg && <p className={cn("text-[12.5px]", msg.ok ? "text-[#059669]" : "text-[#DC2626]")}>{msg.text}</p>}
          {canWrite ? (
            <button
              type="button"
              disabled={problems.length > 0 || save.isPending}
              onClick={() => {
                setMsg(null);
                save.mutate();
              }}
              className="inline-flex h-10 items-center gap-2 rounded-xl bg-[#007AFF] px-4 text-[13.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              {save.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Save className="h-4 w-4" />}
              {t("Simpan pengaturan", "Save settings")}
            </button>
          ) : (
            <p className="text-[12px] text-[#6E6E73]">{t("Hanya pengguna dengan izin ubah yang dapat mengubah pengaturan.", "Only users with write permission can change settings.")}</p>
          )}
        </fieldset>
      </div>

      <div className={cn(CARD, "h-fit")}>
        <SectionTitle
          title={t("Aturan Segmen", "Segment Rules")}
          hint={t("Dicek berurutan dari atas; aturan pertama yang cocok dipakai.", "Checked top to bottom; the first matching rule applies.")}
        />
        <ol className="divide-y divide-black/[0.05] dark:divide-white/10">
          {RULE_ORDER.map((seg, i) => (
            <li key={seg} className="flex items-center justify-between gap-2 px-4 py-2">
              <span className="flex items-center gap-2">
                <span className="w-4 text-[11px] text-[#8E8E93] tabular-nums">{num(i + 1, locale)}</span>
                <SegmentBadge segment={seg} t={t} />
              </span>
              <span className="text-right font-mono text-[11px] text-[#3A3A3C]">{segmentRule(seg, t)}</span>
            </li>
          ))}
        </ol>
      </div>
    </div>
  );
}
