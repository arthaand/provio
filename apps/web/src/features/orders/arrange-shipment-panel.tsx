"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import { CheckCircle2, Loader2, Truck } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { api, ApiError } from "@/lib/api/client";
import { useLocale } from "@/lib/i18n";

type Slot = { id: string; date: string; text: string; recommended: boolean };
type Address = { id: number; label: string; default: boolean; pickup_address: boolean; slots: Slot[] };
type Branch = { id: number; label: string };
type ShippingOptions = {
  pickup: boolean;
  dropoff: boolean;
  pickup_fields: string[];
  dropoff_fields: string[];
  addresses: Address[];
  branches: Branch[];
};
export type ArrangedShipment = { order_id: string; order_sn: string; ok: boolean; method?: string; detail: string };
export type ArrangeShipmentsResult = { results: ArrangedShipment[]; missing: number };

function errorText(err: unknown): string {
  return err instanceof ApiError ? err.message : String(err);
}

function slotLabel(s: Slot, locale: string): string {
  const d = new Date(s.date);
  const day = Number.isNaN(d.getTime())
    ? ""
    : new Intl.DateTimeFormat(locale === "en" ? "en-GB" : "id-ID", {
        weekday: "short",
        day: "2-digit",
        month: "short",
        timeZone: "Asia/Jakarta",
      }).format(d);
  return [day, s.text].filter(Boolean).join(" · ");
}

function defaultAddress(list: Address[]): Address | undefined {
  return list.find((a) => a.pickup_address) ?? list.find((a) => a.default) ?? list[0];
}

function defaultSlot(a?: Address): Slot | undefined {
  return a?.slots.find((s) => s.recommended) ?? a?.slots[0];
}

/**
 * Arranges the Shopee shipment (pickup or drop-off) of one order. The options
 * come from Shopee; the request changes the order there, so it runs only on
 * the explicit confirm click.
 */
export function ArrangeShipmentPanel({ orderId, onArranged }: { orderId: string; onArranged: (r: ArrangedShipment) => void }) {
  const { tr, locale } = useLocale();
  const options = useQuery({
    queryKey: ["shipping-options", orderId],
    queryFn: () => api<ShippingOptions>(`/orders/${orderId}/shipping-options`),
    retry: false,
    staleTime: 60_000,
    refetchOnWindowFocus: false,
  });
  const data = options.data;
  const [method, setMethod] = useState<"PICKUP" | "DROPOFF">("PICKUP");
  const [addressId, setAddressId] = useState<number>(0);
  const [slotId, setSlotId] = useState("");
  const [branchId, setBranchId] = useState<number>(0);
  const [sender, setSender] = useState("");

  // Defaults once the options arrive: pickup when offered, main pickup
  // address, Shopee's recommended slot.
  useEffect(() => {
    if (!data) return;
    setMethod(data.pickup ? "PICKUP" : "DROPOFF");
    const a = defaultAddress(data.addresses);
    setAddressId(a?.id ?? 0);
    setSlotId(defaultSlot(a)?.id ?? "");
    setBranchId(data.branches[0]?.id ?? 0);
  }, [data]);

  const address = useMemo(() => data?.addresses.find((a) => a.id === addressId), [data, addressId]);
  const needsBranch = !!data?.dropoff_fields.includes("branch_id");
  const needsSender = !!data?.dropoff_fields.includes("sender_real_name");

  const arrange = useMutation({
    mutationFn: () =>
      api<ArrangeShipmentsResult>("/orders/arrange-shipment", {
        method: "POST",
        body: {
          order_ids: [orderId],
          method,
          address_id: method === "PICKUP" ? addressId : undefined,
          pickup_time_id: method === "PICKUP" ? slotId : undefined,
          branch_id: method === "DROPOFF" && needsBranch ? branchId : undefined,
          sender_name: method === "DROPOFF" && needsSender ? sender.trim() : undefined,
        },
      }),
    onSuccess: (res) => {
      const r = res.results[0];
      if (r) onArranged(r);
    },
  });
  const result = arrange.data?.results[0];

  const canSubmit =
    !!data &&
    !arrange.isPending &&
    !result?.ok &&
    (method === "PICKUP"
      ? data.pickup && addressId > 0 && (slotId !== "" || !data.pickup_fields.includes("pickup_time_id"))
      : data.dropoff && (!needsBranch || branchId > 0) && (!needsSender || sender.trim() !== ""));

  const field = "w-full rounded-lg border border-[#DCE3EE] bg-white px-2.5 py-1.5 text-[12.5px] text-[#0F172A]";

  return (
    <div className="space-y-3 rounded-xl border border-[#FDBA74] bg-[#FFF7ED] p-3.5 text-[12.5px]">
      <p className="flex items-center gap-1.5 font-bold text-[#9A3412]">
        <Truck className="h-4 w-4" />
        {tr("shipping.arrangeTitle")}
      </p>
      <p className="text-[#9A3412]">{tr("shipping.arrangeIntro")}</p>

      {options.isLoading ? (
        <p className="flex items-center gap-1.5 text-[#475569]">
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
          {tr("shipping.arrangeLoading")}
        </p>
      ) : options.isError ? (
        <p className="text-[#B91C1C]">
          {tr("shipping.arrangeUnavailable")} {errorText(options.error)}
        </p>
      ) : data ? (
        <div className="space-y-2.5">
          <div className="flex flex-wrap gap-2">
            {(["PICKUP", "DROPOFF"] as const).map((m) => {
              const offered = m === "PICKUP" ? data.pickup : data.dropoff;
              return (
                <label
                  key={m}
                  className={`flex cursor-pointer items-center gap-1.5 rounded-lg border px-2.5 py-1.5 ${
                    method === m ? "border-[#EA580C] bg-white font-semibold" : "border-[#FED7AA]"
                  } ${offered ? "" : "cursor-not-allowed opacity-50"}`}
                >
                  <input type="radio" name={`method-${orderId}`} disabled={!offered} checked={method === m} onChange={() => setMethod(m)} />
                  {m === "PICKUP" ? tr("shipping.methodPickup") : tr("shipping.methodDropoff")}
                </label>
              );
            })}
          </div>

          {method === "PICKUP" ? (
            <div className="grid gap-2 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-[11.5px] font-semibold text-[#475569]">{tr("shipping.pickupAddress")}</span>
                <select
                  className={field}
                  value={addressId}
                  onChange={(e) => {
                    const id = Number(e.target.value);
                    setAddressId(id);
                    setSlotId(defaultSlot(data.addresses.find((a) => a.id === id))?.id ?? "");
                  }}
                >
                  {data.addresses.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="space-y-1">
                <span className="text-[11.5px] font-semibold text-[#475569]">{tr("shipping.pickupSlot")}</span>
                {address && address.slots.length > 0 ? (
                  <select className={field} value={slotId} onChange={(e) => setSlotId(e.target.value)}>
                    {address.slots.map((s) => (
                      <option key={s.id} value={s.id}>
                        {slotLabel(s, locale)}
                        {s.recommended ? ` (${tr("shipping.recommended")})` : ""}
                      </option>
                    ))}
                  </select>
                ) : (
                  <p className="py-1.5 text-[#B45309]">{tr("shipping.noSlots")}</p>
                )}
              </label>
            </div>
          ) : (
            <div className="grid gap-2 sm:grid-cols-2">
              {needsBranch && (
                <label className="space-y-1">
                  <span className="text-[11.5px] font-semibold text-[#475569]">{tr("shipping.dropoffBranch")}</span>
                  <select className={field} value={branchId} onChange={(e) => setBranchId(Number(e.target.value))}>
                    {data.branches.map((b) => (
                      <option key={b.id} value={b.id}>
                        {b.label}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              {needsSender && (
                <label className="space-y-1">
                  <span className="text-[11.5px] font-semibold text-[#475569]">{tr("shipping.senderName")}</span>
                  <input className={field} value={sender} onChange={(e) => setSender(e.target.value)} maxLength={80} />
                </label>
              )}
            </div>
          )}

          {result ? (
            <p className={result.ok ? "flex items-center gap-1.5 font-semibold text-[#166534]" : "text-[#B91C1C]"}>
              {result.ok && <CheckCircle2 className="h-4 w-4" />}
              {result.ok ? tr("shipping.arrangedOk", { detail: result.detail }) : tr("shipping.arrangedFail", { detail: result.detail })}
            </p>
          ) : arrange.isError ? (
            <p className="text-[#B91C1C]">{tr("shipping.arrangedFail", { detail: errorText(arrange.error) })}</p>
          ) : null}

          {!result?.ok && (
            <button
              type="button"
              disabled={!canSubmit}
              onClick={() => arrange.mutate()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[#EA580C] px-3 py-1.5 font-semibold text-white hover:bg-[#C2410C] disabled:opacity-50"
            >
              {arrange.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Truck className="h-3.5 w-3.5" />}
              {arrange.isPending ? tr("shipping.arranging") : tr("shipping.arrangeConfirm")}
            </button>
          )}
        </div>
      ) : null}
    </div>
  );
}
