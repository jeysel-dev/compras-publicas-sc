CREATE SCHEMA IF NOT EXISTS marts;
CREATE SCHEMA IF NOT EXISTS control;

CREATE TABLE control.pipeline_metadata (
    chave varchar PRIMARY KEY,
    valor varchar,
    atualizado_em timestamp
);

CREATE TABLE marts.mart_pipeline_metadata (
    dt_ultima_atualizacao date
);

CREATE TABLE marts.fct_contratos (
    cod_unidade_gestora varchar NOT NULL,
    id_contratado varchar NOT NULL,
    ano_assinatura integer NOT NULL
);

CREATE TABLE marts.dim_modalidades (
    nm_modalidade varchar NOT NULL,
    qt_contratos bigint NOT NULL,
    qt_orgaos_distintos bigint,
    qt_fornecedores_distintos bigint,
    vl_total_original numeric,
    vl_total_atual numeric,
    vl_total_aditado numeric,
    vl_total_variacao numeric,
    vl_medio_contrato numeric,
    vl_maior_contrato numeric,
    vl_menor_contrato numeric,
    perc_contratos_com_aditivo numeric,
    rank_por_quantidade bigint,
    rank_por_valor bigint,
    perc_sobre_total_qt numeric,
    perc_sobre_total_valor numeric
);

CREATE TABLE marts.dim_orgaos (
    cod_unidade_gestora varchar NOT NULL,
    nm_unidade_gestora varchar NOT NULL,
    cod_gestao varchar,
    nm_gestao varchar,
    qt_contratos bigint NOT NULL,
    qt_fornecedores_distintos bigint,
    vl_total_original numeric,
    vl_total_atual numeric,
    vl_total_aditado numeric,
    vl_total_variacao numeric,
    vl_medio_contrato numeric,
    vl_maior_contrato numeric,
    vl_menor_contrato numeric,
    dt_primeiro_contrato date,
    dt_ultimo_contrato date,
    rank_por_valor bigint,
    rank_por_quantidade bigint,
    ds_situacao_aditivo varchar,
    ds_perfil_contratacao varchar
);

CREATE TABLE marts.dim_fornecedores (
    id_contratado varchar NOT NULL,
    porte_fornecedor varchar NOT NULL,
    vl_total_atual numeric
);

CREATE TABLE marts.dim_ramos (
    ramo_atividade varchar NOT NULL,
    qt_contratos bigint NOT NULL,
    vl_total_atual numeric NOT NULL,
    perc_sobre_total_qt numeric,
    perc_sobre_total_valor numeric
);

CREATE TABLE marts.mart_escalada_custo (
    cod_unidade_gestora varchar NOT NULL,
    nu_contrato varchar NOT NULL,
    nm_unidade_gestora varchar,
    nm_modalidade varchar,
    nm_modalidade_norm varchar,
    ano_assinatura integer,
    mes_assinatura integer,
    dt_assinatura date,
    id_contratado varchar NOT NULL,
    nm_contratado varchar,
    vl_original numeric,
    vl_atual numeric,
    vl_variacao numeric,
    perc_variacao numeric,
    dias_originais integer,
    dias_atuais integer,
    dias_variacao integer,
    tp_variacao varchar,
    fl_aditivo_inconsistente boolean,
    fl_valor_suspeito boolean
);

CREATE TABLE marts.mart_contratos_temporal (
    tp_recorte varchar NOT NULL,
    ano_assinatura integer NOT NULL,
    mes_assinatura integer NOT NULL,
    cod_unidade_gestora varchar,
    nm_unidade_gestora varchar,
    nm_modalidade varchar,
    qt_contratos bigint NOT NULL,
    vl_total_original numeric,
    vl_total_atual numeric,
    vl_total_variacao numeric,
    qt_contratos_acumulado_ano bigint,
    vl_acumulado_ano numeric,
    vl_mesmo_mes_ano_anterior numeric,
    vl_variacao_ano_anterior numeric,
    perc_variacao_ano_anterior numeric,
    vl_media_movel_3anos numeric
);

CREATE TABLE marts.mart_concentracao_fornecedor (
    cod_unidade_gestora varchar NOT NULL,
    nm_unidade_gestora varchar,
    id_contratado varchar NOT NULL,
    nm_contratado varchar,
    ano_assinatura integer,
    vl_total_fornecedor_orgao numeric
);

CREATE TABLE marts.mart_diversidade_vencedores (
    cod_unidade_gestora varchar NOT NULL,
    nm_unidade_gestora varchar,
    nu_processo varchar NOT NULL,
    qt_contratos bigint NOT NULL,
    qt_fornecedores_distintos bigint NOT NULL,
    qt_modalidades_distintas bigint,
    vl_total_original numeric,
    vl_total_atual numeric,
    vl_total_variacao numeric,
    dt_primeiro_contrato date,
    dt_ultimo_contrato date,
    ano_abertura integer,
    ds_diversidade varchar,
    rank_por_diversidade bigint
);

CREATE TABLE marts.fct_contratos_ramo (
    nu_contrato varchar NOT NULL,
    id_contratado varchar NOT NULL,
    nm_contratado varchar,
    vl_atual numeric,
    dt_inicio date,
    dt_fim_atual date,
    ramo_atividade varchar NOT NULL,
    fl_valor_suspeito boolean
);
