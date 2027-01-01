import { redirect } from "next/navigation";

// The page moved to /insight/loyalty-analysis; keep old links and bookmarks working.
export default function RFMRedirect() {
  redirect("/insight/loyalty-analysis");
}
