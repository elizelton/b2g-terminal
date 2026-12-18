"use client";

import Link from "next/link";
import {
  ArrowLeft,
  ArrowRight,
  Bookmark,
  CheckCircle2,
  Lock,
  Save,
  Scale,
  Trophy,
  XCircle,
} from "lucide-react";
import { type AnalyzeStepKey } from "@/components/analyze/step-review";
import {
  type DecisionStatus,
  type EditalAuditResult,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL } from "@/lib/format";
import { cn } from "@/lib/utils";

interface StepDecisionProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  totalEstimated: number;
  totalCost: number;
  totalBid: number;
  marginPct: number;
  canEdit: boolean;
  statusDraft: DecisionStatus;
  targetBidText: string;
  notesDraft: string;
  savedNotice: string;
  errorNotice: string;
  isSaving: boolean;
  onChangeStatus: (next: DecisionStatus) => void;
  onChangeTargetBid: (next: string) => void;
  onChangeNotes: (next: string) => void;
  onSave: () => void;
  onGoStep: (step: AnalyzeStepKey) => void;
}

const STATUS_OPTIONS: {
  id: DecisionStatus;
  label: string;
  hint: string;
  icon: typeof Bookmark;
}[] = [
  {
    id: "watching",
    label: "Acompanhar",
    hint: "Monitorar edital",
    icon: Bookmark,
  },
  {
    id: "bidding",
    label: "Montar proposta",
    hint: "Seguir para disputa",
    icon: Scale,
  },
  {
    id: "won",
    label: "Ganho",
    hint: "Vencemos a licitação",
    icon: Trophy,
  },
  {
    id: "discarded",
    label: "Descartar",
    hint: "Não participar",
    icon: XCircle,
  },
];

function formatPctBR(value: number): string {
  return `${value.toFixed(1).replace(".", ",")}%`;
}

export function StepDecision({
  dossier,
  audit,
  totalEstimated,
  totalCost,
  totalBid,
  marginPct,
  canEdit,
  statusDraft,
  targetBidText,
  notesDraft,
  savedNotice,
  errorNotice,
  isSaving,
  onChangeStatus,
  onChangeTargetBid,
  onChangeNotes,
  onSave,
  onGoStep,
}: StepDecisionProps) {
  const { tender, decision } = dossier;
  const marginPositive = marginPct > 0;
  const parsedBidInput = Number(targetBidText.replace(",", ".")) || 0;
  const bidDiffersFromSim =
    totalBid > 0 && Math.abs(parsedBidInput - totalBid) >= 0.01;

  return (
    <>
      <div className="space-y-6 pb-24">
        {/* Header Editorial */}
        <header className="space-y-2 border-b border-[#CECECE] pb-5">
          <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
            PNCP {tender.numero_controle_pncp} / {tender.municipio_nome || tender.uf} · {tender.uf}
          </div>
          <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Decisão
          </h1>
          <p className="text-[15px] text-[#484949]">
            Registre a decisão da equipe com base na revisão do edital e na simulação de lance.
          </p>
          <p className="pt-1 text-[14px] font-semibold text-[#0B0C0C]">
            {audit?.structured?.objeto_resumido?.trim() || tender.objeto_compra} ·{" "}
            {tender.orgao_razao_social}
          </p>
        </header>

        {/* Grid 2 colunas */}
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda: Formulário da Decisão */}
          <div className="lg:col-span-8">
            <section className="border border-[#CECECE] bg-white p-6">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                  Registrar decisão na esteira
                </h2>
                {!canEdit ? (
                  <span className="inline-flex items-center gap-1.5 bg-[#F3F3F3] px-2.5 py-1 text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                    <Lock size={12} strokeWidth={1.75} />
                    Somente leitura
                  </span>
                ) : null}
              </div>

              {/* Status da decisão */}
              <div className="mt-5">
                <div className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]">
                  Estágio na esteira
                </div>
                <div className="mt-2.5 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                  {STATUS_OPTIONS.map((opt) => {
                    const Icon = opt.icon;
                    const active = statusDraft === opt.id;
                    return (
                      <button
                        key={opt.id}
                        type="button"
                        disabled={!canEdit}
                        onClick={() => onChangeStatus(opt.id)}
                        className={cn(
                          "flex flex-col items-start gap-1 border p-3.5 text-left transition-colors",
                          canEdit
                            ? "cursor-pointer"
                            : "cursor-not-allowed opacity-70",
                          active
                            ? "border-2 border-[#1D70B8] bg-[#F4F8FB] text-[#0B0C0C]"
                            : "border-[#CECECE] bg-white text-[#484949] hover:border-[#0B0C0C] hover:text-[#0B0C0C]",
                        )}
                      >
                        <Icon
                          size={16}
                          strokeWidth={1.75}
                          className={active ? "text-[#1A65A6]" : "text-[#505A5F]"}
                        />
                        <span className="mt-1 text-[13px] font-semibold text-[#0B0C0C]">
                          {opt.label}
                        </span>
                        <span className="text-[11px] text-[#505A5F]">
                          {opt.hint}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>

              {/* Lance alvo */}
              <div className="mt-5">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <label
                    htmlFor="target-bid-input"
                    className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]"
                  >
                    Lance alvo definido (R$)
                  </label>
                  {canEdit && bidDiffersFromSim ? (
                    <button
                      type="button"
                      onClick={() => onChangeTargetBid(totalBid.toFixed(2))}
                      className="text-[12px] font-semibold text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C] cursor-pointer"
                    >
                      Usar lance simulado ({formatBRL(totalBid)})
                    </button>
                  ) : null}
                </div>
                <input
                  id="target-bid-input"
                  type="text"
                  inputMode="decimal"
                  value={targetBidText}
                  disabled={!canEdit}
                  onChange={(e) => onChangeTargetBid(e.target.value)}
                  placeholder={totalBid > 0 ? totalBid.toFixed(2) : "Ex: 120000.00"}
                  className="mt-2 w-full border-2 border-[#0B0C0C] bg-white px-3 py-2 font-mono-num text-[15px] font-medium text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3] disabled:text-[#505A5F]"
                />
              </div>

              {/* Justificativa */}
              <div className="mt-5">
                <label
                  htmlFor="decision-notes-input"
                  className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]"
                >
                  Justificativa e próximo passo da equipe
                </label>
                <textarea
                  id="decision-notes-input"
                  rows={3}
                  value={notesDraft}
                  disabled={!canEdit}
                  onChange={(e) => onChangeNotes(e.target.value)}
                  placeholder="Ex: Margem validada com frete CIF incluso, providenciar certidões e proposta até sexta."
                  className="mt-2 w-full border-2 border-[#0B0C0C] bg-white px-3 py-2 text-[14px] text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3] disabled:text-[#505A5F]"
                />
              </div>

              {savedNotice ? (
                <div className="mt-4 flex items-center gap-2 border-l-4 border-[#00703C] bg-[#CCE2D8] px-4 py-3 text-[13px] font-semibold text-[#005A30]">
                  <CheckCircle2 size={16} strokeWidth={2} />
                  <span>{savedNotice}</span>
                </div>
              ) : null}

              {errorNotice ? (
                <div className="mt-4 border-l-4 border-[#9E1C28] bg-[#FADBD8] px-4 py-3 text-[13px] font-semibold text-[#9E1C28]">
                  {errorNotice}
                </div>
              ) : null}

              <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[#CECECE] pt-4">
                <Link
                  href="/pipeline/"
                  className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C]"
                >
                  <span>Abrir funil completo</span>
                  <ArrowRight size={13} strokeWidth={1.75} />
                </Link>

                {canEdit ? (
                  <button
                    type="button"
                    disabled={isSaving}
                    onClick={onSave}
                    className="inline-flex items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:opacity-55 cursor-pointer"
                  >
                    <Save size={15} strokeWidth={1.75} />
                    <span>{isSaving ? "Salvando..." : "Salvar decisão"}</span>
                  </button>
                ) : null}
              </div>
            </section>
          </div>

          {/* Coluna Direita (sticky top-6) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            {/* Card azul: Cenário Simulado */}
            <section className="border border-[#8EB8DC] bg-[#F4F8FB] p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                RESUMO DA SIMULAÇÃO
              </div>
              <div className="mt-2 font-mono-num text-[28px] font-bold leading-none text-[#0B0C0C]">
                {formatBRL(totalBid)}
              </div>
              <div
                className={cn(
                  "mt-2 font-mono-num text-[14px] font-bold",
                  marginPositive ? "text-[#005A30]" : "text-[#9E1C28]",
                )}
              >
                Margem estimada de {formatPctBR(marginPct)}
              </div>

              <div className="my-4 border-t border-[#8EB8DC]/50" />

              <dl className="space-y-2 text-[13px]">
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-[#484949]">Estimado do edital</dt>
                  <dd className="font-mono-num font-semibold text-[#0B0C0C]">
                    {totalEstimated > 0 ? formatBRL(totalEstimated) : "—"}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-[#484949]">Custos informados</dt>
                  <dd className="font-mono-num font-semibold text-[#0B0C0C]">
                    {formatBRL(totalCost)}
                  </dd>
                </div>
              </dl>

              <button
                type="button"
                onClick={() => onGoStep("simulate")}
                className="mt-4 text-[13px] font-semibold text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C] cursor-pointer"
              >
                Ajustar valores na simulação
              </button>
            </section>

            {/* Card branco: Apoio da Triagem */}
            <section className="mt-4 border border-[#CECECE] bg-white p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#484949]">
                PONTUAÇÃO AUTOMÁTICA
              </div>
              <div className="mt-2 font-mono-num text-[18px] font-bold text-[#0B0C0C]">
                {decision.score_total}/100 · {decision.verdict}
              </div>
              {decision.fatores_positivos.length > 0 ? (
                <ul className="mt-3 space-y-1.5 text-[13px] text-[#005A30]">
                  {decision.fatores_positivos.slice(0, 2).map((pos, idx) => (
                    <li key={idx}>• {pos}</li>
                  ))}
                </ul>
              ) : null}
              {decision.riscos.length > 0 ? (
                <ul className="mt-2 space-y-1.5 text-[13px] text-[#625100]">
                  {decision.riscos.slice(0, 2).map((risk, idx) => (
                    <li key={idx}>• {risk}</li>
                  ))}
                </ul>
              ) : null}
            </section>
          </aside>
        </div>
      </div>

      {/* Action Footer Fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-7xl items-center justify-between gap-4 px-6">
          <div className="min-w-0">
            <div className="text-[13px] font-bold text-[#0B0C0C]">
              Etapa final
            </div>
            <div className="truncate font-mono-num text-[13px] text-[#484949]">
              Lance simulado: {formatBRL(totalBid)} · margem {formatPctBR(marginPct)}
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
                onClick={onSave}
                className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:opacity-55 cursor-pointer"
              >
                <Save size={15} strokeWidth={2} />
                <span>{isSaving ? "Salvando..." : "Salvar decisão"}</span>
              </button>
            ) : (
              <Link
                href="/pipeline/"
                className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30]"
              >
                <span>Ver funil</span>
                <ArrowRight size={15} strokeWidth={2} />
              </Link>
            )}
          </div>
        </div>
      </footer>
    </>
  );
}
