package dto

// AnosDisponiveis espelha api/app/schemas/anos_disponiveis.py.
type AnosDisponiveis struct {
	AnoMin int32 `json:"ano_min" doc:"Menor ano_assinatura com contrato real"`
	AnoMax int32 `json:"ano_max" doc:"Maior ano_assinatura com contrato real"`
}

// KpisResumo espelha api/app/schemas/kpis_resumo.py.
type KpisResumo struct {
	TotalContratos        int64   `json:"total_contratos" doc:"Total de contratos"`
	FornecedoresDistintos int64   `json:"fornecedores_distintos" doc:"Quantidade de fornecedores distintos"`
	OrgaosDistintos       int64   `json:"orgaos_distintos" doc:"Quantidade de órgãos distintos"`
	ContratosComAditivo   int64   `json:"contratos_com_aditivo" doc:"Quantidade de contratos com vl_variacao <> 0"`
	ValorTotalAtual       string  `json:"valor_total_atual" doc:"Soma de vl_atual dos contratos válidos (excluindo fl_valor_suspeito)"`
	UltimaAtualizacao     *string `json:"ultima_atualizacao" doc:"Data do último insert/carga (fallback para MAX(dt_assinatura))"`
}

// Modalidade espelha api/app/schemas/modalidades.py.
type Modalidade struct {
	NmModalidade            string  `json:"nm_modalidade"`
	QtContratos             int64   `json:"qt_contratos"`
	QtOrgaosDistintos       *int64  `json:"qt_orgaos_distintos"`
	QtFornecedoresDistintos *int64  `json:"qt_fornecedores_distintos"`
	VlTotalOriginal         *string `json:"vl_total_original"`
	VlTotalAtual            *string `json:"vl_total_atual"`
	VlTotalAditado          *string `json:"vl_total_aditado"`
	VlTotalVariacao         *string `json:"vl_total_variacao"`
	VlMedioContrato         *string `json:"vl_medio_contrato"`
	VlMaiorContrato         *string `json:"vl_maior_contrato"`
	VlMenorContrato         *string `json:"vl_menor_contrato"`
	PercContratosComAditivo *string `json:"perc_contratos_com_aditivo"`
	RankPorQuantidade       *int64  `json:"rank_por_quantidade"`
	RankPorValor            *int64  `json:"rank_por_valor"`
	PercSobreTotalQt        *string `json:"perc_sobre_total_qt"`
	PercSobreTotalValor     *string `json:"perc_sobre_total_valor"`
}

// Orgao espelha api/app/schemas/orgaos.py.
type Orgao struct {
	CodUnidadeGestora       string  `json:"cod_unidade_gestora"`
	NmUnidadeGestora        string  `json:"nm_unidade_gestora"`
	CodGestao               *string `json:"cod_gestao"`
	NmGestao                *string `json:"nm_gestao"`
	QtContratos             int64   `json:"qt_contratos"`
	QtFornecedoresDistintos *int64  `json:"qt_fornecedores_distintos"`
	VlTotalOriginal         *string `json:"vl_total_original"`
	VlTotalAtual            *string `json:"vl_total_atual"`
	VlTotalAditado          *string `json:"vl_total_aditado"`
	VlTotalVariacao         *string `json:"vl_total_variacao"`
	VlMedioContrato         *string `json:"vl_medio_contrato"`
	VlMaiorContrato         *string `json:"vl_maior_contrato"`
	VlMenorContrato         *string `json:"vl_menor_contrato"`
	DtPrimeiroContrato      *string `json:"dt_primeiro_contrato"`
	DtUltimoContrato        *string `json:"dt_ultimo_contrato"`
	RankPorValor            *int64  `json:"rank_por_valor"`
	RankPorQuantidade       *int64  `json:"rank_por_quantidade"`
	DsSituacaoAditivo       *string `json:"ds_situacao_aditivo"`
	DsPerfilContratacao     *string `json:"ds_perfil_contratacao"`
}

// RamoAtividade espelha api/app/schemas/ramos.py.
type RamoAtividade struct {
	RamoAtividade       string  `json:"ramo_atividade"`
	QtContratos         int64   `json:"qt_contratos"`
	VlTotalAtual        string  `json:"vl_total_atual"`
	PercSobreTotalQt    *string `json:"perc_sobre_total_qt"`
	PercSobreTotalValor *string `json:"perc_sobre_total_valor"`
}

// PerfilFornecedores espelha api/app/schemas/perfil_fornecedores.py.
type PerfilFornecedores struct {
	PorteFornecedor string  `json:"porte_fornecedor"`
	QtFornecedores  int64   `json:"qt_fornecedores"`
	ValorTotal      *string `json:"valor_total"`
}

// QualidadeDadoOrgao espelha api/app/schemas/qualidade_dado_orgao.py.
type QualidadeDadoOrgao struct {
	CodUnidadeGestora        string  `json:"cod_unidade_gestora"`
	NmUnidadeGestora         *string `json:"nm_unidade_gestora"`
	QtContratos              int64   `json:"qt_contratos"`
	QtAditivoInconsistente   int64   `json:"qt_aditivo_inconsistente"`
	PercAditivoInconsistente string  `json:"perc_aditivo_inconsistente"`
	QtValorSuspeito          int64   `json:"qt_valor_suspeito"`
	PercValorSuspeito        string  `json:"perc_valor_suspeito"`
}

// VariacaoCustoModalidade espelha api/app/schemas/variacao_custo_modalidade.py.
type VariacaoCustoModalidade struct {
	NmModalidade          string `json:"nm_modalidade"`
	QtContratosComAditivo int64  `json:"qt_contratos_com_aditivo"`
	PercVariacaoMedia     string `json:"perc_variacao_media"`
	PercVariacaoMediana   string `json:"perc_variacao_mediana"`
	PercVariacaoPonderada string `json:"perc_variacao_ponderada"`
}

// VariacaoPrazoModalidade espelha api/app/schemas/variacao_prazo_modalidade.py.
type VariacaoPrazoModalidade struct {
	NmModalidade               string `json:"nm_modalidade"`
	QtContratosComAditivoPrazo int64  `json:"qt_contratos_com_aditivo_prazo"`
	DiasVariacaoMedia          string `json:"dias_variacao_media"`
}

// EscaladaCusto espelha api/app/schemas/escalada_custo.py.
type EscaladaCusto struct {
	CodUnidadeGestora      string  `json:"cod_unidade_gestora"`
	NuContrato             string  `json:"nu_contrato"`
	NmUnidadeGestora       *string `json:"nm_unidade_gestora"`
	NmModalidade           *string `json:"nm_modalidade"`
	AnoAssinatura          *int32  `json:"ano_assinatura"`
	MesAssinatura          *int32  `json:"mes_assinatura"`
	DtAssinatura           *string `json:"dt_assinatura"`
	IDContratado           string  `json:"id_contratado"`
	NmContratado           *string `json:"nm_contratado"`
	VlOriginal             *string `json:"vl_original"`
	VlAtual                *string `json:"vl_atual"`
	VlVariacao             *string `json:"vl_variacao"`
	PercVariacao           *string `json:"perc_variacao"`
	DiasOriginais          *int32  `json:"dias_originais"`
	DiasAtuais             *int32  `json:"dias_atuais"`
	DiasVariacao           *int32  `json:"dias_variacao"`
	TpVariacao             *string `json:"tp_variacao"`
	FlAditivoInconsistente *bool   `json:"fl_aditivo_inconsistente"`
	FlValorSuspeito        *bool   `json:"fl_valor_suspeito"`
}

// EscaladaCustoSerieAnual espelha api/app/schemas/escalada_custo.py.
type EscaladaCustoSerieAnual struct {
	AnoAssinatura         int32  `json:"ano_assinatura"`
	QtContratos           int64  `json:"qt_contratos"`
	VlVariacaoTotal       string `json:"vl_variacao_total"`
	PercVariacaoMedia     string `json:"perc_variacao_media"`
	PercVariacaoMediana   string `json:"perc_variacao_mediana"`
	PercVariacaoPonderada string `json:"perc_variacao_ponderada"`
}

// EscaladaCustoResumo espelha api/app/schemas/escalada_custo.py.
type EscaladaCustoResumo struct {
	TotalContratos   int64                     `json:"total_contratos"`
	ExcluidosAditivo int64                     `json:"excluidos_aditivo"`
	ExcluidosValor   int64                     `json:"excluidos_valor"`
	TotalExcluidos   int64                     `json:"total_excluidos"`
	Series           []EscaladaCustoSerieAnual `json:"series"`
}

// ContratosTemporal espelha api/app/schemas/contratos_temporal.py.
type ContratosTemporal struct {
	TpRecorte               string  `json:"tp_recorte"`
	AnoAssinatura           int32   `json:"ano_assinatura"`
	MesAssinatura           int32   `json:"mes_assinatura"`
	CodUnidadeGestora       *string `json:"cod_unidade_gestora"`
	NmUnidadeGestora        *string `json:"nm_unidade_gestora"`
	NmModalidade            *string `json:"nm_modalidade"`
	QtContratos             int64   `json:"qt_contratos"`
	VlTotalOriginal         *string `json:"vl_total_original"`
	VlTotalAtual            *string `json:"vl_total_atual"`
	VlTotalVariacao         *string `json:"vl_total_variacao"`
	QtContratosAcumuladoAno *int64  `json:"qt_contratos_acumulado_ano"`
	VlAcumuladoAno          *string `json:"vl_acumulado_ano"`
	VlMesmoMesAnoAnterior   *string `json:"vl_mesmo_mes_ano_anterior"`
	VlVariacaoAnoAnterior   *string `json:"vl_variacao_ano_anterior"`
	PercVariacaoAnoAnterior *string `json:"perc_variacao_ano_anterior"`
	VlMediaMovel3Anos       *string `json:"vl_media_movel_3anos"`
}

// ConcentracaoFornecedor espelha api/app/schemas/concentracao_fornecedor.py.
type ConcentracaoFornecedor struct {
	CodUnidadeGestora       string  `json:"cod_unidade_gestora"`
	NmUnidadeGestora        *string `json:"nm_unidade_gestora"`
	IDContratado            string  `json:"id_contratado"`
	NmContratado            *string `json:"nm_contratado"`
	AnoAssinatura           *int32  `json:"ano_assinatura"`
	VlTotalFornecedorOrgao  *string `json:"vl_total_fornecedor_orgao"`
	VlTotalOrgao            *string `json:"vl_total_orgao"`
	RankNoOrgao             *int64  `json:"rank_no_orgao"`
	PercSobreTotalOrgao     *string `json:"perc_sobre_total_orgao"`
	VlTotalFornecedorEstado *string `json:"vl_total_fornecedor_estado"`
	VlTotalEstado           *string `json:"vl_total_estado"`
	RankEstado              *int64  `json:"rank_estado"`
	PercSobreTotalEstado    *string `json:"perc_sobre_total_estado"`
}

// DiversidadeVencedores espelha api/app/schemas/diversidade_vencedores.py.
type DiversidadeVencedores struct {
	CodUnidadeGestora       string  `json:"cod_unidade_gestora"`
	NmUnidadeGestora        *string `json:"nm_unidade_gestora"`
	NuProcesso              string  `json:"nu_processo"`
	QtContratos             int64   `json:"qt_contratos"`
	QtFornecedoresDistintos int64   `json:"qt_fornecedores_distintos"`
	QtModalidadesDistintas  *int64  `json:"qt_modalidades_distintas"`
	VlTotalOriginal         *string `json:"vl_total_original"`
	VlTotalAtual            *string `json:"vl_total_atual"`
	VlTotalVariacao         *string `json:"vl_total_variacao"`
	DtPrimeiroContrato      *string `json:"dt_primeiro_contrato"`
	DtUltimoContrato        *string `json:"dt_ultimo_contrato"`
	AnoAbertura             *int32  `json:"ano_abertura"`
	DsDiversidade           *string `json:"ds_diversidade"`
	RankPorDiversidade      *int64  `json:"rank_por_diversidade"`
}

// DiversidadeVencedoresResumo espelha api/app/schemas/diversidade_vencedores.py.
type DiversidadeVencedoresResumo struct {
	AnoAbertura             int32  `json:"ano_abertura"`
	QtFornecedorUnico       int64  `json:"qt_fornecedor_unico"`
	QtMultiplosFornecedores int64  `json:"qt_multiplos_fornecedores"`
	QtTotal                 int64  `json:"qt_total"`
	PercMultiplos           string `json:"perc_multiplos"`
}

// FornecedorPorSegmentoGrafico espelha api/app/schemas/fornecedor_por_segmento.py.
type FornecedorPorSegmentoGrafico struct {
	RamoAtividade string  `json:"ramo_atividade"`
	IDContratado  string  `json:"id_contratado"`
	NmContratado  *string `json:"nm_contratado"`
	VlTotal       string  `json:"vl_total"`
}

// FornecedorPorSegmentoContrato espelha api/app/schemas/fornecedor_por_segmento.py.
type FornecedorPorSegmentoContrato struct {
	NuContrato    string  `json:"nu_contrato"`
	NmContratado  *string `json:"nm_contratado"`
	VlAtual       *string `json:"vl_atual"`
	DtInicio      *string `json:"dt_inicio"`
	DtFimAtual    *string `json:"dt_fim_atual"`
	RamoAtividade string  `json:"ramo_atividade"`
}
