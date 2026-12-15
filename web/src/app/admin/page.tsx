import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function AdminPage() {
  return (
    <ModulePlaceholder
      title="Administração · Usuários & RBAC"
      question="Gestão multi-tenant de usuários e papéis (admin, analyst, viewer) protegida por RBAC."
      endpoint="GET/POST/PATCH /api/v1/admin/users"
      issue="SPE-45 · Admin"
    />
  );
}
