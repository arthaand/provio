import { AdEngineScopedLayout } from "@/features/growth/adengine-scoped-layout";

export default function GrowthAdCostLayout({ children }: { children: React.ReactNode }) {
  return <AdEngineScopedLayout>{children}</AdEngineScopedLayout>;
}
