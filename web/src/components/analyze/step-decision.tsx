"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowLeft, ArrowRight, Lock } from "lucide-react";
import {
  AnalyzeEditorialHeader,
  SummaryMetricRow,
  formatPctBR,
  resolveObjetoTitle,
} from "@/components/analyze/decision-shared";
import { type AnalyzeStepKey } from "@/components/analyze/step-review";
import {
  type DecisionChecklistItem,
  type DecisionStatus,
  type EditalAuditResult,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL, formatDateBR } from "@/lib/format";
import { cn } from "@/lib/utils";

interface StepDecisionProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  checklistPreview: DecisionChecklistItem[];
  totalEstimated: number;
  totalBid: number;
  marginPct: number;
  canEdit: boolean;
  statusDraft: DecisionStatus;
  notesDraft: string;
  errorNotice: string;
  isSaving: boolean;
  onChangeStatus: (next: DecisionStatus) => void;
  onChangeNotes: (next: string) => void;
  onSave: () => void;
  onGoStep: (step: AnalyzeStepKey) => void;
}

const DECISION_CHOICES: {
  status: "bidding" | "discarded";
  title: string;
  description: string;
}[] = [
  {
    status: "bidding",
    title: "Participar",
    description: "Encaminha o edital para o funil de propostas.",
  },
  {
    status: "discarded",
    title: "Não participar",
    description: "Registra o motivo e encerra a análise deste edital.",
  },
];

export function StepDecision({
  dossier,
  audit,
  checklistPreview,
  totalEstimated,
  totalBid,
  marginPct,
  canEdit,
  statusDraft,
  notesDraft,
  errorNotice,
  isSaving,
  onChangeStatus,
  onChangeNotes,
  onSave,
  onGoStep,
}: StepDecisionProps) {
  const { tender } = dossier;
  const [validationError, setValidationError] = useState<string>("");

  const isDiscard = statusDraft === "discarded";
  const isParticipate = statusDraft === "bidding" || statusDraft === "won";
  const objetoTitle = resolveObjetoTitle(dossier, audit);
  const displayedError = validationError || errorNotice;

  const handleSubmit = () => {
    if (!canEdit || isSaving) return;

    if (!isParticipate && !isDiscard) {
      setValidationError(
        'Selecione "Participar" ou "Não participar" antes de registrar a decisão.',
      );
      return;
    }

    if (isDiscard && !notesDraft.trim()) {
      setValidationError(
        'Informe a justificativa antes de registrar "Não participar".',
      );
      return;
    }

    setValidationError("");
    onSave();
  };

  return (
    <>
      <div className="space-y-6 pb-24">
        <AnalyzeEditorialHeader
          dossier={dossier}
          audit={audit}
          title="Registro da decisão"
          subtitle="Registre se a empresa vai avançar com a oportunidade. A recomendação da triagem não substitui sua decisão."
        />

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="space-y-5 lg:col-span-8">
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                  Qual é a decisão da empresa?
                </h2>
                {!canEdit ? (
                  <span className="inline-flex items-center gap-1.5 bg-[#F3F3F3] px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                    <Lock size={12} strokeWidth={1.75} />
                    Somente leitura
                  </span>
                ) : null}
              </div>

              <div
                role="radiogroup"
                aria-label="Qual é a decisão da empresa?"
                className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2"
              >
                {DECISION_CHOICES.map((choice) => {
                  const selected =
                    choice.status === "bidding" ? isParticipate : isDiscard;
                  return (
                    <button
                      key={choice.status}
                      type="button"
                      role="radio"
                      aria-checked={selected}
                      disabled={!canEdit}
                      onClick={() => {
                        setValidationError("");
                        onChangeStatus(choice.status);
                      }}
                      className={cn(
                        "flex items-start gap-3.5 border p-4 text-left transition-colors",
                        canEdit
                          ? "cursor-pointer"
                          : "cursor-not-allowed opacity-70",
                        selected
                          ? "border-2 border-[#1D70B8] bg-[#F4F8FB]"
                          : "border-[#CECECE] bg-white hover:border-[#0B0C0C]",
                      )}
                    >
                      <span
                        aria-hidden="true"
                        className={cn(
                          "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border-2",
                          selected
                            ? "border-[#1D70B8] bg-white"
                            : "border-[#505A5F] bg-white",
                        )}
                      >
                        {selected ? (
                          <span className="h-2.5 w-2.5 rounded-full bg-[#1D70B8]" />
                        ) : null}
                      </span>
                      <span className="min-w-0">
                        <span className="block text-[15px] font-bold text-[#0B0C0C]">
                          {choice.title}
                        </span>
                        <span className="mt-1 block text-[13px] leading-snug text-[#484949]">
                          {choice.description}
                        </span>
                      </span>
                    </button>
                  );
                })}
              </div>

              <div className="mt-6">
                <label
                  htmlFor="decision-notes-input"
                  className="block text-[13px] font-bold text-[#0B0C0C]"
                >
                  Justificativa
                </label>
                <textarea
                  id="decision-notes-input"
                  rows={4}
                  value={notesDraft}
                  disabled={!canEdit}
                  aria-required={isDiscard}
                  aria-invalid={Boolean(
                    validationError && isDiscard && !notesDraft.trim(),
                  )}
                  onChange={(e) => {
                    if (validationError) setValidationError("");
                    onChangeNotes(e.target.value);
                  }}
                  placeholder={
                    isDiscard
                      ? "Descreva o motivo de não participar (ex.: prazo inviável, margem insuficiente ou exigência técnica)."
                      : "Ex.: Margem validada com frete incluso; seguir para separação de documentos."
                  }
                  className="mt-2 w-full border-2 border-[#0B0C0C] bg-white px-3 py-2.5 text-[14px] text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3] disabled:text-[#505A5F]"
                />
                <p className="mt-1.5 text-[12px] text-[#505A5F]">
                  Obrigatória ao escolher &ldquo;Não participar&rdquo;.
                </p>
              </div>

              {displayedError ? (
                <div
                  role="alert"
                  className="mt-4 border-l-4 border-[#9E1C28] bg-[#FADBD8] px-4 py-3 text-[13px] font-semibold text-[#9E1C28]"
                >
                  {displayedError}
                </div>
              ) : null}
            </section>

            {/* Card abaixo: O QUE ACONTECE DEPOIS */}
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#1A65A6]">
                O QUE ACONTECE DEPOIS
              </div>
              {isDiscard ? (
                <>
                  <h3 className="mt-2 text-[17px] font-bold text-[#0B0C0C]">
                    O edital será marcado como descartado
                  </h3>
                  <p className="mt-1 text-[14px] text-[#484949]">
                    A justificativa fica registrada para consulta futura da equipe.
                  </p>
                </>
              ) : (
                <>
                  <h3 className="mt-2 text-[17px] font-bold text-[#0B0C0C]">
                    O edital vai para o funil de propostas
                  </h3>
                  <p className="mt-1 text-[14px] text-[#484949]">
                    A equipe pode conferir as pendências e preparar a documentação. Registrar a decisão não envia o lance.
                  </p>
                </>
              )}
            </section>
          </div>

          {/* Coluna Direita (sticky) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            <section className="border border-[#CECECE] bg-white p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                RESUMO PARA DECIDIR
              </div>
              <h2 className="mt-2 text-[15px] font-bold leading-snug text-[#0B0C0C]">
                {objetoTitle}
              </h2>
              <p className="mt-1 text-[13px] text-[#484949]">
                {tender.orgao_razao_social} ·{" "}
                {tender.municipio_nome || tender.uf}/{tender.uf}
              </p>

              <dl className="mt-4 divide-y divide-[#CECECE]/70 border-t border-[#CECECE]">
                <SummaryMetricRow
                  label="Publicação"
                  value={formatDateBR(tender.data_publicacao)}
                />
                <SummaryMetricRow
                  label="Teto do edital"
                  value={totalEstimated > 0 ? formatBRL(totalEstimated) : "—"}
                />
                <SummaryMetricRow
                  label="Lance simulado"
                  value={formatBRL(totalBid)}
                  valueClassName="font-bold text-[#1A65A6]"
                />
                <SummaryMetricRow
                  label="Margem estimada"
                  value={formatPctBR(marginPct)}
                  valueClassName={cn(
                    "font-bold",
                    marginPct > 0 ? "text-[#005A30]" : "text-[#9E1C28]",
                  )}
                />
              </dl>
            </section>

            <section className="mt-4 border border-[#CECECE] bg-[#FFFDF2] p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#625100]">
                VALIDAR ANTES DO ENVIO
              </div>
              <ul className="mt-3 space-y-2.5">
                {checklistPreview.map((item) => (
                  <li key={item.id} className="text-[13px] leading-snug">
                    <div className="font-semibold text-[#0B0C0C]">
                      {item.title}
                    </div>
                    <div className="mt-0.5 text-[12px] text-[#484949]">
                      {item.detail}
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          </aside>
        </div>
      </div>

      {/* Action Footer Fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-7xl items-center justify-between gap-4 px-6">
          <div className="min-w-0">
            <div className="text-[13px] font-bold text-[#0B0C0C]">
              A decisão fica vinculada ao edital
            </div>
            <div className="truncate text-[13px] text-[#484949]">
              Nenhuma proposta é enviada nesta etapa.
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            <button
              type="button"
              onClick={() => onGoStep("simulate")}
              className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline whitespace-nowrap cursor-pointer"
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              <span>Voltar à simulação</span>
            </button>

            {canEdit ? (
              <button
                type="button"
                disabled={isSaving}
                onClick={handleSubmit}
                className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:opacity-55 cursor-pointer whitespace-nowrap"
              >
                <span>{isSaving ? "Registrando..." : "Registrar decisão"}</span>
                <ArrowRight size={15} strokeWidth={2} />
              </button>
            ) : (
              <Link
                href="/pipeline/"
                className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] whitespace-nowrap"
              >
                <span>Abrir funil</span>
                <ArrowRight size={15} strokeWidth={2} />
              </Link>
            )}
          </div>
        </div>
      </footer>
    </>
  );
}
