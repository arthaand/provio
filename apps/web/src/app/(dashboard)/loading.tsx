export default function DashboardLoading() {
  return (
    <div className="space-y-5 animate-pulse">
      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <div className="h-3 w-40 rounded bg-[#E2E8F0]" />
        <div className="mt-2.5 h-6 w-72 rounded bg-[#CBD5E1]" />
        <div className="mt-2 h-3.5 w-96 max-w-full rounded bg-[#E2E8F0]" />
      </div>

      <div className="grid grid-cols-2 gap-3.5 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="rounded-2xl border border-[#E6ECF5] bg-white p-4">
            <div className="h-3 w-24 rounded bg-[#E2E8F0]" />
            <div className="mt-3 h-7 w-28 rounded bg-[#CBD5E1]" />
            <div className="mt-2 h-3 w-36 rounded bg-[#F1F5F9]" />
          </div>
        ))}
      </div>

      <div className="rounded-2xl border border-[#E6ECF5] bg-white p-5">
        <div className="mb-4 flex items-center justify-between">
          <div className="h-9 w-64 rounded-xl bg-[#F1F5F9]" />
          <div className="h-9 w-36 rounded-xl bg-[#F1F5F9]" />
        </div>
        <div className="space-y-3">
          {[1, 2, 3, 4, 5, 6].map((row) => (
            <div key={row} className="h-11 w-full rounded-xl bg-[#F8FAFC]" />
          ))}
        </div>
      </div>
    </div>
  );
}
