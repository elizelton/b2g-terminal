import { Suspense } from "react";
import { PriceIntelligence } from "@/components/prices/price-intelligence";
import { Skeleton } from "@/components/ui/skeleton";

export default function PricesPage() {
  return (
    <Suspense
      fallback={
        <div className="flex flex-col gap-4">
          <Skeleton className="h-10 w-80" />
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-12">
            <Skeleton className="h-80 w-full lg:col-span-7" />
            <Skeleton className="h-80 w-full lg:col-span-5" />
          </div>
        </div>
      }
    >
      <PriceIntelligence />
    </Suspense>
  );
}
