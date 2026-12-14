"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api/client";

// Settings > Approval: whether each module's documents need approval, whether
// the approver must be another user, and (purchase orders) from which total.

export type ApprovalModule = "PURCHASE_ORDER" | "STOCK_OPNAME" | "STOCK_ADJUSTMENT" | "RECONCILIATION";

export type ApprovalPolicy = {
  module: ApprovalModule;
  enabled: boolean;
  separate_approver: boolean;
  threshold: number;
  custom: boolean;
  updated_by: string;
  updated_at: string | null;
};

export const approvalKeys = { all: ["settings", "approvals"] as const };

/** Built-in workflow, used until the policies are loaded. */
export const DEFAULT_POLICIES: Record<ApprovalModule, ApprovalPolicy> = {
  PURCHASE_ORDER: { module: "PURCHASE_ORDER", enabled: true, separate_approver: true, threshold: 0, custom: false, updated_by: "", updated_at: null },
  STOCK_OPNAME: { module: "STOCK_OPNAME", enabled: true, separate_approver: false, threshold: 0, custom: false, updated_by: "", updated_at: null },
  STOCK_ADJUSTMENT: { module: "STOCK_ADJUSTMENT", enabled: true, separate_approver: false, threshold: 0, custom: false, updated_by: "", updated_at: null },
  RECONCILIATION: { module: "RECONCILIATION", enabled: true, separate_approver: true, threshold: 0, custom: false, updated_by: "", updated_at: null },
};

export function useApprovalPolicies() {
  return useQuery({
    queryKey: approvalKeys.all,
    queryFn: () => api<{ items: ApprovalPolicy[] }>("/settings/approvals"),
    select: (d) => d.items,
    staleTime: 60_000,
  });
}

/** The policy of one module (the built-in one while loading). */
export function useApprovalPolicy(module: ApprovalModule): ApprovalPolicy {
  const q = useApprovalPolicies();
  return q.data?.find((p) => p.module === module) ?? DEFAULT_POLICIES[module];
}

/** Whether a document of this amount waits for approval. */
export function approvalRequired(p: ApprovalPolicy, amount = 0): boolean {
  return p.enabled && (p.threshold <= 0 || amount >= p.threshold);
}

export function saveApprovalPolicy(p: Pick<ApprovalPolicy, "module" | "enabled" | "separate_approver" | "threshold">) {
  return api<ApprovalPolicy>(`/settings/approvals/${p.module}`, {
    method: "PUT",
    body: { enabled: p.enabled, separate_approver: p.separate_approver, threshold: p.threshold },
  });
}
