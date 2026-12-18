"use client";

import Link from "next/link";
import { ArrowLeft, Check, Clock, Lock } from "lucide-react";
import {
  AnalyzeEditorialHeader,
  SummaryMetricRow,
  formatPctBR,
} from "@/components/analyze/decision-shared";
import {
  type DecisionChecklistItem,
  type EditalAuditResult,
  type TenderDecisionRecord,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL, formatDateBR } from "@/lib/format";
import { cn } from "@/lib/utils";

interface StepPrepareProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  decisionRecord?: TenderDecisionRecord;
  checklist: DecisionChecklistItem[];
  totalEstimated: number;
  totalCost: number;
  totalBid: number;
  marginPct: number;
  canEdit: boolean;
  isUpdatingChecklist: boolean;
  checklistError: string;
  onToggleChecklistItem: (itemId: string) => void;
}

function resolvePreparationConditions(audit: EditalAuditResult | null) {
  const s = audit?.structured;
  const findings = audit?.findings ?? [];
  const findByKey = (key: string) => findings.find((f) => f.key === key);

  const fAmostra = findByKey("amostra");
  const fAtestado = findByKey("atestado_tecnico");
  const fPagamento = findByKey("prazo_pagamento");

  const fallback = audit
    ? "Não informado no edital"
    : "Audite o PDF na etapa 02";

  const amostraValue =
    s?.amostra_exigida === true
      ? "Exige amostra"
      : s?.amostra_exigida === false
        ? "Não exige amostra"
        : fAmostra?.highlight?.trim() || fallback;

  const amostraDetail =
    s?.amostra_exigida != null ? fAmostra?.highlight?.trim() : undefined;

  const atestadoValue =
    s?.atestado_tecnico_exigido === true
      ? "Exige atestado técnico"
      : s?.atestado_tecnico_exigido === false
        ? "Não exige atestado"
        : fAtestado?.highlight?.trim() || fallback;

  const atestadoDetail =
    s?.atestado_tecnico_exigido != null
      ? fAtestado?.highlight?.trim()
      : undefined;

  const pagamentoValue =
    s?.prazo_pagamento_dias !== undefined && s?.prazo_pagamento_dias !== null
      ? `${s.prazo_pagamento_dias} dias`
      : s?.pagamento_condicao?.trim() ||
        fPagamento?.highlight?.trim() ||
        fallback;

  const pagamentoDetail =
    s?.prazo_pagamento_dias != null
      ? s.pagamento_condicao?.trim() || fPagamento?.highlight?.trim()
      : undefined;

  return [
    {
      key: "amostra",
      label: "AMOSTRA",
      value: amostraValue,
      detail: amostraDetail,
      attention: s?.amostra_exigida === true,
    },
    {
      key: "atestado",
      label: "ATESTADO TÉCNICO",
      value: atestadoValue,
      detail: atestadoDetail,
      attention: s?.atestado_tecnico_exigido === true,
    },
    {
      key: "pagamento",
      label: "PAGAMENTO",
      value: pagamentoValue,
      detail: pagamentoDetail,
      attention: false,
    },
  ];
}

export function StepPrepare({
  dossier,
  audit,
  decisionRecord,
  checklist,
  totalEstimated,
  totalCost,
  totalBid,
  marginPct,
  canEdit,
  isUpdatingChecklist,
  checklistError,
  onToggleChecklistItem,
}: StepPrepareProps) {
  const { tender } = dossier;

  const effectiveEst =
    decisionRecord?.simulation?.estimated_total ?? totalEstimated;
  const effectiveCost = decisionRecord?.simulation?.cost_total ?? totalCost;
  const effectiveBid =
    decisionRecord?.simulation?.bid_total ??
    (decisionRecord?.target_bid_value && decisionRecord.target_bid_value > 0
      ? decisionRecord.target_bid_value
      : totalBid);
  const effectiveMargin = decisionRecord?.simulation?.margin_pct ?? marginPct;

  const validatedCount = checklist.filter(
    (item) => item.status === "validated",
  ).length;
  const conditions = resolvePreparationConditions(audit);
  const isDiscarded = decisionRecord?.status === "discarded";
  const savedNotes = decisionRecord?.notes?.trim() ?? "";

  return (
    <>
      <div className="space-y-6 pb-24">
        <AnalyzeEditorialHeader
          dossier={dossier}
          audit={audit}
          title="Preparação da proposta"
          subtitle="Organize as pendências e reúna os dados antes de preparar a proposta."
        />

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="space-y-5 lg:col-span-8">
            {/* Card Status no Funil */}
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#1A65A6]">
                    FUNIL DE PROPOSTAS / EM PREPARAÇÃO
                  </div>
                  <h2 className="mt-1.5 text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                    Decisão de participar registrada
                  </h2>
                </div>
                <span className="inline-flex items-center bg-[#FFF7BF] px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-[#625100]">
                  PROPOSTA NÃO ENVIADA
                </span>
              </div>
              <p className="mt-2 text-[13px] text-[#484949]">
                Valide cada pendência operacional abaixo conforme a equipe concluir a conferência documental e logística.
              </p>
            </section>

            {/* Card Interativo: Pendências antes da proposta */}
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-3">
                  <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                    Pendências antes da proposta
                  </h2>
                  {!canEdit ? (
                    <span className="inline-flex items-center gap-1 bg-[#F3F3F3] px-2 py-0.5 text-[11px] font-semibold uppercase text-[#505A5F]">
                      <Lock size={11} strokeWidth={1.75} />
                      Somente leitura
                    </span>
                  ) : null}
                </div>
                <span className="font-mono-num text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                  {validatedCount}/{checklist.length} · {checklist.length}{" "}
                  {checklist.length === 1 ? "VERIFICAÇÃO" : "VERIFICAÇÕES"}
                </span>
              </div>

              {checklistError ? (
                <div
                  role="alert"
                  className="mt-4 border-l-4 border-[#9E1C28] bg-[#FADBD8] px-4 py-3 text-[13px] font-semibold text-[#9E1C28]"
                >
                  {checklistError}
                </div>
              ) : null}

              <ol className="mt-4 divide-y divide-[#CECECE] border-t border-[#CECECE]">
                {checklist.map((item, idx) => {
                  const num = String(idx + 1).padStart(2, "0");
                  const isValidated = item.status === "validated";
                  return (
                    <li
                      key={item.id}
                      className="flex flex-col justify-between gap-3 py-4 sm:flex-row sm:items-start"
                    >
                      <div className="min-w-0 space-y-1">
                        <div className="flex items-baseline gap-2">
                          <span className="font-mono-num text-[12px] font-bold text-[#1A65A6]">
                            {num}
                          </span>
                          <span
                            className={cn(
                              "text-[15px] font-bold",
                              isValidated
                                ? "text-[#005A30]"
                                : "text-[#0B0C0C]",
                            )}
                          >
                            {item.title}
                          </span>
                        </div>
                        <p className="text-[13px] leading-snug text-[#484949]">
                          {item.detail}
                        </p>
                        <div className="text-[11px] font-medium uppercase tracking-wide text-[#505A5F]">
                          {item.source}
                        </div>
                      </div>

                      <button
                        type="button"
                        disabled={!canEdit || isUpdatingChecklist}
                        aria-pressed={isValidated}
                        onClick={() => onToggleChecklistItem(item.id)}
                        title={
                          canEdit
                            ? isValidated
                              ? "Clique para marcar como A VALIDAR"
                              : "Clique para marcar como VALIDADO"
                            : "Permissão somente leitura"
                        }
                        className={cn(
                          "inline-flex shrink-0 items-center gap-1.5 px-3 py-1.5 text-[11px] font-bold uppercase tracking-wide transition-colors",
                          canEdit
                            ? "cursor-pointer"
                            : "cursor-not-allowed opacity-75",
                          isValidated
                            ? "bg-[#CCE2D8] text-[#005A30] hover:bg-[#b5d6c6]"
                            : "bg-[#FFF7BF] text-[#625100] hover:bg-[#f5e898]",
                        )}
                      >
                        {isValidated ? (
                          <Check size={13} strokeWidth={2.25} />
                        ) : (
                          <Clock size={12} strokeWidth={2} />
                        )}
                        <span>{isValidated ? "VALIDADO" : "A VALIDAR"}</span>
                      </button>
                    </li>
                  );
                })}
              </ol>
            </section>

            {/* Card Condições para preparar a proposta */}
            <section className="border border-[#CECECE] bg-white p-6">
              <h2 className="text-[18px] font-bold tracking-tight text-[#0B0C0C]">
                Condições para preparar a proposta
              </h2>
              <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-3">
                {conditions.map((cond) => (
                  <div
                    key={cond.key}
                    className="border border-[#CECECE] bg-[#F3F3F3]/40 p-4"
                  >
                    <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                      {cond.label}
                    </div>
                    <div
                      className={cn(
                        "mt-1.5 text-[14px] font-bold",
                        cond.attention ? "text-[#625100]" : "text-[#0B0C0C]",
                      )}
                    >
                      {cond.value}
                    </div>
                    {cond.detail ? (
                      <p className="mt-1 text-[12px] leading-snug text-[#484949]">
                        {cond.detail}
                      </p>
                    ) : null}
                  </div>
                ))}
              </div>
            </section>
          </div>

          {/* Coluna Direita (sticky) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            <section className="border border-[#CECECE] bg-white p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                DADOS DA OPORTUNIDADE
              </div>
              <dl className="mt-3 divide-y divide-[#CECECE]/70 border-t border-[#CECECE]">
                <SummaryMetricRow
                  label="Publicação"
                  value={formatDateBR(tender.data_publicacao)}
                />
                <SummaryMetricRow
                  label="Teto do edital"
                  value={effectiveEst > 0 ? formatBRL(effectiveEst) : "—"}
                />
                <SummaryMetricRow
                  label="Lance simulado"
                  value={formatBRL(effectiveBid)}
                  valueClassName="font-bold text-[#1A65A6]"
                />
                <SummaryMetricRow
                  label="Custo total"
                  value={formatBRL(effectiveCost)}
                />
                <SummaryMetricRow
                  label="Margem estimada"
                  value={formatPctBR(effectiveMargin)}
                  valueClassName={cn(
                    "font-bold",
                    effectiveMargin > 0 ? "text-[#005A30]" : "text-[#9E1C28]",
                  )}
                />
              </dl>
            </section>

            <section className="mt-4 border border-[#CECECE] bg-white p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                DECISÃO REGISTRADA
              </div>
              <div className="mt-2.5">
                <span
                  className={cn(
                    "inline-flex items-center px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide",
                    isDiscarded
                      ? "bg-[#FADBD8] text-[#9E1C28]"
                      : "bg-[#CCE2D8] text-[#005A30]",
                  )}
                >
                  {isDiscarded ? "Não participar" : "Participar"}
                </span>
              </div>
              <p className="mt-3 whitespace-pre-line text-[13px] leading-relaxed text-[#484949]">
                {savedNotes || "Nenhuma justificativa adicional registrada."}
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
              Preparação em andamento
            </div>
            <div className="truncate text-[13px] text-[#484949]">
              Registrar a decisão não enviou uma proposta.
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2.5 text-[14px] font-semibold text-[#0B0C0C] transition-colors hover:bg-[#F3F3F3] whitespace-nowrap"
            >
              <ArrowLeft size={15} strokeWidth={1.75} />
              <span>Voltar à triagem</span>
            </Link>
          </div>
        </div>
      </footer>
    </>
  );
}
