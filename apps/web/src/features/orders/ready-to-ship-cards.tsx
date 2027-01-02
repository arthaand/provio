"use client";

import { useQuery } from "@tanstack/react-query";
import { ClipboardList } from "lucide-react";
import { useMemo } from "react";
import { EnterpriseKpiCard } from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";
import { api } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";
import { cn, formatNumber } from "@/lib/utils/format";
import { inStatusTab } from "./status-tabs";

type ChannelAccount = { channel_code: string; channel_name: string; connection_status: string };
type OrderLike = { channel: string; canonicalStatus: string; logisticsStatus?: string };

// "TikTok Shop", "TIKTOK_SHOP" and "tiktok-shop" are the same marketplace.
const norm = (s: string) => s.toLowerCase().replace(/[^a-z0-9]/g, "");
// Bookings (Pesanan Kilat) are Shopee's only.
const SHOPEE = "shopee";

/** A marketplace picked by clicking its card; null means every channel. */
export type ChannelFilter = { name: string; code: string } | null;

export function matchesChannel(channel: string, f: ChannelFilter): boolean {
  if (!f) return true;
  const c = norm(channel);
  return c === norm(f.name) || c === norm(f.code);
}

function CardButton({ active, onClick, title, children }: { active: boolean; onClick: () => void; title?: string; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      title={title}
      onClick={onClick}
      className={cn(
        "block rounded-2xl text-left transition focus:outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF]",
        active
          ? "ring-2 ring-[#007AFF] shadow-[0_6px_18px_-8px_rgba(0,122,255,0.55)]"
          : "opacity-90 hover:-translate-y-px hover:opacity-100 hover:shadow-md",
      )}
    >
      {children}
    </button>
  );
}

/** Phone chip: label and count on one line, the split below in small type. */
function Chip({
  active,
  onClick,
  icon,
  label,
  total,
  arrange,
  pickup,
  kilat,
  urgent = false,
}: {
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  total: number;
  arrange: number;
  pickup: number;
  kilat?: number;
  urgent?: boolean;
}) {
  const { tr } = useLocale();
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        "flex min-w-[calc(50%-4px)] flex-1 shrink-0 snap-start items-center gap-2.5 rounded-2xl border px-3 py-2.5 text-left shadow-xs transition active:scale-[0.98]",
        active ? "border-[#007AFF] bg-[#EBF4FF]" : "border-black/[0.08] bg-white",
      )}
    >
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#F2F2F7]">{icon}</span>
      <span className="min-w-0 flex-1">
        <span className={cn("block truncate text-[12.5px] font-semibold", active ? "text-[#007AFF]" : "text-[#3A3A3C]")}>{label}</span>
        <span className={cn("block text-[22px] leading-tight font-bold tabular-nums", urgent ? "text-[#FF3B30]" : active ? "text-[#007AFF]" : "text-[#1D1D1F]")}>
          {formatNumber(total)}
        </span>
        <span className="block truncate text-[11px] leading-tight text-[#8E8E93]">
          {splitText(tr, arrange, pickup, kilat)}
        </span>
      </span>
    </button>
  );
}

type Tr = ReturnType<typeof useLocale>["tr"];

/** "Atur 7 · Kurir 108", with "· Kilat 3" where Kilat bookings exist (Shopee). */
function splitText(tr: Tr, arrange: number, pickup: number, kilat?: number): string {
  const base = tr("shipping.kpiToShipSub", { arrange: formatNumber(arrange), pickup: formatNumber(pickup) });
  return kilat == null ? base : `${base} · ${tr("shipping.kpiKilatSub", { kilat: formatNumber(kilat) })}`;
}

function counts(orders: OrderLike[]) {
  const arrange = orders.filter((o) => inStatusTab(o, "TO_ARRANGE")).length;
  const pickup = orders.filter((o) => inStatusTab(o, "TO_PICKUP")).length;
  return { total: arrange + pickup, arrange, pickup };
}

/** A Shopee booking ("Pesanan Kilat"): READY_TO_SHIP is in the Kilat tab, PROCESSED awaits pickup. */
type BookingLike = { status: string };

/**
 * Over every date of the selected store (a package from last week is still
 * due): the first card is every active order of all marketplaces; each
 * marketplace card is everything it still
 * handles: orders to arrange (Pesanan) + awaiting pickup (Siap Diambil) +
 * Kilat bookings to arrange, matching the tabs of the same names.
 */
export function ReadyToShipCards({
  orders,
  channelCounts,
  bookings = [],
  active,
  onSelect,
}: {
  orders: OrderLike[];
  /** Shopee bookings (Kilat), all Shopee; not in the orders. */
  bookings?: BookingLike[];
  /** Shipments due per marketplace from the server; the orders are counted when absent. */
  channelCounts?: { channel: string; arrange: number; pickup: number }[];
  active: ChannelFilter;
  onSelect: (f: ChannelFilter) => void;
}) {
  const { tr } = useLocale();
  const accounts = useQuery({
    queryKey: ["orders-connected-channel-accounts"],
    queryFn: () => api<{ items: ChannelAccount[] }>("/integrations/channel-accounts", { query: { store_id: "" } }),
    staleTime: 5 * 60_000,
  });

  // Kilat bookings: to arrange (Kilat tab) and awaiting pickup (Siap Diambil tab).
  const kilat = useMemo(
    () => ({
      arrange: bookings.filter((b) => b.status === "READY_TO_SHIP").length,
      pickup: bookings.filter((b) => b.status === "PROCESSED").length,
    }),
    [bookings],
  );

  const marketplaces = useMemo(() => {
    const byKey = new Map<string, { name: string; code: string; accounts: number }>();
    for (const a of accounts.data?.items ?? []) {
      if (a.connection_status !== "CONNECTED") continue;
      const name = a.channel_name || a.channel_code;
      const key = norm(name);
      const cur = byKey.get(key);
      if (cur) cur.accounts += 1;
      else byKey.set(key, { name, code: a.channel_code, accounts: 1 });
    }
    const countsOf = (key: string, code: string) => {
      if (!channelCounts) return counts(orders.filter((o) => norm(o.channel) === key || norm(o.channel) === norm(code)));
      const c = channelCounts.filter((x) => norm(x.channel) === key || norm(x.channel) === norm(code));
      const arrange = c.reduce((n, x) => n + x.arrange, 0);
      const pickup = c.reduce((n, x) => n + x.pickup, 0);
      return { total: arrange + pickup, arrange, pickup };
    };
    return [...byKey.entries()].map(([key, m]) => {
      const c = countsOf(key, m.code);
      if (key !== SHOPEE) return { ...m, ...c, kilat: undefined as number | undefined, key };
      const pickup = c.pickup + kilat.pickup;
      return { ...m, arrange: c.arrange, pickup, kilat: kilat.arrange, total: c.arrange + pickup + kilat.arrange, key };
    });
  }, [accounts.data, orders, channelCounts, kilat]);

  const total = channelCounts
    ? (() => {
        const arrange = channelCounts.reduce((n, x) => n + x.arrange, 0);
        const pickup = channelCounts.reduce((n, x) => n + x.pickup, 0);
        return { total: arrange + pickup, arrange, pickup };
      })()
    : counts(orders);
  // Siap Diambil: orders and Kilat bookings awaiting the courier.
  const toPickup = total.pickup + kilat.pickup;
  // Active orders: to arrange (Pesanan) + awaiting pickup (Siap Diambil) + Kilat to arrange.
  const activeCount = total.arrange + toPickup + kilat.arrange;
  const hasKilat = marketplaces.some((m) => m.key === SHOPEE);

  return (
    <>
      <div className="-mx-3.5 flex snap-x scroll-px-3.5 gap-2 overflow-x-auto px-3.5 pb-0.5 [scrollbar-width:none] sm:hidden [&::-webkit-scrollbar]:hidden">
        <Chip
          active={!active}
          onClick={() => onSelect(null)}
          icon={<ClipboardList className={cn("h-5 w-5", activeCount > 0 ? "text-[#FF3B30]" : "text-[#007AFF]")} />}
          label={tr("shipping.kpiActive")}
          total={activeCount}
          arrange={total.arrange}
          pickup={toPickup}
          kilat={hasKilat ? kilat.arrange : undefined}
          urgent={activeCount > 0}
        />
        {marketplaces.map((m) => {
          const on = !!active && norm(active.name) === m.key;
          return (
            <Chip
              key={m.key}
              active={on}
              onClick={() => onSelect(on ? null : { name: m.name, code: m.code })}
              icon={<ChannelBadge channel={m.name} className="h-6 w-6 rounded-md" />}
              label={m.name}
              total={m.total}
              arrange={m.arrange}
              pickup={m.pickup}
              kilat={m.kilat}
            />
          );
        })}
      </div>
    <div className="hidden grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-3.5 sm:grid">
      <CardButton active={!active} onClick={() => onSelect(null)} title={tr("shipping.cardAllChannels")}>
        <EnterpriseKpiCard
          label={tr("shipping.kpiActive")}
          value={formatNumber(activeCount)}
          subtext={splitText(tr, total.arrange, toPickup, hasKilat ? kilat.arrange : undefined)}
          icon={<ClipboardList className="h-4 w-4" />}
          tone={activeCount > 0 ? "red" : "blue"}
        />
      </CardButton>
      {marketplaces.map((m) => {
        const on = !!active && norm(active.name) === m.key;
        return (
          <CardButton
            key={m.key}
            active={on}
            onClick={() => onSelect(on ? null : { name: m.name, code: m.code })}
            title={`${tr("shipping.cardFilterChannel", { channel: m.name })} · ${tr("shipping.kpiAccounts", { count: m.accounts })}`}
          >
            <EnterpriseKpiCard
              label={m.name}
              value={formatNumber(m.total)}
              subtext={splitText(tr, m.arrange, m.pickup, m.kilat)}
              icon={<ChannelBadge channel={m.name} className="h-5 w-5 rounded" />}
              tone="default"
            />
          </CardButton>
        );
      })}
      {accounts.isSuccess && marketplaces.length === 0 && <EnterpriseKpiCard label={tr("shipping.kpiNoMarketplace")} value="—" tone="default" />}
    </div>
    </>
  );
}
