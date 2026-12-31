#!/usr/bin/env node
// i18n ratchet: user-visible text must go through the locale helpers, so every new
// screen works in Indonesian and English (see CLAUDE.md, "Multilanguage").
//
// It parses every src/**/*.tsx with the TypeScript compiler and counts Indonesian text
// written straight into the UI:
//   - JSX text:                 <p>Simpan perubahan</p>
//   - user-facing attributes:   placeholder="Cari produk", title=, aria-label=, alt=, label=, ...
//   - user-facing object props: { label: "Semua Gudang" }, hint:, description:, ...
// Text inside t("id", "en") / tr("key") is fine: it is an argument, not JSX text.
//
// Existing files are held to the counts in scripts/i18n-baseline.json (legacy screens are
// translated over time). The check fails when a file has more hardcoded Indonesian than its
// baseline, or when a file missing from the baseline has any.
//
//   npm run lint:i18n                 check
//   npm run lint:i18n -- --update     record the current counts (after translating a screen)
//   npm run lint:i18n -- --list FILE  print the hardcoded strings of one file
import { readFileSync, writeFileSync, readdirSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const SRC = join(ROOT, "src");
const BASELINE = join(ROOT, "scripts", "i18n-baseline.json");

// Dictionaries and locale plumbing hold Indonesian on purpose.
const SKIP_DIRS = [join("src", "lib", "i18n")];

const USER_ATTRS = new Set(["placeholder", "title", "aria-label", "alt", "label", "description", "subtitle", "hint", "note", "header", "emptyMessage", "message", "tooltip", "confirmLabel", "cancelLabel", "text"]);
const USER_PROPS = new Set(["label", "title", "description", "subtitle", "hint", "note", "header", "placeholder", "message", "emptyMessage", "tooltip", "text", "sub", "summary", "helper", "caption"]);

// Words that mark Indonesian UI text (avoiding words that are also English).
const ID_WORDS =
  /\b(yang|dan|untuk|dengan|belum|sudah|tidak|dari|pada|akan|atau|ini|itu|anda|kami|pesanan|harga|simpan|hapus|tambah|tambahkan|cari|pilih|semua|tutup|batal|batalkan|kirim|gagal|berhasil|memuat|silakan|klik|lihat|ubah|daftar|tanggal|jumlah|stok|gudang|toko|produk|biaya|laba|penjualan|pembelian|pengiriman|periode|hari|bulan|minggu|rincian|catatan|keterangan|terakhir|baru|lama|aktif|nonaktif|dipilih|tersedia|kosong|perlu|sedang|selesai|menunggu|dibuat|diperbarui|pengaturan|masuk|keluar|saldo|kas|aset|kewajiban|pemasok|pelanggan|penghasilan|potongan|rekomendasi|tampilkan|unduh|unggah|salin)\b/i;

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    const rel = relative(ROOT, p);
    if (SKIP_DIRS.some((d) => rel === d || rel.startsWith(d + sep))) continue;
    if (statSync(p).isDirectory()) walk(p, out);
    else if (name.endsWith(".tsx") && !name.endsWith(".test.tsx")) out.push(p);
  }
  return out;
}

const isIndonesian = (text) => {
  const s = text.replace(/\s+/g, " ").trim();
  return s.length >= 3 && /[a-z]/i.test(s) && ID_WORDS.test(s);
};

function findings(file) {
  const src = ts.createSourceFile(file, readFileSync(file, "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  const out = [];
  const add = (node, text) => {
    const { line } = src.getLineAndCharacterOfPosition(node.getStart(src));
    out.push({ line: line + 1, text: text.replace(/\s+/g, " ").trim().slice(0, 120) });
  };
  const visit = (node) => {
    if (ts.isJsxText(node)) {
      if (isIndonesian(node.text)) add(node, node.text);
    } else if (ts.isJsxAttribute(node) && node.initializer && ts.isStringLiteral(node.initializer)) {
      const name = node.name.getText(src);
      if (USER_ATTRS.has(name) && isIndonesian(node.initializer.text)) add(node, `${name}="${node.initializer.text}"`);
    } else if (
      ts.isPropertyAssignment(node) &&
      (ts.isStringLiteral(node.initializer) || ts.isNoSubstitutionTemplateLiteral(node.initializer)) &&
      USER_PROPS.has(node.name.getText(src).replace(/["']/g, ""))
    ) {
      if (isIndonesian(node.initializer.text)) add(node, `${node.name.getText(src)}: "${node.initializer.text}"`);
    }
    ts.forEachChild(node, visit);
  };
  visit(src);
  return out;
}

const args = process.argv.slice(2);
const files = walk(SRC).sort();

if (args[0] === "--list") {
  const target = join(ROOT, args[1] ?? "");
  for (const f of findings(target)) console.log(`${relative(ROOT, target)}:${f.line}  ${f.text}`);
  process.exit(0);
}

const counts = {};
for (const f of files) {
  const n = findings(f).length;
  if (n > 0) counts[relative(ROOT, f).split(sep).join("/")] = n;
}

if (args[0] === "--update") {
  writeFileSync(BASELINE, JSON.stringify(counts, null, 2) + "\n");
  const total = Object.values(counts).reduce((a, b) => a + b, 0);
  console.log(`i18n baseline updated: ${Object.keys(counts).length} files, ${total} hardcoded Indonesian strings left to translate.`);
  process.exit(0);
}

let baseline = {};
try {
  baseline = JSON.parse(readFileSync(BASELINE, "utf8"));
} catch {
  console.error("scripts/i18n-baseline.json is missing: run `npm run lint:i18n -- --update` once.");
  process.exit(1);
}

const failures = [];
const improved = [];
for (const [file, n] of Object.entries(counts)) {
  const allowed = baseline[file] ?? 0;
  if (n > allowed) failures.push({ file, n, allowed });
}
for (const [file, allowed] of Object.entries(baseline)) {
  if ((counts[file] ?? 0) < allowed) improved.push(file);
}

if (failures.length > 0) {
  console.error("Hardcoded Indonesian UI text found. Wrap it in t(\"…\", \"…\") from useLocale() (or a tr() dictionary key):\n");
  for (const { file, n, allowed } of failures) {
    console.error(`  ${file}: ${n} (allowed ${allowed})`);
    const list = findings(join(ROOT, file));
    for (const f of list.slice(0, 15)) console.error(`    ${file}:${f.line}  ${f.text}`);
    if (list.length > 15) console.error(`    … ${list.length - 15} more (npm run lint:i18n -- --list ${file})`);
  }
  console.error("\nSee CLAUDE.md, \"Multilanguage\".");
  process.exit(1);
}

const total = Object.values(counts).reduce((a, b) => a + b, 0);
console.log(`i18n ok: no new hardcoded Indonesian UI text (${total} legacy strings left in ${Object.keys(counts).length} files).`);
if (improved.length > 0) {
  console.log(`${improved.length} file(s) now have fewer than their baseline; lock that in with \`npm run lint:i18n -- --update\`.`);
}
