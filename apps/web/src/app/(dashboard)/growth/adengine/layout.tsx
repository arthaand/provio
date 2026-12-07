import { AdEngineScopedLayout } from "@/features/growth/adengine-scoped-layout";

export default function GrowthAdEngineLayout({ children }: { children: React.ReactNode }) {
  return <AdEngineScopedLayout>{children}</AdEngineScopedLayout>;
}
