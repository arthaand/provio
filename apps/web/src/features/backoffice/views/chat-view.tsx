"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CheckCircle2, Loader2, MessageCircle, RotateCcw, Search, Send, ShieldAlert } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { useModerationText } from "@/components/support/support-chat";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";
import { bo } from "../api";
import { useToast } from "../ui";

type Conversation = {
  id: string;
  merchant_name: string;
  user_name: string;
  status: "OPEN" | "CLOSED";
  last_message: string;
  last_sender: "" | "user" | "staff";
  last_message_at: string | null;
  unread_for_staff: number;
  unread_for_user: number;
  created_at: string;
};

type Message = {
  id: string;
  sender_type: "user" | "staff";
  sender_name: string;
  content: string;
  masked: boolean;
  created_at: string;
};

type Thread = { conversation: Conversation; messages: Message[] };

/** Backoffice > Live Chat: inbox of merchant users' threads and the reply box. */
export function ChatView() {
  const { t, locale } = useLocale();
  const qc = useQueryClient();
  const toast = useToast();
  const moderationText = useModerationText();
  const [filter, setFilter] = useState<"OPEN" | "CLOSED" | "">("OPEN");
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const listRef = useRef<HTMLDivElement>(null);
  const dateLocale = locale === "en" ? "en-GB" : "id-ID";

  const inbox = useQuery({
    queryKey: ["backoffice", "chats", filter],
    queryFn: () => bo<{ items: Conversation[] }>("/chats", { query: filter ? { status: filter } : {} }),
    refetchInterval: 5000,
  });
  const thread = useQuery({
    queryKey: ["backoffice", "chat", selectedId],
    queryFn: () => bo<Thread>(`/chats/${selectedId}`),
    enabled: !!selectedId,
    refetchInterval: 4000,
  });

  const rows = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (inbox.data?.items ?? []).filter((c) => !q || `${c.merchant_name} ${c.user_name} ${c.last_message}`.toLowerCase().includes(q));
  }, [inbox.data, search]);
  const waiting = (inbox.data?.items ?? []).filter((c) => c.unread_for_staff > 0).length;
  const conv = thread.data?.conversation;
  const messages = thread.data?.messages ?? [];
  const lastId = messages[messages.length - 1]?.id;

  useEffect(() => {
    listRef.current?.scrollTo({ top: listRef.current.scrollHeight });
  }, [lastId, selectedId]);

  const fmt = (iso: string | null) =>
    iso ? new Date(iso).toLocaleString(dateLocale, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : "";

  async function send() {
    const content = text.trim();
    if (!content || !selectedId || sending) return;
    setSending(true);
    setError("");
    try {
      await bo(`/chats/${selectedId}/messages`, { method: "POST", body: { content } });
      setText("");
      await qc.invalidateQueries({ queryKey: ["backoffice", "chat", selectedId] });
      await qc.invalidateQueries({ queryKey: ["backoffice", "chats"] });
    } catch (err) {
      setError(moderationText(err));
    } finally {
      setSending(false);
    }
  }

  async function setStatus(status: "OPEN" | "CLOSED") {
    if (!selectedId) return;
    try {
      await bo(`/chats/${selectedId}/status`, { method: "PUT", body: { status } });
      toast.success(status === "CLOSED" ? t("Percakapan ditutup.", "Conversation closed.") : t("Percakapan dibuka lagi.", "Conversation reopened."));
      await qc.invalidateQueries({ queryKey: ["backoffice"] });
    } catch (err) {
      toast.error(err);
    }
  }

  return (
    <div>
      <EnterprisePageHeader
        category={t("Layanan", "Service")}
        title={t("Live Chat", "Live Chat")}
        description={t(
          "Balas chat dari pengguna merchant secara langsung. Semua pesan disaring otomatis dengan daftar kata terlarang.",
          "Reply to merchant users' chats in real time. Every message is filtered automatically against the banned-word list.",
        )}
      />

      <div className="grid h-[calc(100dvh-220px)] min-h-[480px] grid-cols-1 overflow-hidden rounded-2xl border border-line bg-white md:grid-cols-[320px_minmax(0,1fr)]">
        {/* Inbox */}
        <div className={cn("flex min-h-0 flex-col border-r border-line", selectedId && "max-md:hidden")}>
          <div className="space-y-2 border-b border-line p-3">
            <div className="grid grid-cols-3 gap-1 rounded-xl bg-surface p-1">
              {(
                [
                  ["OPEN", t("Terbuka", "Open")],
                  ["", t("Semua", "All")],
                  ["CLOSED", t("Ditutup", "Closed")],
                ] as const
              ).map(([key, label]) => (
                <button
                  key={key || "all"}
                  type="button"
                  onClick={() => setFilter(key)}
                  className={cn("rounded-lg py-1.5 text-[12px] font-semibold", filter === key ? "bg-white text-navy-900 shadow-xs" : "text-navy-500")}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="relative">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 h-4 w-4 -translate-y-1/2 text-navy-400" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={t("Cari merchant, pengguna, pesan…", "Search merchant, user, message…")}
                className="h-9 w-full rounded-xl border border-line pr-3 pl-8 text-[12.5px]"
              />
            </div>
            {waiting > 0 && (
              <p className="text-[11.5px] font-semibold text-amber-700">
                {t("{n} percakapan menunggu balasan", "{n} conversations waiting for a reply", { n: waiting })}
              </p>
            )}
          </div>
          <ul className="min-h-0 flex-1 divide-y divide-line overflow-y-auto">
            {inbox.isLoading ? (
              <li className="flex items-center justify-center gap-2 py-10 text-[12.5px] text-navy-500">
                <Loader2 className="h-4 w-4 animate-spin" /> {t("Memuat…", "Loading…")}
              </li>
            ) : rows.length === 0 ? (
              <li className="py-10 text-center text-[12.5px] text-navy-500">{t("Belum ada percakapan.", "No conversations yet.")}</li>
            ) : (
              rows.map((c) => (
                <li key={c.id}>
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedId(c.id);
                      setError("");
                    }}
                    className={cn("flex w-full gap-2.5 px-3 py-2.5 text-left hover:bg-surface", selectedId === c.id && "bg-indigo-50/70")}
                  >
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-indigo-100 text-[13px] font-bold text-indigo-700">
                      {(c.merchant_name || c.user_name || "?").charAt(0).toUpperCase()}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex items-center justify-between gap-2">
                        <span className="truncate text-[13px] font-semibold text-navy-900">{c.merchant_name || c.user_name || t("Pengguna", "User")}</span>
                        <span className="shrink-0 text-[10.5px] text-navy-400">{fmt(c.last_message_at)}</span>
                      </span>
                      {c.user_name && c.merchant_name && <span className="block truncate text-[11px] text-navy-500">{c.user_name}</span>}
                      <span className="flex items-center justify-between gap-2">
                        <span className={cn("truncate text-[12px]", c.unread_for_staff > 0 ? "font-semibold text-navy-900" : "text-navy-500")}>
                          {c.last_sender === "staff" ? `${t("Anda", "You")}: ` : ""}
                          {c.last_message}
                        </span>
                        {c.unread_for_staff > 0 ? (
                          <span className="flex h-4.5 min-w-4.5 shrink-0 items-center justify-center rounded-full bg-red-600 px-1 text-[10px] font-bold text-white">
                            {c.unread_for_staff}
                          </span>
                        ) : c.status === "CLOSED" ? (
                          <span className="shrink-0 rounded bg-surface px-1.5 text-[10px] font-semibold text-navy-500">{t("Ditutup", "Closed")}</span>
                        ) : null}
                      </span>
                    </span>
                  </button>
                </li>
              ))
            )}
          </ul>
        </div>

        {/* Thread */}
        <div className={cn("flex min-h-0 flex-col", !selectedId && "max-md:hidden")}>
          {!selectedId ? (
            <div className="m-auto max-w-xs text-center">
              <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-indigo-50 text-indigo-600">
                <MessageCircle className="h-6 w-6" />
              </span>
              <p className="mt-3 text-[14px] font-bold text-navy-900">{t("Pilih percakapan", "Pick a conversation")}</p>
              <p className="mt-1 text-[12.5px] text-navy-500">{t("Pesan dari pengguna merchant muncul di kiri.", "Messages from merchant users appear on the left.")}</p>
            </div>
          ) : (
            <>
              <div className="flex items-center gap-2.5 border-b border-line px-3 py-2.5">
                <button type="button" onClick={() => setSelectedId(null)} aria-label={t("Kembali", "Back")} className="rounded-lg p-1.5 hover:bg-surface md:hidden">
                  <ArrowLeft className="h-4 w-4" />
                </button>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[14px] font-bold text-navy-900">{conv?.merchant_name || conv?.user_name || "…"}</p>
                  {conv?.user_name && conv?.merchant_name && <p className="truncate text-[11.5px] text-navy-500">{conv.user_name}</p>}
                </div>
                {conv &&
                  (conv.status === "OPEN" ? (
                    <button
                      type="button"
                      onClick={() => void setStatus("CLOSED")}
                      className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line px-2.5 text-[12px] font-semibold text-navy-700 hover:bg-surface"
                    >
                      <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" /> {t("Tandai selesai", "Mark done")}
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => void setStatus("OPEN")}
                      className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line px-2.5 text-[12px] font-semibold text-navy-700 hover:bg-surface"
                    >
                      <RotateCcw className="h-3.5 w-3.5" /> {t("Buka lagi", "Reopen")}
                    </button>
                  ))}
              </div>

              <div ref={listRef} className="min-h-0 flex-1 space-y-2 overflow-y-auto bg-surface/50 px-3 py-3">
                {thread.isLoading ? (
                  <p className="flex items-center justify-center gap-2 py-10 text-[12.5px] text-navy-500">
                    <Loader2 className="h-4 w-4 animate-spin" /> {t("Memuat…", "Loading…")}
                  </p>
                ) : (
                  messages.map((m) => {
                    const staff = m.sender_type === "staff";
                    return (
                      <div key={m.id} className={cn("flex", staff ? "justify-end" : "justify-start")}>
                        <div
                          className={cn(
                            "max-w-[78%] rounded-2xl px-3 py-2 text-[13px] shadow-xs",
                            staff ? "rounded-br-md bg-indigo-600 text-white" : "rounded-bl-md border border-line bg-white text-navy-900",
                          )}
                        >
                          <p className={cn("mb-0.5 text-[10.5px] font-semibold", staff ? "text-white/80" : "text-indigo-600")}>{staff ? "Admin Support" : conv?.merchant_name || m.sender_name}</p>
                          <p className="break-words whitespace-pre-wrap">{m.content}</p>
                          <p className={cn("mt-0.5 text-right text-[10px]", staff ? "text-white/70" : "text-navy-400")}>
                            {m.masked && <span className="mr-1">{t("disensor", "censored")} ·</span>}
                            {fmt(m.created_at)}
                          </p>
                        </div>
                      </div>
                    );
                  })
                )}
              </div>

              <div className="border-t border-line p-2.5">
                {error && (
                  <p className="mb-2 flex items-start gap-1.5 rounded-lg bg-red-50 px-2.5 py-1.5 text-[12px] text-red-700">
                    <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                    {error}
                  </p>
                )}
                <div className="flex items-end gap-2">
                  <textarea
                    value={text}
                    onChange={(e) => setText(e.target.value.slice(0, 2000))}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && !e.shiftKey) {
                        e.preventDefault();
                        void send();
                      }
                    }}
                    rows={2}
                    placeholder={t("Tulis balasan… (Enter untuk kirim, Shift+Enter baris baru)", "Write a reply… (Enter to send, Shift+Enter for a new line)")}
                    aria-label={t("Balasan", "Reply")}
                    className="max-h-40 min-h-10 flex-1 resize-none rounded-xl border border-line px-3 py-2 text-[13px]"
                  />
                  <button
                    type="button"
                    onClick={() => void send()}
                    disabled={!text.trim() || sending}
                    aria-label={t("Kirim", "Send")}
                    className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-indigo-600 text-white disabled:opacity-50"
                  >
                    {sending ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
                  </button>
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
