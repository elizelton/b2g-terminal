import { ModulePlaceholder } from "@/components/layout/module-placeholder";

export default function FiscalPage() {
  return (
    <ModulePlaceholder
      title="Score de Liquidez Fiscal & Benchmarking Regional"
      question="O órgão público vai pagar em dia? Comparativo de liquidez SICONFI/CAPAG entre municípios."
      endpoint="GET /api/v1/organs/{codigo_ibge}/fiscal"
      issue="SPE-42 · M7.2"
    />
  );
}
