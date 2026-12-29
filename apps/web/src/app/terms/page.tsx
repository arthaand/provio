"use client";

import Link from "next/link";
import { ArrowLeft, FileText, Mail, ShieldCheck } from "lucide-react";
import { ProvioAppIcon } from "@/components/brand/provio";

type Block =
  | { type: "p"; text: string }
  | { type: "ul"; items: string[] };

type TermsSection = {
  id: string;
  title: string;
  blocks: Block[];
};

const SECTIONS: TermsSection[] = [
  {
    id: "definisi",
    title: "DEFINISI",
    blocks: [
      {
        type: "ul",
        items: [
          "“PROViO” adalah layanan digital yang menyediakan fitur pengolahan data penjualan, data iklan, data biaya, dashboard analitik, insight performa bisnis, dan rekomendasi untuk membantu Pengguna memahami serta meningkatkan performa bisnis e-commerce.",
          "“Perusahaan” adalah PT MITRADATA SOLUSI CERDAS, sebagai pemilik, pengelola, dan/atau penyelenggara layanan PROViO.",
          "“Pengguna” adalah setiap orang, badan usaha, toko, penjual e-commerce, perwakilan, karyawan, admin, atau pihak yang mendaftar, mengakses, atau menggunakan layanan PROViO.",
          "“Akun” adalah akun yang dibuat oleh Pengguna untuk mengakses dan menggunakan layanan PROViO.",
          "“Data Akun” adalah data yang diberikan Pengguna pada saat pendaftaran atau penggunaan Akun, termasuk nama toko, email, nomor telepon, dan password.",
          "“Data Bisnis” adalah data yang berkaitan dengan kegiatan usaha Pengguna, termasuk data penjualan, data iklan produk, harga COGS produk, biaya operasional, biaya lainnya, dan data lain yang diunggah atau diproses melalui PROViO.",
          "“Data Penjualan” adalah data transaksi, pesanan, produk, penjualan, atau informasi lain yang berkaitan dengan kegiatan penjualan Pengguna pada platform e-commerce.",
          "“Data Iklan” adalah data yang berkaitan dengan promosi, iklan produk, biaya iklan, performa iklan, atau informasi iklan lain yang diunggah atau diproses melalui PROViO.",
          "“Dashboard Analitik” adalah tampilan, laporan, metrik, grafik, tabel, ringkasan, atau hasil pemrosesan data yang ditampilkan oleh PROViO kepada Pengguna.",
          "“Insight” adalah informasi, analisis, atau kesimpulan yang dihasilkan dari pemrosesan data Pengguna untuk membantu Pengguna memahami performa bisnisnya.",
          "“Rekomendasi” adalah saran, arahan, atau masukan berbasis data yang diberikan PROViO kepada Pengguna, termasuk namun tidak terbatas pada saran terkait penjualan, produk, iklan, biaya, harga, margin, atau performa bisnis.",
          "“Paket Langganan” adalah paket layanan PROViO yang dapat dipilih dan dibeli Pengguna secara bulanan, tahunan, atau periode lain yang ditentukan oleh PROViO.",
          "“Kuota Analitik” adalah kuota pemrosesan data yang dibeli atau diberikan kepada Pengguna untuk memproses data analitik berdasarkan jumlah pesanan produk atau ketentuan lain yang berlaku pada PROViO.",
          "“Payment Gateway” adalah penyedia layanan pembayaran yang bekerja sama dengan PROViO untuk memproses pembayaran Pengguna.",
          "“Pihak Ketiga” adalah pihak di luar Perusahaan dan Pengguna yang dapat terlibat dalam penyediaan atau dukungan layanan, termasuk penyedia layanan pembayaran, bank, penyedia hosting, penyedia infrastruktur teknologi, konsultan, auditor, atau pihak lain yang relevan.",
          "“Kebijakan Privasi” adalah kebijakan privasi PROViO yang mengatur pengumpulan, penggunaan, penyimpanan, pengamanan, pengungkapan, penghapusan, dan/atau pemrosesan data Pengguna.",
          "“Hari Kerja” adalah hari Senin sampai Jumat, tidak termasuk hari Sabtu, Minggu, dan hari libur nasional yang berlaku di Indonesia.",
        ],
      },
    ],
  },
  {
    id: "ruang-lingkup",
    title: "RUANG LINGKUP LAYANAN",
    blocks: [
      {
        type: "p",
        text: "PROViO menyediakan layanan digital yang bertujuan membantu Pengguna memperoleh pemahaman atas performa bisnis e-commerce melalui pengolahan Data Penjualan, Data Iklan, harga COGS produk, biaya operasional, biaya lainnya, serta data pendukung yang diunggah atau dimasukkan oleh Pengguna.",
      },
      { type: "p", text: "Layanan PROViO dapat mencakup:" },
      {
        type: "ul",
        items: [
          "pembuatan dan pengelolaan Akun;",
          "pengunggahan Data Penjualan, Data Iklan, COGS produk, dan biaya lainnya;",
          "pemrosesan data untuk menghasilkan Dashboard Analitik;",
          "penyajian Insight performa bisnis;",
          "pemberian Rekomendasi untuk meningkatkan performa bisnis;",
          "pengelolaan Paket Langganan;",
          "pengelolaan Kuota Analitik;",
          "dukungan pelanggan; dan",
          "fitur lain yang dari waktu ke waktu disediakan oleh PROViO.",
        ],
      },
      {
        type: "p",
        text: "Untuk saat ini, PROViO ditujukan terutama bagi penjual e-commerce pada platform Shopee. Di kemudian hari, PROViO dapat mendukung platform lain, termasuk namun tidak terbatas pada TikTok Shop atau platform e-commerce/social commerce lainnya.",
      },
      {
        type: "p",
        text: "Perusahaan berhak menambah, mengubah, membatasi, menangguhkan, atau menghentikan fitur tertentu pada PROViO dengan pemberitahuan yang wajar apabila diperlukan, sepanjang tidak bertentangan dengan ketentuan hukum yang berlaku.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa ketersediaan, kelengkapan, dan performa fitur PROViO dapat bergantung pada data yang diunggah Pengguna, format data, kualitas data, kondisi sistem, serta kebijakan platform e-commerce terkait.",
      },
    ],
  },
  {
    id: "penerimaan",
    title: "PENERIMAAN SYARAT DAN KETENTUAN",
    blocks: [
      {
        type: "p",
        text: "Dengan membuat Akun atau menggunakan layanan PROViO, Pengguna dianggap telah menerima dan menyetujui seluruh ketentuan dalam Syarat dan Ketentuan ini.",
      },
      {
        type: "p",
        text: "Pengguna menyatakan bahwa Pengguna memiliki kapasitas hukum untuk mengikatkan diri pada Syarat dan Ketentuan ini.",
      },
      {
        type: "p",
        text: "Apabila Pengguna menggunakan PROViO untuk dan atas nama badan usaha, toko, perusahaan, atau pihak lain, Pengguna menyatakan dan menjamin bahwa Pengguna memiliki kewenangan yang sah untuk mewakili dan mengikat pihak tersebut pada Syarat dan Ketentuan ini.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab atas seluruh aktivitas yang dilakukan melalui Akun Pengguna, termasuk apabila Akun digunakan oleh karyawan, staf, admin, perwakilan, atau pihak lain yang memperoleh akses dari Pengguna.",
      },
      {
        type: "p",
        text: "Perusahaan berhak menolak pendaftaran, membatasi akses, menangguhkan Akun, atau menghentikan layanan apabila terdapat indikasi bahwa Pengguna tidak memiliki kewenangan yang sah, memberikan informasi palsu, melanggar hukum, atau melanggar Syarat dan Ketentuan ini.",
      },
    ],
  },
  {
    id: "pendaftaran",
    title: "PENDAFTARAN AKUN",
    blocks: [
      {
        type: "p",
        text: "Untuk menggunakan layanan PROViO, Pengguna wajib membuat Akun dengan memberikan informasi yang benar, akurat, lengkap, dan terbaru.",
      },
      {
        type: "p",
        text: "Informasi pendaftaran dapat mencakup nama toko, email, nomor telepon, password, serta informasi lain yang diperlukan untuk penyediaan layanan.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa email dan nomor telepon yang digunakan dalam Akun berada dalam penguasaan dan kendali Pengguna.",
      },
      {
        type: "p",
        text: "Pengguna wajib menjaga kerahasiaan password dan kredensial Akun serta tidak memberikannya kepada pihak yang tidak berwenang.",
      },
      {
        type: "p",
        text: "Setiap aktivitas yang terjadi melalui Akun Pengguna dianggap sebagai aktivitas yang dilakukan oleh Pengguna, kecuali dapat dibuktikan sebaliknya secara sah.",
      },
      {
        type: "p",
        text: "Pengguna wajib segera memberitahukan PROViO apabila mengetahui atau menduga adanya akses tidak sah, penyalahgunaan Akun, kebocoran password, atau pelanggaran keamanan lainnya.",
      },
      {
        type: "p",
        text: "Perusahaan tidak bertanggung jawab atas kerugian yang timbul akibat kelalaian Pengguna dalam menjaga kerahasiaan Akun, password, perangkat, email, nomor telepon, atau akses lainnya.",
      },
    ],
  },
  {
    id: "kewenangan",
    title: "KEWENANGAN DAN TANGGUNG JAWAB PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "Pengguna menyatakan dan menjamin bahwa Pengguna adalah pemilik, pengelola, perwakilan yang sah, atau pihak yang berwenang atas toko, akun e-commerce, dan data yang digunakan dalam layanan PROViO.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa seluruh data, dokumen, file, informasi, dan materi yang diunggah ke PROViO diperoleh, dikelola, dan digunakan secara sah.",
      },
      {
        type: "p",
        text: "Apabila data yang diunggah Pengguna memuat data atau informasi yang berkaitan dengan pembeli, pelanggan toko, penerima barang, atau pihak lain, Pengguna bertanggung jawab untuk memastikan bahwa penggunaan dan pengunggahan data tersebut tidak melanggar hukum, kebijakan platform e-commerce terkait, atau hak pihak ketiga.",
      },
      {
        type: "p",
        text: "Pengguna wajib menggunakan PROViO secara bertanggung jawab, wajar, dan sesuai dengan tujuan layanan.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab atas keputusan bisnis, strategi iklan, pengelolaan harga, pengelolaan biaya, pengelolaan stok, promosi, dan tindakan lain yang diambil berdasarkan Dashboard Analitik, Insight, atau Rekomendasi yang diberikan oleh PROViO.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa PROViO hanya menyediakan alat bantu analitik dan rekomendasi, bukan pengambil keputusan bisnis atas nama Pengguna.",
      },
    ],
  },
  {
    id: "data-diunggah",
    title: "DATA YANG DIUNGGAH OLEH PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "Pengguna dapat mengunggah atau memasukkan Data Penjualan, Data Iklan, harga COGS produk, biaya operasional, biaya lainnya, dan data pendukung lain yang diperlukan untuk penggunaan layanan PROViO.",
      },
      { type: "p", text: "Pengguna wajib memastikan bahwa data yang diunggah:" },
      {
        type: "ul",
        items: [
          "benar, akurat, lengkap, dan sesuai format yang ditentukan;",
          "tidak melanggar hak pihak ketiga;",
          "tidak diperoleh secara melawan hukum;",
          "tidak mengandung malware, virus, atau kode berbahaya;",
          "tidak memuat data yang dilarang oleh hukum; dan",
          "tidak bertentangan dengan kebijakan platform e-commerce atau layanan pihak ketiga terkait.",
        ],
      },
      {
        type: "p",
        text: "PROViO berhak menolak, menghapus, membatasi pemrosesan, atau meminta Pengguna memperbaiki data yang tidak sesuai format, tidak lengkap, tidak relevan, mencurigakan, atau berpotensi melanggar hukum.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa hasil analitik dan rekomendasi sangat bergantung pada kualitas, akurasi, kelengkapan, dan pembaruan data yang diunggah oleh Pengguna.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas ketidakakuratan Dashboard Analitik, Insight, atau Rekomendasi yang disebabkan oleh data yang tidak benar, tidak lengkap, tidak akurat, terlambat diperbarui, atau tidak sesuai format.",
      },
    ],
  },
  {
    id: "paket-kuota",
    title: "PAKET LANGGANAN DAN KUOTA ANALITIK",
    blocks: [
      {
        type: "p",
        text: "Layanan PROViO disediakan berdasarkan Paket Langganan yang dapat dipilih oleh Pengguna sesuai fitur, periode, dan ketentuan harga yang berlaku.",
      },
      {
        type: "p",
        text: "Paket Langganan dapat tersedia dalam bentuk langganan bulanan, tahunan, atau periode lain yang ditentukan oleh PROViO.",
      },
      {
        type: "p",
        text: "Selain Paket Langganan, Pengguna dapat membeli Kuota Analitik yang digunakan khusus untuk pemrosesan data berdasarkan jumlah pesanan produk atau ketentuan pemrosesan lain yang berlaku pada PROViO. Kuota Analitik tidak menentukan akses Pengguna terhadap fitur dalam Paket Langganan.",
      },
      {
        type: "p",
        text: "Fitur, batas penggunaan, kapasitas, periode akses, dan harga setiap Paket Langganan dapat berbeda sesuai dengan paket yang dipilih oleh Pengguna.",
      },
      {
        type: "p",
        text: "PROViO berhak mengubah, menambah, menghentikan, atau menyesuaikan Paket Langganan, harga, fitur, atau Kuota Analitik dengan pemberitahuan melalui media yang dianggap sesuai.",
      },
      {
        type: "p",
        text: "Perubahan harga atau paket tidak berlaku surut terhadap transaksi yang telah berhasil dilakukan, kecuali ditentukan lain atau disetujui oleh Pengguna.",
      },
      {
        type: "p",
        text: "Apabila terdapat masa uji coba, promosi, diskon, atau penawaran khusus, ketentuan khusus tersebut hanya berlaku sesuai periode, syarat, dan batasan yang ditentukan oleh PROViO.",
      },
      {
        type: "p",
        text: "Kuota Analitik tidak memiliki masa kedaluwarsa, kecuali ditentukan lain secara tegas oleh PROViO. Ketentuan teknis mengenai penggunaan Kuota Analitik, sisa Kuota Analitik, dan jumlah Kuota Analitik yang dibutuhkan untuk pemrosesan data mengikuti informasi yang ditampilkan pada halaman pembelian, dashboard, invoice, atau pemberitahuan resmi PROViO.",
      },
      {
        type: "p",
        text: "Kuota Analitik yang telah digunakan untuk pemrosesan data tidak dapat dikembalikan, diuangkan, atau dialihkan kepada pihak lain.",
      },
    ],
  },
  {
    id: "pembayaran",
    title: "PEMBAYARAN",
    blocks: [
      {
        type: "p",
        text: "Pengguna wajib membayar biaya Paket Langganan, Kuota Analitik, atau biaya lain yang berlaku sesuai pilihan Pengguna pada saat transaksi.",
      },
      {
        type: "p",
        text: "Pembayaran dapat dilakukan melalui metode pembayaran yang tersedia pada PROViO, termasuk melalui penyedia layanan pembayaran atau payment gateway yang bekerja sama dengan PROViO.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa informasi pembayaran yang diberikan adalah benar, sah, dan dapat digunakan.",
      },
      {
        type: "p",
        text: "Transaksi dianggap berhasil apabila pembayaran telah dikonfirmasi oleh sistem pembayaran, payment gateway, bank, atau pihak terkait lainnya.",
      },
      {
        type: "p",
        text: "Keterlambatan, kegagalan, penolakan, pembatalan, atau gangguan transaksi pembayaran yang disebabkan oleh bank, payment gateway, penyedia layanan pembayaran, jaringan, atau pihak ketiga lainnya berada di luar tanggung jawab PROViO, sepanjang bukan disebabkan oleh kesalahan langsung PROViO.",
      },
      {
        type: "p",
        text: "PROViO berhak menunda aktivasi layanan, membatasi fitur, menangguhkan Akun, atau menghentikan akses terhadap layanan apabila pembayaran belum berhasil, gagal, dibatalkan, dikembalikan, atau terindikasi tidak sah.",
      },
      {
        type: "p",
        text: "Seluruh biaya yang dibayarkan kepada PROViO belum termasuk pajak, biaya administrasi, biaya bank, biaya payment gateway, atau biaya lain, kecuali dinyatakan lain pada halaman pembayaran atau invoice.",
      },
      {
        type: "p",
        text: "Apabila terdapat kewajiban pajak sesuai peraturan perundang-undangan yang berlaku, pajak tersebut akan dikenakan sesuai ketentuan yang berlaku.",
      },
    ],
  },
  {
    id: "refund",
    title: "KEBIJAKAN PENGEMBALIAN DANA",
    blocks: [
      {
        type: "p",
        text: "Pengguna dapat mengajukan permohonan pengembalian dana untuk Paket Langganan bulanan atau tahunan paling lambat dalam waktu 24 (dua puluh empat) jam sejak transaksi berhasil dilakukan.",
      },
      {
        type: "p",
        text: "Pengembalian dana secara penuh hanya dapat diproses apabila layanan mengalami kendala teknis yang mengakibatkan layanan tidak dapat digunakan, dan PROViO tidak berhasil memberikan solusi dalam waktu 7 (tujuh) hari sejak laporan diterima oleh PROViO.",
      },
      {
        type: "p",
        text: "Permohonan pengembalian dana wajib diajukan dalam periode yang ditentukan. Setelah melewati batas waktu tersebut, permohonan pengembalian dana tidak dapat diproses.",
      },
      {
        type: "p",
        text: "Pengajuan pengembalian dana dilakukan dengan menghubungi email resmi PROViO dan menyampaikan informasi berikut:",
      },
      {
        type: "ul",
        items: [
          "nama lengkap;",
          "nomor telepon atau WhatsApp;",
          "email yang terdaftar pada Akun;",
          "informasi transaksi;",
          "alasan pengajuan pengembalian dana; dan",
          "informasi atau dokumen pendukung yang relevan.",
        ],
      },
      {
        type: "p",
        text: "Setelah permohonan diterima, PROViO akan melakukan verifikasi atas permohonan pengembalian dana tersebut.",
      },
      {
        type: "p",
        text: "Apabila permohonan disetujui, proses pengembalian dana akan dilakukan paling lambat 30 (tiga puluh) Hari Kerja sejak permohonan disetujui.",
      },
      {
        type: "p",
        text: "Pengembalian dana yang disetujui akan dikembalikan ke metode pembayaran asli yang digunakan pada saat pembelian, kecuali ditentukan lain oleh PROViO.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas keterlambatan pengembalian dana yang disebabkan oleh bank, payment gateway, penyedia layanan pembayaran, atau pihak ketiga lainnya.",
      },
      {
        type: "p",
        text: "Kuota Analitik yang telah digunakan untuk memproses data tidak dapat dikembalikan atau diuangkan, kecuali terdapat kesalahan teknis yang terbukti disebabkan oleh PROViO dan menyebabkan kuota terpakai tanpa hasil pemrosesan yang wajar.",
      },
      {
        type: "p",
        text: "PROViO berhak menolak permohonan pengembalian dana apabila ditemukan penyalahgunaan layanan, pelanggaran Syarat dan Ketentuan, informasi yang tidak benar, atau alasan lain yang sah menurut PROViO dan ketentuan hukum yang berlaku.",
      },
    ],
  },
  {
    id: "larangan",
    title: "PENGGUNAAN LAYANAN YANG DILARANG",
    blocks: [
      {
        type: "p",
        text: "Pengguna dilarang menggunakan PROViO untuk tujuan yang melanggar hukum, merugikan pihak lain, mengganggu sistem, atau bertentangan dengan Syarat dan Ketentuan ini.",
      },
      { type: "p", text: "Pengguna dilarang:" },
      {
        type: "ul",
        items: [
          "memberikan informasi palsu, menyesatkan, tidak akurat, atau tidak lengkap;",
          "menggunakan Akun milik pihak lain tanpa izin;",
          "membagikan akses Akun kepada pihak yang tidak berwenang;",
          "mengunggah data yang diperoleh secara tidak sah;",
          "mengunggah data yang melanggar hak privasi, hak kekayaan intelektual, rahasia dagang, atau hak pihak ketiga;",
          "mengunggah file yang mengandung virus, malware, ransomware, spyware, atau kode berbahaya lainnya;",
          "mencoba membobol, menguji kerentanan, mengganggu, merusak, menonaktifkan, atau membebani sistem PROViO secara tidak wajar;",
          "melakukan scraping, crawling, reverse engineering, decompiling, disassembling, atau tindakan sejenis terhadap sistem, kode, algoritma, atau fitur PROViO, kecuali diperbolehkan secara tegas oleh hukum;",
          "menggunakan layanan untuk menyalin, meniru, atau mengembangkan produk yang bersaing dengan PROViO secara tidak sah;",
          "menjual kembali, menyewakan, mengalihkan, atau memberikan akses layanan kepada pihak ketiga tanpa persetujuan tertulis dari PROViO;",
          "menggunakan hasil analitik atau rekomendasi PROViO untuk menyesatkan konsumen, investor, mitra, atau pihak lain;",
          "melakukan tindakan yang dapat merusak reputasi, keamanan, atau operasional PROViO; dan/atau",
          "melakukan tindakan lain yang dilarang oleh hukum atau kebijakan PROViO.",
        ],
      },
      {
        type: "p",
        text: "Apabila Pengguna melanggar ketentuan ini, PROViO berhak menolak pemrosesan data, membatasi fitur, menangguhkan Akun, menghentikan layanan, menghapus data tertentu, menolak refund, atau mengambil tindakan hukum yang diperlukan.",
      },
    ],
  },
  {
    id: "dashboard-insight",
    title: "DASHBOARD ANALITIK, INSIGHT, DAN REKOMENDASI",
    blocks: [
      {
        type: "p",
        text: "Dashboard Analitik, Insight, dan Rekomendasi yang disediakan oleh PROViO merupakan alat bantu untuk membantu Pengguna memahami performa bisnis berdasarkan data yang diunggah atau disediakan oleh Pengguna.",
      },
      {
        type: "p",
        text: "Rekomendasi yang diberikan PROViO bersifat saran dan tidak bersifat mengikat.",
      },
      {
        type: "p",
        text: "PROViO tidak secara otomatis menjalankan tindakan bisnis apa pun atas nama Pengguna, termasuk mengubah harga, mengatur anggaran iklan, menghentikan iklan, menjalankan iklan, mengubah stok, atau mengambil keputusan bisnis lainnya.",
      },
      {
        type: "p",
        text: "Pengguna tetap bertanggung jawab penuh untuk meninjau, menilai, memverifikasi, dan memutuskan apakah akan menggunakan atau mengabaikan setiap Dashboard Analitik, Insight, atau Rekomendasi yang diberikan oleh PROViO.",
      },
      {
        type: "p",
        text: "Hasil analitik dan rekomendasi dapat dipengaruhi oleh banyak faktor, termasuk kualitas data, perubahan pasar, kebijakan platform e-commerce, perilaku konsumen, biaya iklan, persaingan, algoritma platform, kondisi ekonomi, dan faktor lain di luar kendali PROViO.",
      },
      {
        type: "p",
        text: "PROViO tidak menjamin bahwa penggunaan layanan akan meningkatkan omzet, profit, margin, konversi, peringkat produk, performa iklan, traffic, penjualan, atau hasil bisnis lainnya.",
      },
      {
        type: "p",
        text: "Setiap testimonial, studi kasus, contoh hasil, simulasi, atau ilustrasi yang ditampilkan oleh PROViO hanya merupakan contoh dan tidak boleh dianggap sebagai jaminan hasil yang sama bagi Pengguna.",
      },
    ],
  },
  {
    id: "ketersediaan",
    title: "KETERSEDIAAN DAN PERUBAHAN LAYANAN",
    blocks: [
      {
        type: "p",
        text: "PROViO akan berupaya secara wajar untuk menyediakan layanan secara aman, stabil, dan dapat digunakan.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa layanan dapat sewaktu-waktu tidak tersedia, terganggu, atau terbatas karena pemeliharaan sistem, pembaruan fitur, gangguan jaringan, kegagalan server, kendala penyedia layanan pihak ketiga, force majeure, atau sebab lain di luar kendali wajar PROViO.",
      },
      {
        type: "p",
        text: "PROViO dapat melakukan pemeliharaan, perbaikan, pembaruan, atau perubahan sistem dari waktu ke waktu.",
      },
      {
        type: "p",
        text: "Apabila memungkinkan, PROViO dapat memberikan pemberitahuan terlebih dahulu atas pemeliharaan yang berpotensi memengaruhi penggunaan layanan secara material.",
      },
      {
        type: "p",
        text: "PROViO tidak menjamin bahwa layanan akan selalu tersedia tanpa gangguan, tanpa kesalahan, bebas dari bug, atau selalu kompatibel dengan seluruh perangkat, browser, sistem operasi, atau format data yang digunakan Pengguna.",
      },
    ],
  },
  {
    id: "hki",
    title: "HAK KEKAYAAN INTELEKTUAL",
    blocks: [
      {
        type: "p",
        text: "Seluruh hak atas PROViO, termasuk nama, merek, logo, desain, tampilan, sistem, perangkat lunak, kode, database, dokumentasi, fitur, proses, metode, algoritma, model analitik, struktur dashboard, konten, dan elemen lain pada layanan adalah milik Perusahaan atau pemberi lisensi yang sah.",
      },
      {
        type: "p",
        text: "Tidak ada ketentuan dalam Syarat dan Ketentuan ini yang dapat ditafsirkan sebagai pengalihan hak kekayaan intelektual milik Perusahaan kepada Pengguna.",
      },
      {
        type: "p",
        text: "Pengguna diberikan hak terbatas, tidak eksklusif, tidak dapat dialihkan, dan dapat dicabut untuk menggunakan PROViO sesuai Syarat dan Ketentuan ini selama Akun Pengguna aktif dan Pengguna memenuhi kewajiban pembayaran yang berlaku.",
      },
      {
        type: "p",
        text: "Pengguna dilarang menyalin, memodifikasi, mendistribusikan, menjual, menyewakan, mengalihkan, mempublikasikan, membuat karya turunan, atau menggunakan bagian mana pun dari PROViO tanpa persetujuan tertulis dari Perusahaan, kecuali secara tegas diperbolehkan dalam Syarat dan Ketentuan ini.",
      },
      {
        type: "p",
        text: "Data Bisnis yang diunggah oleh Pengguna tetap menjadi milik Pengguna atau pihak yang berhak atas data tersebut.",
      },
      {
        type: "p",
        text: "Dengan mengunggah Data Bisnis ke PROViO, Pengguna memberikan hak kepada PROViO untuk menggunakan, menyimpan, memproses, menganalisis, menampilkan, dan mengolah data tersebut sepanjang diperlukan untuk menyediakan layanan, Dashboard Analitik, Insight, Rekomendasi, dukungan pelanggan, keamanan layanan, pengembangan layanan, dan tujuan lain yang diatur dalam Syarat dan Ketentuan serta Kebijakan Privasi.",
      },
    ],
  },
  {
    id: "privasi",
    title: "PERLINDUNGAN DATA DAN PRIVASI",
    blocks: [
      {
        type: "p",
        text: "Pemrosesan data Pengguna oleh PROViO diatur lebih lanjut dalam Kebijakan Privasi PROViO.",
      },
      {
        type: "p",
        text: "Dengan menggunakan layanan PROViO, Pengguna menyatakan telah membaca dan menyetujui Kebijakan Privasi PROViO.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa penggunaan layanan melibatkan pemrosesan Data Akun, Data Bisnis, Data Penjualan, Data Iklan, harga COGS produk, biaya, dan data lain yang diperlukan untuk penyediaan layanan.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa data yang diunggah ke PROViO dapat diproses secara sah sesuai ketentuan hukum, kebijakan platform e-commerce terkait, dan hak pihak ketiga.",
      },
      {
        type: "p",
        text: "Apabila terjadi pertentangan antara Syarat dan Ketentuan ini dengan Kebijakan Privasi mengenai pemrosesan data pribadi, maka ketentuan dalam Kebijakan Privasi berlaku sepanjang berkaitan khusus dengan pemrosesan data pribadi.",
      },
    ],
  },
  {
    id: "pihak-ketiga",
    title: "LAYANAN DAN TAUTAN PIHAK KETIGA",
    blocks: [
      {
        type: "p",
        text: "Layanan PROViO dapat melibatkan atau merujuk pada layanan pihak ketiga, termasuk platform e-commerce, penyedia layanan pembayaran, bank, penyedia hosting, penyedia infrastruktur teknologi, atau layanan pendukung lainnya.",
      },
      {
        type: "p",
        text: "PROViO tidak mengendalikan kebijakan, sistem, keamanan, ketersediaan, perubahan, atau tindakan pihak ketiga yang berada di luar kendali PROViO.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk mematuhi syarat dan ketentuan serta kebijakan privasi pihak ketiga yang digunakan atau terkait dengan penggunaan layanan PROViO.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas gangguan, kerugian, perubahan data, pembatasan akses, biaya, klaim, atau konsekuensi lain yang timbul dari penggunaan layanan pihak ketiga, sepanjang bukan disebabkan oleh kesalahan langsung PROViO.",
      },
      {
        type: "p",
        text: "Tautan atau rujukan ke layanan pihak ketiga tidak dapat ditafsirkan sebagai dukungan, jaminan, afiliasi, atau tanggung jawab PROViO atas layanan pihak ketiga tersebut.",
      },
    ],
  },
  {
    id: "penghentian",
    title: "PENANGGUHAN DAN PENGHENTIAN AKUN",
    blocks: [
      {
        type: "p",
        text: "Pengguna dapat mengajukan penghapusan Akun melalui fitur pengaturan akun atau mekanisme lain yang disediakan oleh PROViO.",
      },
      {
        type: "p",
        text: "Apabila Pengguna mengajukan penghapusan Akun pada saat masih memiliki Paket Langganan aktif dan/atau Kuota Analitik yang belum digunakan, Pengguna memahami dan menyetujui bahwa penghapusan Akun dapat mengakibatkan berakhirnya akses terhadap layanan, Paket Langganan, Kuota Analitik, data, Dashboard Analitik, Insight, dan hasil pemrosesan yang terdapat dalam Akun tersebut.",
      },
      {
        type: "p",
        text: "Paket Langganan yang masih aktif dan/atau Kuota Analitik yang belum digunakan tidak dapat diuangkan, dikembalikan, atau dialihkan kepada pihak lain akibat penghapusan Akun atas permintaan Pengguna, kecuali ditentukan lain oleh PROViO atau diwajibkan berdasarkan ketentuan hukum yang berlaku.",
      },
      {
        type: "p",
        text: "Sebelum mengajukan penghapusan Akun, Pengguna disarankan untuk mengunduh atau menyimpan terlebih dahulu data, laporan, atau hasil analitik yang masih diperlukan. Setelah Akun dihapus, PROViO tidak menjamin bahwa data, laporan, atau hasil analitik tersebut masih dapat diakses atau dipulihkan.",
      },
      {
        type: "p",
        text: "PROViO berhak menangguhkan, membatasi, atau menghentikan Akun Pengguna apabila:",
      },
      {
        type: "ul",
        items: [
          "Pengguna melanggar Syarat dan Ketentuan ini;",
          "Pengguna melanggar Kebijakan Privasi atau kebijakan lain yang berlaku pada PROViO;",
          "terdapat indikasi penyalahgunaan Akun;",
          "terdapat indikasi pelanggaran hukum atau hak pihak ketiga;",
          "pembayaran gagal, dibatalkan, tidak sah, atau tidak diselesaikan;",
          "Pengguna mengunggah data yang berbahaya, ilegal, atau melanggar hak pihak lain;",
          "Pengguna melakukan tindakan yang mengganggu keamanan, stabilitas, atau operasional layanan;",
          "diminta oleh otoritas yang berwenang; dan/atau",
          "terdapat alasan lain yang sah untuk melindungi PROViO, Pengguna lain, Pihak Ketiga, atau kepatuhan hukum.",
        ],
      },
      {
        type: "p",
        text: "Penangguhan atau penghentian Akun tidak menghapus kewajiban Pengguna yang telah timbul sebelum tanggal penangguhan atau penghentian, termasuk kewajiban pembayaran, ganti rugi, atau tanggung jawab hukum lainnya.",
      },
      {
        type: "p",
        text: "Setelah Akun dihentikan atau dihapus, akses Pengguna terhadap layanan, Dashboard Analitik, data, hasil pemrosesan, dan fitur tertentu dapat berakhir.",
      },
      {
        type: "p",
        text: "Ketentuan mengenai penyimpanan, penghapusan, atau anonimisasi data setelah penghentian atau penghapusan Akun tunduk pada Kebijakan Privasi PROViO dan ketentuan hukum yang berlaku.",
      },
    ],
  },
  {
    id: "penolakan-jaminan",
    title: "PENOLAKAN JAMINAN",
    blocks: [
      {
        type: "p",
        text: "Sejauh diperbolehkan oleh hukum yang berlaku, PROViO disediakan “sebagaimana adanya” dan “sebagaimana tersedia”.",
      },
      {
        type: "p",
        text: "PROViO tidak memberikan pernyataan atau jaminan apa pun, baik tersurat maupun tersirat, mengenai:",
      },
      {
        type: "ul",
        items: [
          "kesesuaian layanan untuk tujuan tertentu;",
          "ketersediaan layanan tanpa gangguan;",
          "ketiadaan kesalahan, bug, virus, atau komponen berbahaya;",
          "keakuratan, kelengkapan, atau keberhasilan hasil analitik;",
          "peningkatan omzet, profit, penjualan, peringkat produk, atau performa iklan;",
          "kompatibilitas dengan seluruh perangkat, sistem, browser, format file, atau platform pihak ketiga; dan/atau",
          "keberlanjutan dukungan atas fitur atau integrasi tertentu.",
        ],
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas ketidakakuratan, kesalahan, ketidaklengkapan, atau keterlambatan hasil analitik yang disebabkan oleh data yang tidak akurat, tidak lengkap, tidak terbaru, tidak sesuai format, atau berasal dari sumber pihak ketiga.",
      },
      {
        type: "p",
        text: "Tidak ada informasi, saran, materi, atau komunikasi yang diberikan oleh PROViO yang dapat dianggap sebagai jaminan hasil bisnis tertentu.",
      },
    ],
  },
  {
    id: "batasan-tanggung-jawab",
    title: "BATASAN TANGGUNG JAWAB",
    blocks: [
      {
        type: "p",
        text: "Sejauh diperbolehkan oleh hukum yang berlaku, PROViO, Perusahaan, direksi, komisaris, pemegang saham, karyawan, afiliasi, agen, mitra, penyedia layanan, dan perwakilannya tidak bertanggung jawab atas kerugian tidak langsung, insidental, khusus, konsekuensial, kehilangan keuntungan, kehilangan pendapatan, kehilangan peluang bisnis, kehilangan data, gangguan usaha, biaya pengganti layanan, atau kerugian lain yang timbul dari atau sehubungan dengan penggunaan layanan PROViO.",
      },
      { type: "p", text: "PROViO tidak bertanggung jawab atas kerugian yang timbul akibat:" },
      {
        type: "ul",
        items: [
          "kesalahan, ketidakakuratan, atau ketidaklengkapan data yang diunggah Pengguna;",
          "keputusan bisnis Pengguna berdasarkan Dashboard Analitik, Insight, atau Rekomendasi;",
          "perubahan kebijakan atau sistem platform e-commerce pihak ketiga;",
          "gangguan jaringan, server, payment gateway, bank, atau penyedia layanan pihak ketiga;",
          "kelalaian Pengguna dalam menjaga Akun dan password;",
          "penggunaan layanan yang melanggar Syarat dan Ketentuan ini;",
          "force majeure; dan/atau",
          "hal lain yang berada di luar kendali wajar PROViO.",
        ],
      },
      {
        type: "p",
        text: "Dalam hal terdapat tanggung jawab PROViO yang tidak dapat dikecualikan berdasarkan hukum yang berlaku, tanggung jawab PROViO dibatasi sebesar jumlah biaya yang secara nyata telah dibayarkan oleh Pengguna kepada PROViO untuk layanan terkait dalam 1 (satu) bulan terakhir sebelum timbulnya klaim, sepanjang pembatasan tersebut diperbolehkan oleh hukum.",
      },
      {
        type: "p",
        text: "Tidak ada ketentuan dalam Syarat dan Ketentuan ini yang dimaksudkan untuk membatasi tanggung jawab yang tidak dapat dibatasi berdasarkan hukum yang berlaku.",
      },
    ],
  },
  {
    id: "ganti-rugi",
    title: "GANTI RUGI OLEH PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "Pengguna setuju untuk membebaskan, membela, mengganti rugi, dan menjaga PROViO, PT MITRADATA SOLUSI CERDAS, direksi, komisaris, pemegang saham, karyawan, afiliasi, agen, mitra, penyedia layanan, dan perwakilannya dari dan terhadap setiap klaim, tuntutan, gugatan, kerugian, tanggung jawab, denda, penalti, biaya, atau pengeluaran, termasuk biaya jasa hukum yang wajar, yang timbul dari atau sehubungan dengan:",
      },
      {
        type: "ul",
        items: [
          "penggunaan layanan PROViO oleh Pengguna;",
          "pelanggaran Pengguna terhadap Syarat dan Ketentuan ini;",
          "pelanggaran Pengguna terhadap Kebijakan Privasi atau kebijakan lain yang berlaku pada PROViO;",
          "pelanggaran Pengguna terhadap hukum atau hak pihak ketiga;",
          "data, dokumen, file, materi, atau informasi yang diunggah, dimasukkan, atau diproses oleh Pengguna melalui PROViO;",
          "penggunaan data yang tidak sah atau tidak sesuai dengan kebijakan platform e-commerce terkait;",
          "klaim dari pembeli, pelanggan toko, mitra, platform e-commerce, penyedia layanan, atau pihak ketiga lain akibat tindakan atau kelalaian Pengguna;",
          "keputusan bisnis, strategi iklan, pengelolaan harga, pengelolaan biaya, pengelolaan stok, atau tindakan lain yang diambil Pengguna berdasarkan Dashboard Analitik, Insight, atau Rekomendasi PROViO;",
          "penyalahgunaan Akun, kelalaian, atau tindakan tidak sah yang dilakukan melalui Akun Pengguna; dan/atau",
          "pelanggaran terhadap hak kekayaan intelektual, kerahasiaan, privasi, atau hak lain milik pihak ketiga.",
        ],
      },
      {
        type: "p",
        text: "Kewajiban ganti rugi tetap berlaku meskipun Akun Pengguna telah ditangguhkan, dihentikan, dihapus, atau Pengguna berhenti menggunakan layanan PROViO.",
      },
      {
        type: "p",
        text: "PROViO berhak mengambil alih pembelaan dan pengendalian atas perkara yang wajib diganti rugi oleh Pengguna, dan Pengguna wajib memberikan kerja sama yang wajar dalam proses tersebut.",
      },
    ],
  },
  {
    id: "force-majeure",
    title: "FORCE MAJEURE",
    blocks: [
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas keterlambatan, kegagalan, gangguan, atau tidak terlaksananya kewajiban yang disebabkan oleh kejadian di luar kendali wajar PROViO.",
      },
      {
        type: "p",
        text: "Keadaan force majeure dapat mencakup bencana alam, kebakaran, banjir, gempa bumi, wabah, pandemi, perang, kerusuhan, tindakan pemerintah, perubahan peraturan, gangguan listrik, gangguan jaringan internet, serangan siber berskala besar, gangguan penyedia layanan pihak ketiga, kegagalan sistem pembayaran, atau kejadian lain yang berada di luar kendali wajar PROViO.",
      },
      {
        type: "p",
        text: "Dalam keadaan force majeure, PROViO akan berupaya secara wajar untuk memulihkan layanan atau melaksanakan kewajiban yang terdampak sepanjang memungkinkan.",
      },
    ],
  },
  {
    id: "perubahan",
    title: "PERUBAHAN SYARAT DAN KETENTUAN",
    blocks: [
      {
        type: "p",
        text: "PROViO berhak mengubah, memperbarui, menambah, atau menghapus sebagian ketentuan dalam Syarat dan Ketentuan ini dari waktu ke waktu.",
      },
      {
        type: "p",
        text: "Perubahan dapat dilakukan untuk menyesuaikan dengan perkembangan layanan, fitur, model bisnis, teknologi, kebutuhan operasional, atau perubahan peraturan perundang-undangan.",
      },
      {
        type: "p",
        text: "Perubahan Syarat dan Ketentuan berlaku sejak tanggal pembaruan atau tanggal lain yang ditentukan oleh PROViO.",
      },
      {
        type: "p",
        text: "PROViO dapat memberitahukan perubahan material melalui situs, aplikasi, email, dashboard, atau media lain yang dianggap sesuai.",
      },
      {
        type: "p",
        text: "Penggunaan layanan secara berkelanjutan setelah perubahan berlaku dianggap sebagai persetujuan Pengguna terhadap perubahan tersebut.",
      },
      {
        type: "p",
        text: "Apabila Pengguna tidak menyetujui perubahan Syarat dan Ketentuan, Pengguna dapat berhenti menggunakan layanan PROViO dan/atau mengajukan penghapusan Akun sesuai prosedur yang berlaku.",
      },
    ],
  },
  {
    id: "komunikasi",
    title: "KOMUNIKASI DAN PEMBERITAHUAN",
    blocks: [
      {
        type: "p",
        text: "PROViO dapat menyampaikan pemberitahuan kepada Pengguna melalui email, dashboard, situs, aplikasi, pesan dalam sistem, atau media komunikasi lain yang disediakan oleh Pengguna.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa email, nomor telepon, dan informasi kontak yang terdaftar pada Akun selalu benar dan aktif.",
      },
      {
        type: "p",
        text: "Pemberitahuan dianggap telah diterima oleh Pengguna apabila telah dikirimkan ke kontak yang terdaftar, ditampilkan pada dashboard, atau diumumkan melalui media resmi PROViO.",
      },
      {
        type: "p",
        text: "Pengguna dapat menghubungi PROViO melalui email resmi hello@provio.co.id untuk pertanyaan, permintaan, keluhan, atau dukungan layanan.",
      },
    ],
  },
  {
    id: "hukum",
    title: "HUKUM YANG BERLAKU",
    blocks: [
      {
        type: "p",
        text: "Syarat dan Ketentuan ini diatur dan ditafsirkan berdasarkan hukum Negara Republik Indonesia.",
      },
      {
        type: "p",
        text: "Penggunaan layanan PROViO wajib dilakukan dengan memperhatikan peraturan perundang-undangan yang berlaku di Indonesia, termasuk ketentuan mengenai informasi dan transaksi elektronik, penyelenggaraan sistem elektronik, pelindungan data pribadi, dan ketentuan hukum lain yang relevan.",
      },
    ],
  },
  {
    id: "sengketa",
    title: "PENYELESAIAN SENGKETA",
    blocks: [
      {
        type: "p",
        text: "Setiap perselisihan, sengketa, klaim, atau perbedaan pendapat yang timbul dari atau sehubungan dengan Syarat dan Ketentuan ini atau penggunaan layanan PROViO akan diselesaikan terlebih dahulu secara musyawarah untuk mufakat.",
      },
      {
        type: "p",
        text: "Pengguna wajib terlebih dahulu menghubungi PROViO melalui email resmi hello@provio.co.id dengan menjelaskan pokok sengketa dan dokumen pendukung yang relevan.",
      },
      {
        type: "p",
        text: "Para pihak akan berupaya menyelesaikan sengketa secara musyawarah dalam jangka waktu 30 (tiga puluh) Hari Kerja sejak keluhan atau pemberitahuan sengketa diterima secara lengkap.",
      },
      {
        type: "p",
        text: "Apabila sengketa tidak dapat diselesaikan secara musyawarah dalam jangka waktu tersebut, para pihak sepakat untuk menyelesaikan sengketa melalui Pengadilan Negeri Jakarta Barat, tanpa mengurangi hak PROViO untuk mengajukan gugatan atau upaya hukum lain di pengadilan atau forum lain yang berwenang berdasarkan ketentuan hukum yang berlaku.",
      },
    ],
  },
  {
    id: "keterpisahan",
    title: "KETERPISAHAN KETENTUAN",
    blocks: [
      {
        type: "p",
        text: "Apabila salah satu ketentuan dalam Syarat dan Ketentuan ini dinyatakan tidak sah, tidak berlaku, atau tidak dapat dilaksanakan berdasarkan hukum yang berlaku, ketentuan lainnya tetap berlaku dan mengikat.",
      },
      {
        type: "p",
        text: "Ketentuan yang tidak sah, tidak berlaku, atau tidak dapat dilaksanakan tersebut akan ditafsirkan atau diganti dengan ketentuan yang sah dan paling mendekati maksud awal para pihak.",
      },
    ],
  },
  {
    id: "pengalihan",
    title: "PENGALIHAN",
    blocks: [
      {
        type: "p",
        text: "Pengguna tidak dapat mengalihkan hak atau kewajibannya berdasarkan Syarat dan Ketentuan ini kepada pihak lain tanpa persetujuan tertulis dari PROViO.",
      },
      {
        type: "p",
        text: "PROViO dapat mengalihkan hak atau kewajibannya berdasarkan Syarat dan Ketentuan ini kepada afiliasi, penerus usaha, pihak yang memperoleh aset atau bisnis PROViO, atau pihak lain sepanjang sesuai dengan ketentuan hukum yang berlaku.",
      },
    ],
  },
  {
    id: "keseluruhan",
    title: "KESELURUHAN PERJANJIAN",
    blocks: [
      {
        type: "p",
        text: "Syarat dan Ketentuan ini, bersama dengan Kebijakan Privasi, kebijakan tambahan, halaman harga, invoice, dan ketentuan khusus lain yang diberitahukan oleh PROViO, merupakan keseluruhan perjanjian antara Pengguna dan PROViO mengenai penggunaan layanan.",
      },
      {
        type: "p",
        text: "Apabila terdapat perbedaan antara Syarat dan Ketentuan ini dengan ketentuan khusus pada halaman pembelian, invoice, atau perjanjian tertulis terpisah, maka ketentuan khusus tersebut berlaku sepanjang secara tegas mengatur hal yang berbeda.",
      },
    ],
  },
  {
    id: "penutup",
    title: "PENUTUP",
    blocks: [
      {
        type: "p",
        text: "Dengan menggunakan layanan PROViO, Pengguna dianggap telah membaca, memahami, dan menyetujui Syarat dan Ketentuan ini sebagai dasar untuk menciptakan pengalaman penggunaan layanan yang aman, nyaman, dan transparan bagi seluruh Pengguna.",
      },
      {
        type: "p",
        text: "Sebagai bagian dari komitmen kami dalam menjaga kepercayaan Pengguna, Pengguna juga diharapkan untuk membaca dan menyetujui Kebijakan Privasi PROViO yang merupakan bagian yang tidak terpisahkan dari penggunaan layanan PROViO.",
      },
      {
        type: "p",
        text: "Kami memahami bahwa Pengguna mungkin memiliki pertanyaan atau membutuhkan penjelasan lebih lanjut. Apabila terdapat hal yang ingin ditanyakan terkait Syarat dan Ketentuan ini, Pengguna dapat menghubungi tim PT MITRADATA SOLUSI CERDAS melalui email hello@provio.co.id, dan PROViO akan berupaya memberikan bantuan secara wajar sesuai prosedur yang berlaku.",
      },
    ],
  },
];

export default function TermsPage() {
  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      <header className="sticky top-0 z-20 border-b border-slate-200/80 bg-white/90 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-5xl items-center justify-between px-4 sm:px-6">
          <Link href="/" className="flex items-center gap-2.5">
            <ProvioAppIcon className="h-8 w-8" priority />
            <div>
              <div className="text-[15px] font-extrabold leading-none tracking-tight text-slate-900">
                PROViO
              </div>
              <div className="text-[10px] font-semibold uppercase tracking-[0.12em] text-blue-700">
                Legal
              </div>
            </div>
          </Link>
          <div className="flex items-center gap-2">
            <Link
              href="/privacy"
              className="hidden rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50 sm:inline-flex"
            >
              Kebijakan Privasi
            </Link>
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              Kembali ke Beranda
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-5xl px-4 py-10 sm:px-6 sm:py-14">
        <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-10">
          <div className="inline-flex items-center gap-1.5 rounded-full border border-blue-200 bg-blue-50 px-3 py-1 text-xs font-semibold text-blue-700">
            <FileText className="h-3.5 w-3.5" />
            Dokumen Resmi
          </div>
          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-slate-900">
            SYARAT DAN KETENTUAN PROViO
          </h1>
          <p className="mt-2 text-sm text-slate-500">
            PT MITRADATA SOLUSI CERDAS · Terakhir diperbarui: 31 Mei 2026
          </p>

          {/* Opening preamble */}
          <div className="mt-6 space-y-3 rounded-xl border border-slate-200/80 bg-slate-50/70 p-4 text-sm leading-relaxed text-slate-700 sm:p-5">
            <p className="font-semibold text-slate-900">Selamat datang di PROViO.</p>
            <p>
              Syarat dan Ketentuan ini mengatur penggunaan layanan PROViO yang diselenggarakan oleh{" "}
              <strong>PT MITRADATA SOLUSI CERDAS</strong>. Dengan mendaftar, mengakses, menggunakan,
              membeli paket langganan, membeli kuota pemrosesan analitik, mengunggah data, atau
              menggunakan fitur apa pun pada PROViO, Pengguna menyatakan telah membaca, memahami,
              menyetujui, dan terikat pada Syarat dan Ketentuan ini.
            </p>
            <p>
              Apabila Pengguna tidak menyetujui sebagian atau seluruh ketentuan yang berlaku,
              Pengguna wajib menghentikan akses dan penggunaan layanan PROViO.
            </p>
            <p>
              Syarat dan Ketentuan ini merupakan perjanjian yang sah dan mengikat antara Pengguna
              dan PT MITRADATA SOLUSI CERDAS, serta menjadi dasar pengaturan hak, kewajiban,
              tanggung jawab, dan penggunaan layanan PROViO.
            </p>
            <p>
              PROViO berkomitmen menyediakan layanan yang transparan, aman, andal, dan berorientasi
              pada kebutuhan Pengguna guna mendukung pengelolaan, analisis, dan pemanfaatan data
              secara optimal melalui platform PROViO.
            </p>
            <p>
              PT MITRADATA SOLUSI CERDAS berhak melakukan perubahan terhadap Syarat dan Ketentuan
              ini dari waktu ke waktu sesuai kebutuhan operasional, pengembangan layanan, atau
              ketentuan hukum yang berlaku. Perubahan tersebut akan diinformasikan melalui platform
              PROViO dan berlaku sejak tanggal yang ditetapkan.
            </p>
          </div>

          {/* Quick TOC */}
          <div className="mt-6 flex flex-wrap gap-1.5 border-b border-slate-100 pb-6">
            {SECTIONS.map((s) => (
              <a
                key={s.id}
                href={`#${s.id}`}
                className="rounded-full border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-medium text-slate-600 transition hover:border-blue-300 hover:bg-blue-50 hover:text-blue-700"
              >
                {s.title}
              </a>
            ))}
          </div>

          {/* Full Legal Sections */}
          <div className="mt-8 space-y-8">
            {SECTIONS.map((s) => (
              <section key={s.id} id={s.id} className="scroll-mt-20">
                <h2 className="text-base font-extrabold tracking-tight text-slate-900">
                  {s.title}
                </h2>
                <div className="mt-3 space-y-2.5 text-sm leading-relaxed text-slate-600">
                  {s.blocks.map((b, i) =>
                    b.type === "p" ? (
                      <p key={i}>{b.text}</p>
                    ) : (
                      <ul key={i} className="list-disc space-y-1.5 pl-5">
                        {b.items.map((item, j) => (
                          <li key={j}>{item}</li>
                        ))}
                      </ul>
                    ),
                  )}
                </div>
              </section>
            ))}
          </div>

          {/* Contact Card */}
          <div className="mt-10 rounded-xl border border-blue-100 bg-blue-50/70 p-5">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-start gap-3">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#1342A3] text-white">
                  <ShieldCheck className="h-4 w-4" />
                </span>
                <div>
                  <div className="text-sm font-bold text-slate-900">
                    Pertanyaan Terkait Syarat &amp; Ketentuan?
                  </div>
                  <div className="text-xs text-slate-600">
                    Hubungi tim PT MITRADATA SOLUSI CERDAS melalui email resmi kami.
                  </div>
                </div>
              </div>
              <a
                href="mailto:hello@provio.co.id?subject=Syarat%20dan%20Ketentuan%20PROViO"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-[#1342A3] px-4 py-2 text-xs font-semibold text-white transition hover:bg-[#0B2A6B]"
              >
                <Mail className="h-3.5 w-3.5" />
                hello@provio.co.id
              </a>
            </div>
          </div>
        </div>

        <p className="mt-6 text-center text-xs text-slate-400">
          © {new Date().getFullYear()} PROViO — PT MITRADATA SOLUSI CERDAS
        </p>
      </main>
    </div>
  );
}
