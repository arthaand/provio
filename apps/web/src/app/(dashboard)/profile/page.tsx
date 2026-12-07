import type { Metadata } from "next";
import { ProfileView } from "@/features/settings/profile-view";

export const metadata: Metadata = {
  title: "Profil & Ubah Password · PROViO",
};

export default function ProfilePage() {
  return <ProfileView />;
}
