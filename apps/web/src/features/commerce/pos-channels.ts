import { Building2, MessageCircle, Store, Tent } from "lucide-react";
import type { TranslationParams } from "@/lib/i18n";
import type { PosSelectOption } from "./pos-select";

type T = (idText: string, enText: string, params?: TranslationParams) => string;

/** Offline sales channels used by the Mini POS (value = sub_channel code sent to the API). */
export function posChannelOptions(t: T): PosSelectOption[] {
  return [
    {
      value: "WALK_IN",
      icon: Store,
      label: t("Toko Fisik (Walk-in)", "In-store (walk-in)"),
      description: t(
        "Pembeli datang langsung ke toko",
        "Customer buys at the store",
      ),
    },
    {
      value: "WHATSAPP",
      icon: MessageCircle,
      label: t("WhatsApp / Chat", "WhatsApp / Chat"),
      description: t("Pesanan lewat chat", "Order placed over chat"),
    },
    {
      value: "B2B",
      icon: Building2,
      label: t("B2B / Grosir", "B2B / Wholesale"),
      description: t(
        "Reseller atau pembelian partai besar",
        "Resellers or bulk orders",
      ),
    },
    {
      value: "EVENT",
      icon: Tent,
      label: t("Event / Bazaar", "Event / Bazaar"),
      description: t("Booth pameran atau bazaar", "Expo or bazaar booth"),
    },
  ];
}

/** Payment method label; unknown codes fall back to the code itself. */
export function posPaymentLabel(code: string, t: T): string {
  switch (code) {
    case "CASH":
      return t("Tunai", "Cash");
    case "QRIS":
      return "QRIS";
    case "TRANSFER":
      return t("Transfer Bank", "Bank transfer");
    case "EDC":
      return t("Kartu EDC", "EDC card");
    case "TEMPO":
      return t("Tempo (Piutang)", "Credit (receivable)");
    default:
      return code || "-";
  }
}
