import { redirect } from "next/navigation";

export default function ProductMappingRedirectPage() {
  redirect("/sync/sku-mapping");
}
