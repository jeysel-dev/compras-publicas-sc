import * as echarts from "echarts";
import type { components } from "../api-types";
import type { FiltrosGrafico } from "./filtros";
import { setLegendaExclusao } from "./legend";
import {
  escaparHtml,
  formatarMoedaBRL,
  formatarMoedaCompactaBRL,
  formatarPercentual,
  truncarTexto,
} from "./format";
import { axisTheme, chartTheme, isMobileViewport, tooltipTheme } from "./theme";

type ConcentracaoFornecedor = components["schemas"]["ConcentracaoFornecedor"];

export type ModoGraficoConcentracao = "barras" | "treemap";

export interface FiltroConcentracao extends FiltrosGrafico {
  top_n?: number;
  modo_grafico?: ModoGraficoConcentracao;
}

const CORES_TREEMAP = [
  "#1d4ed8",
  "#0f766e",
  "#c2410c",
  "#4338ca",
  "#0369a1",
  "#b45309",
  "#6d28d9",
  "#047857",
  "#be123c",
  "#334155",
];

export async function renderConcentracaoFornecedor(
  containerId: string,
  legendaId: string,
  filtros: FiltroConcentracao = {},
  tituloElId?: string,
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const topN = filtros.top_n ?? 15;
  const modo = filtros.modo_grafico ?? "barras";
  const topEfetivo = modo === "treemap" ? Math.max(topN, 20) : topN;

  const params = new URLSearchParams({ top_n: String(topEfetivo) });
  if (filtros.cod_unidade_gestora) params.set("cod_unidade_gestora", filtros.cod_unidade_gestora);
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);

  const resposta = await fetch(`/api/v1/concentracao-fornecedor?${params.toString()}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const top = (await resposta.json()) as ConcentracaoFornecedor[];
  const mobile = isMobileViewport();
  const filtradoPorOrgao = Boolean(filtros.cod_unidade_gestora);

  const nomeOrgao = filtradoPorOrgao ? top[0]?.nm_unidade_gestora : undefined;
  const titulo = filtradoPorOrgao
    ? `Top ${topEfetivo} fornecedores${nomeOrgao ? ` — ${nomeOrgao}` : " no órgão"}`
    : `Top ${topEfetivo} fornecedores por gasto no estado`;

  const tituloEl = tituloElId ? document.getElementById(tituloElId) : null;
  if (tituloEl !== null) {
    tituloEl.textContent = titulo;
  }

  const alturaBarras = Math.max(360, top.length * (mobile ? 32 : 36) + 70);
  container.style.height = modo === "treemap" ? (mobile ? "420px" : "500px") : `${alturaBarras}px`;

  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);
  const t = chartTheme();
  const ax = axisTheme(t);

  if (top.length === 0) {
    chart.clear();
    chart.setOption({
      title: {
        text: "Nenhum fornecedor encontrado para os filtros selecionados.",
        left: "center",
        top: "middle",
        textStyle: { color: t.textMuted, fontSize: 14, fontWeight: "normal" },
      },
    });
    setLegendaExclusao(
      legendaId,
      "Este ranking já exclui contratos com valor implausível (fl_valor_suspeito) antes da soma " +
        '(ver <a href="/qualidade#metodologia">metodologia</a>).',
    );
    return;
  }

  const extrairValor = (f: ConcentracaoFornecedor): number => {
    const v = filtradoPorOrgao ? f.vl_total_fornecedor_orgao : f.vl_total_fornecedor_estado;
    return v == null ? 0 : Number(v);
  };
  const extrairPerc = (f: ConcentracaoFornecedor): number => {
    const p = filtradoPorOrgao ? f.perc_sobre_total_orgao : f.perc_sobre_total_estado;
    return p == null ? 0 : Number(p);
  };

  if (modo === "treemap") {
    const treemapData = top.map((f, idx) => ({
      name: String(f.nm_contratado ?? f.id_contratado),
      value: extrairValor(f),
      perc: extrairPerc(f),
      orgao: f.nm_unidade_gestora ?? "",
      itemStyle: { color: CORES_TREEMAP[idx % CORES_TREEMAP.length] },
    }));

    chart.setOption(
      {
        tooltip: {
          ...tooltipTheme(t),
          formatter: (info: unknown) => {
            const p = info as { name?: string; value?: number; data?: { perc?: number; orgao?: string } };
            const rotuloOrgao = filtradoPorOrgao ? "Órgão" : "Principal órgão";
            const linhaOrgao = p.data?.orgao ? `<br/>${rotuloOrgao}: ${escaparHtml(p.data.orgao)}` : "";
            return [
              `<strong>${escaparHtml(p.name)}</strong>${linhaOrgao}`,
              `Valor contratado: <strong>${formatarMoedaBRL(Number(p.value ?? 0))}</strong>`,
              `Participação: <strong>${formatarPercentual(Number(p.data?.perc ?? 0))}</strong>`,
            ].join("<br/>");
          },
        },
        series: [
          {
            type: "treemap",
            roam: false,
            nodeClick: false,
            breadcrumb: { show: false },
            label: {
              show: true,
              formatter: (params: unknown) => {
                const p = params as { name?: string; value?: number; data?: { perc?: number } };
                return `${truncarTexto(p.name ?? "", 24)}\n${formatarMoedaCompactaBRL(Number(p.value ?? 0))} (${formatarPercentual(Number(p.data?.perc ?? 0))})`;
              },
              fontSize: 12,
              lineHeight: 16,
            },
            itemStyle: { borderColor: t.surface, borderWidth: 2, gapWidth: 2 },
            data: treemapData,
          },
        ],
      },
      true,
    );
  } else {
    const invertido = [...top].reverse();
    const maxChars = mobile ? 18 : 34;

    chart.setOption(
      {
        tooltip: {
          ...tooltipTheme(t),
          trigger: "axis",
          axisPointer: { type: "shadow" },
          formatter: (params: unknown) => {
            const lista = Array.isArray(params) ? params : [params];
            const primeiro = lista[0] as { dataIndex?: number } | undefined;
            const item = invertido[primeiro?.dataIndex ?? -1];
            if (!item) return "";
            const rotuloOrgao = filtradoPorOrgao ? "Órgão" : "Principal órgão";
            const linhas = [
              `<strong>${escaparHtml(item.nm_contratado ?? item.id_contratado)}</strong>`,
              ...(item.nm_unidade_gestora ? [`${rotuloOrgao}: ${escaparHtml(item.nm_unidade_gestora)}`] : []),
              `Valor contratado: <strong>${formatarMoedaBRL(extrairValor(item))}</strong>`,
              `Participação: <strong>${formatarPercentual(extrairPerc(item))}</strong>`,
            ];
            return linhas.join("<br/>");
          },
        },
        grid: {
          left: mobile ? 8 : 16,
          right: mobile ? 82 : 140,
          top: 12,
          bottom: 36,
          containLabel: true,
        },
        xAxis: {
          ...ax,
          type: "value",
          splitNumber: mobile ? 3 : 5,
          axisLabel: {
            ...ax.axisLabel,
            formatter: (value: number) => formatarMoedaCompactaBRL(value),
          },
        },
        yAxis: {
          ...ax,
          type: "category",
          axisLabel: {
            ...ax.axisLabel,
            fontSize: mobile ? 11 : 12.5,
          },
          data: invertido.map((f) => truncarTexto(String(f.nm_contratado ?? f.id_contratado), maxChars)),
        },
        series: [
          {
            name: filtradoPorOrgao ? "Valor contratado no órgão" : "Valor contratado no estado",
            type: "bar",
            barMaxWidth: 24,
            itemStyle: { color: t.primary, borderRadius: [0, 4, 4, 0] },
            label: {
              show: true,
              position: "right",
              fontSize: mobile ? 10.5 : 12,
              color: t.textMuted,
              formatter: (params: unknown) => {
                const p = params as { dataIndex?: number };
                const item = invertido[p.dataIndex ?? -1];
                if (!item) return "";
                const valorStr = formatarMoedaCompactaBRL(extrairValor(item));
                return mobile ? valorStr : `${valorStr} (${formatarPercentual(extrairPerc(item))})`;
              },
            },
            data: invertido.map((f) => extrairValor(f)),
          },
        ],
      },
      true,
    );
  }

  requestAnimationFrame(() => chart.resize());
  if (instanciaExistente === undefined) {
    window.addEventListener("resize", () => chart.resize());
  }

  setLegendaExclusao(
    legendaId,
    "Este ranking já exclui contratos com valor implausível (vl_original ou vl_atual, fl_valor_suspeito) " +
      'antes da soma — filtro aplicado na camada de dado (ver <a href="/qualidade#metodologia">metodologia</a>).',
  );
}
