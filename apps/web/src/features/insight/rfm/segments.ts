import type { TranslationParams } from "@/lib/i18n";
import type { RFMSegment } from "@/features/insight/rfm/types";

export type Translate = (idText: string, enText: string, params?: TranslationParams) => string;

/** Segments from best to worst, the order used by every chart and list. */
export const SEGMENT_ORDER: RFMSegment[] = [
  "CHAMPIONS",
  "LOYAL",
  "POTENTIAL_LOYALIST",
  "RECENT",
  "PROMISING",
  "NEED_ATTENTION",
  "ABOUT_TO_SLEEP",
  "AT_RISK",
  "CANNOT_LOSE",
  "HIBERNATING",
  "LOST",
];

/**
 * Fixed colour per segment (badges, charts, matrix), blue for the best
 * customers through amber to grey for lost ones.
 */
export const SEGMENT_COLOR: Record<RFMSegment, string> = {
  CHAMPIONS: "#0A5CD6",
  LOYAL: "#2F80ED",
  POTENTIAL_LOYALIST: "#22A6B3",
  RECENT: "#34C759",
  PROMISING: "#7BC67E",
  NEED_ATTENTION: "#F2B705",
  ABOUT_TO_SLEEP: "#F29F05",
  AT_RISK: "#F2711C",
  CANNOT_LOSE: "#E0383E",
  HIBERNATING: "#8E8E93",
  LOST: "#5B6270",
};

export function segmentLabel(s: RFMSegment | string, t: Translate): string {
  switch (s) {
    case "CHAMPIONS":
      return t("Champions", "Champions");
    case "LOYAL":
      return t("Pelanggan Setia", "Loyal Customers");
    case "POTENTIAL_LOYALIST":
      return t("Calon Pelanggan Setia", "Potential Loyalists");
    case "RECENT":
      return t("Pelanggan Baru", "Recent Customers");
    case "PROMISING":
      return t("Menjanjikan", "Promising");
    case "NEED_ATTENTION":
      return t("Perlu Perhatian", "Need Attention");
    case "ABOUT_TO_SLEEP":
      return t("Hampir Tidak Aktif", "About to Sleep");
    case "AT_RISK":
      return t("Berisiko", "At Risk");
    case "CANNOT_LOSE":
      return t("Jangan Sampai Hilang", "Cannot Lose Them");
    case "HIBERNATING":
      return t("Tidak Aktif", "Hibernating");
    case "LOST":
      return t("Hilang", "Lost Customers");
    default:
      return s;
  }
}

/** The rule of each segment in evaluation order (mirrors rfmSegmentSQL in rfm.go). */
export function segmentRule(s: RFMSegment, t: Translate): string {
  switch (s) {
    case "CHAMPIONS":
      return "R ≥ 4 · F ≥ 4 · M ≥ 4";
    case "LOYAL":
      return "R ≥ 3 · F ≥ 4";
    case "CANNOT_LOSE":
      return "R ≤ 2 · F ≥ 4 · M ≥ 4";
    case "AT_RISK":
      return t("R ≤ 2 · (F ≥ 3 atau M ≥ 4)", "R ≤ 2 · (F ≥ 3 or M ≥ 4)");
    case "POTENTIAL_LOYALIST":
      return "R ≥ 4 · F 2–3";
    case "RECENT":
      return "R = 5 · F = 1";
    case "PROMISING":
      return "R = 4 · F = 1";
    case "NEED_ATTENTION":
      return t("R = 3 · (F 2–3 atau M ≥ 4)", "R = 3 · (F 2–3 or M ≥ 4)");
    case "ABOUT_TO_SLEEP":
      return t("R = 3 · sisanya", "R = 3 · the rest");
    case "HIBERNATING":
      return t("R = 2 · sisanya", "R = 2 · the rest");
    case "LOST":
      return t("R = 1 · sisanya", "R = 1 · the rest");
  }
}

/** Rules are checked in this order; the first match wins. */
export const RULE_ORDER: RFMSegment[] = [
  "CHAMPIONS",
  "LOYAL",
  "CANNOT_LOSE",
  "AT_RISK",
  "POTENTIAL_LOYALIST",
  "RECENT",
  "PROMISING",
  "NEED_ATTENTION",
  "ABOUT_TO_SLEEP",
  "HIBERNATING",
  "LOST",
];

/** Same rules as the backend, for drawing the matrix legend and checks. */
export function segmentOf(r: number, f: number, m: number): RFMSegment {
  if (r >= 4 && f >= 4 && m >= 4) return "CHAMPIONS";
  if (r >= 3 && f >= 4) return "LOYAL";
  if (r <= 2 && f >= 4 && m >= 4) return "CANNOT_LOSE";
  if (r <= 2 && (f >= 3 || m >= 4)) return "AT_RISK";
  if (r >= 4 && f >= 2 && f <= 3) return "POTENTIAL_LOYALIST";
  if (r === 5 && f === 1) return "RECENT";
  if (r === 4 && f === 1) return "PROMISING";
  if (r === 3 && ((f >= 2 && f <= 3) || m >= 4)) return "NEED_ATTENTION";
  if (r === 3) return "ABOUT_TO_SLEEP";
  if (r === 2) return "HIBERNATING";
  return "LOST";
}

export function segmentDescription(s: RFMSegment, t: Translate): string {
  switch (s) {
    case "CHAMPIONS":
      return t(
        "Baru saja belanja, sering belanja, dan nilai belanjanya paling tinggi.",
        "Bought recently, buy often and spend the most.",
      );
    case "LOYAL":
      return t("Belanja rutin dan masih aktif. Tulang punggung omset.", "Buy regularly and are still active. The backbone of revenue.");
    case "POTENTIAL_LOYALIST":
      return t("Baru aktif dan sudah belanja 2–3 kali. Bisa menjadi pelanggan setia.", "Recently active with 2–3 orders. Could become loyal.");
    case "RECENT":
      return t("Baru belanja pertama kali dalam waktu dekat.", "Made their first purchase very recently.");
    case "PROMISING":
      return t("Belanja sekali belum lama ini. Perlu dorongan untuk pembelian kedua.", "Bought once not long ago. Need a nudge for a second order.");
    case "NEED_ATTENTION":
      return t("Pernah cukup aktif, tetapi mulai jarang belanja.", "Were fairly active but are buying less often.");
    case "ABOUT_TO_SLEEP":
      return t("Belanja jarang dan mulai lama tidak kembali.", "Buy rarely and have not come back for a while.");
    case "AT_RISK":
      return t("Dulu sering atau besar belanjanya, sekarang sudah lama tidak kembali.", "Used to buy often or spend a lot, but have been away for a long time.");
    case "CANNOT_LOSE":
      return t("Pelanggan bernilai tertinggi yang sudah lama tidak belanja.", "Top-value customers who have not bought for a long time.");
    case "HIBERNATING":
      return t("Lama tidak belanja, frekuensi dan nilainya rendah.", "Have been away a long time with low frequency and value.");
    case "LOST":
      return t("Transaksi terakhir sudah sangat lama. Kemungkinan kembali kecil.", "Last order was very long ago. Unlikely to return.");
  }
}

export type SegmentAdvice = { goal: string; actions: string[]; offer: string; priority: "HIGH" | "MEDIUM" | "LOW" };

/** Actionable recommendations per segment. */
export function segmentAdvice(s: RFMSegment, t: Translate): SegmentAdvice {
  switch (s) {
    case "CHAMPIONS":
      return {
        goal: t("Pertahankan dan jadikan duta merek", "Retain and turn into brand advocates"),
        actions: [
          t("Beri akses awal produk baru dan stok terbatas", "Give early access to new and limited products"),
          t("Program loyalitas / member eksklusif", "Exclusive loyalty or member programme"),
          t("Minta ulasan dan referensi", "Ask for reviews and referrals"),
        ],
        offer: t("Hadiah loyalitas, bukan diskon besar", "Loyalty rewards rather than deep discounts"),
        priority: "HIGH",
      };
    case "LOYAL":
      return {
        goal: t("Naikkan nilai belanja per transaksi", "Grow order value"),
        actions: [
          t("Tawarkan bundling dan produk pelengkap (upsell)", "Offer bundles and complementary products (upsell)"),
          t("Voucher minimum belanja sedikit di atas rata-rata mereka", "Vouchers with a minimum spend just above their average"),
          t("Ajak ikut program membership", "Invite them into a membership programme"),
        ],
        offer: t("Bundling / voucher minimum belanja", "Bundles / minimum-spend vouchers"),
        priority: "HIGH",
      };
    case "POTENTIAL_LOYALIST":
      return {
        goal: t("Bangun kebiasaan belanja rutin", "Build a repeat-purchase habit"),
        actions: [
          t("Rekomendasi produk berdasarkan pembelian sebelumnya", "Recommend products based on past purchases"),
          t("Voucher untuk pembelian berikutnya dengan masa berlaku singkat", "Short-validity voucher for the next order"),
          t("Kenalkan program loyalitas", "Introduce the loyalty programme"),
        ],
        offer: t("Voucher pembelian berikutnya", "Next-purchase voucher"),
        priority: "HIGH",
      };
    case "RECENT":
      return {
        goal: t("Berikan pengalaman pertama yang baik", "Make the first experience a good one"),
        actions: [
          t("Pesan terima kasih dan panduan penggunaan produk", "Thank-you message and product usage tips"),
          t("Pastikan pengiriman dan layanan purna jual lancar", "Make sure delivery and after-sales go smoothly"),
          t("Voucher kecil untuk pembelian kedua", "Small voucher for a second order"),
        ],
        offer: t("Voucher pembelian kedua", "Second-order voucher"),
        priority: "MEDIUM",
      };
    case "PROMISING":
      return {
        goal: t("Dorong pembelian kedua", "Drive a second purchase"),
        actions: [
          t("Tampilkan produk terlaris atau pelengkap pembelian pertama", "Show best sellers or items that complement their first order"),
          t("Gratis ongkir untuk pembelian berikutnya", "Free shipping on the next order"),
        ],
        offer: t("Gratis ongkir / voucher kecil", "Free shipping / small voucher"),
        priority: "MEDIUM",
      };
    case "NEED_ATTENTION":
      return {
        goal: t("Aktifkan kembali sebelum berhenti", "Re-engage before they stop"),
        actions: [
          t("Promo personal sesuai kategori favorit", "Personal promo for their favourite category"),
          t("Informasikan produk baru atau restock", "Tell them about new products or restocks"),
        ],
        offer: t("Diskon terbatas waktu", "Time-limited discount"),
        priority: "MEDIUM",
      };
    case "ABOUT_TO_SLEEP":
      return {
        goal: t("Cegah menjadi tidak aktif", "Stop them going dormant"),
        actions: [
          t("Pengingat dengan produk populer", "Reminder featuring popular products"),
          t("Voucher dengan batas waktu jelas", "Voucher with a clear deadline"),
        ],
        offer: t("Voucher terbatas waktu", "Time-limited voucher"),
        priority: "MEDIUM",
      };
    case "AT_RISK":
      return {
        goal: t("Menangkan kembali pelanggan bernilai", "Win back valuable customers"),
        actions: [
          t("Kampanye win-back dengan penawaran kuat", "Win-back campaign with a strong offer"),
          t("Tanyakan alasan tidak kembali (survei singkat)", "Ask why they stopped (short survey)"),
          t("Tawarkan produk yang dulu sering dibeli", "Offer the products they used to buy"),
        ],
        offer: t("Diskon win-back lebih besar", "Bigger win-back discount"),
        priority: "HIGH",
      };
    case "CANNOT_LOSE":
      return {
        goal: t("Prioritas utama untuk dimenangkan kembali", "Top priority to win back"),
        actions: [
          t("Hubungi secara personal bila kanal mengizinkan", "Reach out personally where the channel allows"),
          t("Penawaran eksklusif dan layanan prioritas", "Exclusive offer and priority service"),
          t("Periksa riwayat komplain atau retur", "Check their complaint or return history"),
        ],
        offer: t("Penawaran eksklusif bernilai tinggi", "High-value exclusive offer"),
        priority: "HIGH",
      };
    case "HIBERNATING":
      return {
        goal: t("Aktifkan kembali dengan biaya rendah", "Re-activate at low cost"),
        actions: [
          t("Sertakan dalam promo musiman / event besar", "Include them in seasonal or big-event promos"),
          t("Tawarkan produk lain yang relevan", "Offer other relevant products"),
        ],
        offer: t("Promo event / flash sale", "Event promo / flash sale"),
        priority: "LOW",
      };
    case "LOST":
      return {
        goal: t("Coba sekali, lalu kurangi biaya pemasaran", "Try once, then reduce marketing spend"),
        actions: [
          t("Satu kampanye reaktivasi dengan penawaran menarik", "One reactivation campaign with an attractive offer"),
          t("Jangan habiskan anggaran iklan bila tidak merespons", "Do not spend ad budget if they do not respond"),
        ],
        offer: t("Penawaran reaktivasi sekali", "One-off reactivation offer"),
        priority: "LOW",
      };
  }
}

export function lifecycleLabel(stage: string, t: Translate): string {
  switch (stage) {
    case "NEW":
      return t("Baru", "New");
    case "GROWING":
      return t("Berkembang", "Growing");
    case "LOYAL":
      return t("Setia", "Loyal");
    case "COOLING":
      return t("Mendingin", "Cooling");
    case "AT_RISK":
      return t("Berisiko", "At risk");
    case "LOST":
      return t("Tidak aktif / hilang", "Dormant / lost");
    default:
      return stage;
  }
}

export function valueBucketLabel(key: string, t: Translate): string {
  switch (key) {
    case "lt100k":
      return t("< Rp100 rb", "< Rp100k");
    case "100k_250k":
      return t("Rp100–250 rb", "Rp100–250k");
    case "250k_500k":
      return t("Rp250–500 rb", "Rp250–500k");
    case "500k_1m":
      return t("Rp500 rb–1 jt", "Rp500k–1M");
    case "1m_2_5m":
      return t("Rp1–2,5 jt", "Rp1–2.5M");
    case "2_5m_5m":
      return t("Rp2,5–5 jt", "Rp2.5–5M");
    case "gt5m":
      return t("> Rp5 jt", "> Rp5M");
    default:
      return key;
  }
}
