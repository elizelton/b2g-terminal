package etl

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// ParseFornecedoresCSV le um CSV normalizado da Receita Federal e valida chaves canonicas.
func ParseFornecedoresCSV(r io.Reader) ([]storage.FornecedorRecord, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("ler header fornecedores csv: %w", err)
	}
	if len(header) < 8 {
		return nil, fmt.Errorf("header fornecedores csv incompleto: %d colunas", len(header))
	}

	var out []storage.FornecedorRecord
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ler linha fornecedores csv: %w", err)
		}
		cnpj, err := contracts.NormalizeCNPJ(row[0])
		if err != nil {
			continue
		}
		ibge := "0000000"
		if normIBGE, err := contracts.NormalizeCodigoIBGE(row[5]); err == nil {
			ibge = normIBGE
		}
		capVal, _ := strconv.ParseFloat(strings.TrimSpace(row[6]), 64)
		uf := strings.ToUpper(strings.TrimSpace(row[4]))
		if len(uf) != 2 {
			uf = "BR"
		}

		out = append(out, storage.FornecedorRecord{
			CNPJ:              cnpj,
			RazaoSocial:       strings.TrimSpace(row[1]),
			Porte:             strings.ToUpper(strings.TrimSpace(row[2])),
			CNAEPrincipal:     strings.TrimSpace(row[3]),
			UF:                uf,
			CodigoIBGE:        ibge,
			CapitalSocial:     capVal,
			SituacaoCadastral: strings.ToUpper(strings.TrimSpace(row[7])),
		})
	}
	return out, nil
}

// ParseSancoesCEISCSV le um CSV do CEIS/CNEP e normaliza CNPJs e datas.
func ParseSancoesCEISCSV(r io.Reader) ([]storage.SancaoCEISRecord, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("ler header ceis csv: %w", err)
	}
	if len(header) < 5 {
		return nil, fmt.Errorf("header ceis csv incompleto: %d colunas", len(header))
	}

	var out []storage.SancaoCEISRecord
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ler linha ceis csv: %w", err)
		}
		cnpj, err := contracts.NormalizeCNPJ(row[0])
		if err != nil {
			continue
		}
		dtIni, err := time.Parse("2006-01-02", strings.TrimSpace(row[3]))
		if err != nil {
			continue
		}
		var dtFim *time.Time
		if s := strings.TrimSpace(row[4]); s != "" {
			if parsed, err := time.Parse("2006-01-02", s); err == nil {
				dtFim = &parsed
			}
		}

		out = append(out, storage.SancaoCEISRecord{
			CNPJ:             cnpj,
			TipoSancao:       strings.TrimSpace(row[1]),
			OrgaoSancionador: strings.TrimSpace(row[2]),
			DataInicio:       dtIni,
			DataFim:          dtFim,
		})
	}
	return out, nil
}

// LoadFiles carrega os CSVs da Receita e CEIS de forma idempotente no PostgreSQL.
func LoadFiles(ctx context.Context, pg *storage.PostgresStore, receitaCSVPath, ceisCSVPath string) (int, int, error) {
	var fornCount, ceisCount int

	if receitaCSVPath != "" {
		f, err := os.Open(receitaCSVPath)
		if err != nil {
			return 0, 0, fmt.Errorf("abrir receita csv: %w", err)
		}
		records, err := ParseFornecedoresCSV(f)
		f.Close()
		if err != nil {
			return 0, 0, err
		}
		if err := pg.UpsertFornecedoresBatch(ctx, records); err != nil {
			return 0, 0, err
		}
		fornCount = len(records)
	}

	if ceisCSVPath != "" {
		f, err := os.Open(ceisCSVPath)
		if err != nil {
			return fornCount, 0, fmt.Errorf("abrir ceis csv: %w", err)
		}
		sancoes, err := ParseSancoesCEISCSV(f)
		f.Close()
		if err != nil {
			return fornCount, 0, err
		}
		if err := pg.UpsertSancoesCEISBatch(ctx, sancoes); err != nil {
			return fornCount, 0, err
		}
		ceisCount = len(sancoes)
	}

	return fornCount, ceisCount, nil
}

// EnrichmentInput define os arquivos de entrada do workflow mensal no Temporal.
type EnrichmentInput struct {
	ReceitaCSVPath string
	CEISCSVPath    string
}

type EnrichmentSummary struct {
	FornecedoresLoaded int
	SancoesLoaded      int
}

type Activities struct {
	PG *storage.PostgresStore
}

func (a *Activities) LoadEnrichmentFilesActivity(ctx context.Context, in EnrichmentInput) (EnrichmentSummary, error) {
	forn, ceis, err := LoadFiles(ctx, a.PG, in.ReceitaCSVPath, in.CEISCSVPath)
	if err != nil {
		return EnrichmentSummary{}, err
	}
	return EnrichmentSummary{FornecedoresLoaded: forn, SancoesLoaded: ceis}, nil
}

// CNPJEnrichmentWorkflow orquestra a carga duravel de Receita Federal + CEIS/CNEP.
func CNPJEnrichmentWorkflow(ctx workflow.Context, in EnrichmentInput) (EnrichmentSummary, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    5 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumAttempts:    3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)

	var acts *Activities
	var summary EnrichmentSummary
	err := workflow.ExecuteActivity(ctx, acts.LoadEnrichmentFilesActivity, in).Get(ctx, &summary)
	return summary, err
}
