import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium leading-tight border font-mono-num whitespace-nowrap",
  {
    variants: {
      variant: {
        neutral: "bg-subtle text-text-secondary border-border-default",
        action: "bg-action/12 text-action border-action/28",
        positive: "bg-positive/12 text-positive border-positive/28",
        warning: "bg-warning/12 text-warning border-warning/28",
        critical: "bg-critical/14 text-critical border-critical/30",
      },
    },
    defaultVariants: {
      variant: "neutral",
    },
  },
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
