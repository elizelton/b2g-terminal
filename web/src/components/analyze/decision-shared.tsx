"use client";

import type { ReactNode } from "react";
import type { EditalAuditResult, TenderDossierResponse } from "@/lib/api";
import { cn } from "@/lib/utils";

export function formatPctBR(value: number): string {
  return `${value.toFixed(1).replace(".", ",")}%`;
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

export function buildPNCPUrl(numeroControle: string): string | null {
  const m = /^(\d{14})-\d+-0*(\d+)\/(\d{4})$/.exec(numeroControle.trim());
  if (!m) return null;
  const [, cnpj, seq, ano] = m;
  return `https://pncp.gov.br/app/editais/${cnpj}/${ano}/${seq}`;
}

export function resolveObjetoTitle(
  dossier: TenderDossierResponse,
  audit: EditalAuditResult | null,
): string {
  return (
    audit?.structured?.objeto_resumido?.trim() || dossier.tender.objeto_compra
  );
}

interface AnalyzeEditorialHeaderProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  title: string;
  subtitle: string;
}

export function AnalyzeEditorialHeader({
  dossier,
  audit,
  title,
  subtitle,
}: AnalyzeEditorialHeaderProps) {
  const { tender } = dossier;
  const objetoTitle = resolveObjetoTitle(dossier, audit);

  return (
    <header className="space-y-2 border-b border-[#CECECE] pb-5">
      <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
        PNCP {tender.numero_controle_pncp} /{" "}
        {tender.municipio_nome || tender.uf} · {tender.uf}
      </div>
      <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
        {title}
      </h1>
      <p className="text-[15px] text-[#484949]">{subtitle}</p>
      <p className="pt-1 text-[14px] font-semibold text-[#0B0C0C]">
        {objetoTitle} · {tender.orgao_razao_social}
      </p>
    </header>
  );
}

export function SummaryMetricRow({
  label,
  value,
  valueClassName,
}: {
  label: string;
  value: ReactNode;
  valueClassName?: string;
}) {
  return (
    <div className="flex items-center justify-between gap-3 py-1.5 text-[13px]">
      <dt className="text-[#484949]">{label}</dt>
      <dd
        className={cn(
          "font-mono-num text-right font-semibold text-[#0B0C0C]",
          valueClassName,
        )}
      >
        {value}
      </dd>
    </div>
  );
}
