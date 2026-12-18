"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  ArrowRight,
  RefreshCw,
  Search,
  X,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionStatus,
  type EditalAuditResult,
  type RegionalTenderRow,
  type TenderDecisionRecord,
  type TenderDossierResponse,
} from "@/lib/api";
import { formatBRL, formatDateBR } from "@/lib/format";
import { cn } from "@/lib/utils";

type FilterChip = "all" | "recommended" | "up_to_80k" | "me_epp";
type TriageVerdict = "GO" | "AVALIAR" | "NO-GO";

const PAGE_SIZE = 15;

function isUpTo80k(row: RegionalTenderRow): boolean {
  return row.valor_total_estimado > 0 && row.valor_total_estimado <= 80_000;
}

function hasMEEPP(row: RegionalTenderRow): boolean {
  return (
    Boolean(row.has_me_epp_benefit) ||
    (row.me_epp_exclusivo_itens ?? 0) > 0 ||
    (row.cota_reservada_itens ?? 0) > 0
  );
}

function classifyTenderTriage(
  row: RegionalTenderRow,
  enabledNiches: string[],
  cachedDossier?: TenderDossierResponse,
): TriageVerdict {
  if (cachedDossier?.decision?.verdict) {
    return cachedDossier.decision.verdict;
  }

  const mod = (row.modalidade_nome || "").toLowerCase();
  const isInex = mod.includes("inexigibilidade");
  const isDispensaOrPregao =
    mod.includes("pregão") || mod.includes("pregao") || mod.includes("dispensa");

  const nicheRestricted = enabledNiches.length > 0 && enabledNiches.length < 8;
  const nicheMatch =
    !nicheRestricted || !row.nicho || enabledNiches.includes(row.nicho);

  if (isInex || !nicheMatch) {
    return "NO-GO";
  }

  const meEppEligible = hasMEEPP(row) || isUpTo80k(row);
  if (
    !row.has_orcamento_sigiloso &&
    (meEppEligible ||
      (isDispensaOrPregao &&
        row.valor_total_estimado > 0 &&
        row.valor_total_estimado <= 250_000))
  ) {
    return "GO";
  }

  return "AVALIAR";
}

function recommendationBadge(
  verdict: TriageVerdict,
  savedDecision?: TenderDecisionRecord,
): { label: string; bg: string; text: string } {
  if (savedDecision) {
    const map: Record<DecisionStatus, { label: string; bg: string; text: string }> = {
      watching: { label: "● ACOMPANHANDO", bg: "bg-[#CCE2D8]", text: "text-[#005A30]" },
      bidding: { label: "● EM PROPOSTA", bg: "bg-[#CCE2D8]", text: "text-[#005A30]" },
      won: { label: "● GANHO", bg: "bg-[#CCE2D8]", text: "text-[#005A30]" },
      discarded: { label: "✕ DESCARTADO", bg: "bg-[#FADBD8]", text: "text-[#9E1C28]" },
    };
    return map[savedDecision.status];
  }

  switch (verdict) {
    case "GO":
      return { label: "● ENTRAR · GO", bg: "bg-[#CCE2D8]", text: "text-[#005A30]" };
    case "AVALIAR":
      return { label: "◐ AVALIAR", bg: "bg-[#FFF7BF]", text: "text-[#594D00]" };
    case "NO-GO":
      return { label: "✕ NO-GO", bg: "bg-[#FADBD8]", text: "text-[#9E1C28]" };
  }
}

function verdictHumanMeta(verdict: TriageVerdict): {
  label: string;
  colorClass: string;
} {
  switch (verdict) {
    case "GO":
      return { label: "Entrada recomendada", colorClass: "text-[#005A30]" };
    case "AVALIAR":
      return { label: "Avaliar com atenção", colorClass: "text-[#625100]" };
    case "NO-GO":
      return { label: "Não recomendado", colorClass: "text-[#9E1C28]" };
  }
}

export function RegionalRadar() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const searchInputRef = useRef<HTMLInputElement>(null);
  const { user } = useAuth();
  const { workspace, niches } = useWorkspace();

  const uf = (searchParams.get("uf") || workspace.uf || "PR").toUpperCase();
  const urlQuery = searchParams.get("q") || "";
  const rawChip = searchParams.get("chip");
  const chip: FilterChip =
    rawChip === "recommended" || rawChip === "up_to_80k" || rawChip === "me_epp"
      ? rawChip
      : "all";

  const effectiveIBGEs = useMemo(() => workspace.ibge_codes, [workspace.ibge_codes]);

  const effectiveNiches = useMemo(() => {
    if (workspace.enabled_niches.length > 0 && workspace.enabled_niches.length < 8) {
      return workspace.enabled_niches;
    }
    return [];
  }, [workspace.enabled_niches]);

  const nichesLabel = useMemo(() => {
    const enabled = workspace.enabled_niches;
    const totalCatalog = niches.length > 0 ? niches.length : 8;
    if (enabled.length === 0 || enabled.length >= totalCatalog) {
      return "TODOS OS NICHOS";
    }
    const labelMap = new Map<string, string>();
    for (const n of niches) {
      labelMap.set(n.slug, (n.short_label || n.label).toUpperCase());
    }
    const names = enabled.map((slug) =>
      (labelMap.get(slug) || slug.replace(/_/g, " ")).toUpperCase(),
    );
    if (names.length <= 2) return names.join(", ");
    return `${names.slice(0, 2).join(", ")} +${names.length - 2}`;
  }, [workspace.enabled_niches, niches]);

  const [searchDraft, setSearchDraft] = useState(urlQuery);
  const [selectedId, setSelectedId] = useState<string>("");
  const [visibleCount, setVisibleCount] = useState<number>(PAGE_SIZE);

  const updateParams = useCallback(
    (patch: Record<string, string>) => {
      const next = new URLSearchParams(searchParams.toString());
      for (const [k, v] of Object.entries(patch)) {
        if (!v || v === "all") {
          next.delete(k);
        } else {
          next.set(k, v);
        }
      }
      const qs = next.toString();
      router.replace(qs ? `/?${qs}` : "/", { scroll: false });
    },
    [router, searchParams],
  );

  useEffect(() => {
    setSearchDraft(urlQuery);
  }, [urlQuery]);

  useEffect(() => {
    if (searchDraft === urlQuery) return;
    const t = setTimeout(() => {
      updateParams({ q: searchDraft.trim() });
    }, 250);
    return () => clearTimeout(t);
  }, [searchDraft, urlQuery, updateParams]);

  // Reset pagination when filters or search change
  useEffect(() => {
    setVisibleCount(PAGE_SIZE);
  }, [uf, urlQuery, chip, effectiveIBGEs, effectiveNiches]);

  const tendersQuery = useQuery({
    queryKey: [
      "region-tenders",
      uf,
      effectiveIBGEs.join(","),
      effectiveNiches.join(","),
      urlQuery,
    ],
    queryFn: () =>
      b2gApi.regionTenders({
        uf,
        ibges: effectiveIBGEs,
        niches: effectiveNiches,
        q: urlQuery,
        limit: 100,
      }),
  });

  const meEppQuery = useQuery({
    queryKey: [
      "region-tenders-me-epp",
      uf,
      effectiveIBGEs.join(","),
      effectiveNiches.join(","),
      urlQuery,
    ],
    queryFn: () =>
      b2gApi.regionTenders({
        uf,
        ibges: effectiveIBGEs,
        niches: effectiveNiches,
        q: urlQuery,
        me_epp_only: true,
        limit: 100,
      }),
    enabled: chip === "me_epp",
  });

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", user?.tenant_id ?? ""],
    queryFn: () => b2gApi.listDecisions(user!.tenant_id),
    enabled: Boolean(user?.tenant_id),
  });

  const decisionsMap = useMemo(() => {
    const map = new Map<string, TenderDecisionRecord>();
    for (const d of decisionsQuery.data?.decisions ?? []) {
      map.set(d.numero_controle_pncp, d);
    }
    return map;
  }, [decisionsQuery.data]);

  const baseTenders = useMemo(
    () => tendersQuery.data?.tenders ?? [],
    [tendersQuery.data],
  );

  const verdictById = useMemo(() => {
    const map = new Map<string, TriageVerdict>();
    for (const row of baseTenders) {
      const cached = queryClient.getQueryData<TenderDossierResponse>([
        "tender-dossier-preview",
        row.numero_controle_pncp,
      ]);
      map.set(
        row.numero_controle_pncp,
        classifyTenderTriage(row, workspace.enabled_niches, cached),
      );
    }
    return map;
  }, [baseTenders, workspace.enabled_niches, queryClient]);

  const goCount = useMemo(() => {
    let count = 0;
    for (const row of baseTenders) {
      const dec = decisionsMap.get(row.numero_controle_pncp);
      if (dec?.status === "discarded") continue;
      if (verdictById.get(row.numero_controle_pncp) === "GO") {
        count++;
      }
    }
    return count;
  }, [baseTenders, decisionsMap, verdictById]);

  const filteredTenders = useMemo(() => {
    if (chip === "me_epp") {
      if (meEppQuery.data?.tenders) {
        return meEppQuery.data.tenders;
      }
      return baseTenders.filter((row) => hasMEEPP(row));
    }

    return baseTenders.filter((row) => {
      if (chip === "recommended") {
        const dec = decisionsMap.get(row.numero_controle_pncp);
        if (dec?.status === "discarded") return false;
        return verdictById.get(row.numero_controle_pncp) === "GO";
      }
      if (chip === "up_to_80k") {
        return isUpTo80k(row);
      }
      return true;
    });
  }, [chip, meEppQuery.data, baseTenders, decisionsMap, verdictById]);

  const visibleTenders = useMemo(
    () => filteredTenders.slice(0, visibleCount),
    [filteredTenders, visibleCount],
  );

  // Automatically select 1st item on load or when current selection is no longer in list
  const selected = useMemo(() => {
    if (visibleTenders.length === 0) return null;
    const found = visibleTenders.find((t) => t.numero_controle_pncp === selectedId);
    return found ?? visibleTenders[0];
  }, [visibleTenders, selectedId]);

  const selectedIndex = useMemo(() => {
    if (!selected) return -1;
    return visibleTenders.findIndex(
      (t) => t.numero_controle_pncp === selected.numero_controle_pncp,
    );
  }, [visibleTenders, selected]);

  useEffect(() => {
    if (selected && selected.numero_controle_pncp !== selectedId) {
      setSelectedId(selected.numero_controle_pncp);
    } else if (!selected && selectedId !== "") {
      setSelectedId("");
    }
  }, [selected, selectedId]);

  // Keyboard navigation: "/" focuses search, "j"/"k" moves selection, "Enter" goes to /analyze
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      const inInput = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
      if (inInput) return;

      if (e.key === "/") {
        e.preventDefault();
        searchInputRef.current?.focus();
        return;
      }

      if (visibleTenders.length === 0) return;

      if (e.key === "j") {
        e.preventDefault();
        const nextIdx = Math.min(selectedIndex + 1, visibleTenders.length - 1);
        const nextRow = visibleTenders[Math.max(nextIdx, 0)];
        if (nextRow) setSelectedId(nextRow.numero_controle_pncp);
      } else if (e.key === "k") {
        e.preventDefault();
        const prevIdx = Math.max(selectedIndex - 1, 0);
        const prevRow = visibleTenders[prevIdx];
        if (prevRow) setSelectedId(prevRow.numero_controle_pncp);
      } else if (e.key === "Enter" && tag !== "BUTTON" && tag !== "A") {
        if (selected) {
          e.preventDefault();
          router.push(`/analyze/?id=${encodeURIComponent(selected.numero_controle_pncp)}`);
        }
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [visibleTenders, selectedIndex, selected, router]);

  // On-demand dossier preview for selected tender
  const dossierPreviewQuery = useQuery({
    queryKey: ["tender-dossier-preview", selected?.numero_controle_pncp ?? ""],
    queryFn: () => b2gApi.tenderDossier(selected!.numero_controle_pncp),
    enabled: Boolean(selected?.numero_controle_pncp),
    staleTime: 60_000,
    retry: false,
  });

  const cachedAudit = selected
    ? queryClient.getQueryData<EditalAuditResult>([
        "tender-audit",
        selected.numero_controle_pncp,
      ])
    : undefined;

  const isMainLoading =
    tendersQuery.isLoading || (chip === "me_epp" && meEppQuery.isLoading && !meEppQuery.data);
  const activeError =
    chip === "me_epp" && meEppQuery.isError ? meEppQuery.error : tendersQuery.error;
  const isMainError =
    tendersQuery.isError || (chip === "me_epp" && meEppQuery.isError);

  const clearFilters = () => {
    setSearchDraft("");
    updateParams({ q: "", chip: "all" });
  };

  const dossierDecision = dossierPreviewQuery.data?.decision;
  const previewMeta = dossierDecision
    ? verdictHumanMeta(dossierDecision.verdict)
    : null;

  const previewAlerts = useMemo(() => {
    const list: string[] = [];
    if (dossierDecision?.riscos) {
      for (const r of dossierDecision.riscos) {
        if (r && !list.includes(r)) list.push(r);
      }
    }
    if (dossierPreviewQuery.data?.shared_partners_alerts) {
      for (const al of dossierPreviewQuery.data.shared_partners_alerts) {
        list.push(`Sócio em comum entre concorrentes: ${al.partner_name}`);
      }
    }
    if (cachedAudit?.structured?.alertas_criticos) {
      for (const a of cachedAudit.structured.alertas_criticos) {
        if (a && !list.includes(a)) list.push(a);
      }
    }
    if (cachedAudit?.findings) {
      for (const f of cachedAudit.findings) {
        if (f.risk_level === "attention" && f.highlight) {
          const msg = `${f.label}: ${f.highlight}`;
          if (!list.includes(msg)) list.push(msg);
        }
      }
    }
    return list;
  }, [dossierDecision, dossierPreviewQuery.data, cachedAudit]);

  return (
    <>
      <div className="space-y-6 pb-24">
        {/* Cabeçalho Editorial */}
        <header className="space-y-2">
          <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Triagem de editais
          </h1>
          <p className="text-[15px] text-[#484949]">
            Selecione uma oportunidade para ver o prazo, as exigências e o próximo passo.
          </p>
        </header>

        {/* Layout 2 Colunas */}
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          {/* Coluna Esquerda */}
          <div className="lg:col-span-8">
            {/* Caixa superior de busca e filtros */}
            <section className="border border-[#CECECE] bg-white p-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-[15px] font-bold text-[#0B0C0C]">
                  {isMainLoading ? (
                    <Skeleton className="h-5 w-36" />
                  ) : (
                    <span>
                      {filteredTenders.length}{" "}
                      {filteredTenders.length === 1 ? "edital aberto" : "editais abertos"}
                    </span>
                  )}
                </div>
                <Link
                  href="/settings/"
                  className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6] hover:underline"
                >
                  {uf} / {nichesLabel}
                </Link>
              </div>

              {/* Input de busca largo */}
              <div className="relative mt-3.5">
                <Search
                  size={16}
                  strokeWidth={1.75}
                  className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-[#505A5F]"
                />
                <input
                  ref={searchInputRef}
                  type="text"
                  value={searchDraft}
                  onChange={(e) => setSearchDraft(e.target.value)}
                  placeholder="Buscar por órgão, objeto, CNPJ ou CATMAT"
                  aria-label="Buscar por órgão, objeto, CNPJ ou CATMAT"
                  className="h-11 w-full border-2 border-[#0B0C0C] bg-white pl-10 pr-10 text-[15px] text-[#0B0C0C] placeholder:text-[#505A5F] focus:outline-none focus:ring-2 focus:ring-[#1D70B8]/25"
                />
                {searchDraft ? (
                  <button
                    type="button"
                    onClick={() => setSearchDraft("")}
                    aria-label="Limpar busca"
                    className="absolute right-3 top-1/2 -translate-y-1/2 p-1 text-[#505A5F] hover:text-[#0B0C0C] cursor-pointer"
                  >
                    <X size={15} strokeWidth={1.75} />
                  </button>
                ) : (
                  <span className="pointer-events-none absolute right-3.5 top-1/2 -translate-y-1/2 border border-[#CECECE] bg-[#F3F3F3] px-1.5 py-0.5 font-mono-num text-[11px] text-[#505A5F]">
                    /
                  </span>
                )}
              </div>

              {/* 4 chips de filtro em linha */}
              <div className="mt-3.5 flex flex-wrap items-center gap-2">
                {(
                  [
                    {
                      id: "all" as const,
                      label: `Todos (${baseTenders.length})`,
                    },
                    {
                      id: "recommended" as const,
                      label: `Recomendados (${goCount})`,
                    },
                    {
                      id: "up_to_80k" as const,
                      label: "Até R$ 80 mil",
                    },
                    {
                      id: "me_epp" as const,
                      label: "Com benefício ME/EPP",
                    },
                  ] as const
                ).map((item) => {
                  const active = chip === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => updateParams({ chip: item.id })}
                      className={cn(
                        "inline-flex items-center border px-3 py-1.5 text-[13px] transition-colors cursor-pointer",
                        active
                          ? "border-[#1D70B8] bg-[#F4F8FB] font-semibold text-[#1A65A6]"
                          : "border-[#CECECE] bg-[#F3F3F3] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]",
                      )}
                    >
                      {item.label}
                    </button>
                  );
                })}
              </div>
            </section>

            {/* Tabela limpa com 3 colunas + Estados */}
            <section className="mt-4 border border-[#CECECE] bg-white">
              {isMainLoading ? (
                <div className="divide-y divide-[#CECECE] p-5">
                  {Array.from({ length: 7 }).map((_, idx) => (
                    <div key={idx} className="flex items-center justify-between gap-4 py-3.5">
                      <div className="flex-1 space-y-2">
                        <Skeleton className="h-4 w-4/5" />
                        <Skeleton className="h-3 w-3/5" />
                      </div>
                      <Skeleton className="h-4 w-24" />
                      <Skeleton className="h-6 w-28" />
                    </div>
                  ))}
                </div>
              ) : isMainError ? (
                <div className="flex flex-col items-start gap-3 p-6">
                  <div className="flex items-center gap-2 text-[14px] font-medium text-[#9E1C28]">
                    <AlertTriangle size={16} strokeWidth={1.75} />
                    <span>
                      Não foi possível carregar os editais:{" "}
                      {activeError instanceof Error
                        ? activeError.message
                        : "erro desconhecido"}
                    </span>
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      void tendersQuery.refetch();
                      if (chip === "me_epp") void meEppQuery.refetch();
                    }}
                    className="inline-flex items-center gap-2 border border-[#0B0C0C] bg-white px-3.5 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
                  >
                    <RefreshCw size={14} strokeWidth={1.5} />
                    Tentar novamente
                  </button>
                </div>
              ) : filteredTenders.length === 0 ? (
                <div className="flex flex-col items-start gap-3 p-6">
                  <p className="text-[14px] font-medium text-[#0B0C0C]">
                    Nenhum edital encontrado para os filtros aplicados em {uf}.
                  </p>
                  <p className="text-[13px] text-[#484949]">
                    Tente ampliar a busca ou voltar para todos os editais abertos do seu perfil.
                  </p>
                  <button
                    type="button"
                    onClick={clearFilters}
                    className="inline-flex items-center border border-[#0B0C0C] bg-white px-3.5 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
                  >
                    Limpar filtros
                  </button>
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full border-collapse text-left">
                    <thead>
                      <tr className="border-b border-[#CECECE] bg-[#F3F3F3]">
                        <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                          OPORTUNIDADE
                        </th>
                        <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                          VALOR ESTIMADO
                        </th>
                        <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                          RECOMENDAÇÃO
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#CECECE]">
                      {visibleTenders.map((row) => {
                        const isSelected =
                          selected?.numero_controle_pncp === row.numero_controle_pncp;
                        const cached = queryClient.getQueryData<TenderDossierResponse>([
                          "tender-dossier-preview",
                          row.numero_controle_pncp,
                        ]);
                        const verdict = classifyTenderTriage(
                          row,
                          workspace.enabled_niches,
                          cached,
                        );
                        const savedDec = decisionsMap.get(row.numero_controle_pncp);
                        const badge = recommendationBadge(verdict, savedDec);

                        const metaParts: string[] = [
                          row.orgao_razao_social,
                          `${row.uf} / ${row.modalidade_nome || "Edital"}`,
                        ];
                        if (hasMEEPP(row)) {
                          metaParts.push(row.me_epp_benefit_label || "ME/EPP");
                        } else if (isUpTo80k(row)) {
                          metaParts.push("ME/EPP ≤ R$ 80k");
                        }
                        if (row.nicho_label || row.nicho) {
                          metaParts.push(row.nicho_label || row.nicho || "");
                        }

                        return (
                          <tr
                            key={row.numero_controle_pncp}
                            onClick={() => setSelectedId(row.numero_controle_pncp)}
                            aria-selected={isSelected}
                            className={cn(
                              "cursor-pointer transition-colors",
                              isSelected
                                ? "bg-[#F4F8FB] ring-1 ring-inset ring-[#1D70B8]"
                                : "bg-white hover:bg-[#F4F8FB]/50",
                            )}
                          >
                            <td className="px-4 py-3.5 align-top">
                              <div
                                className="line-clamp-2 text-[14px] font-semibold leading-snug text-[#0B0C0C]"
                                title={row.objeto_compra}
                              >
                                {row.objeto_compra}
                              </div>
                              <div className="mt-1 text-[13px] text-[#484949]">
                                {metaParts.join(" · ")}
                              </div>
                            </td>
                            <td className="px-4 py-3.5 text-right align-top font-mono-num text-[14px] font-semibold text-[#0B0C0C] whitespace-nowrap">
                              {formatBRL(row.valor_total_estimado)}
                            </td>
                            <td className="px-4 py-3.5 text-right align-top whitespace-nowrap">
                              <span
                                className={cn(
                                  "inline-flex items-center px-2.5 py-1 font-mono-num text-[11px] font-semibold tracking-wide",
                                  badge.bg,
                                  badge.text,
                                )}
                              >
                                {badge.label}
                              </span>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </section>

            {/* Rodapé abaixo da tabela */}
            {!isMainLoading && !isMainError && filteredTenders.length > 0 ? (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3 text-[13px] text-[#505A5F]">
                <span>
                  Mostrando {visibleTenders.length} de {filteredTenders.length} editais
                </span>
                {filteredTenders.length > visibleTenders.length ? (
                  <button
                    type="button"
                    onClick={() => setVisibleCount((n) => n + PAGE_SIZE)}
                    className="border border-[#CECECE] bg-white px-3.5 py-1.5 text-[13px] font-semibold text-[#0B0C0C] hover:border-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
                  >
                    Mostrar mais
                  </button>
                ) : null}
              </div>
            ) : null}
          </div>

          {/* Coluna Direita (sticky top-6) */}
          <aside className="lg:col-span-4 lg:sticky lg:top-6 lg:self-start">
            {isMainLoading ? (
              <div className="space-y-4">
                <div className="border border-[#CECECE] bg-white p-5 space-y-3">
                  <Skeleton className="h-3 w-32" />
                  <Skeleton className="h-5 w-full" />
                  <Skeleton className="h-4 w-3/4" />
                  <Skeleton className="h-px w-full my-2" />
                  <div className="grid grid-cols-2 gap-4">
                    <Skeleton className="h-10 w-full" />
                    <Skeleton className="h-10 w-full" />
                  </div>
                </div>
                <div className="border border-[#8EB8DC] bg-[#F4F8FB] p-5 space-y-3">
                  <Skeleton className="h-3 w-40" />
                  <Skeleton className="h-6 w-48" />
                  <Skeleton className="h-12 w-full" />
                </div>
              </div>
            ) : selected ? (
              <>
                {/* Card 1: EDITAL SELECIONADO */}
                <section className="border border-[#CECECE] bg-white p-5">
                  <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                    EDITAL SELECIONADO
                  </div>
                  <h2 className="mt-2 text-[16px] font-semibold leading-snug text-[#0B0C0C]">
                    {selected.objeto_compra}
                  </h2>
                  <p className="mt-1.5 text-[13px] text-[#484949]">
                    {selected.orgao_razao_social} · {selected.municipio_nome || selected.uf}
                  </p>

                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    {hasMEEPP(selected) || isUpTo80k(selected) ? (
                      <span className="inline-flex items-center bg-[#BBD4EA] px-2 py-0.5 text-[11px] font-semibold text-[#0B0C0C]">
                        {selected.me_epp_benefit_label || "ME/EPP ≤ R$ 80k"}
                      </span>
                    ) : null}
                    {selected.modalidade_nome ? (
                      <span className="text-[11px] font-semibold uppercase tracking-wide text-[#484949]">
                        {selected.modalidade_nome}
                      </span>
                    ) : null}
                  </div>

                  <div className="my-4 border-t border-[#CECECE]" />

                  <div className="grid grid-cols-2 gap-4">
                    <div>
                      <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                        PUBLICAÇÃO
                      </div>
                      <div className="mt-1 font-mono-num text-[14px] font-semibold text-[#0B0C0C]">
                        {formatDateBR(selected.data_publicacao)}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
                        VALOR ESTIMADO
                      </div>
                      <div className="mt-1 font-mono-num text-[14px] font-semibold text-[#0B0C0C]">
                        {formatBRL(selected.valor_total_estimado)}
                      </div>
                    </div>
                  </div>
                </section>

                {/* Card 2: RECOMENDAÇÃO AUTOMÁTICA */}
                <section className="mt-4 border border-[#8EB8DC] bg-[#F4F8FB] p-5">
                  <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
                    RECOMENDAÇÃO AUTOMÁTICA
                  </div>

                  {dossierPreviewQuery.isLoading ? (
                    <div className="mt-3 space-y-2.5">
                      <Skeleton className="h-6 w-48" />
                      <Skeleton className="h-4 w-full" />
                      <Skeleton className="h-4 w-5/6" />
                      <div className="my-3 border-t border-[#8EB8DC]/60" />
                      <Skeleton className="h-4 w-32" />
                      <Skeleton className="h-4 w-full" />
                    </div>
                  ) : dossierPreviewQuery.isError ? (
                    <div className="mt-3 space-y-2">
                      <p className="text-[13px] text-[#9E1C28]">
                        Não foi possível carregar o dossiê deste edital.
                      </p>
                      <button
                        type="button"
                        onClick={() => void dossierPreviewQuery.refetch()}
                        className="inline-flex items-center gap-1.5 border border-[#8EB8DC] bg-white px-2.5 py-1 text-[12px] font-semibold text-[#1A65A6] hover:border-[#1D70B8] cursor-pointer"
                      >
                        <RefreshCw size={12} strokeWidth={1.5} />
                        Tentar novamente
                      </button>
                    </div>
                  ) : dossierDecision && previewMeta ? (
                    <div className="mt-2.5">
                      <div
                        className={cn(
                          "font-mono-num text-[16px] font-bold",
                          previewMeta.colorClass,
                        )}
                      >
                        {dossierDecision.score_total}/100 · {previewMeta.label}
                      </div>

                      <div className="mt-2 space-y-1.5 text-[13px] leading-relaxed text-[#0B0C0C]">
                        {dossierDecision.fatores_positivos.length > 0 ? (
                          <ul className="space-y-1">
                            {dossierDecision.fatores_positivos.slice(0, 3).map((item, idx) => (
                              <li key={idx} className="flex items-start gap-1.5">
                                <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-[#1A65A6]" />
                                <span>{item}</span>
                              </li>
                            ))}
                          </ul>
                        ) : (
                          <p>{dossierDecision.resumo}</p>
                        )}
                      </div>

                      <div className="my-4 border-t border-[#8EB8DC]/70" />

                      <div>
                        <h3 className="text-[13px] font-bold text-[#0B0C0C]">
                          Antes de decidir
                        </h3>
                        {previewAlerts.length > 0 ? (
                          <ul className="mt-2 space-y-1.5 text-[13px] leading-snug text-[#484949]">
                            {previewAlerts.slice(0, 4).map((risk, idx) => (
                              <li key={idx} className="flex items-start gap-1.5">
                                <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-[#625100]" />
                                <span>{risk}</span>
                              </li>
                            ))}
                          </ul>
                        ) : (
                          <p className="mt-1.5 text-[13px] text-[#484949]">
                            Nenhum alerta crítico identificado na triagem automática.
                          </p>
                        )}
                      </div>
                    </div>
                  ) : null}
                </section>
              </>
            ) : (
              <section className="border border-[#CECECE] bg-white p-5">
                <div className="text-[12px] font-semibold uppercase tracking-wide text-[#505A5F]">
                  EDITAL SELECIONADO
                </div>
                <p className="mt-2 text-[13px] text-[#484949]">
                  Nenhum edital selecionado no momento.
                </p>
              </section>
            )}
          </aside>
        </div>
      </div>

      {/* Action Footer Fixo */}
      <footer className="fixed inset-x-0 bottom-0 z-30 border-t border-[#CECECE] bg-[#F3F3F3]">
        <div className="mx-auto flex h-[72px] max-w-7xl items-center justify-between gap-4 px-6">
          <div className="min-w-0">
            <div className="text-[13px] font-semibold text-[#0B0C0C]">
              Edital selecionado
            </div>
            <div className="truncate text-[13px] text-[#484949]">
              {selected
                ? `${selected.orgao_razao_social} · ${selected.uf}`
                : "Selecione uma oportunidade na lista"}
            </div>
          </div>

          {selected ? (
            <Link
              href={`/analyze/?id=${encodeURIComponent(selected.numero_controle_pncp)}`}
              className="inline-flex shrink-0 items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30]"
            >
              <span>Revisar edital</span>
              <ArrowRight size={15} strokeWidth={2} />
            </Link>
          ) : (
            <span className="inline-flex shrink-0 cursor-not-allowed items-center gap-2 bg-[#00703C]/45 px-5 py-2.5 text-[14px] font-semibold text-white">
              <span>Revisar edital</span>
              <ArrowRight size={15} strokeWidth={2} />
            </span>
          )}
        </div>
      </footer>
    </>
  );
}
