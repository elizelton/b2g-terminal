import { CheckCircle2, Gauge, Scale, ShieldAlert, XCircle, AlertTriangle } from "lucide-react";
import { Badge } from "@/components/ui/badge";

export interface DecisionScorecardProps {
  verdict: "GO" | "AVALIAR" | "NO-GO";
  liquidityScore: number;
  marginScore: number;
  competitionScore: number;
  liquidityNote: string;
  marginNote: string;
  competitionNote: string;
}

export function DecisionScorecard({
  verdict,
  liquidityScore,
  marginScore,
  competitionScore,
  liquidityNote,
  marginNote,
  competitionNote,
}: DecisionScorecardProps) {
  const verdictMeta =
    verdict === "GO"
      ? {
          badge: "positive" as const,
          label: "GO · ALTA ATRATIVIDADE",
          icon: CheckCircle2,
        }
      : verdict === "AVALIAR"
        ? {
            badge: "warning" as const,
            label: "AVALIAR · MARGEM APERTADA",
            icon: AlertTriangle,
          }
        : {
            badge: "critical" as const,
            label: "NO-GO · RISCO ELEVADO",
            icon: XCircle,
          };

  const VerdictIcon = verdictMeta.icon;

  const pillars = [
    {
      label: "Pagador (Liquidez)",
      score: liquidityScore,
      note: liquidityNote,
      icon: Gauge,
    },
    {
      label: "Margem (vs p50)",
      score: marginScore,
      note: marginNote,
      icon: Scale,
    },
    {
      label: "Brecha Competitiva",
      score: competitionScore,
      note: competitionNote,
      icon: ShieldAlert,
    },
  ];

  const barColor = (score: number) =>
    score >= 75 ? "bg-positive" : score >= 55 ? "bg-action" : score >= 40 ? "bg-warning" : "bg-critical";

  return (
    <div className="flex flex-col gap-3 rounded-md border border-border-default bg-surface p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary">
          Scorecard de Decisão
        </span>
        <Badge variant={verdictMeta.badge}>
          <VerdictIcon size={11} strokeWidth={1.75} />
          {verdictMeta.label}
        </Badge>
      </div>

      <div className="flex flex-col gap-2.5">
        {pillars.map((p) => {
          const Icon = p.icon;
          return (
            <div key={p.label} className="flex flex-col gap-1">
              <div className="flex items-center justify-between text-[12px]">
                <span className="inline-flex items-center gap-1.5 text-text-primary">
                  <Icon size={13} strokeWidth={1.5} className="text-text-secondary" />
                  {p.label}
                </span>
                <div className="flex items-center gap-2 font-mono-num text-[11px]">
                  <span className="text-text-muted">{p.note}</span>
                  <span className="font-semibold text-text-primary">{p.score}/100</span>
                </div>
              </div>
              <div className="h-1.5 w-full overflow-hidden rounded-full bg-subtle">
                <div
                  className={`h-full rounded-full ${barColor(p.score)}`}
                  style={{ width: `${Math.max(4, Math.min(100, p.score))}%` }}
                />
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
