package seedgen

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/csvproc"
	"github.com/jeysel-dev/compras-publicas-sc/ingest/internal/normalizer"
)

var dateColumns = []string{
	"dtinicio",
	"dtfim",
	"dtfimatual",
	"dtautorizacao",
	"dtinclusao",
	"dtlimiteproposta",
	"dataproposta",
}

// WriteSeedCSV gera o dataset determinístico de 9 contratos para a suíte de
// integração e CI (spec 033/034), usando normalizer.ExpectedColumns como fonte
// única de verdade das 51 colunas.
func WriteSeedCSV(path string) error {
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
	w.Comma = csvproc.Delimiter
	if err := w.Write(normalizer.ExpectedColumns); err != nil {
		return err
	}

	for _, rowMap := range fixtureRows() {
		record := make([]string, len(normalizer.ExpectedColumns))
		for i, col := range normalizer.ExpectedColumns {
			record[i] = rowMap[col]
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func merge(maps ...map[string]string) map[string]string {
	out := make(map[string]string, len(normalizer.ExpectedColumns))
	out["situacao"] = "Concluído"
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	dtAssin := out["dtassinatura"]
	for _, col := range dateColumns {
		if out[col] == "" {
			out[col] = dtAssin
		}
	}
	return out
}

func fixtureRows() []map[string]string {
	orgA := map[string]string{
		"cdunidadegestora": "900001",
		"nmunidadegestora": "Secretaria de Teste A",
		"cdgestao":         "9001",
		"nmgestao":         "Gestão Teste A",
	}
	orgB := map[string]string{
		"cdunidadegestora": "900002",
		"nmunidadegestora": "Secretaria de Teste B",
		"cdgestao":         "9002",
		"nmgestao":         "Gestão Teste B",
	}

	f1 := map[string]string{"idcontratado": "11.111.111/0001-11", "contratado": "Fornecedor Alpha Teste Ltda"}
	f2 := map[string]string{"idcontratado": "22.222.222/0001-22", "contratado": "Fornecedor Beta Teste Ltda"}
	f3 := map[string]string{"idcontratado": "33.333.333/0001-33", "contratado": "Fornecedor Gamma Teste Ltda"}

	const (
		modPE   = "Pregão Eletrônico Lei 14.133"
		modDisp = "Dispensa de Licitação - Lei 14.133"
	)

	return []map[string]string{
		merge(orgA, f1, map[string]string{
			"nucontrato": "CT-TESTE-001", "dtassinatura": "2023-03-10 00:00:00",
			"nuprocesso": "2023PROC001", "nmmodalidade": modPE,
			"objeto":     "Prestação de serviços de manutenção preventiva de veículos oficiais da frota",
			"vloriginal": "50000", "vlatual": "50000", "vladitado": "0",
			"diasoriginais": "30", "diasaditados": "0", "diasatuais": "30",
		}),
		merge(orgA, f1, map[string]string{
			"nucontrato": "CT-TESTE-002", "dtassinatura": "2024-05-20 00:00:00",
			"nuprocesso": "2024PROC002", "nmmodalidade": modPE,
			"objeto":     "Prestação de serviços gerais de apoio administrativo ao órgão",
			"vloriginal": "40000", "vlatual": "45000", "vladitado": "5000",
			"diasoriginais": "30", "diasaditados": "15", "diasatuais": "45",
		}),
		merge(orgA, f2, map[string]string{
			"nucontrato": "CT-TESTE-003", "dtassinatura": "2024-07-02 00:00:00",
			"nuprocesso": "2024PROC003", "nmmodalidade": modDisp,
			"objeto":     "Fornecimento de materiais diversos para o almoxarifado central",
			"vloriginal": "10000", "vlatual": "12000", "vladitado": "500",
			"diasoriginais": "60", "diasaditados": "30", "diasatuais": "90",
		}),
		merge(orgB, f2, map[string]string{
			"nucontrato": "CT-TESTE-004", "dtassinatura": "2023-01-15 00:00:00",
			"nuprocesso": "2023PROC005", "nmmodalidade": modPE,
			"objeto":     "Aquisição de combustível para abastecimento da frota de veículos",
			"vloriginal": "500000", "vlatual": "600000000", "vladitado": "0",
			"diasoriginais": "30", "diasaditados": "5", "diasatuais": "35",
		}),
		merge(orgB, f3, map[string]string{
			"nucontrato": "CT-TESTE-005", "dtassinatura": "2025-02-10 00:00:00",
			"nuprocesso": "2025PROC006", "nmmodalidade": modDisp,
			"objeto":     "Prestação de serviços de apoio administrativo diversos",
			"vloriginal": "20000", "vlatual": "20000", "vladitado": "0",
			"diasoriginais": "20", "diasaditados": "0", "diasatuais": "20",
		}),
		merge(orgA, f3, map[string]string{
			"nucontrato": "CT-TESTE-006", "dtassinatura": "2025-04-18 00:00:00",
			"nuprocesso": "2025PROC004", "nmmodalidade": modPE,
			"objeto":     "Aquisição de combustível para veículos oficiais do órgão",
			"vloriginal": "15000", "vlatual": "15000", "vladitado": "0",
			"diasoriginais": "25", "diasaditados": "0", "diasatuais": "25",
		}),
		merge(orgB, f1, map[string]string{
			"nucontrato": "CT-TESTE-007", "dtassinatura": "2023-09-05 00:00:00",
			"nuprocesso": "2023PROC007", "nmmodalidade": modDisp,
			"objeto":     "Execução de obras de pavimentação da rodovia estadual SC-301",
			"vloriginal": "30000", "vlatual": "30000", "vladitado": "0",
			"diasoriginais": "40", "diasaditados": "0", "diasatuais": "40",
		}),
		merge(orgA, f2, map[string]string{
			"nucontrato": "CT-TESTE-008", "dtassinatura": "2023-06-15 00:00:00",
			"nuprocesso": "2023PROC001", "nmmodalidade": modPE,
			"objeto":     "Aquisição de materiais de expediente para o escritório central",
			"vloriginal": "25000", "vlatual": "25000", "vladitado": "0",
			"diasoriginais": "15", "diasaditados": "0", "diasatuais": "15",
		}),
		merge(orgA, f1, map[string]string{
			// Assinado em 2014 — antes da fronteira de cobertura oficial (2016, spec 034).
			"nucontrato": "CT-TESTE-PRE2016", "dtassinatura": "2014-08-11 00:00:00",
			"nuprocesso": "2014PROC009", "nmmodalidade": modPE,
			"objeto":     "Contrato histórico anterior ao início da cobertura do painel",
			"vloriginal": "99000", "vlatual": "99000", "vladitado": "0",
			"diasoriginais": "30", "diasaditados": "0", "diasatuais": "30",
		}),
	}
}
