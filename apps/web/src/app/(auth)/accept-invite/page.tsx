import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthScene } from "../_components/auth-scene";
import { AcceptInviteForm } from "./accept-invite-form";

export const metadata: Metadata = {
  robots: { index: false, follow: true },
  title: "Verifikasi Undangan Member",
  description: "Verifikasi tautan undangan email untuk mengaktifkan akses member PROViO.",
};

export default function AcceptInvitePage() {
  return (
    <AuthScene label="Verifikasi undangan member PROViO" showcase>
      <Suspense>
        <AcceptInviteForm />
      </Suspense>
    </AuthScene>
  );
}
