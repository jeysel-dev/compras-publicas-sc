# Spec 050 — Pod protegido desde a subida: espera da NetworkPolicy, token só onde precisa, saída mínima

Status: aprovada em 2026-12-18

A linha 3 passa a `Status: aprovada em AAAA-MM-DD` quando o dono aprovar.

## Contexto e evidência

**Origem:** specs 167 (R3) e 168 (R2–R4) do repositório `infra`, aprovadas pelo dono em 18/12/2026. Decisão do dono: uma spec por app juntando as duas, para um só ciclo CI → staging → promoção.

**Motivo (detalhe e medição na spec 168 do `infra`, repositório privado):** endurecimento de rede: o contêiner do app só deve começar depois de a NetworkPolicy estar efetivamente aplicada ao pod. A forma escolhida é um `initContainer` que espera a saída de teste ser bloqueada; sem policy, o pod não sobe (falha fechada). Validado em `staging` em 18/12/2026.

**Token de ServiceAccount (spec 167 do `infra`):** pod que não fala com a API do Kubernetes não precisa do token montado (menor privilégio).

**Neste repositório (`compras-publicas-api`):**
- `deploy/k8s/base/deployment.yaml` (`compras-publicas-api`): sem `automountServiceAccountToken` (token montado, SA `default`).
- `compras-publicas-api-egress-restrict`: DNS e `5432` para o Postgres do host; nada de porta 80 (premissa D2 vale).
- O pipeline (`compras-publicas-pipeline`, CronJob) está no repositório `infra` e é tratado pela spec 168 de lá.

## Requirements (EARS)

- R1: WHEN um pod deste app subir (Deployment, CronJob ou Job, nos dois ambientes), THE SYSTEM SHALL rodar antes o `initContainer` `espera-networkpolicy` (modelo abaixo) e só então o contêiner do app.
- R2: THE SYSTEM SHALL ter `automountServiceAccountToken: false` no Deployment.
- RN: THE SYSTEM SHALL provar em `staging` antes da promoção: pods `Running`, log do `initContainer` com "networkpolicy ativa apos N tentativas", Application `Synced`/`Healthy`, rota de saúde 200; depois, o mesmo em `production` após o sync manual.

**Modelo do `initContainer`** (spec 168 do `infra`, E1c; imagem fixada por digest). `$ALVO` é o resolvedor público da Cloudflare, por extenso no manifesto (aqui omitido: o gancho de pre-commit deste repo público recusa IPv4 em `docs/`):

```yaml
initContainers:
- name: espera-networkpolicy
  image: docker.io/library/busybox@sha256:73aaf090f3d85aa34ee199857f03fa3a95c8ede2ffd4cc2cdb5b94e566b11662   # busybox:1.36, já em cache no nó
  imagePullPolicy: IfNotPresent
  command: ["sh", "-c"]
  args:
  - |
    i=0
    while nc -w 1 "$ALVO" 80 </dev/null >/dev/null 2>&1; do
      i=$((i+1)); [ "$i" -ge 300 ] && { echo "policy nunca bloqueou"; exit 1; }
      sleep 0.2
    done
    echo "networkpolicy ativa apos $i tentativas"
  securityContext: {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, runAsNonRoot: true, runAsUser: 65534, capabilities: {drop: ["ALL"]}}
  resources: {requests: {cpu: 5m, memory: 8Mi}, limits: {cpu: 50m, memory: 16Mi}}
```

## Decisões de arquitetura

- **D1 — Onde declarar:** na `base` do Kustomize, valendo para os dois overlays (sem patch por ambiente).
- **D2 — Premissa:** nenhuma NetworkPolicy deste app libera a porta 80 para fora; se um dia liberar, o pod não sobe (falha alta). Comentário no manifesto da policy dizendo isso.


## Componentes afetados

- `deploy/k8s/base/deployment.yaml`.

## Casos de borda

- Rollout com muitos pods → a espera dura alguns segundos; o teto de 300 tentativas (~60–70 s) só estoura sem policy.
- `startupProbe`/`readinessProbe` não contam a espera (o `initContainer` roda antes); `activeDeadlineSeconds` de CronJob/Job conta: somar ~70 s de folga onde o prazo for apertado.


## Fora do escopo

- Trocar o controlador de NetworkPolicy ou mexer na plataforma (`infra`).
- O CronJob `compras-publicas-pipeline` (repositório `infra`).

## Aceite obrigatório

- `kustomize build` dos dois overlays: todo `PodSpec` com o `initContainer` `espera-networkpolicy` (contagem igual à de workloads) e `automountServiceAccountToken: false` onde R2 pede.
- CI verde; staging provado (RN); promoção pelo fluxo normal.

## Pendências registradas

- Nenhuma.

## Execução

18/12/2026, aprovada pelo dono.
- Commit `62db9cc` com push na `main` (só `deploy/` e `docs/`, sem CI; imagem inalterada `9de5b32`).
- Staging (sync automático): `Synced`/`Healthy` na revisão `62db9cc`; pod novo `Running`, log do `initContainer` "networkpolicy ativa apos 1 tentativas", sem volume de token, `/health` 200.
- Produção (sync manual no Argo CD, revisão `62db9cc`): operação `Succeeded`, `Synced`/`Healthy`, rollout dos 2 pods concluído; nos dois, espera liberada na 1ª tentativa, sem volume de token, `/health` 200.
- Aceite cumprido; a spec pode fechar.
