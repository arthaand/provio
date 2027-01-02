import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { faqPageLd, JsonLd, organizationLd, softwareApplicationLd, websiteLd } from "@/lib/seo/json-ld";
import { HOME_DESCRIPTION, HOME_TITLE } from "@/lib/seo/site";
import { LandingPage } from "@/features/landing/landing-page";
import { getMe } from "@/lib/api/server";

export const metadata: Metadata = {
  title: { absolute: HOME_TITLE },
  description: HOME_DESCRIPTION,
  alternates: { canonical: "/" },
};

type HomeProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

export default async function Home({ searchParams }: HomeProps) {
  const params = await searchParams;
  // Shopee may return OAuth authorizations to the site root: forward them to the API callback.
  if (typeof params.code === "string" && typeof params.shop_id === "string") {
    const qs = new URLSearchParams();
    qs.set("code", params.code);
    qs.set("shop_id", params.shop_id);
    if (typeof params.state === "string") {
      qs.set("state", params.state);
    }
    redirect(`/api/v1/integrations/shopee/callback?${qs.toString()}`);
  }

  const me = await getMe();
  return (
    <>
      <JsonLd items={[organizationLd(), websiteLd(), softwareApplicationLd(), faqPageLd()]} />
      <LandingPage signedIn={me !== null} />
    </>
  );
}
