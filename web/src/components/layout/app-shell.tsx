"use client";

import { Suspense, useEffect, useRef, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Building2,
  CalendarClock,
  ChevronDown,
  Command as CommandIcon,
  GitCompareArrows,
  HeartPulse,
  Kanban,
  LayoutGrid,
  LogOut,
  PackageCheck,
  Scale,
  Shield,
  SlidersHorizontal,
  Users,
  type LucideIcon,
} from "lucide-react";
import { CommandPalette } from "@/components/layout/command-palette";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { b2gApi, type Role } from "@/lib/api";
import { cn } from "@/lib/utils";

interface WorkspaceLinkItem {
  href: string;
  label: string;
  icon: LucideIcon;
  roles?: Role[];
  requiredNiche?: string;
}

const WORKSPACE_LINKS: WorkspaceLinkItem[] = [
  { href: "/pipeline/", label: "Funil", icon: Kanban },
  { href: "/compare/", label: "Comparar", icon: GitCompareArrows },
  { href: "/pre-edital/", label: "Pré-Edital", icon: CalendarClock },
  { href: "/settings/", label: "Configurações", icon: SlidersHorizontal },
  {
    href: "/admin/",
    label: "Admin",
    icon: Shield,
    roles: ["admin"],
  },
];

const EXTRA_TOOLS: WorkspaceLinkItem[] = [
  { href: "/prices/", label: "Curva de Preços", icon: Scale },
  { href: "/competitors/", label: "Concorrentes", icon: Users },
  { href: "/fiscal/", label: "Liquidez Fiscal", icon: Building2 },
  {
    href: "/saude/",
    label: "Vertical Saúde",
    icon: HeartPulse,
    requiredNiche: "saude",
  },
  { href: "/catalog/", label: "Catálogo & Alertas", icon: PackageCheck },
];

const FULLSCREEN_PATHS = ["/login", "/styleguide"];

function cleanPath(p: string): string {
  return p.replace(/\/+$/, "") || "/";
}

function DecisionStepperInner({ current }: { current: string }) {
  const searchParams = useSearchParams();
  const rawStep = (searchParams.get("step") || "").toLowerCase();
  const tenderId = (searchParams.get("id") || "").trim();

  if (
    current === "/analyze" &&
    (rawStep === "confirmed" || rawStep === "prepare")
  ) {
    const currentLabel =
      rawStep === "confirmed"
        ? "Decisão registrada"
        : "Preparação da proposta";

    return (
      <nav
        aria-label="Navegação pós-decisão"
        className="flex h-16 items-center gap-2.5 overflow-x-auto text-[13px]"
      >
        <Link
          href="/pipeline/"
          className="font-semibold uppercase tracking-[0.04em] text-[#1A65A6] hover:underline whitespace-nowrap"
        >
          FUNIL DE PROPOSTAS
        </Link>
        <span className="text-[#505A5F]" aria-hidden="true">
          /
        </span>
        <span className="font-bold text-[#0B0C0C] whitespace-nowrap">
          {currentLabel}
        </span>
      </nav>
    );
  }

  const activeKey =
    current === "/"
      ? "triage"
      : current === "/analyze"
        ? rawStep === "simulate"
          ? "simulate"
          : rawStep === "decision"
            ? "decision"
            : "review"
        : null;

  const idPrefix = tenderId ? `id=${encodeURIComponent(tenderId)}&` : "";

  const steps = [
    { key: "triage", num: "01", label: "Triagem", href: "/" },
    {
      key: "review",
      num: "02",
      label: "Revisão do edital",
      href: tenderId ? `/analyze/?id=${encodeURIComponent(tenderId)}` : "/analyze/",
    },
    {
      key: "simulate",
      num: "03",
      label: "Simulação de preço",
      href: `/analyze/?${idPrefix}step=simulate`,
    },
    {
      key: "decision",
      num: "04",
      label: "Decisão",
      href: `/analyze/?${idPrefix}step=decision`,
    },
  ] as const;

  return (
    <nav
      aria-label="Etapas da mesa de decisão"
      className="flex h-16 items-stretch gap-5 overflow-x-auto"
    >
      {steps.map((step) => {
        const isActive = activeKey === step.key;
        return (
          <Link
            key={step.key}
            href={step.href}
            aria-current={isActive ? "step" : undefined}
            className={cn(
              "inline-flex shrink-0 items-center gap-1.5 border-b-[3px] px-1 text-[13px] whitespace-nowrap transition-colors",
              isActive
                ? "border-[#1D70B8] font-semibold text-[#1A65A6]"
                : "border-transparent font-medium text-[#484949] hover:border-[#CECECE] hover:text-[#0B0C0C]",
            )}
          >
            <span
              className={cn(
                "font-mono-num text-[11px]",
                isActive ? "text-[#1A65A6]" : "text-[#505A5F]",
              )}
            >
              {step.num}
            </span>
            <span>{step.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}

function DecisionStepper({ current }: { current: string }) {
  return (
    <Suspense
      fallback={
        <div className="flex h-16 items-center gap-5 text-[13px] text-[#505A5F]">
          <span>01 Triagem</span>
          <span>02 Revisão do edital</span>
          <span>03 Simulação de preço</span>
          <span>04 Decisão</span>
        </div>
      }
    >
      <DecisionStepperInner current={current} />
    </Suspense>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? "/";
  const current = cleanPath(pathname);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const { user, isLoading, hasRole, logout } = useAuth();
  const { workspace, isNicheEnabled } = useWorkspace();

  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => b2gApi.health(),
    refetchInterval: 30_000,
  });

  useEffect(() => {
    if (!menuOpen) return;
    const onPointerDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMenuOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [menuOpen]);

  if (FULLSCREEN_PATHS.includes(current)) {
    return <>{children}</>;
  }

  const filterItems = (items: WorkspaceLinkItem[]) =>
    items.filter((item) => {
      if (item.roles && !hasRole(...item.roles)) return false;
      if (item.requiredNiche && !isNicheEnabled(item.requiredNiche)) return false;
      return true;
    });

  const visibleWorkspace = filterItems(WORKSPACE_LINKS);
  const visibleExtra = filterItems(EXTRA_TOOLS);
  const isDeskRoute = current === "/" || current === "/analyze";

  return (
    <div className="flex min-h-screen flex-col bg-[#FFFFFF] text-[#0B0C0C]">
      <header className="border-b border-[#8EB8DC] bg-[#FFFFFF]">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-x-6 px-6 lg:h-16 lg:flex-nowrap">
          {/* Esquerda: Marca */}
          <Link
            href="/"
            className="flex h-16 shrink-0 flex-col justify-center leading-none"
          >
            <span className="text-[14px] font-bold tracking-tight text-[#0B0C0C]">
              B2G INTELLIGENCE
            </span>
            <span className="mt-1 text-[11px] font-medium uppercase tracking-[0.06em] text-[#484949]">
              MESA DE DECISÃO
            </span>
          </Link>

          {/* Centro: Stepper horizontal nas rotas da mesa (/ e /analyze) */}
          {isDeskRoute ? (
            <div className="order-3 flex w-full items-center justify-start border-t border-[#CECECE]/70 lg:order-none lg:w-auto lg:justify-center lg:border-t-0">
              <DecisionStepper current={current} />
            </div>
          ) : (
            <nav
              aria-label="Navegação rápida"
              className="order-3 flex w-full items-center gap-4 overflow-x-auto border-t border-[#CECECE]/70 py-2 text-[13px] lg:order-none lg:w-auto lg:border-t-0 lg:py-0"
            >
              <Link
                href="/"
                className="font-medium text-[#1A65A6] hover:underline whitespace-nowrap"
              >
                ← Triagem de editais
              </Link>
              <span className="text-[#CECECE]">|</span>
              {visibleWorkspace.map((item) => {
                const active = cleanPath(item.href) === current;
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    className={cn(
                      "whitespace-nowrap transition-colors",
                      active
                        ? "font-semibold text-[#1A65A6] underline decoration-[#1D70B8] decoration-2 underline-offset-4"
                        : "text-[#484949] hover:text-[#0B0C0C]",
                    )}
                  >
                    {item.label}
                  </Link>
                );
              })}
            </nav>
          )}

          {/* Direita: Ferramentas / Workspace + Cmd+K + Health + Sair */}
          <div className="flex shrink-0 items-center gap-2">
            {/* Popover Menu de Ferramentas / Workspace */}
            <div ref={menuRef} className="relative">
              <button
                type="button"
                aria-expanded={menuOpen}
                aria-haspopup="menu"
                onClick={() => setMenuOpen((v) => !v)}
                className={cn(
                  "inline-flex h-8 items-center gap-1.5 rounded border px-2.5 text-[12px] font-medium transition-colors cursor-pointer",
                  menuOpen
                    ? "border-[#0B0C0C] bg-[#F4F8FB] text-[#0B0C0C]"
                    : "border-[#CECECE] bg-white text-[#484949] hover:border-[#0B0C0C] hover:text-[#0B0C0C]",
                )}
              >
                <LayoutGrid size={13} strokeWidth={1.5} className="text-[#1A65A6]" />
                <span className="hidden sm:inline">Workspace</span>
                <ChevronDown size={12} strokeWidth={1.5} />
              </button>

              {menuOpen ? (
                <div
                  role="menu"
                  className="absolute right-0 top-10 z-50 w-64 border border-[#CECECE] bg-white p-1.5 shadow-sm"
                >
                  <div className="border-b border-[#CECECE] px-2.5 py-2">
                    <div className="truncate text-[12px] font-semibold text-[#0B0C0C]">
                      {workspace.region_name}
                    </div>
                    <div className="mt-0.5 flex items-center justify-between text-[11px] text-[#505A5F]">
                      <span>{user ? user.name : "Sessão local"}</span>
                      <span className="font-mono-num uppercase">{workspace.uf}</span>
                    </div>
                  </div>

                  <div className="py-1">
                    <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                      Mesa &amp; Gestão
                    </div>
                    {visibleWorkspace.map((item) => {
                      const Icon = item.icon;
                      const active = cleanPath(item.href) === current;
                      return (
                        <Link
                          key={item.href}
                          href={item.href}
                          role="menuitem"
                          onClick={() => setMenuOpen(false)}
                          className={cn(
                            "flex items-center gap-2.5 px-2.5 py-1.5 text-[13px] transition-colors",
                            active
                              ? "bg-[#F4F8FB] font-semibold text-[#1A65A6]"
                              : "text-[#0B0C0C] hover:bg-[#F3F3F3]",
                          )}
                        >
                          <Icon
                            size={14}
                            strokeWidth={1.5}
                            className={active ? "text-[#1D70B8]" : "text-[#505A5F]"}
                          />
                          <span>{item.label}</span>
                        </Link>
                      );
                    })}
                  </div>

                  <div className="border-t border-[#CECECE] py-1">
                    <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-[0.06em] text-[#505A5F]">
                      Consultas Avulsas
                    </div>
                    {visibleExtra.map((item) => {
                      const Icon = item.icon;
                      const active = cleanPath(item.href) === current;
                      return (
                        <Link
                          key={item.href}
                          href={item.href}
                          role="menuitem"
                          onClick={() => setMenuOpen(false)}
                          className={cn(
                            "flex items-center gap-2.5 px-2.5 py-1.5 text-[12px] transition-colors",
                            active
                              ? "bg-[#F4F8FB] font-semibold text-[#1A65A6]"
                              : "text-[#484949] hover:bg-[#F3F3F3] hover:text-[#0B0C0C]",
                          )}
                        >
                          <Icon
                            size={13}
                            strokeWidth={1.5}
                            className={active ? "text-[#1D70B8]" : "text-[#505A5F]"}
                          />
                          <span>{item.label}</span>
                        </Link>
                      );
                    })}
                  </div>
                </div>
              ) : null}
            </div>

            {/* Botão Command Palette (⌘K) */}
            <button
              type="button"
              onClick={() => setCmdOpen(true)}
              title="Abrir busca rápida (⌘K)"
              aria-label="Abrir busca rápida (Cmd+K)"
              className="inline-flex h-8 items-center gap-1 rounded border border-[#CECECE] bg-[#F3F3F3] px-2 font-mono-num text-[11px] font-medium text-[#484949] transition-colors hover:border-[#0B0C0C] hover:text-[#0B0C0C] cursor-pointer"
            >
              <CommandIcon size={11} strokeWidth={1.75} />
              <span>K</span>
            </button>

            {/* Indicador discreto de health */}
            <span
              title={health.isSuccess ? "API online" : "API indisponível"}
              aria-label={health.isSuccess ? "API online" : "API indisponível"}
              className={cn(
                "inline-flex h-2.5 w-2.5 shrink-0 rounded-full",
                health.isSuccess ? "bg-[#00703C]" : "bg-[#9E1C28]",
              )}
            />

            {/* Sair / Entrar */}
            {isLoading ? null : user ? (
              <button
                type="button"
                onClick={() => void logout()}
                title="Sair"
                aria-label="Sair"
                className="inline-flex h-8 items-center gap-1 rounded border border-transparent px-2 text-[12px] font-medium text-[#484949] transition-colors hover:border-[#CECECE] hover:bg-[#F3F3F3] hover:text-[#0B0C0C] cursor-pointer"
              >
                <LogOut size={13} strokeWidth={1.5} />
                <span className="hidden sm:inline">Sair</span>
              </button>
            ) : (
              <Link
                href="/login/"
                className="inline-flex h-8 items-center rounded border border-[#CECECE] px-2.5 text-[12px] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]"
              >
                Entrar
              </Link>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-6 py-8">{children}</main>

      <CommandPalette open={cmdOpen} onOpenChange={setCmdOpen} />
    </div>
  );
}
