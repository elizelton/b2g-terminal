"use client";

import Link from "next/link";
import { ArrowLeft, ArrowRight, Check } from "lucide-react";
import {
  AnalyzeEditorialHeader,
  SummaryMetricRow,
  formatPctBR,
  resolveObjetoTitle,
} from "@/components/analyze/decision-shared";
import { type AnalyzeStepKey } from "@/components/analyze/step-review";
import {
  type DecisionChecklistItem,
  type EditalAuditResult,
  type TenderDecisionRecord,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL, formatDateBR } from "@/lib/format";
import { cn } from "@/lib/utils";

interface StepConfirmedProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  decisionRecord?: TenderDecisionRecord;
  checklist: DecisionChecklistItem[];
  totalEstimated: number;
  totalBid: number;
  marginPct: number;
  onGoStep: (step: AnalyzeStepKey) => void;
}

export function StepConfirmed({
  dossier,
  audit,
  decisionRecord,
  checklist,
  totalEstimated,
  totalBid,
  marginPct,
  onGoStep,
}: StepConfirmedProps) {
  const { tender } = dossier;
  const isDiscarded = decisionRecord?.status === "discarded";
  const objetoTitle = resolveObjetoTitle(dossier, audit);

  const effectiveBid =
    decisionRecord?.simulation?.bid_total ??
    (decisionRecord?.target_bid_value && decisionRecord.target_bid_value > 0
      ? decisionRecord.target_bid_value
      : totalBid);
  const effectiveEst =
    decisionRecord?.simulation?.estimated_total ?? totalEstimated;
  const effectiveMargin = decisionRecord?.simulation?.margin_pct ?? marginPct;
  const savedNotes = decisionRecord?.notes?.trim() ?? "";

  return (
    <>
      <div className="space-y-6 pb-24">
        <AnalyzeEditorialHeader
          dossier={dossier}
          audit={audit}
          title="Decisão registrada"
          subtitle={
            isDiscarded
              ? "A decisão de não participar foi registrada e a análise deste edital foi encerrada."
              : "A decisão de participar foi registrada e o edital entrou no funil de propostas."
          }
        />

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="space-y-5 lg:col-span-8">
            {/* Banner de destaque */}
            <section
              className={cn(
                "border-2 bg-white",
                isDiscarded ? "border-[#505A5F]" : "border-[#00703C]",
              )}
            >
              <div
                className={cn(
                  "flex items-center gap-2 px-5 py-2.5 text-[12px] font-bold uppercase tracking-[0.06em] text-white",
                  isDiscarded ? "bg-[#505A5F]" : "bg-[#00703C]",
                )}
              >
                {!isDiscarded ? <Check size={15} strokeWidth={2.5} /> : null}
                <span>
                  {isDiscarded ? "DECISÃO REGISTRADA" : "✓ DECISÃO REGISTRADA".replace("✓ ", "")}
                </span>
              </div>
              <div className="p-6">
                <h2 className="text-[22px] font-bold tracking-tight text-[#0B0C0C]">
                  {isDiscarded
                    ? "O edital foi marcado como descartado"
                    : "O edital está no funil de propostas"}
                </h2>
                <p className="mt-1.5 text-[14px] text-[#484949]">
                  {isDiscarded
                    ? "A decisão de não participar e a justificativa ficaram vinculadas a esta oportunidade para consulta futura da equipe."
                    : "A decisão de participar ficou vinculada a esta oportunidade. A proposta ainda não foi enviada."}
                </p>

                <div className="mt-4 flex flex-wrap items-center gap-2">
                  {isDiscarded ? (
                    <>
                      <span className="inline-flex items-center bg-[#FADBD8] px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-[#9E1C28]">
                        NÃO PARTICIPAR
                      </span>
                      <span className="inline-flex items-center bg-[#F3F3F3] px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-[#505A5F]">
                        ANÁLISE ENCERRADA
                      </span>
                    </>
                  ) : (
                    <>
                      <span className="inline-flex items-center bg-[#CCE2D8] px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-[#005A30]">
                        PARTICIPAR
                      </span>
                      <span className="inline-flex items-center bg-[#FFF7BF] px-2.5 py-1 text-[11px] font-bold uppercase tracking-wide text-[#625100]">
                        PREPARAÇÃO PENDENTE
                      </span>
                    </>
                  )}
                </div>
              </div>
            </section>

            {/* Card JUSTIFICATIVA */}
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                JUSTIFICATIVA
              </div>
              <p className="mt-2 whitespace-pre-line text-[14px] leading-relaxed text-[#0B0C0C]">
                {savedNotes || "Nenhuma justificativa adicional registrada."}
              </p>
            </section>

            {/* Card Antes de preparar a proposta */}
            {!isDiscarded ? (
              <section className="border border-[#CECECE] bg-white p-6">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h2 className="text-[18px] font-bold tracking-tight text-[#0B0C0C]">
                    Antes de preparar a proposta
                  </h2>
                  <span className="font-mono-num text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                    {checklist.length}{" "}
                    {checklist.length === 1 ? "ITEM" : "ITENS"}
                  </span>
                </div>

                <ol className="mt-4 divide-y divide-[#CECECE]/70 border-t border-[#CECECE]">
                  {checklist.map((item, idx) => {
                    const num = String(idx + 1).padStart(2, "0");
                    return (
                      <li key={item.id} className="py-3.5">
                        <div className="text-[14px] font-bold text-[#0B0C0C]">
                          <span className="font-mono-num text-[#1A65A6]">
                            {num}
                          </span>{" "}
                          · {item.title}
                        </div>
                        <p className="mt-1 text-[13px] text-[#484949]">
                          {item.detail}
                        </p>
                      </li>
                    );
                  })}
                </ol>
              </section>
            ) : null}
          </div>

          {/* Coluna Direita (sticky) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            <section className="border border-[#CECECE] bg-white p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                RESUMO DO EDITAL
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
                  value={effectiveEst > 0 ? formatBRL(effectiveEst) : "—"}
                />
                <SummaryMetricRow
                  label="Lance simulado"
                  value={formatBRL(effectiveBid)}
                  valueClassName="font-bold text-[#1A65A6]"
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

            <section className="mt-4 border border-[#CECECE] bg-[#FFFDF2] p-5">
              <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-[#625100]">
                IMPORTANTE
              </div>
              <p className="mt-2 text-[13px] leading-relaxed text-[#484949]">
                {isDiscarded
                  ? "Se o cenário comercial mudar, você pode revisar a decisão a qualquer momento pelo funil ou retornando à etapa de decisão."
                  : "Registrar a decisão apenas encaminha o edital para preparação. O envio ocorrerá em uma etapa posterior."}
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
              {isDiscarded ? "Análise encerrada" : "Próximo passo"}
            </div>
            <div className="truncate text-[13px] text-[#484949]">
              {isDiscarded
                ? "O edital foi arquivado como descartado."
                : "Confira as pendências e prepare a documentação."}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            {isDiscarded ? (
              <Link
                href="/"
                className="inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2.5 text-[14px] font-semibold text-[#0B0C0C] transition-colors hover:bg-[#F3F3F3] whitespace-nowrap"
              >
                <ArrowLeft size={15} strokeWidth={1.75} />
                <span>Voltar à triagem</span>
              </Link>
            ) : (
              <button
                type="button"
                onClick={() => onGoStep("prepare")}
                className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] cursor-pointer whitespace-nowrap"
              >
                <span>Abrir preparação da proposta</span>
                <ArrowRight size={15} strokeWidth={2} />
              </button>
            )}
          </div>
        </div>
      </footer>
    </>
  );
}
