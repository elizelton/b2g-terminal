"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import {
  Building2,
  CalendarClock,
  Gauge,
  HeartPulse,
  PackageCheck,
  Palette,
  Radar,
  Scale,
  Search,
  Shield,
  Users,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";

interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function CommandPalette({ open, onOpenChange }: CommandPaletteProps) {
  const router = useRouter();
  const { hasRole } = useAuth();
  const [search, setSearch] = useState("");

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        onOpenChange(!open);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onOpenChange]);

  const digits = search.replace(/\D/g, "");
  const isCNPJ = digits.length === 14;
  const isIBGE = digits.length === 7;
  const isCATMAT = digits.length >= 4 && digits.length <= 6;

  const go = (href: string) => {
    onOpenChange(false);
    setSearch("");
    router.push(href);
  };

  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChange}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/65" />
        <DialogPrimitive.Content
          aria-describedby={undefined}
          className="fixed left-1/2 top-[18%] z-50 w-[540px] max-w-[92vw] -translate-x-1/2 focus:outline-none"
        >
          <DialogPrimitive.Title className="sr-only">
            Command Palette de Navegação
          </DialogPrimitive.Title>
          <Command>
            <CommandInput
              value={search}
              onValueChange={setSearch}
              placeholder="Ir para tela ou digitar CNPJ (14d), IBGE (7d) ou CATMAT..."
            />
            <CommandList>
              <CommandEmpty>Nenhum comando encontrado.</CommandEmpty>

              {isCNPJ || isIBGE || isCATMAT ? (
                <CommandGroup heading="Consulta Direta">
                  {isCNPJ ? (
                    <CommandItem onSelect={() => go(`/competitors/?cnpj=${digits}`)}>
                      <Users size={14} strokeWidth={1.5} className="text-action" />
                      <span>Inspecionar Concorrente CNPJ</span>
                      <span className="ml-auto font-mono-num text-[11px] text-text-muted">
                        {digits}
                      </span>
                    </CommandItem>
                  ) : null}
                  {isIBGE ? (
                    <CommandItem onSelect={() => go(`/fiscal/?ibge=${digits}`)}>
                      <Gauge size={14} strokeWidth={1.5} className="text-positive" />
                      <span>Ver Score Fiscal do Município IBGE</span>
                      <span className="ml-auto font-mono-num text-[11px] text-text-muted">
                        {digits}
                      </span>
                    </CommandItem>
                  ) : null}
                  {isCATMAT ? (
                    <CommandItem onSelect={() => go(`/prices/?catmat=${digits}`)}>
                      <Scale size={14} strokeWidth={1.5} className="text-action" />
                      <span>Consultar Curva de Preços CATMAT</span>
                      <span className="ml-auto font-mono-num text-[11px] text-text-muted">
                        {digits}
                      </span>
                    </CommandItem>
                  ) : null}
                </CommandGroup>
              ) : null}

              <CommandGroup heading="Navegação do Terminal">
                <CommandItem onSelect={() => go("/")}>
                  <Radar size={14} strokeWidth={1.5} />
                  <span>Radar Regional · Oportunidades</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/prices/")}>
                  <Scale size={14} strokeWidth={1.5} />
                  <span>Curva de Preços CATMAT & Simulador</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/competitors/")}>
                  <Users size={14} strokeWidth={1.5} />
                  <span>Raio-X de Concorrentes (CNPJ + CEIS)</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/fiscal/")}>
                  <Building2 size={14} strokeWidth={1.5} />
                  <span>Score de Liquidez Fiscal</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/pre-edital/")}>
                  <CalendarClock size={14} strokeWidth={1.5} />
                  <span>Radar Pré-Edital & Órfãos CEIS</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/saude/")}>
                  <HeartPulse size={14} strokeWidth={1.5} />
                  <span>Vertical Saúde (CMED PMVG + CNES)</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/catalog/")}>
                  <PackageCheck size={14} strokeWidth={1.5} />
                  <span>Catálogo de Margem & Alertas</span>
                </CommandItem>
                {hasRole("admin") ? (
                  <CommandItem onSelect={() => go("/admin/")}>
                    <Shield size={14} strokeWidth={1.5} className="text-action" />
                    <span>Administração · Usuários & RBAC</span>
                  </CommandItem>
                ) : null}
              </CommandGroup>

              <CommandGroup heading="Sistema">
                <CommandItem onSelect={() => go("/styleguide/")}>
                  <Palette size={14} strokeWidth={1.5} />
                  <span>Design System · Precision Terminal</span>
                </CommandItem>
                <CommandItem onSelect={() => go("/prices/?catmat=267203&uf=PR")}>
                  <Search size={14} strokeWidth={1.5} />
                  <span>Exemplo: CATMAT 267203 (PR)</span>
                </CommandItem>
              </CommandGroup>
            </CommandList>
          </Command>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}
