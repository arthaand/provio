"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  BadgePercent,
  Check,
  ChevronDown,
  Copy,
  Download,
  ImageIcon,
  Link2,
  Mail,
  Maximize2,
  MessageCircle,
  Users,
  Wallet,
  X,
} from "lucide-react";
import { aff, type AffiliatePartner } from "@/features/affiliate/api";

const STEPS = [
  {
    icon: Link2,
    title: "1. Bagikan Link Referral",
    desc: "Salin link unik Anda dari Dashboard dan bagikan ke sesama seller, komunitas, atau media sosial.",
  },
  {
    icon: Users,
    title: "2. Merchant Daftar & Aktif",
    desc: "Pengunjung yang mengklik link Anda otomatis tercatat sebagai Total Klik dan terhubung selama 30 hari.",
  },
  {
    icon: BadgePercent,
    title: "3. Terima Komisi Berulang",
    desc: "Nikmati komisi 20% berulang hingga 50x setiap merchant melakukan transaksi langganan berbayar.",
  },
  {
    icon: Wallet,
    title: "4. Cairkan ke Rekening",
    desc: "Setelah komisi berstatus APPROVED dan saldo mencapai minimal Rp 50.000, ajukan penarikan dana.",
  },
];

const PROMO_ASSETS: Array<{
  id: string;
  title: string;
  tag: string;
  image: string;
  filename: string;
  desc: string;
  portrait?: boolean;
  caption: (link: string) => string;
}> = [
    {
      id: "dashboard-mobile",
      title: "Dashboard Mobile View · Real-Time Profit",
      tag: "Mobile App View • Omzet, Profit & Tren",
      image: "/affiliate/promo-dashboard-mobile.png",
      filename: "provio-dashboard-mobile.png",
      portrait: true,
      desc: "Tampilan persis Dashboard PROViO di HP (data demo) — sangat cocok untuk WhatsApp Status, IG Story, dan TikTok!",
      caption: (link: string) =>
        `Pantau Omzet Bersih, Laba Bersih, Pesanan, Biaya Iklan + PPN 11%, sampai tren profit harian langsung dari HP secara real-time!\n\nIni tampilan Dashboard PROViO (contoh data demo). Mau coba untuk toko Anda?\n\nDaftar di sini:\n${link}`,
    },
    {
      id: "portfolio",
      title: "ProfitOS · Portfolio Produk",
      tag: "Insight • Bintang, Potensial & Evaluasi SKU",
      image: "/affiliate/promo-portfolio.png",
      filename: "provio-profitos-portfolio.png",
      desc: "Tampilan matriks kuadran Revenue vs Margin Laba Bersih (data demo) untuk langsung mengenali SKU paling cuan & SKU perlu evaluasi.",
      caption: (link: string) =>
        `Tahu produk mana yang jadi Bintang (cuan besar) dan mana yang diam-diam bikin rugi?\n\nDi PROViO Insight · ProfitOS, semua SKU otomatis dipetakan ke 4 kuadran: Bintang, Potensial, Penggerak Volume, dan Perlu Evaluasi — langsung sinkron dengan PROViO Finance!\n\nCoba sekarang di:\n${link}`,
    },
    {
      id: "reorder-point",
      title: "Demand Engine · Reorder Point & Restock",
      tag: "Inventory • Prioritas Profit & Simulasi Budget",
      image: "/affiliate/promo-reorder-point.png",
      filename: "provio-reorder-point.png",
      desc: "Tampilan rekomendasi restock otomatis (data demo) lengkap dengan Prioritas Profit, Safety Stock, Reorder Point, dan simulasi budget PO.",
      caption: (link: string) =>
        `Sering kehabisan stok produk terlaris atau salah hitung jumlah restock?\n\nPROViO Demand Engine otomatis menghitung Reorder Point, Safety Stock, dan prioritas restock berdasarkan margin profit — lengkap dengan simulasi budget PO!\n\nCoba sekarang di:\n${link}`,
    },
    {
      id: "funnel",
      title: "Growth · Funnel Konversi Iklan",
      tag: "AdEngine • CTR, CVR & ROAS Kampanye",
      image: "/affiliate/promo-funnel.png",
      filename: "provio-growth-funnel.png",
      desc: "Tampilan visual funnel Tayangan → Klik → Pesanan → Produk terjual (data demo) lengkap dengan rekomendasi tindakan per kampanye.",
      caption: (link: string) =>
        `Iklan jalan terus tapi bingung bocornya di foto produk, harga, atau keyword?\n\nPROViO Growth · AdEngine membedah Funnel Konversi iklan dari Tayangan → Klik → Pesanan → Produk terjual lengkap dengan skor ROAS & rekomendasi tindakan otomatis!\n\nCoba sekarang di:\n${link}`,
    },
  ];

const FAQS = [
  {
    q: "Bagaimana cara kerja tracking klik dan referral?",
    a: "Setiap kali seseorang membuka link referral Anda (?invite=KODE), sistem otomatis mencatat 1 kunjungan di metrik Total Klik (dideduplikasi per sesi browser) dan menyimpan kode referral di perangkat pengunjung selama 30 hari.",
  },
  {
    q: "Berapa besar komisi yang saya dapatkan?",
    a: "Komisi standar adalah 20% dari nilai transaksi langganan merchant, dan bersifat berulang hingga 50x setiap merchant. Rate komisi spesifik akun Anda juga tampil di sidebar di bawah kode referral.",
  },
  {
    q: "Berapa minimal penarikan dana dan syaratnya?",
    a: "Minimal penarikan adalah Rp 50.000 dari Saldo Siap Tarik (komisi berstatus APPROVED). Pastikan Anda sudah melengkapi Nama Bank, No. Rekening, dan Nama Pemilik Rekening di menu Profil & Bank.",
  },
  {
    q: "Mengapa komisi saya masih berstatus PENDING?",
    a: "Komisi baru berstatus PENDING selama masa tunggu 24 jam (batas klaim pengembalian dana sesuai Syarat & Ketentuan PROViO). Setelah melewati 24 jam tanpa refund, status komisi otomatis berubah menjadi APPROVED dan langsung masuk ke Saldo Siap Tarik.",
  },
  {
    q: "Apakah saya bisa login dengan akun Google (Gmail) dan password?",
    a: "Ya, Anda bisa masuk langsung dengan Google di halaman login affiliate atau menggunakan email & password. Anda juga dapat mengubah password kapan saja melalui menu Profil & Bank → tab Ganti Password.",
  },
];

export default function AffiliateHelpPage() {
  const [openIdx, setOpenIdx] = useState<number | null>(0);
  const [copiedEmail, setCopiedEmail] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [preview, setPreview] = useState<(typeof PROMO_ASSETS)[number] | null>(null);
  const [refCode, setRefCode] = useState("");

  const supportEmail = "support@provio.co.id";

  useEffect(() => {
    aff<{ partner: AffiliatePartner }>("/me")
      .then((res) => setRefCode(res.partner.referral_code))
      .catch(() => { });
  }, []);

  const inviteLink =
    typeof window !== "undefined" && refCode
      ? `${window.location.origin}/?invite=${encodeURIComponent(refCode)}`
      : "https://provio.co.id";

  function copyEmail() {
    navigator.clipboard?.writeText(supportEmail);
    setCopiedEmail(true);
    setTimeout(() => setCopiedEmail(false), 1800);
  }

  function copyCaption(asset: (typeof PROMO_ASSETS)[number]) {
    navigator.clipboard?.writeText(asset.caption(inviteLink));
    setCopiedId(asset.id);
    setTimeout(() => setCopiedId(null), 1800);
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-900">Pusat Bantuan &amp; Materi Promosi</h1>
        <p className="mt-1 text-sm text-slate-500">
          Panduan program affiliate PROViO, contoh screenshot fitur untuk pemasaran, dan kontak tim support.
        </p>
      </div>

      {/* How it works */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {STEPS.map(({ icon: Icon, title, desc }) => (
          <div
            key={title}
            className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm"
          >
            <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-indigo-50 text-indigo-600">
              <Icon className="h-4 w-4" />
            </div>
            <h2 className="mt-3 text-sm font-semibold text-slate-900">{title}</h2>
            <p className="mt-1 text-xs leading-relaxed text-slate-500">{desc}</p>
          </div>
        ))}
      </div>

      {/* Marketing Kit Screenshots */}
      <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm sm:p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-blue-50 text-blue-700">
              <ImageIcon className="h-4 w-4" />
            </span>
            <div>
              <h2 className="text-sm font-bold text-slate-900">
                Contoh Screenshot untuk Pemasaran
              </h2>
              <p className="text-xs text-slate-500">
                Unduh gambar &amp; salin caption siap pakai (link <span className="font-mono">?invite=</span> otomatis terisi).
              </p>
            </div>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          {PROMO_ASSETS.map((asset) => (
            <div
              key={asset.id}
              className="flex flex-col overflow-hidden rounded-xl border border-slate-200 bg-slate-50/50 transition hover:border-blue-200 hover:shadow-md"
            >
              <button
                type="button"
                onClick={() => setPreview(asset)}
                className={`group relative flex h-64 w-full items-center justify-center overflow-hidden ${asset.portrait
                  ? "bg-gradient-to-br from-[#0B2A6B]/10 via-blue-50 to-indigo-100/70 p-3"
                  : "bg-slate-100"
                  }`}
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={asset.image}
                  alt={asset.title}
                  className={
                    asset.portrait
                      ? "h-full w-auto rounded-xl border border-white/80 shadow-lg transition-transform duration-300 group-hover:scale-[1.03]"
                      : "h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
                  }
                />
                <span className="absolute right-2 top-2 inline-flex items-center gap-1 rounded-lg bg-slate-900/70 px-2 py-1 text-[10px] font-medium text-white opacity-0 backdrop-blur transition group-hover:opacity-100">
                  <Maximize2 className="h-3 w-3" />
                  Perbesar
                </span>
              </button>

              <div className="flex flex-1 flex-col p-3.5">
                <div className="text-[10px] font-bold uppercase tracking-wider text-blue-700">
                  {asset.tag}
                </div>
                <h3 className="mt-1 text-sm font-bold text-slate-900">{asset.title}</h3>
                <p className="mt-1 flex-1 text-xs leading-relaxed text-slate-500">
                  {asset.desc}
                </p>

                <div className="mt-3 grid grid-cols-2 gap-2">
                  <a
                    href={asset.image}
                    download={asset.filename}
                    className="inline-flex items-center justify-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-2 text-[11px] font-semibold text-slate-700 shadow-xs transition hover:bg-slate-100"
                  >
                    <Download className="h-3.5 w-3.5" />
                    Unduh
                  </a>
                  <button
                    type="button"
                    onClick={() => copyCaption(asset)}
                    className="inline-flex items-center justify-center gap-1.5 rounded-lg bg-gradient-to-r from-[#0B2A6B] to-[#1D63DC] px-2.5 py-2 text-[11px] font-semibold text-white shadow-xs transition hover:brightness-110"
                  >
                    {copiedId === asset.id ? (
                      <Check className="h-3.5 w-3.5 text-emerald-300" />
                    ) : (
                      <Copy className="h-3.5 w-3.5" />
                    )}
                    {copiedId === asset.id ? "Disalin!" : "Salin Caption"}
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>

      {/* FAQ Accordion */}
      <div className="rounded-xl border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-100 px-5 py-4">
          <h2 className="text-sm font-semibold text-slate-900">
            Pertanyaan yang Sering Diajukan (FAQ)
          </h2>
        </div>
        <div className="divide-y divide-slate-100">
          {FAQS.map((item, idx) => {
            const isOpen = openIdx === idx;
            return (
              <div key={item.q}>
                <button
                  type="button"
                  onClick={() => setOpenIdx(isOpen ? null : idx)}
                  className="flex w-full items-center justify-between gap-4 px-5 py-4 text-left text-sm font-medium text-slate-900 transition hover:bg-slate-50/60"
                >
                  <span>{item.q}</span>
                  <ChevronDown
                    className={`h-4 w-4 shrink-0 text-slate-400 transition-transform ${isOpen ? "rotate-180 text-indigo-600" : ""
                      }`}
                  />
                </button>
                {isOpen && (
                  <div className="px-5 pb-4 text-sm leading-relaxed text-slate-600">
                    {item.a}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </div>

      {/* Support Card */}
      <div className="rounded-xl border border-indigo-100 bg-indigo-50/70 p-5 sm:p-6">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-start gap-3">
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-600 text-white shadow-sm">
              <MessageCircle className="h-5 w-5" />
            </span>
            <div>
              <h2 className="text-sm font-semibold text-slate-900">Butuh Bantuan Lainnya?</h2>
              <p className="mt-0.5 text-xs text-slate-600">
                Tim support partner PROViO siap membantu kendala akun, tracking referral, atau pencairan komisi.
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={copyEmail}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 shadow-sm transition hover:bg-slate-50"
            >
              {copiedEmail ? (
                <Check className="h-3.5 w-3.5 text-emerald-600" />
              ) : (
                <Copy className="h-3.5 w-3.5" />
              )}
              {copiedEmail ? "Email Disalin" : supportEmail}
            </button>
            <a
              href={`mailto:${supportEmail}?subject=Bantuan%20Affiliate%20Partner%20PROViO`}
              className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition hover:bg-indigo-700"
            >
              <Mail className="h-3.5 w-3.5" />
              Kirim Email
            </a>
          </div>
        </div>
        <div className="mt-4 border-t border-indigo-200/60 pt-3 text-xs text-slate-600">
          Sudah siap? Kembali ke{" "}
          <Link href="/affiliate/dashboard" className="font-semibold text-indigo-700 hover:underline">
            Dashboard
          </Link>{" "}
          atau lengkapi rekening di{" "}
          <Link href="/affiliate/profile" className="font-semibold text-indigo-700 hover:underline">
            Profil &amp; Bank
          </Link>
          .
        </div>
      </div>

      {/* Lightbox Preview Modal */}
      {preview && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4 backdrop-blur-sm"
          onClick={() => setPreview(null)}
        >
          <div
            className="relative w-full max-w-4xl overflow-hidden rounded-2xl border border-white/10 bg-slate-900 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-white/10 px-4 py-3 text-white">
              <div>
                <div className="text-sm font-bold">{preview.title}</div>
                <div className="text-[11px] text-slate-300">{preview.tag}</div>
              </div>
              <button
                type="button"
                onClick={() => setPreview(null)}
                className="rounded-lg p-1.5 text-slate-300 hover:bg-white/10 hover:text-white"
              >
                <X className="h-5 w-5" />
              </button>
            </div>
            <div className="flex max-h-[75vh] items-center justify-center overflow-auto bg-slate-950 p-3">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={preview.image}
                alt={preview.title}
                className={
                  preview.portrait
                    ? "max-h-[72vh] w-auto rounded-xl shadow-2xl"
                    : "w-full rounded-lg"
                }
              />
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-white/10 px-4 py-3">
              <a
                href={preview.image}
                download={preview.filename}
                className="inline-flex items-center gap-1.5 rounded-lg bg-white px-3.5 py-2 text-xs font-semibold text-slate-900 hover:bg-slate-100"
              >
                <Download className="h-3.5 w-3.5" />
                Unduh Gambar
              </a>
              <button
                type="button"
                onClick={() => copyCaption(preview)}
                className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-blue-500"
              >
                {copiedId === preview.id ? (
                  <Check className="h-3.5 w-3.5" />
                ) : (
                  <Copy className="h-3.5 w-3.5" />
                )}
                {copiedId === preview.id ? "Caption Disalin!" : "Salin Caption"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
