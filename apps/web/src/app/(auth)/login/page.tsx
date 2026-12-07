import type { Metadata } from "next";
import { Suspense } from "react";
import { getAuthProviders } from "@/lib/api/server";
import { AuthScene } from "../_components/auth-scene";
import { LoginForm } from "./login-form";

export const metadata: Metadata = {
  title: "Masuk · PROViO Business Technology Platform",
  description:
    "PROVIO Business Solutions: Sentrix (Omnichannel Operations), Procure (Purchasing & Procurement), dan Insight (Business Intelligence & Analytics).",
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
