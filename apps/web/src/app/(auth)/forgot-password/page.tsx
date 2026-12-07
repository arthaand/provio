import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthScene } from "../_components/auth-scene";
import { ForgotPasswordForm } from "./forgot-password-form";

export const metadata: Metadata = { title: "Lupa Kata Sandi · PROViO" };

export default function ForgotPasswordPage() {
  return (
    <AuthScene label="Pemulihan kata sandi PROViO">
      <Suspense>
        <ForgotPasswordForm />
      </Suspense>
    </AuthScene>
  );
}
