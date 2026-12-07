"use client";

import { Plus, ShieldCheck } from "lucide-react";
import { useState } from "react";
import {
  DetailDrawer,
  EnterpriseDataTable,
  EnterpriseKpiCard,
  EnterprisePageHeader,
  EnterpriseStatusBadge,
  type TableColumn,
} from "@/components/enterprise/enterprise-ui";
import { ChannelBadge } from "@/components/ui/marketplace-icons";

type PolicyRule = {
  id: string;
  ruleName: string;
  scope: string;
  channel: string;
  strategy: string;
  priority: number;
  safetyBuffer: string;
  autoReallocate: boolean;
  status: "ACTIVE" | "PAUSED";
};

const INITIAL_POLICIES: PolicyRule[] = [];

export default function ChannelAllocationRulesPage() {
  const [rules, setRules] = useState<PolicyRule[]>(INITIAL_POLICIES);
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [scope, setScope] = useState("Global All SKUs");
  const [channel, setChannel] = useState("Tokopedia");
  const [strategy, setStrategy] = useState("Percentage 25% + Auto-Reallocate");

  const columns: TableColumn<PolicyRule>[] = [
    {
      key: "ruleName",
      header: "Policy Name & Scope",
      sortValue: (r) => r.ruleName,
      csvValue: (r) => `${r.ruleName} (${r.scope})`,
      render: (r) => (
        <div>
          <p className="font-bold text-[#0F172A]">{r.ruleName}</p>
          <p className="text-[11.5px] text-[#64748B]">{r.scope}</p>
        </div>
      ),
    },
    {
      key: "channel",
      header: "Target Channel",
      sortValue: (r) => r.channel,
      csvValue: (r) => r.channel,
      render: (r) => (
        <span className="inline-flex items-center gap-2 font-semibold">
          <ChannelBadge channel={r.channel} className="h-5 w-5 rounded-[5px]" />
          <span>{r.channel}</span>
        </span>
      ),
    },
    {
      key: "strategy",
      header: "Allocation Strategy",
      csvValue: (r) => r.strategy,
      render: (r) => <span className="font-medium text-[#334155]">{r.strategy}</span>,
    },
    {
      key: "priority",
      header: "Priority",
      align: "center",
      sortValue: (r) => r.priority,
      csvValue: (r) => r.priority,
      render: (r) => <span className="rounded-md bg-[#E6F2FF] px-2 py-0.5 font-bold text-[#007AFF]">P{r.priority}</span>,
    },
    {
      key: "safetyBuffer",
      header: "Safety & Buffer",
      csvValue: (r) => r.safetyBuffer,
      render: (r) => <span className="text-[12.5px] text-[#475569]">{r.safetyBuffer}</span>,
    },
    {
      key: "status",
      header: "Status",
      sortValue: (r) => r.status,
      csvValue: (r) => r.status,
      render: (r) => <EnterpriseStatusBadge status={r.status} />,
    },
  ];

  return (
    <div className="space-y-5">
      <EnterprisePageHeader
        category="CHANNEL MANAGEMENT · POLICY ENGINE"
        title="Channel Allocation Rules"
        description=" Kebijakan alokasi otomatis tingkat Kategori, Gudang, dan Channel untuk mencegah overselling saat lonjakan trafik kampanye."
        actions={
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 text-[12.5px] font-semibold text-white hover:bg-[#0062CC]"
          >
            <Plus className="h-4 w-4" />
            <span>Create Policy Rule</span>
          </button>
        }
      />

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        <EnterpriseKpiCard label="Active Rule Policies" value={String(rules.length)} icon={<ShieldCheck className="h-4 w-4" />} />
        <EnterpriseKpiCard label="Auto-Reallocation" value="Active (Real-time)" tone="emerald" />
        <EnterpriseKpiCard label="Low-Stock Cutoff Guard" value="< 10 Units" subtext="Fokus ke Priority 1 channel" />
        <EnterpriseKpiCard label="Paused Policies" value={String(rules.filter((r) => r.status === "PAUSED").length)} />
      </div>

      <EnterpriseDataTable
        data={rules}
        columns={columns}
        getRowId={(r) => r.id}
        searchMatcher={(r, q) => r.ruleName.toLowerCase().includes(q) || r.channel.toLowerCase().includes(q)}
        exportFilename="sentrix-channel-rules.csv"
      />

      <DetailDrawer open={open} onClose={() => setOpen(false)} title="Create Channel Allocation Policy">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!name.trim()) return;
            setRules((prev) => [
              {
                id: `pr-${Date.now()}`,
                ruleName: name.trim(),
                scope,
                channel,
                strategy,
                priority: 2,
                safetyBuffer: "Safety 30",
                autoReallocate: true,
                status: "ACTIVE",
              },
              ...prev,
            ]);
            setName("");
            setOpen(false);
          }}
          className="space-y-4"
        >
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Nama Kebijakan *</label>
            <input
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Payday Sale Tokopedia Priority"
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Scope (Kategori / Gudang)</label>
            <input
              value={scope}
              onChange={(e) => setScope(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Channel</label>
            <select
              value={channel}
              onChange={(e) => setChannel(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] bg-white px-3 text-[13px]"
            >
              <option value="Shopee">Shopee</option>
              <option value="Tokopedia">Tokopedia</option>
              <option value="TikTok Shop">TikTok Shop</option>
              <option value="Lazada">Lazada</option>
              <option value="Loopa Store">Loopa Store</option>
              <option value="Shopify">Shopify</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[12px] font-semibold">Strategi Alokasi</label>
            <input
              value={strategy}
              onChange={(e) => setStrategy(e.target.value)}
              className="h-10 w-full rounded-xl border border-[#CBD5E1] px-3 text-[13px]"
            />
          </div>
          <button
            type="submit"
            className="h-10 w-full rounded-xl bg-[#007AFF] font-semibold text-white hover:bg-[#0062CC]"
          >
            Aktifkan Kebijakan
          </button>
        </form>
      </DetailDrawer>
    </div>
  );
}
