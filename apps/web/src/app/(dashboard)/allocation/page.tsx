import { redirect } from "next/navigation";

// Stock Allocation is turned off for now (hidden from the menu). The view stays in
// src/features/allocation so it can be brought back; the URL sends users to Stock Management.
export default function Page() {
  redirect("/inventory");
}
