import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function PricesPage() {
  return (
    <ModulePlaceholder
      title="Curva de Preços CATMAT & Simulador de Lance"
      question="Qual preço unitário eu devo ofertar para ganhar com margem dentro da curva histórica p25/p50/p75?"
      endpoint="GET /api/v1/prices/curve?catmat=...&uf=..."
      issue="SPE-41 · M7.1"
    />
  );
}
