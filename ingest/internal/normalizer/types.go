package normalizer

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/csvproc"
)

// ExpectedColumns define a lista canônica e ordenada das 51 colunas de raw.contratos.
var ExpectedColumns = []string{
	"cdunidadegestora",
	"nmunidadegestora",
	"cdgestao",
	"nmgestao",
	"nucontrato",
	"idcontratado",
	"contratado",
	"resumo",
	"objeto",
	"dtinicio",
	"dtfim",
	"dtfimatual",
	"dtassinatura",
	"situacao",
	"nuprocesso",
	"vloriginal",
	"vlatual",
	"nmfiscal",
	"nuedital",
	"nmbempublico",
	"nmregimeexecucao",
	"detipocontrato",
	"detipodocumentolegal",
	"nudocumentolegal",
	"demulta",
	"nuautorizacaoorgao",
	"nuprazo",
	"nminterveniente",
	"nmlocalexecucao",
	"nmmodalidade",
	"nmrepcredor",
	"nmrepinterveniente",
	"nmrepug",
	"dtautorizacao",
	"dtinclusao",
	"dtlimiteproposta",
	"vlgarantia",
	"vlpercgarantia",
	"vlpercmulta",
	"nutitulo",
	"vladitado",
	"cdugfiscalizador",
	"ugfiscalizador",
	"cdgestaofiscalizador",
	"gestaofiscalizador",
	"bempublico",
	"deesptitulo",
	"dataproposta",
	"diasoriginais",
	"diasaditados",
	"diasatuais",
}

var KeyColumns = []string{"cdunidadegestora", "nucontrato"}

var NumericColumns = map[string]bool{
	"vloriginal":     true,
	"vlatual":        true,
	"vladitado":      true,
	"vlgarantia":     true,
	"vlpercgarantia": true,
	"vlpercmulta":    true,
}

var IntegerColumns = map[string]bool{
	"diasoriginais":        true,
	"diasaditados":         true,
	"diasatuais":           true,
	"cdugfiscalizador":     true,
	"cdgestaofiscalizador": true,
}

var TimestampColumns = map[string]bool{
	"dtinicio":         true,
	"dtfim":            true,
	"dtfimatual":       true,
	"dtassinatura":     true,
	"dtautorizacao":    true,
	"dtinclusao":       true,
	"dtlimiteproposta": true,
	"dataproposta":     true,
}

var timestampLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02",
	"02/01/2006 15:04:05",
	"02/01/2006",
}

// ParseStats resume o resultado da leitura e deduplicação do CSV para upsert.
type ParseStats struct {
	TotalLidas           int
	Reparadas            int
	DuplicadasDescartadas int
	Prontas              int
}

// Row representa uma linha normalizada pronta para pgx.CopyFrom (51 valores tipados).
type Row []any

// ParseNumeric valida e converte um valor decimal (aceitando vírgula pt-BR) em pgtype.Numeric exato.
func ParseNumeric(raw, col string, lineNum int) (pgtype.Numeric, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return pgtype.Numeric{Valid: false}, nil
	}
	normalized := strings.ReplaceAll(text, ",", ".")
	var num pgtype.Numeric
	if err := num.Scan(normalized); err != nil || !num.Valid || num.NaN || num.InfinityModifier != pgtype.Finite {
		return pgtype.Numeric{}, fmt.Errorf("linha %d, coluna %q: valor numérico inválido: %q", lineNum, col, raw)
	}
	return num, nil
}

// ParseInteger valida e converte um inteiro opcional.
func ParseInteger(raw, col string, lineNum int) (*int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("linha %d, coluna %q: valor inteiro inválido: %q", lineNum, col, raw)
	}
	return &v, nil
}

// ParseTimestamp valida e converte datas/timestamps nos formatos aceitos pelo portal.
func ParseTimestamp(raw, col string, lineNum int) (*time.Time, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, nil
	}
	for _, layout := range timestampLayouts {
		if t, err := time.Parse(layout, text); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("linha %d, coluna %q: data/timestamp inválido: %q", lineNum, col, raw)
}

// ConvertRow converte um registro CSV bruto (51 campos) em uma Row tipada para o Postgres.
func ConvertRow(rawRow []string, lineNum int) (Row, error) {
	if len(rawRow) != len(ExpectedColumns) {
		return nil, fmt.Errorf("linha %d: contagem de campos inválida (esperado %d, obtido %d)", lineNum, len(ExpectedColumns), len(rawRow))
	}
	out := make(Row, len(ExpectedColumns))
	for i, col := range ExpectedColumns {
		val := rawRow[i]
		switch {
		case NumericColumns[col]:
			num, err := ParseNumeric(val, col, lineNum)
			if err != nil {
				return nil, err
			}
			out[i] = num
		case IntegerColumns[col]:
			iv, err := ParseInteger(val, col, lineNum)
			if err != nil {
				return nil, err
			}
			out[i] = iv
		case TimestampColumns[col]:
			tv, err := ParseTimestamp(val, col, lineNum)
			if err != nil {
				return nil, err
			}
			out[i] = tv
		default:
			s := strings.TrimSpace(val)
			if s == "" {
				out[i] = nil
			} else {
				out[i] = s
			}
		}
	}
	return out, nil
}

type compositeKey struct {
	ug       string
	contrato string
}

// LoadAndPrepareCSV lê, valida cabeçalho, repara aspas, converte tipos e deduplica por (cdunidadegestora, nucontrato).
func LoadAndPrepareCSV(csvPath, encoding string) ([]Row, ParseStats, error) {
	if encoding == "" {
		encoding = "iso-8859-1"
	}
	text, err := csvproc.ReadTextDecoded(csvPath, encoding)
	if err != nil {
		return nil, ParseStats{}, err
	}
	lines := csvproc.SplitPhysicalLines(text)
	if len(lines) == 0 {
		return nil, ParseStats{}, fmt.Errorf("arquivo vazio: %s", csvPath)
	}

	header, err := csvproc.ParseCSVHeader(lines[0])
	if err != nil {
		return nil, ParseStats{}, fmt.Errorf("arquivo sem cabeçalho (%s): %w", csvPath, err)
	}
	if err := validateExactHeader(header); err != nil {
		return nil, ParseStats{}, err
	}

	idxUG := ColumnIndex("cdunidadegestora")
	idxCT := ColumnIndex("nucontrato")

	dedup := make(map[compositeKey]Row)
	order := make([]compositeKey, 0, max(0, len(lines)-1))
	var stats ParseStats

	nExpected := len(ExpectedColumns)
	for i := 1; i < len(lines); {
		lineNum := i + 1
		raw := lines[i]
		stats.TotalLidas++

		rec, parseErr := csvproc.ParseSingleRecord(raw)
		if parseErr != nil || len(rec) != nExpected {
			repaired := csvproc.RepairEscapedQuotes(raw)
			repRec, repErr := csvproc.ParseSingleRecord(repaired)
			if repErr == nil && len(repRec) == nExpected {
				rec = repRec
				stats.Reparadas++
			} else {
				got := 0
				if parseErr == nil {
					got = len(rec)
				}
				return nil, ParseStats{}, fmt.Errorf(
					"linha %d: contagem de campos inválida (esperado %d, obtido %d)",
					lineNum, nExpected, got,
				)
			}
		}

		converted, err := ConvertRow(rec, lineNum)
		if err != nil {
			return nil, ParseStats{}, err
		}

		ug, _ := converted[idxUG].(string)
		ct, _ := converted[idxCT].(string)
		if ug == "" || ct == "" {
			return nil, ParseStats{}, fmt.Errorf(
				"linha %d: chave composta (cdunidadegestora, nucontrato) vazia: (%q, %q)",
				lineNum, ug, ct,
			)
		}

		k := compositeKey{ug: ug, contrato: ct}
		if _, exists := dedup[k]; exists {
			stats.DuplicadasDescartadas++
		} else {
			order = append(order, k)
		}
		// Última ocorrência prevalece (spec 030 REQ-9)
		dedup[k] = converted
		i++
	}

	if stats.TotalLidas == 0 {
		return nil, ParseStats{}, fmt.Errorf("CSV sem linhas de dados: %s", csvPath)
	}

	rows := make([]Row, 0, len(order))
	for _, k := range order {
		rows = append(rows, dedup[k])
	}
	stats.Prontas = len(rows)
	return rows, stats, nil
}

func validateExactHeader(header []string) error {
	headerLower := make([]string, len(header))
	headerSet := make(map[string]bool, len(header))
	for i, c := range header {
		norm := strings.ToLower(strings.TrimSpace(c))
		headerLower[i] = norm
		headerSet[norm] = true
	}

	same := len(headerLower) == len(ExpectedColumns)
	if same {
		for i, col := range ExpectedColumns {
			if headerLower[i] != col {
				same = false
				break
			}
		}
	}
	if same {
		return nil
	}

	expectedSet := make(map[string]bool, len(ExpectedColumns))
	var missing []string
	for _, c := range ExpectedColumns {
		expectedSet[c] = true
		if !headerSet[c] {
			missing = append(missing, c)
		}
	}
	var extras []string
	for _, c := range headerLower {
		if !expectedSet[c] {
			extras = append(extras, c)
		}
	}
	if len(missing) > 10 {
		missing = missing[:10]
	}
	if len(extras) > 10 {
		extras = extras[:10]
	}
	return fmt.Errorf(
		"cabeçalho incompatível (%d colunas; esperado %d). Faltando=%v Extras=%v",
		len(headerLower), len(ExpectedColumns), missing, extras,
	)
}

// ColumnIndex retorna o índice de uma coluna em ExpectedColumns (-1 se não existir).
func ColumnIndex(name string) int {
	for i, c := range ExpectedColumns {
		if c == name {
			return i
		}
	}
	return -1
}
