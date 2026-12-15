import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function PreEditalPage() {
  return (
    <ModulePlaceholder
      title="Radar Pré-Edital & Contratos Órfãos CEIS"
      question="Quais contratos vencem em 60–120 dias e quais têm fornecedor incumbente sancionado no CEIS?"
      endpoint="GET /api/v1/pre-edital/expiring"
      issue="SPE-43 · M8.1"
    />
  );
}
