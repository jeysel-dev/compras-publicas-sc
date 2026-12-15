import * as echarts from "echarts";
import type { components } from "../api-types";
import { exportarCSV } from "./csv";
import { setLegendaExclusao } from "./legend";
import {
  escaparHtml,
  formatarMoedaBRL,
  formatarMoedaCompactaBRL,
  formatarPeriodo,
  truncarTexto,
} from "./format";
import { axisTheme, chartTheme, isMobileViewport, tooltipTheme } from "./theme";
import { criarPaginador } from "./pagination";

type FornecedorPorSegmentoGrafico = components["schemas"]["FornecedorPorSegmentoGrafico"];
type FornecedorPorSegmentoContrato = components["schemas"]["FornecedorPorSegmentoContrato"];

export type ModoGraficoSegmento = "barras" | "treemap";
export type ModoTabelaSegmento = "agrupada" | "plana";

const NOTA_POPULACAO =
  "Esta base (marts.fct_contratos_ramo) exclui contratos de teste e com valor original " +
  "até R$ 1.000 — a classificação por ramo é heurística, por palavras-chave e expressões regulares " +
  "sobre o objeto do contrato. Contratos com valor implausível (fl_valor_suspeito) são excluídos " +
  "antes da agregação (ver <a href=\"/qualidade#metodologia\">metodologia</a>).";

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

export interface FiltroSegmento {
  ramo_atividade?: string;
  nm_contratado?: string;
  dt_inicio_de?: string;
  dt_fim_ate?: string;
  top_n?: number;
  modo_grafico?: ModoGraficoSegmento;
}

export interface FiltroSegmentoBusca extends FiltroSegmento {
  modo_tabela?: ModoTabelaSegmento;
}

function montarParamsComuns(filtros: FiltroSegmento): URLSearchParams {
  const params = new URLSearchParams();
  if (filtros.ramo_atividade) params.set("ramo_atividade", filtros.ramo_atividade);
  if (filtros.nm_contratado) params.set("nm_contratado", filtros.nm_contratado);
  if (filtros.dt_inicio_de) params.set("dt_inicio_de", filtros.dt_inicio_de);
  if (filtros.dt_fim_ate) params.set("dt_fim_ate", filtros.dt_fim_ate);
  return params;
}

export async function renderFornecedorPorSegmentoGrafico(
  containerId: string,
  legendaId: string,
  filtros: FiltroSegmento = {},
  tituloElId?: string,
): Promise<void> {
  const container = document.getElementById(containerId);
  if (container === null) return;

  const topN = filtros.top_n ?? 15;
  const modo = filtros.modo_grafico ?? "barras";

  const params = montarParamsComuns(filtros);
  params.set("top_n", String(modo === "treemap" ? Math.max(topN, 20) : topN));

  const resposta = await fetch(`/api/v1/fornecedor-por-segmento?${params.toString()}`);
  if (!resposta.ok) {
    container.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  const top = (await resposta.json()) as FornecedorPorSegmentoGrafico[];
  const mobile = isMobileViewport();

  const tituloEl = tituloElId ? document.getElementById(tituloElId) : null;
  if (tituloEl !== null) {
    const qtd = modo === "treemap" ? Math.max(topN, 20) : topN;
    tituloEl.textContent = filtros.ramo_atividade
      ? `Top ${qtd} fornecedores — ${filtros.ramo_atividade}`
      : `Top ${qtd} fornecedores por segmento`;
  }

  // Altura dinâmica no modo barras para evitar aperto visual com 15 ou 20 fornecedores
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
    setLegendaExclusao(legendaId, NOTA_POPULACAO);
    return;
  }

  if (modo === "treemap") {
    const porRamo = new Map<string, { name: string; value: number; ramo: string }[]>();
    for (const item of top) {
      const ramo = item.ramo_atividade;
      const lista = porRamo.get(ramo) ?? [];
      lista.push({
        name: String(item.nm_contratado ?? item.id_contratado),
        value: item.vl_total == null ? 0 : Number(item.vl_total),
        ramo,
      });
      porRamo.set(ramo, lista);
    }

    const treemapData = filtros.ramo_atividade
      ? top.map((item, idx) => ({
          name: String(item.nm_contratado ?? item.id_contratado),
          value: item.vl_total == null ? 0 : Number(item.vl_total),
          ramo: item.ramo_atividade,
          itemStyle: { color: CORES_TREEMAP[idx % CORES_TREEMAP.length] },
        }))
      : Array.from(porRamo.entries()).map(([ramo, filhos], idx) => ({
          name: ramo,
          itemStyle: { color: CORES_TREEMAP[idx % CORES_TREEMAP.length] },
          children: filhos,
        }));

    chart.setOption(
      {
        tooltip: {
          ...tooltipTheme(t),
          formatter: (info: unknown) => {
            const p = info as { name?: string; value?: number; data?: { ramo?: string } };
            const ramoLinha = p.data?.ramo ? `<br/>Ramo: ${escaparHtml(p.data.ramo)}` : "";
            return `<strong>${escaparHtml(p.name)}</strong>${ramoLinha}<br/>Valor contratado: <strong>${formatarMoedaBRL(Number(p.value ?? 0))}</strong>`;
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
                const p = params as { name?: string; value?: number };
                return `${truncarTexto(p.name ?? "", 24)}\n${formatarMoedaCompactaBRL(Number(p.value ?? 0))}`;
              },
              fontSize: 12,
              lineHeight: 16,
            },
            upperLabel: {
              show: !filtros.ramo_atividade,
              height: 24,
              color: "#fff",
              fontWeight: 600,
              fontSize: 12,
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
            return [
              `<strong>${escaparHtml(item.nm_contratado ?? item.id_contratado)}</strong>`,
              `Ramo: ${escaparHtml(item.ramo_atividade)}`,
              `Valor contratado: <strong>${formatarMoedaBRL(Number(item.vl_total ?? 0))}</strong>`,
            ].join("<br/>");
          },
        },
        grid: {
          left: mobile ? 8 : 16,
          right: mobile ? 68 : 108,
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
            name: "Valor contratado",
            type: "bar",
            barMaxWidth: 24,
            itemStyle: { color: t.primary, borderRadius: [0, 4, 4, 0] },
            label: {
              show: true,
              position: "right",
              fontSize: mobile ? 11 : 12,
              color: t.textMuted,
              formatter: (params: unknown) => {
                const p = params as { value?: number };
                return formatarMoedaCompactaBRL(Number(p.value ?? 0));
              },
            },
            data: invertido.map((f) => (f.vl_total == null ? 0 : Number(f.vl_total))),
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

  setLegendaExclusao(legendaId, NOTA_POPULACAO);
}

let ultimasLinhasContratos: FornecedorPorSegmentoContrato[] = [];

function preencherLinhaContrato(linha: FornecedorPorSegmentoContrato, row: HTMLTableRowElement, mostrarRamo: boolean): void {
  row.insertCell().textContent = linha.nm_contratado ?? "—";
  row.insertCell().textContent = linha.nu_contrato;
  if (mostrarRamo) {
    row.insertCell().textContent = linha.ramo_atividade;
  }
  const cellValor = row.insertCell();
  cellValor.textContent = linha.vl_atual == null ? "—" : formatarMoedaBRL(Number(linha.vl_atual));
  cellValor.classList.add("num");
  row.insertCell().textContent = formatarPeriodo(linha.dt_inicio, linha.dt_fim_atual);
}

function renderizarContratosAgrupados(
  container: HTMLElement,
  linhas: FornecedorPorSegmentoContrato[],
  expandirUnico: boolean,
): void {
  container.textContent = "";
  if (linhas.length === 0) {
    const vazio = document.createElement("p");
    vazio.className = "section-desc";
    vazio.textContent = "Nenhum contrato encontrado para os filtros selecionados.";
    container.append(vazio);
    return;
  }

  const grupos = new Map<string, { contratos: FornecedorPorSegmentoContrato[]; total: number }>();
  for (const linha of linhas) {
    const g = grupos.get(linha.ramo_atividade) ?? { contratos: [], total: 0 };
    g.contratos.push(linha);
    g.total += linha.vl_atual == null ? 0 : Number(linha.vl_atual);
    grupos.set(linha.ramo_atividade, g);
  }

  const ordenados = Array.from(grupos.entries()).sort((a, b) => b[1].total - a[1].total);

  for (const [idx, [ramo, grupo]] of ordenados.entries()) {
    const details = document.createElement("details");
    details.className = "ramo-group";
    if (expandirUnico || ordenados.length === 1 || idx === 0) {
      details.open = true;
    }

    const summary = document.createElement("summary");
    summary.className = "ramo-group__summary";

    const titulo = document.createElement("span");
    titulo.textContent = ramo;

    const meta = document.createElement("span");
    meta.className = "ramo-group__meta";
    meta.innerHTML =
      `<span>${grupo.contratos.length.toLocaleString("pt-BR")} contratos</span>` +
      `<span class="ramo-group__valor">${formatarMoedaBRL(grupo.total)}</span>`;

    summary.append(titulo, meta);
    details.append(summary);

    const body = document.createElement("div");
    body.className = "ramo-group__body";

    const table = document.createElement("table");
    table.className = "data-table";
    table.innerHTML =
      `<thead><tr><th>Fornecedor</th><th>Contrato</th><th class="num">Valor atual</th><th>Vigência</th></tr></thead><tbody></tbody>`;
    const tbody = table.querySelector("tbody")!;

    const moreWrap = document.createElement("div");
    moreWrap.className = "ramo-group__more";
    const btnMore = document.createElement("button");
    btnMore.type = "button";
    btnMore.className = "btn-ver-mais";
    btnMore.hidden = true;
    moreWrap.append(btnMore);

    criarPaginador(
      grupo.contratos,
      tbody,
      (linha, row) => preencherLinhaContrato(linha, row, false),
      btnMore,
      20,
    );

    body.append(table);
    if (!btnMore.hidden) {
      body.append(moreWrap);
    }
    details.append(body);
    container.append(details);
  }
}

export function alternarVisualizacaoContratos(
  modo: ModoTabelaSegmento,
  tableId: string,
  botaoId: string,
  agrupadoId: string,
  cardPlanoId: string,
  expandirUnico = false,
): void {
  const agrupadoEl = document.getElementById(agrupadoId);
  const cardPlanoEl = document.getElementById(cardPlanoId);
  const table = document.getElementById(tableId);
  const tbody = table?.querySelector("tbody");
  const botao = document.getElementById(botaoId) as HTMLButtonElement | null;
  if (!agrupadoEl || !cardPlanoEl || !tbody) return;

  if (modo === "agrupada") {
    agrupadoEl.hidden = false;
    cardPlanoEl.hidden = true;
    if (botao) botao.hidden = true;
    renderizarContratosAgrupados(agrupadoEl, ultimasLinhasContratos, expandirUnico);
  } else {
    agrupadoEl.hidden = true;
    cardPlanoEl.hidden = false;
    tbody.textContent = "";
    criarPaginador(
      ultimasLinhasContratos,
      tbody,
      (linha, row) => preencherLinhaContrato(linha, row, true),
      botao,
    );
  }
}

export async function renderFornecedorPorSegmentoRelatorio(
  tableId: string,
  botaoId: string,
  legendaId: string,
  filtros: FiltroSegmentoBusca = {},
  exportBtnId?: string,
  agrupadoId = "contratos-agrupados",
  cardPlanoId = "card-tabela-plana",
  resumoId = "resumo-contratos-segmentos",
): Promise<void> {
  const table = document.getElementById(tableId);
  const tbody = table?.querySelector("tbody");
  const agrupadoEl = document.getElementById(agrupadoId);
  const exportBtn = exportBtnId ? (document.getElementById(exportBtnId) as HTMLButtonElement | null) : null;
  const resumoEl = document.getElementById(resumoId);
  if (table === null || tbody == null) return;

  const params = montarParamsComuns(filtros);
  const query = params.toString();

  const resposta = await fetch(`/api/v1/fornecedor-por-segmento/contratos${query ? `?${query}` : ""}`);
  if (!resposta.ok) {
    if (agrupadoEl) agrupadoEl.textContent = `Erro ao carregar dados (HTTP ${resposta.status})`;
    return;
  }

  ultimasLinhasContratos = (await resposta.json()) as FornecedorPorSegmentoContrato[];

  if (resumoEl !== null) {
    const somaTotal = ultimasLinhasContratos.reduce(
      (acc, item) => acc + (item.vl_atual == null ? 0 : Number(item.vl_atual)),
      0,
    );
    resumoEl.textContent =
      `${ultimasLinhasContratos.length.toLocaleString("pt-BR")} contratos no recorte selecionado ` +
      `(total de ${formatarMoedaBRL(somaTotal)}).`;
  }

  const modoTabela = filtros.modo_tabela ?? "agrupada";
  if (agrupadoEl !== null) {
    alternarVisualizacaoContratos(
      modoTabela,
      tableId,
      botaoId,
      agrupadoId,
      cardPlanoId,
      Boolean(filtros.ramo_atividade),
    );
  } else {
    tbody.textContent = "";
    const botao = document.getElementById(botaoId) as HTMLButtonElement | null;
    criarPaginador(
      ultimasLinhasContratos,
      tbody,
      (linha, row) => preencherLinhaContrato(linha, row, true),
      botao,
    );
  }

  setLegendaExclusao(legendaId, NOTA_POPULACAO);

  if (exportBtn !== null) {
    exportBtn.onclick = () => {
      exportarCSV(
        "contratos-por-segmento-sc.csv",
        ["Fornecedor", "Contrato", "Ramo de Atividade", "Valor Atual (R$)", "Início", "Fim Atual"],
        ultimasLinhasContratos.map((linha) => [
          linha.nm_contratado ?? "",
          linha.nu_contrato,
          linha.ramo_atividade,
          linha.vl_atual,
          linha.dt_inicio ?? "",
          linha.dt_fim_atual ?? "",
        ]),
      );
    };
  }
}
