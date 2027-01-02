import type { Metadata } from "next";
import { PAGE_META } from "@/lib/seo/site";

export const metadata: Metadata = {
  title: PAGE_META.affiliate.title,
  description: PAGE_META.affiliate.description,
  alternates: { canonical: "/affiliate/login" },
};

export default function AffiliateLoginLayout({ children }: { children: React.ReactNode }) {
  return children;
}
