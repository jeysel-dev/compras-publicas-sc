import * as echarts from "echarts";
import type { components } from "../api-types";
import type { FiltroAnoIntervalo } from "./filtros";
import { formatarMoedaBRL, formatarMoedaCompactaBRL, formatarPercentual } from "./format";
import { axisTheme, chartTheme, isMobileViewport, tooltipTheme } from "./theme";

type PerfilFornecedores = components["schemas"]["PerfilFornecedores"];

const ORDEM_PORTE = ["Micro", "Pequeno", "Médio", "Grande"];

export async function renderPerfilFornecedores(
  containerId: string,
  filtros: FiltroAnoIntervalo = {},
  insightId?: string,
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const params = new URLSearchParams();
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);
  const query = params.toString();

  const resposta = await fetch(`/api/v1/perfil-fornecedores${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const linhas = (await resposta.json()) as PerfilFornecedores[];
  const porOrdem = [...linhas].sort(
    (a, b) => ORDEM_PORTE.indexOf(a.porte_fornecedor) - ORDEM_PORTE.indexOf(b.porte_fornecedor),
  );

  const totalFornecedores = porOrdem.reduce((acc, l) => acc + l.qt_fornecedores, 0);
  const totalValor = porOrdem.reduce((acc, l) => acc + (l.valor_total == null ? 0 : Number(l.valor_total)), 0);

  const insightEl = insightId ? document.getElementById(insightId) : null;
  if (insightEl !== null) {
    const grande = porOrdem.find((l) => l.porte_fornecedor === "Grande");
    if (grande && totalFornecedores > 0 && totalValor > 0) {
      const percForn = (grande.qt_fornecedores / totalFornecedores) * 100;
      const percVal = ((grande.valor_total == null ? 0 : Number(grande.valor_total)) / totalValor) * 100;
      insightEl.textContent =
        `Fornecedores de Grande porte (≥ R$ 10 mi) representam ${formatarPercentual(percForn)} da base ` +
        `(${grande.qt_fornecedores.toLocaleString("pt-BR")} de ${totalFornecedores.toLocaleString("pt-BR")}), ` +
        `mas concentram ${formatarPercentual(percVal)} do valor total contratado ` +
        `(${formatarMoedaBRL(Number(grande.valor_total ?? 0))}).`;
    } else {
      insightEl.textContent = "";
    }
  }

  const mobile = isMobileViewport();
  const t = chartTheme();
  const ax = axisTheme(t);
  const instanciaExistente = echarts.getInstanceByDom(container);
  const chart = instanciaExistente ?? echarts.init(container);
  chart.setOption(
    {
      tooltip: {
        ...tooltipTheme(t),
        trigger: "axis",
        axisPointer: { type: "shadow" },
        formatter: (params: unknown) => {
          const lista = Array.isArray(params) ? params : [params];
          const primeiro = lista[0] as { dataIndex?: number } | undefined;
          const item = porOrdem[primeiro?.dataIndex ?? -1];
          if (!item) return "";
          const val = item.valor_total == null ? 0 : Number(item.valor_total);
          const percForn = totalFornecedores > 0 ? (item.qt_fornecedores / totalFornecedores) * 100 : 0;
          const percVal = totalValor > 0 ? (val / totalValor) * 100 : 0;
          return [
            `<strong>Porte ${item.porte_fornecedor}</strong>`,
            `Fornecedores: <strong>${item.qt_fornecedores.toLocaleString("pt-BR")}</strong> (${formatarPercentual(percForn)})`,
            `Valor contratado: <strong>${formatarMoedaBRL(val)}</strong> (${formatarPercentual(percVal)})`,
          ].join("<br/>");
        },
      },
      grid: { left: 8, right: mobile ? 115 : 195, top: mobile ? 12 : 36, bottom: 36, containLabel: true },
      xAxis: {
        ...ax,
        type: "value",
        name: mobile ? undefined : "Fornecedores",
        splitNumber: mobile ? 3 : 5,
        axisLabel: {
          ...ax.axisLabel,
          formatter: (value: number) => value.toLocaleString("pt-BR"),
        },
      },
      yAxis: {
        ...ax,
        type: "category",
        data: porOrdem.map((l) => l.porte_fornecedor),
      },
      series: [
        {
          name: "Quantidade de fornecedores",
          type: "bar",
          barMaxWidth: 28,
          itemStyle: { color: t.primary, borderRadius: [0, 4, 4, 0] },
          data: porOrdem.map((l) => l.qt_fornecedores),
          label: {
            show: true,
            position: "right",
            fontSize: mobile ? 11 : 12,
            color: t.textMuted,
            formatter: (params: unknown) => {
              const p = params as { dataIndex?: number };
              const item = porOrdem[p.dataIndex ?? -1];
              if (!item) return "";
              const valStr = item.valor_total == null ? "" : formatarMoedaCompactaBRL(Number(item.valor_total));
              return mobile
                ? valStr
                : `${item.qt_fornecedores.toLocaleString("pt-BR")} · ${valStr}`;
            },
          },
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
