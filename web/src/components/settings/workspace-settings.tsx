"use client";

import { useEffect, useMemo, useState } from "react";
import {
  Box,
  Check,
  Cpu,
  GraduationCap,
  HardHat,
  HeartPulse,
  Lock,
  MapPin,
  Save,
  SlidersHorizontal,
  Sparkles,
  Truck,
  Utensils,
  type LucideIcon,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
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
    ibge_codes: ["4119905", "4104907", "4104659", "4117701", "4127106", "4112009", "4101309"],
    subtitle: "Ponta Grossa, Castro, Carambeí, Palmeira, Telêmaco Borba, Jaguariaíva, Arapoti",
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

export function WorkspaceSettings() {
  const { user, hasRole } = useAuth();
  const { workspace, niches, isLoading, isSaving, saveWorkspace } = useWorkspace();
  const canEdit = hasRole("analyst", "admin");

  const [regionName, setRegionName] = useState(workspace.region_name);
  const [uf, setUf] = useState(workspace.uf);
  const [ibgeText, setIbgeText] = useState(workspace.ibge_codes.join(", "));
  const [enabledNiches, setEnabledNiches] = useState<string[]>(workspace.enabled_niches);
  const [feedback, setFeedback] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  useEffect(() => {
    setRegionName(workspace.region_name);
    setUf(workspace.uf);
    setIbgeText(workspace.ibge_codes.join(", "));
    setEnabledNiches(workspace.enabled_niches);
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
        if (prev.length === 1) return prev; // manter ao menos 1 nicho ativo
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
    try {
      const saved = await saveWorkspace({
        region_name: regionName.trim() || `Macrorregião · ${uf.trim().toUpperCase()}`,
        uf: uf.trim().toUpperCase(),
        ibge_codes: parsedIBGEs,
        enabled_niches: enabledNiches,
      });
      setFeedback({
        type: "ok",
        text: `Workspace "${saved.region_name}" salvo (${saved.enabled_niches.length} nichos ativos). Sidebar e Radar atualizados.`,
      });
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : "Erro ao salvar workspace";
      setFeedback({ type: "err", text: msg });
    }
  };

  const allSlugs = useMemo(() => niches.map((n) => n.slug), [niches]);

  return (
    <div className="flex flex-col gap-5">
      {/* Header (1 Tela = 1 Pergunta) */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <SlidersHorizontal size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
              Workspace · Macrorregião &amp; Nichos B2B
            </h1>
            <p className="font-mono-num text-[11px] text-text-muted">
              TENANT {user?.tenant_id ?? "—"} · DEFINE ONDE E EM QUAIS NICHOS SUA EMPRESA COMPETE
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {!canEdit ? (
            <Badge variant="neutral">
              <Lock size={11} strokeWidth={1.5} />
              Somente leitura (viewer)
            </Badge>
          ) : (
            <Button
              size="sm"
              onClick={() => void handleSave()}
              disabled={isSaving || enabledNiches.length === 0}
            >
              <Save size={13} strokeWidth={1.5} />
              {isSaving ? "Salvando..." : "Salvar Workspace"}
            </Button>
          )}
        </div>
      </div>

      {feedback ? (
        <div
          className={cn(
            "rounded-md border px-3.5 py-2.5 text-[13px]",
            feedback.type === "ok"
              ? "border-positive/40 bg-positive/10 text-positive"
              : "border-critical/40 bg-critical/10 text-critical",
          )}
        >
          {feedback.text}
        </div>
      ) : null}

      {/* Bento Grid 12-col */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        {/* Esquerda (5 cols): Macrorregião */}
        <Card className="lg:col-span-5">
          <CardHeader className="border-b border-border-default pb-3">
            <CardTitle className="flex items-center gap-2 text-[14px]">
              <MapPin size={15} strokeWidth={1.5} className="text-action" />
              1. Macrorregião de Atuação
            </CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-4 pt-4">
            <div className="flex flex-col gap-1.5">
              <span className="text-[11px] font-medium uppercase tracking-wider text-text-muted">
                Presets Regionais
              </span>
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
                        "flex flex-col items-start rounded-md border px-3 py-2 text-left transition-colors",
                        canEdit ? "cursor-pointer" : "cursor-not-allowed opacity-70",
                        selected
                          ? "border-action bg-action/10"
                          : "border-border-default bg-canvas hover:border-border-strong",
                      )}
                    >
                      <div className="flex w-full items-center justify-between gap-2">
                        <span className="text-[13px] font-medium text-text-primary">
                          {preset.region_name}
                        </span>
                        <Badge variant={selected ? "action" : "neutral"}>
                          {preset.ibge_codes.length > 0
                            ? `${preset.ibge_codes.length} mun.`
                            : `UF ${preset.uf}`}
                        </Badge>
                      </div>
                      <span className="mt-0.5 text-[11px] text-text-muted">
                        {preset.subtitle}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="h-px bg-border-default" />

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div className="sm:col-span-2">
                <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                  Nome da Região (Topbar)
                </label>
                <Input
                  value={regionName}
                  disabled={!canEdit}
                  onChange={(e) => setRegionName(e.target.value)}
                  placeholder="Ex: Campos Gerais · PR"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                  UF
                </label>
                <Input
                  value={uf}
                  disabled={!canEdit}
                  maxLength={2}
                  onChange={(e) => setUf(e.target.value.toUpperCase())}
                  placeholder="PR"
                  className="font-mono-num uppercase"
                />
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-text-muted">
                Códigos IBGE dos Municípios (CSV · vazio = UF inteira)
              </label>
              <Input
                value={ibgeText}
                disabled={!canEdit}
                onChange={(e) => setIbgeText(e.target.value)}
                placeholder="4119905, 4104907, 4104659"
                className="font-mono-num text-[12px]"
              />
              <p className="mt-1 font-mono-num text-[11px] text-text-muted">
                {parsedIBGEs.length === 0
                  ? `Escopo atual: toda a UF ${uf || "PR"}`
                  : `Escopo atual: ${parsedIBGEs.length} municípios IBGE selecionados`}
              </p>
            </div>
          </CardContent>
        </Card>

        {/* Direita (7 cols): Taxonomia de 8 Nichos B2B */}
        <Card className="lg:col-span-7">
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
            <CardTitle className="text-[14px]">
              2. Nichos B2B Habilitados ({enabledNiches.length}/{niches.length || 8})
            </CardTitle>
            {canEdit ? (
              <div className="flex items-center gap-1.5">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setEnabledNiches(allSlugs.length ? allSlugs : enabledNiches)}
                >
                  Todos (8)
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setEnabledNiches(["obras_engenharia", "frota_logistica"])}
                >
                  Obras &amp; Frota
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setEnabledNiches(["saude"])}
                >
                  Apenas Saúde
                </Button>
              </div>
            ) : null}
          </CardHeader>
          <CardContent className="pt-4">
            {isLoading ? (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                {Array.from({ length: 8 }).map((_, i) => (
                  <Skeleton key={i} className="h-24 w-full" />
                ))}
              </div>
            ) : (
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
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
                        "flex flex-col justify-between rounded-md border p-3 text-left transition-colors",
                        canEdit ? "cursor-pointer" : "cursor-not-allowed opacity-75",
                        active
                          ? "border-action bg-action/10"
                          : "border-border-default bg-canvas hover:border-border-strong",
                      )}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span
                            className={cn(
                              "inline-flex h-7 w-7 shrink-0 items-center justify-center rounded border",
                              active
                                ? "border-action/40 bg-action/15 text-action"
                                : "border-border-default bg-surface text-text-muted",
                            )}
                          >
                            <Icon size={14} strokeWidth={1.5} />
                          </span>
                          <span className="text-[13px] font-medium text-text-primary">
                            {niche.short_label}
                          </span>
                        </div>
                        <span
                          className={cn(
                            "inline-flex h-5 w-5 shrink-0 items-center justify-center rounded border",
                            active
                              ? "border-action bg-action text-canvas"
                              : "border-border-default bg-surface text-transparent",
                          )}
                        >
                          <Check size={12} strokeWidth={2.5} />
                        </span>
                      </div>

                      <p className="mt-2 line-clamp-2 text-[11px] leading-relaxed text-text-secondary">
                        {niche.description}
                      </p>

                      <div className="mt-2.5 flex flex-wrap items-center gap-1">
                        {hasVertical ? (
                          <Badge variant={active ? "positive" : "neutral"}>
                            Módulo {niche.vertical_modules.join(", ")}
                          </Badge>
                        ) : (
                          <span className="font-mono-num text-[10px] text-text-muted">
                            {niche.keywords.slice(0, 3).join(" · ")}
                          </span>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
