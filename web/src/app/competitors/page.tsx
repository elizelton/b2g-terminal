import { Suspense } from "react";
import { CompetitorXRay } from "@/components/competitors/competitor-xray";
import { Skeleton } from "@/components/ui/skeleton";

export default function CompetitorsPage() {
  return (
    <Suspense
      fallback={
        <div className="flex flex-col gap-4">
          <Skeleton className="h-10 w-80" />
          <Skeleton className="h-64 w-full" />
        </div>
      }
    >
      <CompetitorXRay />
    </Suspense>
  );
}
