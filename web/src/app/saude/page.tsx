import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function SaudePage() {
  return (
    <ModulePlaceholder
      title="Vertical Saúde · CMED PMVG & CNES"
      question="Qual a folga até o preço teto regulatório ANVISA (PMVG) e a capacidade hospitalar (CNES) do município?"
      endpoint="GET /api/v1/saude/intelligence"
      issue="SPE-43 · M8.1"
    />
  );
}
