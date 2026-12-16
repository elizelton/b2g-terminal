"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  Check,
  CheckCircle2,
  GitCompareArrows,
  Lock,
  Scale,
  ShieldCheck,
  XCircle,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { b2gApi, type DecisionStatus } from "@/lib/api";
import {
  formatBRL,
  formatCompactBRL,
  formatInteger,
  formatPercent,
} from "@/lib/format";
import { cn } from "@/lib/utils";

function paymentLabel(score?: number) {
  if (score === undefined) return { text: "Sem histórico SICONFI", variant: "neutral" as const };
  if (score >= 70) return { text: "Bom pagador", variant: "positive" as const };
  if (score >= 50) return { text: "Atenção ao prazo", variant: "warning" as const };
  return { text: "Risco alto de atraso", variant: "critical" as const };
}

function paymentRateMeta(pct?: number, label?: string) {
  if (typeof pct !== "number") {
    return { text: "Sem dado RREO", variant: "neutral" as const };
  }
  const variant =
    pct >= 95 ? ("positive" as const) : pct >= 85 ? ("warning" as const) : ("critical" as const);
  const resolvedLabel =
    label || (pct >= 95 ? "Pagamento em dia" : pct >= 85 ? "Atenção ao fluxo" : "Risco de retenção");
  return {
    text: `${pct.toFixed(1)}% · ${resolvedLabel}`,
    variant,
  };
}

function verdictLabel(v: "GO" | "AVALIAR" | "NO-GO") {
  if (v === "GO") return { text: "Recomendado entrar", variant: "positive" as const };
  if (v === "AVALIAR") return { text: "Avaliar com cuidado", variant: "warning" as const };
  return { text: "Evitar / alto risco", variant: "critical" as const };
}

export function TenderComparator() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { user, hasRole } = useAuth();
  const { workspace } = useWorkspace();
  const canEdit = hasRole("analyst", "admin");

  const rawIds = searchParams.get("ids") || "";
  const urlIds = useMemo(
    () =>
      Array.from(
        new Set(
          rawIds
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean),
        ),
      ).slice(0, 4),
    [rawIds],
  );

  const [pickedIds, setPickedIds] = useState<string[]>(urlIds);
  const [actionFeedback, setActionFeedback] = useState<string>("");

  const compareQuery = useQuery({
    queryKey: ["compare-tenders", urlIds.join(",")],
    queryFn: () => b2gApi.compareTenders(urlIds),
    enabled: urlIds.length >= 2,
    retry: false,
  });

  const pickerQuery = useQuery({
    queryKey: ["compare-picker", workspace.uf, workspace.ibge_codes.join(",")],
    queryFn: () =>
      b2gApi.regionTenders({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 25,
      }),
    enabled: urlIds.length < 2,
  });

  const decideMutation = useMutation({
    mutationFn: ({ nc, status }: { nc: string; status: DecisionStatus }) =>
      b2gApi.putDecision(user!.tenant_id, {
        numero_controle_pncp: nc,
        status,
        notes:
          status === "bidding"
            ? "Selecionado via Comparador de Aderência"
            : "Descartado via Comparador de Aderência",
      }),
    onSuccess: (saved) => {
      setActionFeedback(
        saved.status === "bidding"
          ? `Edital ${saved.numero_controle_pncp} movido para "Em Proposta" no Funil.`
          : `Edital ${saved.numero_controle_pncp} marcado como Descartado.`,
      );
      if (user?.tenant_id) {
        void queryClient.invalidateQueries({
          queryKey: ["tenant-decisions", user.tenant_id],
        });
      }
    },
  });

  const togglePick = (nc: string) => {
    setPickedIds((prev) => {
      if (prev.includes(nc)) return prev.filter((id) => id !== nc);
      if (prev.length >= 4) return prev;
      return [...prev, nc];
    });
  };

  // Modo Seletor (quando aberto sem >= 2 IDs)
  if (urlIds.length < 2) {
    const candidates = pickerQuery.data?.tenders ?? [];
    return (
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
              <GitCompareArrows size={16} strokeWidth={1.5} className="text-action" />
            </span>
            <div>
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Comparar Licitações
              </h1>
              <p className="text-[12px] text-text-secondary">
                Selecione de 2 a 4 oportunidades de {workspace.region_name} para comparar lado a
                lado e identificar a de maior aderência.
              </p>
            </div>
          </div>

          <Button
            size="sm"
            disabled={pickedIds.length < 2}
            onClick={() =>
              router.replace(
                `/compare/?ids=${pickedIds.map((id) => encodeURIComponent(id)).join(",")}`,
              )
            }
          >
            Comparar Selecionadas ({pickedIds.length}/4)
            <ArrowRight size={13} strokeWidth={1.5} />
          </Button>
        </div>

        <Card>
          <CardHeader className="border-b border-border-default pb-3">
            <CardTitle className="text-[14px]">
              Escolha de 2 a 4 licitações para comparar
            </CardTitle>
          </CardHeader>
          {pickerQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2 pt-4">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </CardContent>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-10" />
                    <TableHead>Órgão / Município</TableHead>
                    <TableHead>Objeto &amp; Nicho</TableHead>
                    <TableHead className="text-right">Valor Estimado</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {candidates.map((row) => {
                    const checked = pickedIds.includes(row.numero_controle_pncp);
                    return (
                      <TableRow
                        key={row.numero_controle_pncp}
                        onClick={() => togglePick(row.numero_controle_pncp)}
                        className={cn(
                          "cursor-pointer",
                          checked ? "bg-action/10" : "hover:bg-elevated/60",
                        )}
                      >
                        <TableCell>
                          <span
                            className={cn(
                              "inline-flex h-4 w-4 items-center justify-center rounded border",
                              checked
                                ? "border-action bg-action text-canvas"
                                : "border-border-strong bg-canvas text-transparent",
                            )}
                          >
                            <Check size={11} strokeWidth={2.5} />
                          </span>
                        </TableCell>
                        <TableCell>
                          <div className="font-medium text-text-primary">
                            {row.orgao_razao_social}
                          </div>
                          <div className="font-mono-num text-[11px] text-text-muted">
                            {row.municipio_nome} · {row.uf}
                          </div>
                        </TableCell>
                        <TableCell className="max-w-[440px]">
                          <div className="truncate text-text-primary">{row.objeto_compra}</div>
                          {row.nicho_label ? (
                            <Badge variant="action" className="mt-1 px-1.5 py-0 text-[10px]">
                              {row.nicho_label.split(",")[0]}
                            </Badge>
                          ) : null}
                        </TableCell>
                        <TableCell className="text-right font-mono-num font-medium">
                          {formatCompactBRL(row.valor_total_estimado)}
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <GitCompareArrows size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
              Comparação Lado a Lado ({urlIds.length} licitações)
            </h1>
            <p className="font-mono-num text-[11px] text-text-muted">
              ORDENADO POR ÍNDICE DE ADERÊNCIA AO SEU WORKSPACE ·{" "}
              {compareQuery.data ? `${compareQuery.data.query_ms.toFixed(1)}ms` : "calculando..."}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setPickedIds([]);
              router.replace("/compare/");
            }}
          >
            Trocar seleção
          </Button>
          <Link href="/">
            <Button variant="outline" size="sm">
              <ArrowLeft size={13} strokeWidth={1.5} />
              Oportunidades
            </Button>
          </Link>
        </div>
      </div>

      {actionFeedback ? (
        <div className="flex items-center justify-between rounded-md border border-positive/40 bg-positive/10 px-3.5 py-2.5 text-[12px] text-positive">
          <span>{actionFeedback}</span>
          <Link href="/pipeline/" className="font-medium underline">
            Ver no Funil →
          </Link>
        </div>
      ) : null}

      {compareQuery.isLoading ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          {urlIds.map((id) => (
            <Skeleton key={id} className="h-[460px] w-full" />
          ))}
        </div>
      ) : compareQuery.isError || !compareQuery.data ? (
        <Card>
          <CardContent className="flex items-center gap-2 py-8 text-[13px] text-critical">
            <AlertTriangle size={15} />
            <span>Não foi possível comparar os editais selecionados.</span>
          </CardContent>
        </Card>
      ) : (
        <div
          className={cn(
            "grid grid-cols-1 gap-4",
            compareQuery.data.items.length === 2
              ? "lg:grid-cols-2"
              : compareQuery.data.items.length === 3
                ? "lg:grid-cols-3"
                : "lg:grid-cols-4",
          )}
        >
          {compareQuery.data.items.map((item, idx) => {
            const nc = item.tender.numero_controle_pncp;
            const hl = compareQuery.data.highlights;
            const isBestOverall = hl.best_overall === nc;
            const isBestPayer = hl.best_payer === nc;
            const isBestMargin = hl.best_margin === nc;
            const isLowComp = hl.lowest_competition === nc;
            const pay = paymentLabel(item.fiscal_score?.score);
            const realPay = paymentRateMeta(item.payment_rate_pct, item.payment_rate_label);
            const verd = verdictLabel(item.decision.verdict);

            return (
              <Card
                key={nc}
                className={cn(
                  "flex flex-col",
                  isBestOverall ? "border-positive/60 ring-1 ring-positive/25" : "",
                )}
              >
                <CardHeader className="border-b border-border-default pb-3">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge variant={isBestOverall ? "positive" : "neutral"}>
                        {isBestOverall ? "Recomendação Principal" : `Opção #${idx + 1}`}
                      </Badge>
                      {item.has_orcamento_sigiloso ? (
                        <Badge variant="warning">
                          <Lock size={10} strokeWidth={1.5} />
                          Orçamento sigiloso
                        </Badge>
                      ) : null}
                    </div>
                    <div className="text-right font-mono-num">
                      <span className="text-[10px] uppercase text-text-muted">Aderência</span>
                      <div
                        className={cn(
                          "text-xl font-semibold leading-none",
                          isBestOverall ? "text-positive" : "text-text-primary",
                        )}
                      >
                        {item.adherence_score}
                        <span className="text-xs text-text-muted">/100</span>
                      </div>
                    </div>
                  </div>

                  <CardTitle className="mt-2 line-clamp-2 text-[14px]">
                    {item.tender.orgao_razao_social}
                  </CardTitle>
                  <p className="font-mono-num text-[11px] text-text-muted">
                    {item.tender.municipio_nome} ({item.tender.uf})
                  </p>
                  <p className="mt-1.5 line-clamp-2 text-[12px] text-text-secondary">
                    {item.tender.objeto_compra}
                  </p>
                </CardHeader>

                <CardContent className="flex flex-1 flex-col gap-3 pt-4 text-[12px]">
                  {/* Critério 1: Recomendação */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Veredito</span>
                    <Badge variant={verd.variant}>{verd.text}</Badge>
                  </div>

                  {/* Critério 2: Aderência ao Negócio */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Nicho / Região</span>
                    <div className="flex items-center gap-1">
                      <Badge variant={item.niche_match ? "positive" : "warning"}>
                        {item.niche_match ? "Nicho ativo" : "Fora do nicho"}
                      </Badge>
                    </div>
                  </div>

                  {/* Critério 3: Vantagem ME/EPP */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Vantagem ME/EPP</span>
                    {item.has_me_epp_benefit ? (
                      <Badge variant="positive">
                        <ShieldCheck size={11} strokeWidth={1.5} />
                        {item.me_epp_benefit_label || "ME/EPP"}
                      </Badge>
                    ) : (
                      <span className="text-text-secondary">Ampla concorrência</span>
                    )}
                  </div>

                  {/* Critério 3: Pagamento */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Pagamento</span>
                    <div className="flex items-center gap-1.5">
                      {isBestPayer ? (
                        <span className="font-mono-num text-[10px] text-positive">Melhor</span>
                      ) : null}
                      <Badge variant={pay.variant}>{pay.text}</Badge>
                    </div>
                  </div>

                  {/* Critério 3b: Pagamento Real (SICONFI) */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Pagamento Real (SICONFI)</span>
                    <Badge variant={realPay.variant}>{realPay.text}</Badge>
                  </div>

                  {/* Critério 4: Valor & Itens */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Valor Estimado</span>
                    <div className="text-right font-mono-num">
                      <div className="font-semibold text-text-primary">
                        {formatBRL(item.tender.valor_total_estimado)}
                      </div>
                      <div className="text-[10px] text-text-muted">
                        {formatInteger(item.items_count)} itens ({item.catmat_items_count} CATMAT)
                      </div>
                    </div>
                  </div>

                  {/* Critério 5: Desconto Médio do Órgão */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Desconto Órgão</span>
                    <div className="flex items-center gap-1.5 font-mono-num">
                      {isBestMargin ? (
                        <span className="text-[10px] text-positive">Melhor margem</span>
                      ) : null}
                      <span className="font-medium text-text-primary">
                        {Number(item.organ_history.amostras_desconto) > 0
                          ? formatPercent(item.organ_history.desconto_medio_pct)
                          : "Sem histórico"}
                      </span>
                    </div>
                  </div>

                  {/* Critério 6: Concorrência */}
                  <div className="flex items-center justify-between border-b border-border-default/60 pb-2">
                    <span className="text-text-muted">Concorrentes</span>
                    <div className="flex items-center gap-1.5 font-mono-num">
                      {isLowComp ? (
                        <span className="text-[10px] text-positive">Menor disputa</span>
                      ) : null}
                      <span className="font-medium text-text-primary">
                        {item.organ_history.top_winners.length} habituais
                      </span>
                    </div>
                  </div>

                  {/* Resumo de Motivos */}
                  <div className="flex flex-col gap-1">
                    {item.decision.fatores_positivos.slice(0, 2).map((p, i) => (
                      <div key={i} className="flex items-start gap-1.5 text-[11px] text-text-secondary">
                        <CheckCircle2 size={12} className="mt-0.5 shrink-0 text-positive" />
                        <span className="line-clamp-2">{p}</span>
                      </div>
                    ))}
                    {item.decision.riscos.slice(0, 1).map((r, i) => (
                      <div key={i} className="flex items-start gap-1.5 text-[11px] text-text-secondary">
                        <AlertTriangle size={12} className="mt-0.5 shrink-0 text-warning" />
                        <span className="line-clamp-2">{r}</span>
                      </div>
                    ))}
                  </div>

                  {/* Ações Diretas */}
                  <div className="mt-auto flex flex-col gap-1.5 pt-3">
                    {canEdit ? (
                      <Button
                        size="sm"
                        variant={isBestOverall ? "primary" : "outline"}
                        disabled={decideMutation.isPending}
                        onClick={() => decideMutation.mutate({ nc, status: "bidding" })}
                        className="w-full"
                      >
                        <Scale size={13} strokeWidth={1.5} />
                        Escolher para Proposta
                      </Button>
                    ) : null}
                    <div className="flex items-center gap-1.5">
                      <Link
                        href={`/analyze/?id=${encodeURIComponent(nc)}`}
                        className="flex-1"
                      >
                        <Button variant="outline" size="sm" className="w-full text-[11px]">
                          Analisar em Detalhe
                          <ArrowUpRight size={12} />
                        </Button>
                      </Link>
                      {canEdit ? (
                        <Button
                          variant="ghost"
                          size="icon"
                          title="Descartar"
                          disabled={decideMutation.isPending}
                          onClick={() => decideMutation.mutate({ nc, status: "discarded" })}
                        >
                          <XCircle size={14} className="text-text-muted hover:text-critical" />
                        </Button>
                      ) : null}
                    </div>
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
