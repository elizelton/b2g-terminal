"use client";

import { useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowUpRight,
  Check,
  Copy,
  ExternalLink,
  Gauge,
  Scale,
} from "lucide-react";
import { DecisionScorecard } from "@/components/analytics/decision-scorecard";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { b2gApi, type RegionalTenderRow } from "@/lib/api";
import { formatBRL, formatCNPJ, formatDateBR, formatPercent } from "@/lib/format";

interface TenderDrawerProps {
  tender: RegionalTenderRow | null;
  onClose: () => void;
}

function buildPNCPUrl(numeroControle: string): string | null {
  // Formato PNCP: 76175884000187-1-000142/2026 -> https://pncp.gov.br/app/editais/76175884000187/2026/142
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

export function TenderDrawer({ tender, onClose }: TenderDrawerProps) {
  const [copied, setCopied] = useState(false);

  const fiscalQuery = useQuery({
    queryKey: ["organ-fiscal", tender?.codigo_ibge],
    queryFn: () => b2gApi.organFiscal(tender!.codigo_ibge),
    enabled: Boolean(tender?.codigo_ibge),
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

  const score = fiscalQuery.data?.score;
  const liquidity = Math.round(score?.score ?? 0);
  const verdict: "GO" | "AVALIAR" | "NO-GO" =
    liquidity >= 70 ? "GO" : liquidity >= 50 ? "AVALIAR" : "NO-GO";
  const pncpUrl = tender ? buildPNCPUrl(tender.numero_controle_pncp) : null;

  return (
    <Sheet open={tender !== null} onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        {tender ? (
          <>
            <SheetHeader>
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge variant="neutral">{tender.modalidade_nome || "Edital"}</Badge>
                {tender.situacao_nome ? (
                  <Badge variant="action">{tender.situacao_nome}</Badge>
                ) : null}
                {score ? (
                  <Badge variant={faixaVariant(score.faixa_risco)}>
                    <Gauge size={11} strokeWidth={1.75} />
                    Liquidez {score.score.toFixed(1)} · {score.faixa_risco}
                  </Badge>
                ) : null}
              </div>
              <SheetTitle className="mt-1">{tender.orgao_razao_social}</SheetTitle>
              <SheetDescription className="font-mono-num">
                CNPJ {formatCNPJ(tender.orgao_cnpj)} · {tender.municipio_nome} ({tender.uf}) · IBGE{" "}
                {tender.codigo_ibge}
              </SheetDescription>
            </SheetHeader>

            <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5">
              {/* Raio-X de Liquidez Lazy */}
              {fiscalQuery.isLoading ? (
                <div className="flex flex-col gap-2 rounded-md border border-border-default bg-surface p-4">
                  <Skeleton className="h-3.5 w-40" />
                  <Skeleton className="h-2 w-full" />
                  <Skeleton className="h-2 w-4/5" />
                  <Skeleton className="h-2 w-3/4" />
                </div>
              ) : score ? (
                <div className="flex flex-col gap-2.5">
                  <DecisionScorecard
                    verdict={verdict}
                    liquidityScore={liquidity}
                    marginScore={tender.valor_total_homologado > 0 ? 78 : 68}
                    competitionScore={tender.valor_total_estimado >= 500_000 ? 74 : 65}
                    liquidityNote={`CAPAG ${score.capag_nota || "—"}`}
                    marginNote={
                      tender.valor_total_homologado > 0
                        ? "Referência homologada"
                        : "Simular CATMAT"
                    }
                    competitionNote={`${tender.municipio_nome} · ${tender.uf}`}
                  />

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
                </div>
              ) : (
                <div className="flex items-center gap-2 rounded-md border border-border-default bg-surface p-3 text-[12px] text-text-secondary">
                  <AlertTriangle size={14} strokeWidth={1.5} className="shrink-0 text-warning" />
                  <span>
                    Score fiscal ainda não calculado para o IBGE{" "}
                    <span className="font-mono-num text-text-primary">{tender.codigo_ibge}</span>.
                  </span>
                </div>
              )}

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

              {/* Valores e Identificação */}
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

              {/* Ações Contextuais */}
              <div className="mt-auto flex flex-wrap items-center gap-2 pt-2">
                <Link href="/prices/" className="flex-1">
                  <Button variant="primary" size="md" className="w-full">
                    <Scale size={14} strokeWidth={1.5} />
                    Simular Lance CATMAT
                    <ArrowUpRight size={14} strokeWidth={1.5} />
                  </Button>
                </Link>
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
