import * as echarts from "echarts";
import type { FiltrosGrafico } from "./filtros";
import { setLegendaExclusao } from "./legend";
import { formatarMoedaBRL, formatarMoedaCompactaBRL, formatarPercentual } from "./format";
import { axisTheme, chartTheme, isMobileViewport, legendTheme, tituloResponsivo, tooltipTheme } from "./theme";

export type TipoVariacao = "acrescimo" | "reducao" | "todos";

export interface FiltrosEscalada extends FiltrosGrafico {
  tipo_variacao?: TipoVariacao;
}

interface EscaladaCustoSerieAnual {
  ano_assinatura: number;
  qt_contratos: number;
  vl_variacao_total: string | number;
  perc_variacao_media: string | number;
  perc_variacao_mediana: string | number;
  perc_variacao_ponderada: string | number;
}

interface EscaladaCustoResumo {
  total_contratos: number;
  excluidos_aditivo: number;
  excluidos_valor: number;
  total_excluidos: number;
  series: EscaladaCustoSerieAnual[];
}

const CONFIG_MODO: Record<
  TipoVariacao,
  {
    titulo: string;
    serieBarra: string;
    corBarra: string;
    labelContagem: string;
    mostrarRefLegal: boolean;
  }
> = {
  acrescimo: {
    titulo: "Escalada de custo por ano de assinatura (acréscimos)",
    serieBarra: "Acréscimo total (R$)",
    corBarra: "#1d4ed8",
    labelContagem: "Contratos com acréscimo",
    mostrarRefLegal: true,
  },
  reducao: {
    titulo: "Reduções e encerramentos por ano de assinatura",
    serieBarra: "Redução total (R$)",
    corBarra: "#0f766e",
    labelContagem: "Contratos com redução/encerramento",
    mostrarRefLegal: false,
  },
  todos: {
    titulo: "Saldo líquido de variação por ano de assinatura",
    serieBarra: "Variação líquida (R$)",
    corBarra: "#1d4ed8",
    labelContagem: "Contratos válidos",
    mostrarRefLegal: true,
  },
};

export async function renderEscaladaCusto(
  containerId: string,
  legendaId: string,
  filtros: FiltrosEscalada = {},
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const modo: TipoVariacao = filtros.tipo_variacao ?? "todos";
  const cfg = CONFIG_MODO[modo];

  const params = new URLSearchParams();
  if (filtros.cod_unidade_gestora) params.set("cod_unidade_gestora", filtros.cod_unidade_gestora);
  if (filtros.nm_modalidade) params.set("nm_modalidade", filtros.nm_modalidade);
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);
  if (filtros.tipo_variacao) params.set("tipo_variacao", filtros.tipo_variacao);
  const query = params.toString();

  // Agregação server-side no PostgreSQL (~1 KB em vez de ~15 MB de linhas brutas)
  const resposta = await fetch(`/api/v1/escalada-custo/resumo${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const resumo = (await resposta.json()) as EscaladaCustoResumo;
  const mobile = isMobileViewport();
  const t = chartTheme();
  const ax = axisTheme(t);
  const corBarra = modo === "reducao" ? t.success : t.primary;

  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);
  chart.setOption(
    {
      title: tituloResponsivo(cfg.titulo),
      tooltip: {
        ...tooltipTheme(t),
        trigger: "axis",
        axisPointer: { type: "cross" },
        formatter: (params: unknown) => {
          const lista = Array.isArray(params) ? params : [params];
          const primeiro = lista[0] as { dataIndex?: number } | undefined;
          const idx = primeiro?.dataIndex ?? -1;
          const item = resumo.series[idx];
          if (!item) return "";
          return [
            `<strong>${item.ano_assinatura}</strong>`,
            `${cfg.serieBarra}: <strong>${formatarMoedaBRL(Number(item.vl_variacao_total))}</strong>`,
            `Variação ponderada: <strong>${formatarPercentual(Number(item.perc_variacao_ponderada))}</strong>`,
            `Mediana: ${formatarPercentual(Number(item.perc_variacao_mediana))}`,
            `Média aritmética: ${formatarPercentual(Number(item.perc_variacao_media))}`,
            `${cfg.labelContagem}: ${item.qt_contratos.toLocaleString("pt-BR")}`,
          ].join("<br/>");
        },
      },
      legend: { ...legendTheme(t), bottom: 0, left: "center" },
      grid: { left: mobile ? 8 : 24, right: mobile ? 8 : 24, top: 52, bottom: 42, containLabel: true },
      xAxis: {
        ...ax,
        type: "category",
        data: resumo.series.map((item) => String(item.ano_assinatura)),
      },
      yAxis: [
        {
          ...ax,
          type: "value",
          name: mobile ? undefined : cfg.serieBarra,
          axisLabel: {
            ...ax.axisLabel,
            formatter: (value: number) => formatarMoedaCompactaBRL(value),
          },
        },
        {
          ...ax,
          type: "value",
          name: mobile ? undefined : "Variação ponderada (%)",
          splitLine: { show: false },
          axisLabel: {
            ...ax.axisLabel,
            formatter: (value: number) => `${value}%`,
          },
        },
      ],
      series: [
        {
          name: cfg.serieBarra,
          type: "bar",
          yAxisIndex: 0,
          itemStyle: { color: corBarra, borderRadius: modo === "reducao" ? [0, 0, 4, 4] : [4, 4, 0, 0] },
          tooltip: {
            valueFormatter: (value: number | string) => formatarMoedaBRL(Number(value)),
          },
          data: resumo.series.map((item) => Number(item.vl_variacao_total)),
        },
        {
          name: "Variação ponderada (%)",
          type: "line",
          yAxisIndex: 1,
          smooth: true,
          itemStyle: { color: t.tertiary },
          ...(cfg.mostrarRefLegal
            ? {
                markLine: {
                  silent: true,
                  symbol: "none",
                  lineStyle: { type: "dashed", color: t.tertiary },
                  label: { formatter: "Ref. legal 25%", position: "insideEndTop", color: t.tertiary },
                  data: [{ yAxis: 25 }],
                },
              }
            : {}),
          data: resumo.series.map((item) => Number(item.perc_variacao_ponderada)),
        },
      ],
    },
    true,
  );

  requestAnimationFrame(() => chart.resize());
  if (instanciaExistente === undefined) {
    window.addEventListener("resize", () => chart.resize());
  }

  setLegendaExclusao(
    legendaId,
    `${resumo.total_excluidos.toLocaleString("pt-BR")} de ${resumo.total_contratos.toLocaleString("pt-BR")} contratos ` +
      `excluídos desta agregação por inconsistência de dado (${resumo.excluidos_aditivo.toLocaleString("pt-BR")} por ` +
      `aditivo, ${resumo.excluidos_valor.toLocaleString("pt-BR")} por valor implausível; ver ` +
      `<a href="/qualidade#metodologia">metodologia</a>).`,
  );
}
