"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  Building2,
  CalendarClock,
  ChevronDown,
  ChevronRight,
  ClipboardCheck,
  Command as CommandIcon,
  GitCompareArrows,
  HeartPulse,
  Kanban,
  LogOut,
  PackageCheck,
  PanelLeftClose,
  PanelLeftOpen,
  Radar,
  Scale,
  Search,
  Shield,
  SlidersHorizontal,
  Users,
  type LucideIcon,
} from "lucide-react";
import { CommandPalette } from "@/components/layout/command-palette";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { b2gApi, type Role } from "@/lib/api";
import { cn } from "@/lib/utils";

interface NavItem {
  href: string;
  label: string;
  shortLabel: string;
  icon: LucideIcon;
  roles?: Role[];
  requiredNiche?: string;
}

const PRIMARY_NAV: NavItem[] = [
  { href: "/", label: "Oportunidades", shortLabel: "Oportunidades", icon: Radar },
  { href: "/compare/", label: "Comparar", shortLabel: "Comparar", icon: GitCompareArrows },
  { href: "/pipeline/", label: "Funil", shortLabel: "Funil", icon: Kanban },
  { href: "/settings/", label: "Configurações", shortLabel: "Config.", icon: SlidersHorizontal },
];

const SECONDARY_NAV: NavItem[] = [
  { href: "/analyze/", label: "Análise Guiada", shortLabel: "Analisar", icon: ClipboardCheck },
  { href: "/prices/", label: "Curva de Preços", shortLabel: "Preços", icon: Scale },
  { href: "/competitors/", label: "Concorrentes", shortLabel: "Concorrentes", icon: Users },
  { href: "/fiscal/", label: "Liquidez Fiscal", shortLabel: "Fiscal", icon: Building2 },
  { href: "/pre-edital/", label: "Pré-Edital", shortLabel: "Pré-Edital", icon: CalendarClock },
  {
    href: "/saude/",
    label: "Vertical Saúde",
    shortLabel: "Saúde",
    icon: HeartPulse,
    requiredNiche: "saude",
  },
  { href: "/catalog/", label: "Catálogo & Alertas", shortLabel: "Catálogo", icon: PackageCheck },
  {
    href: "/admin/",
    label: "Admin · RBAC",
    shortLabel: "Admin",
    icon: Shield,
    roles: ["admin"],
  },
];

const FULLSCREEN_PATHS = ["/login", "/styleguide"];

function cleanPath(p: string): string {
  return p.replace(/\/+$/, "") || "/";
}

function roleBadgeVariant(role: Role) {
  if (role === "admin") return "action" as const;
  if (role === "analyst") return "positive" as const;
  return "neutral" as const;
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? "/";
  const current = cleanPath(pathname);
  const [collapsed, setCollapsed] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [toolsOpen, setToolsOpen] = useState(false);
  const { user, isLoading, hasRole, logout } = useAuth();
  const { workspace, isNicheEnabled } = useWorkspace();

  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => b2gApi.health(),
    refetchInterval: 30_000,
  });

  if (FULLSCREEN_PATHS.includes(current)) {
    return <>{children}</>;
  }

  const filterNav = (items: NavItem[]) =>
    items.filter((item) => {
      if (item.roles && !hasRole(...item.roles)) return false;
      if (item.requiredNiche && !isNicheEnabled(item.requiredNiche)) return false;
      return true;
    });

  const visiblePrimary = filterNav(PRIMARY_NAV);
  const visibleSecondary = filterNav(SECONDARY_NAV);
  const isSecondaryActive = visibleSecondary.some((item) => cleanPath(item.href) === current);
  const showTools = toolsOpen || isSecondaryActive;
  const activeNav =
    [...visiblePrimary, ...visibleSecondary].find((item) => cleanPath(item.href) === current) ??
    visiblePrimary[0];

  return (
    <div className="flex min-h-screen bg-canvas">
      {/* Sidebar */}
      <aside
        className={cn(
          "sticky top-0 flex h-screen shrink-0 flex-col border-r border-border-default bg-surface transition-[width] duration-150",
          collapsed ? "w-14" : "w-56",
        )}
      >
        {/* Brand */}
        <div className="flex h-12 items-center justify-between border-b border-border-default px-3">
          <Link
            href="/"
            className="flex items-center gap-2 overflow-hidden text-[13px] font-semibold tracking-[-0.01em] text-text-primary"
          >
            <Radar size={16} strokeWidth={1.5} className="shrink-0 text-action" />
            {!collapsed ? <span className="truncate">B2G Terminal</span> : null}
          </Link>
          <button
            type="button"
            onClick={() => setCollapsed((v) => !v)}
            aria-label={collapsed ? "Expandir menu" : "Recolher menu"}
            className="inline-flex h-6 w-6 items-center justify-center rounded text-text-muted hover:bg-elevated hover:text-text-primary cursor-pointer"
          >
            {collapsed ? (
              <PanelLeftOpen size={14} strokeWidth={1.5} />
            ) : (
              <PanelLeftClose size={14} strokeWidth={1.5} />
            )}
          </button>
        </div>

        {/* Navigation */}
        <nav className="flex flex-1 flex-col gap-0.5 overflow-y-auto p-2">
          {!collapsed ? (
            <div className="px-2 pb-1 pt-0.5 text-[10px] font-medium uppercase tracking-wider text-text-muted">
              Fluxo Principal
            </div>
          ) : null}
          {visiblePrimary.map((item) => {
            const Icon = item.icon;
            const active = cleanPath(item.href) === current;
            return (
              <Link
                key={item.href}
                href={item.href}
                title={collapsed ? item.label : undefined}
                className={cn(
                  "flex h-8 items-center gap-2.5 rounded-md px-2 text-[13px] transition-colors",
                  active
                    ? "bg-elevated font-medium text-text-primary shadow-[inset_2px_0_0_0_var(--semantic-action)]"
                    : "text-text-secondary hover:bg-elevated/60 hover:text-text-primary",
                )}
              >
                <Icon
                  size={15}
                  strokeWidth={1.5}
                  className={cn("shrink-0", active ? "text-action" : "text-text-muted")}
                />
                {!collapsed ? <span className="truncate">{item.label}</span> : null}
              </Link>
            );
          })}

          {/* Consultas Avulsas (recolhível) */}
          <div className="mt-3 border-t border-border-default/60 pt-2">
            {!collapsed ? (
              <button
                type="button"
                onClick={() => setToolsOpen((v) => !v)}
                className="flex w-full items-center justify-between rounded px-2 py-1 text-[10px] font-medium uppercase tracking-wider text-text-muted hover:text-text-secondary cursor-pointer"
              >
                <span>Consultas Avulsas</span>
                {showTools ? (
                  <ChevronDown size={12} strokeWidth={1.5} />
                ) : (
                  <ChevronRight size={12} strokeWidth={1.5} />
                )}
              </button>
            ) : null}

            {showTools || collapsed ? (
              <div className="mt-0.5 flex flex-col gap-0.5">
                {visibleSecondary.map((item) => {
                  const Icon = item.icon;
                  const active = cleanPath(item.href) === current;
                  return (
                    <Link
                      key={item.href}
                      href={item.href}
                      title={collapsed ? item.label : undefined}
                      className={cn(
                        "flex h-8 items-center gap-2.5 rounded-md px-2 text-[12px] transition-colors",
                        active
                          ? "bg-elevated font-medium text-text-primary shadow-[inset_2px_0_0_0_var(--semantic-action)]"
                          : "text-text-muted hover:bg-elevated/60 hover:text-text-primary",
                      )}
                    >
                      <Icon
                        size={14}
                        strokeWidth={1.5}
                        className={cn("shrink-0", active ? "text-action" : "text-text-muted")}
                      />
                      {!collapsed ? <span className="truncate">{item.label}</span> : null}
                    </Link>
                  );
                })}
              </div>
            ) : null}
          </div>
        </nav>

        {/* User Footer */}
        <div className="border-t border-border-default p-2.5">
          {isLoading ? (
            <Skeleton className="h-9 w-full" />
          ) : user ? (
            <div className="flex items-center justify-between gap-2">
              {!collapsed ? (
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[12px] font-medium text-text-primary">
                    {user.name}
                  </div>
                  <div className="mt-0.5 flex items-center gap-1.5">
                    <Badge variant={roleBadgeVariant(user.role)}>{user.role}</Badge>
                    <span className="truncate font-mono-num text-[10px] text-text-muted">
                      {user.tenant_id}
                    </span>
                  </div>
                </div>
              ) : null}
              <Button
                variant="ghost"
                size="icon"
                onClick={() => void logout()}
                title="Sair"
                aria-label="Sair"
              >
                <LogOut size={14} strokeWidth={1.5} />
              </Button>
            </div>
          ) : (
            <Link href="/login/" className="block">
              <Button variant="outline" size="sm" className="w-full">
                {collapsed ? "→" : "Entrar"}
              </Button>
            </Link>
          )}
        </div>
      </aside>

      {/* Main Column */}
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Topbar */}
        <header className="sticky top-0 z-20 flex h-12 items-center justify-between gap-3 border-b border-border-default bg-surface px-5">
          <div className="flex items-center gap-2 text-[13px]">
            <Link
              href="/settings/"
              title="Configurar Macrorregião e Nichos"
              className="inline-flex items-center gap-1.5 rounded px-1.5 py-0.5 text-text-muted transition-colors hover:bg-elevated hover:text-text-primary"
            >
              <span>{workspace.region_name}</span>
              {workspace.enabled_niches.length > 0 && workspace.enabled_niches.length < 8 ? (
                <span className="font-mono-num text-[10px] text-action">
                  ({workspace.enabled_niches.length}/8 nichos)
                </span>
              ) : null}
            </Link>
            <span className="text-text-muted">/</span>
            <span className="font-medium text-text-primary">
              {activeNav?.label ?? "Terminal"}
            </span>
          </div>

          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => setCmdOpen(true)}
              className="flex h-8 w-56 items-center justify-between rounded-md border border-border-default bg-canvas px-2.5 text-[12px] text-text-muted transition-colors hover:border-border-strong hover:text-text-secondary cursor-pointer"
            >
              <span className="inline-flex items-center gap-1.5 truncate">
                <Search size={13} strokeWidth={1.5} />
                <span>Buscar rota, CNPJ, CATMAT...</span>
              </span>
              <span className="inline-flex items-center gap-0.5 font-mono-num text-[10px] text-text-muted">
                <CommandIcon size={10} strokeWidth={1.5} />K
              </span>
            </button>

            {health.isSuccess ? (
              <Badge variant="positive">
                <Activity size={11} strokeWidth={1.75} />
                API OK
              </Badge>
            ) : (
              <Badge variant="warning">API Offline</Badge>
            )}
          </div>
        </header>

        {/* Content */}
        <main className="mx-auto w-full max-w-[1600px] flex-1 p-5">{children}</main>
      </div>

      <CommandPalette open={cmdOpen} onOpenChange={setCmdOpen} />
    </div>
  );
}
