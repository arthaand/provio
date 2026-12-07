import type { Metadata } from "next";
import { MembersManagementView } from "@/features/settings/members-management-view";

export const metadata: Metadata = {
  title: "Manajemen Member & Hak Akses · PROViO",
};

export default function MembersSettingsPage() {
  return <MembersManagementView />;
}
