import type { Metadata } from "next";
import { Suspense } from "react";
import { PRODUCT_NAMES } from "@/components/brand/provio";
import { getAuthProviders } from "@/lib/api/server";
import { AuthScene } from "../_components/auth-scene";
import { LoginForm } from "./login-form";

export const metadata: Metadata = {
  robots: { index: false, follow: true },
  title: "Masuk",
  description:
    `PROViO Business Solutions: ${PRODUCT_NAMES} dalam satu platform.`,
};

export default async function LoginPage() {
  const providers = await getAuthProviders();

  return (
    <AuthScene label="Formulir masuk PROViO" showcase>
      <Suspense>
        <LoginForm googleEnabled={providers.google} />
      </Suspense>
    </AuthScene>
  );
}
