package pncp

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const TemporalTaskQueue = "pncp-ingestion"

// BackfillInput define a janela de datas para o workflow duravel no Temporal.
type BackfillInput struct {
	DataInicial string
	DataFinal   string
	Modalidade  int
	StartPage   int
	MaxPages    int // 0 = sem limite (todas as paginas)
}

// BackfillSummary resume a execucao completa do backfill.
type BackfillSummary struct {
	PagesProcessed int
	Published      int
	SentToDLQ      int
}

// Activities agrupa as dependencias das activities do Temporal.
type Activities struct {
	Client    *Client
	Publisher *Publisher
}

type FetchAndPublishPageInput struct {
	DataInicial string
	DataFinal   string
	Modalidade  int
	Pagina      int
}

type FetchAndPublishPageOutput struct {
	Pagina           int
	TotalPaginas     int
	PaginasRestantes int
	Empty            bool
	Published        int
	SentToDLQ        int
}

// FetchAndPublishPageActivity busca uma pagina do PNCP e publica no Redpanda de forma idempotente.
func (a *Activities) FetchAndPublishPageActivity(ctx context.Context, in FetchAndPublishPageInput) (FetchAndPublishPageOutput, error) {
	activity.RecordHeartbeat(ctx, fmt.Sprintf("fetching page %d", in.Pagina))

	page, err := a.Client.FetchContratacoes(ctx, FetchParams{
		DataInicial:   in.DataInicial,
		DataFinal:     in.DataFinal,
		Modalidade:    in.Modalidade,
		Pagina:        in.Pagina,
		TamanhoPagina: 50,
	})
	if err != nil {
		return FetchAndPublishPageOutput{}, err
	}

	if page.Empty || len(page.Data) == 0 {
		return FetchAndPublishPageOutput{
			Pagina:           in.Pagina,
			TotalPaginas:     page.TotalPaginas,
			PaginasRestantes: 0,
			Empty:            true,
		}, nil
	}

	pubRes, err := a.Publisher.PublishBatch(ctx, page.Data)
	if err != nil {
		return FetchAndPublishPageOutput{}, err
	}

	return FetchAndPublishPageOutput{
		Pagina:           in.Pagina,
		TotalPaginas:     page.TotalPaginas,
		PaginasRestantes: page.PaginasRestantes,
		Empty:            false,
		Published:        pubRes.Published,
		SentToDLQ:        pubRes.SentToDLQ,
	}, nil
}

// PNCPBackfillWorkflow orquestra a paginacao duravel de contratacoes do PNCP.
func PNCPBackfillWorkflow(ctx workflow.Context, in BackfillInput) (BackfillSummary, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    2 * time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    1 * time.Minute,
			MaximumAttempts:    5,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)

	var acts *Activities
	var summary BackfillSummary

	page := in.StartPage
	if page <= 0 {
		page = 1
	}

	for {
		var out FetchAndPublishPageOutput
		err := workflow.ExecuteActivity(ctx, acts.FetchAndPublishPageActivity, FetchAndPublishPageInput{
			DataInicial: in.DataInicial,
			DataFinal:   in.DataFinal,
			Modalidade:  in.Modalidade,
			Pagina:      page,
		}).Get(ctx, &out)
		if err != nil {
			return summary, err
		}

		summary.PagesProcessed++
		summary.Published += out.Published
		summary.SentToDLQ += out.SentToDLQ

		if out.Empty || out.PaginasRestantes <= 0 {
			break
		}
		if in.MaxPages > 0 && summary.PagesProcessed >= in.MaxPages {
			break
		}
		page++
	}

	return summary, nil
}
