package csvproc

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", p, err)
	}
	return p
}

func TestFiltraColunasExtrasReordenaECaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto;vloriginal\n")
	downloaded := writeTempFile(t, dir, "downloaded.csv",
		"VLORIGINAL;coluna_nova;NuContrato;OBJETO\r\n"+
			"1000;extra_a;CT-001;Compra de papel\r\n"+
			"2500;extra_b;CT-002;Servico de limpeza\r\n",
	)
	output := filepath.Join(dir, "out.csv")

	res, err := Process(seed, downloaded, "utf-8")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := WriteOutput(output, res.Header, res.Rows); err != nil {
		t.Fatalf("WriteOutput error: %v", err)
	}

	wantHeader := []string{"nucontrato", "objeto", "vloriginal"}
	if !reflect.DeepEqual(res.Header, wantHeader) {
		t.Fatalf("header = %v, want %v", res.Header, wantHeader)
	}
	wantStats := Stats{Total: 2, OK: 2, Reparadas: 0, Quarentena: 0}
	if res.Stats != wantStats {
		t.Fatalf("stats = %+v, want %+v", res.Stats, wantStats)
	}

	f, err := os.Open(output)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = Delimiter
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read output csv: %v", err)
	}
	wantRows := [][]string{
		{"nucontrato", "objeto", "vloriginal"},
		{"CT-001", "Compra de papel", "1000"},
		{"CT-002", "Servico de limpeza", "2500"},
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Fatalf("rows = %v, want %v", rows, wantRows)
	}
}

func TestReparaAspasEscapadasComBarraInvertida(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto;vloriginal\n")
	downloaded := writeTempFile(t, dir, "downloaded.csv",
		"nucontrato;objeto;vloriginal\n"+
			`CT-001;"Objeto com \"aspas\"; e ponto-e-virgula";1500`+"\n",
	)

	res, err := Process(seed, downloaded, "utf-8")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantStats := Stats{Total: 1, OK: 0, Reparadas: 1, Quarentena: 0}
	if res.Stats != wantStats {
		t.Fatalf("stats = %+v, want %+v", res.Stats, wantStats)
	}
	wantRows := [][]string{
		{"CT-001", `Objeto com "aspas"; e ponto-e-virgula`, "1500"},
	}
	if !reflect.DeepEqual(res.Rows, wantRows) {
		t.Fatalf("rows = %v, want %v", res.Rows, wantRows)
	}
}

func TestQuarentenaLinhaIrrecuperavelECumulativa(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto;vloriginal\n")
	downloaded := writeTempFile(t, dir, "downloaded.csv",
		"nucontrato;objeto;vloriginal\n"+
			"CT-001;Linha valida;1000\n"+
			"CT-002;Campo;extra;sem;aspas;2000\n",
	)
	quarantine := filepath.Join(dir, "logs", "quarentena.csv")

	for run := 1; run <= 2; run++ {
		res, err := Process(seed, downloaded, "utf-8")
		if err != nil {
			t.Fatalf("run %d unexpected error: %v", run, err)
		}
		wantStats := Stats{Total: 2, OK: 1, Reparadas: 0, Quarentena: 1}
		if res.Stats != wantStats {
			t.Fatalf("run %d stats = %+v, want %+v", run, res.Stats, wantStats)
		}
		if err := AppendQuarantine(quarantine, res.Quarantine); err != nil {
			t.Fatalf("run %d AppendQuarantine: %v", run, err)
		}
	}

	f, err := os.Open(quarantine)
	if err != nil {
		t.Fatalf("open quarantine: %v", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = Delimiter
	qRows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("read quarantine: %v", err)
	}
	if !reflect.DeepEqual(qRows[0], []string{"numero_linha", "motivo", "linha_bruta"}) {
		t.Fatalf("unexpected quarantine header: %v", qRows[0])
	}
	if len(qRows) != 3 {
		t.Fatalf("len(qRows) = %d, want 3 (1 header + 2 runs)", len(qRows))
	}
}

func TestFalhaQuandoColunaEsperadaAusente(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto;vloriginal\n")
	downloaded := writeTempFile(t, dir, "downloaded.csv", "nucontrato;objeto\nCT-001;Teste\n")

	if _, err := Process(seed, downloaded, "utf-8"); err == nil {
		t.Fatal("expected error when required column is missing, got nil")
	}
}

func TestFalhaEmArquivoVazio(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto\n")
	downloaded := writeTempFile(t, dir, "empty.csv", "")

	if _, err := Process(seed, downloaded, "utf-8"); err == nil {
		t.Fatal("expected error for empty file, got nil")
	}
}

func TestRemoveBOMUTF8(t *testing.T) {
	dir := t.TempDir()
	seed := writeTempFile(t, dir, "seed.csv", "nucontrato;objeto\n")
	downloaded := writeTempFile(t, dir, "bom.csv", "\xef\xbb\xbfnucontrato;objeto\nCT-001;Teste BOM\n")

	res, err := Process(seed, downloaded, "utf-8")
	if err != nil {
		t.Fatalf("unexpected error with BOM: %v", err)
	}
	if res.Stats.OK != 1 {
		t.Fatalf("stats.OK = %d, want 1", res.Stats.OK)
	}
}
