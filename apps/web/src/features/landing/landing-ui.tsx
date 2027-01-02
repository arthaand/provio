// Shared building blocks of the landing page sections.

export const glassCard =
  "rounded-[22px] border border-white/70 bg-white/60 shadow-[0_0_0_0.5px_rgba(0,0,0,0.05),0_12px_36px_rgba(0,0,0,0.08)] backdrop-blur-xl";

export function SectionHeading({ eyebrow, title, body }: { eyebrow: string; title: string; body: string }) {
  return (
    <div className="mx-auto max-w-2xl text-center">
      <p className="text-[12px] font-semibold tracking-[0.16em] text-[#007AFF] uppercase">{eyebrow}</p>
      <h2 className="mt-2 text-[28px] leading-tight font-bold tracking-[-0.025em] text-[#1D1D1F] sm:text-[36px]">
        {title}
      </h2>
      <p className="mt-3 text-[15px] leading-relaxed text-[#6E6E73] sm:text-[16px]">{body}</p>
    </div>
  );
}
