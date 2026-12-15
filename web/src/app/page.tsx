import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function HomePage() {
  return (
    <ModulePlaceholder
      title="Radar Regional · Campos Gerais (PR)"
      question="O que abriu hoje na região que merece meu clique? (KPIs clicáveis + Abas Abertos/Pré-Edital + Tabela de Triagem com Drawer Master-Detail)."
      endpoint="GET /api/v1/region/tenders"
      issue="SPE-39 · M6.1"
    />
  );
}
