# 040 — Paginação no servidor da listagem de contratos por segmento

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

Rascunho de 2026-12-12, aguardando revisão humana. Nada implementado.

## Resumo
`GET /api/v1/fornecedor-por-segmento/contratos` passa a devolver páginas, e os totais, o
agrupamento por ramo e a exportação CSV, hoje calculados no navegador sobre o dataset
inteiro, passam a ter fonte própria no servidor.

## Contexto
Marcação usada: **[V]** verificado em arquivo deste repositório; **[E]** estimativa;
**A VERIFICAR** quando não foi possível confirmar sem executar algo.

- **[V]** O endpoint aceita `limit` até 150.000, com esse valor também como padrão, e não
  tem `offset` (`api/app/routers/fornecedor_por_segmento.py:107-116`). A descrição do
  parâmetro diz "não é paginação".
- **[V]** A consulta usa `fetchall()` e serializa tudo de uma vez (linhas 153-161).
- **[V]** Volume medido na [[031-fornecedor-por-segmento]]: 93.978 linhas em produção
  (2026-08-24). No ambiente local, 67.510 linhas geraram 13.146.296 bytes.
- **[V]** A paginação atual é só visual: `criarPaginador` fatia um array já baixado
  (`web/src/charts/pagination.ts`).
- **[V]** A spec 031 deixou `LIMIT`/`OFFSET` fora do escopo enquanto o volume ficasse na
  ordem validada. Esta spec revisa essa decisão.

**Sobre o OOM de 2026-08-21:** ele ocorreu em `/escalada-custo`, não neste endpoint
(`api/app/routers/escalada_custo.py:18-30`). Aqui o teste de carga da spec 031 passou sob
512Mi, com 127 MiB de uso. O OOM é precedente do mesmo padrão de resposta grande, não um
incidente desta rota. O limite atual do pod é 1Gi (`deploy/k8s/base/deployment.yaml:44`).

## Investigação
Três funções da página `/segmentos` dependem de ter todas as linhas no navegador
(`web/src/charts/fornecedor-por-segmento.ts`). Paginar só a API as quebraria em silêncio:

| Função | Onde | Efeito de receber só uma página |
|---|---|---|
| Resumo "N contratos, total de R$ X" | 408-416 | Contaria só a página |
| Visão "Por ramo", com quantidade e soma | 281-308 | Grupos e totais errados |
| Exportar CSV | 441-455 | Arquivo incompleto |

**[V] A ordenação atual não serve para paginar.** `ORDER BY vl_atual DESC NULLS LAST,
nu_contrato DESC` não é única: a chave do contrato é `(cod_unidade_gestora, nu_contrato)`
([[003-storage-e-chave-unica]]). Em empate, uma linha pode repetir ou sumir entre páginas.

**[V] O repositório já tem o padrão a seguir:** `/escalada-custo` e
`/diversidade-vencedores` usam `limit` (padrão 500, máximo 5.000), `offset` e um endpoint
`/resumo` separado.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o endpoint for chamado sem `limit`, the system SHALL devolver no máximo 500
  contratos.
- REQ-2: WHEN `limit` e `offset` forem informados, the system SHALL devolver a fatia
  correspondente da listagem filtrada.
- REQ-3: IF `limit` for menor que 1 ou maior que 5.000, ou `offset` for negativo, the system
  SHALL responder 422.
- REQ-4: The system SHALL ordenar por `vl_atual DESC NULLS LAST, nu_contrato DESC,
  cod_unidade_gestora`, de modo que a ordem seja total.
- REQ-5: WHEN `GET /api/v1/fornecedor-por-segmento/contratos/resumo` for chamado, the system
  SHALL devolver o total de contratos, a soma de `vl_atual` e, por ramo, a quantidade e a
  soma, usando os mesmos filtros e a mesma exclusão de `fl_valor_suspeito` da listagem.
- REQ-6: WHEN o usuário clicar em "Ver mais", the system SHALL buscar a página seguinte no
  servidor e acrescentá-la à tabela.
- REQ-7: WHEN um ramo for aberto na visão "Por ramo", the system SHALL buscar só os contratos
  daquele ramo; WHILE ele estiver fechado, the system SHALL mostrar apenas os totais do resumo.
- REQ-8: WHEN o usuário exportar o CSV, the system SHALL entregar todos os contratos do
  recorte filtrado, não só os exibidos.
- REQ-9: IF os filtros mudarem com uma busca em andamento, the system SHALL descartar a
  resposta antiga.
- REQ-10: IF a busca de uma página falhar, the system SHALL manter as linhas já exibidas e
  informar o erro.

### Não-funcionais
- REQ-11: The system SHALL manter a resposta da página padrão abaixo de 200 KB sem compressão.
  **[E]** 13.146.296 / 67.510 ≈ 195 bytes por linha, logo 500 linhas ≈ 98 KB.
- REQ-12: The system SHALL preservar no CSV o BOM, o separador `;`, os cabeçalhos e a
  neutralização de fórmulas de `web/src/charts/csv.ts`.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Corpo continua sendo uma lista; totais em `/contratos/resumo` | Envelope `{items, total}` | Segue o padrão existente e não recalcula o total a cada página |
| `LIMIT`/`OFFSET` | Paginação por cursor | Volume moderado e padrão já usado. Reavaliar se o `OFFSET` profundo ficar lento |
| Proposta para o CSV: o navegador percorre as páginas de 5.000 ao exportar | Endpoint de CSV em streaming | Reaproveita `csv.ts` e não prende uma conexão do pool durante o download ([[043-pool-conexoes-explicito]]). Custo: até ~19 chamadas para o dataset inteiro **[E]**. Ver D1 em "Decisões e pendências" |

### Componentes afetados
- `api/app/routers/fornecedor_por_segmento.py`: `offset`, novos limites, ordenação, `/resumo`.
  Extrair a montagem de filtros, hoje repetida nos dois endpoints.
- `api/app/schemas/fornecedor_por_segmento.py`: schema do resumo.
- `web/src/charts/fornecedor-por-segmento.ts` e `web/src/main.ts`: resumo, abertura por ramo,
  "Ver mais" e exportação. `alternarVisualizacaoContratos` deixa de usar
  `ultimasLinhasContratos` como dataset completo.
- `web/src/charts/pagination.ts`: continua servindo às outras tabelas; a variante remota não
  pode alterar o comportamento delas.
- `web/src/api-types.ts`: regenerado.
- `api/tests/integration/test_fornecedor_por_segmento.py`: novos casos.

O gráfico ECharts usa `/fornecedor-por-segmento`, que já é limitado por `top_n`, e **não muda**.

### Impacto em contratos
- **API pública:** mudança **incompatível em comportamento**. Quem chama sem `limit` recebia
  tudo e passará a receber 500. O formato de cada item não muda.
- **`web/src/api-types.ts`:** regenerar com `npm run generate-types`, que exige a API local em
  `localhost:8000`. Não editar à mão.
- **Consumidores externos:** nenhum encontrado neste repositório. A VERIFICAR nos logs de
  acesso antes do deploy, porque a API é pública.

## Critérios de aceite
- [ ] Sem `limit`, a resposta tem no máximo 500 itens; `limit=5001` e `offset=-1` dão 422.
- [ ] Concatenar todas as páginas com `limit=2` sobre o fixture dá a mesma lista, sem repetição
  nem falta, que uma chamada única. O fixture precisa incluir empate de `vl_atual` e mesmo
  `nu_contrato` em órgãos diferentes.
- [ ] Em `/resumo`, a soma dos ramos é igual ao total geral, para todos os filtros.
- [ ] O total do resumo é igual ao número de linhas do CSV no mesmo recorte.
- [ ] Na carga inicial de `/segmentos`, nenhuma resposta de contratos passa de 200 KB.
- [ ] Trocar filtros rapidamente não mistura resultados.
- [ ] `api-types.ts` regenerado, `npm run build` e `pytest -v` passam.

## Casos de borda
- Filtro sem resultado → lista vazia, resumo com zeros e a mensagem atual de "nenhum contrato".
- `offset` além do fim → lista vazia com 200.
- `vl_atual` nulo → no fim da ordenação; conta na quantidade e soma como zero.
- Carga de dados entre duas páginas → pode haver repetição ou falta. Aceito: a carga é manual
  e pouco frequente ([[039-estrategia-atualizacao-dados-portal]]).

## Riscos
- O resumo adiciona uma agregação por filtro. A VERIFICAR o tempo com `EXPLAIN ANALYZE`.
- O proxy limita a taxa de requisições. A exportação em muitas páginas pode receber 429, então
  deve ser sequencial e tratar esse erro.
- Cache de navegador com JS antigo mostraria só 500 linhas até recarregar.

## Dependências
- Nenhuma obrigatória.
- Recomendado antes: [[044-remocao-templates-orfaos]], que elimina templates antigos que usam os
  mesmos elementos de página.
- Relacionada: [[042-indice-trgm-busca-fornecedor]], pois listagem e resumo usam o mesmo `ILIKE`.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "Aberta" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | A exportação CSV fica no navegador, percorrendo páginas, ou vai para um endpoint? | Navegador: não cria rota nem prende conexão do pool | Implementação | Aberta |
| D2 | O novo padrão de 500 linhas, para quem chama sem `limit`, é aceitável em `/api/v1`? Precisa de aviso no README? | Aceitar e avisar no README, depois de V1 | Deploy | Aberta |
| D3 | Incluir o órgão na resposta, já que `nu_contrato` sozinho não identifica o contrato? | Incluir: é um campo a mais e não quebra quem já consome | Implementação | Aberta |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Há consumidor externo que chama sem `limit`? | Consultar os logs de acesso, com autorização | D2 | Aberta |
| V2 | Quanto demora a consulta de resumo por filtro? | `EXPLAIN ANALYZE` com o segmento de maior volume | Deploy | Aberta |

## Fora do escopo
- Novas colunas ou filtros.
- `/contratos-temporal`, que também devolve a série completa (~10.810 linhas).
- Modelos incrementais e views materializadas.

## Referências de código
- `api/app/routers/fornecedor_por_segmento.py:84-161` — endpoint atual.
- `api/app/routers/escalada_custo.py:49-97` — paginação e streaming de referência.
- `web/src/charts/fornecedor-por-segmento.ts:253-457` — consumo no frontend.

## Ver também
- [[031-fornecedor-por-segmento]] — criou o endpoint e mediu o volume.
- [[033-suite-testes-automatizada]] — padrão dos testes de integração.
