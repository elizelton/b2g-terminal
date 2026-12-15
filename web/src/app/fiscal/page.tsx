import { Suspense } from "react";
import { FiscalScoreView } from "@/components/fiscal/fiscal-score-view";
import { Skeleton } from "@/components/ui/skeleton";

export default function FiscalPage() {
  return (
    <Suspense
      fallback={
        <div className="flex flex-col gap-4">
          <Skeleton className="h-10 w-80" />
          <Skeleton className="h-72 w-full" />
        </div>
      }
    >
      <FiscalScoreView />
    </Suspense>
  );
}
