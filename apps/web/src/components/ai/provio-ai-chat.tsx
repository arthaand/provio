"use client";

import { useQuery } from "@tanstack/react-query";
import { Bot, Database, Loader2, Send, Sparkles, X } from "lucide-react";
import { useState } from "react";
import { api, errorMessage } from "@/lib/api/client";
import { useSellerStores } from "@/lib/enterprise/seller-store-context";
import { useLocale } from "@/lib/i18n/locale-context";
import { cn } from "@/lib/utils/format";

type ChatMessage = {
  id: string;
  role: "user" | "assistant";
  content: string;
  toolsUsed?: string[];
  ragSources?: string[];
  mode?: string;
};

const QUICK_PROMPTS_ID = [
  "Cek profit bulan ini",
  "Kenapa bulan ini omset turun?",
  "SKU apa yang wajib restock?",
  "Cek retur menunggu diterima",
];

const QUICK_PROMPTS_EN = [
  "Check profit this month",
  "Why did sales drop this month?",
  "Which SKUs need restock?",
  "Check pending returns",
];

function renderInline(text: string): React.ReactNode[] {
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, idx) => {
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      return (
        <strong key={idx} className="font-semibold">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      return (
        <code
          key={idx}
          className="rounded bg-slate-200/80 px-1 py-0.5 font-mono text-[11px] font-semibold text-[#0F172A]"
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return <span key={idx}>{part}</span>;
  });
}

function FormattedMessage({ content, isUser }: { content: string; isUser: boolean }) {
  if (isUser) {
    return <div className="whitespace-pre-wrap leading-relaxed">{content}</div>;
  }
  const lines = content.split("\n");
  return (
    <div className="space-y-1.5 leading-relaxed">
      {lines.map((raw, i) => {
        const line = raw.trimEnd();
        if (!line.trim()) return <div key={i} className="h-1" />;
        if (line.startsWith("### ") || line.startsWith("## ")) {
          const title = line.replace(/^#{2,3}\s+/, "");
          return (
            <p key={i} className="pt-1 text-[12.5px] font-bold text-[#0F172A]">
              {renderInline(title)}
            </p>
          );
        }
        if (/^[-*]\s+/.test(line)) {
          return (
            <div key={i} className="flex items-start gap-2 pl-1">
              <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-[#007AFF]" />
              <span className="min-w-0 flex-1">{renderInline(line.replace(/^[-*]\s+/, ""))}</span>
            </div>
          );
        }
        if (/^\d+\.\s+/.test(line)) {
          const num = line.match(/^(\d+\.)\s+/)?.[1] ?? "";
          return (
            <div key={i} className="flex items-start gap-1.5 pl-1">
              <span className="shrink-0 font-bold text-[#007AFF]">{num}</span>
              <span className="min-w-0 flex-1">{renderInline(line.replace(/^\d+\.\s+/, ""))}</span>
            </div>
          );
        }
        return <p key={i}>{renderInline(line)}</p>;
      })}
    </div>
  );
}

export function ProvioAIChat() {
  const { activeStore, selectedStoreScope } = useSellerStores();
  const { locale: lang, setLocale: setLang } = useLocale();
  const subQuery = useQuery({
    queryKey: ["subscription"],
    queryFn: () =>
      api<{ has_plan: boolean; plan_code: string; plan_name: string }>("/subscription"),
    staleTime: 60_000,
  });
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [syncingRag, setSyncingRag] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([
    {
      id: "welcome",
      role: "assistant",
      content:
        "Halo! Saya **PROViO AI Copilot** yang terhubung langsung ke **MCP Tools** (Finance, Demand, PO, Returns) dan **RAG Knowledge Base**. Silakan tanya apa saja.",
    },
  ]);

  const storeId =
    selectedStoreScope !== "ALL" && selectedStoreScope !== "NONE"
      ? activeStore?.id || selectedStoreScope
      : undefined;

  const sub = subQuery.data;
  const isEnterprisePlan =
    !!sub?.has_plan &&
    (sub.plan_code?.toUpperCase().includes("ENTERPRISE") ||
      sub.plan_name?.toUpperCase().includes("ENTERPRISE"));

  if (!isEnterprisePlan) {
    return null;
  }

  async function sendMessage(text?: string) {
    const q = (text ?? input).trim();
    if (!q || busy) return;
    const userMsg: ChatMessage = { id: `u-${Date.now()}`, role: "user", content: q };
    setMessages((prev) => [...prev, userMsg]);
    if (!text) setInput("");
    setBusy(true);
    try {
      const res = await api<{
        reply: string;
        mode: string;
        tools_used?: string[];
        rag_sources?: string[];
      }>("/ai/chat", {
        method: "POST",
        body: {
          message: q,
          store_id: storeId,
          language: lang,
          history: messages.slice(-6).map((m) => ({ role: m.role, content: m.content })),
        },
      });
      setMessages((prev) => [
        ...prev,
        {
          id: `a-${Date.now()}`,
          role: "assistant",
          content: res.reply,
          toolsUsed: res.tools_used ?? [],
          ragSources: res.rag_sources ?? [],
          mode: res.mode,
        },
      ]);
    } catch (err) {
      setMessages((prev) => [
        ...prev,
        {
          id: `e-${Date.now()}`,
          role: "assistant",
          content: `Gagal memproses permintaan: ${errorMessage(err)}`,
        },
      ]);
    } finally {
      setBusy(false);
    }
  }

  async function handleSyncCatalog() {
    if (syncingRag) return;
    setSyncingRag(true);
    try {
      const res = await api<{ synced_products: number }>("/ai/rag/sync-catalog", { method: "POST" });
      setMessages((prev) => [
        ...prev,
        {
          id: `s-${Date.now()}`,
          role: "assistant",
          content: `Katalog produk berhasil diindeks ke **RAG** (${res.synced_products} produk aktif + SOP bawaan siap dicari).`,
          toolsUsed: ["sync_rag_catalog"],
        },
      ]);
    } catch (err) {
      setMessages((prev) => [
        ...prev,
        { id: `se-${Date.now()}`, role: "assistant", content: `Gagal sync RAG: ${errorMessage(err)}` },
      ]);
    } finally {
      setSyncingRag(false);
    }
  }

  return (
    <>
      {!open && (
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label="Buka PROViO AI Copilot"
          className="fixed right-5 bottom-20 z-40 inline-flex items-center gap-2 rounded-full bg-[#007AFF] px-4 py-2.5 text-[12.5px] font-bold text-white shadow-lg transition hover:bg-[#0062CC] md:bottom-5"
        >
          <Sparkles className="h-4 w-4" />
          <span>AI Copilot</span>
        </button>
      )}

      {open && (
        <div className="fixed right-4 bottom-4 z-50 flex h-[580px] max-h-[84vh] w-[calc(100vw-2rem)] max-w-[460px] flex-col overflow-hidden rounded-2xl border border-[#DCE3EE] bg-white shadow-2xl">
          <div className="flex items-center justify-between border-b border-[#E2E8F0] bg-[#F8FAFC] px-4 py-3">
            <div className="flex items-center gap-2">
              <div className="flex h-8 w-8 items-center justify-center rounded-xl bg-[#007AFF] text-white">
                <Bot className="h-4 w-4" />
              </div>
              <div>
                <p className="text-[13px] font-bold text-[#0F172A]">PROViO AI Copilot</p>
                <p className="text-[11px] text-[#64748B]">
                  MCP + RAG {activeStore ? `· ${activeStore.storeName}` : "· Semua Store"}
                </p>
              </div>
            </div>
            <div className="flex items-center gap-1.5">
              <div
                className="inline-flex items-center gap-0.5 rounded-full border border-[#007AFF]/20 bg-white p-0.5 text-[10.5px] font-bold shadow-xs"
                role="group"
                aria-label="Bahasa balasan"
              >
                <button
                  type="button"
                  onClick={() => setLang("id")}
                  className={cn(
                    "rounded-full px-2 py-0.5 transition cursor-pointer",
                    lang === "id"
                      ? "bg-gradient-to-r from-[#007AFF] to-[#5856D6] text-white shadow-xs"
                      : "text-[#3B82F6] hover:bg-[#007AFF]/10 hover:text-[#0051B3]",
                  )}
                >
                  🇮🇩 ID
                </button>
                <button
                  type="button"
                  onClick={() => setLang("en")}
                  className={cn(
                    "rounded-full px-2 py-0.5 transition cursor-pointer",
                    lang === "en"
                      ? "bg-gradient-to-r from-[#007AFF] to-[#5856D6] text-white shadow-xs"
                      : "text-[#3B82F6] hover:bg-[#007AFF]/10 hover:text-[#0051B3]",
                  )}
                >
                  🇺🇸 EN
                </button>
              </div>
              <button
                type="button"
                onClick={() => void handleSyncCatalog()}
                disabled={syncingRag}
                title="Indeks katalog produk ke RAG"
                className="inline-flex h-7 items-center gap-1 rounded-lg border border-[#DCE3EE] bg-white px-2 text-[11px] font-semibold text-[#334155] hover:bg-[#F1F5F9] disabled:opacity-50"
              >
                {syncingRag ? <Loader2 className="h-3 w-3 animate-spin" /> : <Database className="h-3 w-3 text-[#007AFF]" />}
                <span>Sync RAG</span>
              </button>
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label="Tutup AI Copilot"
                className="rounded-lg p-1 text-[#64748B] hover:bg-[#E2E8F0]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          </div>

          <div className="flex-1 space-y-3 overflow-y-auto p-3.5 text-[12.5px]">
            {messages.map((m) => (
              <div key={m.id} className={cn("flex flex-col", m.role === "user" ? "items-end" : "items-start")}>
                <div
                  className={cn(
                    "max-w-[92%] rounded-2xl px-3.5 py-2.5",
                    m.role === "user"
                      ? "bg-[#007AFF] text-white"
                      : "border border-[#E2E8F0] bg-[#F8FAFC] text-[#0F172A]",
                  )}
                >
                  <FormattedMessage content={m.content} isUser={m.role === "user"} />
                </div>
                {((m.toolsUsed && m.toolsUsed.length > 0) || (m.ragSources && m.ragSources.length > 0)) && (
                  <div className="mt-1 flex flex-wrap gap-1">
                    {m.toolsUsed?.map((t, i) => (
                      <span
                        key={`${t}-${i}`}
                        className="rounded-md bg-[#EFF6FF] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#1D4ED8]"
                      >
                        MCP: {t}
                      </span>
                    ))}
                    {m.ragSources && m.ragSources.length > 0 && (
                      <span className="rounded-md bg-[#ECFDF5] px-1.5 py-0.5 text-[10px] font-semibold text-[#047857]">
                        RAG: {m.ragSources.length} sumber
                      </span>
                    )}
                  </div>
                )}
              </div>
            ))}
            {busy && (
              <div className="inline-flex items-center gap-2 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2 text-[12px] text-[#64748B]">
                <Loader2 className="h-3.5 w-3.5 animate-spin text-[#007AFF]" />
                <span>Mengambil data dari MCP &amp; RAG...</span>
              </div>
            )}
          </div>

          <div className="border-t border-[#E2E8F0] bg-[#F8FAFC] px-3 py-2">
            <div className="mb-2 flex flex-wrap gap-1.5">
              {(lang === "en" ? QUICK_PROMPTS_EN : QUICK_PROMPTS_ID).map((qp) => (
                <button
                  key={qp}
                  type="button"
                  onClick={() => void sendMessage(qp)}
                  disabled={busy}
                  className="rounded-full border border-[#DCE3EE] bg-white px-2.5 py-1 text-[11px] font-medium text-[#334155] hover:border-[#007AFF] hover:text-[#007AFF]"
                >
                  {qp}
                </button>
              ))}
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void sendMessage();
              }}
              className="flex items-center gap-2"
            >
              <input
                type="text"
                value={input}
                onChange={(e) => setInput(e.target.value)}
                placeholder={lang === "en" ? "Ask profit, stock, PO, returns, or SOP..." : "Tanya profit, stok, PO, retur, atau SOP..."}
                className="h-9 flex-1 rounded-xl border border-[#DCE3EE] bg-white px-3 text-[12.5px] text-[#0F172A] outline-none focus:border-[#007AFF]"
              />
              <button
                type="submit"
                disabled={busy || !input.trim()}
                aria-label="Kirim pesan"
                className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[#007AFF] text-white hover:bg-[#0062CC] disabled:opacity-50"
              >
                <Send className="h-4 w-4" />
              </button>
            </form>
          </div>
        </div>
      )}
    </>
  );
}
