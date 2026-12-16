import { Suspense } from "react";
import { TenderComparator } from "@/components/compare/tender-comparator";
import { Skeleton } from "@/components/ui/skeleton";

export default function ComparePage() {
  return (
    <Suspense
      fallback={
        <div className="flex flex-col gap-4">
          <Skeleton className="h-14 w-full" />
          <Skeleton className="h-80 w-full" />
        </div>
      }
    >
      <TenderComparator />
    </Suspense>
  );
}
