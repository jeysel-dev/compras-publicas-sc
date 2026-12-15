import "@fontsource/inter/latin-400.css";
import "@fontsource/inter/latin-500.css";
import "@fontsource/inter/latin-600.css";
import "@fontsource/inter/latin-700.css";
import { renderEscaladaCusto, type TipoVariacao } from "./charts/escalada-custo";
import { renderDiversidadeVencedores } from "./charts/diversidade-vencedores";
import { renderContratosTemporal } from "./charts/contratos-temporal";
import {
  renderConcentracaoFornecedor,
  type FiltroConcentracao,
  type ModoGraficoConcentracao,
} from "./charts/concentracao-fornecedor";
import {
  alternarVisualizacaoContratos,
  renderFornecedorPorSegmentoGrafico,
  renderFornecedorPorSegmentoRelatorio,
  type FiltroSegmentoBusca,
  type ModoGraficoSegmento,
  type ModoTabelaSegmento,
} from "./charts/fornecedor-por-segmento";
import { renderQualidadeDadoOrgao } from "./charts/qualidade-dado-orgao";
import { renderVariacaoCustoModalidade } from "./charts/variacao-custo-modalidade";
import { renderAchadosHome } from "./charts/achados-home";
import { renderHomeEvolucao } from "./charts/home-evolucao";
import { renderKpisResumo } from "./charts/kpis-resumo";
import { renderPerfilFornecedores } from "./charts/perfil-fornecedores";
import { renderPerfilOrgaos } from "./charts/perfil-orgaos";
import { renderTopAditivos } from "./charts/top-aditivos";
import {
  initFiltroAnoIntervalo,
  popularAnosPorId,
  popularModalidadesPorId,
  popularOrgaosPorId,
  popularRamos,
  type FiltrosGrafico,
  type FiltroAnoIntervalo,
} from "./charts/filtros";
import { initNavbarToggle } from "./nav";
import { initCoberturaAno } from "./cobertura";
import { initThemeToggle } from "./theme-toggle";
import "./style.css";

initNavbarToggle();
void initCoberturaAno();

let redrawActiveCharts: (() => void) | null = null;
initThemeToggle(() => {
  redrawActiveCharts?.();
});

const page = document.body.dataset.page;

if (page === "home") {
  void renderKpisResumo();
  const redrawHome = (): void => void renderHomeEvolucao("chart-home-evolucao");
  redrawActiveCharts = redrawHome;
  redrawHome();
  void renderAchadosHome();
} else if (page === "serie-temporal") {
  let filtrosAtuais: FiltrosGrafico = {};
  void popularOrgaosPorId("filtro-orgao");
  void popularModalidadesPorId("filtro-modalidade");
  void popularAnosPorId("filtro-ano-inicio");
  void popularAnosPorId("filtro-ano-fim");

  const orgaoSelect = document.getElementById("filtro-orgao") as HTMLSelectElement | null;
  const modalidadeSelect = document.getElementById("filtro-modalidade") as HTMLSelectElement | null;
  orgaoSelect?.addEventListener("change", () => {
    if (orgaoSelect.value && modalidadeSelect) modalidadeSelect.value = "";
  });
  modalidadeSelect?.addEventListener("change", () => {
    if (modalidadeSelect.value && orgaoSelect) orgaoSelect.value = "";
  });

  const rerenderContratosTemporal = (): void =>
    void renderContratosTemporal(
      "chart-contratos-temporal",
      "legenda-contratos-temporal",
      "chart-sazonalidade-mensal",
      filtrosAtuais,
    );

  document.getElementById("form-filtros-temporal")?.addEventListener("submit", (e) => {
    e.preventDefault();
    filtrosAtuais = {
      cod_unidade_gestora: orgaoSelect?.value || undefined,
      nm_modalidade: modalidadeSelect?.value || undefined,
      ano_inicio: (document.getElementById("filtro-ano-inicio") as HTMLSelectElement | null)?.value || undefined,
      ano_fim: (document.getElementById("filtro-ano-fim") as HTMLSelectElement | null)?.value || undefined,
    };
    rerenderContratosTemporal();
  });

  document.getElementById("btn-limpar-temporal")?.addEventListener("click", () => {
    for (const id of ["filtro-orgao", "filtro-modalidade", "filtro-ano-inicio", "filtro-ano-fim"]) {
      const el = document.getElementById(id) as HTMLSelectElement | null;
      if (el) el.value = "";
    }
    filtrosAtuais = {};
    rerenderContratosTemporal();
  });

  redrawActiveCharts = rerenderContratosTemporal;
  rerenderContratosTemporal();
} else if (page === "aditivos") {
  let filtrosAtuais: FiltrosGrafico = {};
  let tipoVariacaoAtual: TipoVariacao = "acrescimo";
  void popularOrgaosPorId("filtro-orgao");
  void popularModalidadesPorId("filtro-modalidade");
  void popularAnosPorId("filtro-ano-inicio");
  void popularAnosPorId("filtro-ano-fim");

  const descEscalada = document.getElementById("desc-escalada-custo");
  const descModalidade = document.getElementById("desc-variacao-modalidade");

  const atualizarDescricoesAditivos = (): void => {
    if (descEscalada !== null) {
      if (tipoVariacaoAtual === "acrescimo") {
        descEscalada.innerHTML =
          'Contratos com acréscimo de valor (<code>vl_variacao &gt; 0</code>): valor total acrescido (barras) e variação percentual ponderada (linha).';
      } else if (tipoVariacaoAtual === "reducao") {
        descEscalada.innerHTML =
          'Contratos com valor atual menor que o original (<code>vl_variacao &lt; 0</code>) — inclui majoritariamente saldos não executados no encerramento (SIGEF) e aditivos de supressão (ver <a href="/qualidade#metodologia">metodologia</a>).';
      } else {
        descEscalada.innerHTML =
          'Saldo líquido de todos os contratos com variação de valor (<code>vl_variacao &lt;&gt; 0</code>), somando acréscimos e reduções/encerramentos.';
      }
    }
    if (descModalidade !== null) {
      const rotulo =
        tipoVariacaoAtual === "acrescimo"
          ? "<strong>acréscimos</strong> (<code>vl_variacao &gt; 0</code>)"
          : tipoVariacaoAtual === "reducao"
            ? "<strong>reduções e encerramentos</strong> (<code>vl_variacao &lt; 0</code>)"
            : "<strong>saldo líquido</strong> (<code>vl_variacao &lt;&gt; 0</code>)";
      descModalidade.innerHTML = `Recorte ativo: ${rotulo}. Altere no seletor acima para comparar os sentidos de variação.`;
    }
  };

  const botoesVariacao: Array<{ id: string; modo: TipoVariacao }> = [
    { id: "btn-var-acrescimo", modo: "acrescimo" },
    { id: "btn-var-reducao", modo: "reducao" },
    { id: "btn-var-todos", modo: "todos" },
  ];

  const atualizarBotoesVariacao = (): void => {
    for (const { id, modo } of botoesVariacao) {
      const btn = document.getElementById(id);
      if (btn === null) continue;
      const ativo = modo === tipoVariacaoAtual;
      btn.classList.toggle("active", ativo);
      btn.setAttribute("aria-pressed", String(ativo));
    }
  };

  const rerenderAditivos = (): void => {
    atualizarBotoesVariacao();
    atualizarDescricoesAditivos();
    void renderEscaladaCusto("chart-escalada-custo", "legenda-escalada-custo", {
      ...filtrosAtuais,
      tipo_variacao: tipoVariacaoAtual,
    });
    void renderVariacaoCustoModalidade(
      "chart-variacao-custo-modalidade",
      "tabela-variacao-custo-modalidade",
      "btn-ver-mais-variacao-custo-modalidade",
      "insight-variacao-custo-modalidade",
      {
        ano_inicio: filtrosAtuais.ano_inicio,
        ano_fim: filtrosAtuais.ano_fim,
        tipo_variacao: tipoVariacaoAtual,
      },
    );
  };

  for (const { id, modo } of botoesVariacao) {
    document.getElementById(id)?.addEventListener("click", () => {
      if (tipoVariacaoAtual === modo) return;
      tipoVariacaoAtual = modo;
      redrawActiveCharts = rerenderAditivos;
  rerenderAditivos();
    });
  }

  document.getElementById("form-filtros-aditivos")?.addEventListener("submit", (e) => {
    e.preventDefault();
    filtrosAtuais = {
      cod_unidade_gestora: (document.getElementById("filtro-orgao") as HTMLSelectElement | null)?.value || undefined,
      nm_modalidade: (document.getElementById("filtro-modalidade") as HTMLSelectElement | null)?.value || undefined,
      ano_inicio: (document.getElementById("filtro-ano-inicio") as HTMLSelectElement | null)?.value || undefined,
      ano_fim: (document.getElementById("filtro-ano-fim") as HTMLSelectElement | null)?.value || undefined,
    };
    redrawActiveCharts = rerenderAditivos;
  rerenderAditivos();
  });

  document.getElementById("btn-limpar-aditivos")?.addEventListener("click", () => {
    for (const id of ["filtro-orgao", "filtro-modalidade", "filtro-ano-inicio", "filtro-ano-fim"]) {
      const el = document.getElementById(id) as HTMLSelectElement | null;
      if (el) el.value = "";
    }
    filtrosAtuais = {};
    tipoVariacaoAtual = "acrescimo";
    redrawActiveCharts = rerenderAditivos;
  rerenderAditivos();
  });

  redrawActiveCharts = rerenderAditivos;
  rerenderAditivos();
  const selectTopAditivos = document.getElementById("filtro-top-n-aditivos") as HTMLSelectElement | null;
  const rerenderTopAditivos = (): void => {
    const topN = Number(selectTopAditivos?.value) || 20;
    void renderTopAditivos("tabela-top-aditivos", "btn-export-top-aditivos", topN, "titulo-top-aditivos");
  };
  selectTopAditivos?.addEventListener("change", rerenderTopAditivos);
  rerenderTopAditivos();
} else if (page === "fornecedores") {
  let filtrosAtuais: FiltroConcentracao = {
    top_n: 15,
    modo_grafico: "barras",
  };

  void popularOrgaosPorId("filtro-orgao");
  void popularAnosPorId("filtro-ano-inicio");
  void popularAnosPorId("filtro-ano-fim");

  const rerenderConcentracao = (): void => {
    void renderConcentracaoFornecedor(
      "chart-concentracao-fornecedor",
      "legenda-concentracao-fornecedor",
      filtrosAtuais,
      "titulo-concentracao-fornecedor",
    );
  };

  const rerenderFornecedores = (): void => {
    rerenderConcentracao();
    void renderPerfilFornecedores(
      "chart-perfil-fornecedores",
      { ano_inicio: filtrosAtuais.ano_inicio, ano_fim: filtrosAtuais.ano_fim },
      "insight-perfil-fornecedores",
    );
  };

  document.getElementById("form-filtros-fornecedores")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const orgao = (document.getElementById("filtro-orgao") as HTMLSelectElement | null)?.value || undefined;
    const anoInicio = (document.getElementById("filtro-ano-inicio") as HTMLSelectElement | null)?.value || undefined;
    const anoFim = (document.getElementById("filtro-ano-fim") as HTMLSelectElement | null)?.value || undefined;
    filtrosAtuais = {
      ...filtrosAtuais,
      cod_unidade_gestora: orgao,
      ano_inicio: anoInicio,
      ano_fim: anoFim,
    };
    rerenderFornecedores();
  });

  document.getElementById("btn-limpar-fornecedores")?.addEventListener("click", () => {
    for (const id of ["filtro-orgao", "filtro-ano-inicio", "filtro-ano-fim"]) {
      const el = document.getElementById(id) as HTMLSelectElement | null;
      if (el) el.value = "";
    }
    filtrosAtuais = {
      ...filtrosAtuais,
      cod_unidade_gestora: undefined,
      ano_inicio: undefined,
      ano_fim: undefined,
    };
    rerenderFornecedores();
  });

  const selectTopN = document.getElementById("filtro-top-n-fornecedores") as HTMLSelectElement | null;
  selectTopN?.addEventListener("change", () => {
    filtrosAtuais = { ...filtrosAtuais, top_n: Number(selectTopN.value) || 15 };
    rerenderConcentracao();
  });

  const btnBarras = document.getElementById("btn-forn-barras");
  const btnTreemap = document.getElementById("btn-forn-treemap");
  const setModoGrafico = (modo: ModoGraficoConcentracao): void => {
    filtrosAtuais = { ...filtrosAtuais, modo_grafico: modo };
    btnBarras?.classList.toggle("active", modo === "barras");
    btnBarras?.setAttribute("aria-pressed", String(modo === "barras"));
    btnTreemap?.classList.toggle("active", modo === "treemap");
    btnTreemap?.setAttribute("aria-pressed", String(modo === "treemap"));
    rerenderConcentracao();
  };
  btnBarras?.addEventListener("click", () => setModoGrafico("barras"));
  btnTreemap?.addEventListener("click", () => setModoGrafico("treemap"));

  redrawActiveCharts = rerenderFornecedores;
  rerenderFornecedores();
} else if (page === "segmentos") {
  let filtrosAtuais: FiltroSegmentoBusca = {
    top_n: 15,
    modo_grafico: "barras",
    modo_tabela: "agrupada",
  };

  void popularRamos("filtro-ramo");
  void popularRamos("filtro-ramo-contratos");

  const pares = [
    ["filtro-ramo", "filtro-ramo-contratos"],
    ["filtro-nome-fornecedor", "filtro-nome-fornecedor-contratos"],
    ["filtro-periodo-de", "filtro-periodo-de-contratos"],
    ["filtro-periodo-ate", "filtro-periodo-ate-contratos"],
  ] as const;

  const sincronizarCampos = (origem: "topo" | "contratos"): void => {
    const srcIdx = origem === "topo" ? 0 : 1;
    const dstIdx = origem === "topo" ? 1 : 0;
    for (const par of pares) {
      const src = document.getElementById(par[srcIdx]) as HTMLInputElement | HTMLSelectElement | null;
      const dst = document.getElementById(par[dstIdx]) as HTMLInputElement | HTMLSelectElement | null;
      if (src && dst) dst.value = src.value;
    }
  };

  const lerFiltrosDoForm = (origem: "topo" | "contratos"): void => {
    sincronizarCampos(origem);
    const ramo = (document.getElementById("filtro-ramo") as HTMLSelectElement | null)?.value || undefined;
    const fornecedor =
      (document.getElementById("filtro-nome-fornecedor") as HTMLInputElement | null)?.value.trim() || undefined;
    const dtInicio = (document.getElementById("filtro-periodo-de") as HTMLInputElement | null)?.value || undefined;
    const dtFim = (document.getElementById("filtro-periodo-ate") as HTMLInputElement | null)?.value || undefined;
    filtrosAtuais = {
      ...filtrosAtuais,
      ramo_atividade: ramo,
      nm_contratado: fornecedor,
      dt_inicio_de: dtInicio,
      dt_fim_ate: dtFim,
    };
  };

  const rerenderGrafico = (): void => {
    void renderFornecedorPorSegmentoGrafico(
      "chart-fornecedor-por-segmento",
      "legenda-fornecedor-por-segmento",
      filtrosAtuais,
      "titulo-grafico-segmentos",
    );
  };

  const rerenderSegmentos = (): void => {
    rerenderGrafico();
    void renderFornecedorPorSegmentoRelatorio(
      "tabela-fornecedor-por-segmento",
      "btn-ver-mais-fornecedor-por-segmento",
      "legenda-fornecedor-por-segmento",
      filtrosAtuais,
      "btn-export-segmentos",
    );
  };

  const limparFiltros = (): void => {
    for (const [a, b] of pares) {
      const elA = document.getElementById(a) as HTMLInputElement | HTMLSelectElement | null;
      const elB = document.getElementById(b) as HTMLInputElement | HTMLSelectElement | null;
      if (elA) elA.value = "";
      if (elB) elB.value = "";
    }
    filtrosAtuais = {
      ...filtrosAtuais,
      ramo_atividade: undefined,
      nm_contratado: undefined,
      dt_inicio_de: undefined,
      dt_fim_ate: undefined,
    };
    rerenderSegmentos();
  };

  document.getElementById("form-filtros-segmentos")?.addEventListener("submit", (e) => {
    e.preventDefault();
    lerFiltrosDoForm("topo");
    rerenderSegmentos();
  });
  document.getElementById("form-filtros-contratos")?.addEventListener("submit", (e) => {
    e.preventDefault();
    lerFiltrosDoForm("contratos");
    rerenderSegmentos();
  });
  document.getElementById("btn-limpar-segmentos")?.addEventListener("click", limparFiltros);
  document.getElementById("btn-limpar-contratos")?.addEventListener("click", limparFiltros);

  const selectTopN = document.getElementById("filtro-top-n-segmentos") as HTMLSelectElement | null;
  selectTopN?.addEventListener("change", () => {
    filtrosAtuais = { ...filtrosAtuais, top_n: Number(selectTopN.value) || 15 };
    rerenderGrafico();
  });

  const btnBarras = document.getElementById("btn-modo-barras");
  const btnTreemap = document.getElementById("btn-modo-treemap");
  const setModoGrafico = (modo: ModoGraficoSegmento): void => {
    filtrosAtuais = { ...filtrosAtuais, modo_grafico: modo };
    btnBarras?.classList.toggle("active", modo === "barras");
    btnBarras?.setAttribute("aria-pressed", String(modo === "barras"));
    btnTreemap?.classList.toggle("active", modo === "treemap");
    btnTreemap?.setAttribute("aria-pressed", String(modo === "treemap"));
    rerenderGrafico();
  };
  btnBarras?.addEventListener("click", () => setModoGrafico("barras"));
  btnTreemap?.addEventListener("click", () => setModoGrafico("treemap"));

  const btnAgrupada = document.getElementById("btn-tabela-agrupada");
  const btnPlana = document.getElementById("btn-tabela-plana");
  const setModoTabela = (modo: ModoTabelaSegmento): void => {
    filtrosAtuais = { ...filtrosAtuais, modo_tabela: modo };
    btnAgrupada?.classList.toggle("active", modo === "agrupada");
    btnAgrupada?.setAttribute("aria-pressed", String(modo === "agrupada"));
    btnPlana?.classList.toggle("active", modo === "plana");
    btnPlana?.setAttribute("aria-pressed", String(modo === "plana"));
    alternarVisualizacaoContratos(
      modo,
      "tabela-fornecedor-por-segmento",
      "btn-ver-mais-fornecedor-por-segmento",
      "contratos-agrupados",
      "card-tabela-plana",
      Boolean(filtrosAtuais.ramo_atividade),
    );
  };
  btnAgrupada?.addEventListener("click", () => setModoTabela("agrupada"));
  btnPlana?.addEventListener("click", () => setModoTabela("plana"));

  redrawActiveCharts = rerenderGrafico;
  rerenderSegmentos();
} else if (page === "orgaos") {
  let filtrosAtuais: FiltrosGrafico = {};
  void popularOrgaosPorId("filtro-orgao");
  void popularAnosPorId("filtro-ano-inicio");
  void popularAnosPorId("filtro-ano-fim");

  const selectTopOrgaos = document.getElementById("filtro-top-n-orgaos") as HTMLSelectElement | null;
  const rerenderPerfilOrgaos = (): void => {
    const topN = Number(selectTopOrgaos?.value) || 10;
    void renderPerfilOrgaos(
      "chart-perfil-orgaos",
      "tabela-ranking-quantidade",
      "tabela-ranking-valor",
      { ano_inicio: filtrosAtuais.ano_inicio, ano_fim: filtrosAtuais.ano_fim },
      topN,
    );
  };
  selectTopOrgaos?.addEventListener("change", rerenderPerfilOrgaos);

  const rerenderOrgaos = (): void => {
    void renderDiversidadeVencedores("chart-diversidade-vencedores", filtrosAtuais);
    rerenderPerfilOrgaos();
  };

  document.getElementById("form-filtros-orgaos")?.addEventListener("submit", (e) => {
    e.preventDefault();
    filtrosAtuais = {
      cod_unidade_gestora: (document.getElementById("filtro-orgao") as HTMLSelectElement | null)?.value || undefined,
      ano_inicio: (document.getElementById("filtro-ano-inicio") as HTMLSelectElement | null)?.value || undefined,
      ano_fim: (document.getElementById("filtro-ano-fim") as HTMLSelectElement | null)?.value || undefined,
    };
    rerenderOrgaos();
  });

  document.getElementById("btn-limpar-orgaos")?.addEventListener("click", () => {
    for (const id of ["filtro-orgao", "filtro-ano-inicio", "filtro-ano-fim"]) {
      const el = document.getElementById(id) as HTMLSelectElement | null;
      if (el) el.value = "";
    }
    filtrosAtuais = {};
    rerenderOrgaos();
  });

  redrawActiveCharts = rerenderOrgaos;
  rerenderOrgaos();
} else if (page === "qualidade") {
  const rerenderQualidade = (filtros: FiltroAnoIntervalo): void =>
    void renderQualidadeDadoOrgao(
      "tabela-qualidade-dado-orgao",
      "btn-ver-mais-qualidade-dado-orgao",
      filtros,
      "btn-export-qualidade",
    );
  rerenderQualidade({});
  initFiltroAnoIntervalo("filtro-ano-inicio", "filtro-ano-fim", rerenderQualidade);
}
