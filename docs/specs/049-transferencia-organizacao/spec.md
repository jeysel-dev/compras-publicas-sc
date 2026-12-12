# Transferência do repositório para a organização `jeysel-dev`

## Tipo
[ ] Nova feature  [x] Melhoria  [ ] Bug fix  [ ] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado

## Resumo
Transferir `jeysel/compras-publicas-sc` para `jeysel-dev/compras-publicas-sc` e
ajustar o que depende do dono do repositório, sem interromper staging nem produção.

## Contexto
O repositório vivia na conta pessoal, fora do padrão de organização adotado para os
demais projetos. A transferência leva histórico, issues, PRs e configurações, e o
GitHub redireciona os links do repositório e as operações `git`. Duas coisas **não**
acompanham:

- **Imagens no GHCR:** o pacote continua na conta de origem e perde o vínculo com o
  repositório. O CI usa `${{ github.repository }}`, logo passa a publicar em
  `ghcr.io/jeysel-dev/compras-publicas-sc/*`.
- **GitHub Pages (dbt docs):** a URL muda para `jeysel-dev.github.io` e a antiga não
  redireciona.

Simulação com `kustomize` antes da mudança: sem ajustar os manifests, o
`kustomize edit set image` do CI cria uma entrada que não casa com a imagem do
Deployment, e o staging continua na tag antiga **sem nenhum erro**.

## Requirements (EARS)

### Funcionais
- WHEN o CI publicar a primeira imagem após a transferência, the system SHALL
  implantá-la em staging a partir de `ghcr.io/jeysel-dev/compras-publicas-sc`.
- WHILE a produção não for promovida, the system SHALL manter nela a imagem
  `ghcr.io/jeysel/compras-publicas-sc/compras-publicas-api:2383a58`.
- The system SHALL publicar o dbt docs em
  `https://jeysel-dev.github.io/compras-publicas-sc/`.
- The system SHALL usar `github.com/jeysel-dev/compras-publicas-sc` nos módulos Go,
  no README e no rodapé do site.
- IF o pacote novo nascer privado, the system SHALL ter acesso de leitura comprovado
  no cluster e na ingestão antes da promoção de produção.

### Não-funcionais
- The system SHALL permanecer disponível durante toda a migração.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Transferir o repositório | Criar outro e migrar o histórico | Preserva PRs, issues e redirecionamento |
| Manter os nomes das imagens | Encurtar para `/api` e `/pipeline` | Muda só o dono; menos pontos de falha |
| Nos overlays, `name` novo e `newName` antigo | Trocar os dois de uma vez | A tag atual não existe no endereço novo; assim o manifest renderizado não muda até haver imagem nova |
| Manter as imagens antigas | Apagar após a migração | São o rollback |

### Componentes afetados
- `deploy/k8s/base/`, `deploy/k8s/overlays/*/kustomization.yaml` — endereço da imagem
- `api/`, `ingest/` — caminho dos módulos Go
- `api/webembed/templates/layout.html`, `README.md` — links
- Repositório de infra privado — origem do deploy e imagem da ingestão

## Casos de borda
- Push em `main` depois da transferência e antes do merge desta branch → o CI publica
  no endereço novo, mas o staging fica na tag antiga. Evitar; o merge corrige.
- Recriar `jeysel/compras-publicas-sc` → apaga o redirecionamento. Nunca fazer.
- Imagem antiga deixar de ser pública → pods em execução seguem, mas um pod novo pode
  falhar no pull. Conferir logo após a transferência (T3).

## Fora do escopo
- Renomear imagens ou apagar as antigas.
- Corrigir `.github/dependabot.yml`, que ainda monitora `pip` em `/api`.
- PRs do Dependabot abertos: acompanham a transferência.
- Reescrever links em specs antigas, que são histórico.

## Referências de código
- `.github/workflows/build-and-push.yml` — publicação e atualização do staging
- `.github/workflows/dbt-docs.yml` — publicação do dbt docs

## Ver também
- [[015-convencao-build-imagem]] — publicação e promoção manual
- [[022-deploy-fastapi-frontend-k3s]] — estrutura do deploy
