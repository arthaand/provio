import { redirect } from "next/navigation";

export default function SynchronizationRedirectPage() {
  redirect("/sync/inventory");
}
