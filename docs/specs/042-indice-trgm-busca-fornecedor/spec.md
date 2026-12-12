# 042 — Índice de trigramas na busca por fornecedor

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

Rascunho de 2026-12-12, aguardando revisão humana. Nada implementado.

## Resumo
Índice GIN de trigramas em `marts.fct_contratos_ramo.nm_contratado`, criado pelo próprio dbt a
cada execução, para atender ao `ILIKE '%texto%'` da busca por fornecedor.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** Dois endpoints filtram com `nm_contratado ILIKE '%texto%'`
  (`api/app/routers/fornecedor_por_segmento.py:46-47` e `123-124`), ambos sobre
  `marts.fct_contratos_ramo`. São os únicos `ILIKE` da API.
- **[V]** A tabela tem índices só em `(ramo_atividade, dt_inicio)` e `fl_valor_suspeito`
  (`dbt/models/marts/fct_contratos_ramo.sql:1-8`). Um B-tree comum não atende curinga à esquerda.
- **[V]** Os marts são `table` (`dbt/dbt_project.yml`), recriados a cada execução. Um índice
  criado à mão se perderia.
- **[V]** Nenhum arquivo deste repositório cria a extensão `pg_trgm`.
- **[E]** Com ~94 mil linhas, a varredura completa pode já ser rápida. O ganho precisa ser medido.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o dbt recriar `fct_contratos_ramo`, the system SHALL deixar a nova tabela com um
  índice GIN `gin_trgm_ops` em `nm_contratado`.
- REQ-2: WHEN o dbt executar várias vezes seguidas, the system SHALL terminar cada execução com
  exatamente um índice desse tipo na tabela.
- REQ-3: IF a extensão `pg_trgm` não estiver instalada, the system SHALL falhar com mensagem que
  indique a ação necessária, sem substituir a tabela atual.
- REQ-4: The system SHALL devolver os mesmos resultados de busca de antes do índice.

### Não-funcionais
- REQ-5: The system SHALL só manter a mudança se o ganho for medido: o plano de um termo
  seletivo usa o índice e o tempo mediano cai ao menos pela metade.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Criar o índice no próprio modelo dbt | Criar à mão no banco | Seria perdido na execução seguinte |
| GIN com `gin_trgm_ops` | GiST | Tabela só de leitura entre cargas; GIN costuma ser mais rápido na busca |
| Índice **sem nome fixo** | `CREATE INDEX IF NOT EXISTS nome_fixo` | Ver a armadilha abaixo |
| Extensão criada fora do modelo | `CREATE EXTENSION` em cada execução | Separa privilégio de banco da transformação |

**Opção 1, `post_hook` (proposta):**

```sql
post_hook = "create index on {{ this }} using gin (nm_contratado gin_trgm_ops)"
```

**Opção 2, `indexes` do dbt-postgres:** acrescentar
`{'columns': ['nm_contratado gin_trgm_ops'], 'type': 'gin'}`. Depende de o adaptador inserir a
coluna sem aspas. A VERIFICAR na versão instalada (`dbt-postgres 1.9.*`).

**Armadilha do nome fixo.** Na materialização `table`, o dbt-postgres renomeia a tabela antiga
para backup e só a remove no fim. Nomes de índice são únicos por schema. Se o `post_hook` rodar
enquanto o backup existe, `IF NOT EXISTS nome_fixo` encontra o índice antigo, não cria o novo, e
a remoção do backup leva o índice embora. A VERIFICAR a ordem exata na versão instalada; o REQ-2
protege contra isso em qualquer caso.

### Ação de infra: extensão `pg_trgm`
- A extensão é **por banco**. Ela existir em outro banco do mesmo servidor não basta.
- Comando, uma única vez, no banco deste projeto: `CREATE EXTENSION IF NOT EXISTS pg_trgm;`
- A partir do PostgreSQL 13, `pg_trgm` pode ser criada por role sem superusuário que tenha
  `CREATE` no banco. A VERIFICAR se a role do pipeline tem esse privilégio; se não, é ação do
  administrador, registrada no repositório privado de infra.
- A VERIFICAR se a extensão já está instalada neste banco e em qual schema, pois o operador
  precisa estar visível no `search_path` ou ser qualificado.
- CI e ambiente local também precisam dela **antes** do `dbt build`.

### Componentes afetados
- `dbt/models/marts/fct_contratos_ramo.sql` — índice.
- `.github/workflows/build-and-push.yml` — extensão antes do passo do dbt.
- Inicialização do Postgres local — extensão.
- `dbt/tests/` — teste que consulta `pg_indexes`.

### Impacto em contratos
- **API, `web/src/api-types.ts` e consumidores externos:** nenhum.

## Critérios de aceite
- [ ] Depois de **três** `dbt run` seguidos, `pg_indexes` mostra exatamente um índice GIN de
  trigramas em `fct_contratos_ramo`.
- [ ] `EXPLAIN (ANALYZE, BUFFERS)` de antes e depois registrado nesta spec, para um termo
  seletivo, um comum e um com menos de três letras.
- [ ] Com termo seletivo, o plano usa o índice e o REQ-5 é atendido; caso contrário, a spec é
  arquivada sem a mudança.
- [ ] Sem a extensão, a execução falha e a tabela anterior continua consultável.
- [ ] `pytest -v` e `sqlfluff lint` passam.

## Casos de borda
- Busca com uma ou duas letras → trigramas não ajudam; o banco pode varrer a tabela. Aceito.
- Termo muito comum → o planejador pode preferir a varredura, corretamente.
- `%` ou `_` digitados → **[V]** hoje funcionam como curingas, porque o texto não é escapado.
  Comportamento mantido nesta spec.
- Acentos → `ILIKE` não os ignora; o índice não muda isso.

## Riscos
- O índice aumenta o tempo do `dbt run` e o uso de disco. **[E]** poucos MB; medir.
- Publicar o modelo antes da extensão faz o pipeline falhar.

## Dependências
- **Externa, bloqueante:** extensão `pg_trgm` no banco deste projeto.
- Relacionada: [[040-paginacao-servidor-contratos-segmento]]. São independentes, mas medir com a
  consulta final evita repetir o trabalho.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "Aberta" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Quem cria a extensão em produção: a role do pipeline ou o administrador? | Administrador, uma única vez: evita dar `CREATE` à role do pipeline | Deploy | Aberta |
| D2 | Vale escapar `%` e `_` e ignorar acentos na busca? | Sim, mas em spec própria, pois muda os resultados. Abrir só se for aprovado | Não bloqueia | Aberta |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | A `pg_trgm` já existe neste banco, em qual schema, e ele está no `search_path`? | Consultar `pg_extension` e o `search_path` da role do pipeline | D1 e implementação | Aberta |
| V2 | A role do pipeline tem privilégio `CREATE` no banco? | `has_database_privilege` | D1 | Aberta |
| V3 | Em que ordem o dbt cria o índice, executa os hooks e remove o backup? | Duas execuções seguidas em banco descartável; o índice deve existir após a segunda | Implementação | Aberta |
| V4 | A opção `indexes` do dbt aceita a classe de operador, dado o uso de aspas na coluna? | Compilar o modelo e ler o SQL gerado na versão instalada | Escolha entre `indexes` e hook | Aberta |

## Fora do escopo
- Busca por similaridade, ordenação por relevância ou `unaccent`.
- Índice em outros marts: nenhum endpoint busca por nome neles.
- Remover o índice de `fl_valor_suspeito`, que parece pouco seletivo.

## Referências de código
- `api/app/routers/fornecedor_por_segmento.py` — consultas.
- `dbt/models/marts/fct_contratos_ramo.sql` — modelo.

## Ver também
- [[031-fornecedor-por-segmento]] — criou a busca por nome.
