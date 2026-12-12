# 044 — Remoção dos templates órfãos

## Tipo
[ ] Nova feature  [ ] Melhoria  [ ] Bug fix  [x] Refatoração  [ ] Spec retroativa

## Status
[ ] draft  [ ] em implementação  [x] implementado  [ ] arquivado

Contemplada na migração da camada de serving para Go ([[047-serving-api-go]], PR #24, commit `2383a58`, promovida em produção em `02b5097` em 2026-12-12): apenas os 8 templates ativos (`layout.html` + 7 páginas) foram portados para `api/webembed/templates/` (`html/template` + `embed.FS`), removendo todos os 11 templates órfãos da base e da imagem final.

## Resumo
Remover 11 dos 19 templates de `api/app/templates/`, que sobraram da consolidação de páginas
(ADR-001), depois de provar que nada os usa e de decidir sobre o texto que só existe neles.

## Contexto
Marcação: **[V]** verificado em arquivo; **A VERIFICAR** não confirmado.

A ADR-001 reduziu o site a 7 páginas e transformou as URLs antigas em redirects 308. Os templates
antigos ficaram no repositório e na imagem.

## Investigação
**[V]** Levantamento de 2026-12-12, por leitura:

- As páginas saem só de `_PAGES` (`api/app/main.py:132`), com 7 templates.
- Os 18 templates além do layout têm `{% extends "layout.html" %}`. Não há `include`, `import`
  nem `from` em nenhum.
- Busca pelo nome de cada arquivo em `.py`, `.html`, `.ts`, `.yml` e Dockerfiles:

| Em uso (8) | Sem nenhuma referência (11) |
|---|---|
| `layout.html` | `grafico_concentracao_fornecedor.html` |
| `home.html` | `grafico_diversidade_vencedores.html` |
| `grafico_serie_temporal.html` | `grafico_escalada_custo.html` |
| `pagina_aditivos.html` | `grafico_fornecedor_por_segmento.html` |
| `pagina_fornecedores.html` | `metodologia.html` |
| `pagina_segmentos.html` | `relatorio_fornecedor_por_segmento.html` |
| `pagina_orgaos.html` | `relatorio_perfil_fornecedores.html` |
| `pagina_qualidade.html` | `relatorio_perfil_orgaos.html` |
| | `relatorio_qualidade_orgao.html` |
| | `relatorio_variacao_custo.html` |
| | `relatorio_variacao_prazo.html` |

`grafico_serie_temporal.html` **está em uso**, apesar do prefixo antigo. Não remover por padrão
de nome.

**[V] Há conteúdo que pode se perder.** `metodologia.html` tem as seções "Cobertura de prazo
(dias originais/atuais)" e "Atualização", sem seção de mesmo nome em `pagina_qualidade.html`, que
a substituiu. Parte do assunto aparece lá em outras seções; a equivalência é A VERIFICAR.

## Requirements (EARS)

### Funcionais
- REQ-1: WHEN a remoção for preparada, the system SHALL ter a prova refeita no commit atual para
  cada arquivo: rotas, `TemplateResponse`, `extends`, `include`, `import`, `from` e nomes
  montados dinamicamente.
- REQ-2: IF qualquer verificação encontrar uso de um arquivo, the system SHALL mantê-lo.
- REQ-3: WHEN um template tiver texto ausente das páginas ativas, the system SHALL ter decisão
  registrada, migrar ou descartar, antes da remoção.
- REQ-4: The system SHALL manter as 7 páginas e os 12 redirects com o mesmo comportamento.
- REQ-5: WHEN os testes rodarem, the system SHALL falhar se existir template que nenhuma página
  alcance, direta ou indiretamente.

## Design
### Decisões de arquitetura
| Decisão | Alternativa considerada | Motivo |
|---------|------------------------|--------|
| Apagar; o histórico fica no git | Mover para pasta de arquivo | Evita carregar arquivo morto na imagem |
| Teste automático de órfãos | Só a verificação manual | Evita que o problema volte |
| Não mexer no TypeScript | Limpar tudo junto | Mantém a mudança pequena e fácil de reverter |

### Componentes afetados
- `api/app/templates/` — até 11 remoções.
- `api/app/templates/pagina_qualidade.html` — só se houver texto a migrar.
- `api/tests/` — teste de órfãos e de renderização das 7 páginas.

### Impacto em contratos
- **API e `web/src/api-types.ts`:** nenhum.
- **URLs públicas:** nenhuma mudança; as antigas já são redirects.

## Critérios de aceite
- [ ] Tabela de prova refeita e anexada, com comandos e saídas.
- [ ] Comparação de `metodologia.html` com `pagina_qualidade.html` registrada, com decisão para
  cada trecho exclusivo.
- [ ] As 7 páginas respondem 200 e os 12 redirects respondem 308 para o mesmo destino.
- [ ] O teste de órfãos falha ao criar um template solto e passa sem ele.
- [ ] `pytest -v` e `npm run build` passam.

## Casos de borda
- Template citado só em specs antigas → é histórico; não conta como uso. As specs não mudam.
- Elementos HTML que só existiam nos órfãos → o TypeScript que os procura pode virar código
  morto. Registrar, sem remover aqui.

## Riscos
- Baixo. O principal é perder texto de metodologia; o REQ-3 trata disso.

## Dependências
- Nenhuma. Recomendado antes da [[040-paginacao-servidor-contratos-segmento]].

## Decisões e pendências
Nada abaixo foi decidido. A recomendação é do rascunho. Ao resolver um item, trocar "Aberta" pela
resposta e a data.

### Decisões do responsável
| ID | Decisão | Recomendação | Bloqueia | Situação |
|---|---|---|---|---|
| D1 | Os trechos exclusivos de `metodologia.html` ("Cobertura de prazo" e "Atualização") vão para `/qualidade#metodologia` ou são descartados? | Migrar o que V1 mostrar que não existe em `/qualidade` | Remoção desse template | Aberta |

### Verificações
| ID | A VERIFICAR | Como resolver | Bloqueia | Situação |
|---|---|---|---|---|
| V1 | O conteúdo de `/qualidade` cobre o de `metodologia.html`? | Comparar os dois textos, trecho a trecho, e registrar o resultado aqui | D1 | Aberta |

## Fora do escopo
- Renomear `grafico_serie_temporal.html`.
- Limpar TypeScript, CSS ou redirects.

## Referências de código
- `api/app/main.py:132-177` — páginas e redirects.
- `docs/adr/001-consolidacao-dashboard-dataviz-e-agregacao-sql.md` — consolidação.

## Ver também
- [[025-navbar-paginas-relatorios]] — criou parte das páginas antigas.
