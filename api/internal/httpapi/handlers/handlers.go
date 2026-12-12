package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeysel-dev/compras-publicas-sc/api/internal/cache"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/httpapi/dto"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/masking"
	"github.com/jeysel-dev/compras-publicas-sc/api/internal/sqlc"
)

// API agrupa o pool pgx, queries geradas pelo sqlc e caches TTL por domínio.
type API struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
	logger  *slog.Logger

	cacheAnos        *cache.TTLCache[string, dto.AnosDisponiveis]
	cacheKpis        *cache.TTLCache[string, dto.KpisResumo]
	cacheModalidades *cache.TTLCache[string, []dto.Modalidade]
	cacheRamos       *cache.TTLCache[string, []dto.RamoAtividade]
	cacheOrgaos      *cache.TTLCache[string, []dto.Orgao]
}

// New cria o conjunto de handlers da API v1.
func New(pool *pgxpool.Pool, ttl time.Duration, logger *slog.Logger) *API {
	if logger == nil {
		logger = slog.Default()
	}
	return &API{
		pool:             pool,
		queries:          sqlc.New(pool),
		logger:           logger,
		cacheAnos:        cache.New[string, dto.AnosDisponiveis](ttl, 8),
		cacheKpis:        cache.New[string, dto.KpisResumo](ttl, 8),
		cacheModalidades: cache.New[string, []dto.Modalidade](ttl, 8),
		cacheRamos:       cache.New[string, []dto.RamoAtividade](ttl, 8),
		cacheOrgaos:      cache.New[string, []dto.Orgao](ttl, 128),
	}
}

// Register registra todos os 15 domínios de /api/v1/* no Huma v2 (OpenAPI 3.1 automático).
func (a *API) Register(api huma.API) {
	a.registerAnosDisponiveis(api)
	a.registerKpisResumo(api)
	a.registerModalidades(api)
	a.registerRamos(api)
	a.registerOrgaos(api)
	a.registerPerfilFornecedores(api)
	a.registerQualidadeDadoOrgao(api)
	a.registerTopAditivos(api)
	a.registerVariacaoPrazoModalidade(api)
	a.registerVariacaoCustoModalidade(api)
	a.registerConcentracaoFornecedor(api)
	a.registerContratosTemporal(api)
	a.registerDiversidadeVencedores(api)
	a.registerEscaladaCusto(api)
	a.registerFornecedorPorSegmento(api)
}

func emptyToNil(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func intPtrToInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func optInt32(v int) *int32 {
	if v == 0 {
		return nil
	}
	n := int32(v)
	return &n
}

func parseOptionalDate(raw string) (pgtype.Date, error) {
	if strings.TrimSpace(raw) == "" {
		return pgtype.Date{Valid: false}, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(raw))
	if err != nil {
		return pgtype.Date{}, huma.Error422UnprocessableEntity(fmt.Sprintf("data inválida (esperado YYYY-MM-DD): %q", raw))
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

// ── 1. /api/v1/anos-disponiveis ──────────────────────────────────────────────

type anosDisponiveisOut struct {
	Body dto.AnosDisponiveis
}

func (a *API) registerAnosDisponiveis(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_anos_disponiveis",
		Method:      http.MethodGet,
		Path:        "/api/v1/anos-disponiveis",
		Tags:        []string{"anos-disponiveis"},
		Summary:     "Intervalo real de anos disponíveis",
	}, func(ctx context.Context, _ *struct{}) (*anosDisponiveisOut, error) {
		if cached, ok := a.cacheAnos.Get("anos"); ok {
			return &anosDisponiveisOut{Body: cached}, nil
		}
		row, err := a.queries.GetAnosDisponiveis(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar anos disponíveis", err)
		}
		res := dto.AnosDisponiveis{AnoMin: row.AnoMin, AnoMax: row.AnoMax}
		a.cacheAnos.Set("anos", res)
		return &anosDisponiveisOut{Body: res}, nil
	})
}

// ── 2. /api/v1/kpis-resumo ───────────────────────────────────────────────────

type kpisResumoOut struct {
	Body dto.KpisResumo
}

func (a *API) registerKpisResumo(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_kpis_resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/kpis-resumo",
		Tags:        []string{"kpis-resumo"},
		Summary:     "KPIs executivos da home",
	}, func(ctx context.Context, _ *struct{}) (*kpisResumoOut, error) {
		if cached, ok := a.cacheKpis.Get("kpis_resumo"); ok {
			return &kpisResumoOut{Body: cached}, nil
		}
		row, err := a.queries.GetKpisResumo(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar KPIs resumo", err)
		}
		res := dto.KpisResumo{
			TotalContratos:        row.TotalContratos,
			FornecedoresDistintos: row.FornecedoresDistintos,
			OrgaosDistintos:       row.OrgaosDistintos,
			ContratosComAditivo:   row.ContratosComAditivo,
			ValorTotalAtual:       row.ValorTotalAtual,
			UltimaAtualizacao:     emptyToNil(row.UltimaAtualizacao),
		}

		if dt, err := a.queries.GetUltimaAtualizacaoMart(ctx); err == nil && dt != "" {
			res.UltimaAtualizacao = emptyToNil(dt)
		} else if dt2, err2 := a.queries.GetUltimaAtualizacaoControl(ctx); err2 == nil && dt2 != "" {
			res.UltimaAtualizacao = emptyToNil(dt2)
		} else if err != nil {
			a.logger.Warn("fallback de ultima_atualizacao para MAX(dt_assinatura)", "erro", err)
		}

		a.cacheKpis.Set("kpis_resumo", res)
		return &kpisResumoOut{Body: res}, nil
	})
}

// ── 3. /api/v1/modalidades ───────────────────────────────────────────────────

type modalidadesOut struct {
	Body []dto.Modalidade
}

func (a *API) registerModalidades(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_modalidades",
		Method:      http.MethodGet,
		Path:        "/api/v1/modalidades",
		Tags:        []string{"modalidades"},
		Summary:     "Lista de modalidades de licitação",
	}, func(ctx context.Context, _ *struct{}) (*modalidadesOut, error) {
		if cached, ok := a.cacheModalidades.Get("modalidades"); ok {
			return &modalidadesOut{Body: cached}, nil
		}
		rows, err := a.queries.ListModalidades(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar modalidades", err)
		}
		out := make([]dto.Modalidade, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.Modalidade{
				NmModalidade:            r.NmModalidade,
				QtContratos:             r.QtContratos,
				QtOrgaosDistintos:       r.QtOrgaosDistintos,
				QtFornecedoresDistintos: r.QtFornecedoresDistintos,
				VlTotalOriginal:         emptyToNil(r.VlTotalOriginal),
				VlTotalAtual:            emptyToNil(r.VlTotalAtual),
				VlTotalAditado:          emptyToNil(r.VlTotalAditado),
				VlTotalVariacao:         emptyToNil(r.VlTotalVariacao),
				VlMedioContrato:         emptyToNil(r.VlMedioContrato),
				VlMaiorContrato:         emptyToNil(r.VlMaiorContrato),
				VlMenorContrato:         emptyToNil(r.VlMenorContrato),
				PercContratosComAditivo: emptyToNil(r.PercContratosComAditivo),
				RankPorQuantidade:       r.RankPorQuantidade,
				RankPorValor:            r.RankPorValor,
				PercSobreTotalQt:        emptyToNil(r.PercSobreTotalQt),
				PercSobreTotalValor:     emptyToNil(r.PercSobreTotalValor),
			})
		}
		a.cacheModalidades.Set("modalidades", out)
		return &modalidadesOut{Body: out}, nil
	})
}

// ── 4. /api/v1/ramos ─────────────────────────────────────────────────────────

type ramosOut struct {
	Body []dto.RamoAtividade
}

func (a *API) registerRamos(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_ramos",
		Method:      http.MethodGet,
		Path:        "/api/v1/ramos",
		Tags:        []string{"ramos"},
		Summary:     "Lista de ramos de atividade",
	}, func(ctx context.Context, _ *struct{}) (*ramosOut, error) {
		if cached, ok := a.cacheRamos.Get("ramos"); ok {
			return &ramosOut{Body: cached}, nil
		}
		rows, err := a.queries.ListRamos(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar ramos", err)
		}
		out := make([]dto.RamoAtividade, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.RamoAtividade{
				RamoAtividade:       r.RamoAtividade,
				QtContratos:         r.QtContratos,
				VlTotalAtual:        r.VlTotalAtual,
				PercSobreTotalQt:    emptyToNil(r.PercSobreTotalQt),
				PercSobreTotalValor: emptyToNil(r.PercSobreTotalValor),
			})
		}
		a.cacheRamos.Set("ramos", out)
		return &ramosOut{Body: out}, nil
	})
}

// ── 5. /api/v1/orgaos ────────────────────────────────────────────────────────

type anoRangeIn struct {
	AnoInicio int `query:"ano_inicio" doc:"Ano inicial (inclusive)"`
	AnoFim    int `query:"ano_fim" doc:"Ano final (inclusive)"`
}

type orgaosOut struct {
	Body []dto.Orgao
}

func (a *API) registerOrgaos(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_orgaos",
		Method:      http.MethodGet,
		Path:        "/api/v1/orgaos",
		Tags:        []string{"orgaos"},
		Summary:     "Lista de órgãos",
	}, func(ctx context.Context, in *anoRangeIn) (*orgaosOut, error) {
		key := fmt.Sprintf("%d:%d", in.AnoInicio, in.AnoFim)
		if cached, ok := a.cacheOrgaos.Get(key); ok {
			return &orgaosOut{Body: cached}, nil
		}
		rows, err := a.queries.ListOrgaos(ctx, sqlc.ListOrgaosParams{
			AnoInicio: optInt32(in.AnoInicio),
			AnoFim:    optInt32(in.AnoFim),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar órgãos", err)
		}
		out := make([]dto.Orgao, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.Orgao{
				CodUnidadeGestora:       r.CodUnidadeGestora,
				NmUnidadeGestora:        r.NmUnidadeGestora,
				CodGestao:               r.CodGestao,
				NmGestao:                r.NmGestao,
				QtContratos:             r.QtContratos,
				QtFornecedoresDistintos: r.QtFornecedoresDistintos,
				VlTotalOriginal:         emptyToNil(r.VlTotalOriginal),
				VlTotalAtual:            emptyToNil(r.VlTotalAtual),
				VlTotalAditado:          emptyToNil(r.VlTotalAditado),
				VlTotalVariacao:         emptyToNil(r.VlTotalVariacao),
				VlMedioContrato:         emptyToNil(r.VlMedioContrato),
				VlMaiorContrato:         emptyToNil(r.VlMaiorContrato),
				VlMenorContrato:         emptyToNil(r.VlMenorContrato),
				DtPrimeiroContrato:      emptyToNil(r.DtPrimeiroContrato),
				DtUltimoContrato:        emptyToNil(r.DtUltimoContrato),
				RankPorValor:            r.RankPorValor,
				RankPorQuantidade:       r.RankPorQuantidade,
				DsSituacaoAditivo:       r.DsSituacaoAditivo,
				DsPerfilContratacao:     r.DsPerfilContratacao,
			})
		}
		a.cacheOrgaos.Set(key, out)
		return &orgaosOut{Body: out}, nil
	})
}

// ── 6. /api/v1/perfil-fornecedores ───────────────────────────────────────────

type perfilFornecedoresOut struct {
	Body []dto.PerfilFornecedores
}

func (a *API) registerPerfilFornecedores(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_perfil_fornecedores",
		Method:      http.MethodGet,
		Path:        "/api/v1/perfil-fornecedores",
		Tags:        []string{"perfil-fornecedores"},
		Summary:     "Distribuição de fornecedores por porte",
	}, func(ctx context.Context, in *anoRangeIn) (*perfilFornecedoresOut, error) {
		rows, err := a.queries.ListPerfilFornecedores(ctx, sqlc.ListPerfilFornecedoresParams{
			AnoInicio: optInt32(in.AnoInicio),
			AnoFim:    optInt32(in.AnoFim),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar perfil de fornecedores", err)
		}
		out := make([]dto.PerfilFornecedores, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.PerfilFornecedores{
				PorteFornecedor: r.PorteFornecedor,
				QtFornecedores:  r.QtFornecedores,
				ValorTotal:      emptyToNil(r.ValorTotal),
			})
		}
		return &perfilFornecedoresOut{Body: out}, nil
	})
}

// ── 7. /api/v1/qualidade-dado-orgao ──────────────────────────────────────────

type qualidadeDadoOrgaoOut struct {
	Body []dto.QualidadeDadoOrgao
}

func (a *API) registerQualidadeDadoOrgao(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_qualidade_dado_orgao",
		Method:      http.MethodGet,
		Path:        "/api/v1/qualidade-dado-orgao",
		Tags:        []string{"qualidade-dado-orgao"},
		Summary:     "Ranking de órgãos por qualidade de dado",
	}, func(ctx context.Context, in *anoRangeIn) (*qualidadeDadoOrgaoOut, error) {
		rows, err := a.queries.ListQualidadeDadoOrgao(ctx, sqlc.ListQualidadeDadoOrgaoParams{
			AnoInicio: optInt32(in.AnoInicio),
			AnoFim:    optInt32(in.AnoFim),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar qualidade de dado por órgão", err)
		}
		out := make([]dto.QualidadeDadoOrgao, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.QualidadeDadoOrgao{
				CodUnidadeGestora:        r.CodUnidadeGestora,
				NmUnidadeGestora:         emptyToNil(r.NmUnidadeGestora),
				QtContratos:              r.QtContratos,
				QtAditivoInconsistente:   r.QtAditivoInconsistente,
				PercAditivoInconsistente: r.PercAditivoInconsistente,
				QtValorSuspeito:          r.QtValorSuspeito,
				PercValorSuspeito:        r.PercValorSuspeito,
			})
		}
		return &qualidadeDadoOrgaoOut{Body: out}, nil
	})
}

// ── 8. /api/v1/top-aditivos ──────────────────────────────────────────────────

type topAditivosIn struct {
	TopN int `query:"top_n" default:"20" minimum:"1" maximum:"100" doc:"Quantidade máxima de contratos retornados"`
}

type escaladaListOut struct {
	Body []dto.EscaladaCusto
}

func (a *API) registerTopAditivos(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_top_aditivos",
		Method:      http.MethodGet,
		Path:        "/api/v1/top-aditivos",
		Tags:        []string{"top-aditivos"},
		Summary:     "Top-N contratos com maior aditivo de acréscimo",
	}, func(ctx context.Context, in *topAditivosIn) (*escaladaListOut, error) {
		rows, err := a.queries.ListTopAditivos(ctx, int32(in.TopN))
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar top aditivos", err)
		}
		out := make([]dto.EscaladaCusto, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.EscaladaCusto{
				CodUnidadeGestora:      r.CodUnidadeGestora,
				NuContrato:             r.NuContrato,
				NmUnidadeGestora:       r.NmUnidadeGestora,
				NmModalidade:           r.NmModalidade,
				AnoAssinatura:          r.AnoAssinatura,
				MesAssinatura:          r.MesAssinatura,
				DtAssinatura:           emptyToNil(r.DtAssinatura),
				IDContratado:           masking.MaskIDContratado(r.IDContratado),
				NmContratado:           r.NmContratado,
				VlOriginal:             emptyToNil(r.VlOriginal),
				VlAtual:                emptyToNil(r.VlAtual),
				VlVariacao:             emptyToNil(r.VlVariacao),
				PercVariacao:           emptyToNil(r.PercVariacao),
				DiasOriginais:          r.DiasOriginais,
				DiasAtuais:             r.DiasAtuais,
				DiasVariacao:           r.DiasVariacao,
				TpVariacao:             r.TpVariacao,
				FlAditivoInconsistente: r.FlAditivoInconsistente,
				FlValorSuspeito:        r.FlValorSuspeito,
			})
		}
		return &escaladaListOut{Body: out}, nil
	})
}

// ── 9. /api/v1/variacao-prazo-modalidade ─────────────────────────────────────

type variacaoPrazoOut struct {
	Body []dto.VariacaoPrazoModalidade
}

func (a *API) registerVariacaoPrazoModalidade(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_variacao_prazo_modalidade",
		Method:      http.MethodGet,
		Path:        "/api/v1/variacao-prazo-modalidade",
		Tags:        []string{"variacao-prazo-modalidade"},
		Summary:     "Variação de prazo por modalidade",
	}, func(ctx context.Context, in *anoRangeIn) (*variacaoPrazoOut, error) {
		rows, err := a.queries.ListVariacaoPrazoModalidade(ctx, sqlc.ListVariacaoPrazoModalidadeParams{
			AnoInicio: optInt32(in.AnoInicio),
			AnoFim:    optInt32(in.AnoFim),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar variação de prazo por modalidade", err)
		}
		out := make([]dto.VariacaoPrazoModalidade, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.VariacaoPrazoModalidade{
				NmModalidade:               r.NmModalidade,
				QtContratosComAditivoPrazo: r.QtContratosComAditivoPrazo,
				DiasVariacaoMedia:          r.DiasVariacaoMedia,
			})
		}
		return &variacaoPrazoOut{Body: out}, nil
	})
}

// ── 10. /api/v1/variacao-custo-modalidade (pgx/v5 dinâmico) ──────────────────

type variacaoCustoModalidadeIn struct {
	AnoInicio    int    `query:"ano_inicio" doc:"Ano inicial do período (inclusive)"`
	AnoFim       int    `query:"ano_fim" doc:"Ano final do período (inclusive)"`
	TipoVariacao string `query:"tipo_variacao" default:"todos" enum:"acrescimo,reducao,todos" doc:"Sentido da variação: acrescimo, reducao ou todos"`
}

type variacaoCustoModalidadeOut struct {
	Body []dto.VariacaoCustoModalidade
}

func (a *API) registerVariacaoCustoModalidade(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_variacao_custo_modalidade",
		Method:      http.MethodGet,
		Path:        "/api/v1/variacao-custo-modalidade",
		Tags:        []string{"variacao-custo-modalidade"},
		Summary:     "Variação de custo por modalidade",
	}, func(ctx context.Context, in *variacaoCustoModalidadeIn) (*variacaoCustoModalidadeOut, error) {
		varClause := "vl_variacao <> 0"
		switch in.TipoVariacao {
		case "acrescimo":
			varClause = "vl_variacao > 0"
		case "reducao":
			varClause = "vl_variacao < 0"
		}

		sqlStr := fmt.Sprintf(`
			SELECT
				coalesce(nm_modalidade_norm::text, '') AS nm_modalidade,
				count(*)::bigint AS qt_contratos_com_aditivo,
				coalesce(round(avg(perc_variacao), 2), 0)::text AS perc_variacao_media,
				coalesce(round((percentile_cont(0.5) WITHIN GROUP (ORDER BY perc_variacao))::numeric, 2), 0)::text AS perc_variacao_mediana,
				coalesce(round(sum(vl_variacao) * 100.0 / nullif(sum(vl_original), 0), 2), 0)::text AS perc_variacao_ponderada
			FROM marts.mart_escalada_custo
			WHERE %s
			  AND fl_aditivo_inconsistente IS NOT TRUE
			  AND fl_valor_suspeito IS NOT TRUE
			  AND ($1::int IS NULL OR ano_assinatura >= $1::int)
			  AND ($2::int IS NULL OR ano_assinatura <= $2::int)
			GROUP BY nm_modalidade_norm
			ORDER BY qt_contratos_com_aditivo DESC
		`, varClause)

		rows, err := a.pool.Query(ctx, sqlStr, optInt32(in.AnoInicio), optInt32(in.AnoFim))
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar variação de custo por modalidade", err)
		}
		defer rows.Close()

		out := make([]dto.VariacaoCustoModalidade, 0)
		for rows.Next() {
			var item dto.VariacaoCustoModalidade
			if err := rows.Scan(
				&item.NmModalidade,
				&item.QtContratosComAditivo,
				&item.PercVariacaoMedia,
				&item.PercVariacaoMediana,
				&item.PercVariacaoPonderada,
			); err != nil {
				return nil, huma.Error500InternalServerError("erro ao ler variação de custo por modalidade", err)
			}
			out = append(out, item)
		}
		if err := rows.Err(); err != nil {
			return nil, huma.Error500InternalServerError("erro ao iterar variação de custo por modalidade", err)
		}
		return &variacaoCustoModalidadeOut{Body: out}, nil
	})
}

// ── 11. /api/v1/concentracao-fornecedor ──────────────────────────────────────

type concentracaoFornecedorIn struct {
	CodUnidadeGestora string `query:"cod_unidade_gestora" doc:"Código da unidade gestora"`
	AnoInicio         int    `query:"ano_inicio" doc:"Ano inicial de ano_assinatura (inclusive)"`
	AnoFim            int    `query:"ano_fim" doc:"Ano final de ano_assinatura (inclusive)"`
	TopN              int    `query:"top_n" default:"10" minimum:"1" maximum:"100" doc:"Quantidade máxima de fornecedores retornados"`
}

type concentracaoFornecedorOut struct {
	Body []dto.ConcentracaoFornecedor
}

func (a *API) registerConcentracaoFornecedor(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_concentracao_fornecedor",
		Method:      http.MethodGet,
		Path:        "/api/v1/concentracao-fornecedor",
		Tags:        []string{"concentracao-fornecedor"},
		Summary:     "Concentração de gasto por fornecedor",
	}, func(ctx context.Context, in *concentracaoFornecedorIn) (*concentracaoFornecedorOut, error) {
		out := make([]dto.ConcentracaoFornecedor, 0, in.TopN)
		if in.CodUnidadeGestora != "" {
			rows, err := a.queries.ListConcentracaoFornecedorPorOrgao(ctx, sqlc.ListConcentracaoFornecedorPorOrgaoParams{
				CodUnidadeGestora: in.CodUnidadeGestora,
				AnoInicio:         optInt32(in.AnoInicio),
				AnoFim:            optInt32(in.AnoFim),
				TopN:              int32(in.TopN),
			})
			if err != nil {
				return nil, huma.Error500InternalServerError("erro ao consultar concentração por órgão", err)
			}
			for _, r := range rows {
				rank := r.RankNoOrgao
				out = append(out, dto.ConcentracaoFornecedor{
					CodUnidadeGestora:      r.CodUnidadeGestora,
					NmUnidadeGestora:       r.NmUnidadeGestora,
					IDContratado:           masking.MaskIDContratado(r.IDContratado),
					NmContratado:           r.NmContratado,
					VlTotalFornecedorOrgao: emptyToNil(r.VlTotalFornecedorOrgao),
					VlTotalOrgao:           emptyToNil(r.VlTotalOrgao),
					RankNoOrgao:            &rank,
					PercSobreTotalOrgao:    emptyToNil(r.PercSobreTotalOrgao),
				})
			}
		} else {
			rows, err := a.queries.ListConcentracaoFornecedorEstado(ctx, sqlc.ListConcentracaoFornecedorEstadoParams{
				AnoInicio: optInt32(in.AnoInicio),
				AnoFim:    optInt32(in.AnoFim),
				TopN:      int32(in.TopN),
			})
			if err != nil {
				return nil, huma.Error500InternalServerError("erro ao consultar concentração no estado", err)
			}
			for _, r := range rows {
				rank := r.RankEstado
				out = append(out, dto.ConcentracaoFornecedor{
					CodUnidadeGestora:       r.CodUnidadeGestora,
					NmUnidadeGestora:        emptyToNil(r.NmUnidadeGestora),
					IDContratado:            masking.MaskIDContratado(r.IDContratado),
					NmContratado:            emptyToNil(r.NmContratado),
					VlTotalFornecedorEstado: emptyToNil(r.VlTotalFornecedorEstado),
					VlTotalEstado:           emptyToNil(r.VlTotalEstado),
					RankEstado:              &rank,
					PercSobreTotalEstado:    emptyToNil(r.PercSobreTotalEstado),
				})
			}
		}
		return &concentracaoFornecedorOut{Body: out}, nil
	})
}

// ── 12. /api/v1/contratos-temporal ───────────────────────────────────────────

type contratosTemporalIn struct {
	TpRecorte         string `query:"tp_recorte" enum:",Geral,Órgão,Modalidade" doc:"Recorte da série (Geral, Órgão ou Modalidade)"`
	CodUnidadeGestora string `query:"cod_unidade_gestora" doc:"Código da unidade gestora"`
	NmModalidade      string `query:"nm_modalidade" doc:"Modalidade de licitação"`
	AnoInicio         int    `query:"ano_inicio" doc:"Ano inicial do período (inclusive)"`
	AnoFim            int    `query:"ano_fim" doc:"Ano final do período (inclusive)"`
	Limit             int    `query:"limit" default:"100000" minimum:"1" maximum:"100000" doc:"Teto de segurança"`
}

type contratosTemporalOut struct {
	Body []dto.ContratosTemporal
}

func (a *API) registerContratosTemporal(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_contratos_temporal",
		Method:      http.MethodGet,
		Path:        "/api/v1/contratos-temporal",
		Tags:        []string{"contratos-temporal"},
		Summary:     "Série temporal de valor contratado",
	}, func(ctx context.Context, in *contratosTemporalIn) (*contratosTemporalOut, error) {
		rows, err := a.queries.ListContratosTemporal(ctx, sqlc.ListContratosTemporalParams{
			TpRecorte:         optString(in.TpRecorte),
			CodUnidadeGestora: optString(in.CodUnidadeGestora),
			NmModalidade:      optString(in.NmModalidade),
			AnoInicio:         optInt32(in.AnoInicio),
			AnoFim:            optInt32(in.AnoFim),
			RowLimit:          int32(in.Limit),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar contratos temporal", err)
		}
		out := make([]dto.ContratosTemporal, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.ContratosTemporal{
				TpRecorte:               r.TpRecorte,
				AnoAssinatura:           r.AnoAssinatura,
				MesAssinatura:           r.MesAssinatura,
				CodUnidadeGestora:       r.CodUnidadeGestora,
				NmUnidadeGestora:        r.NmUnidadeGestora,
				NmModalidade:            r.NmModalidade,
				QtContratos:             r.QtContratos,
				VlTotalOriginal:         emptyToNil(r.VlTotalOriginal),
				VlTotalAtual:            emptyToNil(r.VlTotalAtual),
				VlTotalVariacao:         emptyToNil(r.VlTotalVariacao),
				QtContratosAcumuladoAno: r.QtContratosAcumuladoAno,
				VlAcumuladoAno:          emptyToNil(r.VlAcumuladoAno),
				VlMesmoMesAnoAnterior:   emptyToNil(r.VlMesmoMesAnoAnterior),
				VlVariacaoAnoAnterior:   emptyToNil(r.VlVariacaoAnoAnterior),
				PercVariacaoAnoAnterior: emptyToNil(r.PercVariacaoAnoAnterior),
				VlMediaMovel3Anos:       emptyToNil(r.VlMediaMovel3anos),
			})
		}
		return &contratosTemporalOut{Body: out}, nil
	})
}

// ── 13. /api/v1/diversidade-vencedores (+ /resumo) ───────────────────────────

type diversidadeIn struct {
	CodUnidadeGestora string `query:"cod_unidade_gestora" doc:"Código da unidade gestora"`
	AnoInicio         int    `query:"ano_inicio" doc:"Ano inicial de ano_abertura (inclusive)"`
	AnoFim            int    `query:"ano_fim" doc:"Ano final de ano_abertura (inclusive)"`
	Limit             int    `query:"limit" default:"500" minimum:"1" maximum:"5000"`
	Offset            int    `query:"offset" default:"0" minimum:"0"`
}

type diversidadeOut struct {
	Body []dto.DiversidadeVencedores
}

type diversidadeResumoIn struct {
	CodUnidadeGestora string `query:"cod_unidade_gestora" doc:"Código da unidade gestora"`
	AnoInicio         int    `query:"ano_inicio" doc:"Ano inicial de ano_abertura (inclusive)"`
	AnoFim            int    `query:"ano_fim" doc:"Ano final de ano_abertura (inclusive)"`
}

type diversidadeResumoOut struct {
	Body []dto.DiversidadeVencedoresResumo
}

func (a *API) registerDiversidadeVencedores(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_diversidade_vencedores",
		Method:      http.MethodGet,
		Path:        "/api/v1/diversidade-vencedores",
		Tags:        []string{"diversidade-vencedores"},
		Summary:     "Diversidade de vencedores por processo",
	}, func(ctx context.Context, in *diversidadeIn) (*diversidadeOut, error) {
		rows, err := a.queries.ListDiversidadeVencedores(ctx, sqlc.ListDiversidadeVencedoresParams{
			CodUnidadeGestora: optString(in.CodUnidadeGestora),
			AnoInicio:         optInt32(in.AnoInicio),
			AnoFim:            optInt32(in.AnoFim),
			RowLimit:          int32(in.Limit),
			RowOffset:         int32(in.Offset),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar diversidade de vencedores", err)
		}
		out := make([]dto.DiversidadeVencedores, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.DiversidadeVencedores{
				CodUnidadeGestora:       r.CodUnidadeGestora,
				NmUnidadeGestora:        r.NmUnidadeGestora,
				NuProcesso:              r.NuProcesso,
				QtContratos:             r.QtContratos,
				QtFornecedoresDistintos: r.QtFornecedoresDistintos,
				QtModalidadesDistintas:  r.QtModalidadesDistintas,
				VlTotalOriginal:         emptyToNil(r.VlTotalOriginal),
				VlTotalAtual:            emptyToNil(r.VlTotalAtual),
				VlTotalVariacao:         emptyToNil(r.VlTotalVariacao),
				DtPrimeiroContrato:      emptyToNil(r.DtPrimeiroContrato),
				DtUltimoContrato:        emptyToNil(r.DtUltimoContrato),
				AnoAbertura:             r.AnoAbertura,
				DsDiversidade:           r.DsDiversidade,
				RankPorDiversidade:      r.RankPorDiversidade,
			})
		}
		return &diversidadeOut{Body: out}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get_diversidade_vencedores_resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/diversidade-vencedores/resumo",
		Tags:        []string{"diversidade-vencedores"},
		Summary:     "Agregação anual de diversidade de vencedores",
	}, func(ctx context.Context, in *diversidadeResumoIn) (*diversidadeResumoOut, error) {
		rows, err := a.queries.ListDiversidadeVencedoresResumo(ctx, sqlc.ListDiversidadeVencedoresResumoParams{
			CodUnidadeGestora: optString(in.CodUnidadeGestora),
			AnoInicio:         optInt32(in.AnoInicio),
			AnoFim:            optInt32(in.AnoFim),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar resumo de diversidade", err)
		}
		out := make([]dto.DiversidadeVencedoresResumo, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.DiversidadeVencedoresResumo{
				AnoAbertura:             r.AnoAbertura,
				QtFornecedorUnico:       r.QtFornecedorUnico,
				QtMultiplosFornecedores: r.QtMultiplosFornecedores,
				QtTotal:                 r.QtTotal,
				PercMultiplos:           r.PercMultiplos,
			})
		}
		return &diversidadeResumoOut{Body: out}, nil
	})
}

// ── 14. /api/v1/escalada-custo (streaming pgx/v5) + /resumo ──────────────────

type escaladaCustoIn struct {
	CodUnidadeGestora string `query:"cod_unidade_gestora"`
	NmModalidade      string `query:"nm_modalidade"`
	AnoInicio         int    `query:"ano_inicio"`
	AnoFim            int    `query:"ano_fim"`
	Limit             int    `query:"limit" default:"500" minimum:"1" maximum:"5000"`
	Offset            int    `query:"offset" default:"0" minimum:"0"`
}

type escaladaCustoResumoIn struct {
	CodUnidadeGestora string `query:"cod_unidade_gestora"`
	NmModalidade      string `query:"nm_modalidade"`
	AnoInicio         int    `query:"ano_inicio"`
	AnoFim            int    `query:"ano_fim"`
	TipoVariacao      string `query:"tipo_variacao" default:"todos" enum:"acrescimo,reducao,todos"`
}

type escaladaCustoResumoOut struct {
	Body dto.EscaladaCustoResumo
}

func (a *API) registerEscaladaCusto(api huma.API) {
	// Streaming direto de pgx.Rows para o BodyWriter — zero acúmulo em memória (spec 047 REQ-7).
	huma.Register(api, huma.Operation{
		OperationID: "get_escalada_custo",
		Method:      http.MethodGet,
		Path:        "/api/v1/escalada-custo",
		Tags:        []string{"escalada-custo"},
		Summary:     "Escalada de custo por contrato (streaming)",
	}, func(ctx context.Context, in *escaladaCustoIn) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{
			Body: func(hctx huma.Context) {
				hctx.SetHeader("Content-Type", "application/json")
				w := hctx.BodyWriter()
				rows, err := a.pool.Query(hctx.Context(), `
					SELECT
						cod_unidade_gestora,
						nu_contrato,
						nm_unidade_gestora,
						nm_modalidade,
						ano_assinatura,
						mes_assinatura,
						coalesce(to_char(dt_assinatura, 'YYYY-MM-DD'), ''),
						id_contratado,
						nm_contratado,
						coalesce(vl_original::text, ''),
						coalesce(vl_atual::text, ''),
						coalesce(vl_variacao::text, ''),
						coalesce(perc_variacao::text, ''),
						dias_originais,
						dias_atuais,
						dias_variacao,
						tp_variacao,
						fl_aditivo_inconsistente,
						fl_valor_suspeito
					FROM marts.mart_escalada_custo
					WHERE ($1::text IS NULL OR cod_unidade_gestora = $1::text)
					  AND ($2::text IS NULL OR nm_modalidade_norm = $2::text OR nm_modalidade = $2::text)
					  AND ($3::int IS NULL OR ano_assinatura >= $3::int)
					  AND ($4::int IS NULL OR ano_assinatura <= $4::int)
					ORDER BY cod_unidade_gestora, nu_contrato
					LIMIT $5::int OFFSET $6::int
				`, optString(in.CodUnidadeGestora), optString(in.NmModalidade), optInt32(in.AnoInicio), optInt32(in.AnoFim), int32(in.Limit), int32(in.Offset))
				if err != nil {
					a.logger.Error("erro ao consultar escalada-custo", "erro", err)
					_, _ = w.Write([]byte("[]"))
					return
				}
				defer rows.Close()

				_, _ = w.Write([]byte("["))
				enc := json.NewEncoder(w)
				first := true
				for rows.Next() {
					var (
						item                                           dto.EscaladaCusto
						dtAssin, vlOrig, vlAtual, vlVar, percVar       string
					)
					if err := rows.Scan(
						&item.CodUnidadeGestora,
						&item.NuContrato,
						&item.NmUnidadeGestora,
						&item.NmModalidade,
						&item.AnoAssinatura,
						&item.MesAssinatura,
						&dtAssin,
						&item.IDContratado,
						&item.NmContratado,
						&vlOrig,
						&vlAtual,
						&vlVar,
						&percVar,
						&item.DiasOriginais,
						&item.DiasAtuais,
						&item.DiasVariacao,
						&item.TpVariacao,
						&item.FlAditivoInconsistente,
						&item.FlValorSuspeito,
					); err != nil {
						a.logger.Error("erro ao escanear escalada-custo", "erro", err)
						break
					}
					item.DtAssinatura = emptyToNil(dtAssin)
					item.IDContratado = masking.MaskIDContratado(item.IDContratado)
					item.VlOriginal = emptyToNil(vlOrig)
					item.VlAtual = emptyToNil(vlAtual)
					item.VlVariacao = emptyToNil(vlVar)
					item.PercVariacao = emptyToNil(percVar)

					if !first {
						_, _ = w.Write([]byte(","))
					}
					_ = enc.Encode(item)
					first = false
				}
				_, _ = w.Write([]byte("]"))
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get_escalada_custo_resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/escalada-custo/resumo",
		Tags:        []string{"escalada-custo"},
		Summary:     "Agregação anual server-side de escalada de custo",
	}, func(ctx context.Context, in *escaladaCustoResumoIn) (*escaladaCustoResumoOut, error) {
		pUG := optString(in.CodUnidadeGestora)
		pMod := optString(in.NmModalidade)
		pIni := optInt32(in.AnoInicio)
		pFim := optInt32(in.AnoFim)

		var out dto.EscaladaCustoResumo
		if err := a.pool.QueryRow(ctx, `
			SELECT
				count(*)::bigint AS total_contratos,
				(count(*) FILTER (WHERE fl_aditivo_inconsistente IS TRUE))::bigint AS excluidos_aditivo,
				(count(*) FILTER (WHERE fl_valor_suspeito IS TRUE))::bigint AS excluidos_valor,
				(count(*) FILTER (WHERE fl_aditivo_inconsistente IS TRUE OR fl_valor_suspeito IS TRUE))::bigint AS total_excluidos
			FROM marts.mart_escalada_custo
			WHERE ($1::text IS NULL OR cod_unidade_gestora = $1::text)
			  AND ($2::text IS NULL OR nm_modalidade_norm = $2::text OR nm_modalidade = $2::text)
			  AND ($3::int IS NULL OR ano_assinatura >= $3::int)
			  AND ($4::int IS NULL OR ano_assinatura <= $4::int)
		`, pUG, pMod, pIni, pFim).Scan(
			&out.TotalContratos,
			&out.ExcluidosAditivo,
			&out.ExcluidosValor,
			&out.TotalExcluidos,
		); err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar totais de escalada-custo", err)
		}

		extraWhere := ""
		percFilter := "vl_variacao <> 0"
		switch in.TipoVariacao {
		case "acrescimo":
			extraWhere = " AND vl_variacao > 0"
			percFilter = "vl_variacao > 0"
		case "reducao":
			extraWhere = " AND vl_variacao < 0"
			percFilter = "vl_variacao < 0"
		}

		seriesSQL := fmt.Sprintf(`
			SELECT
				ano_assinatura::int AS ano_assinatura,
				count(*)::bigint AS qt_contratos,
				coalesce(sum(vl_variacao), 0)::text AS vl_variacao_total,
				coalesce(round(avg(perc_variacao) FILTER (WHERE %s), 2), 0)::text AS perc_variacao_media,
				coalesce(round((percentile_cont(0.5) WITHIN GROUP (ORDER BY perc_variacao) FILTER (WHERE %s))::numeric, 2), 0)::text AS perc_variacao_mediana,
				coalesce(round(sum(vl_variacao) FILTER (WHERE %s) * 100.0 / nullif(sum(vl_original) FILTER (WHERE %s), 0), 2), 0)::text AS perc_variacao_ponderada
			FROM marts.mart_escalada_custo
			WHERE ($1::text IS NULL OR cod_unidade_gestora = $1::text)
			  AND ($2::text IS NULL OR nm_modalidade_norm = $2::text OR nm_modalidade = $2::text)
			  AND ($3::int IS NULL OR ano_assinatura >= $3::int)
			  AND ($4::int IS NULL OR ano_assinatura <= $4::int)
			  AND ano_assinatura IS NOT NULL
			  AND fl_aditivo_inconsistente IS NOT TRUE
			  AND fl_valor_suspeito IS NOT TRUE
			  %s
			GROUP BY ano_assinatura
			ORDER BY ano_assinatura
		`, percFilter, percFilter, percFilter, percFilter, extraWhere)

		rows, err := a.pool.Query(ctx, seriesSQL, pUG, pMod, pIni, pFim)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar série anual de escalada-custo", err)
		}
		defer rows.Close()

		out.Series = make([]dto.EscaladaCustoSerieAnual, 0)
		for rows.Next() {
			var s dto.EscaladaCustoSerieAnual
			if err := rows.Scan(
				&s.AnoAssinatura,
				&s.QtContratos,
				&s.VlVariacaoTotal,
				&s.PercVariacaoMedia,
				&s.PercVariacaoMediana,
				&s.PercVariacaoPonderada,
			); err != nil {
				return nil, huma.Error500InternalServerError("erro ao ler série anual de escalada-custo", err)
			}
			out.Series = append(out.Series, s)
		}
		if err := rows.Err(); err != nil {
			return nil, huma.Error500InternalServerError("erro ao iterar série anual de escalada-custo", err)
		}
		return &escaladaCustoResumoOut{Body: out}, nil
	})
}

// ── 15. /api/v1/fornecedor-por-segmento (+ /contratos) ───────────────────────

type fornecedorSegmentoIn struct {
	RamoAtividade string `query:"ramo_atividade"`
	NmContratado  string `query:"nm_contratado"`
	TopN          int    `query:"top_n" default:"15" minimum:"1" maximum:"100"`
	DtInicioDe    string `query:"dt_inicio_de"`
	DtInicioAte   string `query:"dt_inicio_ate"`
	DtFimAte      string `query:"dt_fim_ate"`
}

type fornecedorSegmentoOut struct {
	Body []dto.FornecedorPorSegmentoGrafico
}

type fornecedorSegmentoContratosIn struct {
	RamoAtividade string `query:"ramo_atividade"`
	NmContratado  string `query:"nm_contratado"`
	DtInicioDe    string `query:"dt_inicio_de"`
	DtInicioAte   string `query:"dt_inicio_ate"`
	DtFimAte      string `query:"dt_fim_ate"`
	Limit         int    `query:"limit" default:"150000" minimum:"1" maximum:"150000"`
}

type fornecedorSegmentoContratosOut struct {
	Body []dto.FornecedorPorSegmentoContrato
}

func (a *API) registerFornecedorPorSegmento(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get_fornecedor_por_segmento",
		Method:      http.MethodGet,
		Path:        "/api/v1/fornecedor-por-segmento",
		Tags:        []string{"fornecedor-por-segmento"},
		Summary:     "Top fornecedores por ramo de atividade",
	}, func(ctx context.Context, in *fornecedorSegmentoIn) (*fornecedorSegmentoOut, error) {
		dtDe, err := parseOptionalDate(in.DtInicioDe)
		if err != nil {
			return nil, err
		}
		dtAte, err := parseOptionalDate(in.DtInicioAte)
		if err != nil {
			return nil, err
		}
		dtFim, err := parseOptionalDate(in.DtFimAte)
		if err != nil {
			return nil, err
		}
		var likePtr *string
		if in.NmContratado != "" {
			v := "%" + in.NmContratado + "%"
			likePtr = &v
		}

		rows, err := a.queries.ListFornecedorPorSegmento(ctx, sqlc.ListFornecedorPorSegmentoParams{
			RamoAtividade:    optString(in.RamoAtividade),
			NmContratadoLike: likePtr,
			DtInicioDe:       dtDe,
			DtInicioAte:      dtAte,
			DtFimAte:         dtFim,
			TopN:             int32(in.TopN),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar fornecedores por segmento", err)
		}
		out := make([]dto.FornecedorPorSegmentoGrafico, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.FornecedorPorSegmentoGrafico{
				RamoAtividade: r.RamoAtividade,
				IDContratado:  masking.MaskIDContratado(r.IDContratado),
				NmContratado:  emptyToNil(r.NmContratado),
				VlTotal:       r.VlTotal,
			})
		}
		return &fornecedorSegmentoOut{Body: out}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get_fornecedor_por_segmento_contratos",
		Method:      http.MethodGet,
		Path:        "/api/v1/fornecedor-por-segmento/contratos",
		Tags:        []string{"fornecedor-por-segmento"},
		Summary:     "Contratos individuais por segmento",
	}, func(ctx context.Context, in *fornecedorSegmentoContratosIn) (*fornecedorSegmentoContratosOut, error) {
		dtDe, err := parseOptionalDate(in.DtInicioDe)
		if err != nil {
			return nil, err
		}
		dtAte, err := parseOptionalDate(in.DtInicioAte)
		if err != nil {
			return nil, err
		}
		dtFim, err := parseOptionalDate(in.DtFimAte)
		if err != nil {
			return nil, err
		}
		var likePtr *string
		if in.NmContratado != "" {
			v := "%" + in.NmContratado + "%"
			likePtr = &v
		}

		rows, err := a.queries.ListFornecedorPorSegmentoContratos(ctx, sqlc.ListFornecedorPorSegmentoContratosParams{
			RamoAtividade:    optString(in.RamoAtividade),
			NmContratadoLike: likePtr,
			DtInicioDe:       dtDe,
			DtInicioAte:      dtAte,
			DtFimAte:         dtFim,
			RowLimit:         int32(in.Limit),
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("erro ao consultar contratos por segmento", err)
		}
		out := make([]dto.FornecedorPorSegmentoContrato, 0, len(rows))
		for _, r := range rows {
			out = append(out, dto.FornecedorPorSegmentoContrato{
				NuContrato:    r.NuContrato,
				NmContratado:  r.NmContratado,
				VlAtual:       emptyToNil(r.VlAtual),
				DtInicio:      emptyToNil(r.DtInicio),
				DtFimAtual:    emptyToNil(r.DtFimAtual),
				RamoAtividade: r.RamoAtividade,
			})
		}
		return &fornecedorSegmentoContratosOut{Body: out}, nil
	})
}
