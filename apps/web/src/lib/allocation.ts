// Client-side preview of the allocation rules. It mirrors
// services/api/internal/domain/allocation so the merchant sees the effect before
// saving. The API recomputes and is authoritative.

import type { AllocationRule } from "@/lib/api/types";

export type Preview =
  | { ok: true; allocatable: number; allocations: Record<string, number>; total: number; unallocated: number }
  | { ok: false; allocatable: number; error: string };

export function allocatable(physical: number, reserved: number, safety: number): number {
  return Math.max(0, physical - reserved - safety);
}

export function previewAllocation(
  snap: { physical: number; reserved: number; safety_stock: number },
  rules: AllocationRule[],
): Preview {
  const avail = allocatable(snap.physical, snap.reserved, snap.safety_stock);
  const allocations: Record<string, number> = {};
  let total = 0;
  for (const r of rules) {
    if (!Number.isFinite(r.value) || r.value < 0) return { ok: false, allocatable: avail, error: "Nilai alokasi tidak valid" };
    let amount = r.mode === "PERCENT" ? Math.floor((avail * r.value) / 100) : r.value;
    if (r.max !== null && amount > r.max) amount = r.max;
    if (amount < r.min) {
      return { ok: false, allocatable: avail, error: `Kanal mendapat ${amount}, di bawah minimum ${r.min}` };
    }
    allocations[r.integration_store_id] = amount;
    total += amount;
  }
  if (total > avail) {
    return { ok: false, allocatable: avail, error: `Total alokasi ${total} melebihi stok yang dapat dialokasikan ${avail}` };
  }
  return { ok: true, allocatable: avail, allocations, total, unallocated: avail - total };
}
