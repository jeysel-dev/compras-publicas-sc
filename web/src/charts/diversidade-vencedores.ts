import * as echarts from "echarts";
import type { FiltrosGrafico } from "./filtros";
import { formatarPercentual } from "./format";
import { axisTheme, chartTheme, isMobileViewport, legendTheme, tituloResponsivo, tooltipTheme } from "./theme";

interface DiversidadeVencedoresResumo {
  ano_abertura: number;
  qt_fornecedor_unico: number;
  qt_multiplos_fornecedores: number;
  qt_total: number;
  perc_multiplos: string | number;
}

export async function renderDiversidadeVencedores(
  containerId: string,
  filtros: FiltrosGrafico = {},
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const params = new URLSearchParams();
  if (filtros.cod_unidade_gestora) params.set("cod_unidade_gestora", filtros.cod_unidade_gestora);
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);
  const query = params.toString();

  // Agregação server-side no PostgreSQL (~1 KB em vez de ~44 mil processos)
  const resposta = await fetch(`/api/v1/diversidade-vencedores/resumo${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const series = (await resposta.json()) as DiversidadeVencedoresResumo[];
  const anos = series.map((item) => String(item.ano_abertura));
  const percMultiplos = series.map((item) => Number(item.perc_multiplos));
  const percUnico = series.map((item) => Number((100 - Number(item.perc_multiplos)).toFixed(2)));
  const mobile = isMobileViewport();
  const t = chartTheme();
  const ax = axisTheme(t);

  const tem2021 = anos.includes("2021");

  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);
  chart.setOption(
    {
      title: tituloResponsivo("Proporção de diversidade de vencedores por ano"),
      tooltip: {
        ...tooltipTheme(t),
        trigger: "axis",
        axisPointer: { type: "shadow" },
        formatter: (paramsList: Array<{ dataIndex: number }>) => {
          const idx = paramsList[0]?.dataIndex;
          if (idx == null || !series[idx]) return "";
          const row = series[idx];
          const pMult = Number(row.perc_multiplos);
          const pUnico = 100 - pMult;
          return [
            `<strong>${row.ano_abertura}</strong> (${row.qt_total.toLocaleString("pt-BR")} processos)`,
            `Múltiplos fornecedores: ${row.qt_multiplos_fornecedores.toLocaleString("pt-BR")} (${formatarPercentual(pMult)})`,
            `Fornecedor único: ${row.qt_fornecedor_unico.toLocaleString("pt-BR")} (${formatarPercentual(pUnico)})`,
          ].join("<br/>");
        },
      },
      legend: { ...legendTheme(t), bottom: 0, left: "center" },
      grid: { left: mobile ? 8 : 24, right: 16, top: 52, bottom: 42, containLabel: true },
      xAxis: {
        ...ax,
        type: "category",
        data: anos,
      },
      yAxis: {
        ...ax,
        type: "value",
        max: 100,
        axisLabel: { ...ax.axisLabel, formatter: (v: number) => `${v}%` },
      },
      series: [
        {
          name: "Múltiplos fornecedores",
          type: "bar",
          stack: "total",
          itemStyle: { color: t.primary },
          data: percMultiplos,
          markLine: tem2021
            ? {
                silent: true,
                symbol: "none",
                lineStyle: { type: "dashed", color: t.tertiary },
                label: { formatter: "Lei 14.133/2021", position: "insideEndTop", color: t.tertiary },
                data: [{ xAxis: "2021" }],
              }
            : undefined,
        },
        {
          name: "Fornecedor único",
          type: "bar",
          stack: "total",
          itemStyle: { color: t.mutedSeries },
          data: percUnico,
        },
      ],
    },
    true,
  );

  requestAnimationFrame(() => chart.resize());
  if (instanciaExistente === undefined) {
    window.addEventListener("resize", () => chart.resize());
  }
}
