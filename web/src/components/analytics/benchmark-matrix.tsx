import { ArrowDownRight, ArrowUpRight, GitCompareArrows } from "lucide-react";
import { Badge } from "@/components/ui/badge";

interface BenchmarkRow {
  metric: string;
  primary: string;
  secondary: string;
  baseline: string;
  deltaPct: number;
  positiveWhenLower?: boolean;
}

const ROWS: BenchmarkRow[] = [
  {
    metric: "Ticket Médio",
    primary: "R$ 1,13M",
    secondary: "R$ 859k",
    baseline: "R$ 920k",
    deltaPct: 22.8,
  },
  {
    metric: "Desconto Médio",
    primary: "-18,4%",
    secondary: "-14,2%",
    baseline: "-16,9%",
    deltaPct: -1.5,
    positiveWhenLower: true,
  },
  {
    metric: "Score Liquidez",
    primary: "86,4 (A)",
    secondary: "74,1 (B)",
    baseline: "68,0 (B)",
    deltaPct: 27.1,
  },
  {
    metric: "Vitórias ME/EPP",
    primary: "62,0%",
    secondary: "71,5%",
    baseline: "58,4%",
    deltaPct: 3.6,
  },
];

export function BenchmarkMatrix() {
  return (
    <div className="flex flex-col gap-3 rounded-md border border-border-default bg-surface p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <GitCompareArrows size={14} strokeWidth={1.5} className="text-action" />
          <h3 className="text-sm font-semibold tracking-[-0.01em] text-text-primary">
            Benchmarking Regional
          </h3>
        </div>
        <Badge variant="neutral">PG × Castro × PR</Badge>
      </div>

      <div className="grid grid-cols-12 border-b border-border-default pb-1.5 text-[10px] font-medium uppercase tracking-[0.05em] text-text-muted">
        <span className="col-span-4">Indicador</span>
        <span className="col-span-3 text-right text-text-primary">Ponta Grossa</span>
        <span className="col-span-2 text-right">Castro</span>
        <span className="col-span-3 text-right">vs Média PR</span>
      </div>

      <div className="flex flex-col divide-y divide-border-default/60">
        {ROWS.map((r) => {
          const isGood = r.positiveWhenLower ? r.deltaPct <= 0 : r.deltaPct >= 0;
          return (
            <div
              key={r.metric}
              className="grid grid-cols-12 items-center py-2 text-[12px]"
            >
              <span className="col-span-4 text-text-secondary">{r.metric}</span>
              <span className="col-span-3 text-right font-mono-num font-semibold text-text-primary">
                {r.primary}
              </span>
              <span className="col-span-2 text-right font-mono-num text-text-secondary">
                {r.secondary}
              </span>
              <span
                className={`col-span-3 inline-flex items-center justify-end gap-0.5 font-mono-num text-[11px] ${
                  isGood ? "text-positive" : "text-warning"
                }`}
              >
                {r.deltaPct >= 0 ? (
                  <ArrowUpRight size={12} strokeWidth={1.75} />
                ) : (
                  <ArrowDownRight size={12} strokeWidth={1.75} />
                )}
                {r.deltaPct > 0 ? "+" : ""}
                {r.deltaPct.toFixed(1).replace(".", ",")}%
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}
