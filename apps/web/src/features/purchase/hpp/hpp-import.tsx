"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Download, FileUp, Upload } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { api, errorMessage } from "@/lib/api/client";
import { parseSpreadsheetOnServer } from "@/lib/utils/csv-sanitize";
import { cn, formatNumber } from "@/lib/utils/format";
import { parseAmount, rupiah, type CostUpdateResult } from "./types";
import { StackTableWrap } from "@/components/ui/stack-table-wrap";

type Parsed = { line: number; sku: string; raw: string; cost: number | null };

function parse(text: string): Parsed[] {
  const out: Parsed[] = [];
  text.split(/\r?\n/).forEach((line, i) => {
    if (!line.trim()) return;
    const cells = line.split(/\t|;|,(?=(?:[^"]*"[^"]*")*[^"]*$)/).map((c) => c.trim().replace(/^"|"$/g, ""));
    // A comma inside an amount ("12.500,50") splits it; join the rest back.
    const sku = cells[0] ?? "";
    const raw = cells.slice(1).join(",").trim();
    if (i === 0 && parseAmount(raw) === null && /sku/i.test(sku)) return; // header row
    out.push({ line: i + 1, sku, raw, cost: parseAmount(raw) });
  });
  return out;
}

const TEMPLATE = "SKU,HPP\nSKU-CONTOH-01,12500\nSKU-INDUK-CONTOH,8.750\n";

export function HppImport({
  canWrite,
  storeId,
  storeLabel,
}: {
  canWrite: boolean;
  storeId?: string;
  storeLabel?: string;
}) {
  const queryClient = useQueryClient();
  const [text, setText] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<CostUpdateResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const rows = useMemo(() => parse(text), [text]);
  const valid = rows.filter((r) => r.sku && r.cost !== null);
  const invalid = rows.filter((r) => !r.sku || r.cost === null);

  async function submit() {
    if (valid.length === 0 || busy) return;
    setBusy(true);
    setError(null);
    setResult(null);
    try {
      const res = await api<CostUpdateResult>("/purchase/costs/import", {
        method: "POST",
        headers: storeId ? { "X-Store-ID": storeId } : undefined,
        body: { rows: valid.map((r) => ({ sku: r.sku, cost: r.cost })), note },
      });
      setResult(res);
      await queryClient.invalidateQueries({ queryKey: ["hpp"] });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  function downloadTemplate() {
    const url = URL.createObjectURL(new Blob(["﻿" + TEMPLATE], { type: "text/csv;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "template-hpp.csv";
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_1fr]">
      <div className="space-y-3 rounded-2xl border border-[#E6ECF5] bg-white p-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h3 className="text-[14px] font-bold text-[#0F172A]">Impor HPP dari CSV / Excel</h3>
            <p className="text-[12px] text-[#64748B]">
              Dua kolom: <strong>SKU</strong> dan <strong>HPP</strong>. Isi SKU induk untuk menetapkan HPP yang sama ke semua
              variasinya. Angka boleh ditulis 12500, 12.500, atau Rp 12.500,50.
              {storeLabel ? (
                <span className="mt-1 block font-semibold text-[#1D4ED8]">
                  Impor dibatasi untuk SKU pada Store terpilih: {storeLabel}.
                </span>
              ) : null}
            </p>
          </div>
          <button
            type="button"
            onClick={downloadTemplate}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[#E2E8F0] px-2.5 text-[12px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            <Download className="h-3.5 w-3.5" /> Template
          </button>
        </div>
        <textarea
          rows={12}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setResult(null);
          }}
          placeholder={"SKU,HPP\nSKU-TASPRELRG5-HUR,45000\nSKU-DASIXO4BZP-01HI;12.500"}
          className="w-full rounded-xl border border-[#CBD5E1] p-3 font-mono text-[12.5px]"
        />
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={fileRef}
            type="file"
            accept=".xlsx,.csv,.txt,text/csv,text/plain,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (!f) return;
              setError(null);
              if (/\.(xlsx|xlsm)$/i.test(f.name)) {
                setBusy(true);
                void parseSpreadsheetOnServer(f)
                  .then((parsed) => {
                    setText(parsed.csv_text);
                    setResult(null);
                  })
                  .catch((err) => setError(errorMessage(err)))
                  .finally(() => setBusy(false));
              } else {
                void f.text().then((t) => {
                  setText(t);
                  setResult(null);
                });
              }
              e.target.value = "";
            }}
          />
          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#E2E8F0] px-3 text-[12.5px] font-semibold text-[#334155] hover:bg-[#F8FAFC]"
          >
            <FileUp className="h-4 w-4" /> Pilih file CSV / XLSX
          </button>
          <input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={500}
            placeholder="Catatan (opsional), mis. HPP awal per Desember"
            className="h-9 min-w-0 flex-1 rounded-xl border border-[#E2E8F0] px-3 text-[12.5px]"
          />
        </div>
        {canWrite && (
          <button
            type="button"
            disabled={valid.length === 0 || busy}
            onClick={() => void submit()}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            <Upload className="h-4 w-4" />
            {busy ? "Mengimpor…" : `Impor ${formatNumber(valid.length)} baris`}
          </button>
        )}
        {error && <p className="rounded-lg bg-[#FEF2F2] px-3 py-2 text-[12.5px] text-[#991B1B]">{error}</p>}
        {result && (
          <div className="rounded-xl border border-[#BBF7D0] bg-[#F0FDF4] px-3 py-2.5 text-[12.5px] text-[#166534]">
            <p className="font-semibold">
              {formatNumber(result.updated)} SKU diperbarui · {formatNumber(result.unchanged)} sudah sama
              {result.not_found.length > 0 ? ` · ${formatNumber(result.not_found.length)} SKU tidak ditemukan` : ""}
            </p>
            {result.not_found.length > 0 && (
              <p className="mt-1 font-mono text-[11.5px] text-[#B45309]">
                {result.not_found.slice(0, 30).join(", ")}
                {result.not_found.length > 30 ? ", …" : ""}
              </p>
            )}
          </div>
        )}
      </div>

      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-[14px] font-bold text-[#0F172A]">Pratinjau</h3>
          <p className="text-[12px] text-[#64748B]">
            <span className="font-semibold text-[#059669]">{formatNumber(valid.length)} valid</span>
            {invalid.length > 0 && <span className="font-semibold text-[#DC2626]"> · {formatNumber(invalid.length)} tidak valid</span>}
          </p>
        </div>
        {rows.length === 0 ? (
          <p className="py-10 text-center text-[12.5px] text-[#94A3B8]">Tempel data atau pilih file untuk melihat pratinjau.</p>
        ) : (
          <StackTableWrap className="max-h-[420px] overflow-auto">
            <table className="w-full text-[12.5px]">
              <thead className="sticky top-0 bg-white">
                <tr className="border-b border-[#E2E8F0] text-left text-[11px] text-[#64748B]">
                  <th className="py-1.5 pr-3 font-semibold">Baris</th>
                  <th className="py-1.5 pr-3 font-semibold">SKU</th>
                  <th className="py-1.5 text-right font-semibold">HPP</th>
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, 500).map((r) => (
                  <tr key={r.line} className={cn("border-b border-[#F1F5F9]", (!r.sku || r.cost === null) && "bg-[#FEF2F2]")}>
                    <td className="py-1 pr-3 text-[#94A3B8]">{r.line}</td>
                    <td className="py-1 pr-3 font-mono font-semibold text-[#0F172A]">{r.sku || "—"}</td>
                    <td className="py-1 text-right">
                      {r.cost === null ? (
                        <span className="text-[#DC2626]">“{r.raw}” bukan angka</span>
                      ) : (
                        <span className="font-semibold">{rupiah(r.cost)}</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {rows.length > 500 && (
              <p className="pt-2 text-center text-[11.5px] text-[#94A3B8]">
                Menampilkan 500 dari {formatNumber(rows.length)} baris; semua baris valid tetap diimpor.
              </p>
            )}
          </StackTableWrap>
        )}
      </div>
    </div>
  );
}
