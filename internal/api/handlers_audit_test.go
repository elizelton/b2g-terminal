package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

func TestPopulateEmptyItemsFromAudit(t *testing.T) {
	nc := "76175884000187-1-000042/2026"

	t.Run("popula_quando_clickhouse_vazio", func(t *testing.T) {
		var insertedRows []storage.EditalItemRow

		chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			queryParam := r.URL.Query().Get("query")
			if strings.Contains(queryParam, "INSERT INTO pncp_edital_itens") {
				body, _ := io.ReadAll(r.Body)
				for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
					if strings.TrimSpace(line) == "" {
						continue
					}
					var row storage.EditalItemRow
					if err := json.Unmarshal([]byte(line), &row); err != nil {
						t.Fatalf("decode inserted row: %v", err)
					}
					insertedRows = append(insertedRows, row)
				}
				w.WriteHeader(http.StatusOK)
				return
			}

			sqlBytes, _ := io.ReadAll(r.Body)
			sqlStr := string(sqlBytes)
			switch {
			case strings.Contains(sqlStr, "FROM pncp_edital_itens"):
				w.WriteHeader(http.StatusOK)
			case strings.Contains(sqlStr, "FROM pncp_contratacoes"):
				_ = json.NewEncoder(w).Encode(storage.RegionalTenderRow{
					NumeroControlePNCP: nc,
					UF:                 "PR",
					CodigoIBGE:         "4106902",
				})
			default:
				http.Error(w, "unexpected query", http.StatusBadRequest)
			}
		}))
		defer chSrv.Close()

		ch := storage.NewClickHouseStore(chSrv.URL, "default", "u", "p")
		res := &pncp.EditalAuditResult{
			NumeroControlePNCP: nc,
			Structured: &pncp.StructuredEditalSummary{
				ExtractedItems: []pncp.ExtractedItem{
					{
						NumeroItem:    1,
						Descricao:     "Seringa descartavel 10ml",
						UnidadeMedida: "UN",
						Quantidade:    100,
						ValorUnitario: 0.5,
						ValorTotal:    50,
					},
					{
						NumeroItem:    2,
						Descricao:     "Luva cirurgica",
						UnidadeMedida: "CX",
						Quantidade:    10,
						ValorUnitario: 20,
					},
				},
			},
		}

		populated := populateEmptyItemsFromAudit(context.Background(), ch, nc, res)
		if populated != 2 {
			t.Fatalf("esperado populated=2, obtido %d", populated)
		}
		if len(insertedRows) != 2 {
			t.Fatalf("esperado 2 linhas inseridas, obtido %d", len(insertedRows))
		}
		if insertedRows[0].ItemKey != nc+"#pdf-1" ||
			insertedRows[0].MaterialOuServico != "PDF" ||
			insertedRows[0].CriterioJulgamento != "Extraido do PDF" ||
			insertedRows[0].UF != "PR" ||
			insertedRows[0].CodigoIBGE != "4106902" ||
			insertedRows[0].IngestedAt == "" {
			t.Fatalf("metadados inesperados na linha 0: %+v", insertedRows[0])
		}
		if insertedRows[1].ValorTotalEstimado != 200 {
			t.Fatalf("esperado ValorTotalEstimado=200 na linha 1, obtido %v", insertedRows[1].ValorTotalEstimado)
		}
	})

	t.Run("nao_sobrescreve_quando_ja_existem_itens", func(t *testing.T) {
		insertCalled := false
		chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Query().Get("query"), "INSERT INTO") {
				insertCalled = true
			}
			sqlBytes, _ := io.ReadAll(r.Body)
			if strings.Contains(string(sqlBytes), "FROM pncp_edital_itens") {
				_ = json.NewEncoder(w).Encode(storage.EditalItemRow{
					ItemKey:            nc + "#1",
					NumeroControlePNCP: nc,
					NumeroItem:         1,
					Descricao:          "Item oficial PNCP",
				})
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer chSrv.Close()

		ch := storage.NewClickHouseStore(chSrv.URL, "default", "u", "p")
		res := &pncp.EditalAuditResult{
			Structured: &pncp.StructuredEditalSummary{
				ExtractedItems: []pncp.ExtractedItem{
					{NumeroItem: 1, Descricao: "Item PDF"},
				},
			},
		}

		if populated := populateEmptyItemsFromAudit(context.Background(), ch, nc, res); populated != 0 {
			t.Fatalf("esperado populated=0 quando ja existem itens, obtido %d", populated)
		}
		if insertCalled {
			t.Fatalf("nao deveria chamar INSERT quando ClickHouse ja possui itens")
		}
	})

	t.Run("fallback_uf_ibge_quando_tender_nao_encontrado", func(t *testing.T) {
		var insertedRows []storage.EditalItemRow
		chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Query().Get("query"), "INSERT INTO pncp_edital_itens") {
				body, _ := io.ReadAll(r.Body)
				var row storage.EditalItemRow
				if err := json.Unmarshal([]byte(strings.TrimSpace(string(body))), &row); err != nil {
					t.Fatalf("decode row: %v", err)
				}
				insertedRows = append(insertedRows, row)
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer chSrv.Close()

		ch := storage.NewClickHouseStore(chSrv.URL, "default", "u", "p")
		res := &pncp.EditalAuditResult{
			Structured: &pncp.StructuredEditalSummary{
				ExtractedItems: []pncp.ExtractedItem{{NumeroItem: 1, Descricao: "Item sem contratacao"}},
			},
		}

		if populated := populateEmptyItemsFromAudit(context.Background(), ch, nc, res); populated != 1 {
			t.Fatalf("esperado populated=1, obtido %d", populated)
		}
		if len(insertedRows) != 1 || insertedRows[0].UF != "" || insertedRows[0].CodigoIBGE != "0000000" {
			t.Fatalf("fallback uf/codigoIBGE inesperado: %+v", insertedRows)
		}
	})
}
