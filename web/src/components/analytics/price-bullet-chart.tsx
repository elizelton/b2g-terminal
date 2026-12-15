"use client";

import { ArrowDownRight, ArrowUpRight, Crosshair, Scale } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { formatBRL, formatPercent } from "@/lib/format";

export interface PriceBulletProps {
  title: string;
  code: string;
  min: number;
  p25: number;
  p50: number;
  p75: number;
  max: number;
  ceiling: number;
  ceilingLabel?: string;
  userBid: number;
  onUserBidChange?: (v: number) => void;
  benchmarkDeltaPct?: number;
  benchmarkLabel?: string;
}

export function PriceBulletChart({
  title,
  code,
  min,
  p25,
  p50,
  p75,
  max,
  ceiling,
  ceilingLabel = "Teto PMVG",
  userBid,
  onUserBidChange,
  benchmarkDeltaPct = -6.4,
  benchmarkLabel = "vs Média Brasil",
}: PriceBulletProps) {
  const span = Math.max(max - min, 0.01);
  const pos = (v: number) => Math.max(0, Math.min(100, ((v - min) / span) * 100));

  const p25Left = pos(p25);
  const p75Right = pos(p75);
  const p50Pos = pos(p50);
  const ceilingPos = pos(ceiling);
  const bidPos = pos(userBid);

  const deltaVsP50 = ((userBid - p50) / p50) * 100;
  const verdict =
    userBid > ceiling
      ? { label: "ACIMA DO TETO", variant: "critical" as const }
      : userBid <= p50
        ? { label: "ZONA VENCEDORA", variant: "positive" as const }
        : userBid <= p75
          ? { label: "COMPETITIVO", variant: "action" as const }
          : { label: "RISCO PERDA", variant: "warning" as const };

  return (
    <div className="flex flex-col gap-3 rounded-md border border-border-default bg-surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Scale size={14} strokeWidth={1.5} className="text-action" />
          <span className="text-sm font-semibold tracking-[-0.01em] text-text-primary">
            {title}
          </span>
          <Badge variant="neutral">{code}</Badge>
        </div>
        <div className="flex items-center gap-1.5">
          <Badge variant={verdict.variant}>{verdict.label}</Badge>
          <Badge variant={benchmarkDeltaPct <= 0 ? "positive" : "warning"}>
            {benchmarkDeltaPct <= 0 ? (
              <ArrowDownRight size={11} strokeWidth={1.75} />
            ) : (
              <ArrowUpRight size={11} strokeWidth={1.75} />
            )}
            {formatPercent(benchmarkDeltaPct, true)} {benchmarkLabel}
          </Badge>
        </div>
      </div>

      {/* Bullet Track */}
      <div className="pt-5 pb-2">
        <div className="relative h-3 w-full rounded bg-subtle">
          {/* Zona Interquartil p25 -> p75 */}
          <div
            className="absolute top-0 bottom-0 rounded-sm bg-action/25 border-x border-action/60"
            style={{ left: `${p25Left}%`, width: `${Math.max(p75Right - p25Left, 2)}%` }}
            title={`Zona p25–p75: ${formatBRL(p25)} a ${formatBRL(p75)}`}
          />
          {/* Zona Vencedora min -> p50 */}
          <div
            className="absolute top-0 bottom-0 rounded-l bg-positive/25"
            style={{ left: `${p25Left}%`, width: `${Math.max(p50Pos - p25Left, 1)}%` }}
          />
          {/* Mediana p50 */}
          <div
            className="absolute -top-1 -bottom-1 w-0.5 bg-positive"
            style={{ left: `${p50Pos}%` }}
            title={`Mediana p50: ${formatBRL(p50)}`}
          />
          {/* Teto / Estimado */}
          <div
            className="absolute -top-1 -bottom-1 w-0.5 bg-critical"
            style={{ left: `${ceilingPos}%` }}
            title={`${ceilingLabel}: ${formatBRL(ceiling)}`}
          />
          {/* Pin do Lance do Usuario */}
          <div
            className="absolute -top-4 flex -translate-x-1/2 flex-col items-center transition-all"
            style={{ left: `${bidPos}%` }}
          >
            <Crosshair size={13} strokeWidth={2} className="text-text-primary" />
            <div className="h-4 w-0.5 bg-text-primary" />
          </div>
        </div>

        {/* Escala numérica */}
        <div className="mt-2.5 grid grid-cols-5 gap-1 font-mono-num text-[11px]">
          <div>
            <div className="text-text-muted">MIN</div>
            <div className="text-text-secondary">{formatBRL(min)}</div>
          </div>
          <div>
            <div className="text-text-muted">P25</div>
            <div className="text-text-secondary">{formatBRL(p25)}</div>
          </div>
          <div>
            <div className="text-positive">P50 (MED)</div>
            <div className="font-semibold text-text-primary">{formatBRL(p50)}</div>
          </div>
          <div>
            <div className="text-text-muted">P75</div>
            <div className="text-text-secondary">{formatBRL(p75)}</div>
          </div>
          <div className="text-right">
            <div className="text-critical">{ceilingLabel.toUpperCase()}</div>
            <div className="text-text-primary">{formatBRL(ceiling)}</div>
          </div>
        </div>
      </div>

      {/* Simulador inline */}
      {onUserBidChange ? (
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border-default pt-3">
          <div className="flex items-center gap-2 text-[12px]">
            <span className="text-text-secondary">Simular seu lance:</span>
            <span className="font-mono-num font-semibold text-text-primary">
              {formatBRL(userBid)}
            </span>
            <span
              className={`font-mono-num text-[11px] ${
                deltaVsP50 <= 0 ? "text-positive" : "text-warning"
              }`}
            >
              ({formatPercent(deltaVsP50, true)} vs p50)
            </span>
          </div>
          <input
            type="range"
            min={min}
            max={max}
            step={Math.max((max - min) / 100, 0.01)}
            value={userBid}
            onChange={(e) => onUserBidChange(Number(e.target.value))}
            aria-label="Simular lance unitario"
            className="h-1.5 w-44 cursor-pointer accent-action"
          />
        </div>
      ) : null}
    </div>
  );
}
