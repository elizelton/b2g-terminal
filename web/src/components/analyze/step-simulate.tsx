"use client";

import { useEffect, useState } from "react";
import { ArrowLeft, ArrowRight } from "lucide-react";
import {
  computeSimulationTotals,
  type ItemSimRow,
} from "@/components/analyze/simulation-store";
import {
  formatEntregaSummary,
  formatFreteSummary,
  type AnalyzeStepKey,
} from "@/components/analyze/step-review";
import { type EditalAuditResult, type TenderDossierResponse } from "@/lib/api";
import { formatBRL, formatInteger } from "@/lib/format";
import { cn } from "@/lib/utils";

interface StepSimulateProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  rows: ItemSimRow[];
  onChangeRow: (
    numeroItem: number,
    field: "costTotal" | "bidTotal",
    value: number,
  ) => void;
  onGoStep: (step: AnalyzeStepKey) => void;
}

function parseLocaleNumber(raw: string): number | null {
  const trimmed = raw.trim().replace(/\s+/g, "");
  if (!trimmed) return 0;
  // Se contém vírgula, assume separador decimal PT-BR (remove pontos de milhar)
  const normalized = trimmed.includes(",")
    ? trimmed.replace(/\./g, "").replace(",", ".")
    : trimmed;
  const n = Number(normalized);
  if (Number.isNaN(n) || !Number.isFinite(n) || n < 0) return null;
  return Math.round(n * 100) / 100;
}

function NumericCellInput({
  value,
  ariaLabel,
  onCommit,
}: {
  value: number;
  ariaLabel: string;
  onCommit: (next: number) => void;
}) {
  const [focused, setFocused] = useState(false);
  const [draft, setDraft] = useState(() => value.toFixed(2));

  useEffect(() => {
    if (!focused) {
      setDraft(value.toFixed(2));
    }
  }, [value, focused]);

  return (
    <input
      type="text"
      inputMode="decimal"
      aria-label={ariaLabel}
      value={draft}
      onFocus={(e) => {
        setFocused(true);
        e.target.select();
      }}
      onChange={(e) => {
        const nextText = e.target.value;
        setDraft(nextText);
        const parsed = parseLocaleNumber(nextText);
        if (parsed !== null) {
          onCommit(parsed);
        }
      }}
      onBlur={() => {
        setFocused(false);
        const parsed = parseLocaleNumber(draft);
        if (parsed !== null) {
          onCommit(parsed);
          setDraft(parsed.toFixed(2));
        } else {
          setDraft(value.toFixed(2));
        }
      }}
      className="w-32 border-2 border-[#0B0C0C] bg-white px-2.5 py-1.5 text-right font-mono-num text-[13px] font-medium text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8]"
    />
  );
}

function formatPctBR(value: number): string {
  return `${value.toFixed(1).replace(".", ",")}%`;
}

export function StepSimulate({
  dossier,
  audit,
  rows,
  onChangeRow,
  onGoStep,
}: StepSimulateProps) {
  const { tender } = dossier;
  const totals = computeSimulationTotals(rows);

  const ufLabel = (tender.uf || "estado").toUpperCase();
  const marginPositive = totals.marginPct > 0;
  const aboveCeiling =
    totals.totalEstimated > 0 && totals.totalBid > totals.totalEstimated;

  const freteText = formatFreteSummary(audit?.structured?.frete_modalidade);
  const entregaText = formatEntregaSummary(
    audit?.structured?.prazo_entrega_dias,
    audit?.structured?.prazo_entrega_tipo,
  );
  const localFinding = audit?.findings.find((f) => f.key === "local_entrega");
  const entregaFinding = audit?.findings.find((f) => f.key === "prazo_entrega");

  const resolvedFrete =
    freteText ||
    localFinding?.highlight?.trim() ||
    "Frete não confirmado no edital — considere no custo unitário.";
  const resolvedEntrega =
    entregaText ||
    entregaFinding?.highlight?.trim() ||
    "Prazo de entrega não extraído — confira o edital antes do envio.";

  return (
    <>
      <div className="space-y-6 pb-24">
        {/* Header Editorial */}
        <header className="space-y-2 border-b border-[#CECECE] pb-5">
          <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
            PNCP {tender.numero_controle_pncp} / {tender.municipio_nome || tender.uf} · {tender.uf}
          </div>
          <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Simulação de preço
          </h1>
          <p className="text-[15px] text-[#484949]">
            Compare a referência histórica com o seu custo e o lance planejado, item por item.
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
            <section>
              <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                Composição do lance
              </h2>
              <p className="mt-1 text-[14px] text-[#484949]">
                A referência p50 é a mediana histórica no {tender.uf || "estado"}. Ela não é uma previsão do lance vencedor.
              </p>

              {/* Tabela editável */}
              <div className="mt-3 overflow-x-auto border border-[#CECECE] bg-white">
                <table className="w-full border-collapse text-left">
                  <thead>
                    <tr className="border-b border-[#CECECE] bg-[#F3F3F3]">
                      <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                        ITEM
                      </th>
                      <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                        ESTIMADO
                      </th>
                      <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                        REF. P50 {ufLabel}
                      </th>
                      <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                        SEU CUSTO
                      </th>
                      <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                        LANCE
                      </th>
                    </tr>
                  </thead>

                  <tbody className="divide-y divide-[#CECECE]">
                    {rows.map((row) => {
                      const itemCode = String(row.numero_item).padStart(2, "0");
                      const hasP50 = row.p50Total !== null && row.p50Total > 0;

                      return (
                        <tr key={row.numero_item} className="bg-white align-middle">
                          <td className="px-4 py-3.5 align-top">
                            <div className="font-mono-num text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                              ITEM {itemCode}
                            </div>
                            <div
                              className="mt-0.5 line-clamp-2 max-w-[300px] text-[13px] font-medium leading-snug text-[#0B0C0C]"
                              title={row.descricao}
                            >
                              {row.descricao}
                            </div>
                            {row.quantidade > 1 ? (
                              <div className="mt-1 font-mono-num text-[11px] text-[#505A5F]">
                                Qtd: {formatInteger(row.quantidade)}
                              </div>
                            ) : null}
                          </td>

                          <td className="px-4 py-3.5 text-right font-mono-num text-[13px] font-semibold text-[#0B0C0C] whitespace-nowrap">
                            {row.estimatedTotal > 0 ? formatBRL(row.estimatedTotal) : "—"}
                          </td>

                          <td className="px-4 py-3.5 text-right font-mono-num text-[13px] text-[#484949] whitespace-nowrap">
                            <div>{hasP50 ? formatBRL(row.p50Total) : "—"}</div>
                            {hasP50 && row.sampleCount ? (
                              <div className="text-[10px] text-[#505A5F]">
                                {formatInteger(row.sampleCount)} amostras
                              </div>
                            ) : null}
                          </td>

                          <td className="px-4 py-3.5 text-right whitespace-nowrap">
                            <NumericCellInput
                              value={row.costTotal}
                              ariaLabel={`Seu custo para o item ${itemCode}`}
                              onCommit={(val) =>
                                onChangeRow(row.numero_item, "costTotal", val)
                              }
                            />
                          </td>

                          <td className="px-4 py-3.5 text-right whitespace-nowrap">
                            <NumericCellInput
                              value={row.bidTotal}
                              ariaLabel={`Lance planejado para o item ${itemCode}`}
                              onCommit={(val) =>
                                onChangeRow(row.numero_item, "bidTotal", val)
                              }
                            />
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>

                  <tfoot>
                    <tr className="border-t-2 border-[#CECECE] bg-[#F3F3F3] font-semibold">
                      <td className="px-4 py-3.5 text-[12px] font-bold uppercase tracking-wide text-[#0B0C0C]">
                        TOTAL DO CENÁRIO
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono-num text-[14px] font-bold text-[#0B0C0C] whitespace-nowrap">
                        {totals.totalEstimated > 0
                          ? formatBRL(totals.totalEstimated)
                          : "—"}
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono-num text-[14px] font-semibold text-[#484949] whitespace-nowrap">
                        {totals.totalP50 !== null ? formatBRL(totals.totalP50) : "—"}
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono-num text-[14px] font-bold text-[#0B0C0C] whitespace-nowrap">
                        {formatBRL(totals.totalCost)}
                      </td>
                      <td className="px-4 py-3.5 text-right font-mono-num text-[14px] font-bold text-[#1A65A6] whitespace-nowrap">
                        {formatBRL(totals.totalBid)}
                      </td>
                    </tr>
                  </tfoot>
                </table>
              </div>

              {/* Callout creme CONFIRA OS CUSTOS */}
              <div className="mt-4 border border-[#CECECE] bg-[#FFFDF2] p-4">
                <div className="text-[12px] font-semibold uppercase tracking-wide text-[#625100]">
                  CONFIRA OS CUSTOS
                </div>
                <p className="mt-1 text-[13px] leading-relaxed text-[#484949]">
                  Inclua frete, tributos e demais despesas nos custos informados para que a margem represente o cenário real.
                </p>
              </div>
            </section>
          </div>

          {/* Coluna Direita (sticky top-6) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            {/* Card azul LANCE TOTAL SIMULADO */}
            <section className="border border-[#8EB8DC] bg-[#F4F8FB] p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                LANCE TOTAL SIMULADO
              </div>
              <div className="mt-2 font-mono-num text-[32px] font-bold leading-none tracking-tight text-[#0B0C0C]">
                {formatBRL(totals.totalBid)}
              </div>
              <p
                className={cn(
                  "mt-2 text-[13px]",
                  aboveCeiling ? "font-semibold text-[#9E1C28]" : "text-[#484949]",
                )}
              >
                {totals.totalEstimated > 0
                  ? aboveCeiling
                    ? `${formatPctBR(Math.abs(totals.discountVsEstPct))} acima do teto de ${formatBRL(totals.totalEstimated)} (risco de desclassificação)`
                    : `${formatPctBR(totals.discountVsEstPct)} abaixo do teto de ${formatBRL(totals.totalEstimated)}`
                  : "Sem valor estimado de referência para comparação de teto."}
              </p>

              <div className="my-4 border-t border-[#8EB8DC]/50" />

              <div
                className={cn(
                  "text-[12px] font-semibold uppercase tracking-wide",
                  marginPositive ? "text-[#005A30]" : "text-[#9E1C28]",
                )}
              >
                MARGEM ESTIMADA
              </div>
              <div
                className={cn(
                  "mt-1.5 font-mono-num text-[30px] font-bold leading-none tracking-tight",
                  marginPositive ? "text-[#005A30]" : "text-[#9E1C28]",
                )}
              >
                {formatPctBR(totals.marginPct)}
              </div>
              <p className="mt-2 text-[13px] text-[#484949]">
                {formatBRL(totals.marginValue)} de diferença entre o lance e os custos informados.
              </p>
            </section>

            {/* Card creme Condições que afetam o preço */}
            <section className="mt-4 border border-[#CECECE] bg-[#FFFDF2] p-5">
              <h3 className="text-[14px] font-bold text-[#0B0C0C]">
                Condições que afetam o preço
              </h3>
              <ul className="mt-3 space-y-2 text-[13px] leading-snug text-[#484949]">
                <li>
                  <span className="font-semibold text-[#0B0C0C]">Frete / Entrega: </span>
                  {resolvedFrete}
                </li>
                <li>
                  <span className="font-semibold text-[#0B0C0C]">Prazo: </span>
                  {resolvedEntrega}
                </li>
              </ul>
              <button
                type="button"
                onClick={() => onGoStep("review")}
                className="mt-3 text-[13px] font-semibold text-[#1A65A6] underline underline-offset-2 hover:text-[#0B0C0C] cursor-pointer"
              >
                Conferir na revisão do edital
              </button>
            </section>
          </aside>
        </div>
      </div>

      {/* Action Footer Fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-7xl items-center justify-between gap-4 px-6">
          <div className="min-w-0">
            <div className="text-[13px] font-bold text-[#0B0C0C]">
              Cenário atual
            </div>
            <div className="truncate font-mono-num text-[13px] text-[#484949]">
              Lance de {formatBRL(totals.totalBid)} · margem estimada de{" "}
              {formatPctBR(totals.marginPct)}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            <button
              type="button"
              onClick={() => onGoStep("review")}
              className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline whitespace-nowrap cursor-pointer"
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              <span>Voltar à revisão</span>
            </button>

            <button
              type="button"
              onClick={() => onGoStep("decision")}
              className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] cursor-pointer"
            >
              <span>Ir para decisão</span>
              <ArrowRight size={15} strokeWidth={2} />
            </button>
          </div>
        </div>
      </footer>
    </>
  );
}
