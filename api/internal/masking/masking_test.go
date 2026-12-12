package masking

import "testing"

func TestClassifyAndMaskIDContratado(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"***.123.456-**", "cpf_mascarado_na_fonte"},
		{"12.345.678/0001-99", "cnpj"},
		{"NAO-IDENTIFICADO", "nao_identificado"},
	}
	for _, tc := range cases {
		if got := ClassifyIDContratado(tc.in); got != tc.want {
			t.Errorf("ClassifyIDContratado(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := MaskIDContratado(tc.in); got != tc.in {
			t.Errorf("MaskIDContratado(%q) = %q, want %q", tc.in, got, tc.in)
		}
	}
}
