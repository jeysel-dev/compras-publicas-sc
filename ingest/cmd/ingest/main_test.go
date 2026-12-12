package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIProcessEndToEnd(t *testing.T) {
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed.csv")
	dl := filepath.Join(dir, "downloaded.csv")
	out := filepath.Join(dir, "out.csv")
	quarantine := filepath.Join(dir, "logs", "quarentena.csv")

	if err := os.WriteFile(seed, []byte("nucontrato;objeto;vloriginal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dl, []byte(
		"nucontrato;objeto;vloriginal\n"+
			"CT-001;Linha valida;1000\n"+
			"CT-002;Campo;extra;sem;aspas;2000\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("QUARANTINE_FILE", quarantine)

	var stdout, stderr bytes.Buffer
	code := run([]string{"process", seed, dl, out}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "2 linhas lidas | 1 ok | 0 reparadas | 1 em quarentena") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}
}

func TestCLIProcessFalhaColunaAusenteNaoEscreveSaida(t *testing.T) {
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed.csv")
	dl := filepath.Join(dir, "downloaded.csv")
	out := filepath.Join(dir, "out.csv")
	quarantine := filepath.Join(dir, "quarentena.csv")

	_ = os.WriteFile(seed, []byte("nucontrato;objeto;vloriginal\n"), 0o644)
	_ = os.WriteFile(dl, []byte("nucontrato;objeto\nCT-001;Teste\n"), 0o644)
	t.Setenv("QUARANTINE_FILE", quarantine)

	var stdout, stderr bytes.Buffer
	code := run([]string{"process", seed, dl, out}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("output file should not exist on error")
	}
	if _, err := os.Stat(quarantine); !os.IsNotExist(err) {
		t.Fatalf("quarantine file should not exist on error")
	}
}

func TestCLIHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--help"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "process") || !strings.Contains(stdout.String(), "upsert") {
		t.Fatalf("unexpected help output: %s", stdout.String())
	}
}
