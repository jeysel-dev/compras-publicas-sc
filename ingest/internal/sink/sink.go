package sink

import (
	"context"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/normalizer"
)

// UpsertPreview contém o impacto calculado antes de efetivar a escrita.
type UpsertPreview struct {
	TotalAtual  int64
	Novas       int64
	Atualizadas int64
	Preservadas int64
}

// UpsertOptions controla o comportamento de dry-run e confirmação interativa.
type UpsertOptions struct {
	DryRun  bool
	Confirm func(preview UpsertPreview) bool
}

// UpsertResult resume o resultado real da operação de carga/upsert.
type UpsertResult struct {
	Preview     UpsertPreview
	Inseridas   int64
	Atualizadas int64
	TotalFinal  int64
	Applied     bool
}

// Sink abstrai o destino de carga (Postgres agora; GCS/BigQuery na spec 048).
type Sink interface {
	Upsert(ctx context.Context, rows []normalizer.Row, opts UpsertOptions) (*UpsertResult, error)
	Close(ctx context.Context) error
}
