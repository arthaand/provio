"use client";

import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { AlertTriangle, Loader2, Plus, Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { DetailDrawer } from "@/components/enterprise/enterprise-ui";
import { message, Notice, type Shop } from "@/features/growth/boost-view";
import { PromoDraftNetProfitCard, useStoreCalcDefaults } from "@/features/growth/promo-profit-breakdown";
import { KINDS, rupiah, when, type FlashSlot, type Forecast, type Kind, type Overview, type PromoDraft, type PromoProduct, type Promotion } from "@/features/growth/promotions-api";
import { ProductThumb } from "@/features/purchase/ui";
import { api } from "@/lib/api/client";
import { cn, formatNumber } from "@/lib/utils/format";

// datetime-local has no time zone: the fields are WIB, like the rest of PROViO.
const wib = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
const toField = (iso: string) => wib.format(new Date(iso)).replace(" ", "T");
const fromField = (v: string) => (v ? new Date(`${v}:00+07:00`).toISOString() : "");

const DAYS: Record<Kind, number> = { DISCOUNT: 14, VOUCHER: 30, BUNDLE: 30, ADD_ON: 30, TOP_PICKS: 0, FOLLOW_PRIZE: 30, FLASH_SALE: 1 };

function blank(kind: Kind): PromoDraft {
  const start = new Date(Math.ceil((Date.now() + 2 * 3_600_000) / 3_600_000) * 3_600_000);
  const voucher = kind === "VOUCHER" || kind === "FOLLOW_PRIZE";
  return {
    kind,
    name: "",
    starts_at: start.toISOString(),
    ends_at: new Date(start.getTime() + DAYS[kind] * 86_400_000).toISOString(),
    product_ids: [],
    add_on_ids: [],
    percent: voucher || kind === "TOP_PICKS" ? 0 : kind === "BUNDLE" ? 5 : 10,
    amount: voucher ? 2000 : 0,
    max_amount: 0,
    min_spend: voucher ? 50000 : 0,
    quantity: voucher ? 100 : kind === "FLASH_SALE" ? 10 : 0,
    code: "",
    min_items: 2,
    buyer_limit: kind === "BUNDLE" ? 10 : kind === "ADD_ON" ? 1 : 0,
    timeslot_id: 0,
    allow_loss: false,
  };
}

function kindsConflict(a: Kind, b: Kind): boolean {
  if (a === "BUNDLE") return b === "BUNDLE" || b === "ADD_ON";
  if (a === "ADD_ON") return b === "ADD_ON" || b === "BUNDLE";
  if (a === "DISCOUNT") return b === "DISCOUNT" || b === "FLASH_SALE";
  if (a === "FLASH_SALE") return b === "DISCOUNT" || b === "FLASH_SALE";
  return false;
}

const field = "mt-1 h-10 w-full rounded-xl border border-slate-300 bg-white px-3 text-[13px] font-medium text-slate-900 focus:border-[#007AFF] focus:outline-none";

/** Creates a promotion, or changes one that is in Shopee. */
export function PromoEditor({ shop, overview, draft, editing, onClose, onDone, onFailed }: {
  shop: Shop;
  overview: Overview;
  draft: (Partial<PromoDraft> & { kind: Kind }) | null;
  editing: Promotion | null;
  onClose: () => void;
  onDone: (p: Promotion) => void;
  onFailed: () => void;
}) {
  const kind = (editing?.kind ?? draft?.kind)!;
  const [d, setD] = useState<PromoDraft>(() =>
    editing
      ? { ...blank(kind), ...editing.plan, kind, name: editing.name, starts_at: editing.starts_at ?? "", ends_at: editing.ends_at ?? "", quantity: editing.quantity }
      : { ...blank(kind), ...draft },
  );
  const [error, setError] = useState("");
  const base = `/growth/promotions/${shop.channel_account_id}`;
  const info = KINDS[kind];
  const voucher = kind === "VOUCHER" || kind === "FOLLOW_PRIZE";
  const set = (patch: Partial<PromoDraft>) => {
    setError("");
    setD((prev) => ({ ...prev, allow_loss: false, ...patch }));
  };

  // The profit follows what is typed, a moment later.
  const [settled, setSettled] = useState(d);
  useEffect(() => {
    const t = setTimeout(() => setSettled(d), 450);
    return () => clearTimeout(t);
  }, [d]);
  const ready = voucher || settled.product_ids.length > 0;
  const preview = useQuery({
    queryKey: ["growth-promotion-preview", shop.channel_account_id, { ...settled, allow_loss: false, name: "", code: "" }],
    queryFn: () =>
      api<Forecast>(`${base}/preview`, { method: "POST", body: { ...settled, name: settled.name || "Promo", code: settled.code || "PROMO", timeslot_id: settled.timeslot_id || 1 } }),
    enabled: !editing && ready,
    placeholderData: keepPreviousData,
    retry: false,
  });
  const slots = useQuery({
    queryKey: ["growth-flash-slots", shop.channel_account_id],
    queryFn: () => api<{ slots: FlashSlot[] }>(`${base}/flash-slots`, { method: "POST", body: {} }),
    enabled: false,
    retry: false,
  });

  const submit = useMutation({
    mutationFn: () =>
      editing
        ? api<Promotion>(`${base}/${editing.id}`, { method: "PUT", body: { name: d.name, ends_at: kind === "TOP_PICKS" ? null : d.ends_at, quantity: d.quantity, product_ids: kind === "TOP_PICKS" ? d.product_ids : [] } })
        : api<Promotion>(base, { method: "POST", body: d }),
    onSuccess: onDone,
    onError: (err) => {
      setError(message(err));
      onFailed();
    },
  });

  const f = ready && !editing ? preview.data : undefined;
  const calcDefaultsQuery = useStoreCalcDefaults(true);

  const { conflicts, conflictByProductId } = useMemo(() => {
    const empty = {
      conflicts: [] as Array<{
        productId: string;
        productName: string;
        promoName: string;
        promoKind: Kind;
        endsAt: string | null;
      }>,
      conflictByProductId: new Map<string, string>(),
    };
    if (editing) return empty;
    const desiredIds = Array.from(new Set([...d.product_ids, ...d.add_on_ids]));
    if (desiredIds.length === 0) return empty;
    const dStart = d.starts_at ? new Date(d.starts_at).getTime() : 0;
    const dEnd = d.ends_at ? new Date(d.ends_at).getTime() : 0;
    const byProd = new Map(overview.products.map((p) => [p.id, p]));
    const items: typeof empty.conflicts = [];
    const byPid = new Map<string, string>();
    const seenPair = new Set<string>();

    for (const p of overview.promotions) {
      if ((p.status !== "RUNNING" && p.status !== "UPCOMING") || !kindsConflict(kind, p.kind)) {
        continue;
      }
      if (dStart > 0 && dEnd > 0 && p.starts_at && p.ends_at) {
        const pStart = new Date(p.starts_at).getTime();
        const pEnd = new Date(p.ends_at).getTime();
        if (!(dStart < pEnd && pStart < dEnd)) {
          continue;
        }
      }
      const promoProdSet = new Set([...p.plan.product_ids, ...p.plan.add_on_ids]);
      for (const pid of desiredIds) {
        if (!promoProdSet.has(pid)) continue;
        const pairKey = `${pid}:${p.id}`;
        if (seenPair.has(pairKey)) continue;
        seenPair.add(pairKey);
        const prodName = byProd.get(pid)?.name ?? "Produk";
        items.push({
          productId: pid,
          productName: prodName,
          promoName: p.name,
          promoKind: p.kind,
          endsAt: p.ends_at,
        });
        if (!byPid.has(pid)) {
          byPid.set(
            pid,
            `Bentrok dengan ${KINDS[p.kind].label}: "${p.name}"${p.ends_at ? ` (s/d ${when(p.ends_at)})` : ""}`,
          );
        }
      }
    }
    return { conflicts: items, conflictByProductId: byPid };
  }, [editing, overview.promotions, overview.products, kind, d.starts_at, d.ends_at, d.product_ids, d.add_on_ids]);

  const conflictIdSet = useMemo(() => new Set(conflicts.map((c) => c.productId)), [conflicts]);
  const risky = f && (f.losing > 0 || f.unknown > 0);
  const missing = editing
    ? !d.name.trim()
    : (kind !== "FLASH_SALE" && !d.name.trim()) || (!voucher && d.product_ids.length === 0) || (kind === "ADD_ON" && d.add_on_ids.length === 0) || (kind === "VOUCHER" && !d.code.trim()) || (kind === "FLASH_SALE" && !d.timeslot_id);
  const fill = (key: keyof PromoDraft) => (e: React.ChangeEvent<HTMLInputElement>) => set({ [key]: Math.max(0, Math.floor(Number(e.target.value)) || 0) });

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={editing ? `Ubah ${info.label}` : `Buat ${info.label}`}
      subtitle={`${shop.shop_name} · ${info.text}`}
      footer={
        <div className="w-full space-y-2.5">
          {error && (
            <p role="alert" className="text-[12.5px] font-medium text-rose-700">
              {error}
            </p>
          )}
          {conflicts.length > 0 && (
            <div role="alert" className="rounded-xl border border-rose-200 bg-rose-50 p-3 text-[12px] text-rose-900">
              <div className="flex items-start gap-2">
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
                <div className="min-w-0 flex-1">
                  <p className="font-bold">
                    {conflictIdSet.size} produk bentrok dengan promo aktif lain
                  </p>
                  <p className="mt-0.5 text-[11.5px] leading-snug text-rose-800">
                    Aturan Shopee: 1 produk tidak bisa mengikuti Bundle Deal &amp; Add-on Deal sekaligus (atau 2 promo sejenis) pada jadwal yang bertumpukan.
                  </p>
                  <ul className="mt-1.5 list-disc space-y-0.5 pl-4 text-[11.5px]">
                    {conflicts.slice(0, 4).map((c) => (
                      <li key={`${c.productId}-${c.promoName}`}>
                        <span className="font-semibold">{c.productName}</span> → sudah di {KINDS[c.promoKind].label} &quot;{c.promoName}&quot;
                        {c.endsAt ? ` (s/d ${when(c.endsAt)})` : ""}
                      </li>
                    ))}
                    {conflicts.length > 4 && <li>dan {conflicts.length - 4} konflik lainnya…</li>}
                  </ul>
                  <button
                    type="button"
                    onClick={() =>
                      set({
                        product_ids: d.product_ids.filter((id) => !conflictIdSet.has(id)),
                        add_on_ids: d.add_on_ids.filter((id) => !conflictIdSet.has(id)),
                      })
                    }
                    className="mt-2 inline-flex h-7.5 items-center rounded-lg bg-rose-600 px-2.5 text-[11.5px] font-semibold text-white hover:bg-rose-700"
                  >
                    Keluarkan {conflictIdSet.size} produk yang bentrok
                  </button>
                </div>
              </div>
            </div>
          )}
          {risky && (
            <label className="flex items-start gap-2 text-[12.5px] font-medium text-amber-900">
              <input type="checkbox" checked={d.allow_loss} onChange={(e) => set({ allow_loss: e.target.checked })} className="mt-0.5 h-4 w-4 accent-[#007AFF]" />
              {f.losing > 0 ? "Saya mengerti promo ini membuat rugi dan tetap ingin melanjutkan." : "Saya mengerti profit sebagian produk belum bisa dihitung karena HPP kosong."}
            </label>
          )}
          <button
            type="button"
            disabled={missing || submit.isPending || conflicts.length > 0 || Boolean(risky && !d.allow_loss) || (!editing && preview.isError)}
            onClick={() => submit.mutate()}
            className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-[#007AFF] text-[13.5px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-50"
          >
            {submit.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
            {submit.isPending ? "Mengirim ke Shopee…" : editing ? "Simpan ke Shopee" : `Buat di Shopee (${shop.shop_name})`}
          </button>
        </div>
      }
    >
      {editing && <Notice tone="info">Shopee hanya mengizinkan sebagian isi promo diubah. Untuk mengganti yang lain, akhiri promo ini lalu buat baru.</Notice>}

      {kind !== "FLASH_SALE" && (
        <label className="block text-[12.5px] font-semibold text-slate-700">
          Nama promo
          <input value={d.name} maxLength={kind === "FOLLOW_PRIZE" ? 20 : kind === "BUNDLE" || kind === "ADD_ON" ? 25 : 100} onChange={(e) => set({ name: e.target.value })} className={field} />
        </label>
      )}

      {kind !== "TOP_PICKS" && kind !== "FLASH_SALE" && (
        <div className="grid grid-cols-2 gap-3 text-[12.5px] font-semibold text-slate-700">
          <label>
            Mulai (WIB)
            <input type="datetime-local" disabled={Boolean(editing)} value={d.starts_at ? toField(d.starts_at) : ""} onChange={(e) => e.target.value && set({ starts_at: fromField(e.target.value) })} className={cn(field, "disabled:bg-slate-100 disabled:text-slate-500")} />
          </label>
          <label>
            Selesai (WIB)
            <input type="datetime-local" value={d.ends_at ? toField(d.ends_at) : ""} onChange={(e) => e.target.value && set({ ends_at: fromField(e.target.value) })} className={field} />
          </label>
        </div>
      )}

      {kind === "FLASH_SALE" && (
        <div className="text-[12.5px]">
          <p className="font-semibold text-slate-700">Sesi flash sale</p>
          {slots.data ? (
            slots.data.slots.length === 0 ? (
              <p className="mt-1 text-slate-600">Shopee tidak menawarkan sesi untuk toko ini dalam 2 minggu ke depan.</p>
            ) : (
              <select aria-label="Sesi flash sale" value={d.timeslot_id} onChange={(e) => set({ timeslot_id: Number(e.target.value) })} className={field}>
                <option value={0}>Pilih sesi</option>
                {slots.data.slots.map((s) => (
                  <option key={s.id} value={s.id}>
                    {when(s.starts_at)} – {when(s.ends_at)}
                  </option>
                ))}
              </select>
            )
          ) : (
            <button type="button" onClick={() => void slots.refetch()} disabled={slots.isFetching} className="mt-1.5 inline-flex h-10 items-center gap-2 rounded-xl border border-slate-300 bg-white px-3.5 font-semibold hover:bg-slate-50">
              {slots.isFetching && <Loader2 className="h-4 w-4 animate-spin" />} Ambil sesi dari Shopee
            </button>
          )}
          {slots.isError && <p className="mt-1.5 font-medium text-rose-700">{message(slots.error)}</p>}
        </div>
      )}

      {!editing && (
        <div className="grid grid-cols-2 gap-3 text-[12.5px] font-semibold text-slate-700">
          {!voucher && kind !== "TOP_PICKS" && (
            <label>
              Diskon (%)
              <input type="number" min={1} max={90} value={d.percent} onChange={fill("percent")} className={field} />
            </label>
          )}
          {kind === "BUNDLE" && (
            <label>
              Minimal barang
              <input type="number" min={2} value={d.min_items} onChange={fill("min_items")} className={field} />
            </label>
          )}
          {kind === "FLASH_SALE" && (
            <label>
              Stok promo per variasi
              <input type="number" min={1} value={d.quantity} onChange={fill("quantity")} className={field} />
            </label>
          )}
          {(kind === "DISCOUNT" || kind === "FLASH_SALE") && (
            <label>
              Batas per pembeli
              <input type="number" min={0} value={d.buyer_limit} onChange={fill("buyer_limit")} className={field} title="0 = tanpa batas" />
            </label>
          )}
          {kind === "ADD_ON" && (
            <label>
              Maks. tambahan per pesanan
              <input type="number" min={1} value={d.buyer_limit} onChange={fill("buyer_limit")} className={field} />
            </label>
          )}
          {voucher && (
            <>
              <label>
                Jenis potongan
                <select
                  value={d.percent > 0 ? "PERCENT" : "AMOUNT"}
                  onChange={(e) => set(e.target.value === "PERCENT" ? { percent: 5, amount: 0, max_amount: d.amount || 5000 } : { percent: 0, amount: d.max_amount || 2000, max_amount: 0 })}
                  className={field}
                >
                  <option value="AMOUNT">Rupiah</option>
                  <option value="PERCENT">Persen</option>
                </select>
              </label>
              {d.percent > 0 ? (
                <>
                  <label>
                    Potongan (%)
                    <input type="number" min={1} max={80} value={d.percent} onChange={(e) => set({ percent: Math.max(1, Math.floor(Number(e.target.value)) || 1) })} className={field} />
                  </label>
                  <label>
                    Potongan maksimum (Rp)
                    <input type="number" min={0} step={500} value={d.max_amount} onChange={fill("max_amount")} className={field} />
                  </label>
                </>
              ) : (
                <label>
                  Potongan (Rp)
                  <input type="number" min={0} step={500} value={d.amount} onChange={fill("amount")} className={field} />
                </label>
              )}
              <label>
                Minimum belanja (Rp)
                <input type="number" min={0} step={1000} value={d.min_spend} onChange={fill("min_spend")} className={field} />
              </label>
            </>
          )}
          {kind === "VOUCHER" && (
            <label>
              Kode (maks. 5 karakter)
              <input value={d.code} maxLength={5} onChange={(e) => set({ code: e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, "") })} className={cn(field, "font-mono")} />
            </label>
          )}
        </div>
      )}
      {voucher && (
        <label className="block text-[12.5px] font-semibold text-slate-700">
          Jumlah voucher
          <input type="number" min={Math.max(1, editing?.used ?? 1)} value={d.quantity} onChange={fill("quantity")} className={field} />
        </label>
      )}

      {voucher && f && (
        <dl className="grid grid-cols-2 gap-3 rounded-xl bg-slate-100 px-3.5 py-3 text-[12.5px]">
          <div>
            <dt className="text-slate-600">Profit pesanan {rupiah(d.min_spend)}</dt>
            <dd className={cn("text-[16px] font-bold", (f.order_profit ?? 0) < 0 ? "text-rose-700" : "text-slate-900")}>{f.order_profit === null ? "Belum bisa dihitung" : rupiah(f.order_profit)}</dd>
          </div>
          <div>
            <dt className="text-slate-600">Biaya jika semua terpakai</dt>
            <dd className="text-[16px] font-bold text-slate-900">{rupiah(f.max_cost)}</dd>
          </div>
        </dl>
      )}

      {(kind !== "FOLLOW_PRIZE" && !editing) || kind === "TOP_PICKS" ? (
        <ProductList
          title={kind === "ADD_ON" ? "Produk utama" : kind === "VOUCHER" ? "Berlaku untuk" : "Produk"}
          empty={kind === "VOUCHER" ? "Seluruh toko. Tambahkan produk untuk membatasinya." : "Belum ada produk."}
          products={overview.products}
          exclude={d.add_on_ids}
          value={d.product_ids}
          forecast={kind === "ADD_ON" ? undefined : f}
          conflictByProductId={conflictByProductId}
          lossText={kind === "BUNDLE" ? "Lebih kecil dari 1 barang" : undefined}
          onChange={(product_ids) => set({ product_ids })}
        />
      ) : null}
      {kind === "ADD_ON" && !editing && (
        <ProductList title="Produk tambahan" empty="Belum ada produk." products={overview.products} exclude={d.product_ids} value={d.add_on_ids} forecast={f} conflictByProductId={conflictByProductId} onChange={(add_on_ids) => set({ add_on_ids })} />
      )}
      {kind !== "TOP_PICKS" && (
        <PromoDraftNetProfitCard
          draft={d}
          products={overview.products}
          economics={overview.economics}
          defaults={calcDefaultsQuery.data}
        />
      )}
      {preview.isError && !editing && ready && <p className="text-[12.5px] font-medium text-rose-700">{message(preview.error)}</p>}
      {f && f.lines.length > 0 && kind !== "TOP_PICKS" && (
        <p className="text-[12px] leading-relaxed text-slate-600">
          {kind === "BUNDLE"
            ? "Profit satu pesanan: satu barang tanpa promo → satu paket."
            : kind === "ADD_ON"
              ? "Tambahan profit per barang dalam pesanan yang sama: harga normal → harga hemat."
              : "Profit per unit: harga sekarang → harga promo. Persen di bawahnya adalah kenaikan penjualan supaya profitnya sama."}
        </p>
      )}
    </DetailDrawer>
  );
}

function ProductList({ title, empty, products, exclude, value, forecast, conflictByProductId, lossText = "Sebagian variasi rugi", onChange }: {
  title: string;
  empty: string;
  products: PromoProduct[];
  exclude: string[];
  value: string[];
  forecast?: Forecast;
  conflictByProductId?: Map<string, string>;
  lossText?: string;
  onChange: (ids: string[]) => void;
}) {
  const [adding, setAdding] = useState(false);
  const [query, setQuery] = useState("");
  const [sortMode, setSortMode] = useState<"BEST_SELLER" | "DEAD_STOCK">("BEST_SELLER");
  const byId = new Map(products.map((p) => [p.id, p]));
  const lines = new Map(forecast?.lines.map((l) => [l.product_id, l]));
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const stockValueOf = (p: PromoProduct) => p.stock * (p.cost && p.cost > 0 ? p.cost : p.price);
  const isDeadOrOverstock = (p: PromoProduct) =>
    p.stock > 0 && (p.units_30d === 0 || p.stock > Math.max(p.units_90d ?? 0, p.units_30d * 3));
  const found = adding
    ? products
        .filter((p) => !value.includes(p.id) && !exclude.includes(p.id) && (sortMode === "BEST_SELLER" || p.stock > 0) && words.every((w) => `${p.name} ${p.sku}`.toLowerCase().includes(w)))
        .sort((a, b) =>
          sortMode === "DEAD_STOCK"
            ? Number(isDeadOrOverstock(b)) - Number(isDeadOrOverstock(a)) ||
              stockValueOf(b) - stockValueOf(a) ||
              a.units_30d - b.units_30d
            : b.units_30d - a.units_30d || b.stock - a.stock,
        )
        .slice(0, 8)
    : [];
  return (
    <section>
      <div className="flex items-center justify-between">
        <h3 className="text-[13px] font-bold text-slate-900">
          {title}
          {value.length > 0 && ` (${value.length})`}
        </h3>
        <button type="button" onClick={() => setAdding(!adding)} aria-expanded={adding} className="inline-flex items-center gap-1 text-[12.5px] font-semibold text-[#007AFF] hover:underline">
          {adding ? "Selesai menambah" : (
            <>
              <Plus className="h-3.5 w-3.5" /> Tambah produk
            </>
          )}
        </button>
      </div>
      {adding && (
        <div className="mt-2 rounded-xl border border-slate-200 bg-slate-50 p-2">
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-500" />
            <input type="search" autoFocus value={query} onChange={(e) => setQuery(e.target.value)} aria-label={`Cari ${title.toLowerCase()}`} placeholder="Cari nama produk atau SKU" className={cn(field, "mt-0 pl-9")} />
          </div>
          <div className="mt-1.5 flex items-center gap-1 text-[11.5px] font-semibold">
            <button
              type="button"
              onClick={() => setSortMode("BEST_SELLER")}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                sortMode === "BEST_SELLER" ? "bg-[#007AFF] text-white" : "bg-white text-slate-600 hover:bg-slate-100",
              )}
            >
              Terlaris
            </button>
            <button
              type="button"
              onClick={() => setSortMode("DEAD_STOCK")}
              className={cn(
                "rounded-lg px-2.5 py-1 transition",
                sortMode === "DEAD_STOCK" ? "bg-amber-500 text-white" : "bg-white text-slate-600 hover:bg-slate-100",
              )}
            >
              Dead Stock (Nilai Stok Tertinggi)
            </button>
          </div>
          <ul className="mt-1.5">
            {found.map((p) => (
              <li key={p.id}>
                <button type="button" onClick={() => onChange([...value, p.id])} className="flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left text-[12.5px] hover:bg-white">
                  <ProductThumb src={p.image_url} alt="" size={32} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium">{p.name}</span>
                    <span className="block text-[11.5px] text-slate-600">
                      {rupiah(p.price)} · {formatNumber(p.units_30d)} terjual · stok {formatNumber(p.stock)}
                      {sortMode === "DEAD_STOCK" && ` · nilai stok ${rupiah(stockValueOf(p))}`}
                      {p.cost === null && " · tanpa HPP"}
                    </span>
                  </span>
                  <Plus className="h-4 w-4 shrink-0 text-[#007AFF]" />
                </button>
              </li>
            ))}
            {found.length === 0 && <li className="py-3 text-center text-[12.5px] text-slate-600">Tidak ada produk yang cocok.</li>}
          </ul>
        </div>
      )}
      {value.length === 0 ? (
        <p className="mt-2 rounded-xl border border-dashed border-slate-300 px-4 py-5 text-center text-[12.5px] text-slate-600">{empty}</p>
      ) : (
        <ul className="mt-2 divide-y divide-slate-100 rounded-xl border border-slate-200 bg-white">
          {value.map((id) => {
            const p = byId.get(id);
            const l = lines.get(id);
            const conflictNote = conflictByProductId?.get(id);
            const name = p?.name ?? "Produk tidak aktif lagi";
            return (
              <li key={id} className={cn("flex items-center gap-2.5 px-3 py-2.5 text-[12.5px]", conflictNote && "bg-rose-50/70")}>
                <ProductThumb src={p?.image_url} alt="" size={36} />
                <div className="min-w-0 flex-1">
                  <p className="line-clamp-2 leading-snug font-medium" title={name}>
                    {name}
                  </p>
                  <p className="text-[11.5px] text-slate-600">
                    {l && l.promo_price < l.price ? (
                      <>
                        <s>{rupiah(l.price)}</s> {rupiah(l.promo_price)}
                      </>
                    ) : (
                      p && rupiah(p.price)
                    )}
                    {p?.on_sale && " · sudah ada harga coret"}
                  </p>
                  {conflictNote && (
                    <p className="mt-0.5 text-[11px] font-semibold text-rose-700">{conflictNote}</p>
                  )}
                </div>
                {l && (
                  <div className="shrink-0 text-right">
                    {l.before === null || l.after === null ? (
                      <p className="text-[12px] font-semibold text-amber-800">Tanpa HPP</p>
                    ) : (
                      <>
                        <p className="text-[12px] text-slate-600 tabular-nums">
                          {rupiah(l.before)} → <strong className={l.loss ? "text-rose-700" : "text-slate-900"}>{rupiah(l.after)}</strong>
                        </p>
                        {l.loss ? <p className="text-[11.5px] font-semibold text-rose-700">{l.after < 0 ? "Rugi" : lossText}</p> : l.break_even_pct !== null && <p className="text-[11.5px] text-slate-600">perlu +{Math.ceil(l.break_even_pct)}%</p>}
                      </>
                    )}
                  </div>
                )}
                <button type="button" aria-label={`Keluarkan ${name}`} onClick={() => onChange(value.filter((x) => x !== id))} className="rounded-md p-1 text-slate-500 hover:bg-slate-100">
                  <X className="h-3.5 w-3.5" />
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
