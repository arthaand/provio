"use client";

// Settings › Suara Profit: turn the profit sounds on or off and pick the message spoken
// and shown when the profit rises. Kept per browser, like the sound itself.

import { BellRing, Check, Play, Shuffle, Volume2, VolumeX } from "lucide-react";
import { useEffect, useState } from "react";
import {
  CHIMES,
  PROFIT_DOWN,
  PROFIT_MESSAGES,
  RANDOM_MESSAGE,
  VOICE_NONE,
  VOICE_STYLES,
  deviceVoices,
  onVoicesReady,
  playProfitSound,
  profitChimeChoice,
  profitMessageChoice,
  profitSoundEnabled,
  profitStyleChoice,
  profitVoiceChoice,
  setProfitChimeChoice,
  setProfitMessageChoice,
  setProfitSoundEnabled,
  setProfitStyleChoice,
  setProfitVoiceChoice,
  unlockProfitSound,
} from "@/features/finance/profit-sound";
import { api } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";

const SAMPLE = 125_000;
const sample = (text: string) =>
  text.replaceAll("{amount}", `Rp${SAMPLE.toLocaleString("id-ID")}`);

export function ProfitSoundSettingsCard() {
  const [on, setOn] = useState(true);
  const [choice, setChoice] = useState(PROFIT_MESSAGES[0].id);
  const [voice, setVoice] = useState("");
  const [style, setStyle] = useState("normal");
  const [chimeID, setChimeID] = useState("ceria");
  const [voices, setVoices] = useState<
    { uri: string; name: string; lang: string }[]
  >([]);
  useEffect(() => {
    setOn(profitSoundEnabled());
    setChoice(profitMessageChoice());
    setVoice(profitVoiceChoice());
    setStyle(profitStyleChoice());
    setChimeID(profitChimeChoice());
    return onVoicesReady(() =>
      setVoices(
        deviceVoices().map((v) => ({
          uri: v.voiceURI,
          name: v.name,
          lang: v.lang,
        })),
      ),
    );
  }, []);
  const indonesian = voices.filter((v) =>
    v.lang.toLowerCase().startsWith("id"),
  );
  const others = voices.filter((v) => !v.lang.toLowerCase().startsWith("id"));
  const opts = (
    o: Partial<{
      choice: string;
      voice: string;
      style: string;
      chime: string;
      reason: string;
    }> = {},
  ) => ({
    choice,
    voice,
    style,
    chime: chimeID,
    ...o,
  });

  const toggle = () => {
    const next = !on;
    setOn(next);
    setProfitSoundEnabled(next);
    if (next) {
      unlockProfitSound();
      playProfitSound(true, SAMPLE, opts());
    }
  };
  const pick = (id: string) => {
    setChoice(id);
    setProfitMessageChoice(id);
    void updatePushChoice(id); // the push notifications of this browser use it too
  };
  const preview = (id: string, up = true, reason?: string) => {
    if (!on) return;
    unlockProfitSound();
    playProfitSound(up, up ? SAMPLE : -SAMPLE, opts({ choice: id, reason }));
  };
  const try_ = (
    o: Partial<{ voice: string; style: string; chime: string }>,
  ) => {
    if (!on) return;
    unlockProfitSound();
    playProfitSound(true, SAMPLE, opts(o));
  };

  const options = [
    ...PROFIT_MESSAGES.map((m) => ({
      id: m.id,
      title: m.title,
      message: sample(m.message),
    })),
    {
      id: RANDOM_MESSAGE,
      title: "Acak 🎲",
      message:
        "Pesan dipilih acak dari daftar di atas setiap kali profit masuk.",
    },
  ];

  return (
    <section className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-[15.5px] font-bold text-[#0B132B]">
            Suara Profit
          </h2>
          <p className="mt-0.5 text-[12.5px] text-[#64748B]">
            Bunyi dan pesan saat laba bersih hari ini berubah, di halaman PROViO
            mana pun yang sedang terbuka. Disimpan di browser ini.
          </p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={on}
          onClick={toggle}
          className={cn(
            "inline-flex h-9 items-center gap-2 rounded-xl border px-3.5 text-[12.5px] font-semibold transition",
            on
              ? "border-[#C4B5FD] bg-[#F5F3FF] text-[#6D28D9] hover:bg-[#EDE9FE]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#B91C1C] hover:bg-[#FEE2E2]",
          )}
        >
          {on ? (
            <Volume2 className="h-4 w-4" />
          ) : (
            <VolumeX className="h-4 w-4" />
          )}
          {on ? "Suara Aktif (Klik untuk Matikan)" : "Suara Dinonaktifkan"}
        </button>
      </div>

      {!on && (
        <div className="mt-3 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3.5 py-2.5 text-[12px] text-[#475569]">
          Seluruh suara pembaca &amp; nada notifikasi profit sedang <strong>dinonaktifkan</strong> di browser ini. Klik <strong>Suara Dinonaktifkan</strong> di atas untuk menyalakan kembali.
        </div>
      )}

      <div className={cn("mt-4 space-y-4", !on && "pointer-events-none opacity-50")}>
        <div className="grid gap-4 lg:grid-cols-3">
          <div>
            <p className="mb-2 text-[11.5px] font-bold tracking-wide text-[#64748B] uppercase">
              Suara
            </p>
            <div className="flex gap-2">
              <select
                aria-label="Suara pembaca"
                disabled={!on}
                value={voice}
                onChange={(e) => {
                  setVoice(e.target.value);
                  setProfitVoiceChoice(e.target.value);
                  try_({ voice: e.target.value });
                }}
                className="h-9 min-w-0 flex-1 rounded-xl border border-[#E2E8F0] bg-white px-2.5 text-[12.5px] text-[#0F172A] disabled:bg-[#F8FAFC]"
              >
                <option value="">Otomatis (bahasa Indonesia)</option>
                <option value={VOICE_NONE}>Nonaktifkan suara pembaca (Hanya nada)</option>
                {indonesian.length > 0 && (
                  <optgroup label="Bahasa Indonesia">
                    {indonesian.map((v) => (
                      <option key={v.uri} value={v.uri}>
                        {v.name}
                      </option>
                    ))}
                  </optgroup>
                )}
                {others.length > 0 && (
                  <optgroup label="Bahasa lain (logat berbeda)">
                    {others.map((v) => (
                      <option key={v.uri} value={v.uri}>
                        {v.name} · {v.lang}
                      </option>
                    ))}
                  </optgroup>
                )}
              </select>
              <button
                type="button"
                onClick={() => try_({})}
                aria-label="Putar contoh suara"
                className="shrink-0 rounded-xl border border-[#E2E8F0] bg-white px-2.5 text-[#6D28D9] hover:bg-[#F5F3FF]"
              >
                <Play className="h-4 w-4" />
              </button>
            </div>
            <p className="mt-1 text-[11px] text-[#94A3B8]">
              {voice === VOICE_NONE
                ? "Suara pembaca dinonaktifkan — hanya nada chime yang diputar."
                : indonesian.length > 0
                  ? `${indonesian.length} suara bahasa Indonesia di perangkat ini. Daftarnya berbeda di tiap HP/laptop.`
                  : "Perangkat ini belum punya suara bahasa Indonesia; pesan dibaca dengan suara bawaan."}
            </p>
          </div>
          <ChipGroup
            title="Gaya suara"
            items={VOICE_STYLES.map((x) => ({
              id: x.id,
              label: x.label,
              hint: x.hint,
            }))}
            value={style}
            onPick={(id) => {
              setStyle(id);
              setProfitStyleChoice(id);
              try_({ style: id });
            }}
          />
          <ChipGroup
            title="Nada"
            items={CHIMES}
            value={chimeID}
            onPick={(id) => {
              setChimeID(id);
              setProfitChimeChoice(id);
              try_({ chime: id });
            }}
          />
        </div>

        <div>
          <p className="mb-2 text-[11.5px] font-bold tracking-wide text-[#64748B] uppercase">
            Pesan saat profit masuk
          </p>
          <div
            role="radiogroup"
            aria-label="Pesan saat profit masuk"
            className="grid gap-2 md:grid-cols-2"
          >
            {options.map((o) => {
              const active = choice === o.id;
              return (
                <div
                  key={o.id}
                  role="radio"
                  aria-checked={active}
                  tabIndex={0}
                  onClick={() => pick(o.id)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      pick(o.id);
                    }
                  }}
                  className={cn(
                    "flex cursor-pointer items-start gap-3 rounded-xl border px-3.5 py-2.5 transition focus:outline-none focus-visible:ring-2 focus-visible:ring-violet-400",
                    active
                      ? "border-[#A78BFA] bg-[#F5F3FF]"
                      : "border-[#E2E8F0] hover:border-[#CBD5E1] hover:bg-[#FAFBFD]",
                  )}
                >
                  <span
                    className={cn(
                      "mt-0.5 flex h-4.5 w-4.5 shrink-0 items-center justify-center rounded-full border",
                      active
                        ? "border-[#7C3AED] bg-[#7C3AED] text-white"
                        : "border-[#CBD5E1]",
                    )}
                  >
                    {active && <Check className="h-3 w-3" />}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block text-[13px] font-bold text-[#0F172A]">
                      {o.title}
                    </span>
                    <span className="block text-[12px] text-[#475569]">
                      {o.message}
                    </span>
                  </span>
                  {o.id === RANDOM_MESSAGE ? (
                    <Shuffle className="mt-0.5 h-4 w-4 shrink-0 text-[#94A3B8]" />
                  ) : (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        preview(o.id);
                      }}
                      aria-label={`Putar contoh ${o.title}`}
                      className="shrink-0 rounded-lg border border-[#E2E8F0] bg-white p-1.5 text-[#6D28D9] hover:bg-[#F5F3FF]"
                    >
                      <Play className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              );
            })}
          </div>

          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl bg-[#F8FAFC] px-3.5 py-2.5 text-[12px] text-[#475569]">
            <span>
              Saat profit turun:{" "}
              <strong className="text-[#0F172A]">{PROFIT_DOWN.title}</strong> ·{" "}
              Profit turun Rp{SAMPLE.toLocaleString("id-ID")} karena biaya iklan naik Rp{SAMPLE.toLocaleString("id-ID")}.
            </span>
            <button
              type="button"
              onClick={() => preview(PROFIT_DOWN.id, false, `biaya iklan naik Rp${SAMPLE.toLocaleString("id-ID")}`)}
              className="inline-flex items-center gap-1 rounded-lg border border-[#E2E8F0] bg-white px-2.5 py-1 font-semibold text-[#334155] hover:bg-white/70"
            >
              <Play className="h-3.5 w-3.5" /> Contoh
            </button>
          </div>
          <p className="mt-2 text-[11px] text-[#94A3B8]">
            Browser baru mengizinkan suara setelah Anda mengklik halaman. Kalau
            semua tab PROViO ditutup, suara tidak terdengar; aktifkan push
            notification di bawah.
          </p>
        </div>
      </div>
      <PushSection choice={choice} />
    </section>
  );
}

// --- Push notifications: also when every PROViO tab is closed.

function base64ToBytes(s: string) {
  const pad = "=".repeat((4 - (s.length % 4)) % 4);
  const raw = atob((s + pad).replace(/-/g, "+").replace(/_/g, "/"));
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

const pushSupported = () =>
  typeof window !== "undefined" &&
  "serviceWorker" in navigator &&
  "PushManager" in window &&
  "Notification" in window;

async function registration() {
  return (
    (await navigator.serviceWorker.getRegistration()) ??
    (await navigator.serviceWorker.register("/sw.js", {
      updateViaCache: "none",
    }))
  );
}

async function currentSubscription() {
  if (!pushSupported()) return null;
  const reg = await navigator.serviceWorker.getRegistration();
  return reg ? reg.pushManager.getSubscription() : null;
}

async function updatePushChoice(choice: string) {
  try {
    const sub = await currentSubscription();
    await api("/push/subscriptions/message", {
      method: "PUT",
      body: { endpoint: sub?.endpoint ?? "", message_choice: choice },
    });
  } catch {
    /* the next subscribe sends it again */
  }
}

function PushSection({ choice }: { choice: string }) {
  const [supported, setSupported] = useState(true);
  const [permission, setPermission] =
    useState<NotificationPermission>("default");
  const [subscribed, setSubscribed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const isIOS =
    typeof navigator !== "undefined" &&
    /iPhone|iPad|iPod/.test(navigator.userAgent);
  const standalone =
    typeof window !== "undefined" &&
    (window.matchMedia?.("(display-mode: standalone)").matches ||
      (navigator as unknown as { standalone?: boolean }).standalone === true);

  useEffect(() => {
    if (!pushSupported()) {
      setSupported(false);
      return;
    }
    setPermission(Notification.permission);
    currentSubscription()
      .then((sub) => setSubscribed(!!sub))
      .catch(() => setSubscribed(false));
  }, []);

  const enable = async () => {
    setBusy(true);
    setNote("");
    try {
      const perm = await Notification.requestPermission();
      setPermission(perm);
      if (perm !== "granted") {
        setNote(
          "Izin notifikasi ditolak. Buka pengaturan situs di browser untuk mengizinkannya.",
        );
        return;
      }
      const { public_key } = await api<{ public_key: string }>(
        "/push/public-key",
      );
      const reg = await registration();
      await navigator.serviceWorker.ready;
      const sub =
        (await reg.pushManager.getSubscription()) ??
        (await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: base64ToBytes(public_key),
        }));
      await api("/push/subscriptions", {
        method: "POST",
        body: { ...sub.toJSON(), message_choice: choice },
      });
      setSubscribed(true);
      setNote("Push notification aktif di perangkat ini.");
    } catch (e) {
      setNote(
        e instanceof Error &&
          /permission|denied|NotAllowed/i.test(e.message + e.name)
          ? "Browser menolak pendaftaran push. Pastikan notifikasi untuk situs ini diizinkan, lalu coba lagi."
          : e instanceof Error
            ? `Gagal mengaktifkan: ${e.message}`
            : "Gagal mengaktifkan push notification.",
      );
    } finally {
      setBusy(false);
    }
  };

  const disable = async () => {
    setBusy(true);
    setNote("");
    try {
      const sub = await currentSubscription();
      if (sub) {
        await api("/push/subscriptions", {
          method: "DELETE",
          body: { endpoint: sub.endpoint },
        }).catch(() => undefined);
        await sub.unsubscribe();
      }
      setSubscribed(false);
      setNote("Push notification dimatikan di perangkat ini.");
    } finally {
      setBusy(false);
    }
  };

  const test = async () => {
    setBusy(true);
    setNote("");
    try {
      await updatePushChoice(choice);
      const { sent } = await api<{ sent: number }>("/push/test", {
        method: "POST",
        body: {},
      });
      setNote(
        sent > 0
          ? `Contoh terkirim ke ${sent} perangkat. Notifikasinya muncul dalam beberapa detik.`
          : "Belum ada perangkat aktif yang bisa dikirimi.",
      );
    } catch {
      setNote("Tes push gagal.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="mt-5 border-t border-[#EEF2F6] pt-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="flex items-center gap-1.5 text-[13.5px] font-bold text-[#0F172A]">
            <BellRing className="h-4 w-4 text-[#7C3AED]" /> Push notification
          </p>
          <p className="mt-0.5 text-[12px] text-[#64748B]">
            Notifikasi sistem saat laba hari ini berubah, juga ketika semua tab
            PROViO ditutup. Dicek setiap 2 menit; memakai pesan yang dipilih di
            atas dan bunyi notifikasi bawaan perangkat.
          </p>
        </div>
        {supported && (
          <div className="flex flex-wrap gap-2">
            {subscribed ? (
              <>
                <button
                  type="button"
                  disabled={busy}
                  onClick={test}
                  className="h-9 rounded-xl border border-[#C4B5FD] bg-[#F5F3FF] px-3 text-[12.5px] font-semibold text-[#6D28D9] disabled:opacity-50"
                >
                  Kirim tes
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={disable}
                  className="h-9 rounded-xl border border-[#E2E8F0] px-3 text-[12.5px] font-semibold text-[#475569] disabled:opacity-50"
                >
                  Matikan
                </button>
              </>
            ) : (
              <button
                type="button"
                disabled={busy || permission === "denied"}
                onClick={enable}
                className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#7C3AED] px-3.5 text-[12.5px] font-semibold text-white hover:bg-[#6D28D9] disabled:opacity-50"
              >
                <BellRing className="h-4 w-4" /> Aktifkan di perangkat ini
              </button>
            )}
          </div>
        )}
      </div>
      <div className="mt-2 space-y-1 text-[11.5px]">
        {!supported && (
          <p className="text-[#B45309]">
            {isIOS && !standalone
              ? "Di iPhone/iPad: buka provio.co.id di Safari, ketuk Bagikan › Tambah ke Layar Utama, lalu buka PROViO dari ikon itu dan aktifkan di sini (iOS 16.4+)."
              : "Browser ini tidak mendukung push notification."}
          </p>
        )}
        {supported && subscribed && (
          <p className="font-semibold text-[#059669]">
            Aktif di perangkat ini.
          </p>
        )}
        {supported && permission === "denied" && (
          <p className="text-[#B91C1C]">
            Notifikasi diblokir untuk provio.co.id. Izinkan lewat ikon gembok di
            samping alamat situs, lalu muat ulang halaman.
          </p>
        )}
        {note && <p className="text-[#475569]">{note}</p>}
      </div>
    </div>
  );
}

/** Small choice chips; picking one plays a sample. */
function ChipGroup({
  title,
  items,
  value,
  onPick,
}: {
  title: string;
  items: { id: string; label: string; hint: string }[];
  value: string;
  onPick: (id: string) => void;
}) {
  const current = items.find((x) => x.id === value);
  return (
    <div>
      <p className="mb-2 text-[11.5px] font-bold tracking-wide text-[#64748B] uppercase">
        {title}
      </p>
      <div
        role="radiogroup"
        aria-label={title}
        className="flex flex-wrap gap-1.5"
      >
        {items.map((x) => (
          <button
            key={x.id}
            type="button"
            role="radio"
            aria-checked={value === x.id}
            title={x.hint}
            onClick={() => onPick(x.id)}
            className={cn(
              "rounded-lg border px-2.5 py-1.5 text-[12px] font-semibold transition",
              value === x.id
                ? "border-[#A78BFA] bg-[#F5F3FF] text-[#5B21B6]"
                : "border-[#E2E8F0] bg-white text-[#475569] hover:bg-[#FAFBFD]",
            )}
          >
            {x.label}
          </button>
        ))}
      </div>
      {current && (
        <p className="mt-1 text-[11px] text-[#94A3B8]">
          {current.hint} · klik untuk mendengar
        </p>
      )}
    </div>
  );
}
