"use client";

import { Loader2, Trash2, TriangleAlert, X } from "lucide-react";
import { useEffect, useState } from "react";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

/**
 * Type-to-confirm dialog for permanently deleting a store and all of its data. Lists what is removed;
 * the delete button only enables once the exact store code is typed.
 */
export function StoreDeleteDialog({
  store,
  busy,
  error,
  onCancel,
  onConfirm,
}: {
  store: { storeCode: string; storeName: string; marketplaces: number } | null;
  busy: boolean;
  error?: string;
  onCancel: () => void;
  onConfirm: (confirmCode: string, password: string) => void;
}) {
  const { t } = useLocale();
  const [typed, setTyped] = useState("");
  const [password, setPassword] = useState("");
  useEffect(() => {
    setTyped("");
    setPassword("");
  }, [store?.storeCode]);
  useEffect(() => {
    if (!store) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) onCancel();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [store, busy, onCancel]);
  if (!store) return null;
  const matches = typed.trim().toUpperCase() === store.storeCode.toUpperCase();

  const removed = [
    t("Data toko, logo & pengaturan", "Store details, logo & settings"),
    t("{n} akun marketplace beserta tokennya", "{n} marketplace accounts and their tokens", { n: store.marketplaces }),
    t("Semua pesanan, pembayaran & pengiriman", "All orders, payments & shipments"),
    t("Pelanggan & transaksi offline", "Customers & offline transactions"),
    t("Laporan keuangan & data Insight toko", "The store's finance reports & Insight data"),
    t("Kasir, akses anggota & biaya toko", "Cashier registers, member access & store costs"),
    t("Purchase order & penerimaan barang", "Purchase orders & goods receipts"),
    t("Prediksi permintaan & data iklan", "Demand forecasts & ads data"),
    t("Riwayat pergerakan stok toko", "The store's stock movement history"),
    t("Log audit iklan toko", "The store's ads audit log"),
  ];

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center p-3 sm:p-6" role="alertdialog" aria-modal="true" aria-labelledby="store-delete-title">
      <div className="fixed inset-0 bg-black/40 backdrop-blur-[2px]" onClick={() => !busy && onCancel()} />
      <div className="relative z-10 w-full max-w-md overflow-hidden rounded-2xl border border-black/[0.08] bg-white shadow-2xl">
        <div className="flex items-start gap-3 border-b border-[#FEE2E2] bg-[#FEF2F2] px-5 py-4">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#DC2626] text-white">
            <TriangleAlert className="h-5 w-5" />
          </span>
          <div className="min-w-0">
            <h2 id="store-delete-title" className="text-[15px] font-bold text-[#7F1D1D]">
              {t("Hapus toko {name}?", "Delete store {name}?", { name: store.storeName })}
            </h2>
            <p className="mt-0.5 text-[12px] text-[#991B1B]">
              {t(
                "Semua data penjualan toko ini ikut terhapus permanen dan tidak bisa dikembalikan.",
                "All of this store's sales data is deleted permanently and cannot be recovered.",
              )}
            </p>
          </div>
        </div>

        <div className="space-y-3.5 px-5 py-4 text-[12.5px]">
          <div>
            <p className="mb-1.5 text-[11.5px] font-semibold text-[#B91C1C]">
              {t("Yang akan dihapus permanen", "What will be permanently deleted")}
            </p>
            <ul className="grid gap-x-3 gap-y-1 sm:grid-cols-2">
              {removed.map((r) => (
                <li key={r} className="flex gap-1.5 text-[#334155]">
                  <X className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#DC2626]" />
                  <span>{r}</span>
                </li>
              ))}
            </ul>
            <p className="mt-2 text-[11px] text-[#94A3B8]">
              {t(
                "Stok gudang bersama tidak berubah. Catatan siapa yang menghapus toko tetap tersimpan di log audit akun.",
                "Shared warehouse stock does not change. A record of who deleted the store stays in the account audit log.",
              )}
            </p>
          </div>

          <div>
            <label htmlFor="store-delete-confirm" className="mb-1 block text-[12px] font-semibold text-[#334155]">
              {t("Ketik kode toko untuk konfirmasi:", "Type the store code to confirm:")}{" "}
              <span className="rounded bg-[#F1F5F9] px-1.5 py-0.5 font-mono font-bold text-[#0F172A]">{store.storeCode}</span>
            </label>
            <input
              id="store-delete-confirm"
              autoFocus
              autoComplete="off"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              placeholder={store.storeCode}
              disabled={busy}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 font-mono text-[13px] uppercase focus:border-[#DC2626] focus:ring-4 focus:ring-[#DC2626]/15 focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="store-delete-password" className="mb-1 block text-[12px] font-semibold text-[#334155]">
              {t("Password Owner", "Owner password")}
            </label>
            <input
              id="store-delete-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={t("Masukkan password akun Anda", "Enter your account password")}
              disabled={busy}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px] focus:border-[#DC2626] focus:ring-4 focus:ring-[#DC2626]/15 focus:outline-none"
            />
            <p className="mt-1 text-[11px] text-[#94A3B8]">
              {t("Hanya Owner akun yang dapat menghapus toko.", "Only the account owner can delete a store.")}
            </p>
          </div>

          {error && (
            <p className="rounded-lg border border-[#FECACA] bg-[#FEF2F2] px-3 py-2 text-[12px] font-medium text-[#B91C1C]">{error}</p>
          )}
        </div>

        <div className="grid grid-cols-2 gap-2 border-t border-[#F1F5F9] px-5 py-3">
          <button
            type="button"
            onClick={onCancel}
            disabled={busy}
            className="h-10 rounded-xl border border-[#DCE3EE] bg-white text-[13px] font-semibold text-[#475569] hover:bg-[#F8FAFC] disabled:opacity-60"
          >
            {t("Batal", "Cancel")}
          </button>
          <button
            type="button"
            disabled={!matches || !password || busy}
            onClick={() => onConfirm(typed.trim(), password)}
            className={cn(
              "inline-flex h-10 items-center justify-center gap-1.5 rounded-xl text-[13px] font-semibold text-white transition disabled:cursor-not-allowed",
              matches && password ? "bg-[#DC2626] hover:bg-[#B91C1C]" : "bg-[#FCA5A5]",
            )}
          >
            {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
            {t("Hapus permanen", "Delete permanently")}
          </button>
        </div>
      </div>
    </div>
  );
}
