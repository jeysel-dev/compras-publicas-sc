-- name: GetAnosDisponiveis :one
SELECT
    GREATEST(MIN(ano_assinatura), 2016)::int AS ano_min,
    MAX(ano_assinatura)::int AS ano_max
FROM marts.fct_contratos;

-- name: GetKpisResumo :one
SELECT
    count(*)::bigint AS total_contratos,
    count(DISTINCT id_contratado)::bigint AS fornecedores_distintos,
    count(DISTINCT cod_unidade_gestora)::bigint AS orgaos_distintos,
    (count(*) FILTER (WHERE vl_variacao <> 0))::bigint AS contratos_com_aditivo,
    coalesce(sum(vl_atual) FILTER (WHERE fl_valor_suspeito IS NOT TRUE), 0)::text AS valor_total_atual,
    coalesce(to_char(max(dt_assinatura) FILTER (WHERE dt_assinatura <= CURRENT_DATE), 'YYYY-MM-DD'), '')::text AS ultima_atualizacao
FROM marts.mart_escalada_custo;

-- name: GetUltimaAtualizacaoMart :one
SELECT coalesce(to_char(dt_ultima_atualizacao, 'YYYY-MM-DD'), '')::text AS ultima_atualizacao
FROM marts.mart_pipeline_metadata
LIMIT 1;

-- name: GetUltimaAtualizacaoControl :one
SELECT coalesce(to_char(max(atualizado_em)::date, 'YYYY-MM-DD'), '')::text AS ultima_atualizacao
FROM control.pipeline_metadata;

-- name: ListModalidades :many
SELECT
    nm_modalidade,
    qt_contratos,
    qt_orgaos_distintos,
    qt_fornecedores_distintos,
    coalesce(vl_total_original::text, '')::text AS vl_total_original,
    coalesce(vl_total_atual::text, '')::text AS vl_total_atual,
    coalesce(vl_total_aditado::text, '')::text AS vl_total_aditado,
    coalesce(vl_total_variacao::text, '')::text AS vl_total_variacao,
    coalesce(vl_medio_contrato::text, '')::text AS vl_medio_contrato,
    coalesce(vl_maior_contrato::text, '')::text AS vl_maior_contrato,
    coalesce(vl_menor_contrato::text, '')::text AS vl_menor_contrato,
    coalesce(perc_contratos_com_aditivo::text, '')::text AS perc_contratos_com_aditivo,
    rank_por_quantidade,
    rank_por_valor,
    coalesce(perc_sobre_total_qt::text, '')::text AS perc_sobre_total_qt,
    coalesce(perc_sobre_total_valor::text, '')::text AS perc_sobre_total_valor
FROM marts.dim_modalidades
ORDER BY nm_modalidade;

-- name: ListRamos :many
SELECT
    ramo_atividade,
    qt_contratos,
    vl_total_atual::text AS vl_total_atual,
    coalesce(perc_sobre_total_qt::text, '')::text AS perc_sobre_total_qt,
    coalesce(perc_sobre_total_valor::text, '')::text AS perc_sobre_total_valor
FROM marts.dim_ramos
ORDER BY (ramo_atividade = 'Outros'), vl_total_atual DESC, ramo_atividade;

-- name: ListOrgaos :many
SELECT
    o.cod_unidade_gestora,
    o.nm_unidade_gestora,
    o.cod_gestao,
    o.nm_gestao,
    o.qt_contratos,
    o.qt_fornecedores_distintos,
    coalesce(o.vl_total_original::text, '')::text AS vl_total_original,
    coalesce(o.vl_total_atual::text, '')::text AS vl_total_atual,
    coalesce(o.vl_total_aditado::text, '')::text AS vl_total_aditado,
    coalesce(o.vl_total_variacao::text, '')::text AS vl_total_variacao,
    coalesce(o.vl_medio_contrato::text, '')::text AS vl_medio_contrato,
    coalesce(o.vl_maior_contrato::text, '')::text AS vl_maior_contrato,
    coalesce(o.vl_menor_contrato::text, '')::text AS vl_menor_contrato,
    coalesce(to_char(o.dt_primeiro_contrato, 'YYYY-MM-DD'), '')::text AS dt_primeiro_contrato,
    coalesce(to_char(o.dt_ultimo_contrato, 'YYYY-MM-DD'), '')::text AS dt_ultimo_contrato,
    o.rank_por_valor,
    o.rank_por_quantidade,
    o.ds_situacao_aditivo,
    o.ds_perfil_contratacao
FROM marts.dim_orgaos o
WHERE (
    (sqlc.narg('ano_inicio')::int IS NULL AND sqlc.narg('ano_fim')::int IS NULL)
    OR EXISTS (
        SELECT 1
        FROM marts.fct_contratos c
        WHERE c.cod_unidade_gestora = o.cod_unidade_gestora
          AND (sqlc.narg('ano_inicio')::int IS NULL OR c.ano_assinatura >= sqlc.narg('ano_inicio')::int)
          AND (sqlc.narg('ano_fim')::int IS NULL OR c.ano_assinatura <= sqlc.narg('ano_fim')::int)
    )
)
ORDER BY o.nm_unidade_gestora;

-- name: ListPerfilFornecedores :many
SELECT
    f.porte_fornecedor,
    count(*)::bigint AS qt_fornecedores,
    coalesce(sum(f.vl_total_atual)::text, '')::text AS valor_total
FROM marts.dim_fornecedores f
WHERE (
    (sqlc.narg('ano_inicio')::int IS NULL AND sqlc.narg('ano_fim')::int IS NULL)
    OR EXISTS (
        SELECT 1
        FROM marts.fct_contratos c
        WHERE c.id_contratado = f.id_contratado
          AND (sqlc.narg('ano_inicio')::int IS NULL OR c.ano_assinatura >= sqlc.narg('ano_inicio')::int)
          AND (sqlc.narg('ano_fim')::int IS NULL OR c.ano_assinatura <= sqlc.narg('ano_fim')::int)
    )
)
GROUP BY f.porte_fornecedor
ORDER BY sum(f.vl_total_atual) DESC;

-- name: ListQualidadeDadoOrgao :many
SELECT
    cod_unidade_gestora,
    coalesce((mode() WITHIN GROUP (ORDER BY nm_unidade_gestora))::text, '')::text AS nm_unidade_gestora,
    count(*)::bigint AS qt_contratos,
    (count(*) FILTER (WHERE fl_aditivo_inconsistente))::bigint AS qt_aditivo_inconsistente,
    round(100.0 * count(*) FILTER (WHERE fl_aditivo_inconsistente) / count(*), 2)::text AS perc_aditivo_inconsistente,
    (count(*) FILTER (WHERE fl_valor_suspeito))::bigint AS qt_valor_suspeito,
    round(100.0 * count(*) FILTER (WHERE fl_valor_suspeito) / count(*), 2)::text AS perc_valor_suspeito
FROM marts.mart_escalada_custo
WHERE (sqlc.narg('ano_inicio')::int IS NULL OR ano_assinatura >= sqlc.narg('ano_inicio')::int)
  AND (sqlc.narg('ano_fim')::int IS NULL OR ano_assinatura <= sqlc.narg('ano_fim')::int)
GROUP BY cod_unidade_gestora
ORDER BY qt_contratos DESC;

-- name: ListTopAditivos :many
SELECT
    cod_unidade_gestora,
    nu_contrato,
    nm_unidade_gestora,
    nm_modalidade,
    ano_assinatura,
    mes_assinatura,
    coalesce(to_char(dt_assinatura, 'YYYY-MM-DD'), '')::text AS dt_assinatura,
    id_contratado,
    nm_contratado,
    coalesce(vl_original::text, '')::text AS vl_original,
    coalesce(vl_atual::text, '')::text AS vl_atual,
    coalesce(vl_variacao::text, '')::text AS vl_variacao,
    coalesce(perc_variacao::text, '')::text AS perc_variacao,
    dias_originais,
    dias_atuais,
    dias_variacao,
    tp_variacao,
    fl_aditivo_inconsistente,
    fl_valor_suspeito
FROM marts.mart_escalada_custo
WHERE vl_variacao > 0
  AND fl_aditivo_inconsistente IS NOT TRUE
  AND fl_valor_suspeito IS NOT TRUE
ORDER BY vl_variacao DESC
LIMIT sqlc.arg('top_n')::int;

-- name: ListVariacaoPrazoModalidade :many
SELECT
    coalesce(nm_modalidade_norm::text, '')::text AS nm_modalidade,
    count(*)::bigint AS qt_contratos_com_aditivo_prazo,
    coalesce(round(avg(dias_variacao), 1)::text, '0')::text AS dias_variacao_media
FROM marts.mart_escalada_custo
WHERE dias_variacao <> 0
  AND fl_aditivo_inconsistente IS NOT TRUE
  AND fl_valor_suspeito IS NOT TRUE
  AND (sqlc.narg('ano_inicio')::int IS NULL OR ano_assinatura >= sqlc.narg('ano_inicio')::int)
  AND (sqlc.narg('ano_fim')::int IS NULL OR ano_assinatura <= sqlc.narg('ano_fim')::int)
GROUP BY nm_modalidade_norm
ORDER BY round(avg(dias_variacao), 1) DESC;

-- name: ListDiversidadeVencedores :many
SELECT
    cod_unidade_gestora,
    nm_unidade_gestora,
    nu_processo,
    qt_contratos,
    qt_fornecedores_distintos,
    qt_modalidades_distintas,
    coalesce(vl_total_original::text, '')::text AS vl_total_original,
    coalesce(vl_total_atual::text, '')::text AS vl_total_atual,
    coalesce(vl_total_variacao::text, '')::text AS vl_total_variacao,
    coalesce(to_char(dt_primeiro_contrato, 'YYYY-MM-DD'), '')::text AS dt_primeiro_contrato,
    coalesce(to_char(dt_ultimo_contrato, 'YYYY-MM-DD'), '')::text AS dt_ultimo_contrato,
    ano_abertura,
    ds_diversidade,
    rank_por_diversidade
FROM marts.mart_diversidade_vencedores
WHERE (sqlc.narg('cod_unidade_gestora')::text IS NULL OR cod_unidade_gestora = sqlc.narg('cod_unidade_gestora')::text)
  AND (sqlc.narg('ano_inicio')::int IS NULL OR ano_abertura >= sqlc.narg('ano_inicio')::int)
  AND (sqlc.narg('ano_fim')::int IS NULL OR ano_abertura <= sqlc.narg('ano_fim')::int)
ORDER BY cod_unidade_gestora, nu_processo
LIMIT sqlc.arg('row_limit')::int
OFFSET sqlc.arg('row_offset')::int;

-- name: ListDiversidadeVencedoresResumo :many
SELECT
    ano_abertura::int AS ano_abertura,
    (count(*) FILTER (WHERE ds_diversidade = 'Fornecedor único'))::bigint AS qt_fornecedor_unico,
    (count(*) FILTER (WHERE ds_diversidade = 'Múltiplos fornecedores'))::bigint AS qt_multiplos_fornecedores,
    count(*)::bigint AS qt_total,
    coalesce(
        round(
            100.0 * count(*) FILTER (WHERE ds_diversidade = 'Múltiplos fornecedores')
            / nullif(count(*), 0),
            2
        )::text,
        '0'
    )::text AS perc_multiplos
FROM marts.mart_diversidade_vencedores
WHERE ano_abertura IS NOT NULL
  AND (sqlc.narg('cod_unidade_gestora')::text IS NULL OR cod_unidade_gestora = sqlc.narg('cod_unidade_gestora')::text)
  AND (sqlc.narg('ano_inicio')::int IS NULL OR ano_abertura >= sqlc.narg('ano_inicio')::int)
  AND (sqlc.narg('ano_fim')::int IS NULL OR ano_abertura <= sqlc.narg('ano_fim')::int)
GROUP BY ano_abertura
ORDER BY ano_abertura;

-- name: ListContratosTemporal :many
SELECT
    tp_recorte,
    ano_assinatura,
    mes_assinatura,
    cod_unidade_gestora,
    nm_unidade_gestora,
    nm_modalidade,
    qt_contratos,
    coalesce(vl_total_original::text, '')::text AS vl_total_original,
    coalesce(vl_total_atual::text, '')::text AS vl_total_atual,
    coalesce(vl_total_variacao::text, '')::text AS vl_total_variacao,
    qt_contratos_acumulado_ano,
    coalesce(vl_acumulado_ano::text, '')::text AS vl_acumulado_ano,
    coalesce(vl_mesmo_mes_ano_anterior::text, '')::text AS vl_mesmo_mes_ano_anterior,
    coalesce(vl_variacao_ano_anterior::text, '')::text AS vl_variacao_ano_anterior,
    coalesce(perc_variacao_ano_anterior::text, '')::text AS perc_variacao_ano_anterior,
    coalesce(vl_media_movel_3anos::text, '')::text AS vl_media_movel_3anos
FROM marts.mart_contratos_temporal
WHERE (sqlc.narg('tp_recorte')::text IS NULL OR tp_recorte = sqlc.narg('tp_recorte')::text)
  AND (sqlc.narg('cod_unidade_gestora')::text IS NULL OR cod_unidade_gestora = sqlc.narg('cod_unidade_gestora')::text)
  AND (sqlc.narg('nm_modalidade')::text IS NULL OR nm_modalidade = sqlc.narg('nm_modalidade')::text)
  AND (sqlc.narg('ano_inicio')::int IS NULL OR ano_assinatura >= sqlc.narg('ano_inicio')::int)
  AND (sqlc.narg('ano_fim')::int IS NULL OR ano_assinatura <= sqlc.narg('ano_fim')::int)
ORDER BY tp_recorte, ano_assinatura, mes_assinatura, cod_unidade_gestora, nm_modalidade
LIMIT sqlc.arg('row_limit')::int;

-- name: ListConcentracaoFornecedorPorOrgao :many
WITH filtrado AS (
    SELECT cod_unidade_gestora, nm_unidade_gestora, id_contratado, nm_contratado, vl_total_fornecedor_orgao
    FROM marts.mart_concentracao_fornecedor
    WHERE cod_unidade_gestora = sqlc.arg('cod_unidade_gestora')::text
      AND (sqlc.narg('ano_inicio')::int IS NULL OR ano_assinatura >= sqlc.narg('ano_inicio')::int)
      AND (sqlc.narg('ano_fim')::int IS NULL OR ano_assinatura <= sqlc.narg('ano_fim')::int)
),
agregado AS (
    SELECT
        cod_unidade_gestora, nm_unidade_gestora, id_contratado, nm_contratado,
        sum(vl_total_fornecedor_orgao) AS vl_total_fornecedor_orgao
    FROM filtrado
    GROUP BY 1, 2, 3, 4
)
SELECT
    cod_unidade_gestora,
    nm_unidade_gestora,
    id_contratado,
    nm_contratado,
    coalesce(vl_total_fornecedor_orgao::text, '')::text AS vl_total_fornecedor_orgao,
    coalesce((sum(vl_total_fornecedor_orgao) OVER ())::text, '')::text AS vl_total_orgao,
    (rank() OVER (ORDER BY vl_total_fornecedor_orgao DESC NULLS LAST))::bigint AS rank_no_orgao,
    coalesce(
        round(
            vl_total_fornecedor_orgao * 100.0
            / nullif(sum(vl_total_fornecedor_orgao) OVER (), 0), 2
        )::text,
        ''
    )::text AS perc_sobre_total_orgao
FROM agregado
ORDER BY rank_no_orgao
LIMIT sqlc.arg('top_n')::int;

-- name: ListConcentracaoFornecedorEstado :many
WITH filtrado AS (
    SELECT cod_unidade_gestora, nm_unidade_gestora, id_contratado, nm_contratado, vl_total_fornecedor_orgao
    FROM marts.mart_concentracao_fornecedor
    WHERE (sqlc.narg('ano_inicio')::int IS NULL OR ano_assinatura >= sqlc.narg('ano_inicio')::int)
      AND (sqlc.narg('ano_fim')::int IS NULL OR ano_assinatura <= sqlc.narg('ano_fim')::int)
),
por_orgao AS (
    SELECT
        cod_unidade_gestora, nm_unidade_gestora, id_contratado, nm_contratado,
        sum(vl_total_fornecedor_orgao) AS vl_total_fornecedor_orgao
    FROM filtrado
    GROUP BY 1, 2, 3, 4
),
agregado AS (
    SELECT
        id_contratado,
        coalesce(max(nm_contratado)::text, '')::text AS nm_contratado,
        sum(vl_total_fornecedor_orgao) AS vl_total_fornecedor_estado,
        coalesce(((array_agg(cod_unidade_gestora ORDER BY vl_total_fornecedor_orgao DESC NULLS LAST))[1])::text, '')::text AS cod_unidade_gestora,
        coalesce(((array_agg(nm_unidade_gestora ORDER BY vl_total_fornecedor_orgao DESC NULLS LAST))[1])::text, '')::text AS nm_unidade_gestora
    FROM por_orgao
    GROUP BY id_contratado
)
SELECT
    cod_unidade_gestora,
    nm_unidade_gestora,
    id_contratado,
    nm_contratado,
    coalesce(vl_total_fornecedor_estado::text, '')::text AS vl_total_fornecedor_estado,
    coalesce((sum(vl_total_fornecedor_estado) OVER ())::text, '')::text AS vl_total_estado,
    (rank() OVER (ORDER BY vl_total_fornecedor_estado DESC NULLS LAST))::bigint AS rank_estado,
    coalesce(
        round(
            vl_total_fornecedor_estado * 100.0
            / nullif(sum(vl_total_fornecedor_estado) OVER (), 0), 2
        )::text,
        ''
    )::text AS perc_sobre_total_estado
FROM agregado
ORDER BY rank_estado
LIMIT sqlc.arg('top_n')::int;

-- name: ListFornecedorPorSegmento :many
SELECT
    ramo_atividade,
    id_contratado,
    coalesce((mode() WITHIN GROUP (ORDER BY nm_contratado))::text, '')::text AS nm_contratado,
    coalesce(sum(vl_atual)::text, '0')::text AS vl_total
FROM marts.fct_contratos_ramo
WHERE fl_valor_suspeito IS NOT TRUE
  AND (sqlc.narg('ramo_atividade')::text IS NULL OR ramo_atividade = sqlc.narg('ramo_atividade')::text)
  AND (sqlc.narg('nm_contratado_like')::text IS NULL OR nm_contratado ILIKE sqlc.narg('nm_contratado_like')::text)
  AND (sqlc.narg('dt_inicio_de')::date IS NULL OR coalesce(dt_fim_atual, dt_inicio) IS NULL OR coalesce(dt_fim_atual, dt_inicio) >= sqlc.narg('dt_inicio_de')::date)
  AND (sqlc.narg('dt_inicio_ate')::date IS NULL OR dt_inicio IS NULL OR dt_inicio <= sqlc.narg('dt_inicio_ate')::date)
  AND (sqlc.narg('dt_fim_ate')::date IS NULL OR dt_inicio IS NULL OR dt_inicio <= sqlc.narg('dt_fim_ate')::date)
GROUP BY ramo_atividade, id_contratado
ORDER BY sum(vl_atual) DESC NULLS LAST
LIMIT sqlc.arg('top_n')::int;

-- name: ListFornecedorPorSegmentoContratos :many
SELECT
    nu_contrato,
    nm_contratado,
    coalesce(vl_atual::text, '')::text AS vl_atual,
    coalesce(to_char(dt_inicio, 'YYYY-MM-DD'), '')::text AS dt_inicio,
    coalesce(to_char(dt_fim_atual, 'YYYY-MM-DD'), '')::text AS dt_fim_atual,
    ramo_atividade
FROM marts.fct_contratos_ramo
WHERE fl_valor_suspeito IS NOT TRUE
  AND (sqlc.narg('ramo_atividade')::text IS NULL OR ramo_atividade = sqlc.narg('ramo_atividade')::text)
  AND (sqlc.narg('nm_contratado_like')::text IS NULL OR nm_contratado ILIKE sqlc.narg('nm_contratado_like')::text)
  AND (sqlc.narg('dt_inicio_de')::date IS NULL OR coalesce(dt_fim_atual, dt_inicio) IS NULL OR coalesce(dt_fim_atual, dt_inicio) >= sqlc.narg('dt_inicio_de')::date)
  AND (sqlc.narg('dt_inicio_ate')::date IS NULL OR dt_inicio IS NULL OR dt_inicio <= sqlc.narg('dt_inicio_ate')::date)
  AND (sqlc.narg('dt_fim_ate')::date IS NULL OR dt_inicio IS NULL OR dt_inicio <= sqlc.narg('dt_fim_ate')::date)
ORDER BY vl_atual DESC NULLS LAST, nu_contrato DESC
LIMIT sqlc.arg('row_limit')::int;
