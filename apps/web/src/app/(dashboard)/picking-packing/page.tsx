import { redirect } from "next/navigation";

export default function PickingPackingRedirectPage() {
  redirect("/receiving-putaway?tab=picking");
}
