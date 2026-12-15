"use client";

import { Info } from "lucide-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

export type DomainTerm =
  | "PNCP"
  | "CATMAT"
  | "CEIS"
  | "LIQUIDEZ_FISCAL"
  | "PMVG"
  | "PRE_EDITAL"
  | "CAPAG"
  | "RAP_RCL";

const GLOSSARY: Record<DomainTerm, { title: string; body: string; roi: string }> = {
  PNCP: {
    title: "PNCP — Portal Nacional de Contratações Públicas",
    body: "Repositório oficial único de editais, atas e contratos da Nova Lei de Licitações (14.133/2021).",
    roi: "Garante acesso na fonte oficial sem depender de portais fragmentados.",
  },
  CATMAT: {
    title: "CATMAT / CATSER",
    body: "Código padronizado do governo federal que identifica exatamente o item ou serviço licitado.",
    roi: "Permite comparar preços históricos reais (p25/p50/p75) entre órgãos diferentes.",
  },
  CEIS: {
    title: "CEIS / CNEP — Cadastro de Empresas Inidôneas",
    body: "Lista oficial de fornecedores sancionados ou impedidos de contratar com o setor público.",
    roi: "Quando o fornecedor atual está no CEIS, o contrato vira 'Órfão' — brecha de ouro para entrar sem incumbente.",
  },
  LIQUIDEZ_FISCAL: {
    title: "Score de Liquidez Fiscal (0–100)",
    body: "Índice determinístico calculado sobre dados SICONFI (caixa, restos a pagar e despesa de pessoal) + CAPAG.",
    roi: "Evita imobilizar capital de giro em prefeituras com alto risco de atraso de pagamento.",
  },
  PMVG: {
    title: "CMED PMVG — Preço Máximo de Venda ao Governo",
    body: "Teto regulatório obrigatório da ANVISA para compras públicas de medicamentos (com desconto CAP).",
    roi: "Impede desclassificação por proposta acima do teto legal e revela margem real na Saúde.",
  },
  PRE_EDITAL: {
    title: "Radar Pré-Edital (60–120 dias)",
    body: "Contratos públicos vigentes prestes a expirar que exigirão nova licitação ou renovação.",
    roi: "Permite abordagem técnica antes do edital publicar, fugindo da guerra de preço no pregão.",
  },
  CAPAG: {
    title: "CAPAG — Capacidade de Pagamento (Tesouro Nacional)",
    body: "Classificação oficial (A, B, C ou D) que mede endividamento, poupança corrente e liquidez do ente.",
    roi: "Municípios CAPAG A/B oferecem menor risco de calote e recebimento mais previsível.",
  },
  RAP_RCL: {
    title: "RAP / RCL — Restos a Pagar sobre Receita Corrente Líquida",
    body: "Proporção de dívidas de curto prazo já empenhadas em relação à receita anual do município.",
    roi: "Quanto menor, maior a folga de caixa para honrar novas notas fiscais em dia.",
  },
};

interface DomainTooltipProps {
  term: DomainTerm;
  label?: string;
}

export function DomainTooltip({ term, label }: DomainTooltipProps) {
  const entry = GLOSSARY[term];
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={(e) => e.stopPropagation()}
          aria-label={`Explicação: ${entry.title}`}
          className="inline-flex items-center gap-1 text-text-muted transition-colors hover:text-text-primary cursor-pointer"
        >
          {label ? <span>{label}</span> : null}
          <Info size={12} strokeWidth={1.5} />
        </button>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs space-y-1 p-2.5">
        <div className="text-[11px] font-semibold text-text-primary">{entry.title}</div>
        <p className="text-[11px] leading-snug text-text-secondary">{entry.body}</p>
        <div className="border-t border-border-default pt-1 text-[11px] text-positive">
          ROI: {entry.roi}
        </div>
      </TooltipContent>
    </Tooltip>
  );
}
