import { redirect } from "next/navigation";

export default function SyncMonitorRedirectPage() {
  redirect("/sync/dashboard");
}
