"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Check } from "lucide-react";
import { useEffect, useState } from "react";
import { api, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils/format";
import { METHOD_LABEL, type CostMethod, type CostSettings } from "./types";

const METHODS: { value: CostMethod; desc: string; example: string }[] = [
  {
    value: "AVERAGE",
    desc: "Setiap penerimaan barang (GRN) menghitung ulang HPP dari stok lama dan barang baru. Disarankan; sesuai PSAK 14 (rata-rata tertimbang).",
    example: "Stok 10 @ Rp10.000, masuk 30 @ Rp12.000 → HPP (100.000 + 360.000) / 40 = Rp11.500",
  },
  {
    value: "LAST_PURCHASE",
    desc: "HPP selalu mengikuti harga beli (landed) penerimaan terakhir. Sederhana, tetapi nilai stok lama ikut berubah.",
    example: "Masuk 30 @ Rp12.000 → HPP Rp12.000",
  },
  {
    value: "MANUAL",
    desc: "Penerimaan barang tidak mengubah HPP. HPP hanya diubah lewat edit manual atau impor.",
    example: "HPP tetap sampai diubah",
  },
];

function Toggle({ on, onChange, label, desc, disabled }: { on: boolean; onChange: (v: boolean) => void; label: string; desc: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      disabled={disabled}
      onClick={() => onChange(!on)}
      className="flex w-full items-start gap-3 rounded-xl border border-[#E2E8F0] px-3 py-2.5 text-left hover:bg-[#F8FAFC] disabled:opacity-60"
    >
      <span className={cn("mt-0.5 inline-flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition", on ? "bg-[#34C759]" : "bg-[#CBD5E1]")}>
        <span className={cn("h-4 w-4 rounded-full bg-white shadow transition", on && "translate-x-4")} />
      </span>
      <span>
        <span className="block text-[12.5px] font-bold text-[#0F172A]">{label}</span>
        <span className="block text-[11.5px] text-[#64748B]">{desc}</span>
      </span>
    </button>
  );
}

export function HppSettings({ canWrite }: { canWrite: boolean }) {
  const queryClient = useQueryClient();
  const query = useQuery({ queryKey: ["hpp", "settings"], queryFn: () => api<CostSettings>("/purchase/costs/settings") });
  const [draft, setDraft] = useState<CostSettings | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ tone: "ok" | "err"; text: string } | null>(null);
  const s = draft ?? query.data;
  const dirty = !!draft && !!query.data && JSON.stringify(draft) !== JSON.stringify(query.data);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  if (!s) {
    return <p className="py-6 text-center text-[12.5px] text-[#94A3B8]">{query.isError ? errorMessage(query.error) : "Memuat…"}</p>;
  }

  async function save() {
    if (!draft) return;
    setBusy(true);
    setMsg(null);
    try {
      const saved = await api<CostSettings>("/purchase/costs/settings", { method: "PUT", body: draft });
      queryClient.setQueryData(["hpp", "settings"], saved);
      setDraft(null);
      setMsg({ tone: "ok", text: "Metode HPP disimpan. Berlaku untuk penerimaan barang berikutnya." });
    } catch (err) {
      setMsg({ tone: "err", text: errorMessage(err) });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[1.3fr_1fr]">
      <div className="space-y-2 rounded-2xl border border-[#E6ECF5] bg-white p-4">
        <h3 className="text-[14px] font-bold text-[#0F172A]">Metode penentuan HPP</h3>
        {METHODS.map((m) => (
          <button
            key={m.value}
            type="button"
            disabled={!canWrite}
            aria-pressed={s.method === m.value}
            onClick={() => setDraft({ ...s, method: m.value })}
            className={cn(
              "block w-full rounded-xl border px-3 py-2.5 text-left transition disabled:cursor-default",
              s.method === m.value ? "border-[#007AFF] bg-[#E6F2FF]" : "border-[#E2E8F0] hover:bg-[#F8FAFC]",
            )}
          >
            <span className="flex items-center justify-between">
              <span className={cn("text-[13px] font-bold", s.method === m.value ? "text-[#007AFF]" : "text-[#0F172A]")}>
                {METHOD_LABEL[m.value]}
              </span>
              {s.method === m.value && <Check className="h-4 w-4 text-[#007AFF]" />}
            </span>
            <span className="mt-0.5 block text-[12px] text-[#475569]">{m.desc}</span>
            <span className="mt-1 block font-mono text-[11px] text-[#64748B]">{m.example}</span>
          </button>
        ))}
      </div>

      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-4">
        <h3 className="text-[14px] font-bold text-[#0F172A]">Komponen harga beli (landed cost)</h3>
        <p className="text-[12px] text-[#64748B]">
          Harga satuan PO dikurangi diskon PO, lalu ditambah komponen di bawah. Komponen PO dibagi ke tiap baris sesuai nilai
          barisnya.
        </p>
        <Toggle
          on={s.include_tax}
          disabled={!canWrite}
          onChange={(v) => setDraft({ ...s, include_tax: v })}
          label="PPN masuk HPP"
          desc="Aktifkan bila PPN masukan tidak dikreditkan (bukan PKP). Matikan bila PPN dikreditkan."
        />
        <Toggle
          on={s.include_shipping}
          disabled={!canWrite}
          onChange={(v) => setDraft({ ...s, include_shipping: v })}
          label="Ongkos kirim masuk HPP"
          desc="Ongkir pembelian menjadi bagian biaya barang."
        />
        <p className="rounded-xl bg-[#F8FAFC] p-2.5 font-mono text-[11px] leading-relaxed text-[#475569]">
          PO 400.000 (A: 30 × 12.000), diskon 40.000, PPN 39.600, ongkir 20.000
          <br />→ bagian A per unit = 12.000 × (1 − 0,1) + 1.188 + 600 = <strong>12.588</strong>
        </p>
        {canWrite && (
          <div className="space-y-1.5">
            {dirty && (
              <p className="text-right">
                <span className="inline-block rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-0.5 text-[11px] font-bold text-[#B45309]">
                  Belum disimpan
                </span>
              </p>
            )}
            <button
              type="button"
              disabled={!dirty || busy}
              onClick={() => void save()}
              className="h-10 w-full rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
            >
              {busy ? "Menyimpan…" : "Simpan metode"}
            </button>
          </div>
        )}
        {msg && (
          <p className={cn("rounded-lg px-3 py-2 text-[12.5px]", msg.tone === "ok" ? "bg-[#F0FDF4] text-[#166534]" : "bg-[#FEF2F2] text-[#991B1B]")}>
            {msg.text}
          </p>
        )}
      </div>
    </div>
  );
}
