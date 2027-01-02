"use client";

import { Check } from "lucide-react";
import Link from "next/link";
import { useLocale } from "@/lib/i18n/locale-context";
import { ADVANTAGES, AUDIENCES, FAQS } from "@/lib/seo/site";
import { cn } from "@/lib/utils/format";
import { glassCard, SectionHeading } from "./landing-ui";

// Landing sections written for search and answer engines: PROViO's
// advantages, who it is for, and the FAQ (published as FAQPage JSON-LD from
// the same lib/seo/site.ts content).

/** Why PROViO and who it is for. */
export function WhyProvioSection() {
  const { locale, t } = useLocale();
  const isEN = locale === "en";
  return (
    <section id="keunggulan" className="scroll-mt-20 px-4 py-20 sm:px-6">
      <SectionHeading
        eyebrow={t("Keunggulan PROViO", "Why PROViO")}
        title={t("Lebih dari sinkronisasi stok marketplace", "More than marketplace stock sync")}
        body={t(
          "Aplikasi integrasi marketplace biasanya berhenti di stok dan pesanan. PROViO meneruskan sampai pembelian, laba per pesanan, dan kontrol akses tim.",
          "Marketplace integration apps usually stop at stock and orders. PROViO carries on to purchasing, profit per order, and team access control.",
        )}
      />
      <div className="mx-auto mt-12 grid max-w-6xl gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {ADVANTAGES.map((a) => (
          <div key={a.title} className={cn(glassCard, "p-5")}>
            <h3 className="flex items-start gap-2 text-[15px] font-semibold">
              <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#007AFF]" strokeWidth={3} />
              {isEN ? a.title_en : a.title}
            </h3>
            <p className="mt-1.5 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? a.body_en : a.body}</p>
          </div>
        ))}
      </div>
      <div className="mx-auto mt-10 grid max-w-6xl gap-4 md:grid-cols-3">
        {AUDIENCES.map((a) => (
          <article key={a.title} className={cn(glassCard, "p-6")}>
            <h3 className="text-[17px] font-bold tracking-[-0.01em]">{isEN ? a.title_en : a.title}</h3>
            <p className="mt-2 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? a.body_en : a.body}</p>
          </article>
        ))}
      </div>
      <p className="mx-auto mt-8 max-w-6xl text-center text-[14px] text-[#6E6E73]">
        {t("Bandingkan isi setiap paket di", "Compare what each plan includes on the")}{" "}
        <Link href="/pricing" className="font-semibold text-[#007AFF] hover:underline">
          {t("halaman harga", "pricing page")}
        </Link>
        .
      </p>
    </section>
  );
}

/** Frequently asked questions (the same text as the FAQPage structured data). */
export function FaqSection() {
  const { locale, t } = useLocale();
  const isEN = locale === "en";
  return (
    <section id="faq" className="scroll-mt-20 px-4 py-20 sm:px-6">
      <SectionHeading
        eyebrow="FAQ"
        title={t("Pertanyaan tentang software omnichannel PROViO", "Questions about the PROViO omnichannel software")}
        body={t(
          "Jawaban singkat untuk pertanyaan yang paling sering ditanyakan seller dan pemilik bisnis.",
          "Short answers to the questions sellers and business owners ask most.",
        )}
      />
      <div className="mx-auto mt-10 max-w-3xl space-y-3">
        {FAQS.map((f) => (
          <details key={f.q} className={cn(glassCard, "group p-5 [&_summary::-webkit-details-marker]:hidden")}>
            <summary className="flex cursor-pointer list-none items-start justify-between gap-4 text-[15px] font-semibold text-[#1D1D1F]">
              <h3>{isEN ? f.q_en : f.q}</h3>
              <span aria-hidden="true" className="mt-0.5 text-[18px] leading-none text-[#007AFF] transition group-open:rotate-45">+</span>
            </summary>
            <p className="mt-3 text-[14px] leading-relaxed text-[#6E6E73]">{isEN ? f.a_en : f.a}</p>
          </details>
        ))}
      </div>
    </section>
  );
}
