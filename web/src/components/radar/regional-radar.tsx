"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, RefreshCw, Search, X } from "lucide-react";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import { b2gApi, type RegionalTenderRow } from "@/lib/api";
import { formatBRL, formatInteger } from "@/lib/format";
import { cn } from "@/lib/utils";

type FilterChip = "all" | "dispensas" | "pregoes" | "sem_amostra";

const PAGE_SIZE = 20;

function isDispensaRapida(row: RegionalTenderRow): boolean {
  const mod = (row.modalidade_nome || "").toLowerCase();
  return (
    mod.includes("dispensa") &&
    row.valor_total_estimado > 0 &&
    row.valor_total_estimado <= 60_000
  );
}

function isPregaoMeEpp(row: RegionalTenderRow): boolean {
  const mod = (row.modalidade_nome || "").toLowerCase();
  return (
    mod.includes("preg") &&
    ((row.me_epp_exclusivo_itens ?? 0) > 0 || Boolean(row.has_me_epp_benefit))
  );
}

function isSemAmostra(row: RegionalTenderRow): boolean {
  return row.amostra_exigida !== true;
}

export function RegionalRadar() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const searchInputRef = useRef<HTMLInputElement>(null);
  const { workspace } = useWorkspace();

  const uf = (searchParams.get("uf") || workspace.uf || "PR").toUpperCase();
  const urlQuery = searchParams.get("q") || "";
  const rawChip = searchParams.get("chip");
  const chip: FilterChip =
    rawChip === "dispensas" || rawChip === "pregoes" || rawChip === "sem_amostra"
      ? rawChip
      : "all";

  const effectiveIBGEs = useMemo(() => workspace.ibge_codes, [workspace.ibge_codes]);

  const effectiveNiches = useMemo(() => {
    if (workspace.enabled_niches.length > 0 && workspace.enabled_niches.length < 8) {
      return workspace.enabled_niches;
    }
    return [];
  }, [workspace.enabled_niches]);

  const [searchDraft, setSearchDraft] = useState(urlQuery);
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

  useEffect(() => {
    setVisibleCount(PAGE_SIZE);
  }, [uf, urlQuery, chip, effectiveIBGEs, effectiveNiches]);

  // Atalho "/" foca o campo de busca
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
      if (e.key === "/") {
        e.preventDefault();
        searchInputRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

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

  const baseTenders = useMemo(
    () => tendersQuery.data?.tenders ?? [],
    [tendersQuery.data],
  );

  const chipCounts = useMemo(() => {
    let dispensas = 0;
    let pregoes = 0;
    let semAmostra = 0;
    for (const row of baseTenders) {
      if (isDispensaRapida(row)) dispensas++;
      if (isPregaoMeEpp(row)) pregoes++;
      if (isSemAmostra(row)) semAmostra++;
    }
    return {
      all: baseTenders.length,
      dispensas,
      pregoes,
      semAmostra,
    };
  }, [baseTenders]);

  const filteredTenders = useMemo(() => {
    if (chip === "dispensas") return baseTenders.filter(isDispensaRapida);
    if (chip === "pregoes") return baseTenders.filter(isPregaoMeEpp);
    if (chip === "sem_amostra") return baseTenders.filter(isSemAmostra);
    return baseTenders;
  }, [baseTenders, chip]);

  const visibleTenders = useMemo(
    () => filteredTenders.slice(0, visibleCount),
    [filteredTenders, visibleCount],
  );

  const clearFilters = () => {
    setSearchDraft("");
    updateParams({ q: "", chip: "all" });
  };

  return (
    <div className="space-y-6">
      {/* Cabeçalho Editorial */}
      <header className="space-y-2">
        <h1 className="text-[34px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
          Oportunidades para ME/EPP
        </h1>
        <p className="text-[15px] text-[#484949]">
          Apenas compras de suprimentos (expediente, limpeza, copa e TI) com itens abertos para pequenas empresas em {uf}.
        </p>
      </header>

      {/* Input de busca largo + 4 chips */}
      <section className="space-y-3.5">
        <div className="relative">
          <Search
            size={17}
            strokeWidth={1.75}
            className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-[#505A5F]"
          />
          <input
            ref={searchInputRef}
            type="text"
            value={searchDraft}
            onChange={(e) => setSearchDraft(e.target.value)}
            placeholder="Buscar produto ou cidade (ex: papel A4, detergente, nobreak, Ponta Grossa)"
            aria-label="Buscar produto ou cidade"
            className="w-full border-2 border-[#0B0C0C] bg-white px-4 py-3 pl-11 pr-11 text-[15px] text-[#0B0C0C] placeholder:text-[#505A5F] focus:outline-none focus:ring-2 focus:ring-[#1D70B8]/25"
          />
          {searchDraft ? (
            <button
              type="button"
              onClick={() => setSearchDraft("")}
              aria-label="Limpar busca"
              className="absolute right-3.5 top-1/2 -translate-y-1/2 p-1 text-[#505A5F] hover:text-[#0B0C0C] cursor-pointer"
            >
              <X size={16} strokeWidth={1.75} />
            </button>
          ) : (
            <span className="pointer-events-none absolute right-3.5 top-1/2 -translate-y-1/2 border border-[#CECECE] bg-[#F3F3F3] px-1.5 py-0.5 font-mono-num text-[11px] text-[#505A5F]">
              /
            </span>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {(
            [
              {
                id: "all" as const,
                label: `Todos (${formatInteger(chipCounts.all)})`,
              },
              {
                id: "dispensas" as const,
                label: `Dispensas rápidas ≤ R$ 60k (${formatInteger(chipCounts.dispensas)})`,
              },
              {
                id: "pregoes" as const,
                label: `Pregões com itens ME/EPP (${formatInteger(chipCounts.pregoes)})`,
              },
              {
                id: "sem_amostra" as const,
                label: `Sem exigência de amostra (${formatInteger(chipCounts.semAmostra)})`,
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
                  "inline-flex items-center border px-3.5 py-1.5 text-[13px] transition-colors cursor-pointer",
                  active
                    ? "border-[#1D70B8] bg-[#1D70B8] font-semibold text-white"
                    : "border-[#CECECE] bg-[#F3F3F3] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]",
                )}
              >
                {item.label}
              </button>
            );
          })}
        </div>
      </section>

      {/* Tabela full-width com 4 colunas + Estados */}
      <section className="mt-6 border-t border-b border-[#CECECE] bg-white">
        {tendersQuery.isLoading ? (
          <div className="divide-y divide-[#CECECE]">
            {Array.from({ length: 8 }).map((_, idx) => (
              <div
                key={idx}
                className="flex items-center justify-between gap-4 px-4 py-4"
              >
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-4 w-4/5" />
                  <Skeleton className="h-3 w-3/5" />
                </div>
                <Skeleton className="h-6 w-32" />
                <Skeleton className="h-5 w-24" />
                <Skeleton className="h-5 w-20" />
              </div>
            ))}
          </div>
        ) : tendersQuery.isError ? (
          <div className="flex flex-col items-start gap-3 p-6">
            <div className="flex items-center gap-2 text-[14px] font-medium text-[#9E1C28]">
              <AlertTriangle size={16} strokeWidth={1.75} />
              <span>
                Não foi possível carregar as oportunidades:{" "}
                {tendersQuery.error instanceof Error
                  ? tendersQuery.error.message
                  : "erro desconhecido"}
              </span>
            </div>
            <button
              type="button"
              onClick={() => void tendersQuery.refetch()}
              className="inline-flex items-center gap-2 border border-[#0B0C0C] bg-white px-3.5 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
            >
              <RefreshCw size={14} strokeWidth={1.5} />
              Tentar novamente
            </button>
          </div>
        ) : filteredTenders.length === 0 ? (
          <div className="flex flex-col items-start gap-3 p-6">
            <p className="text-[14px] font-medium text-[#0B0C0C]">
              Nenhuma oportunidade encontrada para os filtros aplicados em {uf}.
            </p>
            <p className="text-[13px] text-[#484949]">
              Tente ampliar a busca ou limpar os filtros para ver todas as compras abertas.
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
                  <th className="px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F]">
                    OPORTUNIDADE
                  </th>
                  <th className="px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    ITENS PARA ME/EPP
                  </th>
                  <th className="px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    ENTREGA
                  </th>
                  <th className="px-4 py-3 text-right text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    AÇÃO
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#CECECE]">
                {visibleTenders.map((row) => {
                  const meEppCount = row.me_epp_exclusivo_itens ?? 0;
                  const avgItemVal = row.me_epp_avg_item_value ?? 0;
                  const disputaLabel =
                    row.disputa_tipo === "por_item" || meEppCount > 0
                      ? "Disputa por item"
                      : row.has_me_epp_benefit
                        ? "Exclusivo ME/EPP"
                        : row.nicho_label || "Compra pública";
                  const analyzeHref = `/analyze/?id=${encodeURIComponent(row.numero_controle_pncp)}`;

                  return (
                    <tr
                      key={row.numero_controle_pncp}
                      className="bg-white transition-colors hover:bg-[#F4F8FB]"
                    >
                      <td className="px-4 py-4 align-top">
                        <Link
                          href={analyzeHref}
                          className="line-clamp-2 text-[15px] font-bold leading-snug text-[#0B0C0C] hover:text-[#1A65A6]"
                          title={row.objeto_compra}
                        >
                          {row.objeto_compra}
                        </Link>
                        <div className="mt-1 text-[13px] text-[#484949]">
                          {row.orgao_razao_social} · {row.uf} |{" "}
                          {row.modalidade_nome || "Edital"} | {disputaLabel}
                        </div>
                      </td>

                      <td className="px-4 py-4 align-top whitespace-nowrap">
                        {meEppCount > 0 ? (
                          <div>
                            <span className="inline-flex items-center bg-[#CCE2D8] px-2.5 py-1 font-mono-num text-[12px] font-semibold text-[#005A30]">
                              {meEppCount} {meEppCount === 1 ? "item exclusivo" : "itens exclusivos"}
                            </span>
                            {avgItemVal > 0 ? (
                              <div className="mt-1 font-mono-num text-[12px] text-[#484949]">
                                Média {formatBRL(avgItemVal)}/item
                              </div>
                            ) : null}
                          </div>
                        ) : (
                          <span className="inline-flex items-center bg-[#BBD4EA] px-2.5 py-1 font-mono-num text-[12px] font-semibold text-[#0B0C0C]">
                            Edital inteiro · {formatBRL(row.valor_total_estimado)}
                          </span>
                        )}
                      </td>

                      <td className="px-4 py-4 align-top whitespace-nowrap">
                        {row.prazo_entrega_dias != null ? (
                          row.prazo_entrega_dias <= 7 ? (
                            <span className="inline-flex items-center bg-[#FFF7BF] px-2.5 py-1 font-mono-num text-[12px] font-semibold text-[#625100]">
                              {row.prazo_entrega_dias}{" "}
                              {row.prazo_entrega_dias === 1 ? "dia" : "dias"} · apertado
                            </span>
                          ) : (
                            <span className="font-mono-num text-[13px] font-medium text-[#0B0C0C]">
                              {row.prazo_entrega_dias} dias úteis
                            </span>
                          )
                        ) : (
                          <span className="text-[13px] text-[#505A5F]">
                            Ver no Raio-X
                          </span>
                        )}
                      </td>

                      <td className="px-4 py-4 text-right align-top whitespace-nowrap">
                        <Link
                          href={analyzeHref}
                          className="inline-flex items-center text-[13px] font-semibold text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C]"
                        >
                          Ver itens →
                        </Link>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Nota didática + Paginação */}
      {!tendersQuery.isLoading && !tendersQuery.isError && filteredTenders.length > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-3 text-[13px] text-[#484949]">
          <p>
            <span className="font-semibold text-[#0B0C0C]">Disputa por item:</span>{" "}
            você pode concorrer só aos itens que consegue fornecer, sem assumir a compra inteira.
          </p>

          <div className="flex items-center gap-3 text-[#505A5F]">
            <span className="font-mono-num text-[12px]">
              Mostrando {visibleTenders.length} de {filteredTenders.length}
            </span>
            {filteredTenders.length > visibleTenders.length ? (
              <button
                type="button"
                onClick={() => setVisibleCount((n) => n + PAGE_SIZE)}
                className="border border-[#CECECE] bg-white px-3 py-1 text-[12px] font-semibold text-[#0B0C0C] hover:border-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
              >
                Mostrar mais
              </button>
            ) : null}
          </div>
        </div>
      ) : (
        <p className="text-[13px] text-[#484949]">
          <span className="font-semibold text-[#0B0C0C]">Disputa por item:</span>{" "}
          você pode concorrer só aos itens que consegue fornecer, sem assumir a compra inteira.
        </p>
      )}
    </div>
  );
}
