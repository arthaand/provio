"use client";

import { CalendarDays, Check, Info, LineChart, Scale, Sigma, TrendingUp, Waves, X } from "lucide-react";
import { useEffect } from "react";
import type { SKUDemandProfile } from "@/features/demand/types";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

type T = (id: string, en: string, vars?: Record<string, string | number>) => string;

// Mirrors computeDailyForecastMethods / selectBestMethodAndBacktest in
// services/api/internal/demand/forecast_inventory_service.go.
export const METHOD_ORDER = [
  "WEIGHTED_MOVING_AVERAGE",
  "EXPONENTIAL_SMOOTHING",
  "SEASONAL_DOW",
  "MOVING_AVERAGE",
  "TREND_REGRESSION",
] as const;

type MethodInfo = {
  icon: typeof Sigma;
  name: (t: T) => string;
  short: (t: T) => string;
  how: (t: T) => string;
  bestFor: (t: T) => string;
  formula: (t: T) => string;
};

export const METHOD_INFO: Record<string, MethodInfo> = {
  MOVING_AVERAGE: {
    icon: Sigma,
    name: (t) => t("Rata-rata Bergerak", "Moving Average"),
    short: (t) => t("Rata-rata penjualan harian selama periode histori.", "The average daily sales over the history period."),
    how: (t) =>
      t(
        "Semua hari dalam periode histori diberi bobot sama, lalu dirata-rata. Hasilnya stabil dan tidak mudah terpengaruh lonjakan satu-dua hari.",
        "Every day in the history period counts equally and is averaged. The result is steady and not swayed by a one-off spike.",
      ),
    bestFor: (t) => t("Produk dengan penjualan stabil, tanpa tren naik/turun.", "Products with steady sales and no up or down trend."),
    formula: (t) => t("Σ penjualan harian ÷ jumlah hari", "Σ daily sales ÷ number of days"),
  },
  WEIGHTED_MOVING_AVERAGE: {
    icon: Scale,
    name: (t) => t("Rata-rata Bergerak Berbobot", "Weighted Moving Average"),
    short: (t) => t("Rata-rata yang lebih mementingkan hari-hari terakhir.", "An average that counts recent days more."),
    how: (t) =>
      t(
        "Hari terbaru diberi bobot paling besar (bobot naik linear: hari ke-1 = 1, hari ke-2 = 2, dst.). Lebih cepat menangkap perubahan dibanding rata-rata biasa.",
        "The latest day weighs most (weights rise linearly: day 1 = 1, day 2 = 2, …). It picks up changes faster than a plain average.",
      ),
    bestFor: (t) => t("Produk yang penjualannya mulai bergeser pelan. Dipakai sebagai metode bawaan.", "Products whose sales are slowly shifting. Used as the default method."),
    formula: (t) => t("Σ (penjualan × bobot) ÷ Σ bobot", "Σ (sales × weight) ÷ Σ weights"),
  },
  EXPONENTIAL_SMOOTHING: {
    icon: Waves,
    name: (t) => t("Exponential Smoothing", "Exponential Smoothing"),
    short: (t) => t("Prediksi yang terus diperbarui tiap hari dengan porsi data terbaru.", "A forecast updated every day with a share of the newest data."),
    how: (t) =>
      t(
        "Tiap hari, prediksi diperbarui: 28% dari penjualan hari itu + 72% dari prediksi sebelumnya (α = 0,28). Data lama tetap ikut, tapi pengaruhnya makin kecil.",
        "Each day the forecast is updated: 28% of that day's sales + 72% of the previous forecast (α = 0.28). Older data still counts, but less and less.",
      ),
    bestFor: (t) => t("Produk dengan penjualan naik-turun acak (noise) tanpa pola jelas.", "Products with random ups and downs (noise) and no clear pattern."),
    formula: (t) => t("F = 0,28 × aktual + 0,72 × F sebelumnya", "F = 0.28 × actual + 0.72 × previous F"),
  },
  SEASONAL_DOW: {
    icon: CalendarDays,
    name: (t) => t("Musiman per Hari", "Day-of-Week Seasonal"),
    short: (t) => t("Memperhitungkan pola penjualan per hari dalam seminggu.", "Accounts for the sales pattern by day of the week."),
    how: (t) =>
      t(
        "Rata-rata penjualan dihitung per hari (Senin, Selasa, …), lalu digabung: 60% pola mingguan + 40% tren terbaru (exponential smoothing).",
        "Average sales are computed per weekday (Monday, Tuesday, …), then blended: 60% weekly pattern + 40% recent momentum (exponential smoothing).",
      ),
    bestFor: (t) => t("Produk yang ramai di hari tertentu, mis. akhir pekan atau hari gajian.", "Products that sell more on certain days, e.g. weekends or paydays."),
    formula: (t) => t("0,6 × rata-rata per hari + 0,4 × smoothing", "0.6 × weekday average + 0.4 × smoothing"),
  },
  TREND_REGRESSION: {
    icon: TrendingUp,
    name: (t) => t("Regresi Tren", "Trend Regression"),
    short: (t) => t("Menarik garis tren naik/turun dari histori penjualan.", "Fits an up or down trend line through the sales history."),
    how: (t) =>
      t(
        "Garis lurus ditarik melalui penjualan harian (regresi linear), lalu diproyeksikan ke depan dengan peredam 0,55 agar tidak melonjak berlebihan. Perlu minimal 5 hari data.",
        "A straight line is fitted through daily sales (linear regression), then projected ahead with a 0.55 damping so it does not run away. Needs at least 5 days of data.",
      ),
    bestFor: (t) => t("Produk yang sedang naik daun atau sedang menurun secara konsisten.", "Products that are consistently rising or falling."),
    formula: (t) => t("rata-rata + kemiringan × jarak × 0,55", "average + slope × distance × 0.55"),
  },
};

export function methodName(method: string, t: T): string {
  return METHOD_INFO[method]?.name(t) ?? method.replaceAll("_", " ");
}

/**
 * Explains the forecast methods. With a SKU it opens on that SKU's method and
 * says why it was picked (holdout accuracy); without one it is a plain guide.
 */
export function ForecastMethodDialog({
  open,
  onClose,
  sku,
  isDark,
}: {
  open: boolean;
  onClose: () => void;
  sku?: SKUDemandProfile | null;
  isDark: boolean;
}) {
  const { t } = useLocale();

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    document.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = before;
      document.removeEventListener("keydown", onKey);
    };
  }, [open, onClose]);

  if (!open) return null;
  const current = sku?.forecast_method;
  const info = current ? METHOD_INFO[current] : undefined;
  const panel = isDark ? "border-slate-800 bg-slate-900" : "border-slate-200 bg-slate-50";

  return (
    <div className="fixed inset-0 z-[60] flex items-end justify-center bg-black/45 backdrop-blur-[2px] sm:items-center sm:p-4" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("Penjelasan metode forecast", "Forecast method explained")}
        onClick={(e) => e.stopPropagation()}
        className={cn(
          "flex max-h-[88vh] w-full flex-col overflow-hidden rounded-t-3xl shadow-2xl sm:max-w-xl sm:rounded-2xl",
          isDark ? "bg-[#0F172A] text-slate-100" : "bg-white text-[#0F172A]",
        )}
      >
        <div className="mx-auto mt-2 h-1.5 w-10 rounded-full bg-slate-300 sm:hidden" aria-hidden />
        <div className={cn("flex items-start justify-between gap-3 border-b px-4 py-3 sm:px-5", isDark ? "border-slate-800" : "border-slate-100")}>
          <div className="min-w-0">
            <p className="text-[11px] font-semibold tracking-wide text-[#007AFF] uppercase">{t("Metode Forecast", "Forecast Method")}</p>
            <h2 className="mt-0.5 text-[16px] leading-snug font-bold">
              {info && current ? methodName(current, t) : t("Cara sistem memprediksi permintaan", "How demand is forecast")}
            </h2>
            {sku && (
              <p className="mt-0.5 truncate text-[12px] text-slate-500">
                <span className="font-mono font-semibold">{sku.sku}</span> · {sku.product_name}
              </p>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("Tutup", "Close")}
            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-slate-400 hover:bg-slate-500/10"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="space-y-4 overflow-y-auto px-4 py-4 text-[13px] leading-relaxed sm:px-5">
          {info && current && sku && (
            <>
              <p>{info.how(t)}</p>
              <div className={cn("rounded-xl border p-3", panel)}>
                <p className="text-[11px] font-semibold text-slate-500 uppercase">{t("Cocok untuk", "Best for")}</p>
                <p className="mt-0.5">{info.bestFor(t)}</p>
                <p className="mt-2 font-mono text-[11.5px] text-slate-500">{info.formula(t)}</p>
              </div>

              <div className={cn("rounded-xl border p-3", isDark ? "border-sky-900 bg-sky-950/40" : "border-blue-100 bg-blue-50/60")}>
                <p className="flex items-center gap-1.5 text-[12.5px] font-bold text-[#007AFF]">
                  <LineChart className="h-4 w-4" /> {t("Kenapa metode ini dipilih?", "Why this method?")}
                </p>
                <p className="mt-1 text-[12.5px]">
                  {t(
                    "Sistem mencoba kelima metode pada 7 hari penjualan terakhir (uji mundur), lalu memilih yang selisihnya dengan penjualan aktual paling kecil (MAE terendah). Hari stok habis tidak dihitung.",
                    "The system tries all five methods on the last 7 days of sales (backtest) and picks the one closest to actual sales (lowest MAE). Out-of-stock days are left out.",
                  )}
                </p>
                <div className="mt-2.5 grid grid-cols-3 gap-2 text-center">
                  <div className={cn("rounded-lg py-1.5", isDark ? "bg-slate-900" : "bg-white")}>
                    <p className="text-[15px] font-bold text-emerald-600 tabular-nums">{sku.forecast_accuracy_pct.toFixed(0)}%</p>
                    <p className="text-[10.5px] text-slate-500">{t("akurasi", "accuracy")}</p>
                  </div>
                  <div className={cn("rounded-lg py-1.5", isDark ? "bg-slate-900" : "bg-white")}>
                    <p className="text-[15px] font-bold tabular-nums">{sku.mae.toFixed(2)}</p>
                    <p className="text-[10.5px] text-slate-500">{t("MAE (unit/hari)", "MAE (units/day)")}</p>
                  </div>
                  <div className={cn("rounded-lg py-1.5", isDark ? "bg-slate-900" : "bg-white")}>
                    <p className="text-[15px] font-bold tabular-nums">{sku.forecast_daily_demand.toFixed(2)}</p>
                    <p className="text-[10.5px] text-slate-500">{t("prediksi/hari", "forecast/day")}</p>
                  </div>
                </div>
                {sku.stockout_days_detected > 0 && (
                  <p className="mt-2 text-[11.5px] text-amber-600">
                    {t("{n} hari stok habis dikeluarkan dari perhitungan.", "{n} out-of-stock days were left out.", {
                      n: sku.stockout_days_detected,
                    })}
                  </p>
                )}
              </div>
            </>
          )}

          {!sku && (
            <p>
              {t(
                "Setiap SKU diprediksi dengan metode yang paling akurat untuknya. Sistem menguji kelima metode di bawah pada 7 hari penjualan terakhir dan memakai yang selisihnya paling kecil dengan penjualan aktual. Metode bisa dipaksa di Pengaturan Permintaan.",
                "Each SKU is forecast with the method that fits it best. The system tests the five methods below on the last 7 days of sales and uses the one closest to actual sales. A fixed method can be set in Demand Settings.",
              )}
            </p>
          )}

          <div>
            <p className="mb-2 text-[11px] font-semibold text-slate-500 uppercase">
              {sku ? t("Semua metode", "All methods") : t("Lima metode yang diuji", "The five methods tested")}
            </p>
            <ul className="space-y-2">
              {METHOD_ORDER.map((m) => {
                const mi = METHOD_INFO[m];
                const Icon = mi.icon;
                const active = m === current;
                return (
                  <li
                    key={m}
                    className={cn(
                      "flex gap-3 rounded-xl border p-3",
                      active ? "border-[#007AFF] bg-[#007AFF]/5" : isDark ? "border-slate-800" : "border-slate-200",
                    )}
                  >
                    <span
                      className={cn(
                        "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
                        active ? "bg-[#007AFF] text-white" : isDark ? "bg-slate-800 text-slate-300" : "bg-slate-100 text-slate-600",
                      )}
                    >
                      <Icon className="h-4 w-4" />
                    </span>
                    <div className="min-w-0">
                      <p className="flex flex-wrap items-center gap-1.5 text-[13px] font-semibold">
                        {mi.name(t)}
                        {active && (
                          <span className="inline-flex items-center gap-0.5 rounded-full bg-[#007AFF] px-1.5 py-px text-[10px] font-bold text-white">
                            <Check className="h-3 w-3" /> {t("dipakai", "in use")}
                          </span>
                        )}
                      </p>
                      <p className="text-[12px] text-slate-500">{mi.short(t)}</p>
                      {!sku && <p className="mt-1 text-[11.5px] text-slate-500">{mi.bestFor(t)}</p>}
                    </div>
                  </li>
                );
              })}
            </ul>
          </div>

          <p className="flex items-start gap-1.5 text-[11.5px] text-slate-500">
            <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            {t(
              "Rentang 80% artinya permintaan aktual diperkirakan jatuh di antara batas bawah dan atas dalam 8 dari 10 kasus.",
              "The 80% range means actual demand is expected to land between the lower and upper bound in 8 out of 10 cases.",
            )}
          </p>
        </div>
      </div>
    </div>
  );
}
