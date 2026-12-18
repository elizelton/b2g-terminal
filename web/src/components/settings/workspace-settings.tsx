"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  Box,
  Check,
  Cpu,
  GraduationCap,
  HardHat,
  HeartPulse,
  Lock,
  Save,
  Sparkles,
  Truck,
  Utensils,
  type LucideIcon,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/lib/api";
import { cn } from "@/lib/utils";

interface MacroregionPreset {
  id: string;
  region_name: string;
  uf: string;
  ibge_codes: string[];
  subtitle: string;
}

const MACROREGION_PRESETS: MacroregionPreset[] = [
  {
    id: "pr-all",
    region_name: "Campos Gerais & Paraná · PR",
    uf: "PR",
    ibge_codes: [],
    subtitle: "UF inteira (PR) · sem restrição de município",
  },
  {
    id: "campos-gerais",
    region_name: "Campos Gerais · PR",
    uf: "PR",
    ibge_codes: [
      "4119905",
      "4104907",
      "4104659",
      "4117701",
      "4127106",
      "4112009",
      "4101309",
    ],
    subtitle:
      "Ponta Grossa, Castro, Carambeí, Palmeira, Telêmaco Borba, Jaguariaíva, Arapoti",
  },
  {
    id: "curitiba-rmc",
    region_name: "Curitiba / RMC · PR",
    uf: "PR",
    ibge_codes: ["4106902", "4125506", "4105805", "4101804", "4119152"],
    subtitle: "Curitiba, São José dos Pinhais, Colombo, Araucária, Pinhais",
  },
  {
    id: "londrina-norte",
    region_name: "Londrina / Norte · PR",
    uf: "PR",
    ibge_codes: ["4113700", "4103701", "4109807", "4101408", "4115200"],
    subtitle: "Londrina, Cambé, Ibiporã, Arapongas, Maringá",
  },
  {
    id: "campinas-sp",
    region_name: "Campinas / RMC · SP",
    uf: "SP",
    ibge_codes: ["3509502", "3520509", "3552403", "3519071", "3556206"],
    subtitle: "Campinas, Indaiatuba, Sumaré, Hortolândia, Valinhos",
  },
];

const NICHE_ICONS: Record<string, LucideIcon> = {
  saude: HeartPulse,
  obras_engenharia: HardHat,
  alimentacao: Utensils,
  frota_logistica: Truck,
  ti_software: Cpu,
  educacao: GraduationCap,
  facilities: Sparkles,
  suprimentos: Box,
};

function formatTaxInput(rate?: number): string {
  const val = rate ?? 6.0;
  return Number.isInteger(val) ? String(val) : String(val).replace(".", ",");
}

function parseTaxInput(raw: string): number {
  const normalized = raw.trim().replace(",", ".");
  const n = Number(normalized);
  if (!Number.isFinite(n) || Number.isNaN(n)) return 6.0;
  return Math.round(Math.min(99.9, Math.max(0, n)) * 100) / 100;
}

export function WorkspaceSettings() {
  const { user, hasRole } = useAuth();
  const { workspace, niches, isLoading, isSaving, saveWorkspace } =
    useWorkspace();
  const canEdit = hasRole("analyst", "admin");

  const [regionName, setRegionName] = useState(workspace.region_name);
  const [uf, setUf] = useState(workspace.uf);
  const [ibgeText, setIbgeText] = useState(workspace.ibge_codes.join(", "));
  const [enabledNiches, setEnabledNiches] = useState<string[]>(
    workspace.enabled_niches,
  );
  const [taxRateText, setTaxRateText] = useState<string>(() =>
    formatTaxInput(workspace.tax_rate_pct),
  );
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);

  useEffect(() => {
    setRegionName(workspace.region_name);
    setUf(workspace.uf);
    setIbgeText(workspace.ibge_codes.join(", "));
    setEnabledNiches(workspace.enabled_niches);
    setTaxRateText(formatTaxInput(workspace.tax_rate_pct));
  }, [workspace]);

  const parsedIBGEs = useMemo(
    () =>
      ibgeText
        .split(/[\s,;]+/)
        .map((s) => s.trim())
        .filter(Boolean),
    [ibgeText],
  );

  const toggleNiche = (slug: string) => {
    if (!canEdit) return;
    setFeedback(null);
    setEnabledNiches((prev) => {
      if (prev.includes(slug)) {
        if (prev.length === 1) return prev;
        return prev.filter((item) => item !== slug);
      }
      return [...prev, slug];
    });
  };

  const applyPreset = (preset: MacroregionPreset) => {
    if (!canEdit) return;
    setFeedback(null);
    setRegionName(preset.region_name);
    setUf(preset.uf);
    setIbgeText(preset.ibge_codes.join(", "));
  };

  const handleSave = async () => {
    if (!canEdit) return;
    setFeedback(null);
    const parsedTax = parseTaxInput(taxRateText);
    try {
      const saved = await saveWorkspace({
        region_name:
          regionName.trim() || `Macrorregião · ${uf.trim().toUpperCase()}`,
        uf: uf.trim().toUpperCase() || "PR",
        ibge_codes: parsedIBGEs,
        enabled_niches: enabledNiches,
        tax_rate_pct: parsedTax,
      });
      setTaxRateText(formatTaxInput(saved.tax_rate_pct ?? parsedTax));
      setFeedback({
        type: "ok",
        text: `Perfil salvo: ${saved.uf} · Simples ${formatTaxInput(saved.tax_rate_pct ?? parsedTax)}%. A barra superior e as simulações foram atualizadas.`,
      });
    } catch (err) {
      const msg =
        err instanceof ApiError ? err.message : "Erro ao salvar perfil";
      setFeedback({ type: "err", text: msg });
    }
  };

  const allSlugs = useMemo(() => niches.map((n) => n.slug), [niches]);

  return (
    <div className="space-y-6 pb-12">
      {/* Cabeçalho Light Editorial */}
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-[#CECECE] pb-5">
        <div className="space-y-1.5">
          <Link
            href="/"
            className="inline-flex items-center gap-1.5 text-[13px] font-semibold text-[#1A65A6] hover:underline"
          >
            <ArrowLeft size={14} strokeWidth={1.75} />
            <span>Voltar às oportunidades</span>
          </Link>
          <h1 className="text-[34px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Meu Perfil
          </h1>
          <p className="text-[15px] text-[#484949]">
            Configure sua UF de atuação, alíquota do Simples Nacional e segmentos de suprimentos ({user?.tenant_id ?? "tenant"}).
          </p>
        </div>

        <div className="flex items-center gap-3">
          {!canEdit ? (
            <span className="inline-flex items-center gap-1.5 border border-[#CECECE] bg-[#F3F3F3] px-3 py-2 text-[12px] font-semibold text-[#505A5F]">
              <Lock size={12} strokeWidth={1.75} />
              Somente leitura (viewer)
            </span>
          ) : (
            <button
              type="button"
              onClick={() => void handleSave()}
              disabled={isSaving || enabledNiches.length === 0}
              className="inline-flex items-center gap-2 bg-[#00703C] px-5 py-2.5 text-[14px] font-semibold text-white transition-colors hover:bg-[#005A30] disabled:opacity-50 cursor-pointer"
            >
              <Save size={15} strokeWidth={1.75} />
              <span>{isSaving ? "Salvando..." : "Salvar Perfil"}</span>
            </button>
          )}
        </div>
      </header>

      {feedback ? (
        <div
          role="status"
          className={cn(
            "border-l-4 px-4 py-3 text-[13px] font-medium",
            feedback.type === "ok"
              ? "border-[#00703C] bg-[#CCE2D8]/50 text-[#005A30]"
              : "border-[#9E1C28] bg-[#FADBD8] text-[#9E1C28]",
          )}
        >
          {feedback.text}
        </div>
      ) : null}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Esquerda (5 cols): Perfil Fiscal & Macrorregião */}
        <div className="space-y-6 lg:col-span-5">
          {/* Card Alíquota Simples Nacional */}
          <section className="border border-[#8EB8DC] bg-[#F4F8FB] p-5 space-y-3">
            <h2 className="text-[16px] font-bold text-[#0B0C0C]">
              1. Regime Tributário (Cálculo de Margem)
            </h2>
            <p className="text-[13px] text-[#484949]">
              Usada como padrão no Raio-X por Item para calcular seu imposto sobre o lance e o preço mínimo de empate.
            </p>
            <div>
              <label
                htmlFor="tax-rate-input"
                className="mb-1.5 block text-[12px] font-semibold uppercase tracking-wide text-[#0B0C0C]"
              >
                Alíquota do Simples Nacional (%)
              </label>
              <div className="flex items-center gap-2">
                <input
                  id="tax-rate-input"
                  type="text"
                  inputMode="decimal"
                  disabled={!canEdit}
                  value={taxRateText}
                  onChange={(e) => {
                    setFeedback(null);
                    setTaxRateText(e.target.value);
                  }}
                  placeholder="6,0"
                  className="w-32 border-2 border-[#0B0C0C] bg-white px-3 py-2 text-right font-mono-num text-[15px] font-semibold text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3]"
                />
                <span className="font-mono-num text-[14px] font-semibold text-[#484949]">
                  % sobre o faturamento
                </span>
              </div>
            </div>
          </section>

          {/* Card Macrorregião */}
          <section className="border border-[#CECECE] bg-white p-5 space-y-4">
            <h2 className="text-[16px] font-bold text-[#0B0C0C]">
              2. Macrorregião de Atuação
            </h2>

            <div className="space-y-2">
              <div className="text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                Presets Regionais
              </div>
              <div className="grid grid-cols-1 gap-2">
                {MACROREGION_PRESETS.map((preset) => {
                  const selected =
                    uf.toUpperCase() === preset.uf &&
                    parsedIBGEs.join(",") === preset.ibge_codes.join(",");
                  return (
                    <button
                      key={preset.id}
                      type="button"
                      disabled={!canEdit}
                      onClick={() => applyPreset(preset)}
                      className={cn(
                        "flex flex-col items-start border px-3.5 py-2.5 text-left transition-colors",
                        canEdit
                          ? "cursor-pointer"
                          : "cursor-not-allowed opacity-70",
                        selected
                          ? "border-[#1D70B8] bg-[#F4F8FB]"
                          : "border-[#CECECE] bg-white hover:border-[#0B0C0C]",
                      )}
                    >
                      <div className="flex w-full items-center justify-between gap-2">
                        <span className="text-[13px] font-semibold text-[#0B0C0C]">
                          {preset.region_name}
                        </span>
                        <span
                          className={cn(
                            "px-2 py-0.5 font-mono-num text-[11px] font-semibold",
                            selected
                              ? "bg-[#1D70B8] text-white"
                              : "bg-[#F3F3F3] text-[#484949]",
                          )}
                        >
                          {preset.ibge_codes.length > 0
                            ? `${preset.ibge_codes.length} mun.`
                            : `UF ${preset.uf}`}
                        </span>
                      </div>
                      <span className="mt-0.5 text-[12px] text-[#505A5F]">
                        {preset.subtitle}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="border-t border-[#CECECE] pt-4 space-y-3">
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div className="sm:col-span-2">
                  <label
                    htmlFor="region-name-input"
                    className="mb-1 block text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]"
                  >
                    Nome da Região
                  </label>
                  <input
                    id="region-name-input"
                    type="text"
                    value={regionName}
                    disabled={!canEdit}
                    onChange={(e) => setRegionName(e.target.value)}
                    placeholder="Ex: Campos Gerais · PR"
                    className="w-full border-2 border-[#0B0C0C] bg-white px-3 py-2 text-[14px] text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3]"
                  />
                </div>
                <div>
                  <label
                    htmlFor="uf-input"
                    className="mb-1 block text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]"
                  >
                    UF
                  </label>
                  <input
                    id="uf-input"
                    type="text"
                    value={uf}
                    disabled={!canEdit}
                    maxLength={2}
                    onChange={(e) => setUf(e.target.value.toUpperCase())}
                    placeholder="PR"
                    className="w-full border-2 border-[#0B0C0C] bg-white px-3 py-2 font-mono-num text-[14px] font-semibold uppercase text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3]"
                  />
                </div>
              </div>

              <div>
                <label
                  htmlFor="ibge-input"
                  className="mb-1 block text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]"
                >
                  Códigos IBGE dos Municípios (CSV · vazio = UF inteira)
                </label>
                <input
                  id="ibge-input"
                  type="text"
                  value={ibgeText}
                  disabled={!canEdit}
                  onChange={(e) => setIbgeText(e.target.value)}
                  placeholder="4119905, 4104907, 4104659"
                  className="w-full border-2 border-[#0B0C0C] bg-white px-3 py-2 font-mono-num text-[13px] text-[#0B0C0C] focus:outline-none focus:ring-2 focus:ring-[#1D70B8] disabled:bg-[#F3F3F3]"
                />
                <p className="mt-1 font-mono-num text-[12px] text-[#505A5F]">
                  {parsedIBGEs.length === 0
                    ? `Escopo atual: toda a UF ${uf || "PR"}`
                    : `Escopo atual: ${parsedIBGEs.length} municípios IBGE selecionados`}
                </p>
              </div>
            </div>
          </section>
        </div>

        {/* Direita (7 cols): Taxonomia de Nichos */}
        <section className="border border-[#CECECE] bg-white p-5 lg:col-span-7">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#CECECE] pb-3.5">
            <h2 className="text-[16px] font-bold text-[#0B0C0C]">
              3. Nichos B2B Habilitados ({enabledNiches.length}/
              {niches.length || 8})
            </h2>
            {canEdit ? (
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() =>
                    setEnabledNiches(allSlugs.length ? allSlugs : enabledNiches)
                  }
                  className="border border-[#CECECE] bg-[#F3F3F3] px-2.5 py-1 text-[12px] font-semibold text-[#0B0C0C] hover:border-[#0B0C0C] cursor-pointer"
                >
                  Todos (8)
                </button>
                <button
                  type="button"
                  onClick={() =>
                    setEnabledNiches(["suprimentos", "ti_software", "facilities"])
                  }
                  className="border border-[#CECECE] bg-[#F3F3F3] px-2.5 py-1 text-[12px] font-semibold text-[#0B0C0C] hover:border-[#0B0C0C] cursor-pointer"
                >
                  Foco Suprimentos &amp; TI
                </button>
              </div>
            ) : null}
          </div>

          <div className="pt-4">
            {isLoading ? (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {Array.from({ length: 8 }).map((_, i) => (
                  <Skeleton key={i} className="h-24 w-full" />
                ))}
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {niches.map((niche) => {
                  const active = enabledNiches.includes(niche.slug);
                  const Icon = NICHE_ICONS[niche.slug] ?? Box;
                  const hasVertical = niche.vertical_modules.length > 0;
                  return (
                    <button
                      key={niche.slug}
                      type="button"
                      disabled={!canEdit}
                      onClick={() => toggleNiche(niche.slug)}
                      className={cn(
                        "flex flex-col justify-between border p-3.5 text-left transition-colors",
                        canEdit
                          ? "cursor-pointer"
                          : "cursor-not-allowed opacity-75",
                        active
                          ? "border-[#1D70B8] bg-[#F4F8FB]"
                          : "border-[#CECECE] bg-white hover:border-[#0B0C0C]",
                      )}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span
                            className={cn(
                              "inline-flex h-7 w-7 shrink-0 items-center justify-center border",
                              active
                                ? "border-[#8EB8DC] bg-white text-[#1A65A6]"
                                : "border-[#CECECE] bg-[#F3F3F3] text-[#505A5F]",
                            )}
                          >
                            <Icon size={14} strokeWidth={1.75} />
                          </span>
                          <span className="text-[13px] font-bold text-[#0B0C0C]">
                            {niche.short_label}
                          </span>
                        </div>
                        <span
                          className={cn(
                            "inline-flex h-5 w-5 shrink-0 items-center justify-center border",
                            active
                              ? "border-[#1D70B8] bg-[#1D70B8] text-white"
                              : "border-[#CECECE] bg-white text-transparent",
                          )}
                        >
                          <Check size={12} strokeWidth={2.5} />
                        </span>
                      </div>

                      <p className="mt-2 line-clamp-2 text-[12px] leading-relaxed text-[#484949]">
                        {niche.description}
                      </p>

                      <div className="mt-2.5 flex flex-wrap items-center gap-1">
                        {hasVertical ? (
                          <span
                            className={cn(
                              "px-2 py-0.5 text-[11px] font-semibold",
                              active
                                ? "bg-[#CCE2D8] text-[#005A30]"
                                : "bg-[#F3F3F3] text-[#505A5F]",
                            )}
                          >
                            Módulo {niche.vertical_modules.join(", ")}
                          </span>
                        ) : (
                          <span className="font-mono-num text-[11px] text-[#505A5F]">
                            {niche.keywords.slice(0, 3).join(" · ")}
                          </span>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
