const STORAGE_KEY = "cp-sc-theme";

export type TemaAtivo = "light" | "dark";

export function obterTemaEfetivo(): TemaAtivo {
  const attr = document.documentElement.getAttribute("data-theme");
  if (attr === "dark" || attr === "light") return attr;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function atualizarBotao(btn: HTMLButtonElement | null): void {
  if (btn === null) return;
  const tema = obterTemaEfetivo();
  const proximo = tema === "dark" ? "claro" : "escuro";
  btn.setAttribute("aria-label", `Alternar para tema ${proximo}`);
  btn.setAttribute("title", `Alternar para tema ${proximo}`);
  btn.setAttribute("aria-pressed", String(tema === "dark"));
  const label = btn.querySelector<HTMLElement>("[data-theme-label]");
  if (label !== null) {
    label.textContent = tema === "dark" ? "Claro" : "Escuro";
  }
}

export function initThemeToggle(onThemeChange?: () => void): void {
  const btn = document.getElementById("theme-toggle") as HTMLButtonElement | null;
  atualizarBotao(btn);

  btn?.addEventListener("click", () => {
    const proximo: TemaAtivo = obterTemaEfetivo() === "dark" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", proximo);
    try {
      localStorage.setItem(STORAGE_KEY, proximo);
    } catch {
      // Ignora erro de armazenamento restrito (ex.: navegação privada)
    }
    atualizarBotao(btn);
    onThemeChange?.();
  });

  const mq = window.matchMedia("(prefers-color-scheme: dark)");
  mq.addEventListener("change", () => {
    if (!document.documentElement.hasAttribute("data-theme")) {
      atualizarBotao(btn);
      onThemeChange?.();
    }
  });
}
