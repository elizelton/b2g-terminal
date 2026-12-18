"use client";

import { useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  ArrowRight,
  ExternalLink,
  FileSearch,
  Loader2,
  RefreshCw,
} from "lucide-react";
import {
  type AuditFinding,
  type CategorySignal,
  type EditalAuditResult,
  type StructuredEditalSummary,
  type TenderDossierResponse,
} from "@/lib/api";
import { cn } from "@/lib/utils";

export type AnalyzeStepKey =
  | "review"
  | "simulate"
  | "decision"
  | "confirmed"
  | "prepare";

interface StepReviewProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  auditLoading: boolean;
  auditError: string | null;
  onRunAudit: (refresh: boolean) => void;
  onGoStep: (step: AnalyzeStepKey) => void;
}

interface GeneralConditionCard {
  key: string;
  title: string;
  summary: string;
  detail?: string;
  status: "ok" | "attention" | "unknown";
  page?: number;
  clause?: string;
  snippet?: string;
}

export function formatEntregaSummary(
  dias?: number | null,
  tipo?: string,
): string | null {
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

export function formatFreteSummary(modalidade?: string): string | null {
  const raw = modalidade?.trim() || "";
  const norm = raw.toLowerCase();
  if (!norm || norm === "nao_informado") return null;
  if (norm === "cif") return "Frete CIF (por conta do fornecedor)";
  if (norm === "fob") return "Frete FOB (retirada no local)";
  if (norm === "entrega_local" || norm === "local") return "Entrega local";
  return `Frete ${raw}`;
}

function findAuditFinding(
  findings: AuditFinding[] | undefined,
  keys: string[],
): AuditFinding | undefined {
  if (!findings || findings.length === 0) return undefined;
  return findings.find((f) => keys.includes(f.key));
}

function buildConditionCards(
  audit: EditalAuditResult | null,
): GeneralConditionCard[] {
  const s: StructuredEditalSummary | null | undefined = audit?.structured;
  const findings = audit?.findings;

  const fEntrega = findAuditFinding(findings, ["prazo_entrega"]);
  const fLocal = findAuditFinding(findings, ["local_entrega"]);
  const fPagamento = findAuditFinding(findings, ["prazo_pagamento"]);
  const fGarantia = findAuditFinding(findings, [
    "garantia_validade",
    "garantia",
  ]);
  const fAmostra = findAuditFinding(findings, ["amostra"]);
  const fAtestado = findAuditFinding(findings, ["atestado_tecnico"]);

  const entregaText = formatEntregaSummary(
    s?.prazo_entrega_dias,
    s?.prazo_entrega_tipo,
  );
  const freteText = formatFreteSummary(s?.frete_modalidade);
  const localEndereco = s?.local_entrega_endereco?.trim() || "";
  const pagamentoCondicao = s?.pagamento_condicao?.trim() || "";
  const validadeProduto = s?.validade_produto?.trim() || "";

  const fallbackNotAudited = "Audite o PDF para extrair do edital";
  const fallbackNotFound = "Não localizado automaticamente";

  const cards: GeneralConditionCard[] = [
    {
      key: "entrega",
      title: "Entrega",
      summary:
        entregaText ||
        fEntrega?.highlight?.trim() ||
        (audit ? fallbackNotFound : fallbackNotAudited),
      detail:
        entregaText && fEntrega?.highlight?.trim() && fEntrega.highlight.trim() !== entregaText
          ? fEntrega.highlight.trim()
          : undefined,
      status: fEntrega?.risk_level ?? (entregaText ? "ok" : "unknown"),
      page: fEntrega?.page,
      clause: fEntrega?.clause,
      snippet: fEntrega?.snippet,
    },
    {
      key: "local_frete",
      title: "Local e frete",
      summary:
        freteText ||
        localEndereco ||
        fLocal?.highlight?.trim() ||
        (audit ? fallbackNotFound : fallbackNotAudited),
      detail:
        freteText && localEndereco
          ? localEndereco
          : localEndereco && fLocal?.highlight?.trim() && fLocal.highlight.trim() !== localEndereco
            ? fLocal.highlight.trim()
            : undefined,
      status: fLocal?.risk_level ?? (freteText || localEndereco ? "ok" : "unknown"),
      page: fLocal?.page,
      clause: fLocal?.clause,
      snippet: fLocal?.snippet,
    },
    {
      key: "pagamento",
      title: "Pagamento",
      summary:
        s?.prazo_pagamento_dias !== undefined && s?.prazo_pagamento_dias !== null
          ? `${s.prazo_pagamento_dias} dias`
          : fPagamento?.highlight?.trim() ||
            (audit ? fallbackNotFound : fallbackNotAudited),
      detail: pagamentoCondicao || (s?.prazo_pagamento_dias != null ? fPagamento?.highlight?.trim() : undefined),
      status: fPagamento?.risk_level ?? (s?.prazo_pagamento_dias != null ? "ok" : "unknown"),
      page: fPagamento?.page,
      clause: fPagamento?.clause,
      snippet: fPagamento?.snippet,
    },
    {
      key: "garantia",
      title: "Garantia",
      summary:
        s?.garantia_meses !== undefined && s?.garantia_meses !== null
          ? `${s.garantia_meses} ${s.garantia_meses === 1 ? "mês" : "meses"}`
          : validadeProduto ||
            fGarantia?.highlight?.trim() ||
            (audit ? fallbackNotFound : fallbackNotAudited),
      detail:
        s?.garantia_meses != null && validadeProduto
          ? `Validade do produto: ${validadeProduto}`
          : s?.garantia_meses != null && fGarantia?.highlight?.trim()
            ? fGarantia.highlight.trim()
            : undefined,
      status:
        fGarantia?.risk_level ??
        (s?.garantia_meses != null || validadeProduto ? "ok" : "unknown"),
      page: fGarantia?.page,
      clause: fGarantia?.clause,
      snippet: fGarantia?.snippet,
    },
    {
      key: "amostra",
      title: "Amostra",
      summary:
        s?.amostra_exigida === true
          ? "Exige amostra"
          : s?.amostra_exigida === false
            ? "Não exige amostra"
            : fAmostra?.highlight?.trim() ||
              (audit ? fallbackNotFound : fallbackNotAudited),
      detail:
        s?.amostra_exigida != null ? fAmostra?.highlight?.trim() : undefined,
      status:
        fAmostra?.risk_level ??
        (s?.amostra_exigida === true
          ? "attention"
          : s?.amostra_exigida === false
            ? "ok"
            : "unknown"),
      page: fAmostra?.page,
      clause: fAmostra?.clause,
      snippet: fAmostra?.snippet,
    },
    {
      key: "atestado_tecnico",
      title: "Atestado técnico",
      summary:
        s?.atestado_tecnico_exigido === true
          ? "Exige atestado técnico"
          : s?.atestado_tecnico_exigido === false
            ? "Não exige atestado"
            : fAtestado?.highlight?.trim() ||
              (audit ? fallbackNotFound : fallbackNotAudited),
      detail:
        s?.atestado_tecnico_exigido != null
          ? fAtestado?.highlight?.trim()
          : undefined,
      status:
        fAtestado?.risk_level ??
        (s?.atestado_tecnico_exigido === true
          ? "attention"
          : s?.atestado_tecnico_exigido === false
            ? "ok"
            : "unknown"),
      page: fAtestado?.page,
      clause: fAtestado?.clause,
      snippet: fAtestado?.snippet,
    },
  ];

  return cards;
}

function signalStatusColor(status: CategorySignal["status"]): string {
  switch (status) {
    case "blocker":
      return "text-[#9E1C28]";
    case "attention":
      return "text-[#625100]";
    case "ok":
      return "text-[#005A30]";
    default:
      return "text-[#0B0C0C]";
  }
}

function formatCitationLabel(clause?: string, page?: number): string | null {
  const c = clause?.trim() || "";
  if (c && page) return `Anexo / Item ${c} · p. ${page}`;
  if (c) return `Anexo / Item ${c}`;
  if (page) return `Trecho do edital · p. ${page}`;
  return null;
}

function verdictEditorialMeta(verdict: "GO" | "AVALIAR" | "NO-GO"): {
  label: string;
  colorClass: string;
} {
  switch (verdict) {
    case "GO":
      return { label: "recomendação favorável", colorClass: "text-[#005A30]" };
    case "AVALIAR":
      return { label: "avaliar com cuidado", colorClass: "text-[#625100]" };
    case "NO-GO":
      return { label: "alto risco", colorClass: "text-[#9E1C28]" };
  }
}

export function StepReview({
  dossier,
  audit,
  auditLoading,
  auditError,
  onRunAudit,
  onGoStep,
}: StepReviewProps) {
  const [expandedCards, setExpandedCards] = useState<Record<string, boolean>>({});

  const { tender, decision, fiscal_score: fiscal, enriched_winners } = dossier;
  const nicheLabel = (
    audit?.structured?.category_label ||
    tender.nicho_label ||
    "GERAL"
  ).toUpperCase();

  const categorySignals = audit?.structured?.category_signals ?? [];
  const conditionCards = buildConditionCards(audit);

  const safeSourceUrl =
    audit?.source_url && /^https?:\/\//i.test(audit.source_url.trim())
      ? audit.source_url.trim()
      : null;

  const preSimulateNotes: string[] = [];
  for (const item of audit?.structured?.alertas_criticos ?? []) {
    const clean = item.trim();
    if (clean && !preSimulateNotes.includes(clean)) preSimulateNotes.push(clean);
  }
  for (const risk of decision.riscos ?? []) {
    const clean = risk.trim();
    if (clean && !preSimulateNotes.includes(clean)) preSimulateNotes.push(clean);
  }
  if (preSimulateNotes.length === 0) {
    preSimulateNotes.push(
      "Confirme o prazo de entrega e se o frete é CIF antes de fechar o custo unitário.",
      "Considere o prazo de pagamento após o atesto da nota fiscal no capital de giro.",
    );
  }

  const verdictMeta = verdictEditorialMeta(decision.verdict);
  const hasMeEpp =
    Boolean(tender.has_me_epp_benefit) ||
    (tender.me_epp_exclusivo_itens ?? 0) > 0 ||
    (tender.cota_reservada_itens ?? 0) > 0 ||
    (tender.valor_total_estimado > 0 && tender.valor_total_estimado <= 80_000);

  const hasSanctionedWinner = Boolean(
    enriched_winners?.some((w) => w.is_sanctioned_ceis === true),
  );

  const fiscalBadgeText = fiscal
    ? `FISCAL ${fiscal.capag_nota?.trim() || Math.round(fiscal.score)}`
    : !hasSanctionedWinner
      ? "CEIS LIMPO"
      : null;

  function toggleCardSnippet(key: string) {
    setExpandedCards((prev) => ({ ...prev, [key]: !prev[key] }));
  }

  return (
    <>
      <div className="space-y-6 pb-24">
        {/* Header Editorial */}
        <header className="space-y-2 border-b border-[#CECECE] pb-5">
          <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
            PNCP {tender.numero_controle_pncp} / {tender.municipio_nome || tender.uf} · {tender.uf}
          </div>
          <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Revisão do edital
          </h1>
          <p className="text-[15px] text-[#484949]">
            Confira as condições de execução e a fonte de cada informação antes de simular o lance.
          </p>
          <p className="pt-1 text-[14px] font-semibold text-[#0B0C0C]">
            {audit?.structured?.objeto_resumido?.trim() || tender.objeto_compra} ·{" "}
            {tender.orgao_razao_social}
          </p>
        </header>

        {/* Grid 2 colunas */}
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="lg:col-span-8">
            {/* Card azul: Campos do nicho */}
            <section className="border border-[#8EB8DC] bg-[#F4F8FB] p-5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-[18px] font-semibold text-[#0B0C0C]">
                  Campos do nicho
                </h2>
                <span className="border border-[#0B0C0C] bg-white px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                  NICHO IDENTIFICADO AUTOMATICAMENTE · {nicheLabel}
                </span>
              </div>

              {auditLoading ? (
                <div className="mt-4 space-y-3">
                  <div className="flex items-center gap-2 text-[13px] font-medium text-[#1A65A6]">
                    <Loader2 size={15} strokeWidth={1.75} className="animate-spin" />
                    <span>Lendo o PDF do edital no PNCP e identificando campos do nicho...</span>
                  </div>
                  <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                    {Array.from({ length: 3 }).map((_, idx) => (
                      <div key={idx} className="h-20 animate-pulse border border-[#8EB8DC]/60 bg-white/70" />
                    ))}
                  </div>
                </div>
              ) : !audit ? (
                <div className="mt-4 space-y-3">
                  <p className="text-[14px] leading-relaxed text-[#484949]">
                    A leitura automática do PDF ainda não foi executada para este edital.
                    Execute a auditoria para extrair travas técnicas do nicho, prazos e citações de página.
                  </p>
                  {auditError ? (
                    <p className="border-l-4 border-[#9E1C28] bg-[#FADBD8]/60 px-3 py-2 text-[13px] text-[#9E1C28]">
                      {auditError}
                    </p>
                  ) : null}
                  <button
                    type="button"
                    onClick={() => onRunAudit(false)}
                    className="inline-flex items-center gap-2 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] transition-colors hover:bg-[#F3F3F3] cursor-pointer"
                  >
                    <FileSearch size={14} strokeWidth={1.75} className="text-[#1A65A6]" />
                    <span>Auditar PDF do edital</span>
                  </button>
                </div>
              ) : (
                <div className="mt-4">
                  {categorySignals.length > 0 ? (
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                      {categorySignals.map((sig, idx) => {
                        const citation = [
                          sig.clause?.trim(),
                          sig.page ? `p. ${sig.page}` : "",
                        ]
                          .filter(Boolean)
                          .join(" · ");

                        return (
                          <div
                            key={`${sig.key}-${idx}`}
                            className="border border-[#8EB8DC]/80 bg-white p-3.5"
                          >
                            <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                              {sig.label}
                            </div>
                            <div
                              className={cn(
                                "mt-1.5 text-[14px] font-semibold leading-snug",
                                signalStatusColor(sig.status),
                              )}
                            >
                              {sig.value?.trim() || "Não informado"}
                            </div>
                            {citation ? (
                              <div className="mt-1.5 font-mono-num text-[11px] text-[#505A5F]">
                                {citation}
                              </div>
                            ) : null}
                          </div>
                        );
                      })}
                    </div>
                  ) : (
                    <p className="border border-[#8EB8DC]/70 bg-white px-4 py-3 text-[13px] text-[#484949]">
                      PDF auditado ({audit.total_pages}{" "}
                      {audit.total_pages === 1 ? "página" : "páginas"}). Nenhuma trava
                      adicional específica de nicho foi sinalizada além das condições gerais abaixo.
                    </p>
                  )}

                  <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-3 text-[12px] text-[#505A5F]">
                      <span>
                        {audit.found_count}/6 cláusulas localizadas · {audit.total_pages}{" "}
                        {audit.total_pages === 1 ? "página" : "páginas"}
                      </span>
                      {safeSourceUrl ? (
                        <a
                          href={safeSourceUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 font-medium text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C]"
                        >
                          <span>Abrir documento original</span>
                          <ExternalLink size={12} strokeWidth={1.75} />
                        </a>
                      ) : null}
                    </div>

                    <button
                      type="button"
                      onClick={() => onRunAudit(true)}
                      className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C] cursor-pointer"
                    >
                      <RefreshCw size={12} strokeWidth={1.75} />
                      <span>Reprocessar PDF</span>
                    </button>
                  </div>
                </div>
              )}

              <p className="mt-4 text-[13px] text-[#484949]">
                Fonte: objeto do edital. Os campos técnicos mudam conforme o nicho identificado.
              </p>
            </section>

            {/* Seção Condições gerais do edital */}
            <section className="mt-6">
              <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                Condições gerais do edital
              </h2>
              <p className="mt-1 text-[14px] text-[#484949]">
                As referências indicam a página ou o item a conferir no documento original.
              </p>

              <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
                {conditionCards.map((card) => {
                  const hasSnippet = Boolean(card.snippet && card.snippet.trim());
                  const citationLabel =
                    formatCitationLabel(card.clause, card.page) ||
                    (hasSnippet ? "Ver trecho no edital" : null);
                  const isExpanded = Boolean(expandedCards[card.key]);

                  return (
                    <article
                      key={card.key}
                      className="flex flex-col justify-between border border-[#CECECE] bg-white p-5"
                    >
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <h3 className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]">
                            {card.title}
                          </h3>
                          {card.status === "attention" ? (
                            <span className="bg-[#FFF7BF] px-2 py-0.5 text-[11px] font-semibold text-[#625100]">
                              Atenção
                            </span>
                          ) : card.status === "ok" ? (
                            <span className="bg-[#CCE2D8] px-2 py-0.5 text-[11px] font-semibold text-[#005A30]">
                              Conferido
                            </span>
                          ) : null}
                        </div>

                        <p className="mt-2 text-[15px] font-semibold leading-snug text-[#0B0C0C]">
                          {card.summary}
                        </p>

                        {card.detail ? (
                          <p className="mt-1.5 text-[13px] leading-relaxed text-[#484949]">
                            {card.detail}
                          </p>
                        ) : null}
                      </div>

                      {citationLabel ? (
                        <div className="mt-3 pt-2 border-t border-[#CECECE]/60">
                          {hasSnippet ? (
                            <>
                              <button
                                type="button"
                                onClick={() => toggleCardSnippet(card.key)}
                                aria-expanded={isExpanded}
                                className="text-left text-[13px] font-medium text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C] cursor-pointer"
                              >
                                {citationLabel}
                              </button>
                              {isExpanded ? (
                                <blockquote className="mt-3 max-h-48 overflow-auto border-l-4 border-[#1D70B8] bg-[#F3F3F3] p-3 font-mono text-[12px] leading-relaxed text-[#0B0C0C] whitespace-pre-wrap break-words">
                                  {card.snippet}
                                </blockquote>
                              ) : null}
                            </>
                          ) : (
                            <span className="text-[12px] font-mono-num text-[#505A5F]">
                              {citationLabel}
                            </span>
                          )}
                        </div>
                      ) : null}
                    </article>
                  );
                })}
              </div>
            </section>
          </div>

          {/* Coluna Direita (sticky top-6) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            {/* Card creme: ANTES DE SIMULAR */}
            <section className="border border-[#CECECE] bg-[#FFFDF2] p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#625100]">
                ANTES DE SIMULAR
              </div>
              <ul className="mt-3 space-y-2.5 text-[13px] leading-relaxed text-[#0B0C0C]">
                {preSimulateNotes.slice(0, 3).map((note, idx) => (
                  <li key={idx} className="flex items-start gap-2">
                    <span className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-[#625100]" />
                    <span>{note}</span>
                  </li>
                ))}
              </ul>
            </section>

            {/* Card branco: CONTEXTO DA TRIAGEM */}
            <section className="mt-4 border border-[#CECECE] bg-white p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#484949]">
                CONTEXTO DA TRIAGEM
              </div>

              <div
                className={cn(
                  "mt-2 font-mono-num text-[17px] font-bold",
                  verdictMeta.colorClass,
                )}
              >
                {decision.score_total}/100 · {verdictMeta.label}
              </div>

              <p className="mt-1.5 text-[13px] text-[#484949]">
                {tender.orgao_razao_social} · {tender.uf}
              </p>

              <div className="mt-3 flex flex-wrap items-center gap-2">
                {hasMeEpp ? (
                  <span className="inline-flex items-center bg-[#BBD4EA] px-2.5 py-1 text-[11px] font-semibold text-[#0B0C0C]">
                    {tender.me_epp_benefit_label || "ME/EPP ≤ R$ 80k"}
                  </span>
                ) : null}
                {fiscalBadgeText ? (
                  <span className="inline-flex items-center bg-[#CCE2D8] px-2.5 py-1 font-mono-num text-[11px] font-semibold text-[#005A30]">
                    {fiscalBadgeText}
                  </span>
                ) : null}
              </div>

              <div className="my-4 border-t border-[#CECECE]" />

              <p className="text-[13px] leading-relaxed text-[#484949]">
                Use os dados da triagem como apoio. A decisão final é registrada na última etapa.
              </p>
            </section>
          </aside>
        </div>
      </div>

      {/* Action Footer Fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-7xl items-center justify-between gap-4 px-6">
          <div className="min-w-0">
            <div className="text-[13px] font-bold text-[#0B0C0C]">
              Próximo passo
            </div>
            <div className="truncate text-[13px] text-[#484949]">
              Compare custos e referência histórica antes de decidir.
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline whitespace-nowrap"
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              <span>Voltar à triagem</span>
            </Link>

            <button
              type="button"
              onClick={() => onGoStep("simulate")}
              className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] cursor-pointer"
            >
              <span>Simular preço</span>
              <ArrowRight size={15} strokeWidth={2} />
            </button>
          </div>
        </div>
      </footer>
    </>
  );
}
