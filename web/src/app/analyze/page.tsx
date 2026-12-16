import { Suspense } from "react";
import { TenderAnalyzer } from "@/components/analyze/tender-analyzer";
import { Skeleton } from "@/components/ui/skeleton";

export default function AnalyzePage() {
  return (
    <Suspense
      fallback={
        <div className="flex flex-col gap-4">
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-72 w-full" />
        </div>
      }
    >
      <TenderAnalyzer />
    </Suspense>
  );
}
