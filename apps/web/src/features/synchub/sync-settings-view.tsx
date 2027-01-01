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
// Loopa is hidden on the sync pages (its saved settings are kept and still sent on save).
const SHOW_LOOPA_SYNC = false;
const VISIBLE_TABS: readonly StoreScope[] = STORE_TABS.filter((ch) => SHOW_LOOPA_SYNC || ch !== "LOOPA");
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

// Limits for the advanced retry/throttle settings; the API enforces the same numbers
// (services/api/internal/application/synchub/sync_limits.go) on save and at run time.
const RETRY_LIMITS = { min: 1, max: 8 };
const BACKOFF_LIMITS = { min: 2, max: 60 };
const RATE_MIN = 10;
const RATE_CAPS: Record<string, number> = { GLOBAL: 300, SHOPEE: 300, TIKTOK_SHOP: 300, TOKOPEDIA: 240, SHOPIFY: 240, LOOPA: 600 };
const rateCap = (channel: string) => RATE_CAPS[channel] ?? RATE_CAPS.GLOBAL;
const clampInt = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, Math.round(Number.isFinite(v) ? v : lo)));

// Intervals under one minute are hidden from the picker (still shown while one is the saved value, so the
// current choice stays visible until it is changed).
const HIDDEN_ORDER_PULL_SECONDS = new Set<number>([15, 30, 45]);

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
  const { tr, t } = useLocale();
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

  // Settings are per marketplace for the whole merchant, so the connection status is read for every
  // store, not just the store picked in the top bar.
  const dashboardQuery = useQuery({
    queryKey: ["sync-hub", "dashboard", "all-stores"],
    queryFn: () => api<SyncDashboardSummary>("/sync-hub/dashboard", { query: { store_id: "ALL" } }),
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
    () => VISIBLE_TABS.filter((ch) => !isComingSoonChannel(ch) && statusByChannel[ch]?.connected === true),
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

  const fieldLabelText = (key: string, fallback: string) =>
    key === "name" ? t("Nama produk", "Product name") : key === "description" ? t("Deskripsi produk", "Product description") : key === "selling_price" ? t("Harga jual", "Selling price") : fallback;
  const fieldDescText = (key: string, fallback: string) =>
    key === "name"
      ? t("Judul produk di marketplace diganti dengan nama di PROViO", "The marketplace title is replaced by the PROViO name")
      : key === "description"
        ? t("Deskripsi di marketplace diganti dengan deskripsi di PROViO", "The marketplace description is replaced by the PROViO one")
        : key === "selling_price"
          ? t("Harga di marketplace diganti dengan harga jual di PROViO", "The marketplace price is replaced by the PROViO selling price")
          : fallback;

  async function handleSave() {
    setSaving(true);
    try {
      await api("/sync-hub/settings", {
        method: "PUT",
        body: {
          settings: CHANNELS.map((ch) => {
            const st = settingsMap[ch] ?? defaultSettingFor(ch);
            return {
              ...st,
              max_retries: clampInt(st.max_retries, RETRY_LIMITS.min, RETRY_LIMITS.max),
              backoff_base_seconds: clampInt(st.backoff_base_seconds, BACKOFF_LIMITS.min, BACKOFF_LIMITS.max),
              rate_limit_per_minute: clampInt(st.rate_limit_per_minute, RATE_MIN, rateCap(ch)),
            };
          }),
          field_mappings: fieldMappings,
        },
      });
      await queryClient.invalidateQueries({ queryKey: ["sync-hub", "settings"] });
      setDirty(false);
      setToast({ tone: "ok", msg: t("Pengaturan berhasil disimpan.", "Settings saved.") });
    } catch (err) {
      setToast({ tone: "err", msg: errorMessage(err) });
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className={cn("mx-auto max-w-4xl space-y-5 max-sm:space-y-3", canRun && hasAnyIntegration && "max-sm:pb-20")}>
      <EnterprisePageHeader
        title={tr("sync.setTitle")}
        description={tr("sync.setDesc")}
        hideActionsOnPhone
        actions={
          canRun && hasAnyIntegration ? (
            <div className="flex items-center gap-2.5">
              {dirty && (
                <span className="rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-1 text-[11.5px] font-bold text-[#B45309]">
                  {t("Belum disimpan", "Unsaved")}
                </span>
              )}
              <button
                type="button"
                disabled={saving}
                onClick={() => void handleSave()}
                className="inline-flex h-9 items-center gap-2 rounded-xl bg-[#007AFF] px-4 text-[13px] font-semibold text-white hover:bg-[#0062CC] disabled:opacity-60"
              >
                <Save className="h-4 w-4" />
                <span>{saving ? t("Menyimpan...", "Saving...") : t("Simpan", "Save")}</span>
              </button>
            </div>
          ) : undefined
        }
      />

      {toast && (
        <div
          className={cn(
            "flex items-start justify-between gap-3 rounded-xl border px-4 py-2.5 text-[13px] font-medium max-sm:px-3 max-sm:text-[12.5px]",
            toast.tone === "ok"
              ? "border-[#BBF7D0] bg-[#F0FDF4] text-[#166534]"
              : "border-[#FECACA] bg-[#FEF2F2] text-[#991B1B]",
          )}
        >
          <span className="flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4" />
            {toast.msg}
          </span>
          <button type="button" onClick={() => setToast(null)} className="shrink-0 text-xs underline">
            {t("Tutup", "Close")}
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
            {VISIBLE_TABS.map((ch) => {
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
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
            <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
              <div>
                <span className="inline-block rounded-md bg-[#EFF6FF] px-2 py-0.5 text-[10.5px] font-bold uppercase tracking-wide text-[#007AFF]">
                  {t("Masuk · Toko → PROViO (semua toko)", "Inbound · Shop → PROViO (all shops)")}
                </span>
                <p className="mt-1 text-[14px] font-bold text-[#0F172A]">{t("Jadwal tarik pesanan", "Order pull schedule")}</p>
                <p className="text-[12.5px] text-[#64748B]">
                  {t(
                    "Seberapa sering PROViO mengambil pesanan baru dari marketplace. Begitu pesanan masuk, stok gudang PROViO langsung ditahan atau dipotong.",
                    "How often PROViO pulls new orders from the marketplaces. As soon as an order comes in, PROViO warehouse stock is held or deducted.",
                  )}
                </p>
              </div>
              <span
                className={cn(
                  "shrink-0 rounded-full px-2.5 py-1 text-[11.5px] font-bold",
                  orderPullSeconds > 0 ? "bg-[#ECFDF5] text-[#059669]" : "bg-[#FEF2F2] text-[#DC2626]",
                )}
              >
                {orderPullSeconds > 0 ? `${t("Aktif", "On")} · ${formatPullInterval(orderPullSeconds)}` : t("Dijeda", "Paused")}
              </span>
            </div>
            <div className="mt-3 flex flex-wrap gap-1.5 max-sm:grid max-sm:grid-cols-3">
              {ORDER_PULL_OPTIONS.filter(
                (opt) => !HIDDEN_ORDER_PULL_SECONDS.has(opt.seconds) || opt.seconds === orderPullSeconds,
              ).map((opt) => (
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
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
            <p className="text-[14px] font-bold text-[#0F172A]">{t("Pengaturan per marketplace", "Settings per marketplace")}</p>
            <p className="mb-3 text-[12.5px] text-[#64748B]">
              {t(
                "Setiap marketplace punya aturan sendiri. Pilih yang ingin diatur, lalu ubah pengaturan di bawah.",
                "Each marketplace has its own rules. Pick one, then change the settings below.",
              )}
            </p>
            <div className="grid gap-2.5 max-sm:gap-2 sm:grid-cols-2">
              {VISIBLE_TABS.map((ch) => {
                const comingSoon = isComingSoonChannel(ch);
                const connected = !comingSoon && isChannelConnected(ch);
                const active = connected && activeChannel === ch;
                const s = settingsMap[ch] ?? defaultSettingFor(ch);
                const chInfo = statusByChannel[ch];
                const modeLabel =
                  s.sync_mode === "AUTO" ? t("Langsung", "Instant") : s.sync_mode === "SCHEDULED" ? t("Berkala", "Scheduled") : t("Manual", "Manual");
                return (
                  <button
                    key={ch}
                    type="button"
                    disabled={!connected}
                    onClick={() => {
                      if (connected) setActiveChannel(ch);
                    }}
                    className={cn(
                      "flex items-center justify-between gap-3 rounded-xl border-2 px-4 py-3 text-left transition max-sm:px-3 max-sm:py-2.5",
                      comingSoon
                        ? "cursor-not-allowed border-dashed border-[#E2E8F0] bg-[#F8FAFC]/80 opacity-65"
                        : !connected
                          ? "cursor-not-allowed border-[#EEF2F7] bg-[#F8FAFC] opacity-70"
                          : active
                            ? "border-[#007AFF] bg-[#F5F9FF]"
                            : "border-[#E2E8F0] bg-white hover:border-[#CBD5E1]",
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-2.5">
                      <ChannelBadge channel={ch} className={cn("h-7 w-7 shrink-0 rounded-md", comingSoon && "grayscale")} />
                      <span className="min-w-0">
                        <span className="block text-[13.5px] font-bold text-[#0F172A]">{STORE_LABEL[ch]}</span>
                        <span className="block text-[11.5px] text-[#64748B]">
                          {comingSoon
                            ? t("Segera hadir", "Coming soon")
                            : connected
                              ? t("{n} akun · Stok: {mode}", "{n} accounts · Stock: {mode}", { n: chInfo?.connected_count ?? 1, mode: modeLabel })
                              : t("Belum terhubung", "Not connected")}
                        </span>
                      </span>
                    </span>
                    {active ? (
                      <span className="shrink-0 rounded-full bg-[#007AFF] px-2 py-0.5 text-[10.5px] font-bold text-white">
                        {t("Diatur", "Editing")}
                      </span>
                    ) : comingSoon ? (
                      <span className="inline-flex shrink-0 items-center gap-1 rounded-full border border-[#FDE68A] bg-[#FFFBEB] px-2.5 py-0.5 text-[10.5px] font-bold text-[#B45309]">
                        <Clock className="h-3 w-3" />
                        Coming Soon
                      </span>
                    ) : !connected ? (
                      <span className="inline-flex shrink-0 items-center gap-1 rounded-full bg-[#E2E8F0] px-2 py-0.5 text-[10.5px] font-semibold text-[#475569]">
                        <Lock className="h-3 w-3" />
                        {t("Terkunci", "Locked")}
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
                    msg: t(
                      "Pengaturan {ch} disalin ke marketplace lain yang terhubung. Klik Simpan untuk menerapkan.",
                      "{ch} settings copied to the other connected marketplaces. Click Save to apply.",
                      { ch: STORE_LABEL[activeChannel] },
                    ),
                  });
                }}
                className="mt-3 text-[12px] font-semibold text-[#007AFF] hover:underline"
              >
                {t("Samakan pengaturan {ch} ke marketplace lain", "Copy {ch} settings to the other marketplaces", { ch: STORE_LABEL[activeChannel] })}
              </button>
            )}
          </div>

          {/* Ringkasan: apa saja yang disinkronkan */}
          <div className="rounded-2xl border border-[#DBEAFE] bg-[#F5F9FF] p-5 max-sm:p-4">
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
            <div className="p-5 max-sm:p-4">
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
                        "flex flex-col rounded-xl border-2 p-3.5 text-left transition max-sm:p-3",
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
                  stok terbaru ke {STORE_LABEL[activeChannel]}. Pilih <b>1 menit</b> di atas jika ingin jeda antar toko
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
              <div className="flex flex-col justify-between gap-3 bg-[#FAFBFD] px-5 py-4 max-sm:px-4 sm:flex-row sm:items-center">
                <div>
                  <p className="text-[13.5px] font-semibold text-[#0F172A]">Kirim stok setiap</p>
                  <p className="text-[12px] text-[#64748B]">Seberapa sering semua stok dikirim ke toko.</p>
                </div>
                <div className="flex flex-wrap gap-1.5 max-sm:grid max-sm:grid-cols-3">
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
              <div className="flex flex-col justify-between gap-3 bg-[#FAFBFD] px-5 py-4 max-sm:px-4 sm:flex-row sm:items-center">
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
            <div className="flex flex-col justify-between gap-3 p-5 max-sm:p-4 sm:flex-row sm:items-center">
              <div>
                <p className="text-[14px] font-bold text-[#0F172A]">Sinkronisasi Stok</p>
                <p className="text-[12.5px] text-[#64748B]">
                  Stok gudang PROViO selalu menjadi acuan utama (tidak tertimpa stok toko).
                </p>
              </div>
              <select
                value={current.inventory_sync_rule}
                onChange={(e) => updateCurrent({ inventory_sync_rule: e.target.value })}
                className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A] max-sm:w-full"
              >
                <option value="WAREHOUSE_TO_PROVIO_TO_CHANNEL">Langsung perbarui stok toko</option>
                <option value="RECONCILE_BEFORE_PUSH">Cek selisih dulu sebelum kirim</option>
              </select>
            </div>

            {/* 3. Jika Data Berbeda */}
            <div className="flex flex-col justify-between gap-3 p-5 max-sm:p-4 sm:flex-row sm:items-center">
              <div>
                <p className="text-[14px] font-bold text-[#0F172A]">Jika Ada Data Berbeda</p>
                <p className="text-[12.5px] text-[#64748B]">
                  Tindakan saat nama atau harga di toko berbeda dengan PROViO.
                </p>
              </div>
              <select
                value={current.conflict_resolution_rule}
                onChange={(e) => updateCurrent({ conflict_resolution_rule: e.target.value })}
                className="h-9 rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px] font-medium text-[#0F172A] max-sm:w-full"
              >
                <option value="MANUAL_REVIEW">Tanya saya dulu (Review Manual)</option>
                <option value="KEEP_PROVIO">Gunakan data PROViO</option>
                <option value="USE_SOURCE">Ikuti data toko asal</option>
              </select>
            </div>

          </div>

          {/* Sinkronisasi Produk (terpisah dari stok): which product data may overwrite each marketplace */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5 shadow-xs max-sm:p-4">
            <p className="text-[14px] font-bold text-[#0F172A]">{t("Sinkronisasi produk", "Product sync")}</p>
            <p className="mb-1 text-[12.5px] text-[#64748B]">
              {t(
                "Saat Sinkronisasi Produk dijalankan, data apa saja yang boleh menimpa data di marketplace?",
                "When a product sync runs, which data may overwrite the marketplace listing?",
              )}
            </p>
            <p className="mb-3 text-[12px] text-[#94A3B8]">
              {t(
                "Tidak memengaruhi stok. Data yang dimatikan tetap seperti di marketplace. Kode SKU selalu dikirim karena menjadi kunci pencocokan.",
                "Does not affect stock. Data switched off stays as it is on the marketplace. The SKU is always sent because it is the matching key.",
              )}
            </p>

            {/* Desktop: one column per marketplace */}
            <div className="overflow-hidden rounded-xl border border-[#EEF2F7] max-sm:hidden">
              <div
                className="grid items-center bg-[#F8FAFC] px-4 py-2 text-[11px] font-bold tracking-wide text-[#64748B] uppercase"
                style={{ gridTemplateColumns: `minmax(0,1fr) repeat(${VISIBLE_TABS.length}, 104px)` }}
              >
                <span>{t("Data", "Data")}</span>
                {VISIBLE_TABS.map((ch) => {
                  const comingSoon = isComingSoonChannel(ch);
                  return (
                    <span key={ch} className="flex flex-col items-center justify-center gap-0.5 text-center">
                      <span className={cn("flex items-center justify-center gap-1.5 normal-case", comingSoon && "opacity-60")}>
                        <ChannelBadge channel={ch} className={cn("h-4 w-4 rounded-xs", comingSoon && "grayscale")} />
                        {STORE_LABEL[ch]}
                      </span>
                      {comingSoon && (
                        <span className="rounded bg-[#FFFBEB] px-1.5 text-[9px] font-bold normal-case text-[#B45309]">
                          {t("Segera hadir", "Soon")}
                        </span>
                      )}
                    </span>
                  );
                })}
              </div>
              {FIELD_LABELS.map((f) => (
                <div
                  key={f.key}
                  className="grid items-center gap-2 border-t border-[#F1F5F9] px-4 py-3"
                  style={{ gridTemplateColumns: `minmax(0,1fr) repeat(${VISIBLE_TABS.length}, 104px)` }}
                >
                  <div className="min-w-0">
                    <p className="text-[13px] font-semibold text-[#0F172A]">{fieldLabelText(f.key, f.label)}</p>
                    <p className="text-[12px] text-[#64748B]">{fieldDescText(f.key, f.desc)}</p>
                  </div>
                  {VISIBLE_TABS.map((ch) => {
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

            {/* Phone: one card per data field, a switch per marketplace */}
            <div className="space-y-2 sm:hidden">
              {FIELD_LABELS.map((f) => (
                <div key={f.key} className="rounded-xl border border-[#EEF2F7] bg-[#FAFBFD] p-3">
                  <p className="text-[13px] font-semibold text-[#0F172A]">{fieldLabelText(f.key, f.label)}</p>
                  <p className="text-[11.5px] text-[#64748B]">{fieldDescText(f.key, f.desc)}</p>
                  <div className="mt-2 divide-y divide-[#EEF2F7] rounded-lg border border-[#EEF2F7] bg-white">
                    {VISIBLE_TABS.map((ch) => {
                      const connected = isChannelConnected(ch);
                      const comingSoon = isComingSoonChannel(ch);
                      return (
                        <div key={ch} className="flex items-center justify-between gap-2 px-2.5 py-2">
                          <span className={cn("flex min-w-0 items-center gap-2 text-[12.5px] font-medium text-[#334155]", !connected && "opacity-60")}>
                            <ChannelBadge channel={ch} className={cn("h-4.5 w-4.5 shrink-0 rounded-xs", comingSoon && "grayscale")} />
                            <span className="truncate">{STORE_LABEL[ch]}</span>
                            {comingSoon ? (
                              <span className="rounded bg-[#FFFBEB] px-1.5 text-[9.5px] font-bold text-[#B45309]">{t("Segera hadir", "Soon")}</span>
                            ) : !connected ? (
                              <span className="text-[10.5px] text-[#94A3B8]">{t("belum terhubung", "not connected")}</span>
                            ) : null}
                          </span>
                          <SwitchToggle
                            disabled={!connected || !canRun}
                            checked={connected ? isFieldEnabledFor(ch, f.key) : false}
                            onChange={(next) => toggleFieldFor(ch, f.key, next)}
                          />
                        </div>
                      );
                    })}
                  </div>
                </div>
              ))}
            </div>

            <p className="mt-2.5 text-[12px] text-[#64748B]">
              {t(
                "Tip: matikan Harga Jual untuk marketplace yang harganya berbeda (misalnya harga Shopee dinaikkan untuk menutup biaya admin).",
                "Tip: switch off Selling price for marketplaces with different prices (e.g. a higher Shopee price to cover admin fees).",
              )}
            </p>
          </div>

          {/* Minimal Advanced Toggle */}
          <div className="rounded-2xl border border-[#E6ECF5] bg-white">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="flex w-full items-center justify-between px-5 py-3.5 text-left text-[13px] font-semibold text-[#475569] hover:text-[#0F172A]"
            >
              <span>{t("Pengaturan lanjutan (opsional)", "Advanced settings (optional)")}</span>
              <ChevronDown
                className={cn("h-4 w-4 transition-transform", showAdvanced && "rotate-180")}
              />
            </button>

            {showAdvanced && (
              <div className="border-t border-[#EEF2F7] p-5 max-sm:p-4">
                <p className="mb-3 text-[12px] text-[#64748B]">
                  {t(
                    "Dibatasi agar server dan kuota API marketplace tidak terbebani. Nilai di luar batas otomatis disesuaikan.",
                    "Limited so the server and the marketplace API quota are not overloaded. Values outside the range are adjusted automatically.",
                  )}
                </p>
                <div className="grid gap-4 max-sm:gap-3 sm:grid-cols-3">
                  {(
                    [
                      {
                        id: "adv-retries",
                        label: t("Maks. coba ulang", "Max retries"),
                        value: current.max_retries,
                        lo: RETRY_LIMITS.min,
                        hi: RETRY_LIMITS.max,
                        unit: "×",
                        hint: t("Berapa kali item gagal dicoba lagi.", "How many times a failed item is retried."),
                        set: (v: number) => updateCurrent({ max_retries: v }),
                      },
                      {
                        id: "adv-backoff",
                        label: t("Jeda ulang (detik)", "Retry delay (seconds)"),
                        value: current.backoff_base_seconds,
                        lo: BACKOFF_LIMITS.min,
                        hi: BACKOFF_LIMITS.max,
                        unit: t("dtk", "s"),
                        hint: t("Jeda pertama; berlipat tiap percobaan (maks. 5 menit).", "First delay; doubles each attempt (max 5 minutes)."),
                        set: (v: number) => updateCurrent({ backoff_base_seconds: v }),
                      },
                      {
                        id: "adv-rate",
                        label: t("Batas request / menit", "Requests per minute"),
                        value: current.rate_limit_per_minute,
                        lo: RATE_MIN,
                        hi: rateCap(activeChannel),
                        unit: "/min",
                        hint: t("Maksimum untuk {ch}.", "Maximum for {ch}.", { ch: STORE_LABEL[activeChannel] }),
                        set: (v: number) => updateCurrent({ rate_limit_per_minute: v }),
                      },
                    ] as const
                  ).map((f) => {
                    const out = f.value < f.lo || f.value > f.hi;
                    return (
                      <div key={f.id}>
                        <label htmlFor={f.id} className="mb-1 block text-[12px] font-medium text-[#475569]">
                          {f.label}
                        </label>
                        <div className="relative">
                          <input
                            id={f.id}
                            type="number"
                            inputMode="numeric"
                            min={f.lo}
                            max={f.hi}
                            step={1}
                            value={f.value}
                            disabled={!canRun}
                            onChange={(e) => f.set(Number(e.target.value))}
                            onBlur={(e) => f.set(clampInt(Number(e.target.value), f.lo, f.hi))}
                            className={cn(
                              "h-9 w-full rounded-xl border px-3 pr-12 text-[13px]",
                              out ? "border-[#F59E0B] bg-[#FFFBEB]" : "border-[#CBD5E1]",
                            )}
                          />
                          <span className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-[11.5px] text-[#94A3B8]">
                            {f.unit}
                          </span>
                        </div>
                        <p className={cn("mt-1 text-[11px]", out ? "font-semibold text-[#B45309]" : "text-[#94A3B8]")}>
                          {t("Rentang {lo}–{hi}.", "Range {lo}–{hi}.", { lo: f.lo, hi: f.hi })} {f.hint}
                        </p>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        </>
      )}

      {/* Phone: save stays in reach above the bottom dock */}
      {canRun && hasAnyIntegration && (
        <div className="fixed inset-x-3 bottom-[calc(84px+env(safe-area-inset-bottom))] z-30 flex items-center gap-2 rounded-2xl border border-[#CCE4FF] bg-white/95 p-2 shadow-[0_14px_40px_-12px_rgba(15,23,42,0.45)] backdrop-blur sm:hidden">
          <span className={cn("min-w-0 flex-1 truncate px-1.5 text-[12px] font-semibold", dirty ? "text-[#B45309]" : "text-[#64748B]")}>
            {dirty ? t("Ada perubahan belum disimpan", "You have unsaved changes") : t("Semua perubahan tersimpan", "All changes saved")}
          </span>
          <button
            type="button"
            disabled={saving || !dirty}
            onClick={() => void handleSave()}
            className="inline-flex h-10 shrink-0 items-center gap-1.5 rounded-xl bg-[#007AFF] px-5 text-[13px] font-semibold text-white disabled:opacity-50"
          >
            <Save className="h-4 w-4" />
            {saving ? t("Menyimpan...", "Saving...") : t("Simpan", "Save")}
          </button>
        </div>
      )}
    </div>
  );
}
