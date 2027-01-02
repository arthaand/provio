"use client";

import { useQuery } from "@tanstack/react-query";
import { Bot, Eye, Globe, MousePointerClick, RefreshCw, Search, Sparkles, UserPlus, Users } from "lucide-react";
import { useState } from "react";
import { Area, AreaChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { EnterpriseKpiCard, EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { useIsPhone } from "@/features/dashboard/use-responsive-date-range";
import { useLocale } from "@/lib/i18n";
import { cn, formatDateTime, formatNumber } from "@/lib/utils/format";
import { bo, boErrorMessage, type AnalyticsCount, type SiteAnalytics } from "../api";
import { MiniStat } from "../mobile-ui";
import { SectionCard } from "../ui";

const VIEWS = "#007aff";
const VISITORS = "#34c759";
const GRID = "rgba(0,0,0,0.06)";
const AXIS = { fontSize: 11, fill: "#8e8e93" };
const RANGES = [1, 7, 30, 90] as const; // 1 = today, the default
type Range = (typeof RANGES)[number];
type BreakdownTab = "pages" | "referrers" | "campaigns" | "devices" | "browsers";

// Search engines and AI assistants: the crawlers that decide whether PROViO
// is found and cited (SEO / AEO / GEO).
const AI_BOTS = new Set(["GPTBot", "OAI-SearchBot", "ChatGPT-User", "ClaudeBot", "Claude-SearchBot", "Claude-User", "PerplexityBot", "Perplexity-User", "Google-Extended", "CCBot", "Bytespider", "Meta-ExternalAgent"]);
const SEARCH_BOTS = new Set(["Googlebot", "Google-InspectionTool", "Bingbot", "Applebot", "DuckDuckBot", "YandexBot", "Baiduspider"]);

function TopList({ rows, empty, label }: { rows: AnalyticsCount[]; empty: string; label: (k: string) => string }) {
  const { t } = useLocale();
  if (rows.length === 0) return <p className="py-8 text-center text-[13px] text-navy-400">{empty}</p>;
  const max = Math.max(...rows.map((r) => r.views), 1);
  return (
    <ol className="space-y-3">
      {rows.map((r, i) => (
        <li key={r.key} className="flex items-start gap-3 text-[13px]">
          <span
            className={cn(
              "mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[11px] font-bold tabular-nums",
              i < 3 ? "bg-[#007aff] text-white" : "bg-black/[0.05] text-navy-500",
            )}
          >
            {i + 1}
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 truncate font-medium text-navy-800" title={r.key}>
                {label(r.key)}
              </span>
              <span className="shrink-0 font-semibold text-navy-900 tabular-nums">{formatNumber(r.views)}</span>
            </div>
            <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-black/[0.05]">
              <div
                className="h-full rounded-full bg-gradient-to-r from-[#007aff] to-[#5856d6]"
                style={{ width: `${Math.max(4, (r.views / max) * 100)}%` }}
              />
            </div>
            <p className="mt-1 text-[11.5px] text-navy-400 tabular-nums">
              {t("{views} tayangan · {visitors} pengunjung", "{views} views · {visitors} visitors", {
                views: formatNumber(r.views),
                visitors: formatNumber(r.visitors),
              })}
            </p>
          </div>
        </li>
      ))}
    </ol>
  );
}

/** Period switch and refresh; full width on phones. */
function RangeControls({ days, setDays, refetch, busy }: { days: Range; setDays: (r: Range) => void; refetch: () => void; busy: boolean }) {
  const { t } = useLocale();
  return (
    <div className="flex w-full items-center gap-2 sm:w-auto sm:justify-end">
      <div className="grid h-10 flex-1 grid-cols-4 gap-0.5 rounded-xl bg-black/[0.05] p-1 sm:h-9 sm:flex-none" role="group" aria-label={t("Periode", "Period")}>
        {RANGES.map((r) => (
          <button
            key={r}
            type="button"
            onClick={() => setDays(r)}
            aria-pressed={days === r}
            className={cn(
              "whitespace-nowrap rounded-lg px-2 text-[12.5px] font-semibold tabular-nums transition sm:min-w-[64px] sm:px-3",
              days === r ? "bg-white text-navy-900 shadow-[0_1px_2px_rgba(0,0,0,0.12)]" : "text-navy-500 hover:text-navy-900",
            )}
          >
            {r === 1 ? t("Hari ini", "Today") : t("{n} hari", "{n} days", { n: r })}
          </button>
        ))}
      </div>
      <Button
        variant="outline"
        size="sm"
        className="h-10 w-10 shrink-0 gap-1.5 rounded-xl px-0 sm:h-9 sm:w-auto sm:px-3"
        onClick={refetch}
        loading={busy}
        aria-label={t("Muat ulang", "Refresh")}
      >
        <RefreshCw className="h-4 w-4 sm:h-3.5 sm:w-3.5" />
        <span className="hidden whitespace-nowrap sm:inline">{t("Muat ulang", "Refresh")}</span>
      </Button>
    </div>
  );
}

/** Phones: the headline numbers on one colourful card with a mini trend line. */
function MobileHero({ d, days }: { d: SiteAnalytics | undefined; days: Range }) {
  const { t } = useLocale();
  return (
    <section className="relative overflow-hidden rounded-[22px] bg-gradient-to-br from-[#007aff] via-[#3b5bfd] to-[#5856d6] p-5 text-white shadow-[0_14px_34px_-16px_rgba(0,122,255,0.7)] sm:hidden">
      <div className="pointer-events-none absolute -top-16 -right-14 h-44 w-44 rounded-full bg-white/15 blur-2xl" />
      <p className="text-[12px] font-semibold tracking-[0.08em] text-white/75 uppercase">
        {days === 1 ? t("Pengunjung hari ini", "Visitors today") : t("Pengunjung · {n} hari", "Visitors · {n} days", { n: days })}
      </p>
      <p className="mt-1 text-[40px] leading-none font-bold tracking-[-0.03em] tabular-nums">{formatNumber(d?.visitors ?? 0)}</p>
      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px] text-white/85">
        <span className="inline-flex items-center gap-1.5">
          <Eye className="h-3.5 w-3.5" />
          {t("{n} tayangan", "{n} views", { n: formatNumber(d?.views ?? 0) })}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <Sparkles className="h-3.5 w-3.5" />
          {days === 1
            ? t("Sejak 00:00 WIB", "Since 00:00 WIB")
            : t("Hari ini {v} pengunjung", "Today {v} visitors", { v: formatNumber(d?.visitors_today ?? 0) })}
        </span>
      </div>
      <div className="mt-4 -mx-1 h-[56px]">
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={days === 1 ? (d?.hourly ?? []) : (d?.daily ?? [])} margin={{ top: 2, right: 0, left: 0, bottom: 0 }}>
            <defs>
              <linearGradient id="boHeroSpark" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="#ffffff" stopOpacity={0.45} />
                <stop offset="100%" stopColor="#ffffff" stopOpacity={0} />
              </linearGradient>
            </defs>
            <Area type="monotone" dataKey="visitors" stroke="#ffffff" strokeWidth={2} fill="url(#boHeroSpark)" isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </section>
  );
}

export function AnalyticsView() {
  const { t, locale } = useLocale();
  const isPhone = useIsPhone();
  const [days, setDays] = useState<Range>(1);
  const [tab, setTab] = useState<BreakdownTab>("pages");
  const q = useQuery({
    queryKey: ["backoffice", "analytics", days],
    queryFn: () => bo<SiteAnalytics>("/analytics", { query: { days: String(days) } }),
  });
  const d = q.data;
  const num = (n: number, digits = 1) => n.toLocaleString(locale === "en" ? "en-US" : "id-ID", { maximumFractionDigits: digits });
  const dayLabel = (s: string) =>
    new Date(s + "T00:00:00").toLocaleDateString(locale === "en" ? "en-GB" : "id-ID", { day: "numeric", month: "short" });
  const deviceLabel = (k: string) =>
    ({ mobile: t("HP", "Mobile"), desktop: t("Desktop", "Desktop"), tablet: t("Tablet", "Tablet") })[k] ?? k;
  const botKind = (b: string) =>
    AI_BOTS.has(b) ? t("Asisten AI", "AI assistant") : SEARCH_BOTS.has(b) ? t("Mesin pencari", "Search engine") : t("Lainnya", "Other");
  const botTint = (b: string) =>
    AI_BOTS.has(b) ? "bg-[#5856d6]/10 text-[#5856d6]" : SEARCH_BOTS.has(b) ? "bg-[#007aff]/10 text-[#007aff]" : "bg-black/[0.05] text-navy-500";
  const conversion = d && d.visitors > 0 ? (d.signups / d.visitors) * 100 : 0;
  // Today: by hour; longer periods: by day.
  const trend =
    days === 1
      ? (d?.hourly ?? []).map((x) => ({ ...x, label: `${x.hour}:00` }))
      : (d?.daily ?? []).map((x) => ({ ...x, label: dayLabel(x.date) }));
  const perVisitor = d && d.visitors > 0 ? d.views / d.visitors : 0;

  const breakdown: { key: BreakdownTab; label: string; rows: AnalyticsCount[]; empty: string; format: (k: string) => string }[] = [
    { key: "pages", label: t("Halaman", "Pages"), rows: d?.pages ?? [], empty: t("Belum ada kunjungan.", "No visits yet."), format: (k) => k },
    {
      key: "referrers",
      label: t("Sumber", "Sources"),
      rows: d?.referrers ?? [],
      empty: t("Belum ada rujukan dari situs lain.", "No referrals from other sites yet."),
      format: (k) => k,
    },
    { key: "campaigns", label: "UTM", rows: d?.campaigns ?? [], empty: t("Belum ada kunjungan bertanda UTM.", "No UTM-tagged visits yet."), format: (k) => k },
    { key: "devices", label: t("Perangkat", "Devices"), rows: d?.devices ?? [], empty: t("Belum ada data.", "No data yet."), format: deviceLabel },
    { key: "browsers", label: t("Browser", "Browsers"), rows: d?.browsers ?? [], empty: t("Belum ada data.", "No data yet."), format: (k) => k },
  ];
  const activeTab = breakdown.find((b) => b.key === tab) ?? breakdown[0];

  return (
    <div className="space-y-6 max-sm:space-y-4">
      <EnterprisePageHeader
        category="BACKOFFICE · ANALYTICS"
        title={t("Analytics Pengunjung", "Visitor Analytics")}
        description={t(
          "Kunjungan halaman publik provio.co.id (beranda, harga, daftar, login), sumber trafik, dan kunjungan mesin pencari serta crawler AI. Tanpa cookie; pengunjung dihitung sekali per hari.",
          "Visits to the public pages of provio.co.id (home, pricing, sign up, sign in), traffic sources, and search engine and AI crawler visits. No cookies; a visitor is counted once per day.",
        )}
        actions={<RangeControls days={days} setDays={setDays} refetch={() => void q.refetch()} busy={q.isFetching} />}
      />

      {q.isError && <Alert tone="error">{boErrorMessage(q.error)}</Alert>}

      {/* Phones: headline card and a 2×2 of the other figures. */}
      <MobileHero d={d} days={days} />
      <div className="grid grid-cols-2 gap-3 sm:hidden">
        <MiniStat
          icon={<UserPlus className="h-4 w-4" />}
          tint="bg-[#34c759]/12 text-[#1f9d45]"
          label={t("Pendaftaran", "Sign-ups")}
          value={formatNumber(d?.signups ?? 0)}
          note={t("Merchant baru", "New merchants")}
        />
        <MiniStat
          icon={<MousePointerClick className="h-4 w-4" />}
          tint="bg-[#ff9500]/12 text-[#c76f00]"
          label={t("Konversi", "Conversion")}
          value={`${num(conversion)}%`}
          note={t("Daftar ÷ pengunjung", "Sign-ups ÷ visitors")}
        />
        <MiniStat
          icon={<Bot className="h-4 w-4" />}
          tint="bg-[#5856d6]/10 text-[#5856d6]"
          label={t("Crawler", "Crawlers")}
          value={formatNumber(d?.bot_hits ?? 0)}
          note={t("Mesin pencari & AI", "Search & AI")}
        />
        <MiniStat
          icon={<Eye className="h-4 w-4" />}
          tint="bg-[#007aff]/10 text-[#007aff]"
          label={t("Tayangan/pengunjung", "Views/visitor")}
          value={num(perVisitor)}
          note={t("Hari ini {n} tayangan", "Today {n} views", { n: formatNumber(d?.views_today ?? 0) })}
        />
      </div>

      {/* From sm up: the KPI row. */}
      <div className="hidden grid-cols-2 gap-3 sm:grid lg:grid-cols-5">
        <EnterpriseKpiCard
          label={t("Tayangan halaman", "Page views")}
          value={formatNumber(d?.views ?? 0)}
          subtext={days === 1 ? t("Sejak 00:00 WIB", "Since 00:00 WIB") : t("Hari ini {n}", "Today {n}", { n: formatNumber(d?.views_today ?? 0) })}
          icon={<Eye className="h-4 w-4" />}
          tone="blue"
        />
        <EnterpriseKpiCard
          label={t("Pengunjung", "Visitors")}
          value={formatNumber(d?.visitors ?? 0)}
          subtext={days === 1 ? t("Dihitung sekali per hari", "Counted once a day") : t("Hari ini {n}", "Today {n}", { n: formatNumber(d?.visitors_today ?? 0) })}
          icon={<Users className="h-4 w-4" />}
          tone="emerald"
        />
        <EnterpriseKpiCard
          label={t("Pendaftaran merchant", "Merchant sign-ups")}
          value={formatNumber(d?.signups ?? 0)}
          subtext={t("Konversi {pct}% dari pengunjung", "{pct}% of visitors", { pct: num(conversion) })}
          icon={<UserPlus className="h-4 w-4" />}
          tone="default"
        />
        <EnterpriseKpiCard
          label={t("Kunjungan crawler", "Crawler visits")}
          value={formatNumber(d?.bot_hits ?? 0)}
          subtext={t("Mesin pencari & AI", "Search engines & AI")}
          icon={<Bot className="h-4 w-4" />}
          tone="default"
        />
        <EnterpriseKpiCard
          label={t("Tayangan per pengunjung", "Views per visitor")}
          value={num(perVisitor)}
          subtext={days === 1 ? t("Hari ini", "Today") : t("{n} hari terakhir", "Last {n} days", { n: days })}
          tone="default"
        />
      </div>

      <SectionCard
        title={days === 1 ? t("Kunjungan per jam hari ini", "Visits by hour today") : t("Kunjungan harian", "Daily visits")}
        description={
          days === 1
            ? t("Tayangan dan pengunjung unik per jam (WIB), sampai jam ini.", "Page views and unique visitors per hour (WIB), up to now.")
            : t("Tayangan dan pengunjung unik per hari (WIB).", "Page views and unique visitors per day (WIB).")
        }
      >
        <div className="h-[200px] sm:h-[260px]">
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={trend} margin={{ top: 4, right: 8, left: isPhone ? -8 : 0, bottom: 0 }}>
              <defs>
                <linearGradient id="boViews" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={VIEWS} stopOpacity={0.18} />
                  <stop offset="100%" stopColor={VIEWS} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid vertical={false} stroke={GRID} />
              <XAxis dataKey="label" tick={AXIS} tickLine={false} axisLine={false} interval="preserveStartEnd" minTickGap={isPhone ? 36 : 24} />
              <YAxis tick={AXIS} tickLine={false} axisLine={false} allowDecimals={false} width={isPhone ? 28 : 32} />
              <Tooltip />
              <Legend iconType="plainline" wrapperStyle={{ fontSize: 12 }} />
              <Area type="monotone" name={t("Tayangan", "Views")} dataKey="views" stroke={VIEWS} strokeWidth={2} fill="url(#boViews)" />
              <Area type="monotone" name={t("Pengunjung", "Visitors")} dataKey="visitors" stroke={VISITORS} strokeWidth={2} fill="transparent" />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </SectionCard>

      {/* Phones: one card with swipeable tabs instead of four long lists. */}
      <section className="rounded-[22px] border border-black/[0.06] bg-white p-4 shadow-xs sm:hidden">
        <h2 className="text-[15px] font-semibold text-navy-900">{t("Rincian trafik", "Traffic breakdown")}</h2>
        <div
          className="-mx-4 mt-3 flex snap-x gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
          role="tablist"
          aria-label={t("Rincian trafik", "Traffic breakdown")}
        >
          {breakdown.map((b) => (
            <button
              key={b.key}
              type="button"
              role="tab"
              aria-selected={tab === b.key}
              onClick={() => setTab(b.key)}
              className={cn(
                "h-8 shrink-0 snap-start whitespace-nowrap rounded-full px-3.5 text-[12.5px] font-semibold transition",
                tab === b.key ? "bg-navy-900 text-white" : "bg-black/[0.05] text-navy-600",
              )}
            >
              {b.label}
              <span className={cn("ml-1.5 tabular-nums", tab === b.key ? "text-white/60" : "text-navy-400")}>{b.rows.length}</span>
            </button>
          ))}
        </div>
        <div className="mt-4" role="tabpanel">
          <TopList rows={activeTab.rows} empty={activeTab.empty} label={activeTab.format} />
        </div>
      </section>

      {/* From sm up: the four breakdowns side by side. */}
      <div className="hidden gap-6 sm:grid lg:grid-cols-2">
        <SectionCard title={t("Halaman teratas", "Top pages")}>
          <TopList rows={d?.pages ?? []} empty={t("Belum ada kunjungan.", "No visits yet.")} label={(k) => k} />
        </SectionCard>
        <SectionCard
          title={t("Sumber trafik", "Traffic sources")}
          description={t("Situs yang merujuk pengunjung. Kunjungan langsung tidak dihitung di sini.", "Sites that referred visitors. Direct visits are not listed here.")}
        >
          <TopList rows={d?.referrers ?? []} empty={t("Belum ada rujukan dari situs lain.", "No referrals from other sites yet.")} label={(k) => k} />
        </SectionCard>
        <SectionCard
          title={t("Kampanye (UTM)", "Campaigns (UTM)")}
          description={t("utm_source / utm_medium dari tautan iklan dan promosi.", "utm_source / utm_medium from ad and promotion links.")}
        >
          <TopList rows={d?.campaigns ?? []} empty={t("Belum ada kunjungan bertanda UTM.", "No UTM-tagged visits yet.")} label={(k) => k} />
        </SectionCard>
        <SectionCard title={t("Perangkat & browser", "Devices & browsers")}>
          <div className="grid gap-6 sm:grid-cols-2">
            <TopList rows={d?.devices ?? []} empty={t("Belum ada data.", "No data yet.")} label={deviceLabel} />
            <TopList rows={d?.browsers ?? []} empty={t("Belum ada data.", "No data yet.")} label={(k) => k} />
          </div>
        </SectionCard>
      </div>

      <SectionCard
        title={t("Mesin pencari & crawler AI", "Search engines & AI crawlers")}
        description={t(
          "Kunjungan Googlebot, Bingbot, GPTBot, ClaudeBot, PerplexityBot, dan lainnya ke halaman publik, robots.txt, sitemap.xml, dan llms.txt.",
          "Visits by Googlebot, Bingbot, GPTBot, ClaudeBot, PerplexityBot and others to the public pages, robots.txt, sitemap.xml, and llms.txt.",
        )}
      >
        {(d?.bots ?? []).length === 0 ? (
          <p className="py-8 text-center text-[13px] text-navy-400">
            {t("Belum ada kunjungan crawler tercatat.", "No crawler visits recorded yet.")}
          </p>
        ) : (
          <>
            {/* Phones: one card per crawler. */}
            <ul className="space-y-2.5 sm:hidden">
              {d!.bots.map((b) => (
                <li key={b.bot} className="flex items-center gap-3 rounded-2xl border border-black/[0.06] bg-[#fafafa] p-3">
                  <span className={cn("flex h-10 w-10 shrink-0 items-center justify-center rounded-xl", botTint(b.bot))}>
                    {AI_BOTS.has(b.bot) ? <Sparkles className="h-4 w-4" /> : SEARCH_BOTS.has(b.bot) ? <Search className="h-4 w-4" /> : <Globe className="h-4 w-4" />}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-baseline justify-between gap-2">
                      <p className="truncate text-[14px] font-semibold text-navy-900">{b.bot}</p>
                      <p className="shrink-0 text-[14px] font-bold text-navy-900 tabular-nums">{formatNumber(b.hits)}</p>
                    </div>
                    <p className="mt-0.5 flex items-center gap-1.5 text-[11.5px] text-navy-500">
                      <span className={cn("rounded-full px-1.5 py-px text-[10.5px] font-semibold", botTint(b.bot))}>{botKind(b.bot)}</span>
                      <span className="truncate font-mono">{b.top_path}</span>
                    </p>
                    <p className="mt-0.5 text-[11px] text-navy-400">{formatDateTime(b.last_seen)}</p>
                  </div>
                </li>
              ))}
            </ul>
            {/* From sm up: the table. */}
            <div className="hidden overflow-x-auto sm:block">
              <table className="w-full text-left text-[13px]">
                <thead className="text-[11.5px] tracking-wide text-navy-500 uppercase">
                  <tr>
                    <th className="py-2 pr-4 font-semibold">{t("Crawler", "Crawler")}</th>
                    <th className="py-2 pr-4 font-semibold">{t("Jenis", "Type")}</th>
                    <th className="py-2 pr-4 text-right font-semibold">{t("Kunjungan", "Visits")}</th>
                    <th className="py-2 pr-4 font-semibold">{t("Halaman tersering", "Most visited")}</th>
                    <th className="py-2 font-semibold">{t("Terakhir", "Last seen")}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-black/[0.05]">
                  {d!.bots.map((b) => (
                    <tr key={b.bot}>
                      <td className="py-2 pr-4 font-medium text-navy-800">{b.bot}</td>
                      <td className="py-2 pr-4">
                        <span className={cn("rounded-full px-2 py-0.5 text-[11.5px] font-semibold", botTint(b.bot))}>{botKind(b.bot)}</span>
                      </td>
                      <td className="py-2 pr-4 text-right tabular-nums">{formatNumber(b.hits)}</td>
                      <td className="py-2 pr-4 font-mono text-[12px] text-navy-600">{b.top_path}</td>
                      <td className="py-2 text-[12px] text-navy-500">{formatDateTime(b.last_seen)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </SectionCard>
    </div>
  );
}
