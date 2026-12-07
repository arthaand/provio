/** Root loading screen, shown while a route segment streams in. */
export default function RootLoading() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-[#F4F7FB]">
      <div className="flex items-center gap-3 rounded-2xl border border-[#E2E8F0] bg-white px-5 py-3.5 shadow-sm">
        <span className="h-5 w-5 animate-spin rounded-full border-2 border-[#007AFF] border-t-transparent" />
        <span className="text-[13px] font-semibold text-[#1E293B]">Memuat PROViO...</span>
      </div>
    </div>
  );
}
