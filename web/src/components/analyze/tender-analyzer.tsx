"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  Ban,
  Banknote,
  Bookmark,
  Building2,
  Calculator,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  FileSearch,
  FileText,
  Landmark,
  Loader2,
  Lock,
  Package,
  RefreshCw,
  Save,
  Scale,
  ShieldAlert,
  ShieldCheck,
  Trophy,
  Users,
  XCircle,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  b2gApi,
  type AuditFinding,
  type CategorySignal,
  type CompetitorSummary,
  type DecisionStatus,
  type EditalAuditResult,
  type EnrichedCompetitor,
  type ItemPriceReference,
  type StructuredEditalSummary,
} from "@/lib/api";
import {
  formatBRL,
  formatCNPJ,
  formatCompactBRL,
  formatDateBR,
  formatInteger,
  formatPercent,
  normalizeCNPJ,
} from "@/lib/format";
import { cn } from "@/lib/utils";

type StepId = 1 | 2 | 3 | 4;

const STEPS: { id: StepId; label: string; question: string }[] = [
  { id: 1, label: "Escopo & Itens", question: "O que o órgão quer comprar?" },
  { id: 2, label: "Pagamento", question: "Esse órgão paga em dia?" },
  { id: 3, label: "Viabilidade", question: "A conta fecha e quem disputa?" },
  { id: 4, label: "Decisão", question: "Qual é o veredito da equipe?" },
];

function buildPNCPUrl(numeroControle: string): string | null {
  const m = /^(\d{14})-\d+-0*(\d+)\/(\d{4})$/.exec(numeroControle.trim());
  if (!m) return null;
  const [, cnpj, seq, ano] = m;
  return `https://pncp.gov.br/app/editais/${cnpj}/${ano}/${seq}`;
}

function translatePaymentHealth(score?: number, capag?: string) {
  if (score === undefined) {
    return {
      title: "Sem histórico fiscal calculado",
      variant: "neutral" as const,
      summary:
        "Ainda não há indicadores fiscais do Tesouro Nacional (SICONFI) processados para este município. Recomendamos checar o prazo médio de pagamento antes de comprometer capital.",
    };
  }
  if (score >= 70) {
    return {
      title: "Bom pagador",
      variant: "positive" as const,
      summary: `Município com boa saúde financeira (nota ${score.toFixed(0)}/100${capag ? `, classificação ${capag}` : ""}). Histórico indica caixa suficiente para honrar fornecedores em dia.`,
    };
  }
  if (score >= 50) {
    return {
      title: "Atenção ao prazo de pagamento",
      variant: "warning" as const,
      summary: `Saúde fiscal moderada (nota ${score.toFixed(0)}/100${capag ? `, classificação ${capag}` : ""}). O órgão costuma pagar, mas vale prever capital de giro para eventuais atrasos.`,
    };
  }
  return {
    title: "Risco alto de atraso",
    variant: "critical" as const,
    summary: `Indicadores fiscais pressionados (nota ${score.toFixed(0)}/100${capag ? `, classificação ${capag}` : ""}). Só vale participar se a margem compensar o risco de recebimento lento.`,
  };
}

function translateVerdict(v?: "GO" | "AVALIAR" | "NO-GO") {
  if (v === "GO") return { label: "RECOMENDADO ENTRAR", variant: "positive" as const };
  if (v === "AVALIAR") return { label: "AVALIAR COM CUIDADO", variant: "warning" as const };
  return { label: "EVITAR / ALTO RISCO", variant: "critical" as const };
}

const RISK_BADGE_META: Record<
  AuditFinding["risk_level"],
  { label: string; variant: "positive" | "warning" | "neutral" }
> = {
  ok: { label: "Localizado", variant: "positive" },
  attention: { label: "Atenção", variant: "warning" },
  unknown: { label: "Não citado", variant: "neutral" },
};

const CATEGORY_SIGNAL_PRIORITY: Record<CategorySignal["status"], number> = {
  blocker: 0,
  attention: 1,
  ok: 2,
  unknown: 3,
};

const CATEGORY_SIGNAL_META: Record<
  CategorySignal["status"],
  {
    badgeLabel: string;
    badgeVariant: "critical" | "warning" | "positive" | "neutral";
    cardClass: string;
    iconColorClass: string;
    Icon: typeof ShieldAlert | null;
  }
> = {
  blocker: {
    badgeLabel: "Trava crítica",
    badgeVariant: "critical",
    cardClass: "border-critical/35 bg-critical/10",
    iconColorClass: "text-critical",
    Icon: ShieldAlert,
  },
  attention: {
    badgeLabel: "Atenção",
    badgeVariant: "warning",
    cardClass: "border-warning/35 bg-warning/10",
    iconColorClass: "text-warning",
    Icon: AlertTriangle,
  },
  ok: {
    badgeLabel: "OK",
    badgeVariant: "positive",
    cardClass: "border-positive/30 bg-positive/5",
    iconColorClass: "text-positive",
    Icon: CheckCircle2,
  },
  unknown: {
    badgeLabel: "Não informado",
    badgeVariant: "neutral",
    cardClass: "border-border-default bg-surface/60",
    iconColorClass: "text-text-muted",
    Icon: null,
  },
};

function resolveTopWinners(
  enriched: EnrichedCompetitor[] | undefined,
  fallback: CompetitorSummary[],
): EnrichedCompetitor[] {
  if (enriched && enriched.length > 0) {
    return enriched.slice(0, 3);
  }
  return fallback.slice(0, 3).map((w) => ({
    cnpj: w.cnpj_vencedor,
    razao_social: w.razao_social,
    vitorias: Number(w.itens_ganhos) || 0,
    valor_total: w.valor_total,
    porte: w.is_me_epp === 1 ? "ME/EPP" : undefined,
    proximity_level: "unknown",
    enriched: false,
  }));
}

function getProximityBadgeMeta(
  winner: EnrichedCompetitor,
): { label: string; variant: "positive" | "action" | "neutral" } | null {
  if (winner.proximity_level === "other_state") {
    return {
      variant: "positive",
      label:
        winner.proximity_label ||
        (winner.uf ? `Outro estado (${winner.uf}) · Vantagem local` : "Outro estado · Vantagem local"),
    };
  }
  if (winner.proximity_level === "same_state") {
    return {
      variant: "action",
      label:
        winner.proximity_label ||
        (winner.uf ? `Mesmo estado (${winner.uf})` : "Mesmo estado"),
    };
  }
  if (winner.proximity_level === "local") {
    return {
      variant: "neutral",
      label:
        winner.proximity_label ||
        (winner.municipio && winner.uf ? `Local (${winner.municipio}/${winner.uf})` : "Local"),
    };
  }
  if (winner.proximity_label) {
    return { variant: "neutral", label: winner.proximity_label };
  }
  return null;
}

function paymentExecutionBadgeVariant(pct: number): "positive" | "warning" | "critical" {
  if (pct >= 95) return "positive";
  if (pct >= 85) return "warning";
  return "critical";
}

function formatEngineBadge(
  engine?: string,
  llmModel?: string,
): { label: string; isLlm: boolean } | null {
  const normalized = engine?.trim();
  if (!normalized) return null;
  if (normalized.includes("+llm")) {
    const rawModel = llmModel?.trim() || "";
    const shortModel = rawModel
      ? rawModel.split("/").filter(Boolean).pop() || "IA"
      : "IA";
    return { label: `Estruturado · ${shortModel}`, isLlm: true };
  }
  return { label: "Leitura Local", isLlm: false };
}

function formatEntregaSummary(dias?: number | null, tipo?: string): string | null {
  const normTipo = tipo?.trim().toLowerCase() || "";
  if (normTipo === "imediato") return "Imediato";
  if (dias !== undefined && dias !== null) {
    if (
      normTipo.includes("util") ||
      normTipo.includes("útil") ||
      normTipo.includes("uteis")
    ) {
      return `${dias} ${dias === 1 ? "dia útil" : "dias úteis"}`;
    }
    if (normTipo.includes("corrid")) {
      return `${dias} ${dias === 1 ? "dia corrido" : "dias corridos"}`;
    }
    return `${dias} ${dias === 1 ? "dia" : "dias"}`;
  }
  return null;
}

function formatFreteSummary(modalidade?: string): string | null {
  const raw = modalidade?.trim() || "";
  const norm = raw.toLowerCase();
  if (!norm || norm === "nao_informado") return null;
  if (norm === "cif") return "Frete CIF";
  if (norm === "fob") return "Frete FOB";
  if (norm === "entrega_local" || norm === "local") return "Entrega local";
  return `Frete ${raw}`;
}

function StructuredAuditSummary({
  structured,
}: {
  structured: StructuredEditalSummary;
}) {
  const objeto = structured.objeto_resumido?.trim() || "";
  const entrega = formatEntregaSummary(
    structured.prazo_entrega_dias,
    structured.prazo_entrega_tipo,
  );
  const frete = formatFreteSummary(structured.frete_modalidade);
  const hasAmostra = structured.amostra_exigida != null;
  const hasAtestado = structured.atestado_tecnico_exigido != null;
  const hasPagamento = structured.prazo_pagamento_dias != null;
  const hasGarantia = structured.garantia_meses != null;
  const hasValidadeProposta = structured.validade_proposta_dias != null;
  const validadeProduto = structured.validade_produto?.trim() || "";
  const localEntregaEndereco = structured.local_entrega_endereco?.trim() || "";
  const pagamentoCondicao = structured.pagamento_condicao?.trim() || "";
  const alertas = (structured.alertas_criticos ?? [])
    .map((item) => item.trim())
    .filter(Boolean);
  const habilitacao = (structured.habilitacao_resumo ?? [])
    .map((item) => item.trim())
    .filter(Boolean);
  const categoryLabel = structured.category_label?.trim() || "";
  const categorySignals = structured.category_signals ?? [];
  const sortedCategorySignals = [...categorySignals].sort(
    (a, b) =>
      (CATEGORY_SIGNAL_PRIORITY[a.status] ?? 3) -
      (CATEGORY_SIGNAL_PRIORITY[b.status] ?? 3),
  );
  const hasConcreteCategorySignals = sortedCategorySignals.some(
    (signal) => signal.status !== "unknown",
  );

  const hasChips = Boolean(
    entrega ||
      frete ||
      hasAmostra ||
      hasAtestado ||
      hasPagamento ||
      hasGarantia ||
      hasValidadeProposta ||
      validadeProduto,
  );

  const hasAnyStructured = Boolean(
    objeto ||
      hasChips ||
      localEntregaEndereco ||
      pagamentoCondicao ||
      alertas.length > 0 ||
      habilitacao.length > 0 ||
      categorySignals.length > 0,
  );

  if (!hasAnyStructured) {
    return null;
  }

  return (
    <div className="flex flex-col gap-2.5 rounded-md border border-border-default bg-canvas p-3">
      <div className="text-[11px] font-medium uppercase tracking-wider text-text-muted">
        Resumo Estruturado
      </div>

      {objeto ? (
        <p className="text-[12px] leading-relaxed text-text-secondary">{objeto}</p>
      ) : null}

      {hasChips ? (
        <div className="flex flex-wrap items-center gap-1.5">
          {entrega ? <Badge variant="neutral">Entrega: {entrega}</Badge> : null}
          {frete ? <Badge variant="neutral">{frete}</Badge> : null}
          {hasAmostra ? (
            <Badge variant={structured.amostra_exigida ? "warning" : "positive"}>
              {structured.amostra_exigida ? "Exige amostra" : "Sem amostra"}
            </Badge>
          ) : null}
          {hasAtestado ? (
            <Badge
              variant={
                structured.atestado_tecnico_exigido ? "warning" : "positive"
              }
            >
              {structured.atestado_tecnico_exigido
                ? "Exige atestado"
                : "Sem atestado"}
            </Badge>
          ) : null}
          {hasPagamento ? (
            <Badge variant="neutral">Pagto {structured.prazo_pagamento_dias}d</Badge>
          ) : null}
          {hasGarantia ? (
            <Badge variant="neutral">Garantia {structured.garantia_meses}m</Badge>
          ) : null}
          {hasValidadeProposta ? (
            <Badge variant="neutral">
              Validade proposta: {structured.validade_proposta_dias}d
            </Badge>
          ) : null}
          {validadeProduto ? (
            <Badge variant="neutral">Validade produto: {validadeProduto}</Badge>
          ) : null}
        </div>
      ) : null}

      {localEntregaEndereco || pagamentoCondicao ? (
        <div className="flex flex-col gap-1 text-[12px] leading-snug text-text-secondary">
          {localEntregaEndereco ? (
            <div>
              <span className="font-medium text-text-primary">Endereço de entrega:</span>{" "}
              {localEntregaEndereco}
            </div>
          ) : null}
          {pagamentoCondicao ? (
            <div>
              <span className="font-medium text-text-primary">Condição de pagamento:</span>{" "}
              {pagamentoCondicao}
            </div>
          ) : null}
        </div>
      ) : null}

      {alertas.length > 0 ? (
        <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning/10 px-2.5 py-2 text-[12px]">
          <AlertTriangle
            size={14}
            strokeWidth={1.5}
            className="mt-0.5 shrink-0 text-warning"
          />
          <ul className="flex flex-col gap-0.5 text-text-primary">
            {alertas.map((alerta, idx) => (
              <li key={idx} className="leading-snug">
                {alerta}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {sortedCategorySignals.length > 0 ? (
        <div className="flex flex-col gap-2 border-t border-border-default/70 pt-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[11px] font-medium uppercase tracking-wider text-text-muted">
              Travas da categoria
            </span>
            {categoryLabel ? (
              <Badge variant="neutral">{categoryLabel}</Badge>
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {sortedCategorySignals.map((signal, idx) => {
              const meta =
                CATEGORY_SIGNAL_META[signal.status] ?? CATEGORY_SIGNAL_META.unknown;
              const Icon = meta.Icon;
              const clauseText = signal.clause?.trim() || "";
              const pageClauseLabel = signal.page
                ? clauseText
                  ? `p. ${signal.page} · ${clauseText}`
                  : `p. ${signal.page}`
                : clauseText;
              const isDemoted =
                hasConcreteCategorySignals && signal.status === "unknown";

              return (
                <div
                  key={`${signal.key}-${idx}`}
                  className={cn(
                    "flex flex-col justify-between gap-1.5 rounded-md border px-2.5 py-2",
                    meta.cardClass,
                    isDemoted && "opacity-70",
                  )}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 items-start gap-1.5">
                      {Icon ? (
                        <Icon
                          size={13}
                          strokeWidth={1.75}
                          className={cn("mt-0.5 shrink-0", meta.iconColorClass)}
                        />
                      ) : null}
                      <span className="text-[11px] font-medium leading-snug text-text-secondary">
                        {signal.label}
                      </span>
                    </div>
                    <Badge variant={meta.badgeVariant} className="shrink-0">
                      {meta.badgeLabel}
                    </Badge>
                  </div>

                  <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
                    <span className="text-[12px] font-semibold leading-snug text-text-primary">
                      {signal.value?.trim() || "Não informado"}
                    </span>
                    {pageClauseLabel ? (
                      <span
                        className="max-w-full truncate font-mono-num text-[10px] text-text-muted"
                        title={pageClauseLabel}
                      >
                        {pageClauseLabel}
                      </span>
                    ) : null}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ) : null}

      {habilitacao.length > 0 ? (
        <div className="flex flex-col gap-1 border-t border-border-default/70 pt-2 text-[11px]">
          <span className="font-medium text-text-secondary">Habilitação chave:</span>
          <ul className="flex flex-wrap gap-x-3 gap-y-1 text-text-secondary">
            {habilitacao.map((item, idx) => (
              <li key={idx} className="flex items-center gap-1.5">
                <span className="h-1 w-1 shrink-0 rounded-full bg-text-muted" />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  );
}

function EditalAuditCard({
  numeroControle,
  audit,
  onAuditChange,
  onItemsPopulated,
}: {
  numeroControle: string;
  audit: EditalAuditResult | null;
  onAuditChange: (audit: EditalAuditResult | null) => void;
  onItemsPopulated?: (count: number) => void;
}) {
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [expandedKeys, setExpandedKeys] = useState<Record<string, boolean>>({});
  const requestSeqRef = useRef(0);
  const lastRefreshRef = useRef(false);

  useEffect(() => {
    requestSeqRef.current += 1;
    lastRefreshRef.current = false;
    setLoading(false);
    setErrorMsg(null);
    setExpandedKeys({});
  }, [numeroControle]);

  async function runAudit(refresh = false) {
    const seq = ++requestSeqRef.current;
    lastRefreshRef.current = refresh;
    setLoading(true);
    setErrorMsg(null);

    try {
      const res = await b2gApi.tenderAudit(numeroControle, refresh);
      if (seq !== requestSeqRef.current) return;
      onAuditChange(res);
      setExpandedKeys({});
      if (res.items_populated && res.items_populated > 0) {
        onItemsPopulated?.(res.items_populated);
      }
    } catch (err) {
      if (seq !== requestSeqRef.current) return;
      const msg =
        err instanceof Error && err.message
          ? err.message
          : "Falha ao consultar ou ler o documento do edital no PNCP.";
      setErrorMsg(msg);
    } finally {
      if (seq === requestSeqRef.current) {
        setLoading(false);
      }
    }
  }

  function toggleSnippet(key: string) {
    setExpandedKeys((prev) => ({ ...prev, [key]: !prev[key] }));
  }

  const safeSourceUrl =
    audit?.source_url && /^https?:\/\//i.test(audit.source_url.trim())
      ? audit.source_url.trim()
      : "";
  const engineBadge = audit
    ? formatEngineBadge(audit.extraction_engine, audit.llm_model)
    : null;

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
        <CardTitle className="flex items-center gap-2 text-[14px]">
          <FileSearch size={15} strokeWidth={1.5} className="text-action" />
          Leitura Auditável do Edital (6 Trava-Negócios)
        </CardTitle>

        {audit ? (
          <div className="flex flex-wrap items-center gap-2">
            {audit.source_doc_type ? (
              <Badge variant="neutral">{audit.source_doc_type}</Badge>
            ) : null}
            {engineBadge ? (
              <Badge variant={engineBadge.isLlm ? "action" : "neutral"}>
                {engineBadge.label}
              </Badge>
            ) : null}
            <span className="font-mono-num text-[11px] text-text-secondary">
              {formatInteger(audit.total_pages)}{" "}
              {audit.total_pages === 1 ? "página" : "páginas"}
            </span>
            <span className="text-text-muted">·</span>
            <span className="font-mono-num text-[11px] font-medium text-text-primary">
              {audit.found_count}/6 localizados
            </span>
            {audit.cached ? <Badge variant="neutral">Cache</Badge> : null}
            {safeSourceUrl ? (
              <a
                href={safeSourceUrl}
                target="_blank"
                rel="noreferrer"
                title={audit.source_doc_title || "Abrir documento original no PNCP"}
              >
                <Button variant="ghost" size="sm" className="h-7 px-2 text-[11px]">
                  Abrir documento
                  <ExternalLink size={12} strokeWidth={1.5} />
                </Button>
              </a>
            ) : null}
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={loading}
              onClick={() => void runAudit(true)}
            >
              {loading ? (
                <Loader2 size={13} strokeWidth={1.5} className="animate-spin" />
              ) : (
                <RefreshCw size={13} strokeWidth={1.5} />
              )}
              {loading ? "Lendo PDF no PNCP..." : "Reprocessar"}
            </Button>
          </div>
        ) : null}
      </CardHeader>

      <CardContent className="pt-4">
        {loading ? (
          <div className="flex flex-col gap-3">
            <div className="flex items-center justify-between gap-2 text-[12px] text-text-secondary">
              <span className="inline-flex items-center gap-2">
                <Loader2 size={14} strokeWidth={1.5} className="animate-spin text-action" />
                Lendo PDF no PNCP...
              </span>
              <span className="font-mono-num text-[11px] text-text-muted">
                Buscando cláusulas críticas com citação de página
              </span>
            </div>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 6 }).map((_, idx) => (
                <Skeleton key={idx} className="h-24 w-full" />
              ))}
            </div>
          </div>
        ) : errorMsg ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-critical/30 bg-critical/10 px-3.5 py-3">
            <div className="flex items-start gap-2.5 text-[12px] text-critical">
              <AlertTriangle size={15} strokeWidth={1.5} className="mt-0.5 shrink-0" />
              <div>
                <div className="font-medium">
                  Não foi possível concluir a leitura auditável do edital.
                </div>
                <div className="mt-0.5 text-text-secondary">{errorMsg}</div>
              </div>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void runAudit(lastRefreshRef.current)}
            >
              <RefreshCw size={13} strokeWidth={1.5} />
              Tentar novamente
            </Button>
          </div>
        ) : !audit ? (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="max-w-3xl text-[12px] leading-relaxed text-text-secondary">
              Verificação sob demanda dos 6 pontos que costumam inviabilizar a entrega:{" "}
              <span className="text-text-primary">
                prazo de entrega, local/frete, amostra, atestado técnico, prazo de
                pagamento e garantia/validade — com página exata
              </span>
              .
            </p>
            <Button
              type="button"
              variant="primary"
              size="sm"
              onClick={() => void runAudit(false)}
            >
              <FileSearch size={14} strokeWidth={1.5} />
              Auditar PDF do Edital
            </Button>
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            {!audit.has_tr_content && audit.notice ? (
              <div className="flex items-start gap-2.5 rounded-md border border-warning/30 bg-warning/10 px-3 py-2.5 text-[12px] text-warning">
                <AlertTriangle size={15} strokeWidth={1.5} className="mt-0.5 shrink-0" />
                <span className="leading-relaxed">{audit.notice}</span>
              </div>
            ) : null}

            {audit.items_populated && audit.items_populated > 0 ? (
              <div className="flex items-center gap-2 rounded-md border border-positive/30 bg-positive/10 px-3 py-2 text-[12px] text-positive">
                <CheckCircle2 size={15} strokeWidth={1.5} className="shrink-0" />
                <span className="leading-relaxed">
                  {audit.items_populated} itens extraídos do PDF e adicionados à lista da licitação abaixo.
                </span>
              </div>
            ) : null}

            {audit.structured ? (
              <StructuredAuditSummary structured={audit.structured} />
            ) : null}

            <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
              {audit.findings.map((finding) => {
                const statusMeta =
                  RISK_BADGE_META[finding.risk_level] ?? RISK_BADGE_META.unknown;
                const expanded = Boolean(expandedKeys[finding.key]);
                const hasSnippet = Boolean(finding.snippet && finding.snippet.trim());
                const clauseText = finding.clause?.trim() || "";
                const pageClauseLabel = finding.page
                  ? clauseText
                    ? `p. ${finding.page} · ${clauseText}`
                    : `p. ${finding.page}`
                  : clauseText;

                return (
                  <div
                    key={finding.key}
                    className="flex flex-col justify-between gap-2 rounded-md border border-border-default bg-canvas p-3"
                  >
                    <div className="flex flex-col gap-1.5">
                      <div className="flex items-start justify-between gap-2">
                        <span className="text-[13px] font-medium leading-snug text-text-primary">
                          {finding.label}
                        </span>
                        <div className="flex shrink-0 items-center gap-1">
                          {pageClauseLabel ? (
                            <Badge
                              variant="neutral"
                              className="max-w-[160px] truncate font-mono-num"
                              title={pageClauseLabel}
                            >
                              {pageClauseLabel}
                            </Badge>
                          ) : null}
                          <Badge variant={statusMeta.variant}>{statusMeta.label}</Badge>
                        </div>
                      </div>

                      {finding.highlight ? (
                        <p className="text-[12px] leading-relaxed text-text-secondary">
                          {finding.highlight}
                        </p>
                      ) : null}
                    </div>

                    {hasSnippet ? (
                      <div className="pt-0.5">
                        <button
                          type="button"
                          onClick={() => toggleSnippet(finding.key)}
                          className="inline-flex items-center gap-1 text-[11px] font-medium text-action hover:underline cursor-pointer"
                        >
                          {expanded ? (
                            <>
                              Ocultar trecho
                              <ChevronUp size={13} strokeWidth={1.5} />
                            </>
                          ) : (
                            <>
                              Ver trecho literal
                              <ChevronDown size={13} strokeWidth={1.5} />
                            </>
                          )}
                        </button>
                        {expanded ? (
                          <blockquote className="mt-2 max-h-44 overflow-auto rounded-r border-l-2 border-border-strong bg-surface px-2.5 py-2 font-mono text-[11px] leading-relaxed text-text-secondary whitespace-pre-wrap break-words">
                            {finding.snippet}
                          </blockquote>
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                );
              })}
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export function TenderAnalyzer() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { user, hasRole } = useAuth();
  const { workspace } = useWorkspace();
  const canEdit = hasRole("analyst", "admin");

  const tenderId = (searchParams.get("id") || "").trim();
  const [step, setStep] = useState<StepId>(1);
  const [itemSearch, setItemSearch] = useState("");
  const [editalAudit, setEditalAudit] = useState<EditalAuditResult | null>(null);

  // Simulador embutido (Etapa 3)
  const [costPct, setCostPct] = useState<number>(74);
  const [marginPct, setMarginPct] = useState<number>(18);
  const [customCostText, setCustomCostText] = useState<string>("");

  // Decisão Final (Etapa 4)
  const [statusDraft, setStatusDraft] = useState<DecisionStatus>("watching");
  const [targetBidText, setTargetBidText] = useState<string>("");
  const [notesDraft, setNotesDraft] = useState<string>("");
  const [savedNotice, setSavedNotice] = useState<string>("");

  const dossierQuery = useQuery({
    queryKey: ["tender-dossier", tenderId],
    queryFn: () => b2gApi.tenderDossier(tenderId),
    enabled: Boolean(tenderId),
    retry: false,
  });

  const fallbackListQuery = useQuery({
    queryKey: ["analyze-picker", workspace.uf, workspace.ibge_codes.join(",")],
    queryFn: () =>
      b2gApi.regionTenders({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 12,
      }),
    enabled: !tenderId,
  });

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", user?.tenant_id ?? ""],
    queryFn: () => b2gApi.listDecisions(user!.tenant_id),
    enabled: Boolean(user?.tenant_id),
  });

  const existingDecision = useMemo(
    () =>
      (decisionsQuery.data?.decisions ?? []).find(
        (d) => d.numero_controle_pncp === tenderId,
      ),
    [decisionsQuery.data, tenderId],
  );

  const priceRefByItem = useMemo(() => {
    const map = new Map<number, ItemPriceReference>();
    for (const ref of dossierQuery.data?.price_references ?? []) {
      map.set(ref.numero_item, ref);
    }
    return map;
  }, [dossierQuery.data?.price_references]);

  useEffect(() => {
    setStep(1);
    setItemSearch("");
    setEditalAudit(null);
    setCustomCostText("");
    setSavedNotice("");
  }, [tenderId]);

  useEffect(() => {
    if (existingDecision) {
      setStatusDraft(existingDecision.status);
      setTargetBidText(
        existingDecision.target_bid_value > 0
          ? String(existingDecision.target_bid_value)
          : "",
      );
      setNotesDraft(existingDecision.notes ?? "");
    } else {
      setStatusDraft("watching");
      setTargetBidText("");
      setNotesDraft("");
    }
  }, [existingDecision, tenderId]);

  const saveDecisionMutation = useMutation({
    mutationFn: (overrideStatus?: DecisionStatus) => {
      const tenantId = user?.tenant_id ?? "";
      const st = overrideStatus ?? statusDraft;
      const val = Number(targetBidText.replace(",", ".")) || 0;
      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tenderId,
        status: st,
        target_bid_value: val,
        notes: notesDraft.trim(),
      });
    },
    onSuccess: (saved) => {
      setStatusDraft(saved.status);
      setSavedNotice("Decisão registrada na esteira da equipe.");
      if (user?.tenant_id) {
        void queryClient.invalidateQueries({
          queryKey: ["tenant-decisions", user.tenant_id],
        });
      }
    },
  });

  // Se aberto sem ?id=, exibe seletor rápido de editais da região
  if (!tenderId) {
    const candidates = fallbackListQuery.data?.tenders ?? [];
    return (
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3">
          <div>
            <h1 className="text-lg font-semibold tracking-[-0.02em] text-text-primary">
              Análise Guiada de Licitação
            </h1>
            <p className="text-[12px] text-text-secondary">
              Escolha um edital de {workspace.region_name} para percorrer as 4 etapas de decisão.
            </p>
          </div>
          <Link href="/">
            <Button variant="outline" size="sm">
              <ArrowLeft size={13} strokeWidth={1.5} />
              Voltar para Oportunidades
            </Button>
          </Link>
        </div>

        <Card>
          <CardHeader className="border-b border-border-default pb-3">
            <CardTitle className="text-[14px]">
              Principais oportunidades em {workspace.region_name}
            </CardTitle>
          </CardHeader>
          {fallbackListQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2 pt-4">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-11 w-full" />
              ))}
            </CardContent>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Órgão / Município</TableHead>
                    <TableHead>Objeto</TableHead>
                    <TableHead className="text-right">Valor Estimado</TableHead>
                    <TableHead className="text-right">Ação</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {candidates.map((row) => (
                    <TableRow
                      key={row.numero_controle_pncp}
                      onClick={() =>
                        router.push(
                          `/analyze/?id=${encodeURIComponent(row.numero_controle_pncp)}`,
                        )
                      }
                      className="cursor-pointer hover:bg-elevated/60"
                    >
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
                      <TableCell className="text-right">
                        <span className="inline-flex items-center gap-1 text-[12px] font-medium text-action">
                          Analisar <ArrowRight size={13} strokeWidth={1.5} />
                        </span>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      </div>
    );
  }

  if (dossierQuery.isLoading) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-14 w-full" />
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-80 w-full" />
      </div>
    );
  }

  if (dossierQuery.isError || !dossierQuery.data) {
    return (
      <Card>
        <CardContent className="flex flex-col items-start gap-3 py-10">
          <div className="flex items-center gap-2 text-[13px] text-critical">
            <AlertTriangle size={15} strokeWidth={1.5} />
            <span>Não foi possível carregar o dossiê deste edital ({tenderId}).</span>
          </div>
          <Link href="/">
            <Button variant="outline" size="sm">
              <ArrowLeft size={13} strokeWidth={1.5} />
              Voltar para Oportunidades
            </Button>
          </Link>
        </CardContent>
      </Card>
    );
  }

  const dossier = dossierQuery.data;
  const {
    tender,
    items,
    fiscal_score: fiscal,
    payment_execution: paymentExec,
    organ_history: hist,
    decision,
  } = dossier;
  const pncpUrl = buildPNCPUrl(tender.numero_controle_pncp);
  const paymentHealth = translatePaymentHealth(fiscal?.score, fiscal?.capag_nota);
  const verdictMeta = translateVerdict(decision.verdict);
  const prazoPagamentoFinding = editalAudit?.findings.find(
    (f) => f.key === "prazo_pagamento" && f.found === true,
  );
  const prazoPagamentoText =
    prazoPagamentoFinding?.highlight?.trim() || prazoPagamentoFinding?.snippet?.trim() || "";
  const prazoEditalMicroBlock = prazoPagamentoFinding ? (
    <div className="rounded-md border border-border-default bg-canvas p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-text-muted">
          <FileText size={13} strokeWidth={1.5} className="text-action" />
          Prazo previsto no Edital
        </span>
        {prazoPagamentoFinding.page ? (
          <Badge variant="neutral" className="font-mono-num">
            p. {prazoPagamentoFinding.page}
          </Badge>
        ) : null}
      </div>
      {prazoPagamentoText ? (
        <p className="mt-1.5 line-clamp-3 text-[12px] leading-relaxed text-text-secondary">
          {prazoPagamentoText}
        </p>
      ) : null}
    </div>
  ) : null;

  // Filtro local de itens (Etapa 1)
  const filteredItems = itemSearch.trim()
    ? items.filter((it) =>
        `${it.descricao} ${it.codigo_catmat}`
          .toLowerCase()
          .includes(itemSearch.trim().toLowerCase()),
      )
    : items;

  // Cálculos do Simulador Embutido (Etapa 3)
  const estimatedTotal = tender.valor_total_estimado > 0 ? tender.valor_total_estimado : 0;
  const parsedCustomCost = Number(customCostText.replace(",", "."));
  const simulatedCost =
    customCostText.trim() !== "" && !Number.isNaN(parsedCustomCost) && parsedCustomCost > 0
      ? parsedCustomCost
      : estimatedTotal * (costPct / 100);
  const simulatedBid = simulatedCost * (1 + marginPct / 100);
  const simulatedProfit = simulatedBid - simulatedCost;
  const simulatedDiscountPct =
    estimatedTotal > 0 ? ((estimatedTotal - simulatedBid) / estimatedTotal) * 100 : 0;
  const organAvgDiscount = Number(hist.amostras_desconto) > 0 ? hist.desconto_medio_pct : null;

  const viabilityStatus =
    estimatedTotal <= 0
      ? { label: "Sem valor estimado de referência", variant: "neutral" as const }
      : simulatedBid > estimatedTotal
        ? { label: "Acima do teto estimado (risco de desclassificação)", variant: "critical" as const }
        : organAvgDiscount !== null && simulatedDiscountPct >= organAvgDiscount
          ? { label: "Competitivo frente ao histórico do órgão", variant: "positive" as const }
          : organAvgDiscount !== null && simulatedDiscountPct >= organAvgDiscount * 0.65
            ? { label: "Na faixa competitiva — margem viável", variant: "action" as const }
            : { label: "Dentro do teto — validar concorrência no pregão", variant: "warning" as const };

  return (
    <div className="flex flex-col gap-4">
      {/* Cabeçalho Fixo do Edital */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <Link href="/" className="mt-0.5">
            <Button variant="outline" size="icon" title="Voltar para Oportunidades">
              <ArrowLeft size={14} strokeWidth={1.5} />
            </Button>
          </Link>
          <div>
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge variant={verdictMeta.variant}>{verdictMeta.label}</Badge>
              {tender.nicho_label ? (
                <Badge variant="action">{tender.nicho_label.split(",")[0]}</Badge>
              ) : null}
              <Badge variant="neutral">{tender.modalidade_nome || "Edital"}</Badge>
              {tender.has_me_epp_benefit ? (
                <Badge variant="positive">
                  <ShieldCheck size={11} strokeWidth={1.5} />
                  {tender.me_epp_benefit_label || "ME/EPP"}
                </Badge>
              ) : null}
              {tender.has_orcamento_sigiloso ? (
                <Badge variant="warning">
                  <Lock size={11} strokeWidth={1.5} />
                  Orçamento sigiloso
                </Badge>
              ) : null}
              <span className="font-mono-num text-[11px] text-text-muted">
                {formatBRL(tender.valor_total_estimado)}
              </span>
            </div>
            <h1 className="mt-1 text-lg font-semibold leading-snug tracking-[-0.02em] text-text-primary">
              {tender.orgao_razao_social}
            </h1>
            <p className="font-mono-num text-[11px] text-text-muted">
              {tender.municipio_nome} ({tender.uf}) · Publicado em{" "}
              {formatDateBR(tender.data_publicacao)} · {tender.numero_controle_pncp}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {pncpUrl ? (
            <a href={pncpUrl} target="_blank" rel="noreferrer">
              <Button variant="outline" size="sm">
                Portal PNCP
                <ExternalLink size={12} strokeWidth={1.5} />
              </Button>
            </a>
          ) : null}
        </div>
      </div>

      {/* Stepper Visual 1/4 -> 4/4 */}
      <div className="grid grid-cols-2 gap-2 lg:grid-cols-4">
        {STEPS.map((s) => {
          const active = step === s.id;
          const completed = step > s.id;
          return (
            <button
              key={s.id}
              type="button"
              onClick={() => setStep(s.id)}
              className={cn(
                "flex items-start gap-2.5 rounded-md border p-3 text-left transition-colors cursor-pointer",
                active
                  ? "border-action bg-action/10"
                  : completed
                    ? "border-positive/40 bg-surface"
                    : "border-border-default bg-surface hover:border-border-strong",
              )}
            >
              <span
                className={cn(
                  "mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full font-mono-num text-[11px] font-semibold",
                  active
                    ? "bg-action text-canvas"
                    : completed
                      ? "bg-positive/20 text-positive"
                      : "bg-elevated text-text-muted",
                )}
              >
                {completed ? <Check size={12} strokeWidth={2.5} /> : s.id}
              </span>
              <div className="min-w-0">
                <div className="text-[12px] font-semibold text-text-primary">
                  {s.id}. {s.label}
                </div>
                <div className="truncate text-[11px] text-text-muted">{s.question}</div>
              </div>
            </button>
          );
        })}
      </div>

      {/* ETAPA 1: Escopo & Itens */}
      {step === 1 ? (
        <div className="flex flex-col gap-4">
          <EditalAuditCard
            key={tenderId}
            numeroControle={tender.numero_controle_pncp}
            audit={editalAudit}
            onAuditChange={setEditalAudit}
            onItemsPopulated={() => {
              void queryClient.invalidateQueries({ queryKey: ["tender-dossier", tenderId] });
            }}
          />

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
            <Card className="lg:col-span-5">
            <CardHeader className="border-b border-border-default pb-3">
              <CardTitle className="flex items-center gap-2 text-[14px]">
                <FileText size={15} strokeWidth={1.5} className="text-action" />
                O que o órgão quer comprar
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4 pt-4">
              <p className="text-[13px] leading-relaxed text-text-primary">
                {tender.objeto_compra}
              </p>

              <div className="grid grid-cols-2 gap-2.5">
                <div className="rounded-md border border-border-default bg-canvas p-3">
                  <span className="text-[10px] uppercase tracking-wider text-text-muted">
                    Valor Estimado
                  </span>
                  <div className="mt-1 font-mono-num text-base font-semibold text-text-primary">
                    {formatBRL(tender.valor_total_estimado)}
                  </div>
                </div>
                <div className="rounded-md border border-border-default bg-canvas p-3">
                  <span className="text-[10px] uppercase tracking-wider text-text-muted">
                    Itens Detalhados
                  </span>
                  <div className="mt-1 font-mono-num text-base font-semibold text-text-primary">
                    {formatInteger(items.length)}
                  </div>
                </div>
              </div>

              <div className="rounded-md border border-border-default bg-canvas p-3 text-[12px] text-text-secondary">
                <strong className="text-text-primary">Pergunta desta etapa:</strong> sua empresa
                consegue entregar esse escopo no município de{" "}
                <span className="text-text-primary">
                  {tender.municipio_nome} ({tender.uf})
                </span>
                ? Se sim, avance para checar se o órgão paga em dia.
              </div>
            </CardContent>
          </Card>

          <Card className="lg:col-span-7">
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
              <CardTitle className="flex items-center gap-2 text-[14px]">
                <Package size={15} strokeWidth={1.5} className="text-action" />
                Itens Oficiais do Edital ({items.length})
              </CardTitle>
              {items.length > 5 ? (
                <Input
                  value={itemSearch}
                  onChange={(e) => setItemSearch(e.target.value)}
                  placeholder="Filtrar itens..."
                  className="h-7 w-48 text-[12px]"
                />
              ) : null}
            </CardHeader>
            {items.length === 0 ? (
              <CardContent className="py-8 text-[12px] text-text-secondary">
                Os itens detalhados deste edital ainda não foram baixados do PNCP. Você pode
                continuar a análise usando o valor global estimado ou consultar o edital completo no
                Portal PNCP.
              </CardContent>
            ) : (
              <div className="max-h-[420px] overflow-auto">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-12">#</TableHead>
                      <TableHead>Descrição</TableHead>
                      <TableHead className="text-right">Qtd.</TableHead>
                      <TableHead className="text-right">Unit. Est.</TableHead>
                      <TableHead className="text-right">Ref. Histórica (p50)</TableHead>
                      <TableHead className="text-right">Total</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {filteredItems.map((it) => {
                      const ref = priceRefByItem.get(it.numero_item);
                      return (
                        <TableRow key={it.item_key}>
                          <TableCell className="font-mono-num text-text-muted">
                            {it.numero_item}
                          </TableCell>
                          <TableCell className="max-w-[340px]">
                            <div className="line-clamp-2 text-[12px] text-text-primary">
                              {it.descricao}
                            </div>
                            {it.is_me_epp_exclusivo === 1 ||
                            it.is_cota_reservada === 1 ||
                            it.orcamento_sigiloso === 1 ||
                            it.codigo_catmat ? (
                              <div className="mt-1 flex flex-wrap items-center gap-1.5">
                                {it.is_me_epp_exclusivo === 1 ? (
                                  <Badge variant="positive" className="px-1.5 py-0 text-[10px]">
                                    Exclusivo ME/EPP
                                  </Badge>
                                ) : null}
                                {it.is_cota_reservada === 1 ? (
                                  <Badge variant="positive" className="px-1.5 py-0 text-[10px]">
                                    Cota ME/EPP
                                  </Badge>
                                ) : null}
                                {it.orcamento_sigiloso === 1 ? (
                                  <Badge variant="warning" className="px-1.5 py-0 text-[10px]">
                                    Sigiloso
                                  </Badge>
                                ) : null}
                                {it.codigo_catmat ? (
                                  <Link
                                    href={`/prices/?catmat=${encodeURIComponent(it.codigo_catmat)}&uf=${encodeURIComponent(tender.uf)}`}
                                    className="inline-flex items-center gap-1 font-mono-num text-[10px] text-action hover:underline"
                                  >
                                    CATMAT {it.codigo_catmat} · Ver curva <ArrowUpRight size={10} />
                                  </Link>
                                ) : null}
                              </div>
                            ) : null}
                          </TableCell>
                          <TableCell className="text-right font-mono-num text-[12px] text-text-secondary">
                            {formatInteger(it.quantidade)} {it.unidade_medida}
                          </TableCell>
                          <TableCell className="text-right font-mono-num text-[12px]">
                            {formatBRL(it.valor_unitario_estimado)}
                          </TableCell>
                          <TableCell className="text-right text-[12px]">
                            {ref ? (
                              <div className="flex flex-col items-end whitespace-nowrap">
                                <span
                                  className="font-mono-num font-medium text-text-primary"
                                  title={`Faixa p25–p75: ${formatBRL(ref.p25)} – ${formatBRL(ref.p75)} (${ref.sample_count} amostras)`}
                                >
                                  {formatBRL(ref.median)}
                                </span>
                                <span className="font-mono-num text-[11px] text-text-muted">
                                  {it.valor_unitario_estimado > 0 ? (
                                    <>
                                      {ref.delta_vs_estimated_pct >= 5 ? (
                                        <span className="text-positive">
                                          Est. +{Math.round(ref.delta_vs_estimated_pct)}%
                                        </span>
                                      ) : ref.delta_vs_estimated_pct <= -10 ? (
                                        <span className="text-warning">
                                          Est. {Math.round(ref.delta_vs_estimated_pct)}%
                                        </span>
                                      ) : (
                                        <span>Na média</span>
                                      )}
                                      {" · "}
                                    </>
                                  ) : null}
                                  {ref.sample_count}x{" "}
                                  {ref.match_source === "catmat" ? "CATMAT" : "Texto"}
                                </span>
                              </div>
                            ) : (
                              <span className="font-mono-num text-text-muted">—</span>
                            )}
                          </TableCell>
                          <TableCell className="text-right font-mono-num text-[12px] font-medium">
                            {formatCompactBRL(it.valor_total_estimado)}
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
        </div>
      ) : null}

      {/* ETAPA 2: Capacidade de Pagamento */}
      {step === 2 ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
            <Card className="lg:col-span-7">
              <CardHeader className="border-b border-border-default pb-3">
                <CardTitle className="flex items-center gap-2 text-[14px]">
                  <ShieldCheck size={15} strokeWidth={1.5} className="text-action" />
                  Esse órgão paga em dia?
                </CardTitle>
              </CardHeader>
              <CardContent className="flex flex-col gap-4 pt-4">
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border-default bg-canvas p-4">
                  <div>
                    <Badge variant={paymentHealth.variant}>{paymentHealth.title}</Badge>
                    <p className="mt-2 max-w-xl text-[13px] leading-relaxed text-text-secondary">
                      {paymentHealth.summary}
                    </p>
                  </div>
                  {fiscal ? (
                    <div className="text-right">
                      <span className="text-[10px] uppercase tracking-wider text-text-muted">
                        Índice de Liquidez
                      </span>
                      <div className="font-mono-num text-3xl font-semibold text-text-primary">
                        {fiscal.score.toFixed(0)}
                        <span className="text-sm text-text-muted">/100</span>
                      </div>
                    </div>
                  ) : null}
                </div>

                {fiscal ? (
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                    <div className="rounded-md border border-border-default bg-canvas p-3">
                      <span className="text-[11px] text-text-muted">
                        Nota do Tesouro (CAPAG)
                      </span>
                      <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                        {fiscal.capag_nota || "—"}
                      </div>
                      <p className="mt-1 text-[11px] text-text-muted">
                        A/B indica boa capacidade de pagamento oficial.
                      </p>
                    </div>
                    <div className="rounded-md border border-border-default bg-canvas p-3">
                      <span className="text-[11px] text-text-muted">
                        Contas a Pagar vs. Receita
                      </span>
                      <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                        {fiscal.rap_sobre_rcl_pct !== undefined
                          ? formatPercent(fiscal.rap_sobre_rcl_pct)
                          : "—"}
                      </div>
                      <p className="mt-1 text-[11px] text-text-muted">
                        Quanto menor, menor o acúmulo de contas atrasadas.
                      </p>
                    </div>
                    <div className="rounded-md border border-border-default bg-canvas p-3">
                      <span className="text-[11px] text-text-muted">Folga em Caixa</span>
                      <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                        {fiscal.cobertura_caixa !== undefined
                          ? `${fiscal.cobertura_caixa.toFixed(2)}x`
                          : "—"}
                      </div>
                      <p className="mt-1 text-[11px] text-text-muted">
                        Acima de 1,0x significa caixa cobre obrigações imediatas.
                      </p>
                    </div>
                  </div>
                ) : null}

                {!paymentExec ? prazoEditalMicroBlock : null}
              </CardContent>
            </Card>

            <Card className="lg:col-span-5">
              <CardHeader className="border-b border-border-default pb-3">
                <CardTitle className="flex items-center gap-2 text-[14px]">
                  <Landmark size={15} strokeWidth={1.5} className="text-action" />
                  Perfil do Comprador
                </CardTitle>
              </CardHeader>
              <CardContent className="flex flex-col gap-3 pt-4 text-[13px]">
                <div className="flex justify-between border-b border-border-default/60 pb-2">
                  <span className="text-text-muted">Órgão</span>
                  <span className="text-right font-medium text-text-primary">
                    {tender.orgao_razao_social}
                  </span>
                </div>
                <div className="flex justify-between border-b border-border-default/60 pb-2">
                  <span className="text-text-muted">CNPJ</span>
                  <span className="font-mono-num text-text-primary">
                    {formatCNPJ(tender.orgao_cnpj)}
                  </span>
                </div>
                <div className="flex justify-between border-b border-border-default/60 pb-2">
                  <span className="text-text-muted">Editais recentes capturados</span>
                  <span className="font-mono-num font-medium text-text-primary">
                    {formatInteger(Number(hist.total_editais))}
                  </span>
                </div>
                <div className="flex justify-between pb-1">
                  <span className="text-text-muted">Volume total comprado</span>
                  <span className="font-mono-num font-medium text-text-primary">
                    {formatCompactBRL(hist.volume_estimado_total)}
                  </span>
                </div>
              </CardContent>
            </Card>
          </div>

          {paymentExec ? (
            <Card>
              <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
                <CardTitle className="flex items-center gap-2 text-[14px]">
                  <Banknote size={15} strokeWidth={1.5} className="text-action" />
                  Execução Real de Pagamentos (SICONFI RREO)
                </CardTitle>
                <div className="flex items-center gap-2">
                  <span className="font-mono-num text-[11px] text-text-muted">
                    {paymentExec.ano} · {paymentExec.bimestre}º Bimestre
                  </span>
                  <Badge variant={paymentExecutionBadgeVariant(paymentExec.pct_pago_sobre_liquidado)}>
                    {paymentExec.status_label}
                  </Badge>
                </div>
              </CardHeader>
              <CardContent className="flex flex-col gap-4 pt-4">
                <div className="flex flex-col gap-2">
                  <div className="flex flex-wrap items-baseline justify-between gap-2">
                    <div className="flex items-baseline gap-2">
                      <span className="font-mono-num text-2xl font-semibold leading-none tracking-[-0.02em] text-text-primary">
                        {paymentExec.pct_pago_sobre_liquidado.toFixed(1)}%
                      </span>
                      <span className="text-[12px] text-text-secondary">
                        das notas liquidadas pagas
                      </span>
                    </div>
                    <span className="font-mono-num text-[11px] text-text-muted">
                      {paymentExec.ano} · {paymentExec.bimestre}º Bimestre
                    </span>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-subtle">
                    <div
                      className={cn(
                        "h-full rounded-full transition-all",
                        paymentExec.pct_pago_sobre_liquidado >= 95
                          ? "bg-positive"
                          : paymentExec.pct_pago_sobre_liquidado >= 85
                            ? "bg-warning"
                            : "bg-critical",
                      )}
                      style={{
                        width: `${Math.max(0, Math.min(100, paymentExec.pct_pago_sobre_liquidado))}%`,
                      }}
                    />
                  </div>
                </div>

                <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                  <div className="rounded-md border border-border-default bg-canvas p-3">
                    <span className="text-[11px] text-text-muted">Empenhado</span>
                    <div
                      className="mt-1 font-mono-num text-base font-semibold text-text-primary"
                      title={formatBRL(paymentExec.despesas_empenhadas)}
                    >
                      {formatCompactBRL(paymentExec.despesas_empenhadas)}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-canvas p-3">
                    <span className="text-[11px] text-text-muted">Liquidado</span>
                    <div
                      className="mt-1 font-mono-num text-base font-semibold text-text-primary"
                      title={formatBRL(paymentExec.despesas_liquidadas)}
                    >
                      {formatCompactBRL(paymentExec.despesas_liquidadas)}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-canvas p-3">
                    <span className="text-[11px] text-text-muted">Pago</span>
                    <div
                      className="mt-1 font-mono-num text-base font-semibold text-text-primary"
                      title={formatBRL(paymentExec.despesas_pagas)}
                    >
                      {formatCompactBRL(paymentExec.despesas_pagas)}
                    </div>
                  </div>
                </div>

                {prazoEditalMicroBlock}
              </CardContent>
            </Card>
          ) : null}
        </div>
      ) : null}

      {/* ETAPA 3: Viabilidade & Concorrência (Simulador Embutido) */}
      {step === 3 ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <Card className="lg:col-span-7">
            <CardHeader className="border-b border-border-default pb-3">
              <CardTitle className="flex items-center gap-2 text-[14px]">
                <Calculator size={15} strokeWidth={1.5} className="text-action" />
                Simulador de Viabilidade (sem sair do edital)
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4 pt-4">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                    Seu Custo Total Estimado (R$)
                  </label>
                  <Input
                    value={customCostText}
                    onChange={(e) => setCustomCostText(e.target.value)}
                    placeholder={simulatedCost.toFixed(2)}
                    className="font-mono-num"
                  />
                  <div className="mt-1.5 flex items-center gap-1">
                    {[65, 72, 78, 84].map((pct) => (
                      <button
                        key={pct}
                        type="button"
                        onClick={() => {
                          setCostPct(pct);
                          setCustomCostText("");
                        }}
                        className={cn(
                          "h-6 rounded border px-2 font-mono-num text-[10px] cursor-pointer",
                          customCostText === "" && costPct === pct
                            ? "border-action bg-action/12 text-action"
                            : "border-border-default bg-canvas text-text-muted hover:text-text-primary",
                        )}
                      >
                        {pct}% do edital
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                    Margem Líquida Desejada (%)
                  </label>
                  <Input
                    type="number"
                    min={1}
                    max={100}
                    value={marginPct}
                    onChange={(e) => setMarginPct(Number(e.target.value) || 0)}
                    className="font-mono-num"
                  />
                  <div className="mt-1.5 flex items-center gap-1">
                    {[10, 15, 20, 30].map((m) => (
                      <button
                        key={m}
                        type="button"
                        onClick={() => setMarginPct(m)}
                        className={cn(
                          "h-6 rounded border px-2 font-mono-num text-[10px] cursor-pointer",
                          marginPct === m
                            ? "border-positive bg-positive/12 text-positive"
                            : "border-border-default bg-canvas text-text-muted hover:text-text-primary",
                        )}
                      >
                        +{m}%
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 rounded-md border border-border-default bg-canvas p-4 sm:grid-cols-3">
                <div>
                  <span className="text-[10px] uppercase tracking-wider text-text-muted">
                    Lance Sugerido
                  </span>
                  <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                    {formatBRL(simulatedBid)}
                  </div>
                  <span className="font-mono-num text-[11px] text-text-muted">
                    {simulatedDiscountPct >= 0
                      ? `${simulatedDiscountPct.toFixed(1)}% abaixo do teto`
                      : `${Math.abs(simulatedDiscountPct).toFixed(1)}% acima do teto`}
                  </span>
                </div>

                <div>
                  <span className="text-[10px] uppercase tracking-wider text-text-muted">
                    Lucro Estimado
                  </span>
                  <div className="mt-1 font-mono-num text-lg font-semibold text-positive">
                    {formatBRL(simulatedProfit)}
                  </div>
                  <span className="font-mono-num text-[11px] text-text-muted">
                    Margem de {marginPct}%
                  </span>
                </div>

                <div>
                  <span className="text-[10px] uppercase tracking-wider text-text-muted">
                    Desconto Médio do Órgão
                  </span>
                  <div className="mt-1 font-mono-num text-lg font-semibold text-action">
                    {organAvgDiscount !== null ? formatPercent(organAvgDiscount) : "Sem histórico"}
                  </div>
                  <span className="font-mono-num text-[11px] text-text-muted">
                    {organAvgDiscount !== null
                      ? `Base: ${formatInteger(Number(hist.amostras_desconto))} itens`
                      : "Use o teto como referência"}
                  </span>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2">
                <Badge variant={viabilityStatus.variant}>{viabilityStatus.label}</Badge>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setTargetBidText(simulatedBid.toFixed(2));
                    setStep(4);
                  }}
                >
                  Levar este lance para a Decisão Final
                  <ArrowRight size={13} strokeWidth={1.5} />
                </Button>
              </div>
            </CardContent>
          </Card>

          <Card className="lg:col-span-5">
            <CardHeader className="flex-col items-start gap-1.5 border-b border-border-default pb-3">
              <CardTitle className="flex items-center gap-2 text-[14px]">
                <Users size={15} strokeWidth={1.5} className="text-action" />
                Quem costuma ganhar neste órgão
              </CardTitle>
              {hist.winners_scope_label ? (
                <Badge
                  variant={
                    hist.winners_scope === "region_same_niche" ? "action" : "neutral"
                  }
                  className="max-w-full whitespace-normal text-left"
                >
                  {hist.winners_scope_label}
                </Badge>
              ) : null}
            </CardHeader>
            <CardContent className="flex flex-col gap-2.5 pt-4">
              {dossier.shared_partners_alerts && dossier.shared_partners_alerts.length > 0 ? (
                <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-[12px] text-warning">
                  <AlertTriangle size={14} strokeWidth={1.5} className="mt-0.5 shrink-0" />
                  <span>
                    Alerta de Quadro Societário (QSA):{" "}
                    <span className="font-mono-num font-semibold">
                      {dossier.shared_partners_alerts.length}
                    </span>{" "}
                    sócio(s) em comum identificados entre os principais vencedores deste órgão.
                  </span>
                </div>
              ) : null}

              {(() => {
                const topWinners = resolveTopWinners(
                  dossier.enriched_winners,
                  hist.top_winners,
                );
                if (topWinners.length === 0) {
                  return (
                    <p className="text-[12px] text-text-secondary">
                      Ainda não há histórico de vencedores no nicho{" "}
                      {tender.nicho_label || "deste edital"} para este órgão ou região.
                    </p>
                  );
                }

                const hasSanctionedWinner = topWinners.some(
                  (w) => w.is_sanctioned_ceis === true,
                );

                return (
                  <>
                    {hasSanctionedWinner ? (
                      <div className="flex items-start gap-2 rounded-md border border-positive/30 bg-positive/10 px-3 py-2 text-[12px] text-positive">
                        <ShieldCheck size={14} strokeWidth={1.5} className="mt-0.5 shrink-0" />
                        <span>
                          Espaço competitivo aberto: concorrente habitual consta como impedido de
                          licitar no CEIS (CGU).
                        </span>
                      </div>
                    ) : null}

                    {topWinners.map((w, idx) => {
                      const proximityBadge = getProximityBadgeMeta(w);
                      const hasSharedPartner = Boolean(
                        w.shared_partners && w.shared_partners.length > 0,
                      );
                      const isSanctionedCeis = w.is_sanctioned_ceis === true;
                      const profileCnpj = normalizeCNPJ(w.cnpj) || w.cnpj;

                      return (
                        <div
                          key={w.cnpj || `${idx}`}
                          className="flex flex-col gap-2 rounded-md border border-border-default bg-canvas p-3"
                        >
                          <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0">
                              <div className="truncate text-[12px] font-medium text-text-primary">
                                #{idx + 1} · {w.razao_social || "Fornecedor"}
                              </div>
                              <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono-num text-[11px] text-text-muted">
                                <span>{formatCNPJ(w.cnpj)}</span>
                                <span aria-hidden="true">·</span>
                                <span title={formatBRL(w.valor_total)}>
                                  {formatInteger(w.vitorias)}{" "}
                                  {w.vitorias === 1 ? "vitória" : "vitórias"} ·{" "}
                                  {formatCompactBRL(w.valor_total)}
                                </span>
                              </div>
                            </div>
                            <Link href={`/competitors/?cnpj=${profileCnpj}`} className="shrink-0">
                              <Button variant="ghost" size="sm" className="h-7 px-2 text-[11px]">
                                Ver perfil <ArrowUpRight size={11} strokeWidth={1.5} />
                              </Button>
                            </Link>
                          </div>

                          {w.porte || proximityBadge || hasSharedPartner || isSanctionedCeis ? (
                            <div className="flex flex-wrap items-center gap-1.5">
                              {w.porte ? (
                                <Badge variant="neutral">{w.porte}</Badge>
                              ) : null}
                              {proximityBadge ? (
                                <Badge variant={proximityBadge.variant}>
                                  {proximityBadge.label}
                                </Badge>
                              ) : null}
                              {hasSharedPartner ? (
                                <Badge
                                  variant="warning"
                                  title={w.shared_partners?.join(", ")}
                                >
                                  <AlertTriangle size={11} strokeWidth={1.5} />
                                  Sócio em comum
                                </Badge>
                              ) : null}
                              {isSanctionedCeis ? (
                                <Badge variant="critical">
                                  <Ban size={11} strokeWidth={1.5} />
                                  Impedido de licitar (CEIS)
                                </Badge>
                              ) : null}
                            </div>
                          ) : null}

                          {w.ceis_sanction_summary ? (
                            <p className="text-[11px] leading-snug text-text-secondary">
                              {w.ceis_sanction_summary}
                            </p>
                          ) : null}

                          {w.enriched &&
                          (w.data_inicio_atividade ||
                            w.capital_social !== undefined ||
                            w.cnae_principal) ? (
                            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 border-t border-border-default/60 pt-1.5 text-[11px] text-text-muted">
                              {w.data_inicio_atividade ? (
                                <span className="font-mono-num">
                                  Abertura: {formatDateBR(w.data_inicio_atividade)}
                                </span>
                              ) : null}
                              {w.capital_social !== undefined ? (
                                <span className="font-mono-num">
                                  Capital: {formatBRL(w.capital_social)}
                                </span>
                              ) : null}
                              {w.cnae_principal ? (
                                <span className="min-w-0 truncate" title={w.cnae_principal}>
                                  CNAE: {w.cnae_principal}
                                </span>
                              ) : null}
                            </div>
                          ) : null}
                        </div>
                      );
                    })}
                  </>
                );
              })()}
            </CardContent>
          </Card>
        </div>
      ) : null}

      {/* ETAPA 4: Decisão Final */}
      {step === 4 ? (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
          <Card className="lg:col-span-6">
            <CardHeader className="border-b border-border-default pb-3">
              <CardTitle className="flex items-center gap-2 text-[14px]">
                <Building2 size={15} strokeWidth={1.5} className="text-action" />
                Resumo Objetivo para Decisão
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-3 pt-4">
              <div className="flex items-center justify-between rounded-md border border-border-default bg-canvas p-3">
                <div>
                  <span className="text-[11px] text-text-muted">Recomendação do Sistema</span>
                  <div className="mt-1">
                    <Badge variant={verdictMeta.variant}>{verdictMeta.label}</Badge>
                  </div>
                </div>
                <div className="text-right font-mono-num">
                  <span className="text-[10px] uppercase text-text-muted">Índice Geral</span>
                  <div className="text-2xl font-semibold text-text-primary">
                    {decision.score_total}/100
                  </div>
                </div>
              </div>

              {decision.fatores_positivos.length > 0 ? (
                <div className="flex flex-col gap-1.5">
                  <span className="text-[11px] font-medium uppercase tracking-wider text-text-muted">
                    Pontos a favor
                  </span>
                  {decision.fatores_positivos.map((p, idx) => (
                    <div key={idx} className="flex items-start gap-2 text-[12px] text-text-secondary">
                      <CheckCircle2 size={14} className="mt-0.5 shrink-0 text-positive" />
                      <span>{p}</span>
                    </div>
                  ))}
                </div>
              ) : null}

              {decision.riscos.length > 0 ? (
                <div className="flex flex-col gap-1.5 pt-1">
                  <span className="text-[11px] font-medium uppercase tracking-wider text-text-muted">
                    Pontos de atenção
                  </span>
                  {decision.riscos.map((r, idx) => (
                    <div key={idx} className="flex items-start gap-2 text-[12px] text-text-secondary">
                      <AlertTriangle size={14} className="mt-0.5 shrink-0 text-warning" />
                      <span>{r}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </CardContent>
          </Card>

          <Card className="lg:col-span-6">
            <CardHeader className="border-b border-border-default pb-3">
              <CardTitle className="flex items-center justify-between text-[14px]">
                <span>Registrar Decisão na Esteira</span>
                {!canEdit ? (
                  <Badge variant="neutral">
                    <Lock size={11} /> Somente leitura
                  </Badge>
                ) : null}
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4 pt-4">
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {(
                  [
                    { id: "watching", label: "Acompanhar", icon: Bookmark },
                    { id: "bidding", label: "Montar Proposta", icon: Scale },
                    { id: "won", label: "Ganho", icon: Trophy },
                    { id: "discarded", label: "Descartar", icon: XCircle },
                  ] as const
                ).map((opt) => {
                  const Icon = opt.icon;
                  const active = statusDraft === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      disabled={!canEdit}
                      onClick={() => setStatusDraft(opt.id)}
                      className={cn(
                        "flex flex-col items-center justify-center gap-1 rounded-md border p-2.5 text-[11px] font-medium transition-colors",
                        canEdit ? "cursor-pointer" : "cursor-not-allowed opacity-70",
                        active
                          ? "border-action bg-action/12 text-action"
                          : "border-border-default bg-canvas text-text-secondary hover:text-text-primary",
                      )}
                    >
                      <Icon size={15} strokeWidth={1.5} />
                      <span>{opt.label}</span>
                    </button>
                  );
                })}
              </div>

              <div>
                <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                  Lance Alvo Definido (R$)
                </label>
                <Input
                  value={targetBidText}
                  disabled={!canEdit}
                  onChange={(e) => setTargetBidText(e.target.value)}
                  placeholder="Ex: 380000.00"
                  className="font-mono-num"
                />
              </div>

              <div>
                <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                  Justificativa / Próximo Passo da Equipe
                </label>
                <Input
                  value={notesDraft}
                  disabled={!canEdit}
                  onChange={(e) => setNotesDraft(e.target.value)}
                  placeholder="Ex: Margem validada em 18%, solicitar certidões até sexta."
                />
              </div>

              {savedNotice ? (
                <div className="rounded-md border border-positive/40 bg-positive/10 px-3 py-2 text-[12px] text-positive">
                  {savedNotice}
                </div>
              ) : null}

              <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                <Link href="/?tab=pipeline">
                  <Button variant="outline" size="sm">
                    Ver Minha Esteira
                  </Button>
                </Link>
                {canEdit ? (
                  <Button
                    type="button"
                    size="md"
                    disabled={saveDecisionMutation.isPending}
                    onClick={() => saveDecisionMutation.mutate(undefined)}
                  >
                    <Save size={14} strokeWidth={1.5} />
                    {saveDecisionMutation.isPending ? "Salvando..." : "Salvar Decisão"}
                  </Button>
                ) : null}
              </div>
            </CardContent>
          </Card>
        </div>
      ) : null}

      {/* Navegação Inferior do Stepper */}
      <div className="flex items-center justify-between border-t border-border-default pt-3">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={step === 1}
          onClick={() => setStep((s) => Math.max(1, s - 1) as StepId)}
        >
          <ArrowLeft size={13} strokeWidth={1.5} />
          Etapa anterior
        </Button>
        <span className="font-mono-num text-[11px] text-text-muted">
          Etapa {step} de 4 · {STEPS[step - 1]?.label ?? ""}
        </span>
        <Button
          type="button"
          size="sm"
          disabled={step === 4}
          onClick={() => setStep((s) => Math.min(4, s + 1) as StepId)}
        >
          Próxima etapa
          <ArrowRight size={13} strokeWidth={1.5} />
        </Button>
      </div>
    </div>
  );
}
