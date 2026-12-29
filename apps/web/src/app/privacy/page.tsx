"use client";

import Link from "next/link";
import { ArrowLeft, Lock, Mail, ShieldCheck } from "lucide-react";
import { ProvioAppIcon } from "@/components/brand/provio";

type Block =
  | { type: "p"; text: string }
  | { type: "ul"; items: string[] };

type PrivacySection = {
  id: string;
  title: string;
  blocks: Block[];
};

const SECTIONS: PrivacySection[] = [
  {
    id: "definisi",
    title: "DEFINISI",
    blocks: [
      {
        type: "ul",
        items: [
          "“PROViO” adalah layanan digital yang menyediakan fitur pengolahan data penjualan, data iklan, data biaya, dashboard analitik, insight performa bisnis, serta rekomendasi untuk membantu Pengguna meningkatkan performa bisnis e-commerce.",
          "“Perusahaan” adalah PT MITRADATA SOLUSI CERDAS, sebagai pemilik dan/atau penyelenggara layanan PROViO.",
          "“Pengguna” adalah pihak yang mendaftar, mengakses, atau menggunakan PROViO, termasuk penjual e-commerce pada platform Shopee dan, di kemudian hari, platform e-commerce atau social commerce lainnya seperti TikTok Shop.",
          "“Data Pribadi” adalah setiap data tentang seseorang yang teridentifikasi atau dapat diidentifikasi secara tersendiri atau dikombinasikan dengan informasi lainnya, baik secara langsung maupun tidak langsung, melalui sistem elektronik atau nonelektronik.",
          "“Data Akun” adalah data yang diberikan Pengguna pada saat pendaftaran atau penggunaan akun PROViO, termasuk nama toko, alamat email, nomor telepon, dan password.",
          "“Data Bisnis” adalah data yang berkaitan dengan kegiatan usaha Pengguna, termasuk data penjualan, data iklan produk, harga COGS produk, biaya operasional, biaya lainnya, dan informasi lain yang diunggah atau diproses melalui PROViO.",
          "“Data Pelanggan Toko” adalah data yang mungkin terdapat dalam data penjualan atau data transaksi yang diunggah oleh Pengguna, termasuk nama pembeli, nomor telepon, alamat, atau data lain, sejauh data tersebut tersedia dalam bentuk yang telah dimasking atau disamarkan oleh platform e-commerce terkait.",
          "“Pemrosesan Data” adalah setiap kegiatan yang dilakukan terhadap data, termasuk pemerolehan, pengumpulan, pengolahan, penganalisisan, penyimpanan, perbaikan, pembaruan, penampilan, penggunaan, penghapusan, pemusnahan, dan kegiatan lain yang relevan dengan penyediaan layanan PROViO.",
          "“Dashboard Analitik” adalah tampilan, grafik, laporan, metrik, atau rangkuman informasi yang dihasilkan dari pemrosesan data Pengguna.",
          "“Rekomendasi” adalah saran, insight, atau arahan berbasis data yang diberikan PROViO kepada Pengguna untuk membantu meningkatkan performa bisnis, termasuk performa penjualan, iklan, biaya, atau operasional lainnya.",
          "“Pihak Ketiga” adalah pihak di luar Perusahaan dan Pengguna yang dapat terlibat dalam penyediaan layanan tertentu, termasuk tetapi tidak terbatas pada penyedia infrastruktur server, penyedia payment gateway, bank, penyedia layanan pembayaran, atau pihak lain yang diperlukan untuk menjalankan layanan.",
        ],
      },
    ],
  },
  {
    id: "identitas-kontak",
    title: "IDENTITAS PENGENDALI DAN KONTAK RESMI",
    blocks: [
      { type: "p", text: "Layanan PROViO diselenggarakan oleh PT MITRADATA SOLUSI CERDAS." },
      { type: "p", text: "Alamat email kontak resmi Perusahaan adalah hello@provio.co.id." },
      {
        type: "p",
        text: "Pengguna dapat menghubungi Perusahaan melalui email tersebut untuk pertanyaan, permintaan, keluhan, atau pelaksanaan hak terkait Data Pribadi dan penggunaan layanan PROViO.",
      },
      {
        type: "p",
        text: "Perusahaan dapat meminta informasi tambahan secara wajar untuk memverifikasi identitas Pengguna sebelum memproses permintaan terkait Data Pribadi, penghapusan akun, atau permintaan lainnya.",
      },
    ],
  },
  {
    id: "ruang-lingkup",
    title: "RUANG LINGKUP KEBIJAKAN PRIVASI",
    blocks: [
      {
        type: "p",
        text: "Kebijakan Privasi ini berlaku terhadap seluruh pemrosesan data yang dilakukan dalam rangka penyediaan layanan PROViO, termasuk:",
      },
      {
        type: "ul",
        items: [
          "pendaftaran dan pengelolaan akun Pengguna;",
          "penggunaan dashboard analitik;",
          "pengunggahan dan pemrosesan data penjualan;",
          "pengunggahan dan pemrosesan data iklan produk;",
          "pengunggahan dan pemrosesan harga COGS produk serta biaya lainnya;",
          "pemberian insight dan rekomendasi performa bisnis;",
          "pemrosesan transaksi pembayaran paket langganan dan kuota analitik;",
          "pengamanan sistem dan pencegahan penyalahgunaan layanan; dan",
          "komunikasi layanan, dukungan pelanggan, dan administrasi akun.",
        ],
      },
      {
        type: "p",
        text: "Kebijakan Privasi ini berlaku untuk Pengguna yang menggunakan PROViO sebagai penjual e-commerce, termasuk penjual pada platform Shopee dan platform lain yang dapat didukung oleh PROViO di kemudian hari.",
      },
      {
        type: "p",
        text: "Kebijakan Privasi ini tidak mengatur kebijakan privasi milik platform e-commerce, payment gateway, bank, penyedia layanan pembayaran, atau layanan pihak ketiga lain yang digunakan secara terpisah oleh Pengguna.",
      },
    ],
  },
  {
    id: "jenis-data",
    title: "JENIS DATA YANG DIKUMPULKAN DAN DIPROSES",
    blocks: [
      {
        type: "p",
        text: "Dalam menyediakan layanan, PROViO dapat mengumpulkan dan memproses Data Akun Pengguna, yang meliputi:",
      },
      {
        type: "ul",
        items: [
          "nama toko;",
          "alamat email;",
          "nomor telepon; dan",
          "password yang disimpan dalam bentuk terenkripsi dan/atau di-hash.",
        ],
      },
      {
        type: "p",
        text: "PROViO juga dapat memproses Data Bisnis yang diunggah, dimasukkan, atau disediakan oleh Pengguna, termasuk:",
      },
      {
        type: "ul",
        items: [
          "data penjualan;",
          "data pesanan produk;",
          "data iklan produk;",
          "harga COGS produk;",
          "biaya operasional atau biaya lainnya;",
          "data performa bisnis;",
          "data performa iklan; dan",
          "data lain yang relevan dengan fitur analitik dan rekomendasi PROViO.",
        ],
      },
      {
        type: "p",
        text: "Data penjualan yang diunggah oleh Pengguna dapat memuat informasi pembeli, seperti nama pembeli, nomor telepon, dan alamat, sepanjang data tersebut tersedia dalam bentuk yang telah dimasking atau disamarkan oleh platform e-commerce terkait, seperti Shopee.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa data yang diunggah ke PROViO diperoleh, dikelola, dan diberikan kepada PROViO secara sah sesuai dengan ketentuan peraturan perundang-undangan yang berlaku dan kebijakan platform e-commerce terkait.",
      },
      {
        type: "p",
        text: "PROViO tidak meminta Pengguna untuk mengunggah data pelanggan toko yang tidak diperlukan untuk tujuan analitik dan rekomendasi. Pengguna disarankan untuk tidak mengunggah data pribadi yang tidak relevan atau tidak diperlukan untuk penggunaan layanan.",
      },
    ],
  },
  {
    id: "cara-pengumpulan",
    title: "CARA DATA DIKUMPULKAN",
    blocks: [
      { type: "p", text: "Data dapat dikumpulkan oleh PROViO melalui cara berikut:" },
      {
        type: "ul",
        items: [
          "data yang diberikan langsung oleh Pengguna pada saat pendaftaran akun;",
          "data yang diunggah oleh Pengguna melalui fitur upload atau fitur lain pada platform PROViO;",
          "data yang dihasilkan dari penggunaan layanan PROViO, termasuk aktivitas akun, hasil pemrosesan data, dashboard, dan rekomendasi;",
          "data yang timbul dari transaksi pembelian paket langganan atau kuota pemrosesan analitik; dan",
          "data teknis yang diperlukan untuk menjaga keamanan, stabilitas, dan kinerja layanan.",
        ],
      },
      {
        type: "p",
        text: "PROViO dapat mencatat informasi teknis tertentu secara terbatas, seperti waktu akses, aktivitas penggunaan fitur, log sistem, serta informasi teknis lain yang diperlukan untuk keamanan, audit, perbaikan layanan, dan pencegahan penyalahgunaan.",
      },
      {
        type: "p",
        text: "Apabila di kemudian hari PROViO menyediakan integrasi langsung dengan platform e-commerce, platform iklan, atau layanan pihak ketiga lainnya, mekanisme pengumpulan data melalui integrasi tersebut akan diberitahukan kepada Pengguna sesuai kebutuhan.",
      },
    ],
  },
  {
    id: "tujuan-pemrosesan",
    title: "TUJUAN PEMROSESAN DATA",
    blocks: [
      { type: "p", text: "PROViO memproses data Pengguna untuk tujuan berikut:" },
      {
        type: "ul",
        items: [
          "membuat, memverifikasi, mengelola, dan mengamankan akun Pengguna;",
          "menyediakan layanan dashboard analitik;",
          "mengolah data penjualan, data iklan produk, harga COGS produk, dan biaya lainnya;",
          "menghasilkan insight performa bisnis;",
          "memberikan rekomendasi untuk membantu meningkatkan performa bisnis Pengguna;",
          "menghitung, menampilkan, dan mengelola kuota pemrosesan analitik berdasarkan jumlah pesanan produk;",
          "memproses pembelian paket langganan bulanan atau tahunan;",
          "memproses pembayaran melalui payment gateway;",
          "memberikan dukungan pelanggan;",
          "mengirimkan pemberitahuan administratif, teknis, atau operasional terkait layanan;",
          "menjaga keamanan sistem, mencegah penyalahgunaan, dan menangani insiden keamanan;",
          "melakukan evaluasi, pengembangan, dan peningkatan fitur layanan; dan",
          "memenuhi kewajiban hukum, perintah otoritas yang berwenang, atau ketentuan peraturan perundang-undangan yang berlaku.",
        ],
      },
      {
        type: "p",
        text: "Rekomendasi yang diberikan oleh PROViO bersifat sebagai saran berbasis data dan tidak merupakan jaminan atas peningkatan omzet, profit, efektivitas iklan, penjualan, atau hasil bisnis tertentu.",
      },
      {
        type: "p",
        text: "PROViO tidak secara otomatis mengubah, menjalankan, menghentikan, menaikkan, atau menurunkan anggaran iklan Pengguna. Setiap keputusan bisnis, strategi penjualan, atau keputusan terkait iklan tetap sepenuhnya berada pada Pengguna.",
      },
    ],
  },
  {
    id: "dasar-pemrosesan",
    title: "DASAR PEMROSESAN DATA",
    blocks: [
      {
        type: "p",
        text: "Pemrosesan data oleh PROViO dilakukan berdasarkan satu atau lebih dasar berikut:",
      },
      {
        type: "ul",
        items: [
          "persetujuan Pengguna;",
          "pelaksanaan perjanjian antara Pengguna dan PROViO;",
          "pemenuhan kewajiban hukum yang berlaku;",
          "kepentingan yang sah untuk menjalankan, mengamankan, dan meningkatkan layanan, sepanjang tidak bertentangan dengan hak Pengguna; dan/atau",
          "dasar lain yang diperbolehkan berdasarkan peraturan perundang-undangan.",
        ],
      },
      {
        type: "p",
        text: "Dengan menggunakan layanan PROViO dan mengunggah data ke dalam sistem PROViO, Pengguna memberikan kewenangan kepada PROViO untuk memproses data tersebut sepanjang diperlukan untuk menyediakan layanan, dashboard analitik, insight, rekomendasi, dukungan pelanggan, keamanan layanan, dan tujuan lain sebagaimana diatur dalam Kebijakan Privasi ini.",
      },
      {
        type: "p",
        text: "Dalam hal data yang diunggah oleh Pengguna memuat data pihak lain, termasuk pelanggan toko Pengguna, Pengguna menyatakan dan menjamin bahwa Pengguna memiliki hak, kewenangan, dasar hukum, atau izin yang diperlukan untuk mengunggah dan memproses data tersebut melalui PROViO.",
      },
    ],
  },
  {
    id: "data-pelanggan",
    title: "DATA PELANGGAN TOKO DAN TANGGUNG JAWAB PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "PROViO memahami bahwa data penjualan yang diunggah oleh Pengguna dapat memuat informasi pembeli atau pelanggan toko yang berasal dari platform e-commerce, termasuk data yang telah dimasking atau disamarkan.",
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab atas keabsahan, akurasi, kelengkapan, dan dasar hukum atas setiap data yang diunggah ke PROViO.",
      },
      {
        type: "p",
        text: "Pengguna wajib memastikan bahwa penggunaan dan pengunggahan data dari platform e-commerce tidak melanggar:",
      },
      {
        type: "ul",
        items: [
          "ketentuan peraturan perundang-undangan yang berlaku;",
          "kebijakan privasi platform e-commerce terkait;",
          "syarat dan ketentuan platform e-commerce terkait; dan",
          "hak pihak ketiga mana pun.",
        ],
      },
      {
        type: "p",
        text: "PROViO hanya memproses data yang diunggah Pengguna untuk menyediakan layanan sebagaimana diatur dalam Kebijakan Privasi ini dan tidak meminta Pengguna untuk mengunggah data pribadi yang tidak diperlukan.",
      },
      {
        type: "p",
        text: "Apabila Pengguna mengunggah data yang mengandung data pribadi secara berlebihan, tidak sah, atau tidak relevan, Pengguna bertanggung jawab atas konsekuensi yang timbul dari pengunggahan tersebut.",
      },
    ],
  },
  {
    id: "analitik-rekomendasi",
    title: "PENGGUNAAN DATA UNTUK ANALITIK DAN REKOMENDASI",
    blocks: [
      {
        type: "p",
        text: "PROViO menggunakan Data Bisnis Pengguna untuk menghasilkan dashboard analitik, metrik performa, laporan, insight, dan rekomendasi.",
      },
      { type: "p", text: "Analitik dan rekomendasi dapat mencakup, antara lain:" },
      {
        type: "ul",
        items: [
          "performa penjualan;",
          "performa produk;",
          "performa iklan;",
          "struktur biaya;",
          "margin atau estimasi profitabilitas;",
          "tren pesanan;",
          "evaluasi harga COGS produk;",
          "efisiensi biaya; dan",
          "saran peningkatan performa bisnis.",
        ],
      },
      {
        type: "p",
        text: "Setiap hasil analitik dan rekomendasi yang diberikan PROViO didasarkan pada data yang tersedia dan diunggah oleh Pengguna. Apabila data yang diunggah tidak lengkap, tidak akurat, terlambat diperbarui, atau tidak sesuai format, hasil analitik dan rekomendasi dapat menjadi tidak akurat.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas keputusan bisnis yang diambil Pengguna berdasarkan dashboard, insight, atau rekomendasi yang tersedia pada layanan PROViO.",
      },
    ],
  },
  {
    id: "pembayaran",
    title: "PEMBAYARAN DAN PAYMENT GATEWAY",
    blocks: [
      {
        type: "p",
        text: "PROViO menyediakan layanan berlangganan bulanan dan/atau tahunan berdasarkan paket fitur yang dipilih Pengguna.",
      },
      {
        type: "p",
        text: "Untuk pemrosesan data analitik, Pengguna wajib membeli kuota berdasarkan jumlah pesanan produk atau ketentuan komersial lain yang berlaku pada saat pembelian.",
      },
      {
        type: "p",
        text: "Pemrosesan pembayaran dapat dilakukan melalui penyedia layanan pembayaran pihak ketiga, yaitu Midtrans, atau penyedia layanan pembayaran lain yang dapat digunakan oleh PROViO di kemudian hari.",
      },
      {
        type: "p",
        text: "Dalam rangka memproses transaksi pembayaran, data tertentu yang diperlukan untuk transaksi dapat diproses oleh payment gateway, bank, atau penyedia layanan pembayaran terkait sesuai kebijakan privasi dan ketentuan layanan masing-masing pihak.",
      },
      {
        type: "p",
        text: "PROViO tidak menyimpan data sensitif kartu pembayaran secara langsung, kecuali apabila secara tegas dinyatakan lain dan sepanjang diperbolehkan berdasarkan ketentuan hukum serta standar keamanan yang berlaku.",
      },
    ],
  },
  {
    id: "pengungkapan",
    title: "PENGUNGKAPAN DATA KEPADA PIHAK KETIGA",
    blocks: [
      {
        type: "p",
        text: "Pada prinsipnya, PROViO tidak menjual, menyewakan, atau memperdagangkan Data Pribadi dan Data Bisnis Pengguna kepada pihak ketiga.",
      },
      {
        type: "p",
        text: "PROViO tidak membagikan data Pengguna kepada pihak lain untuk tujuan pemasaran pihak ketiga tanpa dasar yang sah sesuai ketentuan peraturan perundang-undangan.",
      },
      {
        type: "p",
        text: "Meskipun demikian, data dapat diproses atau diakses secara terbatas oleh pihak tertentu sepanjang diperlukan untuk menyediakan dan menjalankan layanan, termasuk:",
      },
      {
        type: "ul",
        items: [
          "penyedia infrastruktur server atau VPS lokal Indonesia;",
          "penyedia payment gateway, termasuk Midtrans;",
          "bank atau penyedia layanan pembayaran terkait;",
          "penasihat profesional, auditor, konsultan, atau pihak lain apabila diperlukan untuk kepentingan hukum, audit, keamanan, atau kepatuhan; dan/atau",
          "otoritas yang berwenang apabila diwajibkan berdasarkan peraturan perundang-undangan, perintah pengadilan, atau permintaan resmi yang sah.",
        ],
      },
      {
        type: "p",
        text: "Pengungkapan data kepada pihak ketiga dilakukan secara terbatas, proporsional, dan hanya sejauh diperlukan untuk tujuan yang sah dan relevan.",
      },
      {
        type: "p",
        text: "PROViO akan mengambil langkah yang wajar untuk memastikan bahwa pihak ketiga yang memproses data atas nama PROViO menjaga kerahasiaan dan keamanan data sesuai standar yang patut.",
      },
    ],
  },
  {
    id: "lokasi-data",
    title: "LOKASI PENYIMPANAN DATA",
    blocks: [
      {
        type: "p",
        text: "Data Pengguna disimpan dan diproses menggunakan infrastruktur server berupa VPS lokal di Indonesia.",
      },
      {
        type: "p",
        text: "Apabila di kemudian hari terdapat perubahan lokasi server, penggunaan penyedia cloud, atau pemrosesan data di luar wilayah Indonesia, PROViO akan memperhatikan ketentuan peraturan perundang-undangan yang berlaku dan memperbarui Kebijakan Privasi ini apabila diperlukan.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa transaksi pembayaran dapat melibatkan sistem milik payment gateway, bank, atau penyedia layanan pembayaran yang tunduk pada kebijakan dan sistem masing-masing pihak.",
      },
    ],
  },
  {
    id: "keamanan",
    title: "KEAMANAN DATA",
    blocks: [
      {
        type: "p",
        text: "PROViO berkomitmen untuk menerapkan langkah teknis dan organisatoris yang wajar guna melindungi data Pengguna dari akses tidak sah, kehilangan, penyalahgunaan, perubahan, pengungkapan, atau perusakan.",
      },
      { type: "p", text: "Langkah keamanan yang diterapkan PROViO dapat mencakup:" },
      {
        type: "ul",
        items: [
          "penyimpanan password dalam bentuk terenkripsi dan/atau di-hash;",
          "pembatasan akses internal terhadap data;",
          "penggunaan kontrol akses sesuai kebutuhan;",
          "pemantauan sistem secara wajar;",
          "pencatatan aktivitas tertentu untuk keamanan dan audit;",
          "pengelolaan server pada infrastruktur VPS lokal Indonesia; dan",
          "tindakan lain yang dianggap perlu untuk menjaga keamanan layanan.",
        ],
      },
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk menjaga kerahasiaan email, password, perangkat, dan akses akun miliknya.",
      },
      {
        type: "p",
        text: "Pengguna wajib segera memberitahukan PROViO apabila mengetahui atau menduga adanya akses tidak sah, penyalahgunaan akun, kebocoran password, atau pelanggaran keamanan lainnya.",
      },
      {
        type: "p",
        text: "Meskipun PROViO berupaya menjaga keamanan data secara wajar, tidak ada sistem elektronik yang sepenuhnya bebas dari risiko. Oleh karena itu, PROViO tidak dapat menjamin keamanan absolut atas setiap data yang diproses melalui layanan.",
      },
    ],
  },
  {
    id: "retensi",
    title: "RETENSI DAN PENGHAPUSAN DATA",
    blocks: [
      {
        type: "p",
        text: "PROViO akan menyimpan data Pengguna selama diperlukan untuk menyediakan layanan, memenuhi tujuan pemrosesan data, menyelesaikan kewajiban transaksi, menjaga keamanan sistem, serta memenuhi kewajiban hukum yang berlaku.",
      },
      {
        type: "p",
        text: "Setelah data tidak lagi diperlukan, PROViO dapat menghapus, menganonimkan, atau membatasi pemrosesan data tersebut sesuai kebijakan internal dan ketentuan peraturan perundang-undangan.",
      },
      {
        type: "p",
        text: "Pengguna dapat mengajukan penghapusan akun melalui fitur pengaturan akun yang tersedia pada layanan PROViO.",
      },
      {
        type: "p",
        text: "Setelah permintaan penghapusan akun diterima, PROViO akan memproses penghapusan akun dan/atau data terkait sesuai prosedur internal, kecuali apabila data tertentu masih perlu disimpan untuk kepentingan hukum, keamanan, audit, penyelesaian transaksi, penanganan sengketa, pemenuhan kewajiban administrasi, atau kepentingan sah lainnya sesuai peraturan perundang-undangan.",
      },
      {
        type: "p",
        text: "Data yang telah dianonimkan atau diagregasi sehingga tidak lagi dapat digunakan untuk mengidentifikasi individu tertentu dapat tetap digunakan oleh PROViO untuk tujuan statistik, evaluasi, peningkatan layanan, atau kepentingan bisnis internal yang sah.",
      },
    ],
  },
  {
    id: "hak-pengguna",
    title: "HAK PENGGUNA ATAS DATA PRIBADI",
    blocks: [
      {
        type: "p",
        text: "Sepanjang diatur dan diperbolehkan oleh peraturan perundang-undangan yang berlaku, Pengguna dapat memiliki hak untuk:",
      },
      {
        type: "ul",
        items: [
          "memperoleh informasi mengenai pemrosesan Data Pribadi;",
          "memperbarui atau memperbaiki Data Pribadi yang tidak akurat;",
          "meminta akses terhadap Data Pribadi tertentu;",
          "meminta penghapusan atau pemusnahan Data Pribadi tertentu;",
          "menarik persetujuan, apabila pemrosesan didasarkan pada persetujuan;",
          "mengajukan keberatan terhadap pemrosesan tertentu; dan/atau",
          "mengajukan keluhan terkait pemrosesan Data Pribadi.",
        ],
      },
      {
        type: "p",
        text: "Permintaan pelaksanaan hak dapat diajukan melalui email resmi PROViO di hello@provio.co.id atau melalui fitur yang tersedia pada akun Pengguna.",
      },
      {
        type: "p",
        text: "PROViO dapat menolak, menunda, atau membatasi pemenuhan permintaan Pengguna apabila:",
      },
      {
        type: "ul",
        items: [
          "permintaan tidak dapat diverifikasi secara memadai;",
          "data masih diperlukan untuk penyelesaian transaksi atau layanan;",
          "data masih diperlukan untuk kepentingan hukum, keamanan, audit, atau penyelesaian sengketa;",
          "permintaan bertentangan dengan peraturan perundang-undangan; atau",
          "terdapat alasan sah lain berdasarkan ketentuan yang berlaku.",
        ],
      },
      {
        type: "p",
        text: "PROViO dapat meminta Pengguna memberikan informasi tambahan untuk memastikan bahwa permintaan diajukan oleh pihak yang berhak.",
      },
    ],
  },
  {
    id: "akurasi",
    title: "AKURASI DAN PEMBARUAN DATA",
    blocks: [
      {
        type: "p",
        text: "Pengguna bertanggung jawab untuk memastikan bahwa data yang diberikan kepada PROViO adalah benar, akurat, lengkap, dan terbaru.",
      },
      {
        type: "p",
        text: "Pengguna dapat memperbarui data tertentu melalui akun PROViO atau menghubungi PROViO melalui email resmi apabila diperlukan.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas kerugian, gangguan layanan, kesalahan analitik, kesalahan rekomendasi, atau konsekuensi lain yang timbul akibat data yang tidak benar, tidak lengkap, tidak akurat, atau tidak diperbarui oleh Pengguna.",
      },
    ],
  },
  {
    id: "kerahasiaan",
    title: "KERAHASIAAN DATA BISNIS PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "PROViO memahami bahwa Data Bisnis Pengguna, termasuk data penjualan, iklan, harga COGS produk, dan biaya lainnya, dapat merupakan informasi bisnis yang bersifat rahasia.",
      },
      {
        type: "p",
        text: "PROViO akan menggunakan Data Bisnis Pengguna hanya untuk tujuan penyediaan layanan, analitik, insight, rekomendasi, pengelolaan akun, keamanan, pembayaran, dukungan pelanggan, dan tujuan lain yang secara sah berkaitan dengan layanan PROViO.",
      },
      {
        type: "p",
        text: "PROViO tidak akan menjual Data Bisnis Pengguna kepada pihak ketiga.",
      },
      {
        type: "p",
        text: "Akses internal terhadap Data Bisnis Pengguna akan dibatasi hanya kepada personel yang membutuhkan akses tersebut untuk menjalankan fungsi layanan, dukungan pelanggan, keamanan, pengembangan layanan, atau kepentingan sah lainnya.",
      },
    ],
  },
  {
    id: "data-anonim",
    title: "DATA ANONIM, AGREGAT, DAN PENGEMBANGAN LAYANAN",
    blocks: [
      {
        type: "p",
        text: "PROViO dapat menggunakan data yang telah dianonimkan, diagregasi, atau diolah sedemikian rupa sehingga tidak lagi dapat mengidentifikasi Pengguna atau individu tertentu untuk tujuan:",
      },
      {
        type: "ul",
        items: [
          "analisis statistik;",
          "pengembangan fitur;",
          "peningkatan kualitas layanan;",
          "evaluasi performa sistem;",
          "perbaikan model analitik; dan",
          "kepentingan bisnis internal yang sah.",
        ],
      },
      {
        type: "p",
        text: "Penggunaan data anonim atau agregat tidak dimaksudkan untuk mengungkapkan identitas Pengguna, pelanggan toko Pengguna, atau informasi rahasia Pengguna kepada pihak yang tidak berwenang.",
      },
      {
        type: "p",
        text: "Apabila di kemudian hari PROViO menggunakan teknologi kecerdasan buatan atau model analitik lanjutan yang memerlukan penggunaan data dengan cakupan yang berbeda dari Kebijakan Privasi ini, PROViO akan melakukan pemberitahuan atau pembaruan kebijakan sesuai kebutuhan dan ketentuan yang berlaku.",
      },
    ],
  },
  {
    id: "cookies",
    title: "COOKIES DAN TEKNOLOGI SEJENIS",
    blocks: [
      {
        type: "p",
        text: "PROViO dapat menggunakan cookies, session storage, local storage, log sistem, atau teknologi sejenis untuk menjalankan fungsi dasar layanan, termasuk login, keamanan akun, preferensi pengguna, dan stabilitas sistem.",
      },
      {
        type: "p",
        text: "Apabila PROViO di kemudian hari menggunakan cookies atau teknologi pelacakan untuk analitik pemasaran, retargeting, atau iklan, PROViO dapat memberikan pemberitahuan tambahan atau memperbarui Kebijakan Privasi ini sesuai kebutuhan.",
      },
      {
        type: "p",
        text: "Pengguna dapat mengatur browser atau perangkatnya untuk menolak atau menghapus cookies tertentu. Namun, penolakan cookies tertentu dapat memengaruhi fungsi layanan PROViO.",
      },
    ],
  },
  {
    id: "komunikasi",
    title: "KOMUNIKASI DENGAN PENGGUNA",
    blocks: [
      {
        type: "p",
        text: "PROViO dapat menggunakan email atau nomor telepon Pengguna untuk mengirimkan komunikasi yang berkaitan dengan layanan, termasuk:",
      },
      {
        type: "ul",
        items: [
          "verifikasi akun;",
          "informasi transaksi;",
          "pemberitahuan langganan;",
          "pemberitahuan kuota analitik;",
          "pembaruan fitur;",
          "informasi teknis;",
          "dukungan pelanggan; dan",
          "pemberitahuan keamanan.",
        ],
      },
      {
        type: "p",
        text: "PROViO dapat mengirimkan informasi promosi, penawaran, atau pembaruan komersial sepanjang diperbolehkan oleh hukum yang berlaku dan/atau berdasarkan persetujuan atau preferensi komunikasi Pengguna.",
      },
      {
        type: "p",
        text: "Pengguna dapat berhenti menerima komunikasi promosi tertentu melalui mekanisme yang disediakan oleh PROViO, apabila tersedia.",
      },
    ],
  },
  {
    id: "pihak-ketiga",
    title: "TAUTAN ATAU LAYANAN PIHAK KETIGA",
    blocks: [
      {
        type: "p",
        text: "Layanan PROViO dapat memuat tautan, integrasi, atau rujukan ke layanan pihak ketiga, termasuk platform e-commerce, payment gateway, bank, atau layanan pendukung lainnya.",
      },
      {
        type: "p",
        text: "Kebijakan Privasi ini tidak berlaku terhadap situs, aplikasi, sistem, atau layanan pihak ketiga yang tidak dikendalikan oleh PROViO.",
      },
      {
        type: "p",
        text: "Pengguna disarankan untuk membaca kebijakan privasi dan ketentuan layanan pihak ketiga sebelum menggunakan layanan pihak ketiga tersebut.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas praktik privasi, keamanan, kebijakan, atau tindakan pihak ketiga yang berada di luar kendali PROViO.",
      },
    ],
  },
  {
    id: "insiden",
    title: "INSIDEN KEAMANAN DATA",
    blocks: [
      {
        type: "p",
        text: "Apabila terjadi insiden keamanan yang berdampak terhadap data Pengguna, PROViO akan mengambil langkah yang wajar untuk mengidentifikasi, menangani, memitigasi, dan memperbaiki insiden tersebut.",
      },
      {
        type: "p",
        text: "Apabila diwajibkan oleh peraturan perundang-undangan, PROViO akan memberikan pemberitahuan kepada Pengguna dan/atau otoritas yang berwenang mengenai insiden keamanan data sesuai ketentuan yang berlaku.",
      },
      {
        type: "p",
        text: "Pengguna wajib bekerja sama secara wajar apabila insiden keamanan berkaitan dengan kelalaian, akses tidak sah, atau penyalahgunaan akun Pengguna.",
      },
    ],
  },
  {
    id: "batasan",
    title: "BATASAN TANGGUNG JAWAB TERKAIT DATA DAN REKOMENDASI",
    blocks: [
      {
        type: "p",
        text: "PROViO berupaya menyediakan layanan analitik dan rekomendasi secara wajar berdasarkan data yang diberikan atau diunggah oleh Pengguna.",
      },
      {
        type: "p",
        text: "PROViO tidak menjamin bahwa setiap hasil analitik, insight, atau rekomendasi akan selalu akurat, lengkap, sesuai dengan kondisi pasar, atau menghasilkan keuntungan bisnis tertentu.",
      },
      {
        type: "p",
        text: "Pengguna memahami bahwa keputusan bisnis, termasuk penentuan harga, strategi iklan, pengelolaan biaya, dan keputusan operasional lainnya, sepenuhnya menjadi tanggung jawab Pengguna.",
      },
      {
        type: "p",
        text: "PROViO tidak bertanggung jawab atas kerugian bisnis, kehilangan keuntungan, penurunan omzet, peningkatan biaya iklan, kesalahan strategi, atau akibat lain yang timbul dari keputusan Pengguna berdasarkan penggunaan layanan, sepanjang diperbolehkan oleh hukum yang berlaku.",
      },
    ],
  },
  {
    id: "perubahan",
    title: "PERUBAHAN KEBIJAKAN PRIVASI",
    blocks: [
      {
        type: "p",
        text: "PROViO dapat mengubah, menyesuaikan, atau memperbarui Kebijakan Privasi ini dari waktu ke waktu untuk menyesuaikan dengan perkembangan layanan, teknologi, kebutuhan bisnis, atau perubahan peraturan perundang-undangan.",
      },
      {
        type: "p",
        text: "Perubahan Kebijakan Privasi akan berlaku sejak tanggal diperbarui atau tanggal lain yang ditentukan dalam pemberitahuan.",
      },
      {
        type: "p",
        text: "PROViO dapat memberitahukan perubahan material melalui media yang dianggap sesuai, termasuk melalui platform, email, atau pemberitahuan pada situs/aplikasi.",
      },
      {
        type: "p",
        text: "Penggunaan layanan PROViO secara berkelanjutan setelah perubahan Kebijakan Privasi berlaku dianggap sebagai penerimaan Pengguna terhadap perubahan tersebut, sepanjang diperbolehkan oleh hukum yang berlaku.",
      },
    ],
  },
  {
    id: "hukum",
    title: "HUKUM YANG BERLAKU",
    blocks: [
      {
        type: "p",
        text: "Kebijakan Privasi ini diatur dan ditafsirkan berdasarkan hukum Negara Republik Indonesia.",
      },
      {
        type: "p",
        text: "Setiap pemrosesan data oleh PROViO dilakukan dengan memperhatikan ketentuan peraturan perundang-undangan yang berlaku di Indonesia, termasuk ketentuan mengenai pelindungan data pribadi dan penyelenggaraan sistem elektronik.",
      },
    ],
  },
  {
    id: "pertanyaan",
    title: "PERTANYAAN, PERMINTAAN, DAN KELUHAN",
    blocks: [
      {
        type: "p",
        text: "Untuk pertanyaan, permintaan, atau keluhan terkait Kebijakan Privasi ini atau pemrosesan data oleh PROViO, Pengguna dapat menghubungi PT MITRADATA SOLUSI CERDAS melalui email hello@provio.co.id.",
      },
      {
        type: "p",
        text: "Pengguna disarankan untuk menyampaikan informasi yang cukup agar PROViO dapat memverifikasi dan menindaklanjuti permintaan, termasuk:",
      },
      {
        type: "ul",
        items: [
          "nama Pengguna;",
          "nama toko;",
          "email yang terdaftar;",
          "nomor telepon;",
          "uraian permintaan atau keluhan; dan",
          "dokumen atau informasi pendukung apabila diperlukan.",
        ],
      },
      {
        type: "p",
        text: "PROViO akan menindaklanjuti permintaan atau keluhan Pengguna sesuai prosedur internal dan ketentuan peraturan perundang-undangan yang berlaku.",
      },
    ],
  },
  {
    id: "penutup",
    title: "PENUTUP",
    blocks: [
      {
        type: "p",
        text: "Dengan menggunakan layanan PROViO, Pengguna menyatakan telah membaca, memahami, dan menyetujui Kebijakan Privasi ini.",
      },
      {
        type: "p",
        text: "Kebijakan Privasi ini merupakan bagian yang tidak terpisahkan dari syarat dan ketentuan penggunaan layanan PROViO.",
      },
    ],
  },
];

export default function PrivacyPage() {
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
              href="/terms"
              className="hidden rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:bg-slate-50 sm:inline-flex"
            >
              Syarat &amp; Ketentuan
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
          <div className="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-700">
            <Lock className="h-3.5 w-3.5" />
            Pelindungan Data
          </div>
          <h1 className="mt-4 text-3xl font-extrabold tracking-tight text-slate-900">
            KEBIJAKAN PRIVASI PROViO
          </h1>
          <p className="mt-2 text-sm text-slate-500">
            PT MITRADATA SOLUSI CERDAS · Terakhir diperbarui: 31 Mei 2026
          </p>

          {/* Opening preamble */}
          <div className="mt-6 space-y-3 rounded-xl border border-slate-200/80 bg-slate-50/70 p-4 text-sm leading-relaxed text-slate-700 sm:p-5">
            <p>
              Kebijakan Privasi ini mengatur mengenai pengumpulan, penggunaan, penyimpanan,
              pengamanan, pengungkapan, penghapusan, dan/atau pemrosesan data pribadi serta data
              lain yang diberikan, diunggah, atau diproses oleh Pengguna pada layanan PROViO yang
              diselenggarakan oleh <strong>PT MITRADATA SOLUSI CERDAS</strong>.
            </p>
            <p>
              Dengan mendaftar, mengakses, menggunakan, mengunggah data, membeli paket langganan,
              membeli kuota pemrosesan analitik, atau menggunakan fitur apa pun pada PROViO,
              Pengguna menyatakan telah membaca, memahami, dan menyetujui Kebijakan Privasi ini.
            </p>
            <p>
              Apabila Pengguna tidak menyetujui sebagian atau seluruh ketentuan dalam Kebijakan
              Privasi ini, Pengguna disarankan untuk tidak menggunakan layanan PROViO.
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
                    Pertanyaan, Permintaan, atau Keluhan Privasi?
                  </div>
                  <div className="text-xs text-slate-600">
                    Hubungi tim PT MITRADATA SOLUSI CERDAS melalui email resmi kami.
                  </div>
                </div>
              </div>
              <a
                href="mailto:hello@provio.co.id?subject=Kebijakan%20Privasi%20PROViO"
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
