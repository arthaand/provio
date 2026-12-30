import { canEncodeCode128, encodeCode128 } from "@/lib/print/code128";

const QUIET_MODULES = 10;

/**
 * A Code 128 barcode as SVG. It scales to the width of its box; `height` is
 * the bar height in CSS units (mm on labels). Text that set B cannot encode is
 * shown as plain text instead.
 */
export function Code128Barcode({
  value,
  height = "14mm",
  showText = true,
  className,
}: {
  value: string;
  height?: string;
  showText?: boolean;
  className?: string;
}) {
  if (!canEncodeCode128(value)) {
    return <p className="font-mono text-[11px] font-bold">{value || "—"}</p>;
  }
  const widths = encodeCode128(value);
  const total = widths.reduce((a, b) => a + b, 0) + 2 * QUIET_MODULES;
  const bars: { x: number; w: number }[] = [];
  let x = QUIET_MODULES;
  widths.forEach((w, i) => {
    if (i % 2 === 0) bars.push({ x, w });
    x += w;
  });
  return (
    <div className={className}>
      <svg
        role="img"
        aria-label={`Barcode ${value}`}
        viewBox={`0 0 ${total} 100`}
        preserveAspectRatio="none"
        shapeRendering="crispEdges"
        style={{ width: "100%", height, display: "block" }}
      >
        <rect x={0} y={0} width={total} height={100} fill="#fff" />
        {bars.map((b) => (
          <rect key={b.x} x={b.x} y={0} width={b.w} height={100} fill="#000" />
        ))}
      </svg>
      {showText ? <p className="mt-[0.5mm] text-center font-mono text-[10px] font-bold tracking-wider">{value}</p> : null}
    </div>
  );
}
