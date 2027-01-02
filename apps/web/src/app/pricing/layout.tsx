import type { Metadata } from "next";
import { breadcrumbLd, JsonLd, softwareApplicationLd } from "@/lib/seo/json-ld";
import { CRUMB, OG_IMAGE, PAGE_META } from "@/lib/seo/site";

const { title, description } = PAGE_META.pricing;

export const metadata: Metadata = {
  title,
  description,
  alternates: { canonical: "/pricing" },
  openGraph: { title: `${title} | PROViO`, description, url: "/pricing", images: [{ url: OG_IMAGE, alt: "PROViO: dashboard profit real-time di HP" }] },
};

export default function PricingLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <JsonLd
        items={[
          softwareApplicationLd(),
          breadcrumbLd([
            { name: CRUMB.home, path: "/" },
            { name: CRUMB.pricing, path: "/pricing" },
          ]),
        ]}
      />
      {children}
    </>
  );
}
