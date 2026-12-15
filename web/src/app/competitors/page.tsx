import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function CompetitorsPage() {
  return (
    <ModulePlaceholder
      title="Raio-X de Concorrentes (CNPJ + CEIS)"
      question="Quem eu estou enfrentando neste edital, qual o histórico de descontos no PNCP e há impedimento CEIS/CNEP?"
      endpoint="GET /api/v1/competitors/{cnpj}"
      issue="SPE-42 · M7.2"
    />
  );
}
