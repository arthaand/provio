/* eslint-disable @typescript-eslint/no-require-imports -- Node CommonJS build script */
// Scopes PROViO's global CSS under .pv-scope so it cannot leak into PROVIO.
// usage (from apps/web): node scripts/scope-insight-css.cjs . src/features/insight/styles/provio-scoped.css src/features/insight/styles/provio-globals.src.css src/features/insight/styles/provio-dashboard.src.css
const path = require("path");
const fs = require("fs");
const [webRoot, out, ...inputs] = process.argv.slice(2);
const postcss = require(path.resolve(webRoot, "node_modules/postcss"));
const SCOPE = ".pv-scope";

function scopeSelector(sel) {
  sel = sel.trim();
  if (sel === "*") return `${SCOPE}, ${SCOPE} *`;
  if (/^(:root|html|body)$/.test(sel)) return SCOPE;
  const m = sel.match(/^(?::root|html|body)\s+(.*)$/);
  if (m) return `${SCOPE} ${m[1]}`;
  if (/^(?::root|html|body)([.:#[].*)$/.test(sel)) return SCOPE + sel.replace(/^(?::root|html|body)/, "");
  return `${SCOPE} ${sel}`;
}

let css = "";
for (const file of inputs) {
  const root = postcss.parse(fs.readFileSync(file, "utf8"), { from: file });
  root.walkRules((rule) => {
    let p = rule.parent;
    while (p && p.type !== "root") {
      if (p.type === "atrule" && /keyframes$/i.test(p.name)) return;
      p = p.parent;
    }
    const universal = rule.selectors.some((x) => x.trim() === "*");
    rule.selectors = rule.selectors.map(scopeSelector);
    // The "*" reset goes into Tailwind's base layer: it still clears browser
    // margins, but PROVIO components inside the scope (Tailwind utilities,
    // e.g. the date range filter) keep their padding and margins. Unlayered,
    // it would beat every utility class.
    if (universal && rule.parent.type === "root") {
      const layer = postcss.atRule({ name: "layer", params: "base" });
      rule.replaceWith(layer);
      layer.append(rule);
    }
  });
  // Web fonts are loaded by PROVIO; drop remote @import statements.
  root.walkAtRules("import", (at) => at.remove());
  css += `/* ---- scoped from ${path.basename(file)} ---- */\n` + root.toString() + "\n";
}
fs.writeFileSync(out, "/* GENERATED from PROViO CSS by scripts/scope-insight-css.cjs. Do not edit by hand. */\n" + css);
console.log("wrote", out, css.length, "bytes");
