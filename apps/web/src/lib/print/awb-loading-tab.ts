// The waiting screen of the airway-bill tab (an about:blank tab this page
// opened, so it is ours to draw in) while Shopee prepares the resi.

export type AwbLoadingText = {
  title: string; // tab title and heading
  subtitle: string; // e.g. "12 pesanan"
  steps: [fetch: string, merge: string, open: string];
  hint: string; // e.g. "Shopee bisa butuh sampai 20 detik"
  elapsed: (seconds: number) => string;
};

export type AwbLoadingTab = {
  step: (index: 0 | 1 | 2) => void;
  stop: () => void;
};

const CSS = `
:root{--bg:#EEF2F7;--card:#fff;--ink:#0F172A;--muted:#64748B;--line:#E2E8F0;--brand:#EE4D2D;--brand2:#FF7337;--ok:#16A34A}
@media (prefers-color-scheme:dark){:root{--bg:#0B1120;--card:#111827;--ink:#F1F5F9;--muted:#94A3B8;--line:#1F2937}}
*{box-sizing:border-box}
html,body{margin:0;height:100%;background:var(--bg);color:var(--ink);font:14px/1.45 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
body{display:flex;align-items:center;justify-content:center;padding:16px}
.card{width:100%;max-width:400px;background:var(--card);border:1px solid var(--line);border-radius:20px;padding:28px 24px 22px;box-shadow:0 20px 50px -20px rgba(15,23,42,.25);text-align:center}
.icon{position:relative;width:76px;height:76px;margin:0 auto 18px}
.ring{position:absolute;inset:0;border-radius:50%;border:3px solid var(--line);border-top-color:var(--brand);animation:spin 1s linear infinite}
.doc{position:absolute;inset:18px 21px;background:linear-gradient(180deg,var(--brand2),var(--brand));border-radius:5px;animation:bob 1.6s ease-in-out infinite}
.doc::before,.doc::after{content:"";position:absolute;left:6px;right:6px;height:3px;border-radius:2px;background:rgba(255,255,255,.85)}
.doc::before{top:9px}.doc::after{top:16px;right:12px}
h1{margin:0;font-size:17px;font-weight:700}
.sub{margin:4px 0 0;color:var(--muted);font-size:13px}
.bar{margin:20px 0 6px;height:6px;border-radius:99px;background:var(--line);overflow:hidden}
.fill{height:100%;width:4%;border-radius:99px;background:linear-gradient(90deg,var(--brand2),var(--brand));transition:width .6s ease}
.meta{display:flex;justify-content:space-between;color:var(--muted);font-size:12px}
ol{list-style:none;margin:18px 0 0;padding:0;text-align:left}
li{display:flex;align-items:center;gap:10px;padding:7px 0;color:var(--muted);font-size:13px}
li .dot{flex:none;width:20px;height:20px;border-radius:50%;border:2px solid var(--line);display:grid;place-items:center;font-size:11px;font-weight:700;color:#fff}
li.active{color:var(--ink);font-weight:600}
li.active .dot{border-color:var(--brand);border-top-color:transparent;animation:spin .8s linear infinite}
li.done{color:var(--ink)}
li.done .dot{background:var(--ok);border-color:var(--ok)}
li.done .dot::after{content:"✓"}
@keyframes spin{to{transform:rotate(360deg)}}
@keyframes bob{50%{transform:translateY(-3px)}}
@media (prefers-reduced-motion:reduce){*{animation:none!important;transition:none!important}}
`;

/** Draws the waiting screen in `tab`; null when the tab cannot be drawn in. */
export function showAwbLoading(tab: Window, text: AwbLoadingText): AwbLoadingTab | null {
  let d: Document;
  try {
    d = tab.document;
    d.open();
    d.write(
      `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>${CSS}</style></head>` +
        `<body><main class="card"><div class="icon"><div class="ring"></div><div class="doc"></div></div>` +
        `<h1 id="h"></h1><p class="sub" id="s"></p>` +
        `<div class="bar"><div class="fill" id="f"></div></div><div class="meta"><span id="hint"></span><span id="t"></span></div>` +
        `<ol id="steps"></ol></main></body></html>`,
    );
    d.close();
  } catch {
    return null;
  }
  const $ = (id: string) => d.getElementById(id);
  d.title = text.title;
  $("h")!.textContent = text.title;
  $("s")!.textContent = text.subtitle;
  $("hint")!.textContent = text.hint;
  const items = text.steps.map((label) => {
    const li = d.createElement("li");
    const dot = d.createElement("span");
    dot.className = "dot";
    const span = d.createElement("span");
    span.textContent = label;
    li.append(dot, span);
    $("steps")!.appendChild(li);
    return li;
  });

  const started = Date.now();
  let current = 0;
  const floor = [4, 75, 95]; // progress when each step starts
  const tick = () => {
    const s = (Date.now() - started) / 1000;
    $("t")!.textContent = text.elapsed(Math.floor(s));
    // Shopee gives no progress: ease toward 70% over ~20 s, then jump per step.
    const guess = current === 0 ? floor[0] + 66 * (1 - Math.exp(-s / 8)) : floor[current];
    ($("f") as HTMLElement).style.width = `${Math.max(guess, floor[current])}%`;
  };
  const step = (index: 0 | 1 | 2) => {
    current = index;
    items.forEach((li, i) => (li.className = i < index ? "done" : i === index ? "active" : ""));
    tick();
  };
  step(0);
  const timer = window.setInterval(() => {
    try {
      tick();
    } catch {
      window.clearInterval(timer); // the tab was closed
    }
  }, 250);
  return { step, stop: () => window.clearInterval(timer) };
}
