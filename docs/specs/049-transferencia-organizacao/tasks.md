# Tasks — Spec 049 (transferencia-organizacao)

Status: [ ] draft  [x] aprovado em 12/12/2026  [ ] em execução  [x] concluído em 12/12/2026

Commit, push e merge são gesto humano, fora destas tarefas.

---

### T1 — [x] Ajustar módulos Go, links e manifests
Nível: médio (manifest errado congela o staging em silêncio).
Caminhos: `api/`, `ingest/`, `README.md`, `deploy/k8s/`.
Aceite:
- `go build ./... && go vet -tags=integration ./... && go test ./...` em `api` e
  `ingest` → código de saída 0.
- `kustomize build deploy/k8s/overlays/{staging,production}`, antes e depois →
  `diff` vazio.
- `git grep -nE 'jeysel/compras-publicas-sc|jeysel\.github\.io' -- ':!docs/specs'` →
  só os dois `newName` dos overlays.
Parar antes de commit: sim.

### T2 — [x] Transferir o repositório
Nível: alto (altera o dono de um repositório público).
Caminhos: nenhum arquivo.
Aceite:
- `gh api repos/jeysel-dev/compras-publicas-sc --jq '.full_name+" "+.visibility'` →
  `jeysel-dev/compras-publicas-sc public`.
- `gh api repos/jeysel/compras-publicas-sc --jq .full_name` →
  `jeysel-dev/compras-publicas-sc` (redirecionamento).
- `git remote get-url origin` → `git@github.com:jeysel-dev/compras-publicas-sc.git`.
Parar antes de commit: sim.

### T3 — [x] Conferir o que ficou para trás
Nível: médio.
Caminhos: nenhum arquivo.
Aceite:
- Pull anônimo do manifest `compras-publicas-api:2383a58` e
  `compras-publicas-pipeline:latest` em `ghcr.io/jeysel/compras-publicas-sc` → `200`.
- `curl -s -o /dev/null -w '%{http_code}' https://contratos-sc.jeysel.dev/` → `200`.
- SE o pull anônimo falhar, PARAR e restaurar a visibilidade pública do pacote.
- `gh api repos/jeysel-dev/compras-publicas-sc --jq '.security_and_analysis'` → secret
  scanning e push protection `enabled`. A transferência desligou os dois; religados em
  12/12/2026.
Parar antes de commit: sim.

### T4 — [x] Validar staging após o merge
Nível: médio. Depende do merge desta branch.
Caminhos: `deploy/k8s/overlays/staging/kustomization.yaml` (alterado pelo CI).
Aceite:
- `kustomize build deploy/k8s/overlays/staging | grep image:` →
  `ghcr.io/jeysel-dev/compras-publicas-sc/compras-publicas-api:<SHA do merge>`.
- Pod de staging com essa imagem → `Ready`, sem `ImagePullBackOff`.
Parar antes de commit: sim.

### T5 — [x] Republicar o dbt docs
Nível: baixo.
Caminhos: nenhum arquivo.
Aceite:
- `gh workflow run dbt-docs.yml -R jeysel-dev/compras-publicas-sc` → run `success`.
- `curl -s -o /dev/null -w '%{http_code}' https://jeysel-dev.github.io/compras-publicas-sc/`
  → `200`.
Parar antes de commit: sim.

### T6 — [x] Ajustar o repositório de infra privado
Nível: alto (mexe na origem do deploy e na ingestão).
Caminhos: nenhum arquivo deste repositório; detalhes no repositório de infra.
Aceite:
- As aplicações de staging e produção apontam para a URL nova → `Synced`/`Healthy`.
- A ingestão usa a imagem `pipeline` do endereço novo → `docker pull` com sucesso.
Parar antes de commit: sim.

### T7 — [x] Promover produção
Nível: alto. Depende de T4 e T6.
Caminhos: `deploy/k8s/overlays/production/kustomization.yaml`.
Aceite:
- `newName` em `ghcr.io/jeysel-dev/...` e `newTag` com o SHA validado em T4 → pods
  `Ready` e `/health` `200`.
- Links do rodapé do site → `200`.
Parar antes de commit: sim.

## Rollback
- Antes do merge: transferir o repositório de volta para `jeysel`.
- Depois do merge: voltar `newName`/`newTag` para
  `ghcr.io/jeysel/compras-publicas-sc/compras-publicas-api:2383a58`.
