import { Suspense } from "react";
import { TenderAnalyzer } from "@/components/analyze/tender-analyzer";
import { Skeleton } from "@/components/ui/skeleton";

export default function AnalyzePage() {
  return (
    <Suspense
      fallback={
        <div className="space-y-6 pb-24">
          <div className="space-y-3 border-b border-[#CECECE] pb-5">
            <Skeleton className="h-4 w-64 bg-[#F3F3F3]" />
            <Skeleton className="h-10 w-80 bg-[#F3F3F3]" />
            <Skeleton className="h-5 w-full max-w-2xl bg-[#F3F3F3]" />
          </div>
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
            <div className="space-y-4 lg:col-span-8">
              <Skeleton className="h-44 w-full bg-[#F4F8FB]" />
              <Skeleton className="h-64 w-full bg-[#F3F3F3]" />
            </div>
            <div className="space-y-4 lg:col-span-4">
              <Skeleton className="h-40 w-full bg-[#FFFDF2]" />
              <Skeleton className="h-52 w-full bg-[#F3F3F3]" />
            </div>
          </div>
        </div>
      }
    >
      <TenderAnalyzer />
    </Suspense>
  );
}
