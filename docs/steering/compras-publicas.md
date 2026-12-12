# Steering — Compras Públicas SC

Documentação técnica interna do processo SDD para este repositório: o que
`compras-publicas-sc` precisa/espera logicamente do restante do ambiente
(camadas de dado, fluxo de ingestão, arquitetura da API/frontend). Não
descreve detalhe operacional físico (IP, hostname, nome de identity/
credential, nome de outros projetos no cluster, nome de arquivo de script
de infra) — essa fronteira é deliberada e vale mesmo em spec local não
pushada, ver `docs/memory/constitution.md` (regra 1) e a seção "Fronteira
de infra" do `CLAUDE.md` na raiz. Para decisões, incidentes e o estado real
de cada deploy, `CLAUDE.md` é a fonte de verdade; este documento descreve a
arquitetura em regime, não o histórico de como ela chegou lá.

## Fluxo de dados

```
 Portal da Transparência SC (transparencia.sc.gov.br/contratos)
   │  export manual do CSV de 51 colunas (specs 030 e 039)
   ▼
 CLI `ingest upsert` (ingest/, Go)
   │  valida cabeçalho e linhas, normaliza tipos, COPY para tabela
   │  temporária e upsert por (cdunidadegestora, nucontrato)
   ▼
 PostgreSQL, schema raw: contratos
   │  dbt run && dbt test
   ▼
 PostgreSQL, schemas staging e intermediate (views) e marts (tabelas)
   │  pgx/v5 + sqlc (api/internal/db, api/internal/sqlc)
   ▼
 API em Go (api/): rotas /api/v1/* em JSON e páginas em html/template,
 com o frontend de web/ (TypeScript + ECharts) embutido no binário
```

Os modelos de cada camada estão em [Lineage dbt](#lineage-dbt).

`raw.contratos` guarda o histórico completo recebido até hoje (não é janela
recente) — o upsert por `(cdunidadegestora, nucontrato)` é o que permite
reprocessar o CSV inteiro a cada carga sem duplicar linha nem perder
histórico que não está mais no arquivo publicado. Ver
[[030-ingestao-manual-upsert]] para o motivo de ter abandonado o fluxo
automatizado via CKAN que a spec [[009-automacao-da-ingestao]] desenhou
originalmente.

### Fronteira temporal: 2016 é piso, não é o dado real completo

`stg_contratos` corta `ano_assinatura < 2016` antes de qualquer mart
consumir o dado; `GET /api/v1/anos-disponiveis` aplica
`GREATEST(MIN(ano_assinatura), 2016)` como piso adicional no próprio SQL,
redundante com o corte do staging mas deliberado (defesa em profundidade).
O intervalo 1994–2015 existe no `raw.contratos`/seed, mas é cauda
documentada — nunca aparece em KPI, série temporal ou export. Motivo e
decisão completos em [[034-fronteira-cobertura-temporal-2016]].

## Lineage dbt

```
raw.contratos ──► stg_contratos (view, corta ano_assinatura < 2016)
                         │
      ┌──────────────────┼──────────────────────────────────┐
      │                  │                                  │
      ▼                  ▼                                  ▼
int_processos   int_contratos_por_{orgao,fornecedor,modalidade,ramo}   (intermediate, views)
      │                  │
      │     int_concentracao_fornecedor_{estado,por_orgao}
      │     int_contratos_evolucao_{anual,por_modalidade,por_orgao}
      │
      ▼
dim_datas / dim_fornecedores / dim_modalidades / dim_orgaos / dim_ramos
      │
      ▼
fct_contratos ──► fct_aditivos
      │
      └─► fct_contratos_ramo
                │
                ▼
mart_contratos_temporal · mart_concentracao_fornecedor ·
mart_diversidade_vencedores · mart_escalada_custo

control.pipeline_metadata ──► mart_pipeline_metadata
```

`mart_pipeline_metadata` espelha a data da última carga para o schema
`marts`, para a API lê-la sem permissão no schema `control`.

`dim_datas` é gerada por `dbt_utils.date_spine` em `stg_dim_datas`
(2015-01-01 a 2030-12-31) — não vem de fonte externa, é um model dbt desde
[[020-dim_datas-como-model-dbt-nao-fonte-externa]]. O período da dimensão
calendário começa antes do piso de 2016 de propósito (spec 020 não é a
mesma decisão que a spec 034 — a dimensão cobre o range, o corte de dado
real é feito em `stg_contratos`).

## Schemas Postgres em produção

| Schema | Origem | Conteúdo |
|--------|--------|----------|
| `raw` | seed dbt (carga inicial) + upsert manual (`ingest upsert`) | `contratos` — histórico completo recebido até hoje, incluindo a cauda pré-2016 não exposta |
| `staging` | dbt (view) | `stg_contratos` (corta `ano_assinatura < 2016`), `stg_dim_datas` |
| `intermediate` | dbt (view) | agregações por órgão/fornecedor/modalidade/ramo, concentração de fornecedor, evolução anual — base para as marts, não consumido direto pela API |
| `marts` | dbt (table) | dimensões (`dim_*`), fatos (`fct_*`), as 4 marts analíticas e `mart_pipeline_metadata`; é o único schema que a API consulta |
| `control` | CLI `ingest` e `ingest.sh` | `pipeline_metadata` — registro da última carga, fora do dbt |

## Ingestão — manual, sem cron automático

Não há `CronJob` k3s nem crontab de host disparando a ingestão hoje. O
cron diário que existia (linha de cron do pipeline, `run` do serviço no
compose do repo `infra`) foi
**removido deliberadamente** na spec 030 (data divergente entre repositorios; ver nota na spec 030): a fonte CKAN automatizável que o
cron dependia está congelada desde set/2025, e um disparo automático
baseado em `ETag`/`Last-Modified` do link antigo arriscava sobrescrever
silenciosamente o histórico 2011–2020 que só existe porque foi trazido
manualmente. Hoje o fluxo é o da spec [[039-estrategia-atualizacao-dados-portal]]:

1. Export manual do CSV na consulta de contratos do Portal da Transparência.
2. `ingest upsert <arquivo.csv> --dry-run` mostra quantas linhas seriam
   inseridas, atualizadas e preservadas, sem gravar.
3. `ingest upsert <arquivo.csv>` pede confirmação (ou aplica direto com
   `--yes`) e grava em `raw.contratos`.
4. `dbt run && dbt test` recalcula staging → marts. **Nunca `dbt seed` nem
   `dbt build` depois de um upsert:** os dois recarregam `raw.contratos` a
   partir do CSV versionado.

### CLI `ingest` (`ingest/`)

Binário estático em Go ([[046-cli-ingestao-go]]), com três subcomandos:

| Subcomando | Papel |
|---|---|
| `upsert` | Exige o cabeçalho com as 51 colunas, repara aspas fora da RFC 4180, descarta duplicatas do próprio arquivo e aborta sem gravar se alguma linha for inválida. `COPY`, preview, `INSERT ... ON CONFLICT DO UPDATE` e registro em `control.pipeline_metadata` ocorrem numa única transação. Encoding padrão: `iso-8859-1` |
| `process` | Filtra o CSV para as colunas conhecidas, repara linhas e isola as irrecuperáveis em quarentena ([[017-validacao-schema-tolerante]], [[019-processamento-robusto-do-CSV-real]]). Usado por `ingest.sh` |
| `gen-seed` | Gera o CSV determinístico usado nos testes e no CI |

O destino fica atrás da interface `Sink` (`ingest/internal/sink`), hoje só
com PostgreSQL.

### Rotina antiga (`ingest.sh`)

`dbt/scripts/ingest.sh` (download do CKAN, `ingest process`, `dbt seed` e
`dbt build`), a imagem do pipeline (`dbt/Dockerfile.pipeline`, que inclui o
binário `ingest`) e o workflow de build continuam no repo, mas nada os dispara
automaticamente. Não usar sobre uma base que já recebeu upsert manual. Ver
[[009-automacao-da-ingestao]] (spec superada, mantida como histórico) e
[[030-ingestao-manual-upsert]].

## Deploy

Imagem Docker (`compras-publicas-api`, API + frontend juntos desde a spec
[[022-deploy-fastapi-frontend-k3s]]), construída por `api/Dockerfile` em três
estágios:

1. `node:22-slim` gera o build do frontend (`web/`);
2. `golang:1.26-alpine` embute templates e estáticos (`embed.FS`) e compila o
   binário estático (`CGO_ENABLED=0`);
3. `gcr.io/distroless/static-debian12` recebe só o binário, sem shell nem
   gerenciador de pacotes, com UID 1000.

A imagem é publicada no GHCR por `.github/workflows/build-and-push.yml`,
disparado em push para `main` que toque `dbt/`, `ingest/`, `api/`, `web/` ou o
próprio workflow. Antes de publicar, o CI roda `dbt build`, `sqlfluff`, os
testes do frontend e `go test -race` (unitários e de integração, contra um
PostgreSQL real, [[033-suite-testes-automatizada]]), além de um smoke test da
imagem.

- **Staging**: Argo CD com `automated`/`selfHeal` — o próprio CI atualiza
  `deploy/k8s/overlays/staging/kustomization.yaml` (`newTag`) a cada push
  em `main` e o Argo CD sincroniza sozinho. Não editar esse `newTag` manualmente
  em condição normal.
- **Produção**: promoção manual — editar
  `deploy/k8s/overlays/production/kustomization.yaml` (`newTag` = um SHA já
  validado em staging) e disparar o sync do Argo CD. GitHub Actions nunca
  decide o que roda em produção.
- 2 réplicas em produção (gap de connection pool do Postgres compartilhado
  durante restart de liveness, decisão registrada no `kustomization.yaml`
  de produção); staging roda com o default do `base` (1 réplica). App é
  stateless — API de leitura, sem sessão local, então múltiplas réplicas
  não exigem coordenação.
- O container roda com `runAsNonRoot`, `readOnlyRootFilesystem`, sem
  escalonamento de privilégio e sem capabilities.
- `/health` executa `SELECT 1` no pool real (`pgxpool`, `api/internal/db`),
  com timeout de 3 s, e responde `503` se falhar — não é rota estática.
  `readinessProbe` e `livenessProbe` apontam para lá.
- No startup, o binário encerra com erro se o banco não responder ou se o
  manifest do Vite estiver ausente. Em `SIGTERM`, drena as requisições em
  andamento antes de sair.
- Fronteira de quem é dono de qual manifest: `Deployment`, `Service`,
  `Ingress` interno e `NetworkPolicy` de egress da API vivem neste repo
  (`deploy/k8s/`); o recurso `Application` do Argo CD e a borda pública vivem
  no mono-repo `infra`. A spec [[010-fronteira-deploy-argocd]] registra a
  divisão original, em que `Ingress` e `NetworkPolicy` também ficavam no
  `infra`.

## Mascaramento de dado pessoal

`api/internal/masking` classifica `id_contratado` como veio da mart
(`cpf_mascarado_na_fonte`, `cnpj` ou `nao_identificado`) mas **não
reformata** — achado da spec 012 confirmou que a fonte (portal de
transparência) já entrega CPF pré-mascarado (`***.NNN.NNN-**`) e CNPJ
formatado sem máscara, então não existe dígito cru pra mascarar neste
ponto da pipeline. O ponto existe para ser reaproveitável caso uma fonte
futura entregue CPF/CNPJ cru, não porque há mascaramento ativo hoje.

## Detalhes técnicos importantes

### Um único binário serve a API e as páginas
O roteador é `chi` (`api/internal/httpapi/server.go`) e atende:

- **`/api/v1/*`** (`api/internal/httpapi/handlers`), registradas no Huma v2,
  que valida os parâmetros (`422` quando inválidos) e gera o OpenAPI 3.1 em
  `/openapi.json` e `/docs`. São 15 domínios: `anos-disponiveis`,
  `kpis-resumo`, `modalidades`, `ramos`, `orgaos`, `perfil-fornecedores`,
  `qualidade-dado-orgao`, `top-aditivos`, `variacao-prazo-modalidade`,
  `variacao-custo-modalidade`, `concentracao-fornecedor`,
  `contratos-temporal`, `diversidade-vencedores` (+ `/resumo`),
  `escalada-custo` (+ `/resumo`) e `fornecedor-por-segmento`
  (+ `/contratos`). `variacao-prazo-modalidade` responde, mas não tem página
  própria.
- **7 páginas** em `html/template` (`api/internal/webpages`,
  `api/webembed/templates`), que só montam o HTML; os dados chegam pelo
  navegador, via `/api/v1/*`.
- **12 redirects `308`** das URLs antigas (ADR-001), `/static/*` e `/health`.

### Acesso a dados
- As queries ficam em `api/sql/queries/marts.sql`, e o `sqlc` gera o código
  tipado em `api/internal/sqlc`. Ao expor uma coluna nova de mart, atualizar a
  query e o schema em `api/sql/schema/` e gerar de novo.
- `/api/v1/escalada-custo` é a exceção: usa `pgx` direto e escreve o JSON linha
  a linha, sem montar o resultado inteiro em memória. Aceita `limit` (até
  5.000) e `offset`.
- Pool explícito de conexões em `api/internal/db/pool.go`
  ([[043-pool-conexoes-explicito]]).
- Cache em memória por réplica, com TTL configurável (`CACHE_TTL_SECONDS`,
  padrão 300 s), só em `anos-disponiveis`, `kpis-resumo`, `modalidades`,
  `ramos` e `orgaos`.

### Filtros de ano sempre passam pelo piso de `anos-disponiveis`
Qualquer página/rota que aceite filtro de ano (`ano_inicio`/`ano_fim`,
`dt_inicio_de`) deve respeitar o piso de 2016 vindo de
`/api/v1/anos-disponiveis` — nunca aceitar ano abaixo disso vindo de input
do usuário sem validar contra esse piso, senão a UI pode pedir dado que o
staging já cortou e receber resultado vazio silenciosamente.

### `web/` é Vite + ECharts, build versionado por hash de conteúdo
O build sai em `api/webembed/static` e é embutido no binário; a API lê o
`manifest.json` do Vite para achar o bundle. Os tipos TypeScript vêm de
`/openapi.json` (`npm run generate-types`).

Cache-busting via nome de arquivo com hash ([[027-cache-busting-vite-static]])
— ao validar um deploy em staging/produção, confirmar o hash do bundle
servido (`main-<hash>.js`/`.css`) contra o hash esperado do commit, não só
assumir que o container novo está servindo o build novo (bind-mount local
pode servir build obsoleto, já aconteceu — ver memória de sessão sobre
docker-compose local).

## Ver também
- `CLAUDE.md` (raiz) — regras não-negociáveis, fronteira de infra, status
  de migração e histórico de incidentes/deploys reais.
- `docs/memory/constitution.md` — regra de fronteira entre este documento
  e o repositório `infra` (nunca dado operacional físico aqui).
- [[010-fronteira-deploy-argocd]] — decisão formal da fronteira de deploy.
- [ADR-002](../adr/002-migracao-serving-api-fastapi-para-go.md), [[046-cli-ingestao-go]] e
  [[047-serving-api-go]] — migração da ingestão e da API para Go.
- [[030-ingestao-manual-upsert]] e [[039-estrategia-atualizacao-dados-portal]] —
  decisão vigente de ingestão.
- [[034-fronteira-cobertura-temporal-2016]] — decisão do piso de 2016.
