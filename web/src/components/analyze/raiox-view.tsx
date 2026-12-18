"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  ArrowLeft,
  Check,
  ExternalLink,
  FileSearch,
  Loader2,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import {
  buildPNCPUrl,
  formatEntregaSummary,
  formatFreteSummary,
  formatPctBR,
} from "@/components/analyze/decision-shared";
import { buildDefaultChecklist } from "@/components/analyze/simulation-store";
import {
  type AuditFinding,
  type DecisionChecklistItem,
  type DecisionSimulationItem,
  type DecisionSimulationPayload,
  type DecisionStatus,
  type EditalAuditResult,
  type EditalItemRow,
  type ItemPriceReference,
  type TenderDecisionRecord,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL, formatDateBR, formatInteger } from "@/lib/format";
import { cn } from "@/lib/utils";

interface RaioxViewProps {
  dossier: TenderDossierResponse;
  audit: EditalAuditResult | null;
  auditLoading: boolean;
  auditError: string | null;
  existingDecision?: TenderDecisionRecord;
  workspaceTaxRatePct: number;
  canEdit: boolean;
  isSavingDecision: boolean;
  saveFeedback: { type: "ok" | "err"; text: string } | null;
  onRunAudit: (refresh: boolean) => void;
  onSaveDecision: (payload: {
    status: DecisionStatus;
    targetBidValue: number;
    simulation: DecisionSimulationPayload;
    checklist: DecisionChecklistItem[];
  }) => void;
}

interface ItemUnitPrices {
  costUnit: number;
  bidUnit: number;
}

function round2(value: number): number {
  return Math.round(value * 100) / 100;
}

function parseLocaleNumber(raw: string): number | null {
  const trimmed = raw.trim().replace(/\s+/g, "");
  if (!trimmed) return 0;
  const normalized = trimmed.includes(",")
    ? trimmed.replace(/\./g, "").replace(",", ".")
    : trimmed;
  const n = Number(normalized);
  if (Number.isNaN(n) || !Number.isFinite(n) || n < 0) return null;
  return Math.round(n * 100) / 100;
}

function formatInputDecimal(value: number, allowEmptyZero = false): string {
  if (allowEmptyZero && (!value || value <= 0)) return "";
  return value.toFixed(2).replace(".", ",");
}

function NumericInput({
  value,
  ariaLabel,
  placeholder = "0,00",
  allowEmptyZero = false,
  className,
  onCommit,
}: {
  value: number;
  ariaLabel: string;
  placeholder?: string;
  allowEmptyZero?: boolean;
  className?: string;
  onCommit: (next: number) => void;
}) {
  const [focused, setFocused] = useState(false);
  const [draft, setDraft] = useState(() =>
    formatInputDecimal(value, allowEmptyZero),
  );

  useEffect(() => {
    if (!focused) {
      setDraft(formatInputDecimal(value, allowEmptyZero));
    }
  }, [value, focused, allowEmptyZero]);

  return (
    <input
      type="text"
      inputMode="decimal"
      aria-label={ariaLabel}
      placeholder={placeholder}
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
          setDraft(formatInputDecimal(parsed, allowEmptyZero));
        } else {
          setDraft(formatInputDecimal(value, allowEmptyZero));
        }
      }}
      className={cn(
        "border-2 border-[#0B0C0C] bg-white px-2.5 py-1.5 text-right font-mono-num text-[13px] font-medium text-[#0B0C0C] placeholder:text-[#505A5F]/60 focus:outline-none focus:ring-2 focus:ring-[#1D70B8]",
        className,
      )}
    />
  );
}

function isItemMeEpp(item: EditalItemRow): boolean {
  if ((item.is_me_epp_exclusivo ?? 0) > 0) return true;
  if ((item.is_cota_reservada ?? 0) > 0) return true;
  const benefit = (item.tipo_beneficio_nome || "").toLowerCase();
  return (
    benefit.includes("exclusiv") ||
    benefit.includes("me/epp") ||
    benefit.includes("cota")
  );
}

function getItemUnitCeiling(item: EditalItemRow): number {
  const qty = Math.max(1, Number(item.quantidade) || 0);
  if (item.valor_unitario_estimado > 0) {
    return round2(item.valor_unitario_estimado);
  }
  if (item.valor_total_estimado > 0 && qty > 0) {
    return round2(item.valor_total_estimado / qty);
  }
  return 0;
}

function getItemTotalCeiling(item: EditalItemRow): number {
  const qty = Math.max(1, Number(item.quantidade) || 0);
  if (item.valor_total_estimado > 0) {
    return round2(item.valor_total_estimado);
  }
  return round2(getItemUnitCeiling(item) * qty);
}

function buildWholesaleSearchUrl(descricao: string): string {
  const cleaned = descricao
    .replace(/[^\p{L}\p{N}\s-]/gu, " ")
    .replace(/\s+/g, " ")
    .trim()
    .split(" ")
    .slice(0, 7)
    .join(" ");
  return `https://www.google.com/search?tbm=shop&q=${encodeURIComponent(cleaned || descricao)}`;
}

function findAuditFinding(
  findings: AuditFinding[] | undefined,
  keys: string[],
): AuditFinding | undefined {
  if (!findings || findings.length === 0) return undefined;
  return findings.find((f) => keys.includes(f.key));
}

function formatCitationLabel(clause?: string, page?: number): string | null {
  const c = clause?.trim() || "";
  if (c && page) return `Anexo / Item ${c} · p. ${page}`;
  if (c) return `Anexo / Item ${c}`;
  if (page) return `Trecho do edital · p. ${page}`;
  return null;
}

function formatDisputaBadge(
  structuredDisputa?: string,
  tenderDisputa?: string,
): string {
  const raw = (structuredDisputa || tenderDisputa || "").trim().toLowerCase();
  if (raw === "global" || raw === "preco_global") return "Disputa global";
  if (raw === "por_lote" || raw === "lote") return "Disputa por lote";
  return "Disputa por item";
}

export function RaioxView({
  dossier,
  audit,
  auditLoading,
  auditError,
  existingDecision,
  workspaceTaxRatePct,
  canEdit,
  isSavingDecision,
  saveFeedback,
  onRunAudit,
  onSaveDecision,
}: RaioxViewProps) {
  const { tender, items, fiscal_score: fiscal, payment_execution: paymentExec } =
    dossier;
  const tenderId = tender.numero_controle_pncp;
  const ufLabel = (tender.uf || "PR").toUpperCase();

  const refsByItem = useMemo(() => {
    const map = new Map<number, ItemPriceReference>();
    for (const ref of dossier.price_references ?? []) {
      map.set(ref.numero_item, ref);
    }
    return map;
  }, [dossier.price_references]);

  const meEppItemCount = useMemo(
    () => items.filter(isItemMeEpp).length,
    [items],
  );

  const [onlyMeEpp, setOnlyMeEpp] = useState<boolean>(() => meEppItemCount > 0);
  const [itemFilter, setItemFilter] = useState<string>("");
  const [selectedNumbers, setSelectedNumbers] = useState<number[]>([]);
  const [unitPrices, setUnitPrices] = useState<Record<number, ItemUnitPrices>>(
    {},
  );
  const [taxRate, setTaxRate] = useState<number>(
    existingDecision?.simulation?.tax_rate_pct ?? workspaceTaxRatePct ?? 6,
  );
  const [freight, setFreight] = useState<number>(
    existingDecision?.simulation?.freight_total ?? 0,
  );
  const [expandedRules, setExpandedRules] = useState<Record<string, boolean>>(
    {},
  );

  const userEditedRef = useRef(false);
  const hydratedKeyRef = useRef<string>("");
  const meEppToggleInitRef = useRef<string>("");

  // Reset local refs when changing tenderId
  useEffect(() => {
    userEditedRef.current = false;
    hydratedKeyRef.current = "";
    meEppToggleInitRef.current = "";
    setItemFilter("");
    setExpandedRules({});
  }, [tenderId]);

  // Default toggle "Só exclusivos ME/EPP" active if meEppItemCount > 0
  useEffect(() => {
    if (items.length === 0) return;
    const key = `${tenderId}:${items.length}:${meEppItemCount}`;
    if (meEppToggleInitRef.current !== key && !userEditedRef.current) {
      meEppToggleInitRef.current = key;
      setOnlyMeEpp(meEppItemCount > 0);
    }
  }, [tenderId, items.length, meEppItemCount]);

  // Smart initialization & Postgres hydration
  useEffect(() => {
    const decisionSig = existingDecision?.updated_at ?? "none";
    const key = `${tenderId}:${items.length}:${decisionSig}`;
    if (hydratedKeyRef.current === key || userEditedRef.current) return;
    hydratedKeyRef.current = key;

    const savedSim = existingDecision?.simulation;
    const savedByNum = new Map<number, DecisionSimulationItem>();
    for (const si of savedSim?.items ?? []) {
      savedByNum.set(si.numero_item, si);
    }

    const nextPrices: Record<number, ItemUnitPrices> = {};
    for (const item of items) {
      const qty = Math.max(1, Number(item.quantidade) || 0);
      const unitCeiling = getItemUnitCeiling(item);
      const ref = refsByItem.get(item.numero_item);
      const saved = savedByNum.get(item.numero_item);

      const defaultBidUnit =
        ref && ref.median > 0 && (unitCeiling <= 0 || ref.median < unitCeiling)
          ? round2(ref.median)
          : round2(unitCeiling * 0.9);

      if (saved) {
        const savedQty = Math.max(1, Number(saved.quantidade) || qty);
        nextPrices[item.numero_item] = {
          costUnit: saved.cost_total > 0 ? round2(saved.cost_total / savedQty) : 0,
          bidUnit:
            saved.bid_total > 0
              ? round2(saved.bid_total / savedQty)
              : defaultBidUnit,
        };
      } else {
        // Inicia custo vazio (0) quando não há custo salvo no Postgres
        nextPrices[item.numero_item] = {
          costUnit: 0,
          bidUnit: defaultBidUnit,
        };
      }
    }
    setUnitPrices(nextPrices);

    setTaxRate(savedSim?.tax_rate_pct ?? workspaceTaxRatePct ?? 6);
    setFreight(savedSim?.freight_total ?? 0);

    if (savedSim?.selected_item_numbers && savedSim.selected_item_numbers.length > 0) {
      const validSet = new Set(items.map((i) => i.numero_item));
      const restored = savedSim.selected_item_numbers.filter((num) =>
        validSet.size === 0 ? true : validSet.has(num),
      );
      setSelectedNumbers(restored);
    } else if (savedSim?.items && savedSim.items.length > 0) {
      setSelectedNumbers(savedSim.items.map((i) => i.numero_item));
    } else if (items.length > 0) {
      const pool = meEppItemCount > 0 ? items.filter(isItemMeEpp) : items;
      setSelectedNumbers(pool.slice(0, 2).map((i) => i.numero_item));
    } else {
      setSelectedNumbers([]);
    }
  }, [
    tenderId,
    items,
    meEppItemCount,
    refsByItem,
    existingDecision,
    workspaceTaxRatePct,
  ]);

  const filteredItems = useMemo(() => {
    const q = itemFilter.trim().toLowerCase();
    return items.filter((item) => {
      if (onlyMeEpp && !isItemMeEpp(item)) return false;
      if (!q) return true;
      const itemCode = String(item.numero_item);
      return (
        item.descricao.toLowerCase().includes(q) ||
        itemCode.includes(q) ||
        (item.codigo_catmat || "").toLowerCase().includes(q)
      );
    });
  }, [items, onlyMeEpp, itemFilter]);

  const selectedSet = useMemo(
    () => new Set(selectedNumbers),
    [selectedNumbers],
  );

  const selectedItems = useMemo(
    () => items.filter((item) => selectedSet.has(item.numero_item)),
    [items, selectedSet],
  );

  const toggleItemSelection = (numeroItem: number) => {
    userEditedRef.current = true;
    setSelectedNumbers((prev) =>
      prev.includes(numeroItem)
        ? prev.filter((n) => n !== numeroItem)
        : [...prev, numeroItem],
    );
  };

  const handleUpdateUnitPrice = (
    numeroItem: number,
    field: "costUnit" | "bidUnit",
    value: number,
  ) => {
    userEditedRef.current = true;
    setUnitPrices((prev) => {
      const current = prev[numeroItem] ?? { costUnit: 0, bidUnit: 0 };
      return {
        ...prev,
        [numeroItem]: {
          ...current,
          [field]: value,
        },
      };
    });
  };

  // Exact financial math on selected items
  const calc = useMemo(() => {
    let totalCeiling = 0;
    let totalBid = 0;
    let totalProductsCost = 0;
    let anyCostMissing = false;

    const rows = selectedItems.map((item) => {
      const qty = Math.max(1, Number(item.quantidade) || 0);
      const unitCeiling = getItemUnitCeiling(item);
      const ceilingTotal = getItemTotalCeiling(item);
      const price = unitPrices[item.numero_item] ?? { costUnit: 0, bidUnit: 0 };
      const costUnit = price.costUnit || 0;
      const bidUnit = price.bidUnit || 0;
      const itemBid = round2(bidUnit * qty);
      const itemProductsCost = round2(costUnit * qty);

      if (costUnit <= 0) {
        anyCostMissing = true;
      }

      totalCeiling += ceilingTotal;
      totalBid += itemBid;
      totalProductsCost += itemProductsCost;

      return {
        item,
        qty,
        unitCeiling,
        ceilingTotal,
        costUnit,
        bidUnit,
        itemBid,
        itemProductsCost,
      };
    });

    totalCeiling = round2(totalCeiling);
    totalBid = round2(totalBid);
    totalProductsCost = round2(totalProductsCost);

    const safeTaxRate = Math.max(0, Math.min(99.9, taxRate || 0));
    const safeFreight = Math.max(0, freight || 0);
    const taxAmount = round2(totalBid * (safeTaxRate / 100));
    const realTotalCost = round2(totalProductsCost + taxAmount + safeFreight);
    const breakEvenTotal =
      safeTaxRate < 100
        ? round2((totalProductsCost + safeFreight) / (1 - safeTaxRate / 100))
        : round2(totalProductsCost + safeFreight);
    const netProfit = round2(totalBid - realTotalCost);
    const netMarginPct = totalBid > 0 ? (netProfit / totalBid) * 100 : 0;
    const discountVsCeilingPct =
      totalCeiling > 0 ? ((totalCeiling - totalBid) / totalCeiling) * 100 : 0;
    const aboveCeiling = totalCeiling > 0 && totalBid > totalCeiling;

    const rowsWithProfit = rows.map((r) => {
      const itemFreightShare =
        totalBid > 0 ? (r.itemBid / totalBid) * safeFreight : 0;
      const itemTax = r.itemBid * (safeTaxRate / 100);
      const itemNetProfit = round2(
        r.itemBid - r.itemProductsCost - itemTax - itemFreightShare,
      );
      const itemMarginPct =
        r.itemBid > 0 ? (itemNetProfit / r.itemBid) * 100 : 0;

      return {
        ...r,
        itemNetProfit,
        itemMarginPct,
      };
    });

    return {
      rows: rowsWithProfit,
      totalCeiling,
      totalBid,
      totalProductsCost,
      taxAmount,
      realTotalCost,
      breakEvenTotal,
      netProfit,
      netMarginPct,
      discountVsCeilingPct,
      aboveCeiling,
      anyCostMissing,
      safeTaxRate,
      safeFreight,
    };
  }, [selectedItems, unitPrices, taxRate, freight]);

  // Top badges metadata
  const headerMeEppCount =
    meEppItemCount > 0 ? meEppItemCount : (tender.me_epp_exclusivo_itens ?? 0);
  const disputaBadge = formatDisputaBadge(
    audit?.structured?.disputa_tipo,
    tender.disputa_tipo,
  );
  const prazoEntregaDias =
    audit?.structured?.prazo_entrega_dias ?? tender.prazo_entrega_dias;
  const entregaBadge =
    prazoEntregaDias != null
      ? `Entrega: ${prazoEntregaDias} ${prazoEntregaDias === 1 ? "dia útil" : "dias úteis"}`
      : "Entrega: conferir no edital";

  const fiscalNota =
    fiscal?.capag_nota?.trim() ||
    (fiscal ? String(Math.round(fiscal.score)) : null);
  const pagamentoDias = audit?.structured?.prazo_pagamento_dias;
  const pagadorBadge = fiscalNota
    ? pagamentoDias != null
      ? `Órgão pagador: Nota ${fiscalNota} · ${pagamentoDias}d`
      : paymentExec
        ? `Órgão pagador: Nota ${fiscalNota} · ${Math.round(paymentExec.pct_pago_sobre_liquidado)}% pago`
        : `Órgão pagador: Nota ${fiscalNota}`
    : pagamentoDias != null
      ? `Pagamento: ${pagamentoDias}d`
      : "Órgão pagador: Sem nota CAPAG";

  const pncpUrl =
    (audit?.source_url && /^https?:\/\//i.test(audit.source_url.trim())
      ? audit.source_url.trim()
      : null) || buildPNCPUrl(tenderId);
  const safeSourceUrl =
    audit?.source_url && /^https?:\/\//i.test(audit.source_url.trim())
      ? audit.source_url.trim()
      : null;

  // Checklist for right card & persistence
  const prePregaoChecks = useMemo(() => {
    const base = buildDefaultChecklist(dossier, audit);
    const marcaRegra = audit?.structured?.marca_regra?.trim();
    if (marcaRegra && base.length < 3) {
      return [
        ...base,
        {
          id: "conferir-marca",
          title: "Conferir regra de marca / similaridade",
          detail: marcaRegra,
          source: "Revisão do edital · Marca",
          status: "pending" as const,
        },
      ].slice(0, 3);
    }
    return base.slice(0, 3);
  }, [dossier, audit]);

  // 2x2 rules cards in Block 03
  const ruleCards = useMemo(() => {
    const s = audit?.structured;
    const findings = audit?.findings;
    const fEntrega = findAuditFinding(findings, ["prazo_entrega"]);
    const fLocal = findAuditFinding(findings, ["local_entrega"]);
    const fAtestado = findAuditFinding(findings, ["atestado_tecnico"]);
    const fAmostra = findAuditFinding(findings, ["amostra"]);
    const fGarantia = findAuditFinding(findings, [
      "garantia_validade",
      "garantia",
    ]);
    const fPagamento = findAuditFinding(findings, ["prazo_pagamento"]);

    const entregaStr = formatEntregaSummary(
      s?.prazo_entrega_dias ?? tender.prazo_entrega_dias,
      s?.prazo_entrega_tipo,
    );
    const freteStr = formatFreteSummary(s?.frete_modalidade);
    const localStr = s?.local_entrega_endereco?.trim() || "";

    const entregaSnippet = fEntrega?.snippet || fLocal?.snippet;
    const entregaCitation =
      formatCitationLabel(fEntrega?.clause, fEntrega?.page) ||
      formatCitationLabel(fLocal?.clause, fLocal?.page);

    const amostraVal =
      s?.amostra_exigida === true
        ? "Exige amostra"
        : s?.amostra_exigida === false
          ? "Não exige amostra"
          : tender.amostra_exigida === true
            ? "Exige amostra"
            : tender.amostra_exigida === false
              ? "Não exige amostra"
              : fAmostra?.highlight?.trim() ||
                (audit ? "Não informado no edital" : "Audite o PDF para confirmar");

    const marcaVal = s?.marca_regra?.trim();
    const garantiaVal =
      s?.garantia_meses != null
        ? `Garantia de ${s.garantia_meses} ${s.garantia_meses === 1 ? "mês" : "meses"}`
        : s?.validade_produto?.trim()
          ? `Validade: ${s.validade_produto.trim()}`
          : null;

    const atestadoVal =
      s?.atestado_tecnico_exigido === true
        ? "Exige atestado de capacidade técnica"
        : s?.atestado_tecnico_exigido === false
          ? "Sem exigência de atestado técnico"
          : fAtestado?.highlight?.trim() ||
            (audit ? "Sem trava adicional localizada" : "Audite o PDF para confirmar");

    const docBullets = [
      ...(s?.habilitacao_resumo ?? []).slice(0, 2),
      ...(s?.alertas_criticos ?? []).slice(0, 1),
    ].filter(Boolean);

    const pagHeadline =
      s?.prazo_pagamento_dias != null
        ? `Pagamento em ${s.prazo_pagamento_dias} dias`
        : s?.pagamento_condicao?.trim() ||
          fPagamento?.highlight?.trim() ||
          (fiscalNota
            ? `Nota fiscal do órgão: ${fiscalNota}`
            : audit
              ? "Prazo não informado no edital"
              : "Audite o PDF para confirmar");

    const pagDetails: string[] = [];
    if (s?.prazo_pagamento_dias != null && s?.pagamento_condicao?.trim()) {
      pagDetails.push(s.pagamento_condicao.trim());
    }
    if (fiscal) {
      pagDetails.push(
        `CAPAG ${fiscal.capag_nota || "—"} (Score ${Math.round(fiscal.score)}/100 · ${fiscal.faixa_risco})`,
      );
    }
    if (paymentExec) {
      pagDetails.push(
        `Execução orçamentária: ${Math.round(paymentExec.pct_pago_sobre_liquidado)}% pago (${paymentExec.status_label})`,
      );
    }

    return [
      {
        key: "entrega_frete",
        title: "ENTREGA E FRETE",
        status:
          fEntrega?.risk_level === "attention" ||
          (prazoEntregaDias != null && prazoEntregaDias <= 7)
            ? ("attention" as const)
            : entregaStr || freteStr
              ? ("ok" as const)
              : ("unknown" as const),
        summary:
          [entregaStr, freteStr].filter(Boolean).join(" · ") ||
          fEntrega?.highlight?.trim() ||
          fLocal?.highlight?.trim() ||
          (audit ? "Não localizado automaticamente" : "Audite o PDF para confirmar"),
        detail: localStr || fLocal?.highlight?.trim() || undefined,
        citation: entregaCitation,
        snippet: entregaSnippet,
      },
      {
        key: "documentos_pme",
        title: "DOCUMENTOS QUE TRAVAM PME",
        status:
          s?.atestado_tecnico_exigido === true ||
          fAtestado?.risk_level === "attention"
            ? ("attention" as const)
            : s?.atestado_tecnico_exigido === false
              ? ("ok" as const)
              : ("unknown" as const),
        summary: atestadoVal,
        detail:
          docBullets.length > 0
            ? docBullets.join(" · ")
            : fAtestado?.highlight?.trim() &&
                fAtestado.highlight.trim() !== atestadoVal
              ? fAtestado.highlight.trim()
              : undefined,
        citation: formatCitationLabel(fAtestado?.clause, fAtestado?.page),
        snippet: fAtestado?.snippet,
      },
      {
        key: "amostra_marca",
        title: "AMOSTRA E MARCA",
        status:
          s?.amostra_exigida === true || tender.amostra_exigida === true
            ? ("attention" as const)
            : s?.amostra_exigida === false || tender.amostra_exigida === false
              ? ("ok" as const)
              : ("unknown" as const),
        summary: amostraVal,
        detail: [marcaVal, garantiaVal].filter(Boolean).join(" · ") || undefined,
        citation:
          formatCitationLabel(fAmostra?.clause, fAmostra?.page) ||
          formatCitationLabel(fGarantia?.clause, fGarantia?.page),
        snippet: fAmostra?.snippet || fGarantia?.snippet,
      },
      {
        key: "pagamento_orgao",
        title: "PAGAMENTO E ÓRGÃO",
        status:
          fPagamento?.risk_level === "attention"
            ? ("attention" as const)
            : s?.prazo_pagamento_dias != null || fiscal
              ? ("ok" as const)
              : ("unknown" as const),
        summary: pagHeadline,
        detail: pagDetails.join(" · ") || undefined,
        citation: formatCitationLabel(fPagamento?.clause, fPagamento?.page),
        snippet: fPagamento?.snippet,
      },
    ];
  }, [audit, tender, prazoEntregaDias, fiscal, fiscalNota, paymentExec]);

  const handleSave = (status: DecisionStatus) => {
    if (!canEdit || isSavingDecision) return;

    const simItems: DecisionSimulationItem[] = calc.rows.map((r) => ({
      numero_item: r.item.numero_item,
      descricao: r.item.descricao,
      quantidade: r.qty,
      estimated_total: r.ceilingTotal,
      p50_total: (() => {
        const ref = refsByItem.get(r.item.numero_item);
        return ref && ref.median > 0 ? round2(ref.median * r.qty) : null;
      })(),
      cost_total: r.itemProductsCost,
      bid_total: r.itemBid,
    }));

    const simulation: DecisionSimulationPayload = {
      estimated_total: calc.totalCeiling,
      cost_total: calc.realTotalCost,
      bid_total: calc.totalBid,
      margin_pct: round2(calc.netMarginPct),
      tax_rate_pct: calc.safeTaxRate,
      freight_total: calc.safeFreight,
      break_even_total: calc.breakEvenTotal,
      selected_item_numbers: calc.rows.map((r) => r.item.numero_item),
      items: simItems,
    };

    const checklist =
      existingDecision?.checklist && existingDecision.checklist.length > 0
        ? existingDecision.checklist
        : prePregaoChecks;

    onSaveDecision({
      status,
      targetBidValue: calc.totalBid,
      simulation,
      checklist,
    });
  };

  const selectedCount = calc.rows.length;

  return (
    <>
      <div className="space-y-8 pb-28">
        {/* Topo */}
        <header className="space-y-4 border-b border-[#CECECE] pb-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline"
            >
              <ArrowLeft size={14} strokeWidth={1.75} />
              <span>Voltar às oportunidades</span>
            </Link>

            <div className="flex flex-wrap items-center gap-3">
              {pncpUrl ? (
                <a
                  href={pncpUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 font-mono-num text-[12px] font-semibold text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C]"
                >
                  <span>PNCP {tenderId}</span>
                  <ExternalLink size={12} strokeWidth={1.75} />
                </a>
              ) : (
                <span className="font-mono-num text-[12px] font-semibold text-[#1A65A6] underline underline-offset-4">
                  PNCP {tenderId}
                </span>
              )}
              <span className="inline-flex items-center bg-[#FFF7BF] px-2.5 py-1 font-mono-num text-[12px] font-semibold text-[#625100]">
                Publicação: {formatDateBR(tender.data_publicacao)}
              </span>
            </div>
          </div>

          <h1 className="text-[26px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[34px]">
            {audit?.structured?.objeto_resumido?.trim() || tender.objeto_compra}
          </h1>

          <p className="text-[14px] text-[#484949]">
            {tender.orgao_razao_social} · {ufLabel} |{" "}
            {tender.modalidade_nome || "Compra pública"} | Você pode disputar apenas os itens que escolher
          </p>

          {/* Faixa de 4 selos diretos */}
          <div className="flex flex-wrap items-center gap-2 pt-1">
            {headerMeEppCount > 0 ? (
              <span className="inline-flex items-center bg-[#CCE2D8] px-2.5 py-1 text-[12px] font-semibold text-[#005A30]">
                {headerMeEppCount}{" "}
                {headerMeEppCount === 1
                  ? "item exclusivo ME/EPP"
                  : "itens exclusivos ME/EPP"}
              </span>
            ) : (
              <span className="inline-flex items-center bg-[#BBD4EA] px-2.5 py-1 text-[12px] font-semibold text-[#0B0C0C]">
                {tender.has_me_epp_benefit ||
                (tender.valor_total_estimado > 0 &&
                  tender.valor_total_estimado <= 80_000)
                  ? "Exclusivo ME/EPP"
                  : "Itens abertos à disputa"}
              </span>
            )}

            <span className="inline-flex items-center border border-[#CECECE] bg-[#F3F3F3] px-2.5 py-1 text-[12px] font-semibold text-[#0B0C0C]">
              {disputaBadge}
            </span>

            <span className="inline-flex items-center border border-[#CECECE] bg-[#F3F3F3] px-2.5 py-1 text-[12px] font-semibold text-[#0B0C0C]">
              {entregaBadge}
            </span>

            <span className="inline-flex items-center border border-[#8EB8DC] bg-[#F4F8FB] px-2.5 py-1 text-[12px] font-semibold text-[#1A65A6]">
              {pagadorBadge}
            </span>
          </div>
        </header>

        {/* Layout 2 colunas */}
        <div className="grid grid-cols-1 gap-8 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="space-y-10 lg:col-span-8">
            {/* Bloco 01 */}
            <section className="space-y-4">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                  01. Escolha os itens que você consegue fornecer
                </h2>
                {items.length > 0 ? (
                  <span className="font-mono-num text-[12px] font-medium text-[#505A5F]">
                    {selectedCount} de {items.length} marcados
                  </span>
                ) : null}
              </div>

              {/* Controles de filtro */}
              {items.length > 0 ? (
                <div className="flex flex-wrap items-center gap-3">
                  <button
                    type="button"
                    disabled={meEppItemCount === 0}
                    aria-pressed={onlyMeEpp}
                    onClick={() => {
                      userEditedRef.current = true;
                      setOnlyMeEpp((v) => !v);
                    }}
                    className={cn(
                      "inline-flex items-center gap-2 border px-3.5 py-2 text-[13px] transition-colors",
                      meEppItemCount === 0
                        ? "cursor-not-allowed border-[#CECECE] bg-[#F3F3F3] text-[#505A5F] opacity-60"
                        : onlyMeEpp
                          ? "cursor-pointer border-[#1D70B8] bg-[#1D70B8] font-semibold text-white"
                          : "cursor-pointer border-[#CECECE] bg-[#F3F3F3] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]",
                    )}
                  >
                    <span>Só exclusivos ME/EPP ({meEppItemCount})</span>
                  </button>

                  <div className="relative min-w-[240px] flex-1">
                    <Search
                      size={15}
                      strokeWidth={1.75}
                      className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[#505A5F]"
                    />
                    <input
                      type="text"
                      value={itemFilter}
                      onChange={(e) => setItemFilter(e.target.value)}
                      placeholder="Filtrar item (ex: papel, caneta, pasta)"
                      aria-label="Filtrar item"
                      className="w-full border border-[#0B0C0C] bg-white py-2 pl-9 pr-8 text-[13px] text-[#0B0C0C] placeholder:text-[#505A5F] focus:outline-none focus:ring-2 focus:ring-[#1D70B8]/25"
                    />
                    {itemFilter ? (
                      <button
                        type="button"
                        onClick={() => setItemFilter("")}
                        aria-label="Limpar filtro de item"
                        className="absolute right-2.5 top-1/2 -translate-y-1/2 text-[#505A5F] hover:text-[#0B0C0C] cursor-pointer"
                      >
                        <X size={14} strokeWidth={1.75} />
                      </button>
                    ) : null}
                  </div>
                </div>
              ) : null}

              {/* Lista ou estado vazio */}
              {items.length === 0 ? (
                <div className="border border-[#8EB8DC] bg-[#F4F8FB] p-5 space-y-3">
                  <p className="text-[14px] font-medium text-[#0B0C0C]">
                    Os itens detalhados deste edital ainda não foram extraídos para seleção individual.
                  </p>
                  {auditError ? (
                    <div className="flex items-center gap-2 border-l-4 border-[#9E1C28] bg-[#FADBD8]/70 px-3 py-2 text-[13px] text-[#9E1C28]">
                      <AlertTriangle size={14} strokeWidth={1.75} />
                      <span>{auditError}</span>
                    </div>
                  ) : null}
                  {auditLoading ? (
                    <div className="flex items-center gap-2 text-[13px] font-medium text-[#1A65A6]">
                      <Loader2 size={15} className="animate-spin" />
                      <span>Auditando PDF do edital e extraindo itens...</span>
                    </div>
                  ) : (
                    <button
                      type="button"
                      onClick={() => onRunAudit(Boolean(audit))}
                      className="inline-flex items-center gap-2 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
                    >
                      <FileSearch size={14} strokeWidth={1.75} className="text-[#1A65A6]" />
                      <span>
                        {audit
                          ? "Reprocessar PDF e extrair itens"
                          : "Auditar PDF e extrair itens"}
                      </span>
                    </button>
                  )}
                </div>
              ) : filteredItems.length === 0 ? (
                <div className="border border-[#CECECE] bg-white p-5 space-y-2.5">
                  <p className="text-[14px] text-[#484949]">
                    Nenhum item corresponde ao filtro atual.
                  </p>
                  <button
                    type="button"
                    onClick={() => {
                      userEditedRef.current = true;
                      setOnlyMeEpp(false);
                      setItemFilter("");
                    }}
                    className="border border-[#0B0C0C] bg-white px-3 py-1.5 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
                  >
                    Mostrar todos os itens ({items.length})
                  </button>
                </div>
              ) : (
                <div className="space-y-3">
                  {filteredItems.map((item) => {
                    const checked = selectedSet.has(item.numero_item);
                    const qty = Math.max(1, Number(item.quantidade) || 0);
                    const unitCeiling = getItemUnitCeiling(item);
                    const subtotalCeiling = getItemTotalCeiling(item);
                    const ref = refsByItem.get(item.numero_item);
                    const itemCode = String(item.numero_item).padStart(2, "0");
                    const wholesaleUrl = buildWholesaleSearchUrl(item.descricao);
                    const isMeEpp = isItemMeEpp(item);

                    return (
                      <div
                        key={item.item_key || item.numero_item}
                        onClick={() => toggleItemSelection(item.numero_item)}
                        className={cn(
                          "cursor-pointer border p-4 transition-colors",
                          checked
                            ? "border-[#1D70B8] bg-[#F4F8FB]/40 ring-1 ring-inset ring-[#1D70B8]"
                            : "border-[#CECECE] bg-white hover:border-[#0B0C0C]",
                        )}
                      >
                        <div className="flex items-start gap-3.5">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleItemSelection(item.numero_item)}
                            onClick={(e) => e.stopPropagation()}
                            aria-label={`Selecionar item ${itemCode}`}
                            className="mt-1 h-4 w-4 shrink-0 accent-[#1D70B8] cursor-pointer"
                          />

                          <div className="min-w-0 flex-1 space-y-3">
                            <div className="flex flex-wrap items-start justify-between gap-2">
                              <div>
                                <div className="flex flex-wrap items-center gap-2">
                                  <span className="font-mono-num text-[12px] font-bold uppercase tracking-wide text-[#1A65A6]">
                                    ITEM {itemCode}
                                  </span>
                                  {isMeEpp ? (
                                    <span className="inline-flex items-center bg-[#CCE2D8] px-2 py-0.5 text-[11px] font-semibold text-[#005A30]">
                                      {(item.is_cota_reservada ?? 0) > 0
                                        ? "Cota ME/EPP"
                                        : "Exclusivo ME/EPP"}
                                    </span>
                                  ) : null}
                                </div>
                                <p className="mt-1 text-[15px] font-semibold leading-snug text-[#0B0C0C]">
                                  {item.descricao}
                                </p>
                              </div>
                            </div>

                            {/* 4 métricas */}
                            <div className="grid grid-cols-2 gap-3 border-t border-[#CECECE]/70 pt-3 sm:grid-cols-4">
                              <div>
                                <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                                  QTD.
                                </div>
                                <div className="mt-0.5 font-mono-num text-[13px] font-semibold text-[#0B0C0C]">
                                  {formatInteger(qty)} {item.unidade_medida || "UN"}
                                </div>
                              </div>

                              <div>
                                <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                                  TETO UNIT.
                                </div>
                                <div className="mt-0.5 font-mono-num text-[13px] font-semibold text-[#0B0C0C]">
                                  {unitCeiling > 0 ? formatBRL(unitCeiling) : "—"}
                                </div>
                              </div>

                              <div>
                                <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                                  SUBTOTAL TETO
                                </div>
                                <div className="mt-0.5 font-mono-num text-[13px] font-semibold text-[#0B0C0C]">
                                  {subtotalCeiling > 0
                                    ? formatBRL(subtotalCeiling)
                                    : "—"}
                                </div>
                              </div>

                              <div>
                                <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                                  REF. PNCP (P50 {ufLabel})
                                </div>
                                <div className="mt-0.5 font-mono-num text-[13px] font-medium text-[#484949]">
                                  {ref && ref.median > 0
                                    ? `${formatBRL(ref.median)} (n=${formatInteger(ref.sample_count)})`
                                    : `Sem histórico no ${ufLabel}`}
                                </div>
                              </div>
                            </div>

                            <div>
                              <a
                                href={wholesaleUrl}
                                target="_blank"
                                rel="noreferrer"
                                onClick={(e) => e.stopPropagation()}
                                className="inline-flex items-center gap-1 text-[13px] font-medium text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C]"
                              >
                                <span>Pesquisar custo no atacado ↗</span>
                              </a>
                            </div>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>

            {/* Bloco 02 */}
            <section className="space-y-4">
              <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                02. Conta real dos {selectedCount}{" "}
                {selectedCount === 1 ? "item selecionado" : "itens selecionados"}
              </h2>

              {/* Parâmetros editáveis */}
              <div className="flex flex-wrap items-center gap-6 border border-[#CECECE] bg-[#F3F3F3]/60 p-4">
                <label className="flex items-center gap-2 text-[13px] font-medium text-[#0B0C0C]">
                  <span>Imposto (Simples Nacional):</span>
                  <span className="inline-flex items-center gap-1">
                    <NumericInput
                      value={taxRate}
                      ariaLabel="Alíquota do Simples Nacional (%)"
                      className="w-20"
                      onCommit={(val) => {
                        userEditedRef.current = true;
                        setTaxRate(Math.min(99.9, Math.max(0, val)));
                      }}
                    />
                    <span className="font-mono-num text-[13px] font-semibold text-[#484949]">
                      %
                    </span>
                  </span>
                </label>

                <label className="flex items-center gap-2 text-[13px] font-medium text-[#0B0C0C]">
                  <span>
                    Frete estimado para {tender.municipio_nome || ufLabel}:
                  </span>
                  <span className="inline-flex items-center gap-1.5">
                    <span className="font-mono-num text-[13px] font-semibold text-[#484949]">
                      R$
                    </span>
                    <NumericInput
                      value={freight}
                      ariaLabel="Frete estimado em reais"
                      className="w-28"
                      onCommit={(val) => {
                        userEditedRef.current = true;
                        setFreight(Math.max(0, val));
                      }}
                    />
                  </span>
                </label>
              </div>

              {calc.rows.length === 0 ? (
                <div className="border border-[#CECECE] bg-white p-5 text-[14px] text-[#484949]">
                  Marque pelo menos 1 item acima para simular seu custo real, preço mínimo e lucro líquido.
                </div>
              ) : (
                <>
                  <div className="overflow-x-auto border border-[#CECECE] bg-white">
                    <table className="w-full border-collapse text-left">
                      <thead>
                        <tr className="border-b border-[#CECECE] bg-[#F3F3F3]">
                          <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                            ITEM
                          </th>
                          <th className="px-3 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                            QTD
                          </th>
                          <th className="px-3 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                            TETO UNIT.
                          </th>
                          <th className="px-3 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                            SEU CUSTO UNIT.
                          </th>
                          <th className="px-3 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                            SEU LANCE UNIT.
                          </th>
                          <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                            LUCRO LÍQUIDO
                          </th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-[#CECECE]">
                        {calc.rows.map((r) => {
                          const itemCode = String(r.item.numero_item).padStart(
                            2,
                            "0",
                          );
                          const costMissing = r.costUnit <= 0;
                          const profitPositive = r.itemNetProfit >= 0;

                          return (
                            <tr
                              key={r.item.numero_item}
                              className="bg-white align-middle"
                            >
                              <td className="px-4 py-3.5 align-top">
                                <div className="font-mono-num text-[11px] font-bold uppercase tracking-wide text-[#1A65A6]">
                                  ITEM {itemCode}
                                </div>
                                <div
                                  className="mt-0.5 line-clamp-2 max-w-[230px] text-[13px] font-medium leading-snug text-[#0B0C0C]"
                                  title={r.item.descricao}
                                >
                                  {r.item.descricao}
                                </div>
                              </td>

                              <td className="px-3 py-3.5 text-right font-mono-num text-[13px] text-[#0B0C0C] whitespace-nowrap">
                                {formatInteger(r.qty)}
                              </td>

                              <td className="px-3 py-3.5 text-right font-mono-num text-[13px] text-[#484949] whitespace-nowrap">
                                {r.unitCeiling > 0
                                  ? formatBRL(r.unitCeiling)
                                  : "—"}
                              </td>

                              <td className="px-3 py-3.5 text-right whitespace-nowrap">
                                <NumericInput
                                  value={r.costUnit}
                                  allowEmptyZero
                                  placeholder="0,00"
                                  ariaLabel={`Seu custo unitário para o item ${itemCode}`}
                                  className="w-28"
                                  onCommit={(val) =>
                                    handleUpdateUnitPrice(
                                      r.item.numero_item,
                                      "costUnit",
                                      val,
                                    )
                                  }
                                />
                              </td>

                              <td className="px-3 py-3.5 text-right whitespace-nowrap">
                                <NumericInput
                                  value={r.bidUnit}
                                  ariaLabel={`Seu lance unitário para o item ${itemCode}`}
                                  className="w-28"
                                  onCommit={(val) =>
                                    handleUpdateUnitPrice(
                                      r.item.numero_item,
                                      "bidUnit",
                                      val,
                                    )
                                  }
                                />
                              </td>

                              <td className="px-4 py-3.5 text-right font-mono-num whitespace-nowrap">
                                {costMissing ? (
                                  <span className="text-[12px] font-medium text-[#625100]">
                                    Informe seu custo
                                  </span>
                                ) : (
                                  <div>
                                    <div
                                      className={cn(
                                        "text-[13px] font-bold",
                                        profitPositive
                                          ? "text-[#005A30]"
                                          : "text-[#9E1C28]",
                                      )}
                                    >
                                      {formatBRL(r.itemNetProfit)}
                                    </div>
                                    <div className="text-[11px] text-[#505A5F]">
                                      {formatPctBR(r.itemMarginPct)}
                                    </div>
                                  </div>
                                )}
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>

                  {/* Caixa azul resumo */}
                  <div className="border border-[#8EB8DC] bg-[#F4F8FB] p-5">
                    <div className="grid grid-cols-1 gap-5 sm:grid-cols-3">
                      <div>
                        <div className="text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                          CUSTO REAL TOTAL
                        </div>
                        <div className="mt-1.5 font-mono-num text-[20px] font-bold text-[#0B0C0C]">
                          {formatBRL(calc.realTotalCost)}
                        </div>
                        <div className="mt-1 text-[12px] text-[#484949]">
                          Produtos {formatBRL(calc.totalProductsCost)} + Imposto{" "}
                          {formatBRL(calc.taxAmount)} + Frete{" "}
                          {formatBRL(calc.safeFreight)}
                        </div>
                      </div>

                      <div>
                        <div className="text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                          PREÇO MÍNIMO NO PREGÃO (0% de lucro · não baixe disso)
                        </div>
                        <div className="mt-1.5 font-mono-num text-[20px] font-bold text-[#0B0C0C]">
                          {formatBRL(calc.breakEvenTotal)}
                        </div>
                        <div className="mt-1 text-[12px] text-[#484949]">
                          Cobre produtos, frete e {formatPctBR(calc.safeTaxRate)} de imposto.
                        </div>
                      </div>

                      <div>
                        <div className="text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                          LUCRO LÍQUIDO ESTIMADO
                        </div>
                        <div
                          className={cn(
                            "mt-1.5 font-mono-num text-[20px] font-bold",
                            calc.netProfit >= 0
                              ? "text-[#005A30]"
                              : "text-[#9E1C28]",
                          )}
                        >
                          {formatBRL(calc.netProfit)}
                        </div>
                        <div className="mt-1 font-mono-num text-[12px] font-medium text-[#484949]">
                          {formatPctBR(calc.netMarginPct)} sobre o lance total
                          {calc.anyCostMissing ? " · informe os custos acima" : ""}
                        </div>
                      </div>
                    </div>
                  </div>

                  <p className="text-[12px] text-[#505A5F]">
                    O imposto incide sobre o lance. Para calcular o lucro por item, o frete foi dividido na proporção do valor de cada lance.
                  </p>
                </>
              )}
            </section>

            {/* Bloco 03 */}
            <section className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-[20px] font-bold tracking-tight text-[#0B0C0C]">
                  03. Regras de entrega, documentos e pagamento
                </h2>

                <div className="flex flex-wrap items-center gap-4">
                  {safeSourceUrl ? (
                    <a
                      href={safeSourceUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1 text-[12px] font-semibold text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C]"
                    >
                      <span>Abrir documento original</span>
                      <ExternalLink size={12} strokeWidth={1.75} />
                    </a>
                  ) : null}

                  <button
                    type="button"
                    disabled={auditLoading}
                    onClick={() => onRunAudit(Boolean(audit))}
                    className="inline-flex items-center gap-1.5 text-[12px] font-semibold text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C] disabled:opacity-50 cursor-pointer"
                  >
                    <RefreshCw
                      size={12}
                      strokeWidth={1.75}
                      className={auditLoading ? "animate-spin" : undefined}
                    />
                    <span>{audit ? "Reprocessar PDF" : "Auditar PDF"}</span>
                  </button>
                </div>
              </div>

              {auditLoading ? (
                <div className="flex items-center gap-2 border border-[#8EB8DC] bg-[#F4F8FB] px-4 py-3 text-[13px] font-medium text-[#1A65A6]">
                  <Loader2 size={14} className="animate-spin" />
                  <span>Lendo o PDF do edital no PNCP e extraindo cláusulas...</span>
                </div>
              ) : null}

              {auditError ? (
                <div className="border-l-4 border-[#9E1C28] bg-[#FADBD8]/70 px-4 py-3 text-[13px] text-[#9E1C28]">
                  {auditError}
                </div>
              ) : null}

              <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                {ruleCards.map((card) => {
                  const hasSnippet = Boolean(card.snippet && card.snippet.trim());
                  const isExpanded = Boolean(expandedRules[card.key]);
                  const linkLabel =
                    card.citation || (hasSnippet ? "Ver trecho no edital" : null);

                  return (
                    <article
                      key={card.key}
                      className="flex flex-col justify-between border border-[#CECECE] bg-white p-5"
                    >
                      <div>
                        <div className="flex items-center justify-between gap-2">
                          <h3 className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]">
                            {card.title}
                          </h3>
                          {card.status === "attention" ? (
                            <span className="bg-[#FFF7BF] px-2 py-0.5 text-[11px] font-semibold text-[#625100]">
                              Atenção
                            </span>
                          ) : card.status === "ok" ? (
                            <span className="bg-[#CCE2D8] px-2 py-0.5 text-[11px] font-semibold text-[#005A30]">
                              Conferido
                            </span>
                          ) : null}
                        </div>

                        <p className="mt-2 text-[15px] font-semibold leading-snug text-[#0B0C0C]">
                          {card.summary}
                        </p>

                        {card.detail ? (
                          <p className="mt-1.5 text-[13px] leading-relaxed text-[#484949]">
                            {card.detail}
                          </p>
                        ) : null}
                      </div>

                      {linkLabel ? (
                        <div className="mt-3 border-t border-[#CECECE]/70 pt-2.5">
                          {hasSnippet ? (
                            <>
                              <button
                                type="button"
                                onClick={() =>
                                  setExpandedRules((prev) => ({
                                    ...prev,
                                    [card.key]: !prev[card.key],
                                  }))
                                }
                                aria-expanded={isExpanded}
                                className="text-left text-[13px] font-medium text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C] cursor-pointer"
                              >
                                {linkLabel}
                              </button>
                              {isExpanded ? (
                                <blockquote className="mt-3 max-h-48 overflow-auto border-l-4 border-[#1D70B8] bg-[#F3F3F3] p-3 font-mono text-[12px] leading-relaxed text-[#0B0C0C] whitespace-pre-wrap break-words">
                                  {card.snippet}
                                </blockquote>
                              ) : null}
                            </>
                          ) : (
                            <span className="font-mono-num text-[12px] text-[#505A5F]">
                              {linkLabel}
                            </span>
                          )}
                        </div>
                      ) : null}
                    </article>
                  );
                })}
              </div>
            </section>
          </div>

          {/* Direita sticky */}
          <aside className="space-y-4 lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            {/* Card azul SEU PLANO DE DISPUTA */}
            <section className="border border-[#8EB8DC] bg-[#F4F8FB] p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                SEU PLANO DE DISPUTA
              </div>
              <div className="mt-1 font-mono-num text-[12px] font-bold uppercase tracking-wide text-[#0B0C0C]">
                {selectedCount}{" "}
                {selectedCount === 1
                  ? "ITEM SELECIONADO"
                  : "ITENS SELECIONADOS"}
              </div>

              <dl className="mt-4 divide-y divide-[#8EB8DC]/60 border-t border-[#8EB8DC]/60 text-[13px]">
                <div className="flex items-center justify-between gap-3 py-2.5">
                  <dt className="text-[#484949]">Teto dos seus itens</dt>
                  <dd className="font-mono-num font-semibold text-[#0B0C0C]">
                    {calc.totalCeiling > 0 ? formatBRL(calc.totalCeiling) : "—"}
                  </dd>
                </div>

                <div className="flex items-start justify-between gap-3 py-2.5">
                  <dt className="text-[#484949]">Seu Lance Total</dt>
                  <dd className="text-right">
                    <div className="font-mono-num font-bold text-[#0B0C0C]">
                      {formatBRL(calc.totalBid)}
                    </div>
                    {calc.totalCeiling > 0 ? (
                      <div
                        className={cn(
                          "font-mono-num text-[11px]",
                          calc.aboveCeiling
                            ? "font-semibold text-[#9E1C28]"
                            : "text-[#484949]",
                        )}
                      >
                        {calc.aboveCeiling
                          ? `${formatPctBR(Math.abs(calc.discountVsCeilingPct))} acima do teto`
                          : `${formatPctBR(calc.discountVsCeilingPct)} abaixo do teto`}
                      </div>
                    ) : null}
                  </dd>
                </div>

                <div className="flex items-center justify-between gap-3 py-2.5">
                  <dt className="text-[#484949]">Preço Mínimo (empate)</dt>
                  <dd className="font-mono-num font-semibold text-[#0B0C0C]">
                    {formatBRL(calc.breakEvenTotal)}
                  </dd>
                </div>
              </dl>

              <div className="mt-2 border-t border-[#8EB8DC] pt-3">
                <div className="text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                  Lucro Líquido Est.
                </div>
                <div
                  className={cn(
                    "mt-1 font-mono-num text-[28px] font-bold leading-none tracking-tight",
                    calc.netProfit >= 0 ? "text-[#005A30]" : "text-[#9E1C28]",
                  )}
                >
                  {formatBRL(calc.netProfit)}
                </div>
                <div className="mt-1.5 font-mono-num text-[12px] font-medium text-[#484949]">
                  {formatPctBR(calc.netMarginPct)} de margem líquida
                </div>
              </div>
            </section>

            {/* Card creme CONFERIR ANTES DO PREGÃO */}
            <section className="border border-[#CECECE] bg-[#FFFDF2] p-5">
              <div className="text-[12px] font-semibold uppercase tracking-wide text-[#625100]">
                CONFERIR ANTES DO PREGÃO
              </div>
              <ol className="mt-3 space-y-3 text-[13px] leading-snug">
                {prePregaoChecks.map((check, idx) => (
                  <li key={check.id} className="flex items-start gap-2.5">
                    <span className="font-mono-num text-[12px] font-bold text-[#625100]">
                      {String(idx + 1).padStart(2, "0")}
                    </span>
                    <div>
                      <div className="font-semibold text-[#0B0C0C]">
                        {check.title}
                      </div>
                      <div className="mt-0.5 text-[12px] text-[#484949]">
                        {check.detail}
                      </div>
                    </div>
                  </li>
                ))}
              </ol>
            </section>

            {/* Ações */}
            <div className="space-y-2.5">
              <button
                type="button"
                disabled={!canEdit || isSavingDecision || selectedCount === 0}
                onClick={() => handleSave("bidding")}
                className="flex w-full items-center justify-center gap-2 bg-[#00703C] px-4 py-3 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer"
              >
                <Check size={16} strokeWidth={2.25} />
                <span>
                  {isSavingDecision
                    ? "Salvando no Funil..."
                    : `Salvar ${selectedCount} ${selectedCount === 1 ? "item" : "itens"} no meu Funil`}
                </span>
              </button>

              <button
                type="button"
                disabled={!canEdit || isSavingDecision}
                onClick={() => handleSave("discarded")}
                className="flex w-full items-center justify-center border border-[#CECECE] bg-white px-4 py-2.5 text-[13px] font-semibold text-[#484949] transition-colors hover:border-[#0B0C0C] hover:text-[#0B0C0C] disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer"
              >
                Descartar este edital
              </button>

              {saveFeedback ? (
                <div
                  role="status"
                  className={cn(
                    "border-l-4 px-3.5 py-2.5 text-[13px]",
                    saveFeedback.type === "ok"
                      ? "border-[#00703C] bg-[#CCE2D8]/50 text-[#005A30]"
                      : "border-[#9E1C28] bg-[#FADBD8] text-[#9E1C28]",
                  )}
                >
                  <div className="font-semibold">{saveFeedback.text}</div>
                  {saveFeedback.type === "ok" ? (
                    <Link
                      href="/pipeline/"
                      className="mt-1 inline-block text-[12px] font-semibold text-[#1A65A6] underline underline-offset-4"
                    >
                      Abrir Meu Funil →
                    </Link>
                  ) : null}
                </div>
              ) : null}
            </div>
          </aside>
        </div>
      </div>

      {/* Rodapé fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-6xl items-center justify-between gap-4 px-6">
          <div className="min-w-0 font-mono-num text-[13px] text-[#0B0C0C]">
            <span className="font-semibold">
              {selectedCount}{" "}
              {selectedCount === 1 ? "item selecionado" : "itens selecionados"}
            </span>
            <span className="mx-2 text-[#505A5F]">·</span>
            <span>Lance total {formatBRL(calc.totalBid)}</span>
            <span className="mx-2 text-[#505A5F]">·</span>
            <span
              className={cn(
                "font-semibold",
                calc.netProfit >= 0 ? "text-[#005A30]" : "text-[#9E1C28]",
              )}
            >
              Lucro est. {formatBRL(calc.netProfit)} (
              {formatPctBR(calc.netMarginPct)})
            </span>
          </div>

          <div className="flex shrink-0 items-center gap-4">
            <Link
              href="/"
              className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline whitespace-nowrap"
            >
              <span>&lt; Voltar às oportunidades</span>
            </Link>

            <button
              type="button"
              disabled={!canEdit || isSavingDecision || selectedCount === 0}
              onClick={() => handleSave("bidding")}
              className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer whitespace-nowrap"
            >
              <span>
                {isSavingDecision ? "Salvando..." : "Salvar no meu Funil"}
              </span>
            </button>
          </div>
        </div>
      </footer>
    </>
  );
}
