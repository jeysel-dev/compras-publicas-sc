package csvproc

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const (
	Delimiter      = ';'
	maxMultiline   = 50
	utf8BOM        = "\xef\xbb\xbf"
)

// Stats resume as contagens de processamento de um arquivo CSV.
type Stats struct {
	Total       int
	OK          int
	Reparadas   int
	Quarentena  int
}

// QuarantineRecord representa uma linha irrecuperável isolada em quarentena.
type QuarantineRecord struct {
	LineNumber int
	Reason     string
	RawLine    string
}

// Result contém o resultado completo do processamento de um CSV.
type Result struct {
	Header     []string
	Rows       [][]string
	Quarantine []QuarantineRecord
	Stats      Stats
}

// ReadTextDecoded lê um arquivo aplicando decodificação UTF-8 ou ISO-8859-1 e remove BOM UTF-8.
func ReadTextDecoded(path string, encoding string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("erro ao ler %s: %w", path, err)
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("%s: arquivo vazio", path)
	}

	enc := strings.ToLower(strings.TrimSpace(encoding))
	var text string
	switch enc {
	case "", "utf-8", "utf8":
		text = string(bytes.ToValidUTF8(raw, []byte("\uFFFD")))
	case "iso-8859-1", "latin1", "latin-1":
		decoded, err := charmap.ISO8859_1.NewDecoder().Bytes(raw)
		if err != nil {
			return "", fmt.Errorf("erro ao decodificar %s como %s: %w", path, encoding, err)
		}
		text = string(decoded)
	default:
		return "", fmt.Errorf("encoding não suportado: %q (use utf-8 ou iso-8859-1)", encoding)
	}

	text = strings.TrimPrefix(text, utf8BOM)
	return text, nil
}

// SplitPhysicalLines divide o conteúdo em linhas físicas preservando o terminador '\n'
// e normalizando '\r\n' para '\n'.
func SplitPhysicalLines(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if normalized == "" {
		return nil
	}
	parts := strings.SplitAfter(normalized, "\n")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// ParseCSVHeader lê a primeira linha do CSV como cabeçalho.
func ParseCSVHeader(line string) ([]string, error) {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = Delimiter
	r.FieldsPerRecord = -1
	hdr, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("erro ao ler header: %w", err)
	}
	if len(hdr) == 0 {
		return nil, errors.New("header vazio")
	}
	for i := range hdr {
		hdr[i] = strings.TrimSuffix(hdr[i], "\r")
	}
	return hdr, nil
}

// MapColumns mapeia cada coluna esperada (seedHeader) para seu índice case-insensitive
// no header baixado. Retorna os índices mapeados e a lista de colunas ausentes.
func MapColumns(seedHeader, downloadedHeader []string) ([]int, []string) {
	indexByName := make(map[string]int, len(downloadedHeader))
	for i, name := range downloadedHeader {
		key := strings.ToLower(strings.TrimSpace(name))
		if _, exists := indexByName[key]; !exists {
			indexByName[key] = i
		}
	}

	indices := make([]int, 0, len(seedHeader))
	var missing []string
	for _, name := range seedHeader {
		key := strings.ToLower(strings.TrimSpace(name))
		idx, ok := indexByName[key]
		if !ok {
			missing = append(missing, name)
		} else {
			indices = append(indices, idx)
		}
	}
	return indices, missing
}

// RepairEscapedQuotes substitui aspas escapadas fora da RFC 4180 (\" -> "").
func RepairEscapedQuotes(raw string) string {
	return strings.ReplaceAll(raw, `\"`, `""`)
}

// ParseSingleRecord tenta fazer parse de um trecho bruto como exatamente 1 registro CSV.
func ParseSingleRecord(raw string) ([]string, error) {
	r := csv.NewReader(strings.NewReader(raw))
	r.Comma = Delimiter
	r.FieldsPerRecord = -1
	rec, err := r.Read()
	if err != nil {
		return nil, err
	}
	// Verifica se há um segundo registro inesperado no mesmo trecho.
	if _, err2 := r.Read(); !errors.Is(err2, io.EOF) {
		return nil, errors.New("múltiplos registros no mesmo bloco")
	}
	return rec, nil
}

// Process executa a filtragem de colunas, reparo de aspas e isolamento em quarentena,
// replicando o comportamento de dbt/scripts/process_csv.py (specs 017 e 019).
func Process(seedFile, downloadedFile, encoding string) (*Result, error) {
	seedText, err := ReadTextDecoded(seedFile, "utf-8")
	if err != nil {
		return nil, err
	}
	seedLines := SplitPhysicalLines(seedText)
	if len(seedLines) == 0 {
		return nil, fmt.Errorf("%s: arquivo vazio, sem header", seedFile)
	}
	seedHeader, err := ParseCSVHeader(seedLines[0])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", seedFile, err)
	}

	dlText, err := ReadTextDecoded(downloadedFile, encoding)
	if err != nil {
		return nil, err
	}
	dlLines := SplitPhysicalLines(dlText)
	if len(dlLines) == 0 {
		return nil, fmt.Errorf("%s: arquivo vazio, sem header", downloadedFile)
	}
	dlHeader, err := ParseCSVHeader(dlLines[0])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", downloadedFile, err)
	}

	indices, missing := MapColumns(seedHeader, dlHeader)
	if len(missing) > 0 {
		return nil, fmt.Errorf(
			"colunas do seed atual ausentes no arquivo baixado (case-insensitive): %v",
			missing,
		)
	}

	nExpected := len(dlHeader)
	res := &Result{
		Header:     seedHeader,
		Rows:       make([][]string, 0, max(0, len(dlLines)-1)),
		Quarantine: make([]QuarantineRecord, 0),
	}

	for i := 1; i < len(dlLines); {
		lineNum := i + 1 // 1-based, header = linha 1
		raw := dlLines[i]
		res.Stats.Total++

		rec, parseErr := ParseSingleRecord(raw)
		if parseErr == nil && len(rec) == nExpected {
			res.Rows = append(res.Rows, projectColumns(rec, indices))
			res.Stats.OK++
			i++
			continue
		}

		// Tenta reparar aspas escapadas fora de RFC 4180 na linha atual primeiro.
		repaired := RepairEscapedQuotes(raw)
		if repRec, repErr := ParseSingleRecord(repaired); repErr == nil && len(repRec) == nExpected {
			res.Rows = append(res.Rows, projectColumns(repRec, indices))
			res.Stats.Reparadas++
			i++
			continue
		}

		// Se houve erro de aspa aberta, tenta acumular linhas físicas (quebra embutida em campo citado).
		if parseErr != nil {
			matched := false
			buf := raw
			for j := i + 1; j < len(dlLines) && j-i < maxMultiline; j++ {
				buf += dlLines[j]
				if mlRec, mlErr := ParseSingleRecord(buf); mlErr == nil && len(mlRec) == nExpected {
					res.Rows = append(res.Rows, projectColumns(mlRec, indices))
					res.Stats.OK++
					i = j + 1
					matched = true
					break
				}
				if mlRep, mlRepErr := ParseSingleRecord(RepairEscapedQuotes(buf)); mlRepErr == nil && len(mlRep) == nExpected {
					res.Rows = append(res.Rows, projectColumns(mlRep, indices))
					res.Stats.Reparadas++
					i = j + 1
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}

		var reason string
		if parseErr != nil {
			reason = fmt.Sprintf("erro de parse CSV: %v", parseErr)
		} else {
			reason = fmt.Sprintf("contagem de campos: esperado %d, obtido %d", nExpected, len(rec))
		}
		res.Quarantine = append(res.Quarantine, QuarantineRecord{
			LineNumber: lineNum,
			Reason:     reason,
			RawLine:    raw,
		})
		res.Stats.Quarentena++
		i++
	}

	if res.Stats.Total == 0 {
		return nil, fmt.Errorf("%s: arquivo sem linhas de dados", downloadedFile)
	}

	return res, nil
}

func projectColumns(row []string, indices []int) []string {
	out := make([]string, len(indices))
	for i, idx := range indices {
		out[i] = row[idx]
	}
	return out
}

// WriteOutput grava o CSV filtrado/reparado delimitado por ';'.
func WriteOutput(path string, header []string, rows [][]string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("erro ao criar diretório %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("erro ao criar %s: %w", path, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	w.Comma = Delimiter
	if err := w.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// AppendQuarantine grava registros de quarentena de forma cumulativa (escreve header apenas se o arquivo não existir/estiver vazio).
func AppendQuarantine(path string, records []QuarantineRecord) error {
	if len(records) == 0 {
		return nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("erro ao criar diretório de quarentena %s: %w", dir, err)
		}
	}

	info, err := os.Stat(path)
	fileHasContent := err == nil && info.Size() > 0

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("erro ao abrir quarentena %s: %w", path, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	w.Comma = Delimiter
	if !fileHasContent {
		if err := w.Write([]string{"numero_linha", "motivo", "linha_bruta"}); err != nil {
			return err
		}
	}
	for _, rec := range records {
		if err := w.Write([]string{
			fmt.Sprintf("%d", rec.LineNumber),
			rec.Reason,
			rec.RawLine,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
