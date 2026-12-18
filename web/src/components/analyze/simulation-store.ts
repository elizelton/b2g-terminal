import {
  formatEntregaSummary,
  formatFreteSummary,
} from "@/components/analyze/decision-shared";
import type {
  DecisionChecklistItem,
  DecisionSimulationItem,
  DecisionSimulationPayload,
  EditalAuditResult,
  ItemPriceReference,
  TenderDossierResponse,
} from "@/lib/api";

export interface ItemSimRow {
  numero_item: number;
  descricao: string;
  quantidade: number;
  estimatedTotal: number;
  p50Total: number | null;
  costTotal: number;
  bidTotal: number;
  matchSource?: string;
  sampleCount?: number;
}

export interface SimulationTotals {
  totalEstimated: number;
  totalP50: number | null;
  totalCost: number;
  totalBid: number;
  marginValue: number;
  marginPct: number;
  discountVsEstPct: number;
}

function round2(value: number): number {
  return Math.round(value * 100) / 100;
}

function storageKey(tenderId: string): string {
  return `b2g_sim_${tenderId}`;
}

function editedStorageKey(tenderId: string): string {
  return `b2g_sim_edited_${tenderId}`;
}

export function hasUserEditedSimulation(tenderId: string): boolean {
  if (!tenderId || typeof window === "undefined") return false;
  try {
    return window.sessionStorage.getItem(editedStorageKey(tenderId)) === "1";
  } catch {
    return false;
  }
}

export function clearUserEditedSimulation(tenderId: string): void {
  if (!tenderId || typeof window === "undefined") return;
  try {
    window.sessionStorage.removeItem(editedStorageKey(tenderId));
  } catch {
    // Ignora falhas de quota ou modo privado
  }
}

export function buildInitialSimulation(
  dossier: TenderDossierResponse,
): ItemSimRow[] {
  const refsByItem = new Map<number, ItemPriceReference>();
  for (const ref of dossier.price_references ?? []) {
    refsByItem.set(ref.numero_item, ref);
  }

  if (dossier.items.length > 0) {
    return dossier.items.map((item) => {
      const qty = Math.max(1, Number(item.quantidade) || 0);
      const ref = refsByItem.get(item.numero_item);
      const rawP50 = ref && ref.median > 0 ? round2(ref.median * qty) : null;
      const estimatedTotal = round2(
        item.valor_total_estimado > 0
          ? item.valor_total_estimado
          : (item.valor_unitario_estimado || 0) * qty,
      );
      const bidTotal =
        rawP50 !== null &&
        rawP50 > 0 &&
        (estimatedTotal <= 0 || rawP50 < estimatedTotal)
          ? rawP50
          : round2(estimatedTotal * 0.9);
      const costTotal = round2(bidTotal * 0.75);

      return {
        numero_item: item.numero_item,
        descricao: item.descricao,
        quantidade: qty,
        estimatedTotal,
        p50Total: rawP50,
        costTotal,
        bidTotal,
        matchSource: ref?.match_source,
        sampleCount: ref?.sample_count,
      };
    });
  }

  const estimatedTotal = round2(dossier.tender.valor_total_estimado || 0);
  const bidTotal = round2(estimatedTotal * 0.9);
  const costTotal = round2(bidTotal * 0.75);

  return [
    {
      numero_item: 1,
      descricao: dossier.tender.objeto_compra || "Objeto consolidado do edital",
      quantidade: 1,
      estimatedTotal,
      p50Total: null,
      costTotal,
      bidTotal,
    },
  ];
}

export function loadSimulation(tenderId: string): ItemSimRow[] | null {
  if (!tenderId || typeof window === "undefined") return null;
  try {
    const raw = window.sessionStorage.getItem(storageKey(tenderId));
    if (!raw) return null;
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed) || parsed.length === 0) return null;
    return parsed.filter(
      (row): row is ItemSimRow =>
        typeof row === "object" &&
        row !== null &&
        typeof (row as ItemSimRow).numero_item === "number" &&
        typeof (row as ItemSimRow).estimatedTotal === "number" &&
        typeof (row as ItemSimRow).costTotal === "number" &&
        typeof (row as ItemSimRow).bidTotal === "number",
    );
  } catch {
    return null;
  }
}

export function saveSimulation(
  tenderId: string,
  rows: ItemSimRow[],
  userEdited = false,
): void {
  if (!tenderId || typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(storageKey(tenderId), JSON.stringify(rows));
    if (userEdited) {
      window.sessionStorage.setItem(editedStorageKey(tenderId), "1");
    }
  } catch {
    // Ignora falhas de quota ou modo privado
  }
}

export function toSimulationPayload(rows: ItemSimRow[]): DecisionSimulationPayload {
  const totals = computeSimulationTotals(rows);
  const items: DecisionSimulationItem[] = rows.map((row) => ({
    numero_item: row.numero_item,
    descricao: row.descricao,
    quantidade: row.quantidade,
    estimated_total: row.estimatedTotal,
    p50_total: row.p50Total,
    cost_total: row.costTotal,
    bid_total: row.bidTotal,
  }));

  return {
    estimated_total: totals.totalEstimated,
    cost_total: totals.totalCost,
    bid_total: totals.totalBid,
    margin_pct: round2(totals.marginPct),
    items,
  };
}

export function fromSimulationPayload(
  payload: DecisionSimulationPayload,
  dossier?: TenderDossierResponse,
): ItemSimRow[] {
  const refsByItem = new Map<number, ItemPriceReference>();
  for (const ref of dossier?.price_references ?? []) {
    refsByItem.set(ref.numero_item, ref);
  }

  return (payload.items ?? []).map((item) => {
    const ref = refsByItem.get(item.numero_item);
    return {
      numero_item: item.numero_item,
      descricao: item.descricao,
      quantidade: item.quantidade,
      estimatedTotal: item.estimated_total,
      p50Total: item.p50_total,
      costTotal: item.cost_total,
      bidTotal: item.bid_total,
      matchSource: ref?.match_source,
      sampleCount: ref?.sample_count,
    };
  });
}

export function buildDefaultChecklist(
  dossier: TenderDossierResponse,
  audit: EditalAuditResult | null,
): DecisionChecklistItem[] {
  const s = audit?.structured;
  const findings = audit?.findings ?? [];
  const findByKey = (key: string) => findings.find((f) => f.key === key);

  const fEntrega = findByKey("prazo_entrega");
  const fAmostra = findByKey("amostra");
  const fAtestado = findByKey("atestado_tecnico");

  const items: DecisionChecklistItem[] = [];

  const entregaText = formatEntregaSummary(
    s?.prazo_entrega_dias,
    s?.prazo_entrega_tipo,
  );
  if (
    s?.prazo_entrega_dias !== undefined &&
    s?.prazo_entrega_dias !== null
  ) {
    items.push({
      id: "confirmar-entrega",
      title: "Confirmar disponibilidade para entrega",
      detail: `Entrega em ${entregaText ?? `${s.prazo_entrega_dias} dias`} conforme Termo de Referência.`,
      source: "Revisão do edital · Entrega",
      status: "pending",
    });
  } else if (entregaText || fEntrega?.found) {
    items.push({
      id: "confirmar-entrega",
      title: "Confirmar disponibilidade para entrega",
      detail:
        entregaText ||
        fEntrega?.highlight?.trim() ||
        "Conferir prazo de entrega previsto no edital.",
      source: "Revisão do edital · Entrega",
      status: "pending",
    });
  }

  const localEndereco = s?.local_entrega_endereco?.trim() || "";
  const freteText = formatFreteSummary(s?.frete_modalidade);
  if (localEndereco || freteText) {
    const parts = [
      freteText,
      localEndereco ? `Local: ${localEndereco}` : "",
    ].filter(Boolean);
    items.push({
      id: "validar-frete",
      title: "Validar o custo do frete",
      detail: parts.join(" · "),
      source: "Revisão do edital · Local e frete",
      status: "pending",
    });
  }

  if (s?.amostra_exigida === true) {
    items.push({
      id: "preparar-amostra",
      title: "Preparar envio de amostra",
      detail:
        fAmostra?.highlight?.trim() ||
        "O edital exige envio de amostra antes da adjudicação.",
      source: "Revisão do edital · Amostra",
      status: "pending",
    });
  }

  if (s?.atestado_tecnico_exigido === true) {
    items.push({
      id: "separar-atestado",
      title: "Separar atestado de capacidade técnica",
      detail:
        fAtestado?.highlight?.trim() ||
        "O edital exige apresentação de atestado de capacidade técnica.",
      source: "Revisão do edital · Atestado técnico",
      status: "pending",
    });
  }

  if (
    items.length < 2 &&
    !items.some(
      (i) => i.id === "confirmar-entrega" || i.id === "validar-frete",
    )
  ) {
    items.push({
      id: "conferir-entrega-frete",
      title: "Confirmar prazo de entrega e condições de frete",
      detail: `Conferir no edital (${dossier.tender.municipio_nome || dossier.tender.uf}/${dossier.tender.uf}) o prazo de entrega e responsabilidade pelo frete.`,
      source: "Revisão do edital · Entrega e frete",
      status: "pending",
    });
  }

  if (items.length < 2) {
    items.push({
      id: "validar-habilitacao",
      title: "Validar certidões e documentação de habilitação",
      detail:
        "Conferir certidões fiscais, trabalhistas e validade da proposta antes do envio.",
      source: "Triagem · Documentação",
      status: "pending",
    });
  }

  return items;
}

export function computeSimulationTotals(rows: ItemSimRow[]): SimulationTotals {
  let totalEstimated = 0;
  let totalP50Sum = 0;
  let hasP50 = false;
  let totalCost = 0;
  let totalBid = 0;

  for (const row of rows) {
    totalEstimated += row.estimatedTotal || 0;
    if (row.p50Total !== null && row.p50Total > 0) {
      totalP50Sum += row.p50Total;
      hasP50 = true;
    }
    totalCost += row.costTotal || 0;
    totalBid += row.bidTotal || 0;
  }

  totalEstimated = round2(totalEstimated);
  totalCost = round2(totalCost);
  totalBid = round2(totalBid);
  const totalP50 = hasP50 ? round2(totalP50Sum) : null;
  const marginValue = round2(totalBid - totalCost);
  const marginPct = totalBid > 0 ? (marginValue / totalBid) * 100 : 0;
  const discountVsEstPct =
    totalEstimated > 0
      ? ((totalEstimated - totalBid) / totalEstimated) * 100
      : 0;

  return {
    totalEstimated,
    totalP50,
    totalCost,
    totalBid,
    marginValue,
    marginPct,
    discountVsEstPct,
  };
}
