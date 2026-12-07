package skuformat

import (
	"strings"
	"unicode"
)

// CategoryItem represents a Loopa Category or Subcategory synced into Sentrix's product_categories table.
type CategoryItem struct {
	ID         string `json:"id"`
	ParentID   string `json:"parent_id,omitempty"`
	ParentName string `json:"parent_name,omitempty"`
	ParentCode string `json:"parent_code,omitempty"`
	Code       string `json:"code"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Icon       string `json:"icon,omitempty"`
	Color      string `json:"color,omitempty"`
	Level      int    `json:"level"`
	SortOrder  int    `json:"sort_order"`
	IsLeaf     bool   `json:"is_leaf"`
	IsActive   bool   `json:"is_active"`
}

// ClassificationResult holds the resolved Loopa root category, subcategory, and authoritative 5-letter SKU code.
type ClassificationResult struct {
	CategoryID      string
	CategoryName    string
	CategoryCode    string
	SubcategoryID   string
	SubcategoryName string
	SubcategoryCode string
}

// EffectiveCode returns the Loopa 5-letter subcategory code when resolved (matching Loopa Seller Center's
// ProductForm.js behavior), falling back to the root category code.
func (r ClassificationResult) EffectiveCode() string {
	if len(r.SubcategoryCode) == CategoryCodeLen && isAllUpperAlpha(r.SubcategoryCode) {
		return r.SubcategoryCode
	}
	if len(r.CategoryCode) == CategoryCodeLen && isAllUpperAlpha(r.CategoryCode) {
		return r.CategoryCode
	}
	return ""
}

type subcategoryRule struct {
	rootSlug string
	subName  string // case-insensitive match against CategoryItem.Name or Slug
	phrases  []string
	keywords []string
	priority int // tie-breaker boost for highly specific subcategories
}

// Comprehensive Indonesian + English product-name rules aligned 1:1 with Loopa's official category tree.
var loopaKeywordRules = []subcategoryRule{
	// =========================================================================
	// 1. Gantungan Kunci (GANKU) — 16 official Loopa subcategories
	// =========================================================================
	{
		rootSlug: "gantungan-kunci", subName: "Lanyard & Tali", priority: 18,
		phrases:  []string{"tali leher", "card holder", "id card", "tali gantung", "gantungan hp", "strap hp", "neck strap"},
		keywords: []string{"lanyard", "nametag"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Mobil & Motor", priority: 20,
		phrases: []string{
			"gantungan kunci motor", "gantungan kunci mobil", "keychain motor", "keychain mobil",
			"kunci honda", "kunci yamaha", "kunci kawasaki", "kunci suzuki", "kunci toyota",
		},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Custom & Foto", priority: 19,
		phrases: []string{"isi foto", "gantungan kunci foto", "gantungan kunci custom", "keychain custom", "keychain foto", "custom nama"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Resin & Kristal", priority: 19,
		phrases: []string{"gantungan kunci resin", "aksesoris resin", "resin epoksi", "gantungan kunci kristal", "keychain resin"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Akrilik", priority: 19,
		phrases: []string{"gantungan kunci akrilik", "keychain akrilik", "acrylic keychain", "ganci akrilik"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Boneka & Plush", priority: 18,
		phrases: []string{
			"gantungan kunci boneka", "gantungan kunci bulu", "gantungan kunci plush",
			"keychain plush", "boneka gantungan", "plush pendant",
		},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Karet & PVC", priority: 18,
		phrases: []string{
			"gantungan kunci karet", "boneka karet", "gantungan kunci pvc", "gantungan kunci silikon",
			"keychain pvc", "keychain silikon", "keychain rubber",
		},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Logam & Metal", priority: 18,
		phrases: []string{"gantungan kunci logam", "gantungan kunci metal", "gantungan kunci besi", "gantungan kunci stainless", "metal keychain"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Kulit", priority: 18,
		phrases: []string{"gantungan kunci kulit", "leather keychain"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Kayu & Bambu", priority: 18,
		phrases: []string{"gantungan kunci kayu", "gantungan kunci bambu", "wooden keychain"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Rajut & Kain", priority: 18,
		phrases: []string{"gantungan kunci rajut", "crochet keychain", "keychain rajut", "gantungan kunci kain"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Souvenir & Oleh-oleh", priority: 17,
		phrases: []string{
			"gantungan kunci natal", "gantungan kunci jersey", "gantungan kunci souvenir",
			"souvenir gantungan", "piala dunia", "oleh oleh",
		},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Pintar & Pelacak", priority: 18,
		phrases: []string{"smart tag", "airtag", "key finder", "pelacak kunci"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Ring & Komponen DIY", priority: 17,
		phrases: []string{"patch diy", "ring gantungan", "pengait kunci", "komponen diy", "rantai biji lada", "charm diy"},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Karakter & Anime", priority: 16,
		phrases: []string{
			"gantungan kunci kuromi", "keychain kuromi", "gantungan kunci stitch", "gantungan kunci sanrio",
			"gantungan kunci anime", "gantungan kunci kartun", "gantungan kunci lucu", "gantungan kunci imut",
			"gantungan kunci capybara", "gantungan kunci domba", "gantungan kunci kucing", "gantungan kunci beruang",
			"gantungan kunci karakter", "cinnamoroll", "melody", "lotso", "labubu", "doraemon", "shinchan", "ultraman",
		},
	},
	{
		rootSlug: "gantungan-kunci", subName: "Multifungsi", priority: 14,
		phrases:  []string{"gantungan kunci", "liontin tas", "gantungan tas", "mesin slot mini"},
		keywords: []string{"keychain", "keyring", "ganci"},
	},

	// =========================================================================
	// 2. Handphone & Tablet (HANTA)
	// =========================================================================
	{
		rootSlug: "handphone-tablet", subName: "Casing HP", priority: 20,
		phrases: []string{
			"case iphone", "case for iphone", "casing iphone", "casing hp", "case hp", "mobile phone case",
			"phone case", "protective cover", "softcase", "hardcase", "casing samsung", "casing xiaomi",
			"casing oppo", "casing vivo", "casing redmi", "silicone case", "magnetic case", "magsafe case",
		},
		keywords: []string{"softcase", "hardcase", "casing"},
	},
	{
		rootSlug: "handphone-tablet", subName: "Kabel & Charger", priority: 19,
		phrases: []string{
			"kabel data", "data cable", "fast charging", "charging cable", "kabel charger", "kepala charger",
			"charger hp", "type c", "type-c", "micro usb", "kabel lightning", "braided", "one-to-three", "100w", "65w",
		},
		keywords: []string{"charger", "adapter"},
	},
	{
		rootSlug: "handphone-tablet", subName: "Screen Protector", priority: 19,
		phrases: []string{"tempered glass", "screen protector", "anti gores", "anti spy", "hydrogel film", "pelindung layar"},
	},
	{
		rootSlug: "handphone-tablet", subName: "Holder & Stand", priority: 18,
		phrases: []string{"holder hp", "phone holder", "phone stand", "stand hp", "dudukan hp", "gurita hp", "popsocket", "ring stand"},
	},
	{
		rootSlug: "handphone-tablet", subName: "Powerbank", priority: 19,
		phrases:  []string{"power bank"},
		keywords: []string{"powerbank", "magsafebank"},
	},
	{
		rootSlug: "handphone-tablet", subName: "Smartwatch", priority: 19,
		phrases:  []string{"smart watch", "smart band", "gelang pintar"},
		keywords: []string{"smartwatch", "smartband"},
	},

	// =========================================================================
	// 3. Ibu & Bayi (IBUBA) — placed above adult Topi/Pakaian so "Topi Bayi" wins!
	// =========================================================================
	{
		rootSlug: "ibu-bayi", subName: "Pakaian Bayi", priority: 22,
		phrases: []string{
			"topi bayi", "topi hangat bayi", "baju bayi", "pakaian bayi", "kaos kaki bayi",
			"sepatu bayi", "jumper bayi", "romper bayi", "sarung tangan bayi", "kupluk bayi", "6-24 bulan", "0-12 bulan",
		},
	},
	{
		rootSlug: "ibu-bayi", subName: "Mainan Bayi", priority: 20,
		phrases: []string{"mainan bayi", "teether bayi", "kerincingan bayi", "rattle bayi"},
	},
	{
		rootSlug: "ibu-bayi", subName: "Perlengkapan Makan Bayi", priority: 20,
		phrases: []string{"botol susu", "empeng", "dot bayi", "sendok bayi", "piring bayi", "mpasi", "slabber", "celemek bayi"},
	},
	{
		rootSlug: "ibu-bayi", subName: "Popok", priority: 20,
		phrases:  []string{"popok bayi", "celana popok"},
		keywords: []string{"popok", "diapers", "pampers"},
	},

	// =========================================================================
	// 4. Fashion Pria (FASPR) & Fashion Wanita (FASWA)
	// =========================================================================
	{
		rootSlug: "fashion-wanita", subName: "Hijab", priority: 20,
		phrases:  []string{"hijab segi empat", "jilbab instan", "kerudung wanita", "pashmina cashmere"},
		keywords: []string{"hijab", "jilbab", "kerudung", "pashmina", "bergo", "khimar", "ciput"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Aksesoris Rambut", priority: 20,
		phrases: []string{
			"jepit rambut", "ikat rambut", "bando rambut", "aksesoris rambut", "pita rambut",
			"kunciran rambut", "tusuk konde", "sisir sirkam", "jepit sanggul",
		},
		keywords: []string{"bando", "jedai", "scrunchie", "bandana", "hairclip", "hairpin"},
	},
	{
		rootSlug: "fashion-pria", subName: "Dasi", priority: 20,
		phrases:  []string{"dasi pria", "dasi anak", "dasi resleting", "dasi kupu", "penjepit dasi", "tie clip", "dasi formal", "dasi sekolah"},
		keywords: []string{"dasi", "necktie", "bowtie", "tieclip"},
	},
	{
		rootSlug: "fashion-pria", subName: "Topi", priority: 18,
		phrases: []string{
			"topi baseball", "topi pantai", "topi wanita", "topi pria", "topi olahraga", "topi rajut",
			"topi rajutan", "topi komando", "topi octagonal", "topi gunung", "bucket hat", "kupluk rajut",
		},
		keywords: []string{"topi", "kupluk", "sunhat", "beret", "beanie", "snapback", "visor"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Tas Wanita", priority: 19,
		phrases: []string{
			"tas wanita", "backpack wanita", "dompet wanita", "sling bag wanita", "shoulder bag wanita",
			"totebag wanita", "tote bag wanita", "handbag wanita", "tas selempang wanita", "tas anak perempuan",
		},
	},
	{
		rootSlug: "fashion-pria", subName: "Tas Pria", priority: 17,
		phrases: []string{
			"tas selempang", "tas ransel", "tas dada", "tas sekolah", "tas tote", "tas travel",
			"ransel gulung", "sling bag", "chest bag", "messenger bag", "waist bag", "dompet pria",
			"dompet kartu", "dompet kulit", "dompet lipat", "tas pria", "tas punggung",
		},
		keywords: []string{"ransel", "backpack", "dompet", "wallet", "totebag", "pouch", "koper"},
	},
	{
		rootSlug: "fashion-pria", subName: "Kemeja", priority: 18,
		phrases:  []string{"kemeja pria", "kemeja lengan", "kemeja flanel", "kemeja batik", "kemeja formal"},
		keywords: []string{"kemeja"},
	},
	{
		rootSlug: "fashion-pria", subName: "Pakaian Dalam Pria", priority: 19,
		phrases:  []string{"kaos kaki", "kaus kaki", "celana dalam", "boxer pria", "stocking"},
		keywords: []string{"socks", "boxer", "singlet"},
	},
	{
		rootSlug: "fashion-pria", subName: "Kaos", priority: 16,
		phrases:  []string{"kaos pria", "kaos wanita", "kaos oblong", "cotton combed", "baju kaos", "t-shirt", "kaos oversize", "kaos polos"},
		keywords: []string{"kaos", "tshirt", "hoodie", "sweater", "crewneck", "jersey"},
	},
	{
		rootSlug: "fashion-pria", subName: "Celana Panjang", priority: 18,
		phrases: []string{"celana panjang", "celana jeans", "celana chino", "celana kerja", "celana kargo", "celana jogger"},
	},
	{
		rootSlug: "fashion-pria", subName: "Celana Pendek", priority: 18,
		phrases: []string{"celana pendek", "boardshort", "celana santai"},
	},
	{
		rootSlug: "fashion-pria", subName: "Jas & Blazer", priority: 18,
		keywords: []string{"jas", "blazer", "rompi", "vest", "jaket", "cardigan", "coat"},
	},
	{
		rootSlug: "fashion-pria", subName: "Sepatu", priority: 18,
		phrases: []string{
			"sarung sepatu", "shoe cover", "pelindung sepatu", "tali sepatu", "sol sepatu", "insole sepatu",
			"sepatu pantofel", "sepatu pria", "sandal pria", "sandal selop",
		},
		keywords: []string{"sepatu", "sandal", "shoelace", "insole"},
	},
	{
		rootSlug: "fashion-pria", subName: "Sneakers", priority: 18,
		keywords: []string{"sneakers", "kanvas"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Atasan", priority: 17,
		phrases:  []string{"atasan wanita", "blouse wanita", "crop top", "tunik wanita"},
		keywords: []string{"blouse", "tunik", "kebaya", "tanktop", "kemben"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Bawahan", priority: 17,
		phrases:  []string{"rok wanita", "celana wanita", "kulot wanita"},
		keywords: []string{"rok", "kulot", "legging", "skirt", "plisket"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Gaun & Dress", priority: 18,
		keywords: []string{"dress", "gaun", "gamis", "daster", "maxi"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Pakaian Tidur", priority: 18,
		phrases:  []string{"baju tidur", "pakaian tidur"},
		keywords: []string{"piyama", "kimono", "lingerie"},
	},
	{
		rootSlug: "fashion-wanita", subName: "Perhiasan", priority: 15,
		phrases: []string{
			"kacamata hitam", "kacamata fashion", "kacamata futuristik", "kacamata wanita", "kacamata pria",
			"kacamata retro", "kacamata anak", "kacamata gaya", "fox eye", "anti silau", "pelindung matahari",
		},
		keywords: []string{"sunglasses", "eyewear", "kacamata"},
	},

	// =========================================================================
	// 5. Perhiasan & Jam Tangan (PEJAT)
	// =========================================================================
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Jam Tangan Wanita", priority: 20,
		phrases: []string{"jam tangan wanita", "jam wanita"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Jam Tangan Pria", priority: 19,
		phrases: []string{"jam tangan", "jam digital", "jam kuarsa", "arloji"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Aksesoris Jam", priority: 19,
		phrases: []string{"strap jam", "tali jam", "kotak jam", "baterai jam"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Kalung", priority: 19,
		phrases:  []string{"kalung wanita", "kalung pria", "kalung liontin", "kalung mutiara", "kalung rantai"},
		keywords: []string{"kalung", "necklace", "choker"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Cincin", priority: 19,
		phrases:  []string{"cincin wanita", "cincin pria", "cincin couple", "cincin titanium"},
		keywords: []string{"cincin"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Anting", priority: 19,
		phrases:  []string{"anting wanita", "anting tusuk", "anting jepit", "anting mutiara"},
		keywords: []string{"anting", "earring", "giwang"},
	},
	{
		rootSlug: "perhiasan-jam-tangan", subName: "Gelang", priority: 19,
		phrases:  []string{"gelang karet", "gelang silikon", "gelang tangan", "gelang kaki", "gelang manik", "gelang couple"},
		keywords: []string{"gelang", "bracelet", "bangle"},
	},

	// =========================================================================
	// 6. Kecantikan & Kesehatan (KECKE)
	// =========================================================================
	{
		rootSlug: "kecantikan-kesehatan", subName: "Alat Medis", priority: 20,
		phrases: []string{
			"masker 3d", "masker kn95", "masker kf94", "masker anak", "masker medis", "masker sekali pakai",
			"masker v-shaped", "masker mulut", "masker pelajar", "kacamata baca", "anti-blue light", "anti radiasi",
			"earplug", "plester luka", "kotak obat", "termometer",
		},
		keywords: []string{"kn95", "kf94", "duckbill"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Makeup", priority: 19,
		phrases: []string{
			"cermin makeup", "cermin rias", "kuas makeup", "spons makeup", "beauty blender",
			"bulu mata", "lip tint", "lip gloss", "pensil alis", "tas kosmetik", "pouch makeup",
		},
		keywords: []string{"makeup", "lipstik", "eyeliner", "mascara", "eyeshadow", "blushon", "cushion", "foundation", "kosmetik"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Perawatan Wajah", priority: 18,
		phrases:  []string{"sheet mask", "masker wajah", "sabun wajah", "facial wash", "krim wajah", "sunscreen", "pelembab wajah"},
		keywords: []string{"skincare", "serum", "toner", "moisturizer", "acne"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Perawatan Tubuh", priority: 18,
		phrases:  []string{"stiker tato", "tato temporer", "body lotion", "body wash", "sabun mandi", "hand cream"},
		keywords: []string{"tato", "tattoo", "deodorant", "lulur", "scrub"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Parfum", priority: 19,
		phrases:  []string{"botol parfum", "parfum pria", "parfum wanita", "body mist"},
		keywords: []string{"parfum", "perfume", "cologne", "fragrance"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Perawatan Rambut", priority: 18,
		phrases:  []string{"sisir rambut", "vitamin rambut", "catok rambut", "hair dryer"},
		keywords: []string{"shampoo", "conditioner", "pomade", "hairtonic"},
	},
	{
		rootSlug: "kecantikan-kesehatan", subName: "Alat Cukur", priority: 19,
		phrases: []string{"alat cukur", "pisau cukur", "shaver"},
	},

	// =========================================================================
	// 7. Olahraga & Outdoor (OLAOU)
	// =========================================================================
	{
		rootSlug: "olahraga-outdoor", subName: "Renang", priority: 22,
		phrases:  []string{"kacamata renang", "topi renang", "baju renang", "celana renang", "pelampung renang"},
		keywords: []string{"renang", "swimming", "goggles"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Bersepeda", priority: 21,
		phrases:  []string{"kacamata sport", "kacamata sepeda", "polarized bicycle", "sarung tangan sepeda", "lampu sepeda", "helm sepeda"},
		keywords: []string{"bicycle", "cycling", "sepeda"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Yoga & Pilates", priority: 20,
		phrases:  []string{"yoga resistance", "matras yoga", "bola yoga"},
		keywords: []string{"yoga", "pilates"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Alat Fitness", priority: 19,
		phrases:  []string{"alat olahraga", "alat fitness", "resistance band", "tali skipping", "hand grip"},
		keywords: []string{"fitness", "gym", "dumbbell", "skipping", "pushup"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Camping", priority: 18,
		phrases:  []string{"tenda camping", "jas hujan", "raincoat", "sleeping bag", "senter outdoor", "kompor portable"},
		keywords: []string{"camping", "hiking", "karabiner", "carabiner"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Sepak Bola", priority: 18,
		phrases: []string{"sepak bola", "bola futsal", "deker bola", "sepatu bola"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Raket & Bola", priority: 18,
		phrases:  []string{"raket badminton", "raket tenis", "bola tenis", "tenis meja"},
		keywords: []string{"badminton", "bulutangkis", "pingpong", "shuttlecock"},
	},
	{
		rootSlug: "olahraga-outdoor", subName: "Memancing", priority: 19,
		phrases:  []string{"alat pancing", "joran pancing", "umpan pancing", "senar pancing"},
		keywords: []string{"pancing", "memancing", "fishing"},
	},

	// =========================================================================
	// 8. Hobi & Koleksi (HOBKO) & Buku & Alat Tulis (BUALT)
	// =========================================================================
	{
		rootSlug: "hobi-koleksi", subName: "Merchandise", priority: 19,
		phrases: []string{
			"pin bros", "bros ultraman", "bros anime", "bros kartun", "badge kreatif", "pin enamel",
			"tinplate badge", "lightstick", "photocard holder", "merchandise anime", "merchandise kpop",
		},
		keywords: []string{"bros", "brooch", "badge", "pin", "merchandise"},
	},
	{
		rootSlug: "hobi-koleksi", subName: "Action Figure", priority: 20,
		phrases:  []string{"action figure", "blind box", "blindbox", "figur anime", "patung mini", "miniatur anime"},
		keywords: []string{"figurine", "nendoroid", "gundam"},
	},
	{
		rootSlug: "hobi-koleksi", subName: "Mainan Hobi", priority: 18,
		phrases:  []string{"mainan anak", "mainan edukasi", "mainan simulasi", "boneka lucu", "squishy", "fidget spinner", "lego block", "puzzle"},
		keywords: []string{"mainan", "boneka", "plushie", "rubik", "slime"},
	},
	{
		rootSlug: "hobi-koleksi", subName: "Koleksi Kartu", priority: 19,
		phrases: []string{"kartu pokemon", "kartu koleksi", "trading card", "photocard", "sleeve kartu"},
	},
	{
		rootSlug: "hobi-koleksi", subName: "Diecast", priority: 19,
		phrases:  []string{"mobil diecast", "hot wheels"},
		keywords: []string{"diecast", "hotwheels", "tomica"},
	},
	{
		rootSlug: "hobi-koleksi", subName: "Board Game", priority: 19,
		phrases: []string{"board game", "kartu uno", "kartu remi", "catur", "monopoli"},
	},
	{
		rootSlug: "buku-alat-tulis", subName: "Alat Tulis Kantor", priority: 18,
		phrases: []string{
			"stiker kartun", "stiker lucu", "stiker anime", "stiker tahan air", "stiker dekorasi",
			"pulpen gel", "kotak pensil", "tempat pensil", "alat tulis", "correction tape", "klip kertas",
		},
		keywords: []string{"stiker", "sticker", "pulpen", "pena", "pensil", "penghapus", "rautan", "penggaris", "spidol", "stabilo", "stapler", "lakban", "selotip"},
	},
	{
		rootSlug: "buku-alat-tulis", subName: "Kertas & Buku Tulis", priority: 19,
		phrases:  []string{"buku catatan", "buku tulis", "sticky notes", "memo tempel", "buku diary", "buku agenda"},
		keywords: []string{"notebook", "binder", "looseleaf", "amplop"},
	},
	{
		rootSlug: "buku-alat-tulis", subName: "Alat Gambar", priority: 19,
		phrases: []string{"crayon", "pensil warna", "cat air", "cat akrilik", "kuas lukis", "buku gambar", "kanvas lukis"},
	},
	{
		rootSlug: "buku-alat-tulis", subName: "Kalkulator", priority: 20,
		keywords: []string{"kalkulator", "calculator"},
	},

	// =========================================================================
	// 9. Rumah Tangga & Dapur (RUTAD)
	// =========================================================================
	{
		rootSlug: "rumah-tangga-dapur", subName: "Sprei & Bedcover", priority: 20,
		phrases:  []string{"bantal lateks", "bantal leher", "bantal tidur", "sarung bantal", "sprei kasur", "selimut bulu"},
		keywords: []string{"bantal", "guling", "sprei", "bedcover", "selimut"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Dekorasi", priority: 18,
		phrases:  []string{"ornamen natal", "hiasan pohon", "hiasan dinding", "hiasan meja", "dekorasi rumah", "dekorasi kamar", "bingkai foto", "bunga palsu"},
		keywords: []string{"ornamen", "pajangan", "vas", "akuarium", "lilin"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Peralatan Dapur", priority: 19,
		phrases:  []string{"botol minum", "kotak makan", "lunch box", "gelas kopi", "pisau dapur", "talenan", "sendok garpu", "sedotan stainless"},
		keywords: []string{"tumbler", "termos", "mug", "piring", "mangkok", "wajan", "panci", "spatula"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Penyimpanan", priority: 18,
		phrases:  []string{"kotak penyimpanan", "storage box", "rak penyimpanan", "gantungan baju", "kait tempel", "hook tempel", "tas penyimpanan", "organizer"},
		keywords: []string{"hanger", "keranjang", "container"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Alat Kebersihan", priority: 19,
		phrases:  []string{"kain lap", "lap microfiber", "sikat pembersih", "tempat sampah", "kantong sampah", "kemoceng"},
		keywords: []string{"sapu", "pel", "spons"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Perlengkapan Kamar Mandi", priority: 19,
		phrases:  []string{"handuk mandi", "rak kamar mandi", "tempat sabun", "sikat gigi", "keset kamar mandi", "shower puff"},
		keywords: []string{"handuk", "keset"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Lampu & Listrik", priority: 19,
		phrases:  []string{"lampu tidur", "lampu led", "lampu meja", "lampu hias", "stop kontak", "kipas angin mini", "kipas portable"},
		keywords: []string{"bohlam", "lampu"},
	},
	{
		rootSlug: "rumah-tangga-dapur", subName: "Alat Pertukangan", priority: 19,
		phrases:  []string{"obeng set", "kunci inggris", "meteran tukang", "lem tembak"},
		keywords: []string{"obeng", "tang", "palu", "bor", "gembok"},
	},

	// =========================================================================
	// 10. Komputer & Laptop (KOMLA), Kamera (KAMAK), Otomotif (OTOMO), Makanan (MAKMI)
	// =========================================================================
	{
		rootSlug: "komputer-laptop", subName: "Aksesoris PC", priority: 19,
		phrases:  []string{"penutup headphone", "headphone cover", "earpad", "tas laptop", "sleeve laptop", "stand laptop", "usb hub", "mouse pad", "mousepad", "tws"},
		keywords: []string{"headphone", "headset", "earphone", "earbuds", "mousepad", "webcam", "microphone"},
	},
	{
		rootSlug: "komputer-laptop", subName: "Keyboard & Mouse", priority: 19,
		phrases:  []string{"mouse wireless", "mouse gaming", "keyboard mechanical", "keycaps"},
		keywords: []string{"keyboard", "mouse"},
	},
	{
		rootSlug: "komputer-laptop", subName: "Storage", priority: 19,
		phrases:  []string{"flash disk", "harddisk eksternal"},
		keywords: []string{"flashdisk", "ssd", "hdd"},
	},
	{
		rootSlug: "kamera-aksesoris", subName: "Tripod & Monopod", priority: 19,
		keywords: []string{"tripod", "monopod", "tongsis", "gimbal"},
	},
	{
		rootSlug: "kamera-aksesoris", subName: "Lighting & Studio", priority: 19,
		phrases: []string{"ring light", "lampu studio", "softbox"},
	},
	{
		rootSlug: "otomotif", subName: "Aksesoris Motor", priority: 19,
		phrases: []string{"sarung tangan motor", "masker motor", "balaclava", "jaring helm", "kanebo", "cover motor", "spion motor"},
	},
	{
		rootSlug: "otomotif", subName: "Helm", priority: 19,
		phrases:  []string{"helm motor", "kaca helm", "visor helm"},
		keywords: []string{"helm"},
	},
	{
		rootSlug: "otomotif", subName: "Aksesoris Mobil", priority: 19,
		phrases: []string{"parfum mobil", "holder mobil", "bantal mobil", "aksesoris mobil", "pelindung matahari mobil"},
	},
	{
		rootSlug: "makanan-minuman", subName: "Cemilan", priority: 19,
		keywords: []string{"snack", "cemilan", "keripik", "biskuit", "kue"},
	},
	{
		rootSlug: "makanan-minuman", subName: "Cokelat & Permen", priority: 19,
		keywords: []string{"cokelat", "coklat", "permen", "gummy"},
	},
	{
		rootSlug: "makanan-minuman", subName: "Kopi & Teh", priority: 19,
		phrases: []string{"biji kopi", "kopi bubuk", "teh hijau", "teh herbal"},
	},
}

// ClassifyProduct resolves the most relevant Loopa root Category & Subcategory (and its exact 5-letter code)
// from Sentrix's synced product_categories catalog.
func ClassifyProduct(
	productName, currentCategory, currentSubcategory, requestedCategoryID, requestedSubcategoryID string,
	catalog []CategoryItem,
) ClassificationResult {
	if len(catalog) == 0 {
		code := CategoryCode(firstNonEmptyStr(currentSubcategory, currentCategory), productName)
		return ClassificationResult{
			CategoryName:    firstNonEmptyStr(currentCategory, "General"),
			CategoryCode:    code,
			SubcategoryName: currentSubcategory,
			SubcategoryCode: code,
		}
	}

	byID := make(map[string]CategoryItem, len(catalog))
	rootsByID := make(map[string]CategoryItem)
	rootsBySlug := make(map[string]CategoryItem)
	var subs []CategoryItem

	for _, c := range catalog {
		byID[c.ID] = c
		if c.ParentID == "" || c.Level == 0 {
			rootsByID[c.ID] = c
			rootsBySlug[strings.ToLower(c.Slug)] = c
		} else {
			subs = append(subs, c)
		}
	}
	for i := range subs {
		if p, ok := rootsByID[subs[i].ParentID]; ok {
			subs[i].ParentName = p.Name
			subs[i].ParentCode = p.Code
		}
	}

	makeResult := func(sub CategoryItem) ClassificationResult {
		root := rootsByID[sub.ParentID]
		if root.ID == "" {
			return ClassificationResult{
				CategoryID:   sub.ID,
				CategoryName: sub.Name,
				CategoryCode: sub.Code,
			}
		}
		return ClassificationResult{
			CategoryID:      root.ID,
			CategoryName:    root.Name,
			CategoryCode:    root.Code,
			SubcategoryID:   sub.ID,
			SubcategoryName: sub.Name,
			SubcategoryCode: sub.Code,
		}
	}

	// 1. Explicit SubcategoryID match
	if id := strings.TrimSpace(requestedSubcategoryID); id != "" {
		if sub, ok := byID[id]; ok && sub.ParentID != "" {
			return makeResult(sub)
		}
	}

	// 2. Explicit CategoryID match -> pick best matching subcategory inside that root
	if id := strings.TrimSpace(requestedCategoryID); id != "" {
		if item, ok := byID[id]; ok {
			if item.ParentID != "" {
				return makeResult(item)
			}
			if best, ok := bestSubcategoryInRoot(productName, currentSubcategory, item.ID, subs, rootsByID); ok {
				return makeResult(best)
			}
			return ClassificationResult{
				CategoryID:   item.ID,
				CategoryName: item.Name,
				CategoryCode: item.Code,
			}
		}
	}

	// 3. Exact non-generic Subcategory Name / Code / Slug match
	cleanSub := strings.TrimSpace(currentSubcategory)
	if cleanSub != "" && !isGenericCategoryLabel(cleanSub) {
		for _, sub := range subs {
			if strings.EqualFold(sub.Name, cleanSub) || strings.EqualFold(sub.Code, cleanSub) || strings.EqualFold(sub.Slug, cleanSub) {
				return makeResult(sub)
			}
		}
	}

	// 4. Score productName against Loopa keyword/phrase rules & subcategory token overlap
	if best, score := scoreProductAgainstSubcategories(productName, subs, rootsByID); score > 0 {
		return makeResult(best)
	}

	// 5. Exact non-generic Root Category Name / Code match -> refine within root
	cleanCat := strings.TrimSpace(currentCategory)
	if cleanCat != "" && !isGenericCategoryLabel(cleanCat) {
		for _, sub := range subs {
			if strings.EqualFold(sub.Name, cleanCat) || strings.EqualFold(sub.Code, cleanCat) {
				return makeResult(sub)
			}
		}
		for _, root := range rootsByID {
			if strings.EqualFold(root.Name, cleanCat) || strings.EqualFold(root.Code, cleanCat) || strings.EqualFold(root.Slug, cleanCat) {
				if best, ok := bestSubcategoryInRoot(productName, currentSubcategory, root.ID, subs, rootsByID); ok {
					return makeResult(best)
				}
				return ClassificationResult{
					CategoryID:   root.ID,
					CategoryName: root.Name,
					CategoryCode: root.Code,
				}
			}
		}
	}

	// 6. Safe fallback to Merchandise / Alat Tulis / Atasan depending on available Loopa subcategories
	for _, fallbackName := range []string{"Merchandise", "Dekorasi", "Atasan", "Kaos"} {
		for _, sub := range subs {
			if strings.EqualFold(sub.Name, fallbackName) {
				return makeResult(sub)
			}
		}
	}
	if len(subs) > 0 {
		return makeResult(subs[0])
	}
	return ClassificationResult{
		CategoryName: catalog[0].Name,
		CategoryCode: catalog[0].Code,
	}
}

func bestSubcategoryInRoot(productName, subHint, rootID string, subs []CategoryItem, rootsByID map[string]CategoryItem) (CategoryItem, bool) {
	var filtered []CategoryItem
	for _, s := range subs {
		if s.ParentID == rootID {
			if subHint != "" && (strings.EqualFold(s.Name, subHint) || strings.EqualFold(s.Code, subHint)) {
				return s, true
			}
			filtered = append(filtered, s)
		}
	}
	if len(filtered) == 0 {
		return CategoryItem{}, false
	}
	if best, score := scoreProductAgainstSubcategories(productName, filtered, rootsByID); score > 0 {
		return best, true
	}
	return filtered[0], true
}

func scoreProductAgainstSubcategories(productName string, subs []CategoryItem, rootsByID map[string]CategoryItem) (CategoryItem, int) {
	normText, tokenSet := normalizeProductSearchText(productName)
	if normText == "" {
		return CategoryItem{}, 0
	}

	// Map each subcategory to rule scores
	subScore := make(map[string]int, len(subs))
	for _, sub := range subs {
		root := rootsByID[sub.ParentID]
		rootSlug := strings.ToLower(root.Slug)
		subLower := strings.ToLower(sub.Name)

		score := 0
		// Direct subcategory name appearance in product title
		subNorm, subTokens := normalizeProductSearchText(sub.Name)
		if subNorm != "" && len(subNorm) >= 4 && containsPhrase(normText, subNorm) {
			score += 26
		} else if len(subTokens) >= 2 {
			matched := 0
			for tok := range subTokens {
				if len(tok) >= 4 && tokenSet[tok] {
					matched++
				}
			}
			if matched >= 2 {
				score += 18
			}
		}

		for _, rule := range loopaKeywordRules {
			if rule.rootSlug != "" && rootSlug != "" && rule.rootSlug != rootSlug {
				continue
			}
			if !strings.EqualFold(rule.subName, subLower) {
				continue
			}
			ruleHit := false
			for _, ph := range rule.phrases {
				phNorm, _ := normalizeProductSearchText(ph)
				if phNorm != "" && containsPhrase(normText, phNorm) {
					score += 30
					// Extra boost if phrase appears in the first 36 chars (primary product noun in Indonesian titles!)
					head := normText
					if len(head) > 40 {
						head = head[:40]
					}
					if strings.Contains(head, phNorm) {
						score += 14
					}
					ruleHit = true
				}
			}
			for _, kw := range rule.keywords {
				kwNorm := strings.ToLower(strings.TrimSpace(kw))
				if tokenSet[kwNorm] {
					score += 18
					head := normText
					if len(head) > 32 {
						head = head[:32]
					}
					if containsPhrase(head, kwNorm) {
						score += 10
					}
					ruleHit = true
				}
			}
			if ruleHit {
				score += rule.priority
			}
		}

		if score > 0 {
			subScore[sub.ID] = score
		}
	}

	var best CategoryItem
	bestScore := 0
	for _, sub := range subs {
		sc := subScore[sub.ID]
		if sc > bestScore {
			bestScore = sc
			best = sub
		}
	}
	return best, bestScore
}

func isGenericCategoryLabel(label string) bool {
	u := strings.ToUpper(strings.TrimSpace(label))
	if genericCategories[u] {
		return true
	}
	switch u {
	case "APPAREL", "FASHION", "ACCESSORIES", "AKSESORIS":
		return true
	}
	return false
}

func normalizeProductSearchText(s string) (string, map[string]bool) {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	fields := strings.Fields(b.String())
	tokSet := make(map[string]bool, len(fields))
	for _, f := range fields {
		tokSet[f] = true
	}
	return strings.Join(fields, " "), tokSet
}

func containsPhrase(normText, normPhrase string) bool {
	if normText == normPhrase {
		return true
	}
	paddedText := " " + normText + " "
	paddedPhrase := " " + normPhrase + " "
	return strings.Contains(paddedText, paddedPhrase)
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
