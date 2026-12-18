import type { ItemPriceReference, TenderDossierResponse } from "@/lib/api";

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

export function saveSimulation(tenderId: string, rows: ItemSimRow[]): void {
  if (!tenderId || typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(storageKey(tenderId), JSON.stringify(rows));
  } catch {
    // Ignora falhas de quota ou modo privado
  }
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
