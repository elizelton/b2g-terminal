"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Bookmark,
  Check,
  CheckCircle2,
  GitCompareArrows,
  Kanban,
  Lock,
  RefreshCw,
  Scale,
  TrendingUp,
  Trophy,
  XCircle,
  type LucideIcon,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { KPICard } from "@/components/ui/kpi-card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionStatus,
  type RegionalTenderRow,
  type TenderDecisionRecord,
} from "@/lib/api";
import { formatCompactBRL, formatDateBR, formatInteger } from "@/lib/format";
import { cn } from "@/lib/utils";

interface ColumnSpec {
  id: DecisionStatus;
  title: string;
  subtitle: string;
  icon: LucideIcon;
  badgeVariant: "positive" | "action" | "neutral" | "critical";
  nextStatus?: DecisionStatus;
  nextLabel?: string;
}

const COLUMNS: ColumnSpec[] = [
  {
    id: "watching",
    title: "Acompanhando",
    subtitle: "Em triagem e validação de escopo",
    icon: Bookmark,
    badgeVariant: "positive",
    nextStatus: "bidding",
    nextLabel: "Mover p/ Proposta",
  },
  {
    id: "bidding",
    title: "Em Proposta",
    subtitle: "Lance definido e documentação ativa",
    icon: Scale,
    badgeVariant: "action",
    nextStatus: "won",
    nextLabel: "Marcar Ganho",
  },
  {
    id: "won",
    title: "Ganhos",
    subtitle: "Licitações homologadas",
    icon: Trophy,
    badgeVariant: "positive",
  },
  {
    id: "discarded",
    title: "Descartados",
    subtitle: "Fora de margem ou perfil",
    icon: XCircle,
    badgeVariant: "critical",
    nextStatus: "watching",
    nextLabel: "Reabrir",
  },
];

export function DecisionPipeline() {
  const router = useRouter();
  const { user, hasRole } = useAuth();
  const { workspace } = useWorkspace();
  const queryClient = useQueryClient();
  const canEdit = hasRole("analyst", "admin");
  const tenantId = user?.tenant_id ?? "";
  const [compareIds, setCompareIds] = useState<string[]>([]);

  const toggleCompare = (nc: string) => {
    setCompareIds((prev) => {
      if (prev.includes(nc)) return prev.filter((id) => id !== nc);
      if (prev.length >= 4) return prev;
      return [...prev, nc];
    });
  };

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", tenantId],
    queryFn: () => b2gApi.listDecisions(tenantId),
    enabled: Boolean(tenantId),
  });

  const tendersQuery = useQuery({
    queryKey: ["pipeline-tenders", workspace.uf, workspace.ibge_codes.join(",")],
    queryFn: () =>
      b2gApi.regionTenders({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 100,
      }),
  });

  const tenderMap = useMemo(() => {
    const m = new Map<string, RegionalTenderRow>();
    for (const t of tendersQuery.data?.tenders ?? []) {
      m.set(t.numero_controle_pncp, t);
    }
    return m;
  }, [tendersQuery.data]);

  const moveMutation = useMutation({
    mutationFn: ({
      rec,
      newStatus,
    }: {
      rec: TenderDecisionRecord;
      newStatus: DecisionStatus;
    }) =>
      b2gApi.putDecision(tenantId, {
        numero_controle_pncp: rec.numero_controle_pncp,
        status: newStatus,
        target_bid_value: rec.target_bid_value,
        notes: rec.notes,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["tenant-decisions", tenantId] });
    },
  });

  const decisions = useMemo(
    () => decisionsQuery.data?.decisions ?? [],
    [decisionsQuery.data],
  );

  const grouped = useMemo(() => {
    const map: Record<DecisionStatus, TenderDecisionRecord[]> = {
      watching: [],
      bidding: [],
      won: [],
      discarded: [],
    };
    for (const d of decisions) {
      if (map[d.status]) {
        map[d.status].push(d);
      }
    }
    return map;
  }, [decisions]);

  const activeVolume = useMemo(() => {
    let sum = 0;
    for (const d of [...grouped.watching, ...grouped.bidding]) {
      const t = tenderMap.get(d.numero_controle_pncp);
      sum += d.target_bid_value > 0 ? d.target_bid_value : (t?.valor_total_estimado ?? 0);
    }
    return sum;
  }, [grouped, tenderMap]);

  const wonVolume = useMemo(() => {
    let sum = 0;
    for (const d of grouped.won) {
      const t = tenderMap.get(d.numero_controle_pncp);
      sum += d.target_bid_value > 0 ? d.target_bid_value : (t?.valor_total_estimado ?? 0);
    }
    return sum;
  }, [grouped.won, tenderMap]);

  return (
    <div className="flex flex-col gap-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <Kanban size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
              Funil de Decisão · {workspace.region_name}
            </h1>
            <p className="font-mono-num text-[11px] text-text-muted">
              ESTEIRA COMPARTILHADA DA EQUIPE · {formatInteger(decisions.length)} EDITAIS TRIADOS
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {!canEdit ? (
            <Badge variant="neutral">
              <Lock size={11} /> Somente leitura
            </Badge>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            onClick={() => void decisionsQuery.refetch()}
          >
            <RefreshCw
              size={13}
              strokeWidth={1.5}
              className={decisionsQuery.isFetching ? "animate-spin" : undefined}
            />
            Atualizar
          </Button>
          <Link href="/">
            <Button size="sm">
              Explorar Oportunidades
              <ArrowRight size={13} strokeWidth={1.5} />
            </Button>
          </Link>
        </div>
      </div>

      {/* Resumo Executivo */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <KPICard
          label="Volume em Disputa"
          value={formatCompactBRL(activeVolume)}
          meta={`${grouped.watching.length + grouped.bidding.length} oportunidades ativas`}
          icon={TrendingUp}
          tone="action"
        />
        <KPICard
          label="Em Proposta"
          value={formatInteger(grouped.bidding.length)}
          meta="Prontas ou em precificação"
          icon={Scale}
          tone="positive"
        />
        <KPICard
          label="Acompanhando"
          value={formatInteger(grouped.watching.length)}
          meta="Em análise pela equipe"
          icon={Bookmark}
          tone="neutral"
        />
        <KPICard
          label="Ganhos"
          value={formatInteger(grouped.won.length)}
          meta={wonVolume > 0 ? `Total ${formatCompactBRL(wonVolume)}` : `${grouped.discarded.length} descartados`}
          icon={CheckCircle2}
          tone="positive"
        />
      </section>

      {/* Board Kanban em 4 Colunas */}
      {decisionsQuery.isLoading ? (
        <div className="grid grid-cols-1 gap-3 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-72 w-full" />
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 lg:grid-cols-4">
          {COLUMNS.map((col) => {
            const Icon = col.icon;
            const list = grouped[col.id];
            return (
              <Card key={col.id} className="flex flex-col">
                <CardHeader className="border-b border-border-default pb-3">
                  <div className="flex items-center justify-between gap-2">
                    <CardTitle className="flex items-center gap-1.5 text-[13px]">
                      <Icon size={14} strokeWidth={1.5} className="text-action" />
                      {col.title}
                    </CardTitle>
                    <Badge variant={col.badgeVariant}>{list.length}</Badge>
                  </div>
                  <p className="text-[11px] text-text-muted">{col.subtitle}</p>
                </CardHeader>

                <CardContent className="flex flex-1 flex-col gap-2.5 pt-3">
                  {list.length === 0 ? (
                    <div className="rounded-md border border-dashed border-border-default p-4 text-center text-[11px] text-text-muted">
                      Nenhum edital nesta etapa.
                    </div>
                  ) : (
                    list.map((rec) => {
                      const tender = tenderMap.get(rec.numero_controle_pncp);
                      const checked = compareIds.includes(rec.numero_controle_pncp);
                      return (
                        <div
                          key={rec.numero_controle_pncp}
                          className={cn(
                            "flex flex-col gap-2 rounded-md border bg-canvas p-3 transition-colors",
                            checked
                              ? "border-action bg-action/5"
                              : "border-border-default hover:border-border-strong",
                          )}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0 flex-1">
                              <div className="truncate text-[12px] font-medium text-text-primary">
                                {tender?.orgao_razao_social || rec.numero_controle_pncp}
                              </div>
                            </div>
                            <button
                              type="button"
                              title="Selecionar para comparar"
                              onClick={() => toggleCompare(rec.numero_controle_pncp)}
                              className={cn(
                                "mt-0.5 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded border cursor-pointer",
                                checked
                                  ? "border-action bg-action text-canvas"
                                  : "border-border-strong bg-surface text-transparent hover:border-action",
                              )}
                            >
                              <Check size={10} strokeWidth={2.5} />
                            </button>
                          </div>
                          {tender ? (
                            <p className="line-clamp-2 text-[11px] leading-snug text-text-secondary">
                              {tender.objeto_compra}
                            </p>
                          ) : null}

                          <div className="flex flex-wrap items-center justify-between gap-1 font-mono-num text-[11px]">
                            <span className="text-text-muted">
                              {rec.target_bid_value > 0
                                ? `Lance: ${formatCompactBRL(rec.target_bid_value)}`
                                : tender
                                  ? `Est.: ${formatCompactBRL(tender.valor_total_estimado)}`
                                  : "Sem valor"}
                            </span>
                            <span className="text-[10px] text-text-muted">
                              {formatDateBR(rec.updated_at)}
                            </span>
                          </div>

                          {rec.notes ? (
                            <p className="rounded bg-surface px-2 py-1 text-[11px] text-text-secondary">
                              {rec.notes}
                            </p>
                          ) : null}

                          <div className="flex items-center justify-between gap-1.5 border-t border-border-default/60 pt-2">
                            <Link
                              href={`/analyze/?id=${encodeURIComponent(rec.numero_controle_pncp)}`}
                              className="text-[11px] font-medium text-action hover:underline"
                            >
                              Analisar →
                            </Link>

                            {canEdit ? (
                              <div className="flex items-center gap-1">
                                {col.nextStatus ? (
                                  <button
                                    type="button"
                                    disabled={moveMutation.isPending}
                                    onClick={() =>
                                      moveMutation.mutate({
                                        rec,
                                        newStatus: col.nextStatus!,
                                      })
                                    }
                                    className={cn(
                                      "rounded border border-border-default bg-surface px-2 py-0.5 text-[10px] font-medium text-text-primary transition-colors hover:border-action hover:text-action cursor-pointer",
                                    )}
                                  >
                                    {col.nextLabel}
                                  </button>
                                ) : null}
                                {col.id !== "discarded" ? (
                                  <button
                                    type="button"
                                    disabled={moveMutation.isPending}
                                    onClick={() =>
                                      moveMutation.mutate({
                                        rec,
                                        newStatus: "discarded",
                                      })
                                    }
                                    title="Descartar"
                                    className="rounded border border-border-default bg-surface p-1 text-text-muted hover:border-critical hover:text-critical cursor-pointer"
                                  >
                                    <XCircle size={11} strokeWidth={1.5} />
                                  </button>
                                ) : null}
                              </div>
                            ) : null}
                          </div>
                        </div>
                      );
                    })
                  )}
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      {compareIds.length > 0 ? (
        <div className="fixed bottom-5 left-1/2 z-30 flex -translate-x-1/2 items-center gap-3 rounded-lg border border-action/50 bg-surface/95 px-4 py-2.5 shadow-xl backdrop-blur">
          <div className="flex items-center gap-2 text-[12px] text-text-primary">
            <GitCompareArrows size={15} strokeWidth={1.5} className="text-action" />
            <span className="font-medium">
              {compareIds.length} selecionada{compareIds.length > 1 ? "s" : ""}
            </span>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setCompareIds([])}
            className="h-7 px-2 text-[11px]"
          >
            Limpar
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={compareIds.length < 2}
            onClick={() =>
              router.push(
                `/compare/?ids=${compareIds.map((id) => encodeURIComponent(id)).join(",")}`,
              )
            }
            className="h-7 px-3 text-[12px]"
          >
            Comparar {compareIds.length} selecionadas
            <ArrowRight size={12} strokeWidth={1.5} />
          </Button>
        </div>
      ) : null}
    </div>
  );
}
