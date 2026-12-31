"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, ChevronDown, Clock, Lock, PlugZap, Save } from "lucide-react";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { EnterprisePageHeader } from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";

import type {
  ChannelConnectionSummary,
  SyncDashboardSummary,
  SyncFieldMappingRecord,
  SyncSettingRecord,
} from "@/features/synchub/types";
import { api, errorMessage } from "@/lib/api/client";
import { useCan } from "@/lib/auth/session";
import { useLocale } from "@/lib/i18n";
import { cn } from "@/lib/utils/format";

const CHANNELS = ["GLOBAL", "SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"] as const;
// Tabs the seller edits. GLOBAL is kept only for store-wide settings (Jadwal Tarik Pesanan).
const STORE_TABS = ["SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"] as const;
type StoreScope = (typeof STORE_TABS)[number];
const COMING_SOON_CHANNELS = new Set<StoreScope>(["TIKTOK_SHOP", "TOKOPEDIA"]);
const isComingSoonChannel = (ch: StoreScope) => COMING_SOON_CHANNELS.has(ch);
const STORE_LABEL: Record<StoreScope, string> = {
  SHOPEE: "Shopee",
  LOOPA: "Loopa",
  TIKTOK_SHOP: "TikTok Shop",
  TOKOPEDIA: "Tokopedia",
  SHOPIFY: "Shopify",
};

const INTERVAL_OPTIONS = [
  { label: "10 menit", minutes: 10, cron: "*/10 * * * *" },
  { label: "15 menit", minutes: 15, cron: "*/15 * * * *" },
  { label: "30 menit", minutes: 30, cron: "*/30 * * * *" },
  { label: "1 jam", minutes: 60, cron: "0 * * * *" },
  { label: "6 jam", minutes: 360, cron: "0 */6 * * *" },
  { label: "Harian", minutes: 1440, cron: "0 2 * * *" },
] as const;

// Daily schedule is stored as a cron "M H * * *" interpreted in WIB (Asia/Jakarta).
function dailyTimeFromCron(cron: string | undefined): string {
  const parts = (cron ?? "").trim().split(/\s+/);
  const m = Number(parts[0]);
  const h = Number(parts[1]);
  if (parts.length >= 2 && Number.isInteger(m) && Number.isInteger(h) && m >= 0 && m <= 59 && h >= 0 && h <= 23) {
    return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
  }
  return "02:00";
}

function dailyCron(time: string): string {
  const [h, m] = time.split(":").map((x) => Number(x) || 0);
  return `${m} ${h} * * *`;
}

function defaultSettingFor(channel: string): SyncSettingRecord {
  return {
    id: "",
    channel_code: channel,
    sync_mode: channel === "LOOPA" ? "AUTO" : "MANUAL",
    auto_sync_enabled: channel === "LOOPA",
    scheduled_cron: channel === "LOOPA" ? "*/10 * * * *" : "*/30 * * * *",
    sync_interval_minutes: channel === "LOOPA" ? 10 : 30,
    default_source_of_truth: "PROVIO",
    inventory_sync_rule: "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
    conflict_resolution_rule: "MANUAL_REVIEW",
    sync_selling_price: channel === "LOOPA",
    max_retries: 5,
    backoff_base_seconds: 5,
    rate_limit_per_minute: channel === "SHOPEE" ? 90 : 120,
    order_pull_interval_seconds: 45,
    updated_at: new Date().toISOString(),
  };
}

const ORDER_PULL_OPTIONS = [
  { label: "Dijeda", seconds: 0 },
  { label: "15 detik", seconds: 15 },
  { label: "30 detik", seconds: 30 },
  { label: "45 detik", seconds: 45 },
  { label: "1 menit", seconds: 60 },
  { label: "5 menit", seconds: 300 },
  { label: "15 menit", seconds: 900 },
  { label: "30 menit", seconds: 1800 },
  { label: "1 jam", seconds: 3600 },
] as const;

function formatPullInterval(sec: number): string {
  if (sec <= 0) return "dijeda";
  if (sec < 60) return `setiap ${sec} detik`;
  if (sec < 3600) return `setiap ${Math.round(sec / 60)} menit`;
  return `setiap ${Math.round(sec / 3600)} jam`;
}

function describeStockPush(s: SyncSettingRecord, orderPullSeconds: number): string {
  if (s.sync_mode === "AUTO") {
    if (orderPullSeconds <= 0) {
      return "Dikirim langsung saat ada Stock In/Out di gudang. Karena Tarik Pesanan sedang dijeda, pesanan baru belum memotong & belum mengirim stok otomatis.";
    }
    return `Dikirim langsung begitu stok PROViO berubah: hitungan detik setelah Stock In/Out gudang, dan segera setelah pesanan baru ditarik (${formatPullInterval(orderPullSeconds)}).`;
  }
  if (s.sync_mode === "SCHEDULED") {
    const when =
      s.sync_interval_minutes >= 1440
        ? `setiap hari jam ${dailyTimeFromCron(s.scheduled_cron)} WIB`
        : `setiap ${INTERVAL_OPTIONS.find((o) => o.minutes === s.sync_interval_minutes)?.label ?? `${s.sync_interval_minutes} menit`}`;
    return `Semua SKU dikirim ${when} (jika server sempat mati, jadwal terlewat otomatis dikejar saat hidup lagi). Stock In/Out & transfer gudang tetap dikirim langsung.`;
  }
  return "Hanya saat Anda menjalankan sinkronisasi dari menu Sync Inventory atau Approve Fix di Reconciliation.";
}

const DEFAULT_FIELD_MAPPINGS: SyncFieldMappingRecord[] = [
  { id: "fm-sp-name", channel_code: "SHOPEE", PROVIO_field: "name", channel_field: "item_name", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-sp-desc", channel_code: "SHOPEE", PROVIO_field: "description", channel_field: "description", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-sp-sku", channel_code: "SHOPEE", PROVIO_field: "sku", channel_field: "item_sku / model_sku", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-sp-price", channel_code: "SHOPEE", PROVIO_field: "selling_price", channel_field: "price_info.original_price", sync_direction: "OUTBOUND", authority_rule: "MANUAL_REVIEW", enabled: false },
  { id: "fm-lp-name", channel_code: "LOOPA", PROVIO_field: "name", channel_field: "product.name", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-lp-desc", channel_code: "LOOPA", PROVIO_field: "description", channel_field: "product.description", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-lp-sku", channel_code: "LOOPA", PROVIO_field: "sku", channel_field: "skus[].sku_code", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-lp-price", channel_code: "LOOPA", PROVIO_field: "selling_price", channel_field: "skus[].price", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tt-name", channel_code: "TIKTOK_SHOP", PROVIO_field: "name", channel_field: "title", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tt-desc", channel_code: "TIKTOK_SHOP", PROVIO_field: "description", channel_field: "description", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tt-sku", channel_code: "TIKTOK_SHOP", PROVIO_field: "sku", channel_field: "skus[].seller_sku", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tt-price", channel_code: "TIKTOK_SHOP", PROVIO_field: "selling_price", channel_field: "skus[].price.amount", sync_direction: "OUTBOUND", authority_rule: "MANUAL_REVIEW", enabled: false },
  { id: "fm-tp-name", channel_code: "TOKOPEDIA", PROVIO_field: "name", channel_field: "basic.name", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tp-desc", channel_code: "TOKOPEDIA", PROVIO_field: "description", channel_field: "basic.shortDesc", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tp-sku", channel_code: "TOKOPEDIA", PROVIO_field: "sku", channel_field: "other.sku", sync_direction: "BIDIRECTIONAL", authority_rule: "PROVIO_MASTER", enabled: true },
  { id: "fm-tp-price", channel_code: "TOKOPEDIA", PROVIO_field: "selling_price", channel_field: "price.value", sync_direction: "OUTBOUND", authority_rule: "MANUAL_REVIEW", enabled: false },
];

const FIELD_LABELS: Array<{ key: string; label: string; desc: string }> = [
  { key: "name", label: "Nama Produk", desc: "Judul produk di toko diganti dengan nama di PROViO" },
  { key: "description", label: "Deskripsi Produk", desc: "Deskripsi di toko diganti dengan deskripsi di PROViO" },
  { key: "selling_price", label: "Harga Jual", desc: "Harga di toko diganti dengan harga jual di PROViO" },
];

function SwitchToggle({
  checked,
  disabled = false,
  onChange,
}: {
  checked: boolean;
  disabled?: boolean;
  onChange: (next: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      disabled={disabled}
      aria-checked={checked}
      onClick={() => {
        if (!disabled) onChange(!checked);
      }}
      className={cn(
        "relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors",
        disabled ? "cursor-not-allowed opacity-45" : "cursor-pointer",
        checked ? "bg-[#007AFF]" : "bg-[#CBD5E1]",
      )}
    >
      <span
        className={cn(
          "inline-block h-4 w-4 rounded-full bg-white shadow-xs transition-transform",
          checked ? "translate-x-6" : "translate-x-1",
        )}
      />
    </button>
  );
}

export function SyncSettingsView() {
  const { tr } = useLocale();
  const queryClient = useQueryClient();
  const canRead = useCan("sync:read");
  const canRun = useCan("sync:run");

  const [activeChannel, setActiveChannel] = useState<StoreScope>("SHOPEE");
  const [settingsMap, setSettingsMap] = useState<Record<string, SyncSettingRecord>>({
    GLOBAL: defaultSettingFor("GLOBAL"),
    SHOPEE: defaultSettingFor("SHOPEE"),
    LOOPA: defaultSettingFor("LOOPA"),
    TIKTOK_SHOP: defaultSettingFor("TIKTOK_SHOP"),
    TOKOPEDIA: defaultSettingFor("TOKOPEDIA"),
    SHOPIFY: defaultSettingFor("SHOPIFY"),
  });
  const [fieldMappings, setFieldMappings] = useState<SyncFieldMappingRecord[]>(DEFAULT_FIELD_MAPPINGS);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [saving, setSaving] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [toast, setToast] = useState<{ tone: "ok" | "err"; msg: string } | null>(null);

  const dashboardQuery = useQuery({
    queryKey: ["sync-hub", "dashboard"],
    queryFn: () => api<SyncDashboardSummary>("/sync-hub/dashboard"),
    enabled: canRead,
  });

  const statusByChannel = useMemo(() => {
    const map: Partial<Record<StoreScope, ChannelConnectionSummary>> = {};
    for (const cs of dashboardQuery.data?.channel_statuses ?? []) {
      const code = cs.channel_code.toUpperCase() as StoreScope;
      if ((STORE_TABS as readonly string[]).includes(code)) {
        map[code] = cs;
      }
    }
    return map;
  }, [dashboardQuery.data]);

  const connectedChannels = useMemo<StoreScope[]>(
    () => STORE_TABS.filter((ch) => !isComingSoonChannel(ch) && statusByChannel[ch]?.connected === true),
    [statusByChannel],
  );
  const hasAnyIntegration = connectedChannels.length > 0;
  const isChannelConnected = (ch: StoreScope) => connectedChannels.includes(ch);

  const settingsQuery = useQuery({
    queryKey: ["sync-hub", "settings"],
    queryFn: () =>
      api<{ settings: SyncSettingRecord[]; field_mappings: SyncFieldMappingRecord[] }>("/sync-hub/settings"),
    enabled: canRead && hasAnyIntegration,
  });

  useEffect(() => {
    if (connectedChannels.length > 0 && !connectedChannels.includes(activeChannel)) {
      setActiveChannel(connectedChannels[0]);
    }
  }, [connectedChannels, activeChannel]);

  useEffect(() => {
    if (!settingsQuery.data) return;
    if (settingsQuery.data.settings?.length) {
      setSettingsMap((prev) => {
        const next = { ...prev };
        for (const s of settingsQuery.data.settings) next[s.channel_code] = s;
        return next;
      });
    }
    if (settingsQuery.data.field_mappings?.length) {
      setFieldMappings(settingsQuery.data.field_mappings);
    }
    setDirty(false);
  }, [settingsQuery.data]);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  const current = settingsMap[activeChannel] ?? defaultSettingFor(activeChannel);
  const globalSetting = settingsMap.GLOBAL ?? defaultSettingFor("GLOBAL");
  const orderPullSeconds = globalSetting.order_pull_interval_seconds ?? 45;

  function setOrderPull(seconds: number) {
    setDirty(true);
    setSettingsMap((prev) => ({
      ...prev,
      GLOBAL: { ...(prev.GLOBAL ?? defaultSettingFor("GLOBAL")), order_pull_interval_seconds: seconds },
    }));
  }

  function updateCurrent(patch: Partial<SyncSettingRecord>) {
    setDirty(true);
    setSettingsMap((prev) => ({
      ...prev,
      [activeChannel]: { ...(prev[activeChannel] ?? defaultSettingFor(activeChannel)), ...patch },
    }));
  }

  function isFieldEnabledFor(channel: string, fieldKey: string): boolean {
    const row = fieldMappings.find((m) => m.channel_code === channel && m.PROVIO_field === fieldKey);
    return row ? row.enabled : fieldKey !== "selling_price";
  }

  function isFieldEnabled(fieldKey: string): boolean {
    return isFieldEnabledFor(activeChannel, fieldKey);
  }

  function toggleFieldFor(channel: StoreScope, fieldKey: string, enabled: boolean) {
    setDirty(true);
    setFieldMappings((prev) => {
      const exists = prev.some((r) => r.channel_code === channel && r.PROVIO_field === fieldKey);
      if (exists) {
        return prev.map((row) =>
          row.channel_code === channel && row.PROVIO_field === fieldKey ? { ...row, enabled } : row,
        );
      }
      return [
        ...prev,
        {
          id: `fm-${channel}-${fieldKey}`,
          channel_code: channel,
          PROVIO_field: fieldKey,
          channel_field: fieldKey,
          sync_direction: "OUTBOUND",
          authority_rule: "PROVIO_MASTER",
          enabled,
        },
      ];
    });
    if (fieldKey === "selling_price") {
      setSettingsMap((prev) => ({
        ...prev,
        [channel]: { ...(prev[channel] ?? defaultSettingFor(channel)), sync_selling_price: enabled },
      }));
    }
  }

  async function handleSave() {
    setSaving(true);
    try {
      await api("/sync-hub/settings", {
        method: "PUT",
        body: {
          settings: CHANNELS.map((ch) => settingsMap[ch] ?? defaultSettingFor(ch)),
          field_mappings: fieldMappings,
        },
      });
      await queryClient.invalidateQueries({ queryKey: ["sync-hub", "settings"] });
      setDirty(false);
      setToast({ tone: "ok", msg: "Pengaturan berhasil disimpan." });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="mx-auto max-w-4xl space-y-5">
      <EnterprisePageHeader
        title={tr("sync.setTitle")}
        description={tr("sync.setDesc")}
        actions={
          canRun && hasAnyIntegration ? (
            <div className="flex items-center gap-2.5">
              {dirty && (
                <span className="rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-1 text-[11.5px] font-bold text-[#B45309]">
                  Belum disimpan
                </span>
              )}
              <button
                type="button"
                disabled={saving}
                onClick={() => void handleSave()}
                className="inline-flex h-9 items-center gap-2 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                <Save className="h-4 w-4" />
                <span>{saving ? "Menyimpan..." : "Simpan"}</span>
              </button>
            </div>
          ) : undefined
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-center justify-between rounded-xl border px-4 py-2.5 text-[13px] font-medium",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span className="flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4" />
            {toast.msg}
          </span>
          <button type="button" onClick={() => setToast(null)} className="text-xs underline">
            Tutup
          </button>
        </div>
      )}

      {dashboardQuery.isLoading ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-8 text-center text-[13px] text-[#64748B]">
          Memeriksa status integrasi marketplace...
        </div>
      ) : !hasAnyIntegration ? (
        <div className="rounded-2xl border border-[#E6ECF5] bg-white p-8 text-center shadow-xs">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-[#EFF6FF] text-[#007AFF]">
            <PlugZap className="h-6 w-6" />
          </div>
          <p className="mt-3 text-[15.5px] font-bold text-[#0F172A]">
            Pengaturan Sinkronisasi Belum Dapat Dilakukan
          </p>
          <p className="mx-auto mt-1.5 max-w-lg text-[13px] text-[#64748B]">
            Akun Anda belum terintegrasi dengan toko marketplace mana pun. Hubungkan minimal satu akun toko di menu{" "}
            <b>Integrations</b> terlebih dahulu agar jadwal tarik pesanan, pengiriman stok, dan sinkronisasi produk dapat
            diatur.
          </p>
          <div className="mx-auto mt-5 grid max-w-xl grid-cols-2 gap-2.5 sm:grid-cols-4">
            {STORE_TABS.map((ch) => {
              const comingSoon = isComingSoonChannel(ch);
              return (
                <div
                  key={ch}
                  className="flex flex-col items-center gap-1.5 rounded-xl border border-[#E2E8F0] bg-[#F8FAFC] px-3 py-3"
                >
                  <ChannelBadge channel={ch} className="h-7 w-7 rounded-md opacity-75" />
                  <span className="text-[12px] font-bold text-[#334155]">{STORE_LABEL[ch]}</span>
                  {comingSoon ? (
                    <span className="inline-flex items-center gap-1 rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2 py-0.5 text-[10px] font-bold text-[#B45309]">
                      <Clock className="h-2.5 w-2.5" />
                      Coming Soon
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 rounded-full bg-[#F1F5F9] px-2 py-0.5 text-[10px] font-semibold text-[#64748B]">
                      <Lock className="h-2.5 w-2.5" />
                      Belum Terintegrasi
                    </span>
                  )}
                </div>
              );
            })}
          </div>
          <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
            <Link
              href="/integrations"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
            >
              <span>Hubungkan Marketplace</span>
            </Link>
            <Link
              href="/stores"
              className="inline-flex h-9 items-center gap-1.5 rounded-xl border border-[#DCE3EE] bg-white px-4 text-[12.5px] font-semibold text-[#0F172A] hover:bg-[#F8FAFC]"
            >
              <span>Kelola Store</span>
            </Link>
          </div>
        </div>
      ) : (
        <>
          {/* Jadwal Tarik Pesanan (berlaku untuk semua toko) */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
            <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
              <div>
                <span className="inline-block rounded-md bg-[#EFF6FF] px-2 py-0.5 text-[10.5px] font-bold uppercase tracking-wide text-[#007AFF]">
                  Arah Masuk · Toko → PROViO (Semua Toko)
                </span>
                <p className="mt-1 text-[14px] font-bold text-[#0F172A]">Jadwal Tarik Pesanan</p>
                <p className="text-[12.5px] text-[#64748B]">
                  Mengatur seberapa sering PROViO <b>mengambil pesanan baru dari Shopee &amp; Loopa</b>. Begitu pesanan
                  masuk ke PROViO, stok gudang PROViO langsung ditahan atau dipotong.
                </p>
              </div>
              <span
                className={cn(
                  "shrink-0 rounded-full px-2.5 py-1 text-[11.5px] font-bold",
                  orderPullSeconds > 0 ? "bg-[#ECFDF5] text-[#059669]" : "bg-[#FEF2F2] text-[#DC2626]",
                )}
              >
                {orderPullSeconds > 0 ? `Aktif · ${formatPullInterval(orderPullSeconds)}` : "Dijeda"}
              </span>
            </div>
            <div className="mt-3 flex flex-wrap gap-1.5">
              {ORDER_PULL_OPTIONS.map((opt) => (
                <button
                  key={opt.seconds}
                  type="button"
                  onClick={() => setOrderPull(opt.seconds)}
                  className={cn(
                    "rounded-lg border px-3 py-1.5 text-[12px] font-semibold transition",
                    orderPullSeconds === opt.seconds
                      ? opt.seconds === 0
                        ? "border-[#DC2626] bg-[#DC2626] text-white"
                        : "border-[#007AFF] bg-[#007AFF] text-white"
                      : "border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F1F5F9]",
                  )}
                >
                  {opt.label}
                </button>
              ))}
            </div>
            {orderPullSeconds === 0 && (
              <p className="mt-2.5 rounded-lg bg-[#FFFBEB] px-3 py-2 text-[12px] text-[#92400E]">
                Saat dijeda, pesanan baru tidak masuk ke PROViO dan stok tidak terpotong sampai penarikan diaktifkan lagi.
                Webhook Shopee (jika aktif) tetap diproses.
              </p>
            )}
          </div>

          {/* Pilih toko yang diatur */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
            <p className="text-[14px] font-bold text-[#0F172A]">Pengaturan Sinkronisasi per Toko</p>
            <p className="mb-3 text-[12.5px] text-[#64748B]">
              Setiap toko punya aturan sendiri. Pilih toko yang ingin diatur, lalu ubah pengaturan di bawah.
            </p>
            <div className="grid gap-2.5 sm:grid-cols-2">
              {STORE_TABS.map((ch) => {
                const comingSoon = isComingSoonChannel(ch);
                const connected = !comingSoon && isChannelConnected(ch);
                const active = connected && activeChannel === ch;
                const s = settingsMap[ch] ?? defaultSettingFor(ch);
                const chInfo = statusByChannel[ch];
                const modeLabel =
                  s.sync_mode === "AUTO" ? "Langsung" : s.sync_mode === "SCHEDULED" ? "Berkala" : "Manual";
                return (
                  <button
                    key={ch}
                    type="button"
                    disabled={!connected}
                    onClick={() => {
                      if (connected) setActiveChannel(ch);
                    }}
                    className={cn(
                      "flex items-center justify-between gap-3 rounded-xl border-2 px-4 py-3 text-left transition",
                      comingSoon
                        ? "cursor-not-allowed border-dashed border-[#E2E8F0] bg-[#F8FAFC]/80 opacity-65"
                        : !connected
                          ? "cursor-not-allowed border-[#EEF2F7] bg-[#F8FAFC] opacity-70"
                          : active
                            ? "border-[#007AFF] bg-[#F5F9FF]"
                            : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
                    )}
                  >
                    <span className="flex items-center gap-2.5">
                      <ChannelBadge channel={ch} className={cn("h-7 w-7 rounded-md", comingSoon && "grayscale")} />
                      <span>
                        <span className="block text-[13.5px] font-bold text-[#0F172A]">{STORE_LABEL[ch]}</span>
                        <span className="block text-[11.5px] text-[#64748B]">
                          {comingSoon
                            ? "Segera hadir — integrasi belum diaktifkan"
                            : connected
                              ? `Terintegrasi (${chInfo?.connected_count ?? 1} akun) · Stok: ${modeLabel}`
                              : "Belum terintegrasi — hubungkan di Integrations"}
                        </span>
                      </span>
                    </span>
                    {active ? (
                      <span className="rounded-full bg-[#007AFF] px-2 py-0.5 text-[10.5px] font-bold text-white">
                        Sedang diatur
                      </span>
                    ) : comingSoon ? (
                      <span className="inline-flex shrink-0 items-center gap-1 rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-0.5 text-[10.5px] font-bold text-[#B45309]">
                        <Clock className="h-3 w-3" />
                        Coming Soon
                      </span>
                    ) : !connected ? (
                      <span className="inline-flex items-center gap-1 rounded-full bg-[#E2E8F0] px-2 py-0.5 text-[10.5px] font-semibold text-[#475569]">
                        <Lock className="h-3 w-3" />
                        Terkunci
                      </span>
                    ) : null}
                  </button>
                );
              })}
            </div>
            {canRun && connectedChannels.length > 1 && (
              <button
                type="button"
                onClick={() => {
                  setDirty(true);
                  setSettingsMap((prev) => {
                    const next = { ...prev };
                    for (const other of connectedChannels) {
                      if (other === activeChannel) continue;
                      next[other] = { ...current, id: prev[other]?.id ?? "", channel_code: other };
                    }
                    return next;
                  });
                  setFieldMappings((prev) => {
                    let next = [...prev];
                    for (const other of connectedChannels) {
                      if (other === activeChannel) continue;
                      for (const f of FIELD_LABELS) {
                        const enabled = isFieldEnabledFor(activeChannel, f.key);
                        const exists = next.some((r) => r.channel_code === other && r.PROVIO_field === f.key);
                        if (exists) {
                          next = next.map((row) =>
                            row.channel_code === other && row.PROVIO_field === f.key ? { ...row, enabled } : row,
                          );
                        } else {
                          next.push({
                            id: `fm-${other}-${f.key}`,
                            channel_code: other,
                            PROVIO_field: f.key,
                            channel_field: f.key,
                            sync_direction: "OUTBOUND",
                            authority_rule: "PROVIO_MASTER",
                            enabled,
                          });
                        }
                      }
                    }
                    return next;
                  });
                  setToast({
                    tone: "ok",
                    msg: `Pengaturan ${STORE_LABEL[activeChannel]} disalin ke kanal terintegrasi lainnya. Klik Simpan untuk menerapkan.`,
                  });
                }}
                className="mt-3 text-[12px] font-semibold text-[#007AFF] hover:underline"
              >
                Samakan pengaturan {STORE_LABEL[activeChannel]} ke kanal terintegrasi lainnya
              </button>
            )}
          </div>

          {/* Ringkasan: apa saja yang disinkronkan */}
          <div className="rounded-2xl border border-[#DBEAFE] bg-[#F5F9FF] p-5">
            <p className="text-[14px] font-bold text-[#0F172A]">
              Yang Disinkronkan{" "}
              <span className="font-semibold text-[#007AFF]">
                · {STORE_LABEL[activeChannel]}
              </span>
            </p>
            <p className="mb-3 text-[12px] text-[#64748B]">Ringkasan dari pengaturan di bawah (sebelum disimpan).</p>
            <div className="grid gap-2.5 sm:grid-cols-2">
              <div className="rounded-xl border border-[#E2E8F0] bg-white p-3">
                <p className="text-[12px] font-bold text-[#0F172A]">📦 Stok · PROViO → Toko</p>
                <p className="mt-0.5 text-[12px] text-[#475569]">
                  Yang dikirim: stok tersedia (fisik − ditahan pesanan − rusak − safety stock).{" "}
                  {describeStockPush(current, orderPullSeconds)}
                </p>
              </div>
              <div className="rounded-xl border border-[#E2E8F0] bg-white p-3">
                <p className="text-[12px] font-bold text-[#0F172A]">🧾 Pesanan · Toko → PROViO</p>
                <p className="mt-0.5 text-[12px] text-[#475569]">
                  {orderPullSeconds > 0
                    ? `Pesanan baru ditarik ${formatPullInterval(orderPullSeconds)}. Belum dikirim = stok ditahan, dikirim = stok dipotong, batal = stok dikembalikan.`
                    : "Penarikan pesanan sedang dijeda. Stok tidak berubah dari pesanan baru."}
                </p>
              </div>
              <div className="rounded-xl border border-[#E2E8F0] bg-white p-3">
                <p className="text-[12px] font-bold text-[#0F172A]">🏷️ Data Produk</p>
                <p className="mt-0.5 text-[12px] text-[#475569]">
                  {(() => {
                    const on = FIELD_LABELS.filter((f) => isFieldEnabled(f.key)).map((f) => f.label);
                    return on.length
                      ? `Saat Sync Products, yang menimpa data toko: ${on.join(", ")} (+ Kode SKU).`
                      : "Saat Sync Products, hanya Kode SKU yang dikirim; nama, deskripsi & harga di toko tidak diubah.";
                  })()}{" "}
                  Stok di toko tidak pernah menimpa stok PROViO.
                </p>
              </div>
              <div className="rounded-xl border border-[#E2E8F0] bg-white p-3">
                <p className="text-[12px] font-bold text-[#0F172A]">⚖️ Jika Data Berbeda</p>
                <p className="mt-0.5 text-[12px] text-[#475569]">
                  {current.conflict_resolution_rule === "KEEP_PROVIO"
                    ? "Data PROViO dipakai dan dikirim ulang ke toko."
                    : current.conflict_resolution_rule === "USE_SOURCE"
                      ? "Data dari toko asal dipakai untuk memperbarui PROViO (kecuali stok)."
                      : "Dicatat sebagai konflik di Sync History untuk Anda putuskan."}{" "}
                  Gagal kirim dicoba ulang hingga {current.max_retries}× (jeda mulai {current.backoff_base_seconds} detik).
                </p>
              </div>
            </div>
          </div>

          {/* Main Clean Card */}
          <div className="divide-y divide-[#EEF2F7] rounded-2xl border border-[#E6ECF5] bg-white shadow-xs">
            {/* 1. Kapan stok dikirim ke toko */}
            <div className="p-5">
              <span className="inline-block rounded-md bg-[#ECFDF5] px-2 py-0.5 text-[10.5px] font-bold uppercase tracking-wide text-[#059669]">
                Arah Keluar · PROViO → {STORE_LABEL[activeChannel]}
              </span>
              <p className="mt-1 text-[14px] font-bold text-[#0F172A]">
                Kapan stok PROViO dikirim ke {STORE_LABEL[activeChannel]}?
              </p>
              <p className="mb-3 text-[12.5px] text-[#64748B]">
                Mengatur kapan PROViO <b>mengirim sisa stok ke {STORE_LABEL[activeChannel]}</b> setelah stok di PROViO
                berubah (berbeda dengan Tarik Pesanan di atas yang mengambil pesanan masuk).
              </p>
              <div className="grid gap-2.5 sm:grid-cols-3">
                {[
                  {
                    id: "AUTO",
                    title: "Langsung (Begitu Stok Berubah)",
                    badge: "Disarankan",
                    desc:
                      orderPullSeconds > 0
                        ? `Stock In/Out gudang langsung dikirim dalam hitungan detik. Untuk pesanan baru, stok dikirim begitu pesanan selesai ditarik (${formatPullInterval(orderPullSeconds)}).`
                        : "Stock In/Out gudang langsung dikirim dalam hitungan detik. Aktifkan juga Jadwal Tarik Pesanan di atas agar pesanan baru ikut memotong & mengirim stok.",
                    fit: "Cocok jika jualan di banyak toko agar tidak oversell.",
                  },
                  {
                    id: "SCHEDULED",
                    title: "Berkala (Sesuai Jadwal)",
                    badge: "",
                    desc: "Semua stok dikirim pada jam/interval tertentu, misalnya tiap 30 menit atau tiap hari jam 02:00.",
                    fit: "Cocok jika pesanan sedikit atau ingin menghemat kuota API.",
                  },
                  {
                    id: "MANUAL",
                    title: "Manual (Saya yang Kirim)",
                    badge: "",
                    desc: "Stok toko tidak berubah otomatis. Anda kirim sendiri dari menu Sync Inventory.",
                    fit: "Cocok saat uji coba atau stok toko diatur terpisah.",
                  },
                ].map((m) => {
                  const selected = current.sync_mode === m.id;
                  return (
                    <button
                      key={m.id}
                      type="button"
                      role="radio"
                      aria-checked={selected}
                      onClick={() => updateCurrent({ sync_mode: m.id, auto_sync_enabled: m.id !== "MANUAL" })}
                      className={cn(
                        "flex flex-col rounded-xl border-2 p-3.5 text-left transition",
                        selected ? "border-[#007AFF] bg-[#F5F9FF]" : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
                      )}
                    >
                      <span className="flex items-center gap-2">
                        <span
                          className={cn(
                            "flex h-4 w-4 shrink-0 items-center justify-center rounded-full border-2",
                            selected ? "border-[#007AFF]" : "border-[#CBD5E1]",
                          )}
                        >
                          {selected && <span className="h-2 w-2 rounded-full bg-[#007AFF]" />}
                        </span>
                        <span className="text-[13px] font-bold text-[#0F172A]">{m.title}</span>
                      </span>
                      {m.badge && (
                        <span className="mt-1.5 w-fit rounded-full bg-[#ECFDF5] px-2 py-0.5 text-[10.5px] font-bold text-[#059669]">
                          {m.badge}
                        </span>
                      )}
                      <span className="mt-1.5 text-[12px] text-[#475569]">{m.desc}</span>
                      <span className="mt-1.5 text-[11.5px] italic text-[#94A3B8]">{m.fit}</span>
                    </button>
                  );
                })}
              </div>
              {current.sync_mode === "AUTO" && orderPullSeconds >= 300 && (
                <p className="mt-3 rounded-lg border border-[#DBEAFE] bg-[#F5F9FF] px-3 py-2 text-[12px] text-[#1E40AF]">
                  <b>Info alur pesanan → stok:</b> Saat ini <b>Jadwal Tarik Pesanan</b> diatur{" "}
                  <b>{formatPullInterval(orderPullSeconds)}</b>. Artinya jika ada pesanan masuk di toko lain, PROViO
                  mengambil pesanan itu tiap {formatPullInterval(orderPullSeconds)}, lalu <b>langsung</b> mengirim sisa
                  stok terbaru ke {STORE_LABEL[activeChannel]}. Pilih <b>15–45 detik</b> di atas jika ingin jeda antar toko
                  lebih singkat.
                </p>
              )}
              {current.sync_mode === "AUTO" && orderPullSeconds === 0 && (
                <p className="mt-3 rounded-lg bg-[#FFFBEB] px-3 py-2 text-[12px] text-[#92400E]">
                  <b>Perhatian:</b> Mode kirim stok ke {STORE_LABEL[activeChannel]} adalah <b>Langsung</b>, tetapi{" "}
                  <b>Jadwal Tarik Pesanan</b> di atas sedang <b>Dijeda</b>. Hanya perubahan gudang (Stock In/Out) yang akan
                  terkirim otomatis sampai Tarik Pesanan diaktifkan.
                </p>
              )}
            </div>

            {/* Interval Picker (only shown when Terjadwal is selected) */}
            {current.sync_mode === "SCHEDULED" && (
              <div className="flex flex-col justify-between gap-3 bg-[#FAFBFD] px-5 py-4 sm:flex-row sm:items-center">
                <div>
                  <p className="text-[13.5px] font-semibold text-[#0F172A]">Kirim stok setiap</p>
                  <p className="text-[12px] text-[#64748B]">Seberapa sering semua stok dikirim ke toko.</p>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {INTERVAL_OPTIONS.map((opt) => (
                    <button
                      key={opt.minutes}
                      type="button"
                      onClick={() =>
                        updateCurrent({
                          sync_interval_minutes: opt.minutes,
                          scheduled_cron:
                            opt.minutes === 1440
                              ? dailyCron(dailyTimeFromCron(current.scheduled_cron))
                              : opt.cron,
                        })
                      }
                      className={cn(
                        "rounded-lg border px-3 py-1.5 text-[12px] font-semibold transition",
                        current.sync_interval_minutes === opt.minutes
                          ? "border-[#007AFF] bg-[#007AFF] text-white"
                          : "border-[#CBD5E1] bg-white text-[#334155] hover:bg-[#F1F5F9]",
                      )}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Daily run time picker (only for Harian) */}
            {current.sync_mode === "SCHEDULED" && current.sync_interval_minutes === 1440 && (
              <div className="flex flex-col justify-between gap-3 bg-[#FAFBFD] px-5 py-4 sm:flex-row sm:items-center">
                <div>
                  <p className="text-[13.5px] font-semibold text-[#0F172A]">Jam Sinkronisasi Harian</p>
                  <p className="text-[12px] text-[#64748B]">Sinkronisasi berjalan setiap hari pada jam ini (WIB).</p>
                </div>
                <div className="flex items-center gap-2">
                  <input
                    type="time"
                    step={60}
                    value={dailyTimeFromCron(current.scheduled_cron)}
                    onChange={(e) => {
                      if (e.target.value) updateCurrent({ scheduled_cron: dailyCron(e.target.value) });
                    }}
                    className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
                  />
                  <span className="text-[12px] font-semibold text-[#64748B]">WIB</span>
                </div>
              </div>
            )}

            {/* 2. Aturan Stok */}
            <div className="flex flex-col justify-between gap-3 p-5 sm:flex-row sm:items-center">
              <div>
                <p className="text-[14px] font-bold text-[#0F172A]">Sinkronisasi Stok</p>
                <p className="text-[12.5px] text-[#64748B]">
                  Stok gudang PROViO selalu menjadi acuan utama (tidak tertimpa stok toko).
                </p>
              </div>
              <select
                value={current.inventory_sync_rule}
                onChange={(e) => updateCurrent({ inventory_sync_rule: e.target.value })}
                className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
              >
                <option value="WAREHOUSE_TO_PROVIO_TO_CHANNEL">Langsung perbarui stok toko</option>
                <option value="RECONCILE_BEFORE_PUSH">Cek selisih dulu sebelum kirim</option>
              </select>
            </div>

            {/* 3. Jika Data Berbeda */}
            <div className="flex flex-col justify-between gap-3 p-5 sm:flex-row sm:items-center">
              <div>
                <p className="text-[14px] font-bold text-[#0F172A]">Jika Ada Data Berbeda</p>
                <p className="text-[12.5px] text-[#64748B]">
                  Tindakan saat nama atau harga di toko berbeda dengan PROViO.
                </p>
              </div>
              <select
                value={current.conflict_resolution_rule}
                onChange={(e) => updateCurrent({ conflict_resolution_rule: e.target.value })}
                className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A]"
              >
                <option value="MANUAL_REVIEW">Tanya saya dulu (Review Manual)</option>
                <option value="KEEP_PROVIO">Gunakan data PROViO</option>
                <option value="USE_SOURCE">Ikuti data toko asal</option>
              </select>
            </div>

          </div>

          {/* Sinkronisasi Produk (terpisah dari stok) */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs">
            <p className="text-[14px] font-bold text-[#0F172A]">Sinkronisasi Produk</p>
            <p className="mb-1 text-[12.5px] text-[#64748B]">
              Saat Anda menjalankan <b>Sync Products</b>, data apa saja yang boleh menimpa data di toko?
            </p>
            <p className="mb-3 text-[12px] text-[#94A3B8]">
              Tidak berpengaruh ke stok. Yang dimatikan tetap seperti yang ada di toko. Kode SKU selalu dikirim karena
              menjadi kunci pencocokan produk.
            </p>
            <div className="overflow-x-auto rounded-xl border border-[#EEF2F7]">
              <div className="grid min-w-[560px] grid-cols-[1fr_88px_88px_112px_108px] items-center bg-[#F8FAFC] px-4 py-2 text-[11.5px] font-bold uppercase text-[#64748B]">
                <span>Data</span>
                {STORE_TABS.map((ch) => {
                  const comingSoon = isComingSoonChannel(ch);
                  return (
                    <span key={ch} className="flex flex-col items-center justify-center gap-0.5">
                      <span className={cn("flex items-center justify-center gap-1.5", comingSoon && "opacity-60")}>
                        <ChannelBadge channel={ch} className={cn("h-4 w-4 rounded-xs", comingSoon && "grayscale")} />
                        {STORE_LABEL[ch]}
                      </span>
                      {comingSoon && (
                        <span className="rounded bg-[#FFFBEB] px-1.5 py-0.2 text-[9px] font-bold normal-case text-[#B45309]">
                          Coming Soon
                        </span>
                      )}
                    </span>
                  );
                })}
              </div>
              {FIELD_LABELS.map((f) => (
                <div
                  key={f.key}
                  className="grid min-w-[560px] grid-cols-[1fr_88px_88px_112px_108px] items-center gap-2 border-t border-[#F1F5F9] px-4 py-3"
                >
                  <div>
                    <p className="text-[13px] font-semibold text-[#0F172A]">{f.label}</p>
                    <p className="text-[12px] text-[#64748B]">{f.desc}</p>
                  </div>
                  {STORE_TABS.map((ch) => {
                    const connected = isChannelConnected(ch);
                    return (
                      <span key={ch} className="flex justify-center">
                        <SwitchToggle
                          disabled={!connected || !canRun}
                          checked={connected ? isFieldEnabledFor(ch, f.key) : false}
                          onChange={(next) => toggleFieldFor(ch, f.key, next)}
                        />
                      </span>
                    );
                  })}
                </div>
              ))}
            </div>
            <p className="mt-2.5 text-[12px] text-[#64748B]">
              Tip: matikan <b>Harga Jual</b> untuk toko yang harganya berbeda (misalnya harga Shopee dinaikkan untuk menutup
              biaya admin).
            </p>
          </div>

          {/* Minimal Advanced Toggle */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="flex w-full items-center justify-between px-5 py-3.5 text-left text-[13px] font-semibold text-[#475569] hover:text-[#0F172A]"
            >
              <span>Pengaturan Lanjutan (Opsional)</span>
              <ChevronDown
                className={cn("h-4 w-4 transition-transform", showAdvanced && "rotate-180")}
              />
            </button>

            {showAdvanced && (
              <div className="grid gap-4 border-t border-[#EEF2F7] p-5 sm:grid-cols-3">
                <div>
                  <label className="mb-1 block text-[12px] font-medium text-[#475569]">
                    Maks. Coba Ulang
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={12}
                    value={current.max_retries}
                    onChange={(e) => updateCurrent({ max_retries: Math.max(1, Number(e.target.value)) })}
                    className="h-9 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-[12px] font-medium text-[#475569]">
                    Jeda Ulang (detik)
                  </label>
                  <input
                    type="number"
                    min={1}
                    max={120}
                    value={current.backoff_base_seconds}
                    onChange={(e) =>
                      updateCurrent({ backoff_base_seconds: Math.max(1, Number(e.target.value)) })
                    }
                    className="h-9 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-[12px] font-medium text-[#475569]">
                    Batas Request / Menit
                  </label>
                  <input
                    type="number"
                    min={10}
                    max={600}
                    value={current.rate_limit_per_minute}
                    onChange={(e) =>
                      updateCurrent({ rate_limit_per_minute: Math.max(10, Number(e.target.value)) })
                    }
                    className="h-9 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
                  />
                </div>
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}
