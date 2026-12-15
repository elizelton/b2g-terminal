import type { LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

interface KPICardProps {
  label: string;
  value: string;
  title?: string;
  meta?: string;
  icon?: LucideIcon;
  tone?: "neutral" | "action" | "positive" | "warning" | "critical";
  sparkline?: number[];
  active?: boolean;
  onClick?: () => void;
  className?: string;
}

const toneText: Record<NonNullable<KPICardProps["tone"]>, string> = {
  neutral: "text-text-secondary",
  action: "text-action",
  positive: "text-positive",
  warning: "text-warning",
  critical: "text-critical",
};

const toneStroke: Record<NonNullable<KPICardProps["tone"]>, string> = {
  neutral: "#71717A",
  action: "#38BDF8",
  positive: "#34D399",
  warning: "#FBBF24",
  critical: "#FB7185",
};

function MiniSparkline({ data, color }: { data: number[]; color: string }) {
  if (data.length < 2) return null;
  const min = Math.min(...data);
  const max = Math.max(...data);
  const range = max - min || 1;
  const w = 72;
  const h = 24;
  const points = data
    .map((v, i) => {
      const x = (i / (data.length - 1)) * w;
      const y = h - ((v - min) / range) * (h - 4) - 2;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(" ");

  return (
    <svg
      width={w}
      height={h}
      viewBox={`0 0 ${w} ${h}`}
      className="shrink-0 overflow-visible"
      aria-hidden="true"
    >
      <polyline
        fill="none"
        stroke={color}
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
        points={points}
      />
    </svg>
  );
}

export function KPICard({
  label,
  value,
  title,
  meta,
  icon: Icon,
  tone = "neutral",
  sparkline,
  active,
  onClick,
  className,
}: KPICardProps) {
  const interactive = typeof onClick === "function";
  const Tag = interactive ? "button" : "div";

  return (
    <Tag
      type={interactive ? "button" : undefined}
      onClick={onClick}
      className={cn(
        "flex flex-col justify-between gap-2.5 rounded-md border border-border-default bg-surface p-4 text-left transition-colors hover:border-border-strong",
        interactive && "cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-action",
        active && "border-action bg-elevated/70",
        className,
      )}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary">
          {label}
        </span>
        {Icon ? (
          <span className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-border-default bg-canvas/80">
            <Icon size={14} strokeWidth={1.5} className={toneText[tone]} />
          </span>
        ) : null}
      </div>

      <div className="flex items-end justify-between gap-3">
        <span
          title={title}
          className="font-mono-num text-2xl font-semibold leading-none tracking-[-0.02em] text-text-primary"
        >
          {value}
        </span>
        {sparkline ? <MiniSparkline data={sparkline} color={toneStroke[tone]} /> : null}
      </div>

      {meta ? (
        <span className={cn("font-mono-num text-[11px]", toneText[tone])}>
          {meta}
        </span>
      ) : null}
    </Tag>
  );
}
