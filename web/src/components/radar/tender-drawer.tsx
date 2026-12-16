"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowUpRight,
  Bookmark,
  Building2,
  Check,
  CheckCircle2,
  Copy,
  ExternalLink,
  FileText,
  Gauge,
  Package,
  Save,
  Scale,
  Trophy,
  Users,
  XCircle,
} from "lucide-react";
import { DecisionScorecard } from "@/components/analytics/decision-scorecard";
import { useAuth } from "@/components/providers/auth-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionStatus,
  type RegionalTenderRow,
  type TenderDecisionRecord,
} from "@/lib/api";
import {
  formatBRL,
  formatCNPJ,
  formatCompactBRL,
  formatDateBR,
  formatInteger,
  formatPercent,
} from "@/lib/format";
import { cn } from "@/lib/utils";

interface TenderDrawerProps {
  tender: RegionalTenderRow | null;
  decisionRecord?: TenderDecisionRecord;
  onClose: () => void;
}

type DrawerTab = "resumo" | "itens" | "historico";

function buildPNCPUrl(numeroControle: string): string | null {
  const m = /^(\d{14})-\d+-0*(\d+)\/(\d{4})$/.exec(numeroControle.trim());
  if (!m) return null;
  const [, cnpj, seq, ano] = m;
  return `https://pncp.gov.br/app/editais/${cnpj}/${ano}/${seq}`;
}

function faixaVariant(faixa?: string) {
  const f = (faixa ?? "").toUpperCase();
  if (f.startsWith("A") || f === "BAIXO") return "positive" as const;
  if (f.startsWith("B") || f === "MODERADO") return "action" as const;
  if (f.startsWith("C") || f === "ATENCAO") return "warning" as const;
  return "critical" as const;
}

export function TenderDrawer({ tender, decisionRecord, onClose }: TenderDrawerProps) {
  const { user, hasRole } = useAuth();
  const queryClient = useQueryClient();
  const canEdit = hasRole("analyst", "admin");

  const [copied, setCopied] = useState(false);
  const [activeTab, setActiveTab] = useState<DrawerTab>("resumo");
  const [statusDraft, setStatusDraft] = useState<DecisionStatus>(
    decisionRecord?.status ?? "watching",
  );
  const [targetBidDraft, setTargetBidDraft] = useState<string>(
    decisionRecord?.target_bid_value ? String(decisionRecord.target_bid_value) : "",
  );
  const [notesDraft, setNotesDraft] = useState<string>(decisionRecord?.notes ?? "");
  const [savedFeedback, setSavedFeedback] = useState(false);

  useEffect(() => {
    setActiveTab("resumo");
    setSavedFeedback(false);
  }, [tender?.numero_controle_pncp]);

  useEffect(() => {
    setStatusDraft(decisionRecord?.status ?? "watching");
    setTargetBidDraft(
      decisionRecord?.target_bid_value ? String(decisionRecord.target_bid_value) : "",
    );
    setNotesDraft(decisionRecord?.notes ?? "");
  }, [decisionRecord, tender?.numero_controle_pncp]);

  const saveDecisionMutation = useMutation({
    mutationFn: (overrideStatus?: DecisionStatus) => {
      const tenantId = user?.tenant_id ?? "";
      const st = overrideStatus ?? statusDraft;
      const val = Number(targetBidDraft.replace(",", ".")) || 0;
      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tender!.numero_controle_pncp,
        status: st,
        target_bid_value: val,
        notes: notesDraft.trim(),
      });
    },
    onSuccess: (saved) => {
      setStatusDraft(saved.status);
      setSavedFeedback(true);
      setTimeout(() => setSavedFeedback(false), 2000);
      if (user?.tenant_id) {
        void queryClient.invalidateQueries({
          queryKey: ["tenant-decisions", user.tenant_id],
        });
      }
    },
  });

  const dossierQuery = useQuery({
    queryKey: ["tender-dossier", tender?.numero_controle_pncp],
    queryFn: () => b2gApi.tenderDossier(tender!.numero_controle_pncp),
    enabled: Boolean(tender?.numero_controle_pncp),
    retry: false,
  });

  const handleCopy = async () => {
    if (!tender) return;
    try {
      await navigator.clipboard.writeText(tender.numero_controle_pncp);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignora em contextos sem clipboard
    }
  };

  const dossier = dossierQuery.data;
  const score = dossier?.fiscal_score;
  const decision = dossier?.decision;
  const items = dossier?.items ?? [];
  const organHistory = dossier?.organ_history;
  const firstCatmatItem = items.find((it) => Boolean(it.codigo_catmat?.trim()));
  const pncpUrl = tender ? buildPNCPUrl(tender.numero_controle_pncp) : null;

  return (
    <Sheet open={tender !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        {tender ? (
          <>
            <SheetHeader>
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge variant="neutral">{tender.modalidade_nome || "Edital"}</Badge>
                {tender.nicho_label ? (
                  <Badge variant="action">{tender.nicho_label.split(",")[0]}</Badge>
                ) : null}
                {score ? (
                  <Badge variant={faixaVariant(score.faixa_risco)}>
                    <Gauge size={11} strokeWidth={1.75} />
                    Liquidez {score.score.toFixed(1)} · {score.faixa_risco}
                  </Badge>
                ) : null}
                {dossier ? (
                  <span className="ml-auto font-mono-num text-[10px] text-text-muted">
                    {dossier.query_ms.toFixed(1)}ms
                  </span>
                ) : null}
              </div>
              <SheetTitle className="mt-1">{tender.orgao_razao_social}</SheetTitle>
              <SheetDescription className="font-mono-num">
                CNPJ {formatCNPJ(tender.orgao_cnpj)} · {tender.municipio_nome} ({tender.uf}) · IBGE{" "}
                {tender.codigo_ibge}
              </SheetDescription>

              {/* Abas Internas do Dossiê */}
              <div className="mt-3 grid grid-cols-3 gap-1 rounded-md border border-border-default bg-canvas p-0.5">
                {(
                  [
                    { id: "resumo", label: "Resumo & Veredito", icon: FileText },
                    { id: "itens", label: `Itens (${items.length})`, icon: Package },
                    { id: "historico", label: "Histórico Órgão", icon: Building2 },
                  ] as const
                ).map((t) => {
                  const Icon = t.icon;
                  const active = activeTab === t.id;
                  return (
                    <button
                      key={t.id}
                      type="button"
                      onClick={() => setActiveTab(t.id)}
                      className={cn(
                        "inline-flex h-7 items-center justify-center gap-1.5 rounded px-2 text-[11px] font-medium transition-colors cursor-pointer",
                        active
                          ? "bg-elevated text-text-primary"
                          : "text-text-secondary hover:text-text-primary",
                      )}
                    >
                      <Icon size={12} strokeWidth={1.5} />
                      <span className="truncate">{t.label}</span>
                    </button>
                  );
                })}
              </div>
            </SheetHeader>

            <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5">
              {dossierQuery.isLoading ? (
                <div className="flex flex-col gap-3">
                  <Skeleton className="h-28 w-full" />
                  <Skeleton className="h-20 w-full" />
                  <Skeleton className="h-24 w-full" />
                </div>
              ) : activeTab === "resumo" ? (
                <>
                  {/* Esteira de Decisão da Equipe (Postgres) */}
                  <div className="flex flex-col gap-2.5 rounded-md border border-border-default bg-surface p-3">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                        Esteira da Equipe
                      </span>
                      {decisionRecord ? (
                        <span className="font-mono-num text-[10px] text-text-muted">
                          por {decisionRecord.updated_by}
                        </span>
                      ) : (
                        <span className="font-mono-num text-[10px] text-text-muted">
                          Em triagem
                        </span>
                      )}
                    </div>

                    <div className="grid grid-cols-4 gap-1.5">
                      {(
                        [
                          { id: "watching", label: "Acompanhar", icon: Bookmark, tone: "border-positive/60 bg-positive/12 text-positive" },
                          { id: "bidding", label: "Proposta", icon: Scale, tone: "border-action/60 bg-action/12 text-action" },
                          { id: "won", label: "Ganho", icon: Trophy, tone: "border-positive bg-positive/20 text-positive" },
                          { id: "discarded", label: "Descartar", icon: XCircle, tone: "border-critical/60 bg-critical/12 text-critical" },
                        ] as const
                      ).map((opt) => {
                        const Icon = opt.icon;
                        const selected = statusDraft === opt.id && (Boolean(decisionRecord) || savedFeedback);
                        const isDraftSelected = statusDraft === opt.id;
                        return (
                          <button
                            key={opt.id}
                            type="button"
                            disabled={!canEdit || saveDecisionMutation.isPending}
                            onClick={() => {
                              setStatusDraft(opt.id);
                              if (canEdit) saveDecisionMutation.mutate(opt.id);
                            }}
                            className={cn(
                              "inline-flex h-7 items-center justify-center gap-1 rounded border px-1.5 text-[11px] font-medium transition-colors",
                              canEdit ? "cursor-pointer" : "cursor-not-allowed opacity-70",
                              selected || isDraftSelected
                                ? opt.tone
                                : "border-border-default bg-canvas text-text-secondary hover:text-text-primary",
                            )}
                          >
                            <Icon size={11} strokeWidth={1.5} />
                            <span className="truncate">{opt.label}</span>
                          </button>
                        );
                      })}
                    </div>

                    <div className="grid grid-cols-3 gap-2">
                      <Input
                        value={targetBidDraft}
                        disabled={!canEdit}
                        onChange={(e) => setTargetBidDraft(e.target.value)}
                        placeholder="Lance alvo (R$)"
                        className="h-7 font-mono-num text-[11px]"
                      />
                      <Input
                        value={notesDraft}
                        disabled={!canEdit}
                        onChange={(e) => setNotesDraft(e.target.value)}
                        placeholder="Nota da equipe (margem, exigências...)"
                        className="col-span-2 h-7 text-[11px]"
                      />
                    </div>

                    {canEdit ? (
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono-num text-[10px] text-positive">
                          {savedFeedback ? "Decisão salva no Postgres." : ""}
                        </span>
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          disabled={saveDecisionMutation.isPending}
                          onClick={() => saveDecisionMutation.mutate(undefined)}
                          className="h-6 px-2 text-[11px]"
                        >
                          <Save size={11} strokeWidth={1.5} />
                          {saveDecisionMutation.isPending ? "Salvando..." : "Salvar Nota"}
                        </Button>
                      </div>
                    ) : null}
                  </div>

                  {/* Scorecard Explicável */}
                  {decision ? (
                    <div className="flex flex-col gap-2.5">
                      <DecisionScorecard
                        verdict={decision.verdict}
                        liquidityScore={decision.liquidity_score}
                        marginScore={decision.margin_score}
                        competitionScore={decision.competition_score}
                        liquidityNote={score ? `CAPAG ${score.capag_nota || "—"}` : "Sem SICONFI"}
                        marginNote={
                          organHistory && Number(organHistory.amostras_desconto) > 0
                            ? `Desconto médio ${organHistory.desconto_medio_pct.toFixed(1)}%`
                            : "Simular CATMAT"
                        }
                        competitionNote={
                          organHistory && organHistory.top_winners.length > 0
                            ? `${organHistory.top_winners.length} vencedores habituais`
                            : `${tender.municipio_nome} · ${tender.uf}`
                        }
                      />

                      <div className="rounded-md border border-border-default bg-surface p-3">
                        <div className="font-mono-num text-[11px] text-action">
                          {decision.resumo}
                        </div>

                        {decision.fatores_positivos.length > 0 ? (
                          <ul className="mt-2.5 flex flex-col gap-1.5">
                            {decision.fatores_positivos.map((f, idx) => (
                              <li
                                key={idx}
                                className="flex items-start gap-1.5 text-[12px] text-text-secondary"
                              >
                                <CheckCircle2
                                  size={13}
                                  strokeWidth={1.75}
                                  className="mt-0.5 shrink-0 text-positive"
                                />
                                <span>{f}</span>
                              </li>
                            ))}
                          </ul>
                        ) : null}

                        {decision.riscos.length > 0 ? (
                          <ul className="mt-2 flex flex-col gap-1.5 border-t border-border-default/60 pt-2">
                            {decision.riscos.map((r, idx) => (
                              <li
                                key={idx}
                                className="flex items-start gap-1.5 text-[12px] text-text-secondary"
                              >
                                <AlertTriangle
                                  size={13}
                                  strokeWidth={1.75}
                                  className="mt-0.5 shrink-0 text-warning"
                                />
                                <span>{r}</span>
                              </li>
                            ))}
                          </ul>
                        ) : null}
                      </div>
                    </div>
                  ) : null}

                  {/* Indicadores Fiscais */}
                  {score ? (
                    <div className="grid grid-cols-3 gap-2">
                      <div className="rounded-md border border-border-default bg-surface p-2.5">
                        <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.04em] text-text-muted">
                          <span>CAPAG</span>
                          <DomainTooltip term="CAPAG" />
                        </div>
                        <div className="mt-1 font-mono-num text-sm font-semibold text-text-primary">
                          {score.capag_nota || "—"}
                        </div>
                      </div>
                      <div className="rounded-md border border-border-default bg-surface p-2.5">
                        <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.04em] text-text-muted">
                          <span>RAP / RCL</span>
                          <DomainTooltip term="RAP_RCL" />
                        </div>
                        <div className="mt-1 font-mono-num text-sm font-semibold text-text-primary">
                          {score.rap_sobre_rcl_pct !== undefined
                            ? formatPercent(score.rap_sobre_rcl_pct)
                            : "—"}
                        </div>
                      </div>
                      <div className="rounded-md border border-border-default bg-surface p-2.5">
                        <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.04em] text-text-muted">
                          <span>Caixa</span>
                          <DomainTooltip term="LIQUIDEZ_FISCAL" />
                        </div>
                        <div className="mt-1 font-mono-num text-sm font-semibold text-text-primary">
                          {score.cobertura_caixa !== undefined
                            ? `${score.cobertura_caixa.toFixed(2)}x`
                            : "—"}
                        </div>
                      </div>
                    </div>
                  ) : null}

                  {/* Objeto Completo */}
                  <div>
                    <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                      Objeto Completo
                    </span>
                    <p className="mt-1.5 text-[13px] leading-relaxed text-text-primary">
                      {tender.objeto_compra}
                    </p>
                  </div>

                  <Separator />

                  {/* Valores e Controle PNCP */}
                  <div className="grid grid-cols-2 gap-3">
                    <div className="rounded-md border border-border-default bg-surface p-3">
                      <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                        Valor Estimado
                      </span>
                      <div className="mt-1 font-mono-num text-base font-semibold text-text-primary">
                        {formatBRL(tender.valor_total_estimado)}
                      </div>
                      {tender.valor_total_homologado > 0 ? (
                        <div className="mt-0.5 font-mono-num text-[11px] text-positive">
                          Homol. {formatBRL(tender.valor_total_homologado)}
                        </div>
                      ) : null}
                    </div>

                    <div className="rounded-md border border-border-default bg-surface p-3">
                      <div className="flex items-center justify-between text-[11px] uppercase tracking-[0.05em] text-text-muted">
                        <span>Controle PNCP</span>
                        <DomainTooltip term="PNCP" />
                      </div>
                      <div className="mt-1 flex items-center gap-1.5 font-mono-num text-[11px] text-text-secondary">
                        <span className="truncate">{tender.numero_controle_pncp}</span>
                        <button
                          type="button"
                          onClick={() => void handleCopy()}
                          title="Copiar número de controle PNCP"
                          className="shrink-0 rounded p-0.5 text-text-muted hover:bg-subtle hover:text-text-primary cursor-pointer"
                        >
                          {copied ? (
                            <Check size={12} strokeWidth={1.75} className="text-positive" />
                          ) : (
                            <Copy size={12} strokeWidth={1.5} />
                          )}
                        </button>
                      </div>
                      <div className="mt-0.5 font-mono-num text-[11px] text-text-muted">
                        Pub. {formatDateBR(tender.data_publicacao)}
                      </div>
                    </div>
                  </div>
                </>
              ) : activeTab === "itens" ? (
                <div className="flex flex-col gap-2.5">
                  {items.length === 0 ? (
                    <div className="rounded-md border border-border-default bg-surface p-4 text-[12px] text-text-secondary">
                      Nenhum item detalhado coletado ainda para este edital no ClickHouse. Execute a
                      sincronização profunda PNCP (<span className="font-mono-num">/api/v1/admin/sync/deep</span>)
                      para baixar os itens oficiais.
                    </div>
                  ) : (
                    items.map((item) => (
                      <div
                        key={item.item_key}
                        className="flex flex-col gap-2 rounded-md border border-border-default bg-surface p-3"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono-num text-[11px] font-semibold text-action">
                                Item #{item.numero_item}
                              </span>
                              {item.codigo_catmat ? (
                                <Badge variant="neutral" className="px-1.5 py-0 text-[10px]">
                                  CATMAT {item.codigo_catmat}
                                </Badge>
                              ) : null}
                            </div>
                            <p className="mt-1 text-[12px] leading-snug text-text-primary">
                              {item.descricao}
                            </p>
                          </div>
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border-default/60 pt-2">
                          <div className="flex items-center gap-3 font-mono-num text-[11px] text-text-secondary">
                            <span>
                              {formatInteger(item.quantidade)} {item.unidade_medida || "UN"}
                            </span>
                            <span>Unit. {formatBRL(item.valor_unitario_estimado)}</span>
                            <span className="font-medium text-text-primary">
                              Total {formatCompactBRL(item.valor_total_estimado)}
                            </span>
                          </div>
                          {item.codigo_catmat ? (
                            <Link
                              href={`/prices/?catmat=${encodeURIComponent(item.codigo_catmat)}&uf=${encodeURIComponent(tender.uf)}`}
                            >
                              <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]">
                                <Scale size={11} strokeWidth={1.5} />
                                Simular Preço
                              </Button>
                            </Link>
                          ) : null}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              ) : (
                <div className="flex flex-col gap-3">
                  {/* Resumo Histórico do Órgão */}
                  <div className="grid grid-cols-3 gap-2">
                    <div className="rounded-md border border-border-default bg-surface p-2.5">
                      <span className="text-[10px] uppercase tracking-[0.04em] text-text-muted">
                        Editais
                      </span>
                      <div className="mt-1 font-mono-num text-sm font-semibold text-text-primary">
                        {formatInteger(Number(organHistory?.total_editais ?? 0))}
                      </div>
                    </div>
                    <div className="rounded-md border border-border-default bg-surface p-2.5">
                      <span className="text-[10px] uppercase tracking-[0.04em] text-text-muted">
                        Volume Órgão
                      </span>
                      <div className="mt-1 font-mono-num text-sm font-semibold text-text-primary">
                        {formatCompactBRL(organHistory?.volume_estimado_total ?? 0)}
                      </div>
                    </div>
                    <div className="rounded-md border border-border-default bg-surface p-2.5">
                      <span className="text-[10px] uppercase tracking-[0.04em] text-text-muted">
                        Desconto Médio
                      </span>
                      <div className="mt-1 font-mono-num text-sm font-semibold text-positive">
                        {organHistory && Number(organHistory.amostras_desconto) > 0
                          ? formatPercent(organHistory.desconto_medio_pct)
                          : "—"}
                      </div>
                    </div>
                  </div>

                  {/* Top Vencedores Recorrentes */}
                  <div className="flex flex-col gap-2">
                    <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                      <Users size={12} strokeWidth={1.5} />
                      Vencedores Recorrentes neste Órgão
                    </div>

                    {!organHistory || organHistory.top_winners.length === 0 ? (
                      <div className="rounded-md border border-border-default bg-surface p-4 text-[12px] text-text-secondary">
                        Nenhum resultado homologado registrado ainda para este órgão no ClickHouse.
                      </div>
                    ) : (
                      organHistory.top_winners.map((w, idx) => (
                        <div
                          key={w.cnpj_vencedor}
                          className="flex items-center justify-between gap-2 rounded-md border border-border-default bg-surface p-3"
                        >
                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span className="font-mono-num text-[11px] text-text-muted">
                                #{idx + 1}
                              </span>
                              <span className="truncate text-[12px] font-medium text-text-primary">
                                {w.razao_social || "Fornecedor PNCP"}
                              </span>
                            </div>
                            <div className="mt-0.5 font-mono-num text-[11px] text-text-muted">
                              {formatCNPJ(w.cnpj_vencedor)} · {formatInteger(Number(w.itens_ganhos))}{" "}
                              itens · {formatCompactBRL(w.valor_total)}
                            </div>
                          </div>
                          <Link href={`/competitors/?cnpj=${w.cnpj_vencedor}`}>
                            <Button variant="outline" size="sm" className="h-7 px-2 text-[11px]">
                              Raio-X
                              <ArrowUpRight size={11} strokeWidth={1.5} />
                            </Button>
                          </Link>
                        </div>
                      ))
                    )}
                  </div>
                </div>
              )}

              {/* Ações Contextuais Inteligentes */}
              <div className="mt-auto flex flex-wrap items-center gap-2 pt-2">
                {firstCatmatItem ? (
                  <Link
                    href={`/prices/?catmat=${encodeURIComponent(firstCatmatItem.codigo_catmat)}&uf=${encodeURIComponent(tender.uf)}`}
                    className="flex-1"
                  >
                    <Button variant="primary" size="md" className="w-full">
                      <Scale size={14} strokeWidth={1.5} />
                      Simular Preço (CATMAT {firstCatmatItem.codigo_catmat})
                      <ArrowUpRight size={14} strokeWidth={1.5} />
                    </Button>
                  </Link>
                ) : items.length > 0 && activeTab !== "itens" ? (
                  <Button
                    type="button"
                    variant="primary"
                    size="md"
                    className="flex-1"
                    onClick={() => setActiveTab("itens")}
                  >
                    <Package size={14} strokeWidth={1.5} />
                    Ver {items.length} Itens do Edital
                  </Button>
                ) : (
                  <Link href={`/prices/?uf=${encodeURIComponent(tender.uf)}`} className="flex-1">
                    <Button variant="outline" size="md" className="w-full">
                      <Scale size={14} strokeWidth={1.5} />
                      Preços da Região ({tender.uf})
                      <ArrowUpRight size={14} strokeWidth={1.5} />
                    </Button>
                  </Link>
                )}
                <Link href={`/fiscal/?ibge=${tender.codigo_ibge}`}>
                  <Button variant="outline" size="md">
                    <Gauge size={14} strokeWidth={1.5} />
                    Raio-X Fiscal
                  </Button>
                </Link>
                {pncpUrl ? (
                  <a href={pncpUrl} target="_blank" rel="noreferrer">
                    <Button variant="ghost" size="icon" title="Abrir no portal oficial PNCP">
                      <ExternalLink size={14} strokeWidth={1.5} />
                    </Button>
                  </a>
                ) : null}
              </div>
            </div>
          </>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
