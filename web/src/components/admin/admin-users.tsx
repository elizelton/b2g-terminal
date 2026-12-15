"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, CheckCircle2, Lock, Shield, UserPlus } from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { ApiError, b2gApi, type Role } from "@/lib/api";
import { formatDateBR } from "@/lib/format";

export function AdminUsersView() {
  const { hasRole } = useAuth();
  const queryClient = useQueryClient();
  const isAdmin = hasRole("admin");

  const [tenantId, setTenantId] = useState("default");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Role>("analyst");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  const usersQuery = useQuery({
    queryKey: ["admin-users"],
    queryFn: () => b2gApi.admin.listUsers(),
    enabled: isAdmin,
  });

  const createMut = useMutation({
    mutationFn: () =>
      b2gApi.admin.createUser({
        tenant_id: tenantId.trim(),
        name: name.trim(),
        email: email.trim(),
        password,
        role,
      }),
    onSuccess: () => {
      setMsg({ ok: true, text: "Usuário criado com sucesso." });
      setName("");
      setEmail("");
      setPassword("");
      void queryClient.invalidateQueries({ queryKey: ["admin-users"] });
    },
    onError: (err) => {
      setMsg({
        ok: false,
        text: err instanceof ApiError ? err.message : "Erro ao criar usuário.",
      });
    },
  });

  const toggleActiveMut = useMutation({
    mutationFn: ({ id, active }: { id: string; active: boolean }) =>
      b2gApi.admin.updateUser(id, { active }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin-users"] });
    },
  });

  if (!isAdmin) {
    return (
      <Card className="max-w-lg">
        <CardContent className="flex items-center gap-2.5 py-8 text-[13px] text-text-secondary">
          <Lock size={16} strokeWidth={1.5} className="text-critical" />
          <span>Acesso restrito a administradores (RBAC: admin).</span>
        </CardContent>
      </Card>
    );
  }

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setMsg(null);
    createMut.mutate();
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-2.5">
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
          <Shield size={16} strokeWidth={1.5} className="text-action" />
        </span>
        <div>
          <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
            Administração · Usuários & RBAC
          </h1>
          <span className="font-mono-num text-[11px] text-text-muted">
            GESTÃO MULTI-TENANT (ADMIN / ANALYST / VIEWER)
          </span>
        </div>
      </div>

      <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
        <Card className="lg:col-span-4">
          <CardHeader className="border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <UserPlus size={15} strokeWidth={1.5} className="text-action" />
              <CardTitle>Novo Usuário</CardTitle>
            </div>
          </CardHeader>
          <CardContent className="pt-4">
            <form onSubmit={handleSubmit} className="flex flex-col gap-3">
              <Input
                value={tenantId}
                onChange={(e) => setTenantId(e.target.value)}
                placeholder="Tenant ID (ex: empresa-pg)"
                className="font-mono-num"
                required
              />
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Nome completo"
                required
              />
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="email@empresa.com.br"
                required
              />
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Senha inicial (mín. 6 chars)"
                minLength={6}
                required
              />
              <select
                aria-label="Papel RBAC"
                value={role}
                onChange={(e) => setRole(e.target.value as Role)}
                className="h-8 rounded-md border border-border-default bg-canvas px-2.5 text-[12px] text-text-primary focus:border-action focus:outline-none"
              >
                <option value="viewer">viewer (somente leitura)</option>
                <option value="analyst">analyst (leitura + catálogo)</option>
                <option value="admin">admin (acesso total)</option>
              </select>

              {msg ? (
                <div
                  className={`flex items-center gap-1.5 rounded border px-2.5 py-2 text-[12px] ${
                    msg.ok
                      ? "border-positive/30 bg-positive/10 text-positive"
                      : "border-critical/30 bg-critical/10 text-critical"
                  }`}
                >
                  {msg.ok ? <CheckCircle2 size={13} /> : <AlertTriangle size={13} />}
                  <span>{msg.text}</span>
                </div>
              ) : null}

              <Button type="submit" variant="primary" size="md" disabled={createMut.isPending}>
                <UserPlus size={14} strokeWidth={1.5} />
                {createMut.isPending ? "Criando..." : "Criar Usuário"}
              </Button>
            </form>
          </CardContent>
        </Card>

        <Card className="lg:col-span-8">
          <CardHeader className="border-b border-border-default pb-3">
            <CardTitle>Usuários Cadastrados ({usersQuery.data?.count ?? 0})</CardTitle>
          </CardHeader>
          {usersQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2 pt-4">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </CardContent>
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Usuário</TableHead>
                  <TableHead>Tenant</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead align="right">Ação</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(usersQuery.data?.users ?? []).map((u) => (
                  <TableRow key={u.id}>
                    <TableCell>
                      <div className="font-medium text-text-primary">{u.name}</div>
                      <div className="font-mono-num text-[11px] text-text-muted">
                        {u.email} · {formatDateBR(u.created_at)}
                      </div>
                    </TableCell>
                    <TableCell>
                      <span className="font-mono-num text-[12px] text-text-secondary">
                        {u.tenant_id}
                      </span>
                    </TableCell>
                    <TableCell>
                      <Badge
                        variant={
                          u.role === "admin"
                            ? "action"
                            : u.role === "analyst"
                              ? "positive"
                              : "neutral"
                        }
                      >
                        {u.role}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant={u.active ? "positive" : "critical"}>
                        {u.active ? "Ativo" : "Inativo"}
                      </Badge>
                    </TableCell>
                    <TableCell numeric>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          toggleActiveMut.mutate({ id: u.id, active: !u.active })
                        }
                      >
                        {u.active ? "Desativar" : "Reativar"}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>
      </section>
    </div>
  );
}
