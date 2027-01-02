import type { Metadata } from "next";
import { breadcrumbLd, JsonLd } from "@/lib/seo/json-ld";
import { CRUMB, PAGE_META } from "@/lib/seo/site";

export const metadata: Metadata = {
  title: PAGE_META.terms.title,
  description: PAGE_META.terms.description,
  alternates: { canonical: "/terms" },
};

export default function TermsLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <JsonLd items={[breadcrumbLd([{ name: CRUMB.home, path: "/" }, { name: CRUMB.terms, path: "/terms" }])]} />
      {children}
    </>
  );
}
