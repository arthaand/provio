"use client";

import { ArrowLeft, Check, Layers, Search } from "lucide-react";
import { useMemo, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import type { MasterSkuRecord } from "@/lib/enterprise/mock-data";
import { cn, formatNumber } from "@/lib/utils/format";
import { inputCls, ProductThumb } from "./ui";

export type ParentGroup = {
  parentSku: string;
  productName: string;
  imageUrl?: string;
  variants: MasterSkuRecord[];
  stock: number;
};

/** Groups SKUs by their parent SKU (SKU Induk), in name order. */
export function groupByParent(products: MasterSkuRecord[]): ParentGroup[] {
  const map = new Map<string, ParentGroup>();
  for (const p of products) {
    const key = p.parentSku || p.sku;
    let g = map.get(key);
    if (!g) {
      g = { parentSku: key, productName: p.productName, imageUrl: p.parentImageUrl || p.imageUrl, variants: [], stock: 0 };
      map.set(key, g);
    }
    g.variants.push(p);
    g.stock += p.physicalStock;
    if (!g.imageUrl) g.imageUrl = p.parentImageUrl || p.imageUrl;
  }
  for (const g of map.values()) g.variants.sort((a, b) => a.sku.localeCompare(b.sku));
  return Array.from(map.values()).sort((a, b) => a.productName.localeCompare(b.productName, "id"));
}

const rupiah = (n: number) =>
  new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 }).format(n);

/**
 * Adds the variants of one parent SKU to a purchase order at once: pick the
 * parent, tick the variants and set their quantities.
 */
export function ParentSkuAdder({
  open,
  onClose,
  products,
  chosenIds,
  purchasePriceOf,
  onAdd,
}: {
  open: boolean;
  onClose: () => void;
  products: MasterSkuRecord[];
  chosenIds: Set<string>;
  /** Harga beli terakhir per variant (bukan HPP). */
  purchasePriceOf: (variantId: string) => number;
  onAdd:(items: { product: MasterSkuRecord; qty: number }[]) => void;
}) {
  const groups = useMemo(() => groupByParent(products), [products]);
  const [query, setQuery] = useState("");
  const [parent, setParent] = useState<ParentGroup | null>(null);
  const [qty, setQty] = useState<Record<string, number>>({});
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [bulkQty, setBulkQty] = useState(1);

  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = q
      ? groups.filter(
          (g) =>
            g.parentSku.toLowerCase().includes(q) ||
            g.productName.toLowerCase().includes(q) ||
            g.variants.some((v) => v.sku.toLowerCase().includes(q)),
        )
      : groups;
    return list.slice(0, 50);
  }, [groups, query]);

  function choose(g: ParentGroup) {
    const fresh = g.variants.filter((v) => !chosenIds.has(v.id));
    setParent(g);
    setPicked(new Set(fresh.map((v) => v.id)));
    setQty(Object.fromEntries(g.variants.map((v) => [v.id, bulkQty])));
  }

  function reset() {
    setParent(null);
    setQuery("");
    setPicked(new Set());
    setQty({});
  }

  function close() {
    reset();
    onClose();
  }

  const addable = parent ? parent.variants.filter((v) => picked.has(v.id) && !chosenIds.has(v.id)) : [];
  const invalidQty = addable.some((v) => !(qty[v.id] > 0));
  const units = addable.reduce((s, v) => s + (qty[v.id] || 0), 0);
  const value = addable.reduce((s, v) => s + (qty[v.id] || 0) * purchasePriceOf(v.id), 0);

  return (
    <DetailDrawer
      open={open}
      onClose={close}
      title={parent ? `${parent.productName}` : "Tambah per SKU Induk"}
      subtitle={
        parent
          ? `SKU Induk ${parent.parentSku} · ${parent.variants.length} variasi`
          : "Pilih SKU induk, lalu tentukan variasi dan jumlahnya."
      }
      footer={
        parent ? (
          <button
            type="button"
            disabled={addable.length === 0 || invalidQty}
            onClick={() => {
              onAdd(addable.map((v) => ({ product: v, qty: qty[v.id] })));
              close();
            }}
            className="inline-flex h-10 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            <Check className="h-4 w-4" />
            <span>
              Tambahkan {formatNumber(addable.length)} variasi · {formatNumber(units)} unit
              {value > 0 ? ` · ${rupiah(value)}` : ""}
            </span>
          </button>
        ) : undefined
      }
    >
      {!parent ? (
        <div className="space-y-3">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-[#94A3B8]" />
            <input
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Cari SKU induk atau nama produk…"
              className={cn(inputCls, "pl-9")}
            />
          </div>
          {matches.length === 0 ? (
            <p className="py-8 text-center text-[12.5px] text-[#64748B]">Tidak ada SKU induk yang cocok.</p>
          ) : (
            <div className="space-y-1.5">
              {matches.map((g) => {
                const inPo = g.variants.filter((v) => chosenIds.has(v.id)).length;
                return (
                  <button
                    key={g.parentSku}
                    type="button"
                    onClick={() => choose(g)}
                    className="flex w-full items-center gap-3 rounded-xl border border-[#EEF2F7] px-3 py-2 text-left hover:border-[#B3D7FF] hover:bg-[#F5FAFF]"
                  >
                    <ProductThumb src={g.imageUrl} alt={g.productName} size={44} />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-semibold text-[#0F172A]">{g.productName}</p>
                      <p className="font-mono text-[11.5px] font-bold text-[#007AFF]">{g.parentSku}</p>
                      <p className="text-[11px] text-[#64748B]">
                        {g.variants.length} variasi · stok {formatNumber(g.stock)}
                        {inPo > 0 ? ` · ${inPo} sudah di PO` : ""}
                      </p>
                    </div>
                    <Layers className="h-4 w-4 shrink-0 text-[#94A3B8]" />
                  </button>
                );
              })}
              {groups.length > matches.length && (
                <p className="pt-1 text-center text-[11.5px] text-[#94A3B8]">Ketik untuk mempersempit pencarian.</p>
              )}
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-3">
          <button
            type="button"
            onClick={reset}
            className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#007AFF]"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> Pilih SKU induk lain
          </button>
          <div className="flex items-center gap-3 rounded-xl bg-[#F8FAFC] p-3">
            <ProductThumb src={parent.imageUrl} alt={parent.productName} size={64} />
            <div className="min-w-0">
              <p className="text-[13px] font-bold text-[#0F172A]">{parent.productName}</p>
              <p className="font-mono text-[12px] font-bold text-[#007AFF]">{parent.parentSku}</p>
              <p className="text-[11.5px] text-[#64748B]">
                {parent.variants.length} variasi · stok {formatNumber(parent.stock)}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
            <button
              type="button"
              onClick={() => {
                const fresh = parent.variants.filter((v) => !chosenIds.has(v.id)).map((v) => v.id);
                setPicked((prev) => (fresh.every((id) => prev.has(id)) ? new Set() : new Set(fresh)));
              }}
              className="font-semibold text-[#007AFF]"
            >
              {parent.variants.filter((v) => !chosenIds.has(v.id)).every((v) => picked.has(v.id))
                ? "Batalkan semua"
                : "Pilih semua"}
            </button>
            <label className="flex items-center gap-1.5 text-[#475569]">
              Qty semua variasi
              <input
                type="number"
                min={1}
                value={bulkQty}
                onChange={(e) => setBulkQty(Math.max(1, Math.floor(Number(e.target.value)) || 1))}
                className="h-8 w-20 rounded-lg border border-[#CBD5E1] px-2 text-right"
              />
              <button
                type="button"
                onClick={() => setQty(Object.fromEntries(parent.variants.map((v) => [v.id, bulkQty])))}
                className="h-8 rounded-lg bg-[#E6F2FF] px-2.5 font-semibold text-[#007AFF] hover:bg-[#CCE4FF]"
              >
                Terapkan
              </button>
            </label>
          </div>

          <div className="space-y-1.5">
            {parent.variants.map((v) => {
              const already = chosenIds.has(v.id);
              const on = picked.has(v.id) && !already;
              return (
                <div
                  key={v.id}
                  className={cn(
                    "flex items-center gap-2.5 rounded-xl border px-2.5 py-2",
                    already ? "border-[#EEF2F7] bg-[#F8FAFC] opacity-60" : on ? "border-[#B3D7FF] bg-[#F5FAFF]" : "border-[#EEF2F7]",
                  )}
                >
                  <input
                    type="checkbox"
                    checked={on}
                    disabled={already}
                    aria-label={`Pilih ${v.sku}`}
                    onChange={() =>
                      setPicked((prev) => {
                        const next = new Set(prev);
                        if (next.has(v.id)) next.delete(v.id);
                        else next.add(v.id);
                        return next;
                      })
                    }
                    className="h-4 w-4 accent-[#007AFF]"
                  />
                  <ProductThumb src={v.imageUrl} alt={v.variant} size={44} />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-[12.5px] font-semibold text-[#0F172A]">
                      {v.variant && v.variant !== "Default" ? v.variant : v.productName}
                    </p>
                    <p className="truncate font-mono text-[11px] text-[#007AFF]">{v.sku}</p>
                    <p className="text-[11px] text-[#64748B]">
                      stok {formatNumber(v.physicalStock)} · Beli terakhir{" "}
                      {purchasePriceOf(v.id) > 0 ? rupiah(purchasePriceOf(v.id)) : "belum ada"} · HPP{" "}
                      {v.costPrice > 0 ? rupiah(v.costPrice) : "belum diisi"}
                      {already ? " · sudah di PO" : ""}
                    </p>
                  </div>
                  <input
                    type="number"
                    min={1}
                    value={qty[v.id] ?? bulkQty}
                    disabled={!on}
                    aria-label={`Jumlah ${v.sku}`}
                    onChange={(e) => setQty((q) => ({ ...q, [v.id]: Math.max(0, Math.floor(Number(e.target.value))) }))}
                    className="h-9 w-20 rounded-lg border border-[#CBD5E1] px-2 text-right text-[13px] disabled:bg-[#F1F5F9]"
                  />
                </div>
              );
            })}
          </div>
          {invalidQty && <p className="text-[12px] text-[#DC2626]">Jumlah setiap variasi yang dipilih harus lebih dari 0.</p>}
        </div>
      )}
    </DetailDrawer>
  );
}
