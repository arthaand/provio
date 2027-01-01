"use client";

import { useIsFetching } from "@tanstack/react-query";
import {
  Undo2,
  Radar,
  AlertTriangle,
  ArchiveX,
  ArrowLeftRight,
  BarChart3,
  Boxes,
  Calculator,
  CalendarDays,
  Check,
  ChevronDown,
  ClipboardCheck,
  ClipboardList,
  Coins,
  CreditCard,
  FileBarChart2,
  FileSpreadsheet,
  Flame,
  GitMerge,
  History,
  KeyRound,
  Landmark,
  LayoutDashboard,
  LayoutGrid,
  Loader2,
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
  LifeBuoy,
  Settings,
  ShieldCheck,
  ShoppingBag,
  ShoppingCart,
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
  TicketPercent,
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
  Rocket,
  Hourglass,
  type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import { createPortal } from "react-dom";
import { DashboardPeriodProvider } from "@/components/layout/dashboard-period";
import { DateRangeSelect } from "@/components/enterprise/date-range-filter";
import { DashboardDateProvider, useDashboardDate } from "@/features/dashboard/dashboard-date-context";
import { PRODUCTS, ProductTile, ProvioAppIcon } from "@/components/brand/provio";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { clearTenantBrowserCache } from "@/app/providers";
import { NotificationBell } from "@/components/layout/notification-bell";
import { SupportChatButton } from "@/components/support/support-chat";
import { ThemeToggle } from "@/components/layout/theme-toggle";
import { ProfitWatcher } from "@/features/finance/profit-watcher";
import { InstallAppItem } from "@/features/pwa/pwa";
import { api } from "@/lib/api/client";
import type { Permission, ProvioModuleCode } from "@/lib/api/types";
import { FEATURE_DASHBOARD, menuFeature } from "@/lib/auth/features";
import { useCan, useSession } from "@/lib/auth/session";
import { ProvioAIChat } from "@/components/ai/provio-ai-chat";
import { LanguageSwitcher, NAV_LABELS, SECTION_LABELS, SETTINGS_LABELS, useLocale } from "@/lib/i18n";
import { PurchaseProvider } from "@/lib/enterprise/purchase-store";
import { PageMetaProvider, type PageMeta } from "@/components/layout/page-meta-context";
import { SellerStoreProvider, useSellerStores } from "@/lib/enterprise/seller-store-context";
import { cn } from "@/lib/utils/format";

export type NavItem = {
  href: string;
  label: string;
  icon: LucideIcon;
  permission: Permission;
  /** Active only on this exact path (overview pages whose children have their own items). */
  exact?: boolean;
  /** Optional status pill (e.g. "Preview") rendered in the sidebar. */
  badge?: string;
};

export type NavSection = {
  id: string;
  title: string;
  items: NavItem[];
};

export const SECTIONS: NavSection[] = [
  {
    id: "commerce-sales",
    title: "SALES & ORDERS",
    items: [
      { href: "/commerce", label: "Commerce Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/orders", label: "Marketplace Orders", icon: ClipboardList, permission: "inventory:read" },
      { href: "/commerce/pos", label: "Mode Kasir", icon: Calculator, permission: "inventory:read" },
      { href: "/returns", label: "Order Returns", icon: Undo2, permission: "inventory:read" },
    ],
  },
  {
    id: "commerce-channels",
    title: "OMNICHANNEL",
    items: [
      { href: "/stores", label: "Store Management", icon: Store, permission: "integrations:read" },
      { href: "/integrations", label: "Marketplace Integration", icon: Plug, permission: "integrations:read" },
      // Channel Allocation Rules (/channel-rules) hidden from the menu for now; the page still exists.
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
      { href: "/products", label: "Master SKU", icon: Package, permission: "catalog:read" },
      { href: "/inventory", label: "Stock Management", icon: Boxes, permission: "inventory:read" },
      // Stock Allocation (/allocation) is turned off for now; the URL redirects to Stock Management.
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
      { href: "/warehouse-locations", label: "Warehouse Locations", icon: MapPin, permission: "catalog:read" },
      { href: "/stock-transfer", label: "Stock Transfer", icon: ArrowLeftRight, permission: "inventory:read" },
      { href: "/receiving-putaway", label: "Receiving, Putaway & Picking", icon: PackageCheck, permission: "inventory:read" },
      { href: "/fulfillment", label: "Fulfillment & Routing", icon: Truck, permission: "inventory:read", badge: "Preview" },
    ],
  },
  // PROViO Insight modules moved from the PROViO platform (pages under /insight).
  {
    id: "insight-data",
    title: "PROViO INSIGHT",
    items: [
      { href: "/insight", label: "Performance Dashboard", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/insight/revenue-profit", label: "Revenue & Profit Analytics", icon: TrendingUp, permission: "integrations:read" },
      { href: "/insight/heatmap", label: "Heat Map", icon: Flame, permission: "integrations:read" },
      { href: "/insight/product-trends", label: "Product Trend Intelligence", icon: Radar, permission: "integrations:read" },
      { href: "/consolidated", label: "Consolidated Analytics", icon: BarChart3, permission: "integrations:read" },
      { href: "/reports/channels", label: "Channel Performance", icon: BarChart3, permission: "integrations:read" },
    ],
  },
  {
    id: "profitos",
    title: "PROViO PROFITOS",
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
    title: "PROViO SALESPRO",
    items: [
      { href: "/insight/salespro", label: "SalesPro Overview", icon: LineChart, permission: "integrations:read", exact: true },
      { href: "/insight/salespro/sku-velocity", label: "SKU Velocity", icon: TrendingUp, permission: "integrations:read" },
      { href: "/insight/salespro/range-harga", label: "Price Distribution", icon: Tags, permission: "integrations:read" },
      { href: "/insight/salespro/sku-performance", label: "SKU Performance", icon: BarChart3, permission: "integrations:read" },
    ],
  },
  {
    id: "opscore",
    title: "PROViO OPSCORE",
    items: [
      { href: "/insight/opscore", label: "OpsCore Overview", icon: Gauge, permission: "integrations:read", exact: true },
      { href: "/insight/order-performance", label: "Order Health Performance", icon: ShieldAlert, permission: "integrations:read" },
      { href: "/insight/opscore/sla-risk", label: "SLA Risk Alerts", icon: AlertTriangle, permission: "integrations:read" },
      { href: "/insight/opscore/returns", label: "City Return Rate", icon: MapPinned, permission: "integrations:read" },
      { href: "/insight/opscore/processing", label: "Processing Time", icon: Timer, permission: "integrations:read" },
    ],
  },
  {
    id: "adengine",
    title: "PROViO ADENGINE",
    items: [
      { href: "/growth/adengine", label: "AdEngine Overview", icon: Megaphone, permission: "integrations:read", exact: true },
      { href: "/growth/adengine/funnel", label: "Marketing Funnel", icon: Target, permission: "integrations:read" },
      { href: "/growth/adengine/cost-per-sale", label: "Cost per Sale", icon: Percent, permission: "integrations:read" },
      { href: "/growth/ad-cost", label: "Ad Cost", icon: Coins, permission: "integrations:read" },
    ],
  },
  {
    id: "riskguard",
    title: "PROViO RISKGUARD",
    items: [
      { href: "/insight/riskguard", label: "RiskGuard Overview", icon: ShieldAlert, permission: "integrations:read", exact: true },
      { href: "/insight/riskguard/returns", label: "Product Return Risk", icon: PackageX, permission: "integrations:read" },
      { href: "/insight/riskguard/cities", label: "City Risk Analysis", icon: MapPinned, permission: "integrations:read" },
      { href: "/insight/riskguard/sales-trend", label: "Sales Trend & Revenue Drop", icon: TrendingDown, permission: "integrations:read" },
      { href: "/insight/riskguard/days-clustering", label: "Sales Cycle Segmentation", icon: Repeat, permission: "integrations:read" },
    ],
  },
  {
    id: "demand-engine",
    title: "DEMAND ENGINE",
    items: [
      { href: "/demand", label: "Demand Overview", icon: LayoutDashboard, permission: "inventory:read", exact: true },
      { href: "/demand/intelligence", label: "Demand Intelligence", icon: Layers, permission: "inventory:read" },
      { href: "/demand/organic-velocity", label: "Organic Sales Performance", icon: TrendingUp, permission: "inventory:read" },
      { href: "/demand/paid-velocity", label: "Paid Ads Sales Performance", icon: Megaphone, permission: "inventory:read" },
      { href: "/demand/forecast", label: "Total Demand Forecast", icon: Sparkles, permission: "inventory:read" },
      { href: "/demand/stock-coverage", label: "Coverage & Stockout", icon: Hourglass, permission: "inventory:read" },
      { href: "/demand/reorder-point", label: "Reorder Point", icon: Repeat, permission: "inventory:read" },
      { href: "/demand/safety-stock", label: "Safety Stock", icon: ShieldCheck, permission: "inventory:read" },
      { href: "/demand/accuracy", label: "Forecast Accuracy", icon: Target, permission: "inventory:read" },
      { href: "/intelligence/dead-stock", label: "Dead Stock Analysis", icon: ArchiveX, permission: "inventory:read" },
      { href: "/intelligence/valuation", label: "Inventory Valuation", icon: Calculator, permission: "inventory:read" },
      { href: "/demand/settings", label: "Demand Settings", icon: SlidersHorizontal, permission: "inventory:read" },
    ],
  },
  {
    id: "growth-ads",
    title: "MARKETING · ADS AUTOMATION",
    items: [
      { href: "/growth", label: "Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/growth/sales-analysis", label: "Sales Analysis", icon: LineChart, permission: "integrations:read" },
      { href: "/growth/shopee-ads", label: "Shopee Ads", icon: Megaphone, permission: "integrations:read" },
      { href: "/growth/boost", label: "Product Boost", icon: Rocket, permission: "integrations:read" },
      { href: "/growth/promotions", label: "Promotion Engine", icon: TicketPercent, permission: "integrations:read" },
      { href: "/growth/recommendations", label: "AI Recommendations & Approvals", icon: Sparkles, permission: "integrations:read" },
      { href: "/growth/profit-optimization", label: "Profit Optimization", icon: TrendingUp, permission: "integrations:read" },
      { href: "/growth/calculator", label: "Profit Calculator", icon: Calculator, permission: "integrations:read" },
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
      { href: "/finance", label: "Financial Overview", icon: LayoutDashboard, permission: "integrations:read", exact: true },
      { href: "/finance/profit-loss", label: "Profit & Loss", icon: FileBarChart2, permission: "integrations:read" },
      { href: "/finance/balance", label: "Saldo Transaksi", icon: Scale, permission: "integrations:read" },
      { href: "/finance/settlements", label: "Escrow & Settlements", icon: Wallet, permission: "integrations:read" },
      { href: "/finance/costs", label: "Cost Management", icon: Calculator, permission: "integrations:read" },
      { href: "/finance/profit-management", label: "Profit Management", icon: TrendingUp, permission: "integrations:read" },
      { href: "/finance/assets", label: "Asset Management", icon: Landmark, permission: "integrations:read" },
      { href: "/finance/liabilities", label: "Liability Management", icon: CreditCard, permission: "integrations:read" },
      { href: "/finance/cash-flow", label: "Cash Flow", icon: ArrowLeftRight, permission: "integrations:read" },
      { href: "/finance/expenses", label: "Expense Ledger", icon: FileSpreadsheet, permission: "integrations:read" },
    ],
  },
  {
    id: "reports",
    title: "REPORTS",
    items: [
      { href: "/reports/inventory", label: "Inventory Reports", icon: FileSpreadsheet, permission: "inventory:read" },
      { href: "/reports/movements", label: "Stock Movement Reports", icon: TrendingUp, permission: "inventory:read" },
      { href: "/reports/warehouses", label: "Warehouse Performance", icon: FileBarChart2, permission: "catalog:read" },
      // Audit Logs moved under Pengaturan (/settings/audit-logs); /logs still works.
    ],
  },
];

// Separate PROViO products share this shell. Each page belongs to exactly one of them,
// chosen by URL prefix (PROViO PROViO owns every page no other product claims). The
// workspace therefore follows the URL, and switching workspace opens its first page.
type WorkspaceId = "PROVIO" | "commerce" | "procure" | "insight" | "growth" | "finance";

export type Workspace = {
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

export const WORKSPACES: Workspace[] = [
  {
    id: "commerce",
    moduleCode: "COMMERCE",
    name: "PROViO Commerce",
    product: "Commerce",
    subtitle: "Omnichannel, Orders, Product & Inventory Sync & Mini POS",
    icon: Store,
    sections: ["commerce-sales", "commerce-channels", "synchub"],
    prefixes: ["/commerce", "/orders", "/returns", "/stores", "/integrations", "/channel-rules", "/sync"],
  },
  {
    id: "PROVIO",
    moduleCode: "PROVIO",
    name: "PROViO Inventory",
    product: "Inventory",
    subtitle: "Central Inventory & Warehouse",
    icon: Boxes,
    sections: ["inventory", "demand-engine", "warehouse", "reports"],
    prefixes: [],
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

// The workspace whose menu owns this path, or null when no module owns it (profile, settings, ...).
function ownerWorkspaceFor(pathname: string): Workspace | null {
  const owns = (prefix: string) => pathname === prefix || pathname.startsWith(prefix + "/");
  let best: { ws: Workspace; len: number } | null = null;
  for (const ws of WORKSPACES) {
    for (const prefix of ws.prefixes) {
      if (owns(prefix) && (!best || prefix.length > best.len)) {
        best = { ws, len: prefix.length };
      }
    }
  }
  return best?.ws ?? null;
}

// Account pages no module owns keep the sidebar of the module the user came from.
const KEEP_MENU_ROUTES = ["/profile", "/support", "/billing", "/settings"];
const LAST_WORKSPACE_KEY = "provio_last_workspace";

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
  // The dashboard (where login lands) shows the PROViO Commerce menu; other pages no module owns show Inventory.
  const fallback = pathname === "/dashboard" ? "commerce" : "PROVIO";
  return best?.ws ?? WORKSPACES.find((ws) => ws.id === fallback) ?? WORKSPACES[0];
}

function isOwnerOrMerchantUser(me: { is_owner?: boolean; role_code?: string }): boolean {
  const roleCode = (me.role_code || "").toUpperCase();
  return (
    !!me.is_owner ||
    roleCode === "OWNER" ||
    roleCode === "MERCHANT" ||
    roleCode === "MERCHANT_OWNER" ||
    roleCode === "SELLER_OWNER"
  );
}

export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <DashboardPeriodProvider>
      <DashboardDateProvider>
        <SellerStoreProvider>
          <PurchaseProvider>
            <AppShellInner>{children}</AppShellInner>
            <ProvioAIChat />
          </PurchaseProvider>
        </SellerStoreProvider>
      </DashboardDateProvider>
    </DashboardPeriodProvider>
  );
}

function AppShellInner({ children }: { children: React.ReactNode }) {
  const { locale } = useLocale();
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
    !me.allowed_modules || me.allowed_modules.length === 0
      ? ["PROVIO", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"]
      : me.allowed_modules;
  // Remember the last module workspace so account pages (profile, settings, ...) keep its menu
  // instead of jumping to the Inventory menu.
  const ownedWorkspace = ownerWorkspaceFor(pathname);
  const [lastWorkspaceId, setLastWorkspaceId] = useState<string | null>(null);
  useEffect(() => {
    if (ownedWorkspace) {
      setLastWorkspaceId(ownedWorkspace.id);
      try {
        window.sessionStorage.setItem(LAST_WORKSPACE_KEY, ownedWorkspace.id);
      } catch {
        /* storage unavailable */
      }
    } else {
      try {
        const saved = window.sessionStorage.getItem(LAST_WORKSPACE_KEY);
        if (saved) setLastWorkspaceId(saved);
      } catch {
        /* storage unavailable */
      }
    }
  }, [ownedWorkspace]);
  const keepsMenu = KEEP_MENU_ROUTES.some((r) => pathname === r || pathname.startsWith(r + "/"));
  const rawWorkspace =
    ownedWorkspace ??
    (keepsMenu && lastWorkspaceId ? WORKSPACES.find((ws) => ws.id === lastWorkspaceId) : undefined) ??
    workspaceFor(pathname);
  // A menu shows when the role permits it and it is not turned off for the member.
  const deniedFeatures = new Set(me.denied_features ?? []);
  const canSeeItem = (item: NavItem) => me.permissions.includes(item.permission) && !deniedFeatures.has(menuFeature(item.href));
  const dashboardAllowed = !deniedFeatures.has(FEATURE_DASHBOARD);
  const permittedItems = (ws: Workspace) =>
    ws.sections
      .map((id) => SECTIONS.find((sec) => sec.id === id))
      .filter((sec): sec is NavSection => Boolean(sec))
      .flatMap((sec) => sec.items.filter(canSeeItem));
  const availableWorkspaces = WORKSPACES.filter(
    (ws) => allowedModules.includes(ws.moduleCode) && permittedItems(ws).length > 0,
  );
  const isAccountGlobalRoute =
    pathname === "/dashboard" || pathname === "/profile" || pathname === "/support" || pathname === "/billing" || pathname === "/settings" || pathname.startsWith("/settings/");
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
  // A menu (or the dashboard) turned off for the member is closed even by its URL.
  const routeItem = SECTIONS.flatMap((sec) => sec.items)
    .filter((item) => isActive(item.href))
    .sort((a, b) => b.href.length - a.href.length)[0];
  const isForbiddenFeatureRoute =
    (pathname === "/dashboard" && !dashboardAllowed) || (!!routeItem && deniedFeatures.has(menuFeature(routeItem.href)));

  useEffect(() => {
    if (isForbiddenSettingsRoute) {
      router.replace("/profile");
      return;
    }
    if (isForbiddenModuleRoute || isForbiddenFeatureRoute) {
      router.replace(availableWorkspaces[0] ? homeOf(availableWorkspaces[0]) : "/profile");
    }
  }, [isForbiddenSettingsRoute, isForbiddenModuleRoute, isForbiddenFeatureRoute, availableWorkspaces, router]);

  const queryClient = useQueryClient();
  const isOwner = isOwnerOrMerchantUser(me);
  const subQuotaQuery = useQuery({
    queryKey: ["subscription"],
    queryFn: () =>
      api<{
        has_plan: boolean;
        plan_name: string;
        max_orders_monthly: number;
        used_orders_month: number;
        orders_exceeded: boolean;
        orders_included: boolean;
      }>("/subscription"),
    staleTime: 60_000,
    enabled: isOwner,
  });
  const tokenQuotaQuery = useQuery({
    queryKey: ["billing", "tokens"],
    queryFn: () => api<{ summary: { balance: number } }>("/billing/tokens"),
    staleTime: 60_000,
    enabled: isOwner,
  });
  const [isPendingWorkspace, startWorkspaceTransition] = useTransition();
  const [switchingTarget, setSwitchingTarget] = useState<
    | { kind: "workspace"; ws: Workspace; targetHref: string }
    | { kind: "dashboard"; targetHref: "/dashboard" }
    | null
  >(null);
  const switchingWorkspace = switchingTarget?.kind === "workspace" ? switchingTarget : null;
  const isLoadingDashboard = switchingTarget?.kind === "dashboard";

  useEffect(() => {
    if (!switchingTarget) return;
    const landedOnTarget =
      switchingTarget.kind === "dashboard"
        ? pathname === "/dashboard"
        : pathname === switchingTarget.targetHref ||
        (!isAccountGlobalRoute && rawWorkspace.id === switchingTarget.ws.id);
    if (landedOnTarget && !isPendingWorkspace) {
      const doneTimer = window.setTimeout(() => setSwitchingTarget(null), 180);
      return () => window.clearTimeout(doneTimer);
    }
    const safetyTimer = window.setTimeout(() => setSwitchingTarget(null), 6000);
    return () => window.clearTimeout(safetyTimer);
  }, [pathname, switchingTarget, isPendingWorkspace, isAccountGlobalRoute, rawWorkspace.id]);

  function prefetchWorkspaces() {
    router.prefetch("/dashboard");
    for (const ws of availableWorkspaces) {
      router.prefetch(homeOf(ws));
    }
  }

  function openDashboard(e?: React.MouseEvent<HTMLAnchorElement>) {
    if (e) {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      e.preventDefault();
    }
    if (pathname === "/dashboard") return;
    setSwitchingTarget({ kind: "dashboard", targetHref: "/dashboard" });
    startWorkspaceTransition(() => {
      router.push("/dashboard");
    });
  }

  function chooseWorkspace(id: WorkspaceId) {
    const ws = WORKSPACES.find((w) => w.id === id) ?? WORKSPACES[0];
    const targetHref = homeOf(ws);
    if (ws.id === workspace.id && !isAccountGlobalRoute) return;
    if (pathname === targetHref) return;
    setSwitchingTarget({ kind: "workspace", ws, targetHref });
    startWorkspaceTransition(() => {
      router.push(targetHref);
    });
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
    pathname === "/dashboard"
      ? SETTINGS_LABELS.dashboard[locale]
      : (currentItem ? (NAV_LABELS[currentItem.href]?.[locale] ?? currentItem.label) : null) ??
      (pathname === "/settings/members" || pathname.startsWith("/settings/members/")
        ? SETTINGS_LABELS["/settings/members_full"][locale]
        : pathname === "/settings/reports"
          ? SETTINGS_LABELS["/settings/reports"][locale]
          : pathname === "/settings/audit-logs"
            ? "Audit Logs"
          : isActive("/settings")
            ? SETTINGS_LABELS["/settings"][locale]
            : isActive("/profile")
              ? SETTINGS_LABELS["/profile"][locale]
              : workspace.name);

  // Shared with pages (phone title banner in EnterprisePageHeader / MobilePageHero).
  const pageMeta: PageMeta = {
    workspaceName: workspace.name,
    title: pageTitle,
    exact: currentItem
      ? pathname === currentItem.href
      : pathname === "/dashboard" || pathname === "/settings" || pathname === "/profile" || pathname === "/settings/reports",
    icon: currentItem?.icon ?? workspace.icon,
    storeScoped: !isActive("/settings") && !isActive("/profile"),
  };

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
              const visible = sec.items.filter(canSeeItem);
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
                      <span>{SECTION_LABELS[sec.id]?.[locale] ?? titleCase(sec.title)}</span>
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
                        const itemLabel = NAV_LABELS[item.href]?.[locale] ?? item.label;
                        return (
                          <Link
                            key={item.href}
                            href={item.href}
                            title={compact ? itemLabel : undefined}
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
                                <span className="flex-1 truncate">{itemLabel}</span>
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
          {isOwner && !compact && subQuotaQuery.data?.has_plan && (() => {
            const sub = subQuotaQuery.data;
            const planMax = Math.max(0, sub.max_orders_monthly || 0);
            const topupBalance = Math.max(0, tokenQuotaQuery.data?.summary?.balance || 0);
            const max = planMax > 0 ? planMax + topupBalance : 0;
            const used = Math.max(0, sub.used_orders_month || 0);
            const pct = max > 0 ? Math.min(100, Math.round((used / max) * 100)) : 0;
            const barColor =
              pct >= 95 || (max > 0 && used >= max)
                ? "#EF4444"
                : pct >= 75
                  ? "#F59E0B"
                  : "#34C759";
            const visualPct = max > 0 ? (used > 0 ? Math.max(4, pct) : 0) : 100;
            return (
              <Link
                href="/billing"
                onClick={() => setMobileOpen(false)}
                className="mb-1 block rounded-md px-2 py-1.5 transition-colors hover:bg-black/[0.04]"
              >
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span className="font-medium text-[#6E6E73]">
                    {locale === "en" ? "Order Quota" : "Kuota Pesanan"}
                  </span>
                  <span className="text-[10.5px] text-[#8E8E93] tabular-nums">
                    {used.toLocaleString("id-ID")}
                    {max > 0 ? ` / ${max.toLocaleString("id-ID")}` : " / ∞"}
                  </span>
                </div>
                <div
                  className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full"
                  style={{ backgroundColor: "rgba(15, 23, 42, 0.12)" }}
                >
                  <div
                    className="h-full rounded-full transition-all"
                    style={{ width: `${visualPct}%`, backgroundColor: barColor }}
                  />
                </div>
              </Link>
            );
          })()}
          {isOwner && (
            <Link
              href="/billing"
              onClick={() => setMobileOpen(false)}
              title={compact ? (locale === "en" ? "Subscription & Billing" : "Langganan & Pembayaran") : undefined}
              className={cn(
                "flex items-center rounded-md text-[13px] transition-colors",
                compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                pathname === "/billing" ? "bg-black/[0.08] font-medium text-[#1D1D1F]" : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
              )}
            >
              <CreditCard className="h-[15px] w-[15px] shrink-0 text-[#34C759]" strokeWidth={1.9} />
              {!compact && <span>{locale === "en" ? "Subscription & Billing" : "Langganan & Pembayaran"}</span>}
            </Link>
          )}
          {canManage ? (
            <Link
              href="/settings"
              onClick={() => setMobileOpen(false)}
              title={compact ? (locale === "en" ? "Settings" : "Pengaturan") : undefined}
              className={cn(
                "flex items-center rounded-md text-[13px] transition-colors",
                compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                (pathname === "/settings" || pathname.startsWith("/settings/") || pathname === "/profile") &&
                pathname !== "/settings/audit-logs"
                  ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                  : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
              )}
            >
              <Settings className="h-[15px] w-[15px] shrink-0 text-[#8E8E93]" strokeWidth={1.9} />
              {!compact && <span>{locale === "en" ? "Settings" : "Pengaturan"}</span>}
            </Link>
          ) : (
            <></>
          )}
          {canManage && me.permissions.includes("logs:read") && (
            <Link
              href="/settings/audit-logs"
              onClick={() => setMobileOpen(false)}
              title={compact ? "Audit Logs" : undefined}
              className={cn(
                "flex items-center rounded-md text-[13px] transition-colors",
                compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                pathname === "/settings/audit-logs" || pathname === "/logs"
                  ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                  : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
              )}
            >
              <ScrollText className="h-[15px] w-[15px] shrink-0 text-[#5856D6]" strokeWidth={1.9} />
              {!compact && <span>Audit Logs</span>}
            </Link>
          )}
          {canManage ? null : (
            <Link
              href="/profile"
              onClick={() => setMobileOpen(false)}
              title={compact ? (locale === "en" ? "Profile & Change Password" : "Profil & Ubah Password") : undefined}
              className={cn(
                "flex items-center rounded-md text-[13px] transition-colors",
                compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
                pathname === "/profile"
                  ? "bg-black/[0.08] font-medium text-[#1D1D1F]"
                  : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
              )}
            >
              <KeyRound className="h-[15px] w-[15px] shrink-0 text-[#007AFF]" strokeWidth={1.9} />
              {!compact && <span>{locale === "en" ? "Profile & Change Password" : "Profil & Ubah Password"}</span>}
            </Link>
          )}
          <Link
            href="/support"
            onClick={() => setMobileOpen(false)}
            title={compact ? (locale === "en" ? "Help & Feedback" : "Bantuan & Feedback") : undefined}
            className={cn(
              "flex items-center rounded-md text-[13px] transition-colors",
              compact ? "h-8 justify-center" : "h-7 gap-2 px-2",
              pathname === "/support" ? "bg-black/[0.08] font-medium text-[#1D1D1F]" : "text-[#1D1D1F]/85 hover:bg-black/[0.04]",
            )}
          >
            <LifeBuoy className="h-[15px] w-[15px] shrink-0 text-[#FF9500]" strokeWidth={1.9} />
            {!compact && <span>{locale === "en" ? "Help & Feedback" : "Bantuan & Feedback"}</span>}
          </Link>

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
        {(isFetching > 0 || Boolean(switchingTarget)) && (
          <div className="pointer-events-none absolute inset-x-0 top-0 z-50 h-0.5 overflow-hidden bg-[#007AFF]/15">
            <div
              className={cn(
                "h-full animate-pulse rounded-full bg-[#007AFF]",
                switchingTarget ? "w-2/3" : "w-1/3",
              )}
            />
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
        <div className="relative flex min-w-0 flex-1 flex-col bg-[#F5F5F7] lg:min-h-0 lg:overflow-hidden">
          {/* Unified toolbar */}
          <header className="mac-toolbar sticky top-0 z-30 flex h-[52px] shrink-0 items-center justify-between gap-2 border-b border-black/[0.08] px-3 sm:gap-3 sm:px-4 lg:px-5">
            <div className="flex min-w-0 items-center gap-2 sm:gap-2.5">
              <button
                type="button"
                onClick={() => setMobileOpen(true)}
                aria-label="Buka navigasi"
                className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-md text-black/60 hover:bg-black/[0.06] sm:h-8 sm:w-8 lg:hidden"
              >
                <Menu className="h-[18px] w-[18px]" />
              </button>

              {dashboardAllowed && (
              <Link
                href="/dashboard"
                onMouseEnter={() => router.prefetch("/dashboard")}
                onClick={openDashboard}
                aria-busy={isLoadingDashboard}
                title="Executive Dashboard — Ringkasan Semua Modul"
                aria-label="Executive Dashboard"
                className={cn(
                  "hidden h-8 shrink-0 items-center gap-1.5 rounded-md border px-2.5 text-[12.5px] font-semibold shadow-xs transition md:inline-flex",
                  isLoadingDashboard
                    ? "border-[#007AFF]/40 bg-[#E6F2FF] text-[#007AFF]"
                    : pathname === "/dashboard"
                      ? "border-[#007AFF]/25 bg-[#E6F2FF]/80 text-[#007AFF] hover:bg-[#E6F2FF]"
                      : "border-black/[0.08] bg-white/70 text-[#1D1D1F] hover:bg-white",
                )}
              >
                {isLoadingDashboard ? (
                  <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[#007AFF]" />
                ) : (
                  <LayoutGrid className="h-4 w-4 shrink-0 text-[#007AFF]" />
                )}
                <span>Dashboard</span>
              </Link>
              )}

              <h1 className="hidden max-w-[260px] truncate text-[15px] font-semibold tracking-[-0.01em] text-[#1D1D1F] md:block">
                {pageTitle}
              </h1>
              <span className="hidden h-5 w-px bg-black/10 md:block" aria-hidden="true" />

              {availableWorkspaces.length > 1 && (
                <WorkspaceSwitcher
                  workspaces={availableWorkspaces}
                  current={workspace}
                  switchingTo={switchingWorkspace?.ws ?? null}
                  onOpen={prefetchWorkspaces}
                  onChange={chooseWorkspace}
                />
              )}

              <div className="hidden min-w-0 md:flex">
                <TopBarStoreSwitcher />
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              <LanguageSwitcher />
              <ThemeToggle />
              <SupportChatButton />
              <NotificationBell />
              <ProfitWatcher />
              <UserMenu loggingOut={loggingOut} onLogout={logout} />
            </div>
          </header>

          {switchingTarget && (
            <div
              role="status"
              aria-live="polite"
              className="fixed inset-x-0 top-[52px] bottom-0 z-20 flex items-center justify-center bg-[#F5F5F7]/70 p-6 backdrop-blur-[2px] lg:absolute"
            >
              <div className="flex items-center gap-3.5 rounded-2xl border border-black/[0.08] bg-white/95 px-5 py-4 shadow-xl">
                <div className="relative shrink-0">
                  {switchingTarget.kind === "dashboard" ? (
                    <ProvioAppIcon className="h-11 w-11 shrink-0" />
                  ) : (
                    <WorkspaceMark workspace={switchingTarget.ws} className="h-11 w-11 shrink-0" />
                  )}
                  <span className="absolute -right-1 -bottom-1 flex h-5 w-5 items-center justify-center rounded-full bg-white shadow-sm ring-1 ring-black/10">
                    <Loader2 className="h-3.5 w-3.5 animate-spin text-[#007AFF]" />
                  </span>
                </div>
                <div className="min-w-0">
                  <p className="text-[13.5px] font-bold text-[#0F172A]">
                    {switchingTarget.kind === "dashboard"
                      ? locale === "en"
                        ? "Loading Executive Dashboard…"
                        : "Memuat Executive Dashboard…"
                      : locale === "en"
                        ? `Switching to ${switchingTarget.ws.name}…`
                        : `Memuat ${switchingTarget.ws.name}…`}
                  </p>
                  <p className="mt-0.5 truncate text-[11.5px] text-[#64748B]">
                    {switchingTarget.kind === "dashboard"
                      ? locale === "en"
                        ? "All-Module Consolidated Performance"
                        : "Ringkasan Performa Seluruh Modul"
                      : switchingTarget.ws.subtitle}
                  </p>
                </div>
              </div>
            </div>
          )}

          {/* min-h-0 lets the content scroll inside the fixed-height window instead of being clipped. */}
          <main className="flex-1 lg:min-h-0 lg:overflow-y-auto">
            <div className={cn(
              "mx-auto w-full max-w-[1480px] px-3.5 pt-4 pb-28 sm:px-6 sm:pt-6 md:pb-6 lg:px-7",
              switchingTarget && "pointer-events-none opacity-40 transition-opacity",
            )}>
              {isForbiddenSettingsRoute || isForbiddenModuleRoute || isForbiddenFeatureRoute ? (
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
                <PageMetaProvider value={pageMeta}>{children}</PageMetaProvider>
              )}
            </div>
          </main>

          {/* Mobile Bottom Navigation: Unified Date Dock + Integrated Protruding PROViO Emblem */}
          <MobileBottomDock
            pathname={pathname}
            loadingDashboard={isLoadingDashboard}
            onOpenDashboard={() =>
              dashboardAllowed ? openDashboard() : router.push(availableWorkspaces[0] ? homeOf(availableWorkspaces[0]) : "/profile")
            }
          />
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
  const glyph = "h-2 w-2 text-white/90 opacity-0 transition-opacity group-hover:opacity-100";
  return (
    // Window controls: blue, orange and green.
    <div className="group flex items-center gap-2">
      <span className={cn(dot, "bg-gradient-to-br from-[#40A9FF] to-[#007AFF]")} aria-hidden="true">
        <X className={glyph} strokeWidth={3} />
      </span>
      <button
        type="button"
        onClick={onMinimize}
        className={cn(dot, "bg-gradient-to-br from-[#FFC24D] to-[#FF9F0A]")}
        aria-label={collapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
        title={collapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
      >
        <Minus className={glyph} strokeWidth={3} />
      </button>
      <button
        type="button"
        onClick={onZoom}
        className={cn(dot, "bg-gradient-to-br from-[#5EE08A] to-[#30C25B]")}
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

/** Header combobox that switches between the PROViO products (Inventory, Procure, Insight). */
// The toolbar's own blur keeps its menus from blurring what lies behind them, so they are solid.
function WorkspaceSwitcher({
  workspaces,
  current,
  switchingTo,
  onOpen,
  onChange,
}: {
  workspaces: Workspace[];
  current: Workspace;
  switchingTo?: Workspace | null;
  onOpen?: () => void;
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

  const displayWorkspace = switchingTo ?? current;
  const CurrentIcon = displayWorkspace.icon;
  const isSwitching = Boolean(switchingTo);
  return (
    <div ref={ref} className="relative shrink-0">
      <button
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-busy={isSwitching}
        aria-controls="workspace-listbox"
        aria-label={`Pilih workspace, sekarang ${displayWorkspace.name}`}
        onClick={() => {
          setOpen((v) => {
            const next = !v;
            if (next) onOpen?.();
            return next;
          });
        }}
        className={cn(
          "inline-flex h-9 items-center gap-1.5 rounded-md border px-2.5 text-[12.5px] font-semibold shadow-xs transition sm:h-8",
          isSwitching
            ? "border-[#007AFF]/40 bg-[#E6F2FF] text-[#007AFF]"
            : current.id !== "PROVIO"
              ? "border-[#007AFF]/25 bg-[#E6F2FF]/80 text-[#007AFF] hover:bg-[#E6F2FF]"
              : "border-black/[0.08] bg-white/70 text-[#1D1D1F] hover:bg-white",
        )}
      >
        {isSwitching ? (
          <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[#007AFF]" />
        ) : (
          <CurrentIcon className="h-4 w-4 shrink-0" />
        )}
        {/* On a phone the icon is enough: the room goes to the store. */}
        <span className="hidden max-w-[140px] truncate sm:block">{displayWorkspace.name}</span>
        <ChevronDown className={cn("h-3.5 w-3.5 shrink-0 transition-transform", open && "rotate-180")} />
      </button>

      {open && (
        <div
          id="workspace-listbox"
          role="listbox"
          aria-label="Workspace"
          className="absolute left-0 z-40 mt-1.5 w-72 rounded-xl border border-black/[0.1] bg-white shadow-xl p-1.5"
        >
          {workspaces.map((ws) => {
            const Icon = ws.icon;
            const selected = ws.id === current.id && !switchingTo;
            const pendingThis = switchingTo?.id === ws.id;
            return (
              <button
                key={ws.id}
                type="button"
                role="option"
                aria-selected={selected || pendingThis}
                disabled={isSwitching}
                onClick={() => {
                  setOpen(false);
                  onChange(ws.id);
                }}
                className={cn(
                  "flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left transition disabled:cursor-wait",
                  selected || pendingThis ? "bg-[#E6F2FF]" : "hover:bg-[#F8FAFC]",
                )}
              >
                <WorkspaceMark workspace={ws} className="h-8 w-8 shrink-0" />
                <span className="min-w-0 flex-1">
                  <span className={cn("block truncate text-[13px] font-bold", selected || pendingThis ? "text-[#007AFF]" : "text-[#0F172A]")}>
                    {ws.name}
                  </span>
                  <span className="block truncate text-[11px] text-[#64748B]">{ws.subtitle}</span>
                </span>
                {pendingThis ? (
                  <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[#007AFF]" />
                ) : selected ? (
                  <Check className="h-4 w-4 shrink-0 text-[#007AFF]" />
                ) : (
                  <Icon className="h-4 w-4 shrink-0 text-[#94A3B8]" />
                )}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

function UserMenu({ loggingOut, onLogout }: { loggingOut: boolean; onLogout: () => void }) {
  const { t } = useLocale();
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
        aria-label="Menu akun"
        className="inline-flex h-9 items-center gap-2 rounded-md border border-black/[0.08] bg-white/70 shadow-xs transition hover:bg-white px-1.5 sm:h-8 sm:px-2 text-[12.5px] font-semibold text-[#1D1D1F]"
      >
        <span className="flex h-6 w-6 items-center justify-center rounded-full bg-[#007AFF] text-[11px] font-bold text-white">
          {(me.email || roleLabel).charAt(0).toUpperCase()}
        </span>
        <div className="hidden text-left leading-tight sm:block">
          <p className="text-[12px] font-semibold text-[#0F172A]">{roleLabel}</p>
          {me.email ? <p className="max-w-[160px] truncate text-[10.5px] font-normal text-[#64748B]">{me.email}</p> : null}
        </div>
        <ChevronDown className="hidden h-3.5 w-3.5 text-[#64748B] sm:block" />
      </button>

      {open && (
        <div className="absolute right-0 z-40 mt-1.5 w-64 rounded-xl border border-black/[0.1] bg-white shadow-xl p-1.5">
          <div className="border-b border-[#F1F5F9] px-3 py-2">
            <p className="truncate text-[12.5px] font-bold text-[#0F172A]">{roleLabel}</p>
            {me.email ? <p className="truncate font-mono text-[11px] font-medium text-[#007AFF]">{me.email}</p> : null}
            <p className="truncate text-[11px] text-[#64748B]">{me.seller_name || me.merchant_name || "PROViO Seller"}</p>
          </div>
          {isOwnerOrMerchantUser(me) && (
            <Link
              href="/billing"
              onClick={() => setOpen(false)}
              className="mt-1 flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
            >
              <CreditCard className="h-4 w-4 text-[#34C759]" />
              <span>{t("Langganan & Pembayaran", "Subscription & Billing")}</span>
            </Link>
          )}
          {canManage ? (
            <Link
              href="/settings"
              onClick={() => setOpen(false)}
              className="mt-1 flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
            >
              <Settings className="h-4 w-4 text-[#64748B]" />
              <span>{t("Pengaturan", "Settings")}</span>
            </Link>
          ) : (
            <Link
              href="/profile"
              onClick={() => setOpen(false)}
              className="mt-1 flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] font-medium text-[#334155] hover:bg-[#F8FAFC]"
            >
              <KeyRound className="h-4 w-4 text-[#007AFF]" />
              <span>{t("Profil & Ubah Password", "Profile & Change Password")}</span>
            </Link>
          )}
          <Link
            href="/support"
            onClick={() => setOpen(false)}
            className="flex items-center gap-2 rounded-lg px-3 py-2 text-[12.5px] text-[#334155] hover:bg-[#F8FAFC]"
          >
            <LifeBuoy className="h-4 w-4 text-[#FF9500]" />
            <span>{t("Bantuan & Feedback", "Help & Feedback")}</span>
          </Link>
          <InstallAppItem />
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
  const { storeViewMode, setStoreViewMode } = useDashboardDate();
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
    <div className="flex min-w-0 items-center">
      <div className="inline-flex h-9 min-w-0 items-center gap-1.5 rounded-md sm:h-8 border border-black/[0.08] bg-white/70 shadow-xs transition hover:bg-white px-2.5">
        <Store className="h-3.5 w-3.5 shrink-0 text-[#007AFF]" />
        <span className="hidden text-[12px] font-medium text-black/50 sm:inline">Store</span>
        <select
          aria-label="Pilih cakupan Store Seller"
          value={storeViewMode === "SPLIT_BY_STORE" ? "__SPLIT__" : selectedStoreScope}
          onChange={(e) => {
            const val = e.target.value;
            if (val === "__SPLIT__") {
              setSelectedStoreScope("ALL");
              setStoreViewMode("SPLIT_BY_STORE");
            } else {
              setStoreViewMode("SINGLE");
              setSelectedStoreScope(val);
            }
          }}
          disabled={!canViewAllStores && visibleStores.length === 1}
          className="w-full min-w-0 max-w-[240px] truncate bg-transparent text-[12.5px] font-semibold text-[#1D1D1F] focus:shadow-none focus:outline-none disabled:cursor-default"
        >
          {canViewAllStores && (
            <option value="ALL">Semua Store (Gabungan Seller · {visibleStores.length} Store)</option>
          )}
          {!canViewAllStores && visibleStores.length > 1 && (
            <option value="ALL">Semua Store Diizinkan ({visibleStores.length} Store)</option>
          )}
          {visibleStores.length > 1 && (
            <option value="__SPLIT__">Tampilkan Per Store ({visibleStores.length} Store · 1 Halaman)</option>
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
  const currentSellerName = me.seller_name || me.merchant_name || "PROViO Seller";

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

function PeriodDockGlyph({
  kind,
  active,
}: {
  kind: "today" | "7d" | "30d" | "month";
  active: boolean;
}) {
  const badgeText = kind === "7d" ? "7" : kind === "30d" ? "30" : null;
  return (
    <span
      aria-hidden="true"
      className={cn(
        "relative flex h-[18px] w-[18px] items-center justify-center rounded-[5px] border transition-colors",
        active
          ? "border-[#007AFF] bg-[#007AFF] text-white shadow-[0_2px_6px_rgba(0,122,255,0.28)]"
          : "border-[#CBD5E1] bg-white text-[#475569]",
      )}
    >
      {/* Calendar header bar */}
      <span
        className={cn(
          "absolute inset-x-0 top-0 h-[3.5px] rounded-t-[4px]",
          active ? "bg-white/30" : "bg-[#CBD5E1]",
        )}
      />
      {kind === "today" ? (
        <span
          className={cn(
            "mt-[2.5px] h-[5px] w-[5px] rounded-full",
            active ? "bg-white" : "bg-[#007AFF]",
          )}
        />
      ) : kind === "month" ? (
        <span className="mt-[2.5px] grid grid-cols-2 gap-[1.5px]">
          <span className={cn("h-[2.5px] w-[2.5px] rounded-[0.5px]", active ? "bg-white" : "bg-[#64748B]")} />
          <span className={cn("h-[2.5px] w-[2.5px] rounded-[0.5px]", active ? "bg-white" : "bg-[#64748B]")} />
          <span className={cn("h-[2.5px] w-[2.5px] rounded-[0.5px]", active ? "bg-white" : "bg-[#64748B]")} />
          <span className={cn("h-[2.5px] w-[2.5px] rounded-[0.5px]", active ? "bg-white" : "bg-[#64748B]")} />
        </span>
      ) : (
        <span className="mt-[2.5px] text-[7.5px] leading-none font-extrabold tracking-tighter tabular-nums">
          {badgeText}
        </span>
      )}
    </span>
  );
}

function MobileStoreSheetTrigger({
  variant = "dock",
}: {
  variant?: "dock" | "pill";
}) {
  const {
    visibleStores,
    selectedStoreScope,
    setSelectedStoreScope,
    canViewAllStores,
  } = useSellerStores();
  const { storeViewMode, setStoreViewMode } = useDashboardDate();
  const canManageMerchant = useCan("merchant:manage");
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (!open) {
      setQuery("");
      return;
    }
    const before = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setOpen(false);
    }
    document.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = before;
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const activeStore = visibleStores.find((s) => s.storeCode === selectedStoreScope);
  const isSplitMode = storeViewMode === "SPLIT_BY_STORE" && visibleStores.length > 1;
  const isFiltered = isSplitMode || (selectedStoreScope !== "ALL" && Boolean(activeStore));
  const shortLabel = isSplitMode
    ? "Per Store"
    : selectedStoreScope !== "ALL" && activeStore
      ? activeStore.storeCode
      : "Store";
  const active = open || isFiltered;

  const filteredStores = query.trim()
    ? visibleStores.filter((st) => {
      const q = query.trim().toLowerCase();
      return (
        st.storeName.toLowerCase().includes(q) ||
        st.storeCode.toLowerCase().includes(q) ||
        st.marketplaces.some((m) => m.channel.toLowerCase().includes(q))
      );
    })
    : visibleStores;

  const avatarPalettes = [
    "from-blue-500 to-indigo-600",
    "from-emerald-500 to-teal-600",
    "from-violet-500 to-purple-600",
    "from-amber-500 to-orange-600",
    "from-rose-500 to-pink-600",
    "from-cyan-500 to-sky-600",
  ];

  const channelPillCls = (channel: string) => {
    const c = channel.toUpperCase();
    if (c.includes("SHOPEE")) return "bg-orange-50 text-orange-700 border-orange-200/70";
    if (c.includes("TIKTOK")) return "bg-slate-900 text-white border-slate-800";
    if (c.includes("TOKOPEDIA")) return "bg-emerald-50 text-emerald-700 border-emerald-200/70";
    if (c.includes("LAZADA")) return "bg-indigo-50 text-indigo-700 border-indigo-200/70";
    return "bg-sky-50 text-sky-700 border-sky-200/70";
  };
  return (
    <>
      {variant === "dock" ? (
        <button
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={() => setOpen(true)}
          className={cn(
            "relative flex h-[46px] min-w-0 flex-1 flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
            active ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
          )}
        >
          <span className="relative">
            <Store
              className={cn(
                "h-[18px] w-[18px] transition-colors",
                active ? "text-[#007AFF]" : "text-[#475569]",
              )}
              strokeWidth={2}
            />
            {isFiltered && (
              <span className="absolute -top-0.5 -right-1 h-2 w-2 rounded-full bg-[#007AFF] ring-2 ring-[#EBF4FF]" />
            )}
          </span>
          <span className="max-w-full truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
            {shortLabel}
          </span>
        </button>
      ) : (
        <button
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={() => setOpen(true)}
          className={cn(
            "pointer-events-auto inline-flex h-11 max-w-[175px] items-center gap-1.5 rounded-full border px-3.5 text-[12px] font-semibold shadow-[0_8px_22px_rgba(15,23,42,0.14)] backdrop-blur-xl transition active:scale-95",
            active
              ? "border-[#007AFF]/35 bg-[#EBF4FF]/95 text-[#007AFF]"
              : "border-white/90 bg-white/95 text-[#1D1D1F]",
          )}
        >
          <Store className="h-4 w-4 shrink-0 text-[#007AFF]" />
          <span className="truncate">{isFiltered ? activeStore?.storeName : "Semua Store"}</span>
          <ChevronDown className="h-3.5 w-3.5 shrink-0 opacity-60" />
        </button>
      )}

      {open &&
        createPortal(
          <div
            className="fixed inset-0 z-[130] flex items-end bg-slate-950/45 backdrop-blur-[3px]"
            onClick={() => setOpen(false)}
          >
            <div
              role="dialog"
              aria-modal="true"
              aria-label="Pilih cakupan Store Seller"
              onClick={(e) => e.stopPropagation()}
              className="flex max-h-[84dvh] w-full flex-col overflow-hidden rounded-t-[28px] border-t border-white/70 bg-gradient-to-b from-white to-[#F8FAFC] shadow-[0_-16px_48px_rgba(15,23,42,0.22)]"
            >
              {/* Drag Handle */}
              <div className="pt-2.5 pb-1">
                <div className="mx-auto h-1.5 w-11 rounded-full bg-slate-200/90" aria-hidden="true" />
              </div>

              {/* Header */}
              <div className="flex items-center justify-between gap-3 border-b border-[#EEF2F7] px-4 pt-2 pb-3.5">
                <div className="flex min-w-0 items-center gap-3">
                  <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#007AFF] to-[#2563EB] text-white shadow-[0_6px_16px_rgba(0,122,255,0.28)]">
                    <Store className="h-5 w-5" />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <p className="truncate text-[15.5px] font-bold tracking-tight text-[#0F172A]">
                        Pilih Store
                      </p>
                      <span className="rounded-full bg-[#EBF4FF] px-2 py-0.5 text-[10.5px] font-bold text-[#007AFF]">
                        {visibleStores.length} Toko
                      </span>
                    </div>
                    <p className="truncate text-[11.5px] text-[#64748B]">
                      Tampilkan metrik seluruh toko atau per toko
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setOpen(false)}
                  aria-label="Tutup pilihan store"
                  className="flex h-8.5 w-8.5 shrink-0 items-center justify-center rounded-full border border-[#E6ECF5] bg-white text-[#64748B] shadow-2xs transition hover:bg-slate-50 hover:text-[#0F172A] active:scale-95"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              {/* Optional Search Bar when > 4 stores */}
              {visibleStores.length > 4 && (
                <div className="px-4 pt-3">
                  <input
                    type="search"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Cari nama toko, kode, atau marketplace…"
                    className="h-10 w-full rounded-xl border border-[#E2E8F0] bg-white px-3.5 text-[13px] text-[#0F172A] placeholder:text-[#94A3B8] focus:border-[#007AFF] focus:ring-3 focus:ring-[#007AFF]/12 focus:outline-none"
                  />
                </div>
              )}

              {/* Scrollable Store List */}
              <div className="flex-1 overflow-y-auto overscroll-contain px-4 py-3.5 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
                {visibleStores.length === 0 ? (
                  <div className="rounded-2xl border border-dashed border-[#CBD5E1] bg-white p-6 text-center">
                    <div className="mx-auto mb-2.5 flex h-11 w-11 items-center justify-center rounded-2xl bg-slate-100 text-[#64748B]">
                      <Store className="h-5 w-5" />
                    </div>
                    <p className="text-[13.5px] font-bold text-[#0F172A]">
                      {!canViewAllStores ? "Belum ada akses Store ditugaskan" : "Belum ada Store aktif"}
                    </p>
                    <p className="mt-1 text-[12px] text-[#64748B]">
                      {canViewAllStores
                        ? "Tambahkan toko pertama Anda untuk mulai memantau performa."
                        : "Hubungi admin seller untuk mendapatkan akses toko."}
                    </p>
                    {canViewAllStores && canManageMerchant && (
                      <Link
                        href="/stores"
                        onClick={() => setOpen(false)}
                        className="mt-3.5 inline-flex items-center gap-1.5 rounded-xl bg-[#007AFF] px-4 py-2 text-[12.5px] font-semibold text-white shadow-[0_4px_12px_rgba(0,122,255,0.28)]"
                      >
                        <Store className="h-3.5 w-3.5" />
                        <span>+ Buat Store</span>
                      </Link>
                    )}
                  </div>
                ) : (
                  <div className="space-y-2.5">
                    {/* Hero Card: Semua Store (Gabungan) */}
                    {(canViewAllStores || visibleStores.length > 1) && !query.trim() && (
                      <button
                        type="button"
                        onClick={() => {
                          setStoreViewMode("SINGLE");
                          setSelectedStoreScope("ALL");
                          setOpen(false);
                        }}
                        className={cn(
                          "group relative flex w-full items-center justify-between gap-3 overflow-hidden rounded-2xl border p-3.5 text-left transition-all active:scale-[0.99]",
                          selectedStoreScope === "ALL" && !isSplitMode
                            ? "border-[#007AFF] bg-gradient-to-br from-[#007AFF] via-[#0A74F0] to-[#1D4ED8] text-white shadow-[0_10px_24px_rgba(0,122,255,0.28)]"
                            : "border-[#E2E8F0] bg-white text-[#0F172A] shadow-2xs hover:border-blue-300",
                        )}
                      >
                        <div className="flex min-w-0 items-center gap-3">
                          <div
                            className={cn(
                              "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl transition",
                              selectedStoreScope === "ALL" && !isSplitMode
                                ? "bg-white/20 text-white backdrop-blur-sm"
                                : "bg-[#EBF4FF] text-[#007AFF]",
                            )}
                          >
                            <Layers className="h-5 w-5" />
                          </div>
                          <div className="min-w-0">
                            <p className="truncate text-[13.5px] font-bold">
                              {canViewAllStores ? "Semua Store (Gabungan)" : "Semua Store Diizinkan"}
                            </p>
                            <p
                              className={cn(
                                "mt-0.5 truncate text-[11.5px]",
                                selectedStoreScope === "ALL" && !isSplitMode ? "text-blue-100" : "text-[#64748B]",
                              )}
                            >
                              Konsolidasi data dari {visibleStores.length} toko aktif
                            </p>
                          </div>
                        </div>
                        <span
                          className={cn(
                            "flex h-6 w-6 shrink-0 items-center justify-center rounded-full border transition",
                            selectedStoreScope === "ALL" && !isSplitMode
                              ? "border-white/40 bg-white text-[#007AFF]"
                              : "border-[#CBD5E1] bg-transparent",
                          )}
                        >
                          {selectedStoreScope === "ALL" && !isSplitMode && <Check className="h-3.5 w-3.5" strokeWidth={3} />}
                        </span>
                      </button>
                    )}

                    {/* Multi-Store Split Card: Tampilkan Per Store dalam 1 Halaman */}
                    {visibleStores.length > 1 && !query.trim() && (
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedStoreScope("ALL");
                          setStoreViewMode("SPLIT_BY_STORE");
                          setOpen(false);
                        }}
                        className={cn(
                          "group relative flex w-full items-center justify-between gap-3 overflow-hidden rounded-2xl border p-3.5 text-left transition-all active:scale-[0.99]",
                          isSplitMode
                            ? "border-violet-600 bg-gradient-to-br from-violet-600 via-indigo-600 to-blue-600 text-white shadow-[0_10px_24px_rgba(109,40,217,0.28)]"
                            : "border-[#E2E8F0] bg-white text-[#0F172A] shadow-2xs hover:border-violet-300",
                        )}
                      >
                        <div className="flex min-w-0 items-center gap-3">
                          <div
                            className={cn(
                              "flex h-10 w-10 shrink-0 items-center justify-center rounded-xl transition",
                              isSplitMode
                                ? "bg-white/20 text-white backdrop-blur-sm"
                                : "bg-violet-50 text-violet-600",
                            )}
                          >
                            <LayoutGrid className="h-5 w-5" />
                          </div>
                          <div className="min-w-0">
                            <p className="truncate text-[13.5px] font-bold">
                              Tampilkan Per Store (Terpisah)
                            </p>
                            <p
                              className={cn(
                                "mt-0.5 truncate text-[11.5px]",
                                isSplitMode ? "text-violet-100" : "text-[#64748B]",
                              )}
                            >
                              Bandingkan {visibleStores.length} toko sekaligus dalam 1 halaman
                            </p>
                          </div>
                        </div>
                        <span
                          className={cn(
                            "flex h-6 w-6 shrink-0 items-center justify-center rounded-full border transition",
                            isSplitMode
                              ? "border-white/40 bg-white text-violet-600"
                              : "border-[#CBD5E1] bg-transparent",
                          )}
                        >
                          {isSplitMode && <Check className="h-3.5 w-3.5" strokeWidth={3} />}
                        </span>
                      </button>
                    )}

                    {/* Section label */}
                    <div className="flex items-center justify-between pt-1">
                      <span className="text-[10.5px] font-bold tracking-wider text-[#94A3B8] uppercase">
                        Daftar Toko
                      </span>
                      {canManageMerchant && (
                        <Link
                          href="/stores"
                          onClick={() => setOpen(false)}
                          className="text-[11px] font-semibold text-[#007AFF] hover:underline"
                        >
                          Kelola Toko
                        </Link>
                      )}
                    </div>

                    {/* Individual Store Cards */}
                    {filteredStores.length === 0 ? (
                      <p className="py-6 text-center text-[12.5px] text-[#64748B]">
                        Tidak ada toko yang cocok dengan &ldquo;{query}&rdquo;
                      </p>
                    ) : (
                      filteredStores.map((st, idx) => {
                        const selected = !isSplitMode && selectedStoreScope === st.storeCode;
                        const initials = st.storeName
                          .split(/\s+/)
                          .filter(Boolean)
                          .slice(0, 2)
                          .map((w) => w[0]?.toUpperCase())
                          .join("") || st.storeCode.slice(0, 2).toUpperCase();
                        const palette = avatarPalettes[idx % avatarPalettes.length];
                        const channels = Array.from(
                          new Set(st.marketplaces.map((m) => m.channel).filter(Boolean)),
                        ).slice(0, 3);
                        return (
                          <button
                            key={st.id}
                            type="button"
                            onClick={() => {
                              setStoreViewMode("SINGLE");
                              setSelectedStoreScope(st.storeCode);
                              setOpen(false);
                            }}
                            className={cn(
                              "flex w-full items-center justify-between gap-3 rounded-2xl border p-3 text-left transition-all active:scale-[0.99]",
                              selected
                                ? "border-[#007AFF] bg-[#F0F7FF] shadow-[0_4px_14px_rgba(0,122,255,0.12)]"
                                : "border-[#E6ECF5] bg-white shadow-2xs hover:border-blue-200 hover:bg-[#FAFCFF]",
                            )}
                          >
                            <div className="flex min-w-0 items-center gap-3">
                              {/* Store Initials Avatar + Status Dot */}
                              <div className="relative shrink-0">
                                <div
                                  className={cn(
                                    "flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br text-[12.5px] font-extrabold text-white shadow-xs",
                                    palette,
                                  )}
                                >
                                  {initials}
                                </div>
                                <span
                                  aria-hidden="true"
                                  className={cn(
                                    "absolute -right-0.5 -bottom-0.5 h-3 w-3 rounded-full ring-2 ring-white",
                                    st.status === "ACTIVE" ? "bg-emerald-400" : "bg-amber-400",
                                  )}
                                />
                              </div>

                              <div className="min-w-0">
                                <div className="flex items-center gap-1.5">
                                  <p
                                    className={cn(
                                      "truncate text-[13.5px] font-bold",
                                      selected ? "text-[#0056D6]" : "text-[#0F172A]",
                                    )}
                                  >
                                    {st.storeName}
                                  </p>
                                </div>
                                <div className="mt-1 flex flex-wrap items-center gap-1">
                                  <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#475569]">
                                    {st.storeCode}
                                  </span>
                                  {channels.map((ch) => (
                                    <span
                                      key={ch}
                                      className={cn(
                                        "rounded-md border px-1.5 py-0.5 text-[9.5px] font-bold",
                                        channelPillCls(ch),
                                      )}
                                    >
                                      {ch}
                                    </span>
                                  ))}
                                </div>
                              </div>
                            </div>

                            <span
                              className={cn(
                                "flex h-6 w-6 shrink-0 items-center justify-center rounded-full border transition",
                                selected
                                  ? "border-[#007AFF] bg-[#007AFF] text-white"
                                  : "border-[#CBD5E1] bg-white",
                              )}
                            >
                              {selected && <Check className="h-3.5 w-3.5" strokeWidth={3} />}
                            </span>
                          </button>
                        );
                      })
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}

function MobileBottomDock({
  pathname,
  loadingDashboard = false,
  onOpenDashboard,
}: {
  pathname: string;
  loadingDashboard?: boolean;
  onOpenDashboard?: () => void;
}) {
  const router = useRouter();
  const { t } = useLocale();
  const isDashboard = pathname === "/dashboard";
  const isOrders = pathname === "/orders" || pathname.startsWith("/orders/");
  const { dateRange, setDateRange, triggerRefresh, months, currentMonthValue } = useDashboardDate();

  const isToday = dateRange === "TODAY";
  const is7d = dateRange === "LAST_7_DAYS";
  const is30d = dateRange === "LAST_30_DAYS";
  const isMonth = dateRange === currentMonthValue;
  const isCustomOrOther = !isToday && !is7d && !is30d && !isMonth;
  return (
    <nav
      aria-label="Menu filter periode & dashboard mobile"
      className="pointer-events-none fixed inset-x-0 bottom-0 z-30 pt-4 md:hidden"
    >
      <div className="pointer-events-auto relative w-full pb-[env(safe-area-inset-bottom)]">
        {/* =================================================================
            SEAMLESS FUSED SILHOUETTE (Bottom-Flush Bar + Protruding Center Dome)
        ================================================================= */}
        {/* Layer 0: Continuous outer top border + elevation shadow */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 rounded-t-[20px] border-t border-[#D8E2F0] bg-white shadow-[0_-6px_24px_rgba(15,23,42,0.08)]"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-[16px] left-1/2 h-[60px] w-[62px] -translate-x-1/2 rounded-full border border-[#D8E2F0] bg-white shadow-[0_-8px_20px_rgba(0,122,255,0.12)]"
        />

        {/* Layer 1: Seamless white interior mask erasing internal intersecting borders */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-0 top-[1px] bottom-0 rounded-t-[19px] bg-gradient-to-b from-white via-white to-[#F8FAFF]"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute -top-[15px] left-1/2 h-[58px] w-[60px] -translate-x-1/2 rounded-full bg-white"
        />

        <div className="relative mx-auto flex h-[58px] max-w-[500px] items-center px-1.5">

          {/* =================================================================
            LEFT WING: Hari Ini | 7H | 30H
        ================================================================= */}
          <div className="relative z-20 flex min-w-0 flex-1 items-center gap-0.5 pr-1">
            <button
              type="button"
              onClick={() => setDateRange("TODAY")}
              className={cn(
                "relative flex h-[46px] min-w-0 flex-[1.3] flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
                isToday ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              <PeriodDockGlyph kind="today" active={isToday} />
              <span className="truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
                Hari Ini
              </span>
            </button>

            <button
              type="button"
              onClick={() => setDateRange("LAST_7_DAYS")}
              className={cn(
                "relative flex h-[46px] min-w-0 flex-[0.9] flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
                is7d ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              <PeriodDockGlyph kind="7d" active={is7d} />
              <span className="truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
                7H
              </span>
            </button>

            <button
              type="button"
              onClick={() => setDateRange("LAST_30_DAYS")}
              className={cn(
                "relative flex h-[46px] min-w-0 flex-[0.95] flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
                is30d ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              <PeriodDockGlyph kind="30d" active={is30d} />
              <span className="truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
                30H
              </span>
            </button>
          </div>

          {/* =================================================================
            CENTER HUB: PROViO Emblem Merged & Protruding Half-Way Up
        ================================================================= */}
          <div className="relative z-30 flex w-[60px] shrink-0 flex-col items-center justify-center">
            <button
              type="button"
              aria-label="PROViO Executive Dashboard"
              aria-busy={loadingDashboard}
              onClick={() => {
                if (isDashboard) {
                  window.scrollTo({ top: 0, behavior: "smooth" });
                  triggerRefresh();
                } else if (onOpenDashboard) {
                  onOpenDashboard();
                } else {
                  router.push("/dashboard");
                }
              }}
              className="provio-dock-hub group relative -mt-[14px] flex h-[54px] w-[54px] items-center justify-center rounded-full border border-[#007AFF]/25 bg-gradient-to-b from-white via-[#F5FAFF] to-[#E6F1FF] shadow-[0_6px_16px_rgba(0,122,255,0.25),inset_0_1.5px_2px_rgba(255,255,255,1)] ring-2 ring-[#007AFF]/10 transition-all duration-200 active:scale-92"
            >
              {loadingDashboard ? (
                <Loader2 className="h-6 w-6 animate-spin text-[#007AFF]" />
              ) : (
                <ProvioAppIcon
                  priority
                  className="h-[42px] w-[42px] drop-shadow-[0_2px_6px_rgba(0,122,255,0.22)] transition-transform duration-200 group-hover:scale-106"
                />
              )}
              <span
                aria-hidden="true"
                className="provio-dock-dot absolute top-0.5 right-0.5 h-2.5 w-2.5 rounded-full bg-emerald-400 ring-2 ring-white"
              />
            </button>
          </div>

          {/* =================================================================
            RIGHT WING: Order | Tanggal | Store
        ================================================================= */}
          <div className="relative z-20 flex min-w-0 flex-1 items-center gap-0.5 pl-1">
            <Link
              href="/orders"
              aria-current={isOrders ? "page" : undefined}
              className={cn(
                "relative flex h-[46px] min-w-0 flex-1 flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
                isOrders ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
              )}
            >
              <ClipboardList
                className={cn("h-[18px] w-[18px] transition-colors", isOrders ? "text-[#007AFF]" : "text-[#475569]")}
                strokeWidth={2}
              />
              <span className="truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
                {t("Order", "Orders")}
              </span>
            </Link>

            <DateRangeSelect
              value={dateRange}
              onChange={setDateRange}
              months={months}
              forceSheet
              className="min-w-0 flex-1"
              renderTrigger={({ open, toggle }) => {
                const active = open || isCustomOrOther;
                return (
                  <button
                    type="button"
                    aria-haspopup="dialog"
                    aria-expanded={open}
                    onClick={toggle}
                    className={cn(
                      "relative flex h-[46px] w-full min-w-0 flex-col items-center justify-center gap-1 rounded-2xl px-1 transition active:scale-96",
                      active ? "bg-[#EBF4FF] text-[#007AFF]" : "text-[#64748B] hover:text-[#0F172A]",
                    )}
                  >
                    <CalendarDays
                      className={cn(
                        "h-[18px] w-[18px] transition-colors",
                        active ? "text-[#007AFF]" : "text-[#475569]",
                      )}
                      strokeWidth={2}
                    />
                    <span className="truncate text-[9.5px] leading-none font-semibold tracking-tight whitespace-nowrap">
                      Tanggal
                    </span>
                  </button>
                );
              }}
            />

            <MobileStoreSheetTrigger variant="dock" />
          </div>
        </div>
      </div>
    </nav>
  );
}
