import type { TitleComponentOption } from "echarts";
import { obterTemaEfetivo } from "../theme-toggle";

// Mesmo breakpoint usado em style.css (@media max-width: 720px).
const MOBILE_BREAKPOINT = 720;

// main (16px) + chart-card (10px) de padding horizontal de cada lado em mobile (style.css).
const MOBILE_HORIZONTAL_PADDING = (16 + 10) * 2;

export function isMobileViewport(): boolean {
  return window.innerWidth <= MOBILE_BREAKPOINT;
}

function cssVar(name: string, fallback: string): string {
  const val = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return val || fallback;
}

export interface ChartTokens {
  primary: string;
  tertiary: string;
  success: string;
  text: string;
  textMuted: string;
  border: string;
  surface: string;
  tooltipBg: string;
  mutedSeries: string;
  areaStart: string;
  areaEnd: string;
  fontFamily: string;
}

export function chartTheme(): ChartTokens {
  const dark = obterTemaEfetivo() === "dark";
  return {
    primary: cssVar("--md-sys-color-primary", dark ? "#8cb4ff" : "#1b4fd0"),
    tertiary: cssVar("--md-sys-color-tertiary", dark ? "#ffb088" : "#b53d0b"),
    success: cssVar("--md-sys-color-success", dark ? "#4fd1c5" : "#0f766e"),
    text: cssVar("--md-sys-color-on-surface", dark ? "#eef2f8" : "#111827"),
    textMuted: cssVar("--md-sys-color-on-surface-variant", dark ? "#a8b6cc" : "#475569"),
    border: cssVar("--md-sys-color-outline-variant", dark ? "#2a374b" : "#cbd5e1"),
    surface: cssVar("--md-sys-color-surface-container-low", dark ? "#141c28" : "#eff3f9"),
    tooltipBg: cssVar("--md-sys-color-surface-container-highest", dark ? "#2b3a50" : "#ffffff"),
    mutedSeries: dark ? "#3b4c66" : "#cbd5e1",
    areaStart: dark ? "rgba(140, 180, 255, 0.24)" : "rgba(27, 79, 208, 0.20)",
    areaEnd: dark ? "rgba(140, 180, 255, 0.02)" : "rgba(27, 79, 208, 0.01)",
    fontFamily: cssVar("--md-sys-typescale-font", '"Inter", system-ui, sans-serif'),
  };
}

export function tooltipTheme(tokens: ChartTokens) {
  return {
    backgroundColor: tokens.tooltipBg,
    borderColor: tokens.border,
    borderWidth: 1,
    textStyle: {
      color: tokens.text,
      fontFamily: tokens.fontFamily,
      fontSize: 13,
    },
  };
}

export function axisTheme(tokens: ChartTokens) {
  return {
    nameTextStyle: { color: tokens.textMuted, fontFamily: tokens.fontFamily, fontSize: 12 },
    axisLine: { lineStyle: { color: tokens.border } },
    axisTick: { lineStyle: { color: tokens.border } },
    axisLabel: { color: tokens.textMuted, fontFamily: tokens.fontFamily },
    splitLine: { lineStyle: { color: tokens.border, opacity: 0.45 } },
  };
}

export function legendTheme(tokens: ChartTokens) {
  return {
    textStyle: {
      color: tokens.textMuted,
      fontFamily: tokens.fontFamily,
      fontSize: 12.5,
    },
  };
}

// Título mobile quebrado em linha em vez de cortado.
export function tituloResponsivo(text: string): TitleComponentOption {
  const mobile = isMobileViewport();
  const tokens = chartTheme();
  return {
    text,
    textStyle: {
      color: tokens.text,
      fontFamily: tokens.fontFamily,
      fontSize: mobile ? 14 : 16,
      fontWeight: 600,
      lineHeight: mobile ? 19 : 22,
      width: mobile ? window.innerWidth - MOBILE_HORIZONTAL_PADDING : undefined,
      overflow: mobile ? "break" : undefined,
    },
  };
}
