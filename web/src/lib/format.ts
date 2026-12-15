const brlFormatter = new Intl.NumberFormat("pt-BR", {
  style: "currency",
  currency: "BRL",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const intFormatter = new Intl.NumberFormat("pt-BR", {
  maximumFractionDigits: 0,
});

export function formatBRL(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "R$ 0,00";
  }
  return brlFormatter.format(value);
}

export function formatCompactBRL(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "R$ 0";
  }
  const abs = Math.abs(value);
  const sign = value < 0 ? "-" : "";
  if (abs >= 1_000_000_000) {
    return `${sign}R$ ${(abs / 1_000_000_000).toFixed(1).replace(".", ",")}B`;
  }
  if (abs >= 1_000_000) {
    return `${sign}R$ ${(abs / 1_000_000).toFixed(1).replace(".", ",")}M`;
  }
  if (abs >= 1_000) {
    return `${sign}R$ ${(abs / 1_000).toFixed(1).replace(".", ",")}k`;
  }
  return formatBRL(value);
}

export function formatInteger(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "0";
  }
  return intFormatter.format(value);
}

export function normalizeCNPJ(raw: string): string {
  return raw.replace(/\D/g, "").slice(0, 14);
}

export function formatCNPJ(raw: string | null | undefined): string {
  const digits = normalizeCNPJ(raw ?? "");
  if (digits.length !== 14) {
    return raw ?? "—";
  }
  return `${digits.slice(0, 2)}.${digits.slice(2, 5)}.${digits.slice(5, 8)}/${digits.slice(8, 12)}-${digits.slice(12)}`;
}

export function formatPercent(value: number | null | undefined, signed = false): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "0,0%";
  }
  const prefix = signed && value > 0 ? "+" : "";
  return `${prefix}${value.toFixed(1).replace(".", ",")}%`;
}

export function formatDateBR(isoOrDate: string | null | undefined): string {
  if (!isoOrDate) return "—";
  const normalized = isoOrDate.includes("T") ? isoOrDate : isoOrDate.replace(" ", "T");
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) {
    return isoOrDate.slice(0, 10);
  }
  return new Intl.DateTimeFormat("pt-BR", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  }).format(d);
}

export function formatIBGE(code: string | null | undefined): string {
  const digits = (code ?? "").replace(/\D/g, "");
  return digits || "—";
}
