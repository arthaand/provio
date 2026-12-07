import { Inbox, LoaderCircle } from "lucide-react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

// QueryState renders the loading, error and empty states shared by every page.
export function QueryState({
  isLoading,
  error,
  isEmpty,
  emptyTitle,
  emptyHint,
  onRetry,
  children,
}: {
  isLoading: boolean;
  error: unknown;
  isEmpty?: boolean;
  emptyTitle?: string;
  emptyHint?: React.ReactNode;
  onRetry?: () => void;
  children: React.ReactNode;
}) {
  if (isLoading) {
    return (
      <div className="flex items-center justify-center gap-2 py-12 text-sm text-navy-500" role="status">
        <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden />
        Memuat data…
      </div>
    );
  }
  if (error) {
    return (
      <div className="p-5">
        <Alert tone="error" title="Gagal memuat data">
          <p>{errorMessage(error)}</p>
          {onRetry && (
            <Button variant="outline" size="sm" className="mt-2" onClick={onRetry}>
              Coba lagi
            </Button>
          )}
        </Alert>
      </div>
    );
  }
  if (isEmpty) {
    return (
      <div className="flex flex-col items-center gap-2 px-5 py-12 text-center">
        <Inbox className="h-8 w-8 text-navy-300" aria-hidden />
        <p className="text-sm font-medium text-navy-700">{emptyTitle ?? "Belum ada data"}</p>
        {emptyHint && <div className="max-w-md text-sm text-navy-500">{emptyHint}</div>}
      </div>
    );
  }
  return <>{children}</>;
}
