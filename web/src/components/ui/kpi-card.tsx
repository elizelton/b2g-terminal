import { cn } from "@/lib/utils";

interface KPICardProps {
  label: string;
  value: string;
  title?: string;
  meta?: string;
  tone?: "neutral" | "positive" | "warning" | "critical";
  className?: string;
}

const toneClasses: Record<NonNullable<KPICardProps["tone"]>, string> = {
  neutral: "text-text-secondary",
  positive: "text-positive",
  warning: "text-warning",
  critical: "text-critical",
};

// Segue DESIGN.md Anti-Slop Rule #2: sem icones em bolinhas coloridas ou sombras.
export function KPICard({
  label,
  value,
  title,
  meta,
  tone = "neutral",
  className,
}: KPICardProps) {
  return (
    <div
      className={cn(
        "flex flex-col justify-between gap-1.5 rounded-md border border-border-default bg-surface p-4",
        className,
      )}
    >
      <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary">
        {label}
      </span>
      <span
        title={title}
        className="font-mono-num text-2xl font-semibold leading-tight tracking-[-0.02em] text-text-primary"
      >
        {value}
      </span>
      {meta ? (
        <span className={cn("font-mono-num text-[11px]", toneClasses[tone])}>
          {meta}
        </span>
      ) : null}
    </div>
  );
}
