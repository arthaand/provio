// Structured data (schema.org JSON-LD) for the public pages. Built from
// lib/seo/site.ts so it always matches what the pages show.
import {
  absoluteUrl,
  BRAND_NAME,
  CONTACT_EMAIL,
  FAQS,
  HOME_DESCRIPTION,
  KEYWORDS,
  LEGAL_NAME,
  MARKETPLACES,
  OG_IMAGE,
  PLANS,
  SITE_NAME,
  SITE_URL,
} from "./site";

type Json = Record<string, unknown>;

const ORG_ID = SITE_URL + "/#organization";
const SITE_ID = SITE_URL + "/#website";
const APP_ID = SITE_URL + "/#software";

export function organizationLd(): Json {
  return {
    "@type": "Organization",
    "@id": ORG_ID,
    name: SITE_NAME,
    alternateName: BRAND_NAME,
    legalName: LEGAL_NAME,
    url: SITE_URL,
    logo: absoluteUrl("/pwa/icon-512.png"),
    email: CONTACT_EMAIL,
    areaServed: { "@type": "Country", name: "Indonesia" },
    contactPoint: [
      { "@type": "ContactPoint", contactType: "customer support", email: CONTACT_EMAIL, areaServed: "ID", availableLanguage: ["Indonesian", "English"] },
    ],
  };
}

export function websiteLd(): Json {
  return {
    "@type": "WebSite",
    "@id": SITE_ID,
    url: SITE_URL,
    name: SITE_NAME,
    description: HOME_DESCRIPTION,
    inLanguage: "id-ID",
    publisher: { "@id": ORG_ID },
  };
}

export function softwareApplicationLd(): Json {
  return {
    "@type": "SoftwareApplication",
    "@id": APP_ID,
    name: SITE_NAME,
    url: SITE_URL,
    applicationCategory: "BusinessApplication",
    applicationSubCategory: "Omnichannel & Retail Management Software",
    operatingSystem: "Web, Android, iOS (PWA)",
    description: HOME_DESCRIPTION,
    image: absoluteUrl(OG_IMAGE),
    inLanguage: ["id-ID", "en"],
    areaServed: { "@type": "Country", name: "Indonesia" },
    keywords: KEYWORDS.join(", "),
    featureList: [
      `Integrasi marketplace ${MARKETPLACES.join(", ")}`,
      "Sinkronisasi stok marketplace otomatis",
      "Manajemen pesanan, cetak resi dan label massal",
      "Mini POS untuk toko offline",
      "Multi-toko dan multi-gudang",
      "Purchase Order dan penerimaan barang",
      "Laporan laba rugi seller dan profit per pesanan",
      "Analitik omzet, profit dan performa SKU",
      "Pemantauan Shopee Ads",
      "Hak akses per peran dan audit log",
    ],
    publisher: { "@id": ORG_ID },
    offers: PLANS.map((p) => ({
      "@type": "Offer",
      name: `Paket ${p.name}`,
      price: p.price,
      priceCurrency: "IDR",
      url: absoluteUrl("/pricing"),
      category: p.price === 0 ? "free" : "subscription",
      description: `${p.users} user, ${p.stores} toko, ${new Intl.NumberFormat("id-ID").format(p.orders)} pesanan/bulan, riwayat data ${p.retentionMonths} bulan. ${p.modules.join(", ")}.`,
      ...(p.price > 0
        ? { priceSpecification: { "@type": "UnitPriceSpecification", price: p.price, priceCurrency: "IDR", unitCode: "MON", valueAddedTaxIncluded: false } }
        : {}),
    })),
  };
}

export function faqPageLd(): Json {
  return {
    "@type": "FAQPage",
    mainEntity: FAQS.map((f) => ({
      "@type": "Question",
      name: f.q,
      acceptedAnswer: { "@type": "Answer", text: f.a },
    })),
  };
}

export function breadcrumbLd(items: { name: string; path: string }[]): Json {
  return {
    "@type": "BreadcrumbList",
    itemListElement: items.map((it, i) => ({ "@type": "ListItem", position: i + 1, name: it.name, item: absoluteUrl(it.path) })),
  };
}

/** Renders one JSON-LD graph. "<" is escaped so the data cannot close the script tag. */
export function JsonLd({ items }: { items: Json[] }) {
  const graph = { "@context": "https://schema.org", "@graph": items };
  const json = JSON.stringify(graph).replace(/</g, "\\u003c");
  return <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: json }} />;
}
