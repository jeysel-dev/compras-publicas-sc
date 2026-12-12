package seedgen

import (
	"path/filepath"
	"testing"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/normalizer"
)

func TestWriteSeedCSVValidoParaNormalizer(t *testing.T) {
	out := filepath.Join(t.TempDir(), "contratos.csv")
	if err := WriteSeedCSV(out); err != nil {
		t.Fatalf("WriteSeedCSV: %v", err)
	}

	rows, stats, err := normalizer.LoadAndPrepareCSV(out, "utf-8")
	if err != nil {
		t.Fatalf("LoadAndPrepareCSV on generated seed: %v", err)
	}
	if stats.TotalLidas != 9 || stats.Prontas != 9 || stats.DuplicadasDescartadas != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(rows) != 9 {
		t.Fatalf("len(rows) = %d, want 9", len(rows))
	}
}
