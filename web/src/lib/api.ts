const API_BASE = (process.env.NEXT_PUBLIC_API_BASE_URL ?? "").replace(/\/+$/, "");

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });

  if (!res.ok) {
    let msg = `Erro HTTP ${res.status}`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body?.error) msg = body.error;
    } catch {
      // ignora erro de parse em respostas nao-JSON
    }
    throw new ApiError(res.status, msg);
  }

  return (await res.json()) as T;
}

export type Role = "admin" | "analyst" | "viewer";

export interface AuthPrincipal {
  user_id: string;
  tenant_id: string;
  email: string;
  name: string;
  role: Role;
}

export interface HealthResponse {
  status: string;
  auth: boolean;
  time: string;
}

export interface RegionalKPIs {
  total_editais: number | string;
  volume_estimado: number;
  volume_homologado: number;
  municipios_ativos: number | string;
  orgaos_ativos: number | string;
}

export interface RegionalTenderRow {
  numero_controle_pncp: string;
  orgao_cnpj: string;
  orgao_razao_social: string;
  uf: string;
  codigo_ibge: string;
  municipio_nome: string;
  modalidade_nome: string;
  situacao_nome: string;
  objeto_compra: string;
  nicho?: string;
  nicho_label?: string;
  valor_total_estimado: number;
  valor_total_homologado: number;
  data_publicacao: string;
  has_me_epp_benefit?: boolean;
  me_epp_benefit_label?: string;
  me_epp_exclusivo_itens?: number;
  cota_reservada_itens?: number;
  has_orcamento_sigiloso?: boolean;
  total_itens?: number;
  me_epp_avg_item_value?: number;
  prazo_entrega_dias?: number | null;
  amostra_exigida?: boolean | null;
  disputa_tipo?: string;
}

export interface NicheBreakdownItem {
  slug: string;
  label: string;
  count: number;
  volume_estimado: number;
}

export interface NicheDefinition {
  slug: string;
  label: string;
  short_label: string;
  description: string;
  vertical_modules: string[];
  keywords: string[];
}

export interface TaxonomyNichesResponse {
  count: number;
  niches: NicheDefinition[];
}

export interface TenantWorkspace {
  tenant_id: string;
  region_name: string;
  uf: string;
  ibge_codes: string[];
  enabled_niches: string[];
  tax_rate_pct?: number;
  is_default: boolean;
  updated_at?: string;
}

export interface TenantWorkspaceInput {
  region_name: string;
  uf: string;
  ibge_codes: string[];
  enabled_niches: string[];
  tax_rate_pct?: number;
}

export interface EditalItemRow {
  item_key: string;
  numero_controle_pncp: string;
  numero_item: number;
  descricao: string;
  material_ou_servico: string;
  codigo_catmat: string;
  unidade_medida: string;
  quantidade: number;
  valor_unitario_estimado: number;
  valor_total_estimado: number;
  criterio_julgamento: string;
  uf: string;
  codigo_ibge: string;
  ingested_at: string;
  tipo_beneficio_nome?: string;
  is_me_epp_exclusivo?: number;
  is_cota_reservada?: number;
  orcamento_sigiloso?: number;
}

export interface TenderItemsResponse {
  numero_controle_pncp: string;
  count: number;
  items: EditalItemRow[];
  query_ms: number;
}

export interface AuditFinding {
  key: string; // prazo_entrega | local_entrega | amostra | atestado_tecnico | prazo_pagamento | garantia_validade
  label: string;
  found: boolean;
  page?: number;
  clause?: string;
  highlight?: string;
  snippet?: string;
  risk_level: "ok" | "attention" | "unknown";
}

export interface ExtractedEditalItem {
  numero_item: number;
  descricao: string;
  unidade_medida?: string;
  quantidade?: number;
  valor_unitario?: number;
  valor_total?: number;
}

export interface CategorySignal {
  key: string;
  label: string;
  value: string;
  status: "ok" | "attention" | "blocker" | "unknown";
  page?: number;
  clause?: string;
}

export interface StructuredEditalSummary {
  objeto_resumido?: string;
  prazo_entrega_dias?: number | null;
  prazo_entrega_tipo?: string;
  frete_modalidade?: string;
  local_entrega_endereco?: string;
  amostra_exigida?: boolean | null;
  atestado_tecnico_exigido?: boolean | null;
  prazo_pagamento_dias?: number | null;
  pagamento_condicao?: string;
  garantia_meses?: number | null;
  validade_produto?: string;
  validade_proposta_dias?: number | null;
  habilitacao_resumo?: string[];
  alertas_criticos?: string[];
  extracted_items?: ExtractedEditalItem[];
  category_slug?: string;
  category_label?: string;
  category_signals?: CategorySignal[];
  disputa_tipo?: string;
  marca_regra?: string;
}

export interface EditalAuditResult {
  numero_controle_pncp: string;
  source_doc_type: string;
  source_doc_title: string;
  source_url: string;
  container_type: "pdf" | "zip" | "none" | string;
  total_pages: number;
  has_tr_content: boolean;
  found_count: number;
  notice?: string;
  findings: AuditFinding[];
  cached: boolean;
  audited_at: string;
  extraction_engine?: string;
  llm_model?: string;
  structured?: StructuredEditalSummary | null;
  items_populated?: number;
}

export interface TopItemRankingRow {
  codigo_catmat: string;
  descricao: string;
  nicho: string;
  nicho_label: string;
  amostras: number | string;
  p25: number;
  mediana: number;
  p75: number;
  volume_total: number;
  fonte: string;
}

export interface RegionalRankingsResponse {
  uf: string;
  ibges?: string[];
  niches?: string[];
  top_items: TopItemRankingRow[];
  top_competitors: CompetitorSummary[];
  query_ms: number;
}

export interface OrganHistoryStats {
  orgao_cnpj: string;
  total_editais: number | string;
  volume_estimado_total: number;
  volume_homologado_total: number;
  desconto_medio_pct: number;
  amostras_desconto: number | string;
  top_winners: CompetitorSummary[];
  winners_scope?: "same_niche" | "region_same_niche" | "none" | string;
  winners_scope_label?: string;
}

export interface DecisionVerdict {
  verdict: "GO" | "AVALIAR" | "NO-GO";
  score_total: number;
  liquidity_score: number;
  margin_score: number;
  competition_score: number;
  resumo: string;
  fatores_positivos: string[];
  riscos: string[];
}

export interface EnrichedCompetitor {
  cnpj: string;
  razao_social: string;
  vitorias: number;
  valor_total: number;
  porte?: string;
  municipio?: string;
  uf?: string;
  proximity_level: "local" | "same_state" | "other_state" | "unknown" | string;
  proximity_label?: string;
  capital_social?: number;
  data_inicio_atividade?: string;
  cnae_principal?: string;
  situacao_cadastral?: string;
  shared_partners?: string[];
  is_sanctioned_ceis?: boolean;
  ceis_sanction_summary?: string;
  enriched: boolean;
}

export interface SharedPartnerAlert {
  partner_name: string;
  cnpjs: string[];
}

export interface PaymentExecutionRate {
  codigo_ibge: string;
  ano: number;
  bimestre: number;
  despesas_empenhadas: number;
  despesas_liquidadas: number;
  despesas_pagas: number;
  pct_pago_sobre_liquidado: number;
  status_label: string; // "Pagamento em dia" | "Atenção ao fluxo" | "Risco de retenção"
}

export interface ItemPriceReference {
  numero_item: number;
  match_source: "catmat" | "text_similarity";
  sample_count: number;
  min_price: number;
  p25: number;
  median: number;
  p75: number;
  max_price: number;
  delta_vs_estimated_pct: number;
  matched_terms?: string[];
}

export interface TenderDossierResponse {
  tender: RegionalTenderRow;
  items: EditalItemRow[];
  fiscal_score?: FiscalScoreRow;
  payment_execution?: PaymentExecutionRate;
  organ_history: OrganHistoryStats;
  enriched_winners?: EnrichedCompetitor[];
  shared_partners_alerts?: SharedPartnerAlert[];
  price_references?: ItemPriceReference[];
  decision: DecisionVerdict;
  query_ms: number;
}

export type DecisionStatus = "watching" | "bidding" | "won" | "discarded";

export interface DecisionSimulationItem {
  numero_item: number;
  descricao: string;
  quantidade: number;
  estimated_total: number;
  p50_total: number | null;
  cost_total: number;
  bid_total: number;
}

export interface DecisionSimulationPayload {
  estimated_total: number;
  cost_total: number;
  bid_total: number;
  margin_pct: number;
  tax_rate_pct?: number;
  freight_total?: number;
  break_even_total?: number;
  selected_item_numbers?: number[];
  items?: DecisionSimulationItem[];
}

export interface DecisionChecklistItem {
  id: string;
  title: string;
  detail: string;
  source: string;
  status: "pending" | "validated";
}

export interface TenderDecisionRecord {
  tenant_id: string;
  numero_controle_pncp: string;
  status: DecisionStatus;
  target_bid_value: number;
  notes: string;
  simulation?: DecisionSimulationPayload;
  checklist?: DecisionChecklistItem[];
  updated_by: string;
  updated_at: string;
}

export interface TenderDecisionInput {
  numero_controle_pncp: string;
  status: DecisionStatus;
  target_bid_value?: number;
  notes?: string;
  simulation?: DecisionSimulationPayload;
  checklist?: DecisionChecklistItem[];
}

export interface ListDecisionsResponse {
  tenant_id: string;
  count: number;
  decisions: TenderDecisionRecord[];
  query_ms: number;
}

export interface ComparedTenderItem {
  tender: RegionalTenderRow;
  items_count: number;
  catmat_items_count: number;
  fiscal_score?: FiscalScoreRow;
  payment_rate_pct?: number;
  payment_rate_label?: string;
  organ_history: OrganHistoryStats;
  decision: DecisionVerdict;
  niche_match: boolean;
  region_match: boolean;
  adherence_score: number;
  highlights: string[];
  has_me_epp_benefit?: boolean;
  me_epp_benefit_label?: string;
  has_orcamento_sigiloso?: boolean;
}

export interface CompareHighlights {
  best_overall: string;
  best_payer: string;
  best_margin: string;
  lowest_competition: string;
}

export interface CompareTendersResponse {
  count: number;
  items: ComparedTenderItem[];
  highlights: CompareHighlights;
  query_ms: number;
}

export interface ExpiringContractRow {
  numero_controle_contrato: string;
  orgao_cnpj: string;
  orgao_razao_social: string;
  uf: string;
  codigo_ibge: string;
  cnpj_fornecedor: string;
  razao_social_fornecedor: string;
  objeto: string;
  valor_global: number;
  data_vigencia_inicio?: string;
  data_vigencia_fim: string;
  dias_para_vencer?: number;
  contrato_orfao_ceis: boolean;
  score_fiscal: number;
  faixa_risco: string;
}

export interface ExpiringContractsResponse {
  uf?: string;
  days: number;
  count: number;
  contracts: ExpiringContractRow[];
  query_ms: number;
}

export interface CMEDRow {
  codigo_catmat: string;
  principio_ativo: string;
  apresentacao: string;
  pmvg_teto: number;
  icms_aliquota: number;
  vigencia_mes: string;
}

export interface CNESRow {
  codigo_ibge: string;
  uf: string;
  municipio_nome: string;
  total_estabelecimentos: number;
  total_leitos_sus: number;
  total_ubs: number;
  equipamentos_diagnostico: number;
  competencia: string;
}

export interface SaudeIntelligenceResponse {
  codigo_catmat: string;
  codigo_ibge: string;
  price_curve?: PriceCurveStats;
  cmed_teto_anvisa?: CMEDRow;
  folga_pmvg_pct?: number;
  dentro_do_teto?: boolean;
  cnes_infraestrutura?: CNESRow;
  query_ms: number;
}

export interface CompetitorSummary {
  cnpj_vencedor: string;
  razao_social: string;
  is_me_epp: number;
  itens_ganhos: number | string;
  valor_total: number;
  ufs_atuacao: number | string;
}

export interface FornecedorRecord {
  cnpj: string;
  razao_social: string;
  porte: string;
  cnae_principal: string;
  uf: string;
  codigo_ibge: string;
  capital_social: number;
  situacao_cadastral: string;
}

export interface SancaoCEISRecord {
  cnpj: string;
  tipo_sancao: string;
  orgao_sancionador: string;
  data_inicio: string;
  data_fim?: string | null;
}

export interface FornecedorProfile {
  found: boolean;
  cadastro?: FornecedorRecord;
  sancoes_ceis: SancaoCEISRecord[];
  tem_sancao: boolean;
}

export interface CompetitorResponse {
  cnpj: string;
  historico_pncp: CompetitorSummary;
  perfil_receita_ceis: FornecedorProfile;
  query_ms: number;
}

export interface RegionalTendersResponse {
  uf: string;
  codigo_ibge?: string;
  ibges?: string[];
  niches?: string[];
  q?: string;
  include_inexigibilidade?: boolean;
  kpis: RegionalKPIs;
  niche_breakdown?: NicheBreakdownItem[];
  tenders: RegionalTenderRow[];
  top_competitors: CompetitorSummary[];
  query_ms: number;
}

export interface PriceCurveStats {
  codigo_catmat: string;
  amostras: number | string;
  min_price: number;
  p25: number;
  median: number;
  p75: number;
  max_price: number;
  total_volume: number;
}

export interface PriceCurveResponse {
  curve: PriceCurveStats;
  uf?: string;
  query_ms: number;
}

export interface FiscalScoreRow {
  codigo_ibge: string;
  municipio_nome: string;
  uf: string;
  exercicio?: number;
  periodo?: number;
  formula_version?: string;
  score: number;
  faixa_risco: string;
  capag_nota: string;
  rap_sobre_rcl_pct?: number;
  cobertura_caixa?: number;
  despesa_pessoal_pct?: number;
  populacao?: number | string;
  fatores_json?: string;
}

export interface OrganFiscalResponse {
  found: boolean;
  score?: FiscalScoreRow;
  fatores?: Record<string, unknown>;
  query_ms: number;
}

export interface CatalogSKUInput {
  sku_code: string;
  codigo_catmat: string;
  ncm?: string;
  descricao_norm: string;
  custo_unitario: number;
  margem_minima_pct?: number;
  min_score_fiscal?: number;
}

export interface OpportunityAlert {
  alert_key: string;
  tenant_id: string;
  sku_code: string;
  numero_controle_pncp: string;
  numero_item: number;
  uf: string;
  codigo_ibge: string;
  descricao_item: string;
  preco_referencia: number;
  custo_unitario: number;
  margem_estimada_pct: number;
  score_fiscal: number;
  faixa_risco: string;
  motivo_match: string;
  created_at: string;
}

export interface AdminUserRecord {
  id: string;
  tenant_id: string;
  email: string;
  name: string;
  role: Role;
  active: boolean;
  created_at: string;
  updated_at: string;
}

export interface AlertsResponse {
  tenant_id: string;
  count: number;
  alerts: OpportunityAlert[];
  query_ms: number;
}

export const b2gApi = {
  health: () => request<HealthResponse>("/healthz"),

  auth: {
    login: (email: string, password: string) =>
      request<{ user: AuthPrincipal }>("/api/v1/auth/login", {
        method: "POST",
        body: JSON.stringify({ email, password }),
      }),
    logout: () =>
      request<{ status: string }>("/api/v1/auth/logout", {
        method: "POST",
      }),
    me: () => request<{ user: AuthPrincipal }>("/api/v1/auth/me"),
  },

  taxonomyNiches: () => request<TaxonomyNichesResponse>("/api/v1/taxonomy/niches"),

  getWorkspace: (tenantId: string) =>
    request<TenantWorkspace>(`/api/v1/tenants/${encodeURIComponent(tenantId)}/workspace`),

  putWorkspace: (tenantId: string, payload: TenantWorkspaceInput) =>
    request<TenantWorkspace>(`/api/v1/tenants/${encodeURIComponent(tenantId)}/workspace`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),

  listDecisions: (tenantId: string, status?: DecisionStatus) => {
    const qs = status ? `?status=${encodeURIComponent(status)}` : "";
    return request<ListDecisionsResponse>(
      `/api/v1/tenants/${encodeURIComponent(tenantId)}/decisions${qs}`,
    );
  },

  putDecision: (tenantId: string, payload: TenderDecisionInput) =>
    request<TenderDecisionRecord>(
      `/api/v1/tenants/${encodeURIComponent(tenantId)}/decisions`,
      {
        method: "PUT",
        body: JSON.stringify(payload),
      },
    ),

  regionTenders: (params?: {
    uf?: string;
    ibge?: string;
    ibges?: string[];
    niches?: string[];
    q?: string;
    me_epp_only?: boolean;
    include_inexigibilidade?: boolean;
    limit?: number;
  }) => {
    const qs = new URLSearchParams();
    if (params?.uf) qs.set("uf", params.uf);
    if (params?.ibge) qs.set("ibge", params.ibge);
    if (params?.ibges && params.ibges.length > 0) qs.set("ibges", params.ibges.join(","));
    if (params?.niches && params.niches.length > 0) qs.set("niches", params.niches.join(","));
    if (params?.q) qs.set("q", params.q);
    if (params?.me_epp_only) qs.set("me_epp_only", "true");
    if (params?.include_inexigibilidade) qs.set("include_inexigibilidade", "true");
    if (params?.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return request<RegionalTendersResponse>(`/api/v1/region/tenders${suffix}`);
  },

  tenderItems: (numeroControle: string) =>
    request<TenderItemsResponse>(
      `/api/v1/tenders/items?numero_controle=${encodeURIComponent(numeroControle)}`,
    ),

  tenderDossier: (numeroControle: string) =>
    request<TenderDossierResponse>(
      `/api/v1/tenders/dossier?numero_controle=${encodeURIComponent(numeroControle)}`,
    ),

  tenderAudit: (numeroControle: string, refresh = false) =>
    request<EditalAuditResult>(
      `/api/v1/tenders/audit?numero_controle=${encodeURIComponent(numeroControle)}${refresh ? "&refresh=true" : ""}`,
    ),

  compareTenders: (numeroControles: string[]) =>
    request<CompareTendersResponse>("/api/v1/tenders/compare", {
      method: "POST",
      body: JSON.stringify({ numero_controles: numeroControles }),
    }),

  regionalRankings: (params?: {
    uf?: string;
    ibges?: string[];
    niches?: string[];
    limit?: number;
  }) => {
    const qs = new URLSearchParams();
    if (params?.uf) qs.set("uf", params.uf);
    if (params?.ibges && params.ibges.length > 0) qs.set("ibges", params.ibges.join(","));
    if (params?.niches && params.niches.length > 0) qs.set("niches", params.niches.join(","));
    if (params?.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return request<RegionalRankingsResponse>(`/api/v1/region/intelligence/rankings${suffix}`);
  },

  priceCurve: (catmat: string, uf?: string) => {
    const qs = new URLSearchParams({ catmat });
    if (uf) qs.set("uf", uf);
    return request<PriceCurveResponse>(`/api/v1/prices/curve?${qs.toString()}`);
  },

  competitor: (cnpj: string) =>
    request<CompetitorResponse>(`/api/v1/competitors/${encodeURIComponent(cnpj)}`),

  organFiscal: (codigoIBGE: string) =>
    request<OrganFiscalResponse>(`/api/v1/organs/${encodeURIComponent(codigoIBGE)}/fiscal`),

  expiringContracts: (params?: { uf?: string; days?: number }) => {
    const qs = new URLSearchParams();
    if (params?.uf) qs.set("uf", params.uf);
    if (params?.days) qs.set("days", String(params.days));
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return request<ExpiringContractsResponse>(`/api/v1/pre-edital/expiring${suffix}`);
  },

  saudeIntelligence: (catmat: string, codigoIBGE: string) => {
    const qs = new URLSearchParams({ catmat, codigo_ibge: codigoIBGE });
    return request<SaudeIntelligenceResponse>(`/api/v1/saude/intelligence?${qs.toString()}`);
  },

  upsertCatalog: (tenantId: string, skus: CatalogSKUInput[]) =>
    request<{ tenant_id: string; upserted: number }>(
      `/api/v1/tenants/${encodeURIComponent(tenantId)}/catalog`,
      {
        method: "POST",
        body: JSON.stringify(skus),
      },
    ),

  listAlerts: (tenantId: string) =>
    request<AlertsResponse>(`/api/v1/tenants/${encodeURIComponent(tenantId)}/alerts`),

  admin: {
    listUsers: (tenantId?: string) => {
      const qs = tenantId ? `?tenant_id=${encodeURIComponent(tenantId)}` : "";
      return request<{ count: number; users: AdminUserRecord[] }>(`/api/v1/admin/users${qs}`);
    },
    createUser: (payload: {
      tenant_id: string;
      tenant_name?: string;
      email: string;
      password: string;
      name: string;
      role: Role;
    }) =>
      request<{ user: AdminUserRecord }>("/api/v1/admin/users", {
        method: "POST",
        body: JSON.stringify(payload),
      }),
    updateUser: (id: string, payload: { name?: string; role?: Role; active?: boolean }) =>
      request<{ user: AdminUserRecord }>(`/api/v1/admin/users/${encodeURIComponent(id)}`, {
        method: "PATCH",
        body: JSON.stringify(payload),
      }),
  },
};
