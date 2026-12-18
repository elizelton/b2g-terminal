import { Suspense } from "react";
import { RegionalRadar } from "@/components/radar/regional-radar";
import { Skeleton } from "@/components/ui/skeleton";

export default function HomePage() {
  return (
    <Suspense
      fallback={
        <div className="space-y-6">
          <div className="space-y-2">
            <Skeleton className="h-11 w-80 max-w-full" />
            <Skeleton className="h-5 w-[540px] max-w-full" />
          </div>
          <Skeleton className="h-12 w-full" />
          <div className="flex flex-wrap gap-2">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-9 w-44" />
            ))}
          </div>
          <Skeleton className="h-96 w-full" />
        </div>
      }
    >
      <RegionalRadar />
    </Suspense>
  );
}
