package masking

import "regexp"

var (
	cpfMascaradoNaFonte = regexp.MustCompile(`^\*\*\*\.\d{3}\.\d{3}-\*\*$`)
	cnpjFormatado       = regexp.MustCompile(`^\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}$`)
)

// ClassifyIDContratado classifica o formato de id_contratado como ele chega da mart (spec 012).
func ClassifyIDContratado(value string) string {
	if cpfMascaradoNaFonte.MatchString(value) {
		return "cpf_mascarado_na_fonte"
	}
	if cnpjFormatado.MatchString(value) {
		return "cnpj"
	}
	return "nao_identificado"
}

// MaskIDContratado é o ponto único reaproveitável (spec 012):
// CPF já chega mascarado da fonte e CNPJ permanece completo por decisão registrada.
func MaskIDContratado(value string) string {
	return value
}
