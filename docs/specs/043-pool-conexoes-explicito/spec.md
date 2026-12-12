# 043 — Pool de conexões explícito e com menos conexões ociosas

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[x] draft  [ ] em implementação  [ ] implementado  [ ] arquivado

Rascunho de 2026-12-12, aguardando revisão humana. Nada implementado.

## Resumo
Declarar no código o tamanho do pool da API, mantendo o teto de 4 conexões por pod e reduzindo
de 4 para 1 as conexões abertas sem uso.

## Contexto
Marcação: **[V]** verificado em arquivo; **[E]** estimativa; **A VERIFICAR** não confirmado.

**Correção da premissa.** O pedido original era baixar o pool "de 12 para 4 por pod". O pool já
é de 4 por pod; 12 é a soma dos três pods:

| Ambiente | Pods | Conexões por pod | Total |
|---|---|---|---|
| Produção | 2 (`deploy/k8s/overlays/production/kustomization.yaml:14-16`) | 4 | 8 |
| Staging | 1 (`deploy/k8s/base/deployment.yaml:8`) | 4 | 4 |
| **Soma** | 3 | | **12** |

- **[V]** `api/app/db.py:10` cria `AsyncConnectionPool` sem `min_size` nem `max_size`. Valem os
  padrões da biblioteca: mínimo 4 e máximo igual ao mínimo, ou seja, 4 conexões fixas.
- **[V]** A API roda com um processo por pod (`api/Dockerfile`, sem `--workers`).
- **[V]** A medição registrada no repositório privado de infra em 2026-11-04 mostrou 12 sessões,
  todas ociosas.
- **[V]** O Postgres é compartilhado e tem 57 conexões úteis. As 12 daqui são 21% desse total.

Não há falta de conexões registrada. O objetivo é deixar a configuração explícita e devolver
folga ao banco compartilhado.

## Requirements (EARS)

### Funcionais
- REQ-1: The system SHALL definir `min_size` e `max_size` do pool de forma explícita, com padrão
  1 e 4, configuráveis por variável de ambiente.
- REQ-2: WHILE não houver carga, the system SHALL manter no máximo 1 conexão aberta por pod
  depois do tempo de ociosidade da biblioteca.
- REQ-3: WHEN houver requisições simultâneas, the system SHALL abrir conexões até o máximo.
- REQ-4: IF os valores forem inválidos (mínimo negativo, máximo menor que 1 ou menor que o
  mínimo), the system SHALL recusar a inicialização com mensagem clara.
- REQ-5: IF o pool estiver esgotado além do tempo de espera definido, the system SHALL responder
  503, e não 500.

### Não-funcionais
- REQ-6: The system SHALL manter o `/health` respondendo 200 WITHIN 3 s durante a carga normal
  da página mais pesada.
- REQ-7: The system SHALL não usar mais de 16 conexões somando os ambientes, incluindo um pod
  extra durante a atualização.

## Design
### Decisões de arquitetura
| Opção | Ociosas (3 pods) | Teto (3 pods) | Avaliação |
|---|---|---|---|
| Atual, 4 fixas | 12 | 12 | Funciona, mas reserva conexões sem uso |
| **Proposta, 1 a 4** | **3** | **12** | Libera 9 sem reduzir a capacidade de pico |
| 1 a 2 | 3 | 6 | Libera também teto, com mais risco de fila e de falha no `/health` |

O máximo 2 já foi sugerido no repositório de infra, sem medir a carga. Fica como evolução
possível depois de observar o pico.

**Por que o máximo importa para o `/health`:** **[V]** ele usa o mesmo pool, com limite de 3 s
(`api/app/main.py`). Se consultas lentas ocuparem todas as conexões, a probe falha e o pod pode
ser reiniciado sem estar realmente quebrado.

### Componentes afetados
- `api/app/config.py` — novas configurações, com validação.
- `api/app/db.py` — parâmetros do pool.
- `api/app/main.py` — tratamento do esgotamento (REQ-5).
- `api/tests/` — testes de configuração e concorrência.
- `deploy/k8s/` — só se os valores forem definidos por ambiente.

### Impacto em contratos
- **API:** novo caso de 503 em saturação. Formato das respostas normais não muda.
- **`web/src/api-types.ts`:** sem mudança esperada.
- **Consumidores externos:** nenhum impacto em uso normal.

## Critérios de aceite
- [ ] Teste confirma os padrões 1 e 4 e a leitura das variáveis de ambiente.
- [ ] Valores inválidos impedem a inicialização.
- [ ] Após a ociosidade, `pg_stat_activity` mostra 1 conexão por pod em staging.
- [ ] Com 20 requisições simultâneas em `/contratos-temporal`, nunca há mais de 4 conexões por
  pod, nenhuma resposta é 500 e o `/health` segue 200.
- [ ] Latência mediana da home antes e depois registrada, com diferença menor que 10%.
- [ ] Nenhum reinício de pod nas 24 h seguintes ao deploy.

## Casos de borda
- Primeira requisição após ociosidade → paga a abertura de conexão extra; medir.
- Postgres reiniciado → o pool deve se recompor, como hoje.
- Atualização de versão em produção → um pod extra soma até 4 conexões: teto de 16.

## Riscos
- Abrir conexões sob demanda adiciona latência nos picos.
- Exportações longas em streaming prendem conexões. Ver
  [[040-paginacao-servidor-contratos-segmento]].

## Dependências
- Nenhuma bloqueante. Se a spec 040 escolher CSV em streaming, reavaliar o teto antes.

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "Aberta" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Confirma o pool de 1 a 4, dado que 4 por pod já é o valor atual? | Sim: libera 9 conexões ociosas sem reduzir o pico | Implementação | Aberta |
| D2 | Reduzir depois o teto para 2? | Não agora. Reavaliar após V2 | Não bloqueia | Aberta |
| D3 | Quanto tempo esperar por conexão antes do 503? | 5 s | REQ-5 | Aberta |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | Qual é o tempo de espera padrão da versão instalada do `psycopg_pool`? | Ler a assinatura da biblioteca instalada | D3 | Aberta |
| V2 | Qual é o pico real de conexões em uso? | Observar `pg_stat_activity` por 7 dias após o deploy | D2 | Aberta |

## Fora do escopo
- Mudar o número de réplicas ou o limite do Postgres.
- PgBouncer.
- Pools de outras aplicações.

## Referências de código
- `api/app/db.py` — pool.
- `api/app/main.py` — ciclo de vida e `/health`.
- `deploy/k8s/overlays/production/kustomization.yaml` — réplicas e motivo de serem duas.

## Ver também
- [[022-deploy-fastapi-frontend-k3s]] — desenho original do deploy.
