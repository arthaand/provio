"use client";

import { useIsFetching } from "@tanstack/react-query";
import {
  Undo2,
  AlertTriangle,
  ArchiveX,
  ArrowLeftRight,
  BarChart3,
  Bell,
  Boxes,
  Calculator,
  Check,
  ChevronDown,
  ClipboardCheck,
  ClipboardList,
  Coins,
  FileBarChart2,
  FileSpreadsheet,
  Flame,
  GitMerge,
  History,
  KeyRound,
  LayoutDashboard,
  LogOut,
  Mail,
  MapPin,
  Maximize2,
  Menu,
  Minimize2,
  Minus,
  Package,
  PackageCheck,
  PackageSearch,
  Plug,
  RefreshCw,
  Scale,
  ScrollText,
  Settings,
  ShieldCheck,
  ShoppingBag,
  SlidersHorizontal,
  Sparkles,
  Store,
  TrendingUp,
  Truck,
  UserCircle,
  Users,
  Warehouse,
  X,
  LineChart,
  Trophy,
  Tags,
  Gauge,
  MapPinned,
  Timer,
  Megaphone,
  Target,
  Percent,
  Wallet,
  Layers,
  Grid3x3,
  ShieldAlert,
  PackageX,
  TrendingDown,
  Repeat,
  Hourglass,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { DashboardPeriodProvider } from "@/components/layout/dashboard-period";
import { PRODUCTS, ProductTile } from "@/components/brand/provio";
import { useQueryClient } from "@tanstack/react-query";
import { clearTenantBrowserCache } from "@/app/providers";
import { api } from "@/lib/api/client";
import type { Permission, ProvioModuleCode } from "@/lib/api/types";
import { useCan, useSession } from "@/lib/auth/session";
import { PurchaseProvider } from "@/lib/enterprise/purchase-store";
import { SellerStoreProvider, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

type NavItem = {
  href: string;
  label: string;
  icon: LucideIcon;
  permission: Permission;
  /** Active only on this exact path (overview pages whose children have their own items). */
  exact?: boolean;
  /** Optional status pill (e.g. "Preview") rendered in the sidebar. */
  badge?: string;
};

type NavSection = {
  id: string;
  title: string;
  items: NavItem[];
};

const SECTIONS: NavSection[] = [
  {
    id: "commerce-sales",
    title: "SALES & ORDERS",
    items: [
      { href: "/commerce", label: "Commerce Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/orders", label: "Marketplace & Unified Orders", icon: ClipboardList, permission: "inventory:read" },
      { href: "/commerce/pos", label: "Mode Kasir Cepat (Mini POS)", icon: Calculator, permission: "inventory:read" },
      { href: "/commerce/offline-orders", label: "Pesanan Manual & Offline", icon: FileSpreadsheet, permission: "inventory:read" },
      { href: "/returns", label: "Order Returns", icon: Undo2, permission: "inventory:read" },
    ],
  },
  {
    id: "commerce-channels",
    title: "SENTRIX OMNICHANNEL",
    items: [
      { href: "/stores", label: "Seller Stores", icon: Store, permission: "integrations:read" },
      { href: "/integrations", label: "Marketplace Integration", icon: Plug, permission: "integrations:read" },
      { href: "/channel-rules", label: "Channel Allocation Rules", icon: ShieldCheck, permission: "inventory:read" },
    ],
  },
  {
    id: "synchub",
    title: "PRODUCT & INVENTORY SYNC",
    items: [
      { href: "/sync/dashboard", label: "Sync Dashboard", icon: LayoutDashboard, permission: "sync:read" },
      { href: "/sync/products", label: "Product Synchronization", icon: RefreshCw, permission: "catalog:read" },
      { href: "/sync/inventory", label: "Inventory Synchronization", icon: Boxes, permission: "inventory:read" },
      { href: "/sync/sku-mapping", label: "SKU Mapping", icon: GitMerge, permission: "mappings:read" },
      { href: "/sync/history", label: "Sync History", icon: History, permission: "sync:read" },
      { href: "/sync/settings", label: "Sync Settings", icon: SlidersHorizontal, permission: "sync:read" },
    ],
  },
  {
    id: "inventory",
    title: "INVENTORY",
    items: [
      { href: "/dashboard", label: "Inventory Overview", icon: LayoutDashboard, permission: "integrations:read" },
      { href: "/products", label: "Master SKU", icon: Package, permission: "catalog:read" },
      { href: "/inventory", label: "Stock Management", icon: Boxes, permission: "inventory:read" },
      { href: "/allocation", label: "Stock Allocation", icon: SlidersHorizontal, permission: "inventory:read" },
      { href: "/reservations", label: "Stock Reservation", icon: ClipboardList, permission: "inventory:read" },
      { href: "/ledger", label: "Stock Movement", icon: History, permission: "inventory:read" },
      { href: "/stock-adjustment", label: "Stock Adjustment", icon: ClipboardCheck, permission: "inventory:read" },
      { href: "/reconciliation", label: "Stock Reconciliation", icon: Scale, permission: "reconciliation:read" },
      { href: "/stock-opname", label: "Stock Opname", icon: PackageSearch, permission: "inventory:read" },
    ],
  },
  {
    id: "purchase",
    title: "PURCHASE MANAGEMENT",
    items: [
      { href: "/purchase", label: "Purchase Overview", icon: ShoppingBag, permission: "inventory:read" },
      { href: "/purchase/suppliers", label: "Supplier", icon: Users, permission: "catalog:read" },
      { href: "/purchase/orders", label: "Purchase Orders", icon: ClipboardList, permission: "inventory:read" },
      { href: "/purchase/receiving", label: "Goods Receiving", icon: Truck, permission: "inventory:read" },
      { href: "/purchase/cost", label: "Cost of Goods (HPP)", icon: Calculator, permission: "inventory:read" },
      { href: "/purchase/reports", label: "Purchase Reports", icon: FileSpreadsheet, permission: "inventory:read" },
    ],
  },
  {
    id: "warehouse",
    title: "WAREHOUSE",
    items: [
      { href: "/warehouses", label: "Warehouse Management", icon: Warehouse, permission: "catalog:read" },
      { href: "/warehouse-locations", label: "Warehouse Locations", icon: MapPin, permission: "catalog:read", badge: "Preview" },
      { href: "/stock-transfer", label: "Stock Transfer", icon: ArrowLeftRight, permission: "inventory:read" },
      { href: "/receiving-putaway", label: "Receiving & Putaway", icon: PackageCheck, permission: "inventory:read", badge: "Preview" },
      { href: "/picking-packing", label: "Picking & Packing", icon: Store, permission: "inventory:read", badge: "Preview" },
      { href: "/fulfillment", label: "Fulfillment & Routing", icon: Truck, permission: "inventory:read", badge: "Preview" },
    ],
  },
  // PROViO Insight modules moved from the PROViO platform (pages under /insight).
  {
    id: "insight-data",
    title: "PROVIO INSIGHT",
    items: [
      { href: "/insight", label: "Performance Dashboard", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/insight/revenue-profit", label: "Revenue & Profit Analytics", icon: TrendingUp, permission: "integrations:read" },
      { href: "/insight/heatmap", label: "Heat Map", icon: Flame, permission: "integrations:read" },
      { href: "/consolidated", label: "Consolidated Analytics", icon: BarChart3, permission: "integrations:read" },
      { href: "/reports/channels", label: "Channel Performance", icon: BarChart3, permission: "integrations:read" },
    ],
  },
  {
    id: "profitos",
    title: "PROVIO PROFITOS",
    items: [
      { href: "/insight/profitos", label: "ProfitOS Overview", icon: Wallet, permission: "integrations:read", exact: true },
      { href: "/insight/profitos/ringkasan", label: "Executive Report", icon: FileBarChart2, permission: "integrations:read" },
      { href: "/insight/profitos/performance", label: "Product Profitability", icon: Coins, permission: "integrations:read" },
      { href: "/insight/profitos/clustering", label: "Performance Segmentation", icon: Layers, permission: "integrations:read" },
      { href: "/insight/profitos/portfolio", label: "Product Portfolio", icon: Grid3x3, permission: "integrations:read" },
    ],
  },
  {
    id: "salespro",
    title: "PROVIO SALESPRO",
    items: [
      { href: "/insight/salespro", label: "SalesPro Overview", icon: LineChart, permission: "integrations:read", exact: true },
      { href: "/insight/salespro/sku-velocity", label: "SKU Velocity", icon: TrendingUp, permission: "integrations:read" },
      { href: "/insight/salespro/terlaris-variasi", label: "Best-Selling Variants", icon: Trophy, permission: "integrations:read" },
      { href: "/insight/salespro/range-harga", label: "Price Distribution", icon: Tags, permission: "integrations:read" },
      { href: "/insight/salespro/sku-performance", label: "SKU Performance", icon: BarChart3, permission: "integrations:read" },
    ],
  },
  {
    id: "opscore",
    title: "PROVIO OPSCORE",
    items: [
      { href: "/insight/opscore", label: "OpsCore Overview", icon: Gauge, permission: "integrations:read", exact: true },
      { href: "/insight/opscore/sla-risk", label: "SLA Risk Alerts", icon: AlertTriangle, permission: "integrations:read" },
      { href: "/insight/opscore/returns", label: "City Return Rate", icon: MapPinned, permission: "integrations:read" },
      { href: "/insight/opscore/processing", label: "Processing Time", icon: Timer, permission: "integrations:read" },
    ],
  },
  {
    id: "adengine",
    title: "PROVIO ADENGINE",
    items: [
      { href: "/growth/adengine", label: "AdEngine Overview", icon: Megaphone, permission: "integrations:read", exact: true },
      { href: "/growth/adengine/funnel", label: "Marketing Funnel", icon: Target, permission: "integrations:read" },
      { href: "/growth/adengine/cost-per-sale", label: "Cost per Sale", icon: Percent, permission: "integrations:read" },
      { href: "/growth/ad-cost", label: "Ad Cost", icon: Coins, permission: "integrations:read" },
    ],
  },
  {
    id: "riskguard",
    title: "PROVIO RISKGUARD",
    items: [
      { href: "/insight/riskguard", label: "RiskGuard Overview", icon: ShieldAlert, permission: "integrations:read", exact: true },
      { href: "/insight/riskguard/returns", label: "Product Return Risk", icon: PackageX, permission: "integrations:read" },
      { href: "/insight/riskguard/cities", label: "City Risk Analysis", icon: MapPinned, permission: "integrations:read" },
      { href: "/insight/riskguard/sales-trend", label: "Sales Trend Risk", icon: TrendingDown, permission: "integrations:read" },
      { href: "/insight/riskguard/revenue-drop", label: "Revenue Drop Risk", icon: TrendingDown, permission: "integrations:read" },
      { href: "/insight/riskguard/days-clustering", label: "Sales Cycle Segmentation", icon: Repeat, permission: "integrations:read" },
    ],
  },
  {
    id: "demand-engine",
    title: "DEMAND ENGINE",
    items: [
      { href: "/demand", label: "Demand Overview", icon: LayoutDashboard, permission: "inventory:read", exact: true },
      { href: "/demand/intelligence", label: "Demand Intelligence", icon: Layers, permission: "inventory:read" },
      { href: "/demand/organic-velocity", label: "Organic Sales Velocity", icon: TrendingUp, permission: "inventory:read" },
      { href: "/demand/paid-velocity", label: "Paid Ads Sales Velocity", icon: Megaphone, permission: "inventory:read" },
      { href: "/demand/forecast", label: "Total Demand Forecast", icon: Sparkles, permission: "inventory:read" },
      { href: "/demand/stock-coverage", label: "Stock Coverage", icon: Hourglass, permission: "inventory:read" },
      { href: "/demand/stockout-prediction", label: "Stockout Prediction", icon: AlertTriangle, permission: "inventory:read" },
      { href: "/demand/reorder-point", label: "Reorder Point", icon: Repeat, permission: "inventory:read" },
      { href: "/demand/safety-stock", label: "Safety Stock", icon: ShieldCheck, permission: "inventory:read" },
      { href: "/demand/accuracy", label: "Forecast Accuracy", icon: Target, permission: "inventory:read" },
      { href: "/intelligence/dead-stock", label: "Dead Stock Analysis", icon: ArchiveX, permission: "inventory:read" },
      { href: "/insight/riskguard/dead-stock", label: "Dead Stock Risk", icon: Hourglass, permission: "integrations:read" },
      { href: "/intelligence/valuation", label: "Inventory Valuation", icon: Calculator, permission: "inventory:read" },
      { href: "/intelligence/profitability", label: "Inventory Profitability", icon: Coins, permission: "inventory:read" },
      { href: "/demand/settings", label: "Demand Settings", icon: SlidersHorizontal, permission: "inventory:read" },
    ],
  },
  {
    id: "growth-ads",
    title: "MARKETING · ADS AUTOMATION",
    items: [
      { href: "/growth", label: "Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/growth/shopee-ads", label: "Shopee Ads", icon: Megaphone, permission: "integrations:read" },
      { href: "/growth/recommendations", label: "AI Recommendations", icon: Sparkles, permission: "integrations:read" },
      { href: "/growth/profit-optimization", label: "Profit Optimization", icon: TrendingUp, permission: "integrations:read" },
      { href: "/growth/approvals", label: "Approval Center", icon: ClipboardCheck, permission: "integrations:read" },
      { href: "/growth/review-tasks", label: "Campaign Recovery", icon: Target, permission: "integrations:read" },
      { href: "/growth/rules", label: "Automation Rules", icon: SlidersHorizontal, permission: "integrations:read" },
      { href: "/growth/executions", label: "Execution History", icon: History, permission: "integrations:read" },
      { href: "/growth/settings", label: "Settings", icon: Settings, permission: "integrations:read" },
    ],
  },
  {
    id: "finance-core",
    title: "FINANCE & COST MANAGEMENT",
    items: [
      { href: "/finance", label: "Finance Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/finance/settlements", label: "Escrow & Settlements", icon: Wallet, permission: "integrations:read" },
      { href: "/finance/costs", label: "Cost Management", icon: Calculator, permission: "integrations:read" },
      { href: "/finance/expenses", label: "Expense Ledger", icon: FileSpreadsheet, permission: "integrations:read" },
      { href: "/finance/calculator", label: "Profit Calculator", icon: Coins, permission: "integrations:read" },
    ],
  },
  {
    id: "reports",
    title: "REPORTS",
    items: [
      { href: "/reports/inventory", label: "Inventory Reports", icon: FileSpreadsheet, permission: "inventory:read" },
      { href: "/reports/movements", label: "Stock Movement Reports", icon: TrendingUp, permission: "inventory:read" },
      { href: "/reports/warehouses", label: "Warehouse Performance", icon: FileBarChart2, permission: "catalog:read" },
      { href: "/logs", label: "Audit Logs", icon: ScrollText, permission: "logs:read" },
    ],
  },
];

// Separate PROViO products share this shell. Each page belongs to exactly one of them,
// chosen by URL prefix (PROViO Sentrix owns every page no other product claims). The
// workspace therefore follows the URL, and switching workspace opens its first page.
type WorkspaceId = "sentrix" | "commerce" | "procure" | "insight" | "growth" | "finance";

type Workspace = {
  id: WorkspaceId;
  moduleCode: ProvioModuleCode;
  name: string;
  /** Second word of the brand: PROViO <product>. */
  product: string;
  subtitle: string;
  icon: LucideIcon;
  /** Sidebar sections of this workspace. */
  sections: string[];
  /** URL prefixes owned by this workspace; empty for the default workspace. */
  prefixes: string[];
};

// Overview items that must not stay highlighted on their child pages.
const EXACT_HREFS = new Set(SECTIONS.flatMap((sec) => sec.items.filter((item) => item.exact).map((item) => item.href)));

const WORKSPACES: Workspace[] = [
  {
    id: "commerce",
    moduleCode: "COMMERCE",
    name: "PROViO Commerce",
    product: "Commerce",
    subtitle: "Sentrix Omnichannel, Orders & Mini POS",
    icon: Store,
    sections: ["commerce-sales", "commerce-channels"],
    prefixes: ["/commerce", "/orders", "/returns", "/stores", "/integrations", "/channel-rules"],
  },
  {
    id: "sentrix",
    moduleCode: "SENTRIX",
    name: "PROViO Inventory",
    product: "Inventory",
    subtitle: "Central Inventory & Warehouse",
    icon: Boxes,
    sections: ["inventory", "synchub", "demand-engine", "warehouse", "reports"],
    prefixes: ["/insight/riskguard/dead-stock"],
  },
  {
    id: "procure",
    moduleCode: "PROCURE",
    name: "PROViO Procure",
    product: "Procure",
    subtitle: "Purchase Management",
    icon: ShoppingBag,
    sections: ["purchase"],
    prefixes: ["/purchase"],
  },
  {
    id: "insight",
    moduleCode: "INSIGHT",
    name: "PROViO Insight",
    product: "Insight",
    subtitle: "Business Intelligence & Analytics",
    icon: Sparkles,
    sections: ["insight-data", "profitos", "salespro", "opscore", "riskguard"],
    prefixes: ["/insight", "/consolidated", "/reports/channels"],
  },
  {
    id: "growth",
    moduleCode: "GROWTH",
    name: "PROViO Growth",
    product: "Growth",
    subtitle: "Marketing, AdEngine & Ads Automation",
    icon: Megaphone,
    sections: ["growth-ads", "adengine"],
    prefixes: ["/growth", "/insight/adengine", "/insight/ad-cost"],
  },
  {
    id: "finance",
    moduleCode: "FINANCE",
    name: "PROViO Finance",
    product: "Finance",
    subtitle: "Financial & Cost Management",
    icon: Wallet,
    sections: ["finance-core"],
    prefixes: ["/finance"],
  },
];

function workspaceFor(pathname: string): Workspace {
  const owns = (prefix: string) => pathname === prefix || pathname.startsWith(prefix + "/");
  let best: { ws: Workspace; len: number } | null = null;
  for (const ws of WORKSPACES) {
    for (const prefix of ws.prefixes) {
      if (owns(prefix) && (!best || prefix.length > best.len)) {
        best = { ws, len: prefix.length };
      }
    }
  }
  return best?.ws ?? WORKSPACES.find((ws) => ws.id === "sentrix") ?? WORKSPACES[0];
}

export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <DashboardPeriodProvider>
      <SellerStoreProvider>
        <PurchaseProvider>
          <AppShellInner>{children}</AppShellInner>
        </PurchaseProvider>
      </SellerStoreProvider>
    </DashboardPeriodProvider>
  );
}

function AppShellInner({ children }: { children: React.ReactNode }) {
  const me = useSession();
  const isFetching = useIsFetching();
  const pathname = usePathname();
  const router = useRouter();

  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [zoomed, setZoomed] = useState(false);
  const [openSections, setOpenSections] = useState<Record<string, boolean>>({
    "commerce-sales": true,
    "commerce-channels": true,
    synchub: true,
    inventory: true,
    purchase: true,
    warehouse: true,
    "insight-data": true,
    salespro: true,
    opscore: true,
    adengine: true,
    profitos: true,
    riskguard: true,
    "demand-engine": true,
    "growth-ads": true,
    "finance-core": true,
    reports: true,
  });
  const [loggingOut, setLoggingOut] = useState(false);
  const canManage = me.permissions.includes("merchant:manage");
  const allowedModules: ProvioModuleCode[] =
    canManage || !me.allowed_modules || me.allowed_modules.length === 0
      ? ["SENTRIX", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"]
      : me.allowed_modules;
  const rawWorkspace = workspaceFor(pathname);
  const permittedItems = (ws: Workspace) =>
    ws.sections
      .map((id) => SECTIONS.find((sec) => sec.id === id))
      .filter((sec): sec is NavSection => Boolean(sec))
      .flatMap((sec) => sec.items.filter((item) => me.permissions.includes(item.permission)));
  const availableWorkspaces = WORKSPACES.filter(
    (ws) => allowedModules.includes(ws.moduleCode) && permittedItems(ws).length > 0,
  );
  const isAccountGlobalRoute =
    pathname === "/profile" || pathname === "/settings" || pathname.startsWith("/settings/");
  const workspace =
    availableWorkspaces.find((ws) => ws.id === rawWorkspace.id) ??
    availableWorkspaces[0] ??
    rawWorkspace;
  const sidebarSections = workspace.sections
    .map((id) => SECTIONS.find((sec) => sec.id === id))
    .filter((sec): sec is NavSection => Boolean(sec));
  // Each workspace opens on its first menu item the user may see.
  const homeOf = (ws: Workspace) => permittedItems(ws)[0]?.href ?? "/profile";

  const isForbiddenSettingsRoute = !canManage && (pathname === "/settings" || pathname.startsWith("/settings/"));
  const isForbiddenModuleRoute =
    !isAccountGlobalRoute && !availableWorkspaces.some((ws) => ws.id === rawWorkspace.id);

  useEffect(() => {
    if (isForbiddenSettingsRoute) {
      router.replace("/profile");
      return;
    }
    if (isForbiddenModuleRoute) {
      router.replace(availableWorkspaces[0] ? homeOf(availableWorkspaces[0]) : "/profile");
    }
  }, [isForbiddenSettingsRoute, isForbiddenModuleRoute, availableWorkspaces, router]);

  const queryClient = useQueryClient();

  function chooseWorkspace(id: WorkspaceId) {
    const ws = WORKSPACES.find((w) => w.id === id) ?? WORKSPACES[0];
    if (ws.id !== workspace.id) router.push(homeOf(ws));
  }

  async function logout() {
    setLoggingOut(true);
    try {
      await api("/auth/logout", { method: "POST" });
    } finally {
      clearTenantBrowserCache();
      queryClient.clear();
      router.replace("/login");
      router.refresh();
    }
  }

  function toggleSection(id: string) {
    setOpenSections((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  function isActive(href: string) {
    if (
      href === "/insight/salespro/sku-velocity" &&
      (pathname === "/insight/salespro/moving-induk" || pathname === "/insight/salespro/moving-variasi")
    ) {
      return true;
    }
    if (
      href === "/insight/salespro/sku-performance" &&
      (pathname === "/insight/salespro/performa-induk" ||
        pathname === "/insight/salespro/performa-variasi" ||
        pathname === "/insight/salespro/performa-produk")
    ) {
      return true;
    }
    if (href === "/purchase" || EXACT_HREFS.has(href)) return pathname === href;
    return pathname === href || pathname.startsWith(href + "/");
  }

  // Toolbar title: the most specific menu item matching the current page.
  const currentItem = SECTIONS.flatMap((sec) => sec.items)
    .filter((item) => isActive(item.href))
    .sort((a, b) => b.href.length - a.href.length)[0];
  const pageTitle =
    currentItem?.label ??
    (pathname === "/settings/members" || pathname.startsWith("/settings/members/")
      ? "Manajemen Member & Hak Akses"
      : pathname === "/settings/reports"
        ? "Business Performance Summary"
      : isActive("/settings")
        ? "RBAC & Approval Settings"
        : isActive("/profile")
          ? "Profil & Ubah Password"
          : workspace.name);

  const renderSidebar = (isMobile: boolean) => {
    const compact = !isMobile && collapsed;

    return (
      <div className="flex h-full flex-col justify-between">
        <div>
          {/* Window controls (desktop only) */}
          {!isMobile && (
            <div className={cn("flex h-[38px] items-center", compact ? "justify-center" : "px-1.5")}>
              <TrafficLights
                collapsed={collapsed}
                zoomed={zoomed}
                onMinimize={() => setCollapsed((v) => !v)}
                onZoom={() => setZoomed((v) => !v)}
              />
            </div>
          )}

          {/* Brand */}
          <div className={cn("flex items-center pt-1 pb-4", compact ? "justify-center" : "px-1.5")}>
            <Link
              href={homeOf(workspace)}
              onClick={() => setMobileOpen(false)}
              className="inline-flex min-w-0 items-center gap-2.5 rounded-lg"
              title={`${workspace.name} · ${workspace.subtitle}`}
            >
              <WorkspaceMark workspace={workspace} className="h-8 w-8 shrink-0" />
              {!compact && (
                <div className="min-w-0 leading-tight">
                  <span className="block truncate text-[14px] font-semibold tracking-[-0.01em] text-[#1D1D1F]">
                    PROViO <span className="text-[#007AFF]">{workspace.product}</span>
                  </span>
                  <span className="block truncate text-[11px] text-black/45">{workspace.subtitle}</span>
                </div>
              )}
            </Link>
          </div>

          {/* Source list */}
          <nav className="space-y-3.5" aria-label="Navigasi utama">
            {sidebarSections.map((sec) => {
              const visible = sec.items.filter((item) => me.permissions.includes(item.permission));
              if (visible.length === 0) return null;
              const isOpen = openSections[sec.id] ?? true;

              return (
                <div key={sec.id}>
                  {!compact && (
                    <button
                      type="button"
                      onClick={() => toggleSection(sec.id)}
                      className="group mb-0.5 flex w-full items-center justify-between rounded-md px-2 py-0.5 text-[11px] font-semibold text-black/40 hover:text-black/60"
                    >
                      <span>{titleCase(sec.title)}</span>
                      <ChevronDown
                        className={cn(
                          "h-3 w-3 opacity-0 transition group-hover:opacity-100",
                          isOpen ? "" : "-rotate-90",
                        )}
                      />
                    </button>
                  )}

                  {(compact || isOpen) && (
                    <div className="space-y-px">
                      {visible.map((item) => {
                        const Icon = item.icon;
                        const active = isActive(item.href);
                        return (
                          <Link
                            key={item.href}
                            href={item.href}
                            title={compact ? item.label : undefined}
                            onClick={() => setMobileOpen(false)}
                            aria-current={active ? "page" : undefined}
                            className={cn(
                              "flex items-center rounded-md text-[13px] transition-colors",
                              compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                              active
                                ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                                : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
                            )}
                          >
                            <Icon className="h-[15px] w-[15px] shrink-0 text-[#007AFF]" strokeWidth={1.9} />
                            {!compact && (
                              <>
                                <span className="flex-1 truncate">{item.label}</span>
                                {item.badge && (
                                  <span className="shrink-0 rounded bg-[#FEF3C7] px-1.5 py-px text-[9.5px] font-bold uppercase tracking-wide text-[#92400E]">
                                    {item.badge}
                                  </span>
                                )}
                              </>
                            )}
                          </Link>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })}
          </nav>
        </div>

        {/* Settings / Profile + Seller account */}
        <div className="mt-6 space-y-1 border-t border-black/[0.06] pt-3">
          {canManage ? (
            <>
              <Link
                href="/settings"
                onClick={() => setMobileOpen(false)}
                title={compact ? "RBAC & Approval Settings" : undefined}
                className={cn(
                  "flex items-center rounded-md text-[13px] transition-colors",
                  compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                  pathname === "/settings"
                    ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                    : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
                )}
              >
                <Settings className="h-[15px] w-[15px] shrink-0 text-[#8E8E93]" strokeWidth={1.9} />
                {!compact && <span>RBAC & Approval Settings</span>}
              </Link>
              <Link
                href="/settings/members"
                onClick={() => setMobileOpen(false)}
                title={compact ? "Manajemen Member" : undefined}
                className={cn(
                  "flex items-center rounded-md text-[13px] transition-colors",
                  compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                  pathname === "/settings/members" || pathname.startsWith("/settings/members/")
                    ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                    : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
                )}
              >
                <Users className="h-[15px] w-[15px] shrink-0 text-[#007AFF]" strokeWidth={1.9} />
                {!compact && <span>Manajemen Member</span>}
              </Link>
              <Link
                href="/settings/reports"
                onClick={() => setMobileOpen(false)}
                title={compact ? "Laporan Email" : undefined}
                className={cn(
                  "flex items-center rounded-md text-[13px] transition-colors",
                  compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                  pathname === "/settings/reports"
                    ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                    : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
                )}
              >
                <Mail className="h-[15px] w-[15px] shrink-0 text-[#007AFF]" strokeWidth={1.9} />
                {!compact && <span>Laporan Email</span>}
              </Link>
              <Link
                href="/profile"
                onClick={() => setMobileOpen(false)}
                title={compact ? "Profil & Ubah Password" : undefined}
                className={cn(
                  "flex items-center rounded-md text-[13px] transition-colors",
                  compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                  pathname === "/profile"
                    ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                    : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
                )}
              >
                <UserCircle className="h-[15px] w-[15px] shrink-0 text-[#8E8E93]" strokeWidth={1.9} />
                {!compact && <span>Profil & Ubah Password</span>}
              </Link>
            </>
          ) : (
            <Link
              href="/profile"
              onClick={() => setMobileOpen(false)}
              title={compact ? "Profil & Ubah Password" : undefined}
              className={cn(
                "flex items-center rounded-md text-[13px] transition-colors",
                compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                pathname === "/profile"
                  ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                  : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
              )}
            >
              <KeyRound className="h-[15px] w-[15px] shrink-0 text-[#007AFF]" strokeWidth={1.9} />
              {!compact && <span>Profil & Ubah Password</span>}
            </Link>
          )}

          {!compact && <SidebarSellerCard />}
        </div>
      </div>
    );
  };

  return (
    <div className={cn("min-h-screen text-[#1D1D1F] lg:mac-wallpaper lg:h-screen lg:overflow-hidden", !zoomed && "lg:p-3 xl:p-4")}>
      {/* The app window */}
      <div
        className={cn(
          // On desktop the window itself is transparent so the sidebar's vibrancy shows the wallpaper.
          "relative flex min-h-screen bg-[#F5F5F7] lg:h-full lg:min-h-0 lg:overflow-hidden lg:bg-transparent",
          !zoomed && "lg:rounded-[12px] lg:shadow-xl",
        )}
      >
        {isFetching > 0 && (
          <div className="pointer-events-none absolute inset-x-0 top-0 z-50 h-0.5 overflow-hidden">
            <div className="h-full w-1/3 animate-pulse rounded-full bg-[#007AFF]" />
          </div>
        )}

        {/* Desktop sidebar (vibrancy) */}
        <aside
          className={cn(
            "mac-vibrancy hidden shrink-0 border-r border-black/[0.08] pb-3 transition-[width] duration-200 lg:flex lg:flex-col lg:overflow-y-auto",
            collapsed ? "w-[68px] px-2" : "w-[248px] px-2.5",
          )}
        >
          {renderSidebar(false)}
        </aside>

        {/* Mobile drawer */}
        {mobileOpen && (
          <div className="fixed inset-0 z-50 flex lg:hidden" role="dialog" aria-modal="true">
            <div className="fixed inset-0 bg-black/25" onClick={() => setMobileOpen(false)} />
            <div className="mac-vibrancy relative z-10 flex w-[276px] max-w-[85vw] flex-col overflow-y-auto px-3 py-4 shadow-xl">
              <button
                type="button"
                onClick={() => setMobileOpen(false)}
                aria-label="Tutup menu"
                className="absolute top-3.5 right-3.5 rounded-md p-1 text-black/50 hover:bg-black/[0.06]"
              >
                <X className="h-4.5 w-4.5" />
              </button>
              {renderSidebar(true)}
            </div>
          </div>
        )}

        {/* Content column */}
        <div className="flex min-w-0 flex-1 flex-col bg-[#F5F5F7] lg:min-h-0 lg:overflow-hidden">
          {/* Unified toolbar */}
          <header className="mac-toolbar sticky top-0 z-30 flex h-[52px] shrink-0 items-center justify-between gap-3 border-b border-black/[0.08] px-3 sm:px-4 lg:px-5">
            <div className="flex min-w-0 items-center gap-2.5">
              <button
                type="button"
                onClick={() => setMobileOpen(true)}
                aria-label="Buka navigasi"
                className="inline-flex h-8 w-8 items-center justify-center rounded-md text-black/60 hover:bg-black/[0.06] lg:hidden"
              >
                <Menu className="h-[18px] w-[18px]" />
              </button>

              <h1 className="hidden max-w-[260px] truncate text-[15px] font-semibold tracking-[-0.01em] text-[#1D1D1F] md:block">
                {pageTitle}
              </h1>
              <span className="hidden h-5 w-px bg-black/10 md:block" aria-hidden="true" />

              {availableWorkspaces.length > 1 && (
                <WorkspaceSwitcher workspaces={availableWorkspaces} current={workspace} onChange={chooseWorkspace} />
              )}

              <TopBarStoreSwitcher />
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              <NotificationBell />
              <UserMenu loggingOut={loggingOut} onLogout={logout} />
            </div>
          </header>

          {/* min-h-0 lets the content scroll inside the fixed-height window instead of being clipped. */}
          <main className="flex-1 lg:min-h-0 lg:overflow-y-auto">
            <div className="mx-auto w-full max-w-[1480px] px-4 py-6 sm:px-6 lg:px-7">
              {isForbiddenSettingsRoute || isForbiddenModuleRoute ? (
                <div className="flex min-h-[260px] flex-col items-center justify-center rounded-2xl border border-[#E2E8F0] bg-white/80 p-8 text-center">
                  <ShieldCheck className="mb-3 h-7 w-7 text-[#007AFF]" />
                  <p className="text-[14px] font-semibold text-[#0F172A]">
                    Mengalihkan ke modul PROViO sesuai hak akses akun Anda…
                  </p>
                  <p className="mt-1 text-[12.5px] text-[#64748B]">
                    Akses modul diatur melalui Manajemen Anggota di Pengaturan Seller.
                  </p>
                </div>
              ) : (
                children
              )}
            </div>
          </main>
        </div>
      </div>
    </div>
  );
}

/** "INVENTORY INTELLIGENCE" -> "Inventory Intelligence", as macOS sidebar headings read. */
// Brand words keep their own casing in section headings.
const BRAND_WORDS: Record<string, string> = {
  provio: "PROViO",
  salespro: "SalesPro",
  opscore: "OpsCore",
  adengine: "AdEngine",
  profitos: "ProfitOS",
  riskguard: "RiskGuard",
};

function titleCase(text: string) {
  return text
    .toLowerCase()
    .split(" ")
    .map((w) => BRAND_WORDS[w] ?? (w.length > 0 ? w[0].toUpperCase() + w.slice(1) : w))
    .join(" ");
}

/** macOS window controls. Yellow collapses the sidebar, green toggles full-window (zoom). */
function TrafficLights({
  collapsed,
  zoomed,
  onMinimize,
  onZoom,
}: {
  collapsed: boolean;
  zoomed: boolean;
  onMinimize: () => void;
  onZoom: () => void;
}) {
  const dot = "flex h-3 w-3 items-center justify-center rounded-full ring-[0.5px] ring-black/20";
  const glyph = "h-2 w-2 text-black/55 opacity-0 transition-opacity group-hover:opacity-100";
  return (
    <div className="group flex items-center gap-2">
      <span className={cn(dot, "bg-[#FF5F57]")} aria-hidden="true">
        <X className={glyph} strokeWidth={3} />
      </span>
      <button
        type="button"
        onClick={onMinimize}
        className={cn(dot, "bg-[#FEBC2E]")}
        aria-label={collapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
        title={collapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
      >
        <Minus className={glyph} strokeWidth={3} />
      </button>
      <button
        type="button"
        onClick={onZoom}
        className={cn(dot, "bg-[#28C840]")}
        aria-label={zoomed ? "Keluar dari layar penuh" : "Layar penuh"}
        title={zoomed ? "Keluar dari layar penuh" : "Layar penuh"}
      >
        {zoomed ? <Minimize2 className={glyph} strokeWidth={3} /> : <Maximize2 className={glyph} strokeWidth={3} />}
      </button>
    </div>
  );
}

/** The glass product icon of the workspace, the same one the login page shows. */
function WorkspaceMark({ workspace, className }: { workspace: Workspace; className?: string }) {
  const product = PRODUCTS.find((p) => p.name === workspace.product) ?? PRODUCTS[0];
  return <ProductTile product={product} className={className} />;
}

/** Header combobox that switches between the PROViO products (Sentrix, Procure, Insight). */
function WorkspaceSwitcher({
  workspaces,
  current,
  onChange,
}: {
  workspaces: Workspace[];
  current: Workspace;
  onChange: (id: WorkspaceId) => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      document.removeEventListener("keydown", onKey);
    };
  }, []);

  const CurrentIcon = current.icon;

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls="workspace-listbox"
        aria-label="Pilih workspace"
        onClick={() => setOpen((v) => !v)}
        className={cn(
          "inline-flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-[12.5px] font-semibold shadow-xs transition",
          current.id !== "sentrix"
            ? "border-[#007AFF]/25 bg-[#E6F2FF]/80 text-[#007AFF] hover:bg-[#E6F2FF]"
            : "border-black/[0.08] bg-white/70 text-[#1D1D1F] hover:bg-white",
        )}
      >
        <CurrentIcon className="h-4 w-4 shrink-0" />
        <span className="max-w-[140px] truncate">{current.name}</span>
        <ChevronDown className={cn("h-3.5 w-3.5 shrink-0 transition-transform", open && "rotate-180")} />
      </button>

      {open && (
        <div
          id="workspace-listbox"
          role="listbox"
          aria-label="Workspace"
          className="absolute left-0 z-40 mt-1.5 w-72 rounded-xl border border-black/[0.1] bg-white/85 shadow-xl backdrop-blur-xl p-1.5"
        >
          {workspaces.map((ws) => {
            const Icon = ws.icon;
            const selected = ws.id === current.id;
            return (
              <button
                key={ws.id}
                type="button"
                role="option"
                aria-selected={selected}
                onClick={() => {
                  setOpen(false);
                  onChange(ws.id);
                }}
                className={cn(
                  "flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition",
                  selected ? "bg-[#E6F2FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <WorkspaceMark workspace={ws} className="h-8 w-8 shrink-0" />
                <span className="min-w-0 flex-1">
                  <span className={cn("block truncate text-[13px] font-bold", selected ? "text-[#007AFF]" : "text-[#0F172A]")}>
                    {ws.name}
                  </span>
                  <span className="block truncate text-[11px] text-[#64748B]">{ws.subtitle}</span>
                </span>
                {selected ? <Check className="h-4 w-4 shrink-0 text-[#007AFF]" /> : <Icon className="h-4 w-4 shrink-0 text-[#94A3B8]" />}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

function NotificationBell() {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, []);

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label="Notifikasi"
        className="relative inline-flex h-8 w-8 items-center justify-center rounded-md border border-black/[0.08] bg-white/70 shadow-xs transition hover:bg-white text-black/60"
      >
        <Bell className="h-4 w-4" />
        <span className="absolute top-1 right-1 h-2 w-2 rounded-full bg-[#FF3B30] ring-2 ring-white" />
      </button>

      {open && (
        <div className="absolute right-0 z-40 mt-1.5 w-80 rounded-xl border border-black/[0.1] bg-white/85 shadow-xl backdrop-blur-xl p-3.5">
          <div className="flex items-center justify-between pb-2">
            <p className="text-[13px] font-bold text-[#0F172A]">Operational Alerts</p>
            <span className="rounded-md bg-[#FEF2F2] px-2 py-0.5 text-[11px] font-semibold text-[#DC2626]">
              4 Aktif
            </span>
          </div>
          <div className="divide-y divide-[#F1F5F9] text-[12px]">
            <Link href="/stock-adjustment" onClick={() => setOpen(false)} className="block py-2 hover:bg-[#F8FAFC]">
              <p className="font-semibold text-[#0F172A]">2 Stock Adjustment menunggu approval</p>
              <p className="text-[#64748B]">ADJ-202612-0041 (+20 unit) & ADJ-202612-0039</p>
            </Link>
            <Link href="/intelligence/low-stock" onClick={() => setOpen(false)} className="block py-2 hover:bg-[#F8FAFC]">
              <p className="font-semibold text-[#0F172A]">BTY-SRM-NIAC-30 mendekati stockout</p>
              <p className="text-[#64748B]">Estimasi habis dalam 3,2 hari di WH-SBY-01</p>
            </Link>
            <Link href="/reconciliation" onClick={() => setOpen(false)} className="block py-2 hover:bg-[#F8FAFC]">
              <p className="font-semibold text-[#0F172A]">Selisih rekonsiliasi Shopee (-8 unit)</p>
              <p className="text-[#64748B]">SKU FTW-RUN-VELO-42 membutuhkan review</p>
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}

function UserMenu({ loggingOut, onLogout }: { loggingOut: boolean; onLogout: () => void }) {
  const me = useSession();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, []);

  const canManage = me.permissions.includes("merchant:manage");
  const roleLabel = canManage
    ? "Business Owner"
    : me.role_name || me.role_code || "Member";

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="inline-flex h-8 items-center gap-2 rounded-md border border-black/[0.08] bg-white/70 shadow-xs transition hover:bg-white px-2 text-[12.5px] font-semibold text-[#1D1D1F]"
      >
        <span className="flex h-6 w-6 items-center justify-center rounded-full bg-[#007AFF] text-[11px] font-bold text-white">
          {(me.email || roleLabel).charAt(0).toUpperCase()}
        </span>
        <div className="hidden text-left leading-tight sm:block">
          <p className="text-[12px] font-semibold text-[#0F172A]">{roleLabel}</p>
          {me.email ? <p className="max-w-[160px] truncate text-[10.5px] font-normal text-[#64748B]">{me.email}</p> : null}
        </div>
        <ChevronDown className="h-3.5 w-3.5 text-[#64748B]" />
      </button>

      {open && (
        <div className="absolute right-0 z-40 mt-1.5 w-64 rounded-xl border border-black/[0.1] bg-white/85 shadow-xl backdrop-blur-xl p-1.5">
          <div className="border-b border-[#F1F5F9] px-3 py-2">
            <p className="truncate text-[12.5px] font-bold text-[#0F172A]">{roleLabel}</p>
            {me.email ? <p className="truncate font-mono text-[11px] font-medium text-[#007AFF]">{me.email}</p> : null}
            <p className="truncate text-[11px] text-[#64748B]">{me.seller_name || me.merchant_name || "PT Sentrix Seller Group"}</p>
          </div>
          {canManage ? (
            <>
              <Link
                href="/settings"
                onClick={() => setOpen(false)}
                className="mt-1 flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
              >
                <Settings className="h-4 w-4 text-[#64748B]" />
                <span>RBAC & Approval Settings</span>
              </Link>
              <Link
                href="/settings/members"
                onClick={() => setOpen(false)}
                className="flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
              >
                <Users className="h-4 w-4 text-[#007AFF]" />
                <span>Manajemen Member</span>
              </Link>
              <Link
                href="/profile"
                onClick={() => setOpen(false)}
                className="flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
              >
                <KeyRound className="h-4 w-4 text-[#64748B]" />
                <span>Profil & Ubah Password</span>
              </Link>
            </>
          ) : (
            <Link
              href="/profile"
              onClick={() => setOpen(false)}
              className="mt-1 flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
            >
              <KeyRound className="h-4 w-4 text-[#007AFF]" />
              <span>Profil & Ubah Password</span>
            </Link>
          )}
          <button
            type="button"
            disabled={loggingOut}
            onClick={onLogout}
            className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] font-medium text-[#DC2626] hover:bg-[#FEF2F2] disabled:opacity-50"
          >
            <LogOut className="h-4 w-4" />
            <span>Keluar</span>
          </button>
        </div>
      )}
    </div>
  );
}

function TopBarStoreSwitcher() {
  const {
    visibleStores,
    selectedStoreScope,
    setSelectedStoreScope,
    canViewAllStores,
  } = useSellerStores();
  const canManageMerchant = useCan("merchant:manage");

  if (visibleStores.length === 0) {
    if (!canViewAllStores) {
      return (
        <div className="inline-flex h-8 items-center gap-1.5 rounded-md border border-[#FECACA] bg-[#FEF2F2] px-2.5 text-[12px] font-semibold text-[#B91C1C]">
          <Store className="h-3.5 w-3.5" />
          <span>Belum ada akses Store ditugaskan</span>
        </div>
      );
    }
    return (
      <div className="flex flex-wrap items-center gap-2">
        {canManageMerchant ? (
          <Link
            href="/stores"
            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-dashed border-[#CBD5E1] bg-white/80 px-2.5 text-[12px] font-semibold text-[#475569] shadow-xs transition hover:border-[#007AFF] hover:text-[#007AFF]"
          >
            <Store className="h-3.5 w-3.5 text-[#007AFF]" />
            <span>Belum ada Store · + Buat Store</span>
          </Link>
        ) : (
          <span className="inline-flex h-8 items-center gap-1.5 rounded-md border border-[#E2E8F0] bg-white/80 px-2.5 text-[12px] font-semibold text-[#64748B]">
            <Store className="h-3.5 w-3.5 text-[#64748B]" />
            <span>Belum ada Store aktif</span>
          </span>
        )}
      </div>
    );
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="inline-flex h-8 items-center gap-1.5 rounded-md border border-black/[0.08] bg-white/70 shadow-xs transition hover:bg-white px-2.5">
        <Store className="h-3.5 w-3.5 text-[#007AFF]" />
        <span className="hidden text-[12px] font-medium text-black/50 sm:inline">Store</span>
        <select
          aria-label="Pilih cakupan Store Seller"
          value={selectedStoreScope}
          onChange={(e) => setSelectedStoreScope(e.target.value)}
          disabled={!canViewAllStores && visibleStores.length === 1}
          className="max-w-[240px] truncate bg-transparent text-[12.5px] font-semibold text-[#1D1D1F] focus:shadow-none focus:outline-none disabled:cursor-default"
        >
          {canViewAllStores && (
            <option value="ALL">Semua Store (Gabungan Seller · {visibleStores.length} Store)</option>
          )}
          {!canViewAllStores && visibleStores.length > 1 && (
            <option value="ALL">Semua Store Diizinkan ({visibleStores.length} Store)</option>
          )}
          {visibleStores.map((st) => (
            <option key={st.id} value={st.storeCode}>
              {st.storeCode} · {st.storeName}
            </option>
          ))}
        </select>
      </div>
    </div>
  );
}

function SidebarSellerCard() {
  const me = useSession();
  const [open, setOpen] = useState(false);
  const [switching, setSwitching] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, []);

  const sellerList =
    me.sellers ?? me.merchants.map((m) => ({ seller_id: m.merchant_id, name: m.name }));
  const currentSellerId = me.seller_id ?? me.merchant_id;
  const currentSellerName = me.seller_name || me.merchant_name || "PT Sentrix Seller Group";

  async function switchTo(sellerId: string) {
    if (sellerId === currentSellerId) {
      setOpen(false);
      return;
    }
    setSwitching(true);
    try {
      await api("/auth/switch-seller", { method: "POST", body: { seller_id: sellerId } });
      clearTenantBrowserCache();
      window.location.assign("/dashboard");
    } catch {
      setSwitching(false);
    }
  }

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        disabled={switching}
        onClick={() => sellerList.length > 1 && setOpen((v) => !v)}
        className="flex w-full items-center justify-between gap-2 rounded-lg border border-black/[0.06] bg-white/50 px-2.5 py-1.5 text-left transition hover:bg-white/80"
      >
        <div className="min-w-0">
          <p className="truncate text-[12px] font-bold text-[#0F172A]">{currentSellerName}</p>
          <p className="truncate text-[10.5px] text-[#64748B]">Seller Account · Multi-Store</p>
        </div>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[#64748B]" />
      </button>

      {open && sellerList.length > 1 && (
        <div className="absolute right-0 bottom-full left-0 z-30 mb-1.5 rounded-xl border border-black/[0.1] bg-white/85 shadow-xl backdrop-blur-xl p-1.5">
          {sellerList.map((s) => {
            const active = s.seller_id === currentSellerId;
            return (
              <button
                key={s.seller_id}
                type="button"
                onClick={() => switchTo(s.seller_id)}
                className={cn(
                  "flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-left text-[12px]",
                  active ? "bg-[#E6F2FF] font-semibold text-[#007AFF]" : "text-[#334155] hover:bg-[#F8FAFC]",
                )}
              >
                <span className="truncate">{s.name || s.seller_id.slice(0, 8)}</span>
                {active && <Check className="h-3.5 w-3.5 shrink-0" />}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
