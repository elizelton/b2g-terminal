import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function CatalogPage() {
  return (
    <ModulePlaceholder
      title="Catálogo de SKUs (Margem) & Central de Alertas"
      question="Quais editais dão match com o catálogo do meu tenant respeitando margem mínima e liquidez fiscal?"
      endpoint="POST /api/v1/tenants/{id}/catalog · GET /alerts"
      issue="SPE-44 · M8.2"
    />
  );
}
