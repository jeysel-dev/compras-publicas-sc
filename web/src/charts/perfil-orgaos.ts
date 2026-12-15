import * as echarts from "echarts";
import type { components } from "../api-types";
import type { FiltroAnoIntervalo } from "./filtros";
import { formatarMoedaBRL, formatarPercentual } from "./format";
import { axisTheme, chartTheme, isMobileViewport, tooltipTheme } from "./theme";

type Orgao = components["schemas"]["Orgao"];

const ORDEM_PERFIL = ["Esporádico", "Baixo volume", "Médio volume", "Alto volume"];

function renderRanking(tbody: HTMLTableSectionElement, linhas: Orgao[], valorCol: (o: Orgao) => string): void {
  tbody.textContent = "";
  for (const [idx, orgao] of linhas.entries()) {
    const row = tbody.insertRow();
    const posCell = row.insertCell();
    posCell.textContent = String(idx + 1);
    posCell.classList.add("num");
    row.insertCell().textContent = orgao.nm_unidade_gestora;
    const valorCell = row.insertCell();
    valorCell.textContent = valorCol(orgao);
    valorCell.classList.add("num");
  }
}

export async function renderPerfilOrgaos(
  containerId: string,
  tabelaQuantidadeId: string,
  tabelaValorId: string,
  filtros: FiltroAnoIntervalo = {},
  topN = 10,
): Promise<void> {
  const container = document.getElementById(containerId);
  const tabelaQuantidade = document.getElementById(tabelaQuantidadeId)?.querySelector("tbody");
  const tabelaValor = document.getElementById(tabelaValorId)?.querySelector("tbody");
  if (container === null || tabelaQuantidade == null || tabelaValor == null) return;

  const params = new URLSearchParams();
  if (filtros.ano_inicio) params.set("ano_inicio", filtros.ano_inicio);
  if (filtros.ano_fim) params.set("ano_fim", filtros.ano_fim);
  const query = params.toString();

  const resposta = await fetch(`/api/v1/orgaos${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const orgaos = (await resposta.json()) as Orgao[];

  const contagemPorPerfil = new Map<string, number>();
  const contratosPorPerfil = new Map<string, number>();
  for (const orgao of orgaos) {
    if (orgao.ds_perfil_contratacao == null) continue;
    const perfil = orgao.ds_perfil_contratacao;
    contagemPorPerfil.set(perfil, (contagemPorPerfil.get(perfil) ?? 0) + 1);
    contratosPorPerfil.set(perfil, (contratosPorPerfil.get(perfil) ?? 0) + orgao.qt_contratos);
  }
  const perfis = ORDEM_PERFIL.filter((p) => contagemPorPerfil.has(p));
  const totalOrgaos = perfis.reduce((acc, p) => acc + (contagemPorPerfil.get(p) ?? 0), 0);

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
          const perfil = perfis[primeiro?.dataIndex ?? -1];
          if (!perfil) return "";
          const qt = contagemPorPerfil.get(perfil) ?? 0;
          const qtContratos = contratosPorPerfil.get(perfil) ?? 0;
          const perc = totalOrgaos > 0 ? (qt / totalOrgaos) * 100 : 0;
          return [
            `<strong>${perfil}</strong>`,
            `Órgãos: <strong>${qt.toLocaleString("pt-BR")}</strong> (${formatarPercentual(perc)})`,
            `Contratos acumulados: ${qtContratos.toLocaleString("pt-BR")}`,
          ].join("<br/>");
        },
      },
      grid: { left: 8, right: mobile ? 84 : 130, top: mobile ? 12 : 36, bottom: 32, containLabel: true },
      xAxis: {
        ...ax,
        type: "value",
        name: mobile ? undefined : "Órgãos",
      },
      yAxis: { ...ax, type: "category", data: perfis },
      series: [
        {
          name: "Quantidade de órgãos",
          type: "bar",
          barMaxWidth: 28,
          itemStyle: { color: t.primary, borderRadius: [0, 4, 4, 0] },
          label: {
            show: true,
            position: "right",
            fontSize: mobile ? 11 : 12,
            color: t.textMuted,
            formatter: (params: unknown) => {
              const p = params as { dataIndex?: number };
              const perfil = perfis[p.dataIndex ?? -1];
              if (!perfil) return "";
              const qt = contagemPorPerfil.get(perfil) ?? 0;
              const perc = totalOrgaos > 0 ? (qt / totalOrgaos) * 100 : 0;
              return mobile ? String(qt) : `${qt} (${formatarPercentual(perc)})`;
            },
          },
          data: perfis.map((p) => contagemPorPerfil.get(p) ?? 0),
        },
      ],
    },
    true,
  );
  requestAnimationFrame(() => chart.resize());
  if (instanciaExistente === undefined) {
    window.addEventListener("resize", () => chart.resize());
  }

  const porQuantidade = [...orgaos]
    .filter((o) => o.rank_por_quantidade != null)
    .sort((a, b) => (a.rank_por_quantidade ?? 0) - (b.rank_por_quantidade ?? 0))
    .slice(0, topN);
  renderRanking(tabelaQuantidade as HTMLTableSectionElement, porQuantidade, (o) =>
    o.qt_contratos.toLocaleString("pt-BR"),
  );

  const porValor = [...orgaos]
    .filter((o) => o.rank_por_valor != null)
    .sort((a, b) => (a.rank_por_valor ?? 0) - (b.rank_por_valor ?? 0))
    .slice(0, topN);
  renderRanking(tabelaValor as HTMLTableSectionElement, porValor, (o) =>
    o.vl_total_atual == null ? "—" : formatarMoedaBRL(Number(o.vl_total_atual)),
  );
}
