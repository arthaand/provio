"use client";

import { useQuery } from "@tanstack/react-query";
import { Truck } from "lucide-react";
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

function counts(orders: OrderLike[]) {
  const arrange = orders.filter((o) => inStatusTab(o, "TO_ARRANGE")).length;
  const pickup = orders.filter((o) => inStatusTab(o, "TO_PICKUP")).length;
  return { total: arrange + pickup, arrange, pickup };
}

/**
 * Orders to ship (to arrange + awaiting pickup) in total and per connected
 * marketplace. All dates of the selected store count: a shipment from last
 * week is still due.
 */
export function ReadyToShipCards({
  orders,
  channelCounts,
  active,
  onSelect,
}: {
  orders: OrderLike[];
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
    return [...byKey.entries()].map(([key, m]) => ({ ...m, ...countsOf(key, m.code), key }));
  }, [accounts.data, orders, channelCounts]);

  const total = channelCounts
    ? (() => {
        const arrange = channelCounts.reduce((n, x) => n + x.arrange, 0);
        const pickup = channelCounts.reduce((n, x) => n + x.pickup, 0);
        return { total: arrange + pickup, arrange, pickup };
      })()
    : counts(orders);

  return (
    <div className="-mx-3.5 flex snap-x scroll-px-3.5 gap-3 overflow-x-auto px-3.5 pt-1 pb-1.5 [scrollbar-width:none] sm:mx-0 sm:pt-0 sm:grid sm:grid-cols-[repeat(auto-fill,minmax(200px,1fr))] sm:gap-3.5 sm:overflow-visible sm:px-0 sm:pb-0 [&::-webkit-scrollbar]:hidden [&>*]:min-w-[170px] [&>*]:snap-start sm:[&>*]:min-w-0">
      <CardButton active={!active} onClick={() => onSelect(null)} title={tr("shipping.cardAllChannels")}>
        <EnterpriseKpiCard
          label={tr("shipping.kpiToShip")}
          value={formatNumber(total.total)}
          subtext={tr("shipping.kpiToShipSub", { arrange: formatNumber(total.arrange), pickup: formatNumber(total.pickup) })}
          icon={<Truck className="h-4 w-4" />}
          tone={total.total > 0 ? "red" : "blue"}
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
              subtext={tr("shipping.kpiToShipSub", { arrange: formatNumber(m.arrange), pickup: formatNumber(m.pickup) })}
              icon={<ChannelBadge channel={m.name} className="h-5 w-5 rounded" />}
              tone="default"
            />
          </CardButton>
        );
      })}
      {accounts.isSuccess && marketplaces.length === 0 && <EnterpriseKpiCard label={tr("shipping.kpiNoMarketplace")} value="—" tone="default" />}
    </div>
  );
}
