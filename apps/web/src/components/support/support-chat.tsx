"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Headset, Loader2, MessageCircle, Send, ShieldAlert, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ApiError, api, errorMessage } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

export type SupportChatMessage = {
  id: string;
  sender_type: "user" | "staff";
  sender_name: string;
  content: string;
  masked: boolean;
  created_at: string;
};

export type SupportChatThread = {
  conversation: {
    id: string;
    status: "OPEN" | "CLOSED";
    unread_for_user: number;
  } | null;
  messages: SupportChatMessage[];
};

const MAX_LEN = 2000;

/**
 * Bilingual text for a chat moderation rejection (the API sends a stable reason code).
 * Shared by the merchant chat and the Backoffice screens.
 */
export function useModerationText() {
  const { t } = useLocale();
  return (err: unknown): string => {
    if (!(err instanceof ApiError)) return errorMessage(err);
    const d = (err.details?.details ?? {}) as { reason?: string; category?: string };
    switch (d.reason) {
      case "BLOCKED_CREDENTIAL":
        return t(
          "Pesan tidak terkirim: demi keamanan akun, jangan menulis atau meminta OTP, PIN, maupun password di chat.",
          "Message not sent: for account safety, do not write or ask for an OTP, PIN or password in chat.",
        );
      case "BLOCKED_PHONE_NUMBER":
        return t("Pesan tidak terkirim: nomor telepon atau WhatsApp tidak boleh dicantumkan di chat.", "Message not sent: phone or WhatsApp numbers are not allowed in chat.");
      case "BLOCKED_CONTENT":
        return t("Pesan tidak terkirim karena mengandung kata yang dilarang.", "Message not sent because it contains banned words.");
      case "TOO_MANY_LINKS":
        return t("Pesan berisi terlalu banyak link.", "The message has too many links.");
      case "TOO_LONG":
        return t("Pesan terlalu panjang (maks. 2.000 karakter).", "The message is too long (max 2,000 characters).");
      case "RATE_LIMITED":
        return t("Terlalu banyak pesan. Tunggu sebentar lalu kirim lagi.", "Too many messages. Wait a moment and try again.");
      case "DUPLICATE_MESSAGE":
        return t("Pesan yang sama sudah dikirim berulang kali.", "The same message was sent several times.");
      case "NEW_CHAT_LIMIT":
        return t("Terlalu banyak percakapan baru. Coba lagi nanti.", "Too many new conversations. Try again later.");
    }
    if (err.code === "rate_limited") return t("Terlalu banyak permintaan. Coba lagi sebentar.", "Too many requests. Try again shortly.");
    return errorMessage(err);
  };
}

function timeLabel(iso: string, locale: string) {
  const d = new Date(iso);
  const sameDay = new Date().toDateString() === d.toDateString();
  return d.toLocaleString(locale === "en" ? "en-GB" : "id-ID", sameDay ? { hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
}

/**
 * Chat with the PROViO team: a header icon plus a floating bubble (bottom right), both showing unread
 * replies. floatingOnly drops the header icon (pages without the app header, e.g. the landing page).
 */
export function SupportChatButton({ floatingOnly = false }: { floatingOnly?: boolean }) {
  const { t } = useLocale();
  const [open, setOpen] = useState(false);
  const thread = useQuery({
    queryKey: ["support-chat"],
    queryFn: () => api<SupportChatThread>("/support/chat"),
    // Fast while the panel is open, slow in the background for the badge.
    refetchInterval: open ? 4000 : 30_000,
    staleTime: 2000,
  });
  const unread = open ? 0 : (thread.data?.conversation?.unread_for_user ?? 0);
  // The bubble and the panel are portalled to <body>: the app header uses backdrop-filter, which would
  // otherwise make "fixed" children position against the header instead of the screen.
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);

  const badge = unread > 0 && (
    <span className="absolute -top-1 -right-1 flex h-4.5 min-w-4.5 items-center justify-center rounded-full bg-[#DC2626] px-1 text-[10px] font-bold text-white ring-2 ring-white">
      {unread > 9 ? "9+" : unread}
    </span>
  );

  return (
    <>
      {/* Header icon (all screens) */}
      {!floatingOnly && (
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={t("Chat dengan tim PROViO", "Chat with the PROViO team")}
        title={t("Chat dengan tim PROViO", "Chat with the PROViO team")}
        className="relative flex h-8 w-8 items-center justify-center rounded-lg bg-[#E6F2FF] text-[#007AFF] transition hover:bg-[#CCE4FF]"
      >
        <MessageCircle className="h-[18px] w-[18px]" />
        {badge}
      </button>
      )}

      {/* Floating "Support" bubble, bottom right: only on pages without the app header (landing page, desktop).
          Inside the app the header icon opens the floating chat panel. */}
      {floatingOnly && mounted && !open && createPortal(
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label={t("Chat dengan tim PROViO", "Chat with the PROViO team")}
          className="fixed right-5 bottom-5 z-50 inline-flex h-12 items-center gap-2 rounded-full bg-gradient-to-br from-[#2F95FF] to-[#0055D4] pr-5 pl-4 text-[13.5px] font-semibold text-white shadow-[0_14px_34px_-10px_rgba(0,122,255,0.75)] transition hover:-translate-y-0.5 max-sm:hidden"
        >
          <span className="relative">
            <MessageCircle className="h-5 w-5" />
            {badge}
          </span>
          <span>Support</span>
        </button>,
        document.body,
      )}

      {mounted && open && createPortal(<SupportChatPanel thread={thread.data} loading={thread.isLoading} onClose={() => setOpen(false)} />, document.body)}
    </>
  );
}

function SupportChatPanel({ thread, loading, onClose }: { thread?: SupportChatThread; loading: boolean; onClose: () => void }) {
  const { t, locale } = useLocale();
  const qc = useQueryClient();
  const moderationText = useModerationText();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const messages = thread?.messages ?? [];
  const lastId = messages[messages.length - 1]?.id;

  // Opening the panel (and every new reply while it is open) marks the thread read.
  const unread = thread?.conversation?.unread_for_user ?? 0;
  useEffect(() => {
    if (unread > 0) void api("/support/chat/read", { method: "POST", body: {} }).then(() => qc.invalidateQueries({ queryKey: ["support-chat"] }));
  }, [unread, qc]);

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight });
  }, [lastId]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  async function send() {
    const content = text.trim();
    if (!content || sending) return;
    setSending(true);
    setError("");
    try {
      await api<SupportChatMessage>("/support/chat/messages", { method: "POST", body: { content } });
      setText("");
      await qc.invalidateQueries({ queryKey: ["support-chat"] });
    } catch (err) {
      setError(moderationText(err));
    } finally {
      setSending(false);
    }
  }

  return (
    <div className="fixed inset-0 z-[80] flex items-end justify-end sm:inset-auto sm:right-4 sm:bottom-4">
      <button type="button" aria-label={t("Tutup", "Close")} onClick={onClose} className="absolute inset-0 bg-black/30 sm:hidden" />
      <div
        role="dialog"
        aria-label={t("Chat dengan tim PROViO", "Chat with the PROViO team")}
        className="relative flex h-[88dvh] w-full flex-col overflow-hidden rounded-t-2xl bg-white shadow-[0_-18px_50px_-20px_rgba(15,23,42,0.45)] sm:h-[560px] sm:w-[380px] sm:rounded-2xl sm:border sm:border-[#E2E8F0] sm:shadow-[0_24px_60px_-20px_rgba(15,23,42,0.45)]"
      >
        <div className="flex items-center gap-3 bg-gradient-to-br from-[#2F95FF] to-[#0055D4] px-4 py-3 text-white">
          <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-white/20">
            <Headset className="h-5 w-5" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-[14px] font-bold">Admin Support</p>
            <p className="truncate text-[11.5px] text-white/80">{t("Biasanya membalas di jam kerja", "Usually replies during business hours")}</p>
          </div>
          <button type="button" onClick={onClose} aria-label={t("Tutup", "Close")} className="rounded-lg p-1.5 hover:bg-white/15">
            <X className="h-5 w-5" />
          </button>
        </div>

        <div ref={listRef} className="flex-1 space-y-2 overflow-y-auto bg-[#F8FAFC] px-3 py-3">
          {loading ? (
            <p className="flex items-center justify-center gap-2 py-10 text-[12.5px] text-[#64748B]">
              <Loader2 className="h-4 w-4 animate-spin" /> {t("Memuat...", "Loading...")}
            </p>
          ) : messages.length === 0 ? (
            <div className="mx-auto mt-6 max-w-[280px] text-center">
              <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-[#E6F2FF] text-[#007AFF]">
                <MessageCircle className="h-6 w-6" />
              </span>
              <p className="mt-3 text-[14px] font-bold text-[#0F172A]">{t("Ada yang bisa kami bantu?", "How can we help?")}</p>
              <p className="mt-1 text-[12.5px] text-[#64748B]">
                {t("Tulis pertanyaan Anda, tim PROViO akan membalas di sini.", "Write your question; the PROViO team will reply here.")}
              </p>
            </div>
          ) : (
            messages.map((m) => {
              const mine = m.sender_type === "user";
              return (
                <div key={m.id} className={cn("flex", mine ? "justify-end" : "justify-start")}>
                  <div
                    className={cn(
                      "max-w-[82%] rounded-2xl px-3 py-2 text-[13px] shadow-xs",
                      mine ? "rounded-br-md bg-[#007AFF] text-white" : "rounded-bl-md border border-[#E2E8F0] bg-white text-[#0F172A]",
                    )}
                  >
                    {!mine && <p className="mb-0.5 text-[10.5px] font-semibold text-[#007AFF]">Admin Support</p>}
                    <p className="break-words whitespace-pre-wrap">{m.content}</p>
                    <p className={cn("mt-0.5 text-right text-[10px]", mine ? "text-white/75" : "text-[#94A3B8]")}>
                      {m.masked && <span className="mr-1">{t("disensor", "censored")} ·</span>}
                      {timeLabel(m.created_at, locale)}
                    </p>
                  </div>
                </div>
              );
            })
          )}
        </div>

        <div className="border-t border-[#E2E8F0] bg-white p-2.5 pb-[max(0.625rem,env(safe-area-inset-bottom))]">
          {error && (
            <p className="mb-2 flex items-start gap-1.5 rounded-lg bg-[#FEF2F2] px-2.5 py-1.5 text-[12px] text-[#B91C1C]">
              <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              {error}
            </p>
          )}
          <div className="flex items-end gap-2">
            <textarea
              value={text}
              onChange={(e) => setText(e.target.value.slice(0, MAX_LEN))}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void send();
                }
              }}
              rows={1}
              placeholder={t("Tulis pesan...", "Write a message...")}
              aria-label={t("Pesan", "Message")}
              className="max-h-32 min-h-10 flex-1 resize-none rounded-xl border border-[#CBD5E1] px-3 py-2 text-[13px] focus:border-[#007AFF] focus:ring-4 focus:ring-[#007AFF]/15 focus:outline-none"
            />
            <button
              type="button"
              onClick={() => void send()}
              disabled={!text.trim() || sending}
              aria-label={t("Kirim", "Send")}
              className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#007AFF] text-white disabled:opacity-50"
            >
              {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
            </button>
          </div>
          <p className="mt-1.5 px-1 text-[10.5px] text-[#94A3B8]">
            {t(
              "Jangan bagikan OTP, PIN, password atau nomor telepon di chat. Pesan yang melanggar aturan otomatis ditolak.",
              "Never share an OTP, PIN, password or phone number in chat. Messages that break the rules are rejected automatically.",
            )}
          </p>
        </div>
      </div>
    </div>
  );
}
