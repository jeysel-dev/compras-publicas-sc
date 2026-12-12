import * as echarts from "echarts";
import type { components } from "../api-types";
import type { FiltrosGrafico } from "./filtros";
import { setLegendaExclusao } from "./legend";
import { formatarMoedaBRL, formatarMoedaCompactaBRL } from "./format";
import { isMobileViewport } from "./theme";

type ContratosTemporal = components["schemas"]["ContratosTemporal"];

function periodoLabel(item: ContratosTemporal): string {
  return `${item.ano_assinatura}-${String(item.mes_assinatura).padStart(2, "0")}`;
}

const NOMES_MES = [
  "Jan",
  "Fev",
  "Mar",
  "Abr",
  "Mai",
  "Jun",
  "Jul",
  "Ago",
  "Set",
  "Out",
  "Nov",
  "Dez",
];

function renderSazonalidadeMensal(containerId: string, serie: ContratosTemporal[]): void {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const porMes = new Array<number>(12).fill(0);
  for (const item of serie) {
    porMes[item.mes_assinatura - 1] += item.qt_contratos;
  }

  const mobile = isMobileViewport();
  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);
  chart.setOption(
    {
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
        formatter: (params: unknown) => {
          const lista = Array.isArray(params) ? params : [params];
          const primeiro = lista[0] as { name?: string; value?: number } | undefined;
          if (!primeiro) return "";
          return `<strong>${primeiro.name ?? ""}</strong><br/>Contratos assinados: <strong>${Number(primeiro.value ?? 0).toLocaleString("pt-BR")}</strong>`;
        },
      },
      grid: { left: mobile ? 8 : 24, right: 16, top: mobile ? 16 : 40, bottom: 32, containLabel: true },
      xAxis: {
        type: "category",
        data: NOMES_MES,
      },
      yAxis: {
        type: "value",
        name: mobile ? undefined : "Contratos assinados",
        axisLabel: {
          formatter: (value: number) => value.toLocaleString("pt-BR"),
        },
      },
      series: [
        {
          name: "Contratos assinados",
          type: "bar",
          barMaxWidth: 36,
          itemStyle: { color: "#1d4ed8", borderRadius: [4, 4, 0, 0] },
          data: porMes,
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

export async function renderContratosTemporal(
  containerId: string,
  legendaId: string,
  sazonalidadeId: string,
  filtros: FiltrosGrafico = {},
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const params = new URLSearchParams();
  if (filtros.cod_unidade_gestora) params.set("cod_unidade_gestora", filtros.cod_unidade_gestora);
  if (filtros.nm_modalidade) params.set("nm_modalidade", filtros.nm_modalidade);
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);
  const query = params.toString();

  const resposta = await fetch(`/api/v1/contratos-temporal${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const recorteAlvo = filtros.cod_unidade_gestora ? "Órgão" : filtros.nm_modalidade ? "Modalidade" : "Geral";

  const dados = (await resposta.json()) as ContratosTemporal[];
  const serie = dados
    .filter((item) => item.tp_recorte === recorteAlvo)
    .sort((a, b) => a.ano_assinatura - b.ano_assinatura || a.mes_assinatura - b.mes_assinatura);

  renderSazonalidadeMensal(sazonalidadeId, serie);

  const mobile = isMobileViewport();
  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);

  if (serie.length === 0) {
    chart.clear();
    chart.setOption({
      title: {
        text: "Nenhum dado encontrado para os filtros selecionados.",
        left: "center",
        top: "middle",
        textStyle: { color: "#64748b", fontSize: 14, fontWeight: "normal" },
      },
    });
    return;
  }

  chart.setOption(
    {
      tooltip: {
        trigger: "axis",
        formatter: (params: unknown) => {
          const lista = Array.isArray(params) ? params : [params];
          const primeiro = lista[0] as { dataIndex?: number } | undefined;
          const item = serie[primeiro?.dataIndex ?? -1];
          if (!item) return "";
          return [
            `<strong>${periodoLabel(item)}</strong>`,
            `Valor contratado: <strong>${formatarMoedaBRL(Number(item.vl_total_atual ?? 0))}</strong>`,
            `Contratos assinados: ${item.qt_contratos.toLocaleString("pt-BR")}`,
          ].join("<br/>");
        },
      },
      grid: { left: mobile ? 8 : 24, right: 20, top: mobile ? 20 : 40, bottom: 32, containLabel: true },
      xAxis: {
        type: "category",
        data: serie.map(periodoLabel),
      },
      yAxis: {
        type: "value",
        name: mobile ? undefined : "Valor atual (R$)",
        axisLabel: {
          formatter: (value: number) => formatarMoedaCompactaBRL(value),
        },
      },
      series: [
        {
          name: "Valor contratado",
          type: "line",
          smooth: true,
          showSymbol: false,
          lineStyle: { color: "#1d4ed8", width: 2 },
          itemStyle: { color: "#1d4ed8" },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: "rgba(29, 78, 216, 0.20)" },
              { offset: 1, color: "rgba(29, 78, 216, 0.01)" },
            ]),
          },
          data: serie.map((item) => (item.vl_total_atual == null ? null : Number(item.vl_total_atual))),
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
    "Este agregado já exclui contratos com valor implausível (fl_valor_suspeito) antes da soma, " +
      'na camada analítica (ver <a href="/qualidade#metodologia">metodologia</a>).',
  );
}
