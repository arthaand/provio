import type { Metadata } from "next";
import { breadcrumbLd, JsonLd } from "@/lib/seo/json-ld";
import { CRUMB, PAGE_META } from "@/lib/seo/site";

export const metadata: Metadata = {
  title: PAGE_META.privacy.title,
  description: PAGE_META.privacy.description,
  alternates: { canonical: "/privacy" },
};

export default function PrivacyLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <JsonLd items={[breadcrumbLd([{ name: CRUMB.home, path: "/" }, { name: CRUMB.privacy, path: "/privacy" }])]} />
      {children}
    </>
  );
}
