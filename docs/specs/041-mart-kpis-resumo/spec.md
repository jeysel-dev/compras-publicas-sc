# 041 — Mart de KPIs de uma linha

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

Rascunho de 2026-12-12, aguardando revisão humana. Nada implementado.

## Resumo
Os KPIs da home passam a ser calculados uma vez por execução do dbt, num mart de uma linha,
sem nenhuma mudança na resposta de `GET /api/v1/kpis-resumo`.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

- **[V]** O endpoint agrega `marts.mart_escalada_custo`, no grão de contrato, com dois
  `count(DISTINCT ...)` (`api/app/routers/kpis_resumo.py:43-52`).
- **[V]** O resultado fica 300 s em memória, por processo (linhas 14, 39 e 70; padrão em
  `api/app/config.py`).
- **[E]** O ganho é modesto: o cache já limita a consulta a uma a cada 5 minutos por pod. O
  benefício maior é ter a definição dos KPIs no dbt, testada e documentada. A VERIFICAR o tempo
  atual da consulta.

**Consumidor externo [V no repositório dele]:** outra aplicação do autor lê este endpoint pela
rede interna do cluster, chamando o Service diretamente, sem passar pelo Ingress. Ela valida a
resposta de forma estrita. O detalhe operacional fica no repositório privado de infra.

O que esse consumidor exige:

| Campo | Regra |
|---|---|
| `total_contratos`, `fornecedores_distintos`, `orgaos_distintos` | Inteiro JSON maior que zero; string ou decimal são recusados |
| `ultima_atualizacao` | Data ISO, **não nula** |
| `total_contratos` | Pelo menos 90% do último valor aceito |
| Resposta | HTTP 200 em até 2 s |

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN o dbt executar, the system SHALL materializar `marts.mart_kpis_resumo` com
  exatamente uma linha.
- REQ-2: The system SHALL calcular `total_contratos`, `fornecedores_distintos`,
  `orgaos_distintos`, `contratos_com_aditivo` e `valor_total_atual` com as definições atuais
  de `kpis_resumo.py`, sobre `mart_escalada_custo`.
- REQ-3: WHEN `/api/v1/kpis-resumo` for chamado, the system SHALL devolver os mesmos campos,
  tipos e formatos de hoje, incluindo `valor_total_atual` como string decimal.
- REQ-4: The system SHALL manter a ordem atual para `ultima_atualizacao`:
  `mart_pipeline_metadata`, depois `control.pipeline_metadata`, depois a maior `dt_assinatura`
  não futura.
- REQ-5: IF `mart_kpis_resumo` não existir ou estiver vazio, the system SHALL responder com erro
  5xx e registrar a causa, sem devolver zeros.
- REQ-6: IF o mart tiver número de linhas diferente de um, ou totais não positivos, the system
  SHALL falhar no `dbt test`.

### Não-funcionais
- REQ-7: The system SHALL manter nome, porta e rótulos do Service e do pod da API, porque o
  consumidor interno depende deles.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Ler de `ref('mart_escalada_custo')` | Ler de `fct_contratos` | Mantém a mesma população e os mesmos números |
| Mart `table`, como os demais | View materializada | Os marts já são tabelas recriadas pelo dbt |
| A API continua resolvendo `ultima_atualizacao` | Gravar a data final no mart | Preserva a cadeia atual e o comportamento quando o metadado falta |
| Manter o cache de 300 s | Remover | Não há motivo para mudar no mesmo passo |

**Diferença a aceitar:** o fallback de data usa `CURRENT_DATE`. Hoje é avaliado na requisição;
no mart, será avaliado na execução do dbt. Só muda o resultado se houver assinatura futura e
faltar o metadado de carga.

### Componentes afetados
- `dbt/models/marts/mart_kpis_resumo.sql` — novo.
- `dbt/models/marts/schema/` — descrição e testes.
- `api/app/routers/kpis_resumo.py` — troca da consulta de agregação.
- `api/tests/integration/test_kpis_resumo.py` — caso atual mantido sem alteração.

### Impacto em contratos
- **API:** nenhuma mudança. `web/src/api-types.ts` não deve mudar ao ser regenerado.
- **Consumidor externo:** nenhuma mudança esperada; validação obrigatória em staging.

### Ordem de publicação
1. Publicar a imagem do pipeline com o novo modelo.
2. Executar `dbt run && dbt test`. **Nunca `dbt seed` nem `dbt build` em produção**, porque
   sobrescreveriam `raw.contratos` ([[039-estrategia-atualizacao-dados-portal]]).
3. Confirmar que a role de leitura da API consegue ler a nova tabela.
4. Só então publicar a API.

Rollback: voltar a imagem da API. O mart pode permanecer.

## Critérios de aceite
- [ ] `test_kpis_resumo.py` passa **sem alterar o resultado esperado**.
- [ ] `select count(*) from marts.mart_kpis_resumo` devolve 1.
- [ ] Em staging, o JSON de antes e de depois é idêntico, com o mesmo dado carregado.
- [ ] Os três totais são inteiros no JSON, e `ultima_atualizacao` não é nula.
- [ ] O consumidor interno registra leitura bem-sucedida depois da troca.
- [ ] Regenerar `api-types.ts` não produz diferença.
- [ ] Os testes novos do dbt falham com tabela vazia.

## Casos de borda
- API publicada antes do mart → erro 5xx (REQ-5). A ordem de publicação evita isso.
- dbt reconstruindo marts durante a leitura → pode haver instantes em que o KPI e os marts de
  detalhe venham de execuções diferentes. Aceito.

## Riscos
- **Permissão:** a role de leitura precisa de `SELECT` em tabela nova. A VERIFICAR se há
  privilégio padrão no schema `marts` para a role que executa o dbt.
- **Ambientes:** A VERIFICAR se staging e produção leem o mesmo banco. Se sim, um único
  `dbt run` afeta os dois.

## Dependências
- Nenhuma spec bloqueia esta.
- Ação operacional: executar o pipeline antes do deploy da API.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "Aberta" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Com a consulta já em cache por 5 min, vale fazer agora? | Decidir depois de V1. Se a consulta for rápida, adiar: o ganho é só de organização | Início | Aberta |
| D2 | Se o mart faltar, responder 5xx ou voltar à consulta antiga? | 5xx, com o pipeline publicado antes da API. Manter dois caminhos esconderia a falha | Implementação | Aberta |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Quanto demora a consulta atual sem cache? | `EXPLAIN ANALYZE`, com autorização | D1 | Aberta |
| V2 | A role de leitura recebe `SELECT` automaticamente em tabela nova? | Consultar os privilégios padrão do schema `marts` | Deploy | Aberta |
| V3 | Staging e produção leem o mesmo banco? | Comparar o destino configurado em cada ambiente, sem exibir credenciais | Ordem de publicação | Aberta |

## Fora do escopo
- Novos KPIs ou mudança de definição.
- Incluir valores suspeitos ou mudar a contagem de contratos.
- Alterar o consumidor externo.

## Referências de código
- `api/app/routers/kpis_resumo.py` — consulta, cache e cadeia de data.
- `api/app/schemas/kpis_resumo.py` — contrato.
- `dbt/models/marts/mart_pipeline_metadata.sql` — outro mart de uma linha.

## Ver também
- [[026-kpis-classificacoes-rankings]] — origem dos KPIs.
- [[022-deploy-fastapi-frontend-k3s]] — role somente leitura.
