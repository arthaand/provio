"use client";

import { useRef } from "react";
import { useStackTableLabels } from "@/components/ui/stack-table";
import { cn } from "@/lib/utils/format";

/**
 * Wraps a plain <table> so phones show it as one card per row (see `.stack-table`
 * in globals.css); from md up it stays a normal table. Column names come from
 * the table header.
 */
export function StackTableWrap({ className, children }: { className?: string; children: React.ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  useStackTableLabels(ref);
  return (
    <div ref={ref}>
      <div className={cn("stack-table", className)}>{children}</div>
    </div>
  );
}
