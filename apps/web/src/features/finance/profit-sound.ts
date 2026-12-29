// Sounds for a change of the operating profit in the Finance profit popup: a bright chime
// and "Yey, profit masuk!" when it rises, a falling tone and "Yah, profit turun" when it
// drops. Synthesised with Web Audio (no files) and spoken with the browser's speech.

let ctx: AudioContext | null = null;

const SOUND_KEY = "provio_profit_sound";
const MESSAGE_KEY = "provio_profit_message";

/** A message for a profit rise; `{amount}` is replaced by the amount (Rp…). */
export type ProfitMessage = { id: string; title: string; message: string };

export const PROFIT_MESSAGES: ProfitMessage[] = [
  { id: "yey", title: "Yey, profit masuk! 🎉", message: "Profit {amount} masuk." },
  { id: "duit-datang", title: "Duit Datang! 💸", message: "Cieee, saldo makin tebal. Profit {amount} berhasil masuk!" },
  { id: "horee-cuan", title: "Horeee, Cuan! 🤑", message: "Dompet tersenyum, rekening ikut bahagia!" },
  { id: "bukan-mimpi", title: "Bukan Mimpi! 😂", message: "Ternyata jualan bisa menghasilkan. Profit {amount} masuk!" },
  { id: "makin-tajir", title: "Makin Tajir! 🚀", message: "Pelan-pelan saja, yang penting profit terus bertambah!" },
  { id: "uang-tidak-bohong", title: "Uang Tidak Bohong 💰", message: "Kerja kerasmu berbuah cuan {amount}!" },
  { id: "sultan", title: "Sultan Mode ON 👑", message: "Wah, ada tambahan amunisi buat jadi sultan!" },
  { id: "cuan-menyerang", title: "Cuan Menyerang! 🔥", message: "Profit masuk! Jangan lupa traktir diri sendiri." },
  { id: "mie-ayam", title: "Mie Ayam Naik Level 🍜", message: "Profit hari ini cukup buat upgrade topping!" },
  { id: "alarm-kekayaan", title: "Alarm Kekayaan! 🚨", message: "Ada uang masuk, jangan-jangan calon miliarder nih!" },
  { id: "senyum-dulu", title: "Senyum Dulu 😁", message: "Profit bertambah, beban hidup berkurang sedikit!" },
];

/** "random" picks another message every time. */
export const RANDOM_MESSAGE = "random";

export const PROFIT_DOWN: ProfitMessage = { id: "turun", title: "Yah, profit turun 📉", message: "Profit turun {amount}." };

export type ProfitSnapshot = {
  net_sales?: number;
  refund_total?: number;
  returning_total?: number;
  cogs?: number;
  total_marketplace_fees?: number;
  ad_spend?: number;
  configured_cost_rules_amt?: number;
  posted_expenses_amt?: number;
  cancelled_orders?: number;
  total_orders?: number;
};

export type ProfitDropDriver = {
  key: "ads" | "cancelled" | "refund" | "marketplace_fees" | "opex" | "cogs" | "sales_drop";
  label: string;
  amount: number;
};

export type ProfitDropLogEntry = {
  id: string;
  recordedAt: string;
  date: string;
  storeScope: string;
  storeLabel: string;
  delta: number;
  profitBefore: number;
  profitAfter: number;
  reason: string;
  drivers: ProfitDropDriver[];
};

const DROP_LOG_KEY = "provio_profit_drop_log_v1";
const DROP_LOG_LIMIT = 150;
export const PROFIT_DROP_LOG_EVENT = "provio:profit-drop-log-updated";

export type ProductAdItem = {
  product_id?: string;
  sku?: string;
  product_name?: string;
  ads?: number;
};

function shortAdProductName(name?: string): string {
  const clean = (name ?? "").replace(/\[[^\]]+\]/g, "").replace(/\s+/g, " ").trim();
  if (!clean) return "";
  const words = clean.split(" ");
  return words.length > 5 ? words.slice(0, 5).join(" ") : clean;
}

/**
 * Builds a stable map of productKey -> { name, ads } from /finance/product-costs items.
 */
export function buildProductAdSpendMap(items?: ProductAdItem[] | null): Map<string, { name: string; ads: number }> {
  const map = new Map<string, { name: string; ads: number }>();
  for (const item of items ?? []) {
    const name = (item.product_name ?? "").trim();
    const key = (item.product_id || item.sku || name).trim();
    if (!key) continue;
    const prev = map.get(key);
    const ads = Math.max(0, item.ads ?? 0);
    if (prev) {
      prev.ads += ads;
    } else {
      map.set(key, { name, ads });
    }
  }
  return map;
}

/**
 * Compares per-product cumulative ad spend against the previous snapshot to build
 * an accurate driver label. Never blames the highest cumulative product when there
 * is no per-product baseline or when the increase came from multiple/unmapped campaigns.
 */
export function resolveAdIncreaseLabel(
  prevMap: Map<string, { name: string; ads: number }> | null | undefined,
  currMap: Map<string, { name: string; ads: number }>,
  totalAdDiff: number,
): string {
  if (!prevMap || prevMap.size === 0 || !(totalAdDiff > 0)) {
    return "Total biaya iklan toko naik";
  }
  const increases: { name: string; delta: number }[] = [];
  for (const [key, curr] of currMap.entries()) {
    const prevAds = prevMap.get(key)?.ads ?? 0;
    const delta = Math.round(curr.ads - prevAds);
    if (delta > 0 && curr.name) {
      increases.push({ name: shortAdProductName(curr.name), delta });
    }
  }
  if (increases.length === 0) {
    return "Total biaya iklan toko naik";
  }
  increases.sort((a, b) => b.delta - a.delta);
  const top = increases[0];
  // Only attribute the entire store delta to a single product when it truly explains the jump.
  if (increases.length === 1 && top.delta >= totalAdDiff * 0.85) {
    return `Biaya iklan produk ${top.name} naik`;
  }
  if (top.delta >= totalAdDiff * 0.85) {
    return `Biaya iklan produk ${top.name} naik`;
  }
  const detail = increases
    .slice(0, 2)
    .map((x) => `${x.name} +${rupiah(x.delta)}`)
    .join(", ");
  return `Total biaya iklan toko naik (${detail})`;
}

/**
 * Returns structured drivers explaining why operating profit dropped between two snapshots.
 */
export function profitDropBreakdown(
  prev?: ProfitSnapshot | null,
  curr?: ProfitSnapshot | null,
  adDriverLabel?: string,
): ProfitDropDriver[] {
  if (!prev || !curr) return [];
  const refundDiff =
    (curr.refund_total ?? 0) +
    (curr.returning_total ?? 0) -
    ((prev.refund_total ?? 0) + (prev.returning_total ?? 0));
  const adDiff = (curr.ad_spend ?? 0) - (prev.ad_spend ?? 0);
  const feeDiff = (curr.total_marketplace_fees ?? 0) - (prev.total_marketplace_fees ?? 0);
  const opDiff =
    (curr.configured_cost_rules_amt ?? 0) +
    (curr.posted_expenses_amt ?? 0) -
    ((prev.configured_cost_rules_amt ?? 0) + (prev.posted_expenses_amt ?? 0));
  const cogsDiff = (curr.cogs ?? 0) - (prev.cogs ?? 0);
  const cancelledDiff = Math.max(0, Math.round((curr.cancelled_orders ?? 0) - (prev.cancelled_orders ?? 0)));
  const salesDrop = Math.max(0, (prev.net_sales ?? 0) - (curr.net_sales ?? 0) - Math.max(0, refundDiff));

  const adLabel = adDriverLabel?.trim() || "Total biaya iklan toko naik";

  const rawDrivers: ProfitDropDriver[] = [
    { key: "ads", label: adLabel, amount: Math.round(adDiff) },
    ...(cancelledDiff > 0
      ? [
          {
            key: "cancelled" as const,
            label: `${cancelledDiff} pesanan dibatalkan`,
            amount: Math.round(salesDrop),
          },
        ]
      : []),
    { key: "refund", label: "Ada refund/retur", amount: Math.round(refundDiff) },
    { key: "marketplace_fees", label: "Biaya marketplace bertambah", amount: Math.round(feeDiff) },
    { key: "opex", label: "Biaya operasional bertambah", amount: Math.round(opDiff) },
    { key: "cogs", label: "HPP bertambah", amount: Math.round(cogsDiff) },
    ...(cancelledDiff <= 0
      ? [{ key: "sales_drop" as const, label: "Penjualan bersih turun", amount: Math.round(salesDrop) }]
      : []),
  ];

  return rawDrivers
    .filter((d) => d.key === "cancelled" || d.amount > 0)
    .sort((a, b) => {
      if (b.amount !== a.amount) return b.amount - a.amount;
      return a.key === "cancelled" ? -1 : b.key === "cancelled" ? 1 : 0;
    });
}

/**
 * Explains why operating profit dropped between two snapshots of today's Finance Overview,
 * returning up to the top 2 drivers in Indonesian (e.g. "total biaya iklan toko naik Rp25.000").
 */
export function profitDropReason(
  prev?: ProfitSnapshot | null,
  curr?: ProfitSnapshot | null,
  adDriverLabel?: string,
): string {
  const drivers = profitDropBreakdown(prev, curr, adDriverLabel).slice(0, 2);
  if (drivers.length === 0) return "";
  return drivers
    .map((d) => {
      const lowerLabel = d.label.charAt(0).toLowerCase() + d.label.slice(1);
      return d.amount > 0 ? `${lowerLabel} ${rupiah(d.amount)}` : lowerLabel;
    })
    .join(" & ");
}

const DROP_SAME_SCOPE_MS = 180_000;
const DROP_CROSS_TAB_MS = 90_000;

function isDuplicateDropEntry(
  a: Pick<ProfitDropLogEntry, "date" | "storeScope" | "delta" | "profitBefore" | "profitAfter" | "reason" | "recordedAt">,
  b: Pick<ProfitDropLogEntry, "date" | "storeScope" | "delta" | "profitBefore" | "profitAfter" | "reason" | "recordedAt">,
): boolean {
  if (a.date !== b.date) return false;
  const tA = new Date(a.recordedAt).getTime();
  const tB = new Date(b.recordedAt).getTime();
  const elapsedMs = Math.abs((Number.isFinite(tA) ? tA : 0) - (Number.isFinite(tB) ? tB : 0));

  if (a.storeScope === b.storeScope) {
    const sameTransition = a.profitBefore === b.profitBefore && a.profitAfter === b.profitAfter;
    const sameOutcome = a.profitAfter === b.profitAfter && a.delta === b.delta;
    if ((sameTransition || sameOutcome) && elapsedMs < DROP_SAME_SCOPE_MS) {
      return true;
    }
  }

  return (
    a.delta === b.delta &&
    Boolean(a.reason) &&
    a.reason === b.reason &&
    elapsedMs < DROP_CROSS_TAB_MS
  );
}

function dedupeProfitDropLog(entries: ProfitDropLogEntry[]): ProfitDropLogEntry[] {
  const result: ProfitDropLogEntry[] = [];
  for (const entry of entries) {
    if (!result.some((kept) => isDuplicateDropEntry(kept, entry))) {
      result.push(entry);
    }
  }
  return result;
}

export function readProfitDropLog(): ProfitDropLogEntry[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(DROP_LOG_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return dedupeProfitDropLog(parsed as ProfitDropLogEntry[]);
  } catch {
    return [];
  }
}

export function recordProfitDropEvent(entry: Omit<ProfitDropLogEntry, "id" | "recordedAt">): void {
  if (typeof window === "undefined") return;
  try {
    const current = readProfitDropLog();
    const nowMs = Date.now();
    const candidate: ProfitDropLogEntry = {
      ...entry,
      id: `${nowMs}-${Math.random().toString(36).slice(2, 8)}`,
      recordedAt: new Date(nowMs).toISOString(),
    };
    if (current.some((item) => isDuplicateDropEntry(item, candidate))) {
      return;
    }

    const next = [candidate, ...current].slice(0, DROP_LOG_LIMIT);
    window.localStorage.setItem(DROP_LOG_KEY, JSON.stringify(next));
    window.dispatchEvent(new CustomEvent(PROFIT_DROP_LOG_EVENT));
  } catch {
    /* storage unavailable */
  }
}

export function clearProfitDropLog(from?: string, to?: string, storeScope?: string): void {
  if (typeof window === "undefined") return;
  try {
    if (!from && !to && (!storeScope || storeScope === "ALL")) {
      window.localStorage.removeItem(DROP_LOG_KEY);
    } else {
      const kept = readProfitDropLog().filter((item) => {
        const inDateRange = (!from || item.date >= from) && (!to || item.date <= to);
        const inScope = !storeScope || storeScope === "ALL" || item.storeScope === storeScope;
        return !(inDateRange && inScope);
      });
      window.localStorage.setItem(DROP_LOG_KEY, JSON.stringify(kept));
    }
    window.dispatchEvent(new CustomEvent(PROFIT_DROP_LOG_EVENT));
  } catch {
    /* storage unavailable */
  }
}

export function profitMessageChoice(): string {
  try {
    return localStorage.getItem(MESSAGE_KEY) || PROFIT_MESSAGES[0].id;
  } catch {
    return PROFIT_MESSAGES[0].id;
  }
}

export function setProfitMessageChoice(id: string) {
  try {
    localStorage.setItem(MESSAGE_KEY, id);
  } catch {
    /* storage unavailable */
  }
}

const rupiah = (v: number) => `Rp${Math.round(Math.abs(v)).toLocaleString("id-ID")}`;

/** The message to show and speak for a change of `delta`, with the amount filled in. */
export function profitMessage(
  delta: number,
  choice = profitMessageChoice(),
  reason?: string,
  orderProfit?: number,
): { title: string; message: string } {
  if (delta < 0) {
    const cleanReason = reason?.trim();
    const body = cleanReason
      ? `Profit turun ${rupiah(delta)} karena ${cleanReason}.`
      : PROFIT_DOWN.message.replaceAll("{amount}", rupiah(delta));
    return { title: PROFIT_DOWN.title, message: body };
  }
  const m =
    choice === RANDOM_MESSAGE
      ? PROFIT_MESSAGES[Math.floor(Math.random() * PROFIT_MESSAGES.length)]
      : (PROFIT_MESSAGES.find((x) => x.id === choice) ?? PROFIT_MESSAGES[0]);
  const displayAmount = typeof orderProfit === "number" ? orderProfit : delta;
  const hasAmount = m.message.includes("{amount}");
  const baseBody = hasAmount
    ? m.message.replaceAll("{amount}", rupiah(displayAmount))
    : `${m.message} Profit ${rupiah(displayAmount)} masuk.`;
  const prod = shortAdProductName(reason);
  const body = prod ? `${baseBody} Dari produk ${prod}.` : baseBody;
  return { title: m.title, message: body };
}

/** Spoken text: no emoji, "Rp" read as rupiah. */
function spoken(text: string) {
  return text
    .replace(/\p{Extended_Pictographic}|\uFE0F/gu, "")
    .replace(/Rp([\d.]+)/g, (_, n: string) => `${n.replaceAll(".", "")} rupiah`)
    .replace(/\s+/g, " ")
    .replace(/([!?.])\s*\./g, "$1")
    .replace(/\s+\./g, ".")
    .trim();
}

/** Whether the profit sounds are on (default on). */
export function profitSoundEnabled(): boolean {
  try {
    return localStorage.getItem(SOUND_KEY) !== "off";
  } catch {
    return true;
  }
}

export function setProfitSoundEnabled(on: boolean) {
  try {
    localStorage.setItem(SOUND_KEY, on ? "on" : "off");
  } catch {
    /* storage unavailable */
  }
  if (!on && typeof window !== "undefined" && "speechSynthesis" in window) {
    try {
      window.speechSynthesis.cancel();
    } catch {
      /* speech unavailable */
    }
  }
}

function audio(): AudioContext | null {
  if (typeof window === "undefined") return null;
  const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!AC) return null;
  if (!ctx) ctx = new AC();
  return ctx;
}

/**
 * Browsers only play sound after a click: call this from the click that opens the popup
 * (or turns the sound on) so later changes can be heard.
 */
export function unlockProfitSound() {
  const a = audio();
  if (a && a.state === "suspended") void a.resume();
  // Ask for the voice list early so it is ready when the first change is spoken.
  if (typeof window !== "undefined" && "speechSynthesis" in window) window.speechSynthesis.getVoices();
}

function tone(a: AudioContext, freq: number, start: number, length: number, type: OscillatorType, volume: number) {
  const osc = a.createOscillator();
  const gain = a.createGain();
  osc.type = type;
  osc.frequency.setValueAtTime(freq, start);
  gain.gain.setValueAtTime(0.0001, start);
  gain.gain.exponentialRampToValueAtTime(volume, start + 0.02);
  gain.gain.exponentialRampToValueAtTime(0.0001, start + length);
  osc.connect(gain).connect(a.destination);
  osc.start(start);
  osc.stop(start + length + 0.05);
}

// --- Voice, voice style and chime: chosen in Settings › Suara Profit, kept per browser.

const VOICE_KEY = "provio_profit_voice"; // voiceURI, "" = first Indonesian voice, "none" = no speech
const STYLE_KEY = "provio_profit_style";
const CHIME_KEY = "provio_profit_chime";
export const VOICE_NONE = "none";

export type VoiceStyle = { id: string; label: string; hint: string; rate: number; pitch: number };
export const VOICE_STYLES: VoiceStyle[] = [
  { id: "normal", label: "Normal", hint: "Suara asli perangkat", rate: 1.05, pitch: 1.1 },
  { id: "ceria", label: "Ceria 😄", hint: "Lebih tinggi dan cepat", rate: 1.18, pitch: 1.45 },
  { id: "bos", label: "Bos / Kalem 😎", hint: "Lebih rendah dan pelan", rate: 0.9, pitch: 0.7 },
  { id: "kartun", label: "Kartun 🐿️", hint: "Sangat tinggi dan lucu", rate: 1.25, pitch: 2 },
  { id: "robot", label: "Robot 🤖", hint: "Rendah dan datar", rate: 0.95, pitch: 0.2 },
];

export type Chime = { id: string; label: string; hint: string };
export const CHIMES: Chime[] = [
  { id: "ceria", label: "Ceria 🎶", hint: "do-mi-sol-do + kilau" },
  { id: "kasir", label: "Kasir Ka-ching 🛎️", hint: "Bunyi mesin kasir" },
  { id: "koin", label: "Koin Game 🪙", hint: "Koin ala game 8-bit" },
  { id: "lonceng", label: "Lonceng 🔔", hint: "Denting lembut" },
  { id: "none", label: "Tanpa nada", hint: "Langsung pesan suara" },
];

function pref(key: string, fallback: string) {
  try {
    return localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
}
function setPref(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage unavailable */
  }
}
export const profitVoiceChoice = () => pref(VOICE_KEY, "");
export const setProfitVoiceChoice = (v: string) => setPref(VOICE_KEY, v);
export const profitStyleChoice = () => pref(STYLE_KEY, "normal");
export const setProfitStyleChoice = (v: string) => setPref(STYLE_KEY, v);
export const profitChimeChoice = () => pref(CHIME_KEY, "ceria");
export const setProfitChimeChoice = (v: string) => setPref(CHIME_KEY, v);

/** The speech voices of this device: Indonesian ones first, then the others. */
export function deviceVoices(): SpeechSynthesisVoice[] {
  if (typeof window === "undefined" || !("speechSynthesis" in window)) return [];
  const all = window.speechSynthesis.getVoices();
  const id = all.filter((v) => v.lang.toLowerCase().startsWith("id"));
  return [...id, ...all.filter((v) => !v.lang.toLowerCase().startsWith("id"))];
}

/** Calls back when the device's voice list is known (browsers load it after the page). */
export function onVoicesReady(cb: () => void): () => void {
  if (typeof window === "undefined" || !("speechSynthesis" in window)) return () => undefined;
  cb();
  window.speechSynthesis.addEventListener("voiceschanged", cb);
  return () => window.speechSynthesis.removeEventListener("voiceschanged", cb);
}

function speak(text: string, voiceURI = profitVoiceChoice(), styleID = profitStyleChoice(), waited = false) {
  if (voiceURI === VOICE_NONE) return;
  if (typeof window === "undefined" || !("speechSynthesis" in window)) return;
  // Browsers load the voice list after the page: wait for it once, else the chosen voice
  // is not found and the default one speaks.
  if (!waited && window.speechSynthesis.getVoices().length === 0) {
    let done = false;
    const go = () => {
      if (done) return;
      done = true;
      window.speechSynthesis.removeEventListener("voiceschanged", go);
      speak(text, voiceURI, styleID, true);
    };
    window.speechSynthesis.addEventListener("voiceschanged", go);
    window.setTimeout(go, 1500);
    return;
  }
  try {
    const style = VOICE_STYLES.find((x) => x.id === styleID) ?? VOICE_STYLES[0];
    const u = new SpeechSynthesisUtterance(text);
    const voices = window.speechSynthesis.getVoices();
    const voice = (voiceURI && voices.find((v) => v.voiceURI === voiceURI)) || voices.find((v) => v.lang.toLowerCase().startsWith("id"));
    u.lang = voice?.lang || "id-ID";
    if (voice) u.voice = voice;
    u.rate = style.rate;
    u.pitch = style.pitch;
    window.speechSynthesis.cancel();
    window.speechSynthesis.speak(u);
  } catch {
    /* speech unavailable */
  }
}

/** Plays the chime of a rise or a drop; returns how long it lasts, in ms. */
function chime(a: AudioContext, up: boolean, id: string): number {
  const t = a.currentTime + 0.02;
  if (id === "none") return 0;
  if (!up) {
    // A drop sounds the same whatever the chime: a soft falling minor line (G4 Eb4 C4).
    [392.0, 311.13, 261.63].forEach((f, i) => tone(a, f, t + i * 0.16, 0.42, "sawtooth", 0.07));
    return 550;
  }
  switch (id) {
    case "kasir":
      // Drawer clicks, then the bell.
      tone(a, 2093, t, 0.05, "square", 0.08);
      tone(a, 2637, t + 0.07, 0.05, "square", 0.08);
      tone(a, 1318.5, t + 0.16, 0.7, "sine", 0.2);
      tone(a, 2637, t + 0.16, 0.5, "sine", 0.08);
      tone(a, 3951, t + 0.16, 0.35, "sine", 0.04);
      return 700;
    case "koin":
      // The classic two-note coin.
      tone(a, 987.77, t, 0.08, "square", 0.12);
      tone(a, 1318.5, t + 0.08, 0.4, "square", 0.12);
      return 500;
    case "lonceng":
      tone(a, 880, t, 1.1, "sine", 0.18);
      tone(a, 1760, t, 0.8, "sine", 0.06);
      tone(a, 2640, t, 0.5, "sine", 0.03);
      return 650;
    default:
      // Rising major arpeggio with a little sparkle: C5 E5 G5 C6, then a high "coin".
      [523.25, 659.25, 783.99, 1046.5].forEach((f, i) => tone(a, f, t + i * 0.09, 0.32, "triangle", 0.18));
      tone(a, 1567.98, t + 0.4, 0.25, "sine", 0.12);
      tone(a, 2093.0, t + 0.48, 0.3, "sine", 0.08);
      return 650;
  }
}

export type SoundOptions = { choice?: string; voice?: string; style?: string; chime?: string; reason?: string; orderProfit?: number };

/**
 * Plays the sound of a profit change: the chosen chime, then the chosen message spoken
 * with the chosen voice and style. Returns the message so the caller can show the same
 * words. `opts` overrides the saved choices (for previews in Settings).
 */
export function playProfitSound(up: boolean, delta = 0, opts: SoundOptions | string = {}): { title: string; message: string } {
  const o: SoundOptions = typeof opts === "string" ? { choice: opts } : opts;
  const msg = profitMessage(up ? Math.abs(delta) || 0 : -Math.abs(delta), o.choice, o.reason, o.orderProfit);
  const a = audio();
  let wait = 0;
  if (a) {
    if (a.state === "suspended") void a.resume();
    wait = chime(a, up, o.chime ?? profitChimeChoice());
  }
  // Speak after the chime has started; the amount only when there is one.
  const words = delta ? `${msg.title}. ${msg.message}` : msg.title;
  window.setTimeout(() => speak(spoken(words), o.voice ?? profitVoiceChoice(), o.style ?? profitStyleChoice()), wait);
  return msg;
}

// While the Finance profit popup is open it announces changes itself; the app-wide
// watcher stays quiet then so nothing is heard twice.
let popupActive = false;
export function setProfitPopupActive(on: boolean) {
  popupActive = on;
}
export function profitPopupActive() {
  return popupActive;
}

/**
 * Claims the announcement of a profit value across the open PROViO tabs: only the first
 * tab to see a new value plays it.
 */
export function claimProfitAnnouncement(scope: string, value: number): boolean {
  const key = `provio_profit_seen:${scope}`;
  try {
    if (localStorage.getItem(key) === String(value)) return false;
    localStorage.setItem(key, String(value));
  } catch {
    /* storage unavailable: every tab plays */
  }
  return true;
}
