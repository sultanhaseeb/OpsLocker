export type Theme = "system" | "light" | "dark";

const dark = matchMedia("(prefers-color-scheme: dark)");

export function getTheme(): Theme {
  try {
    const t = localStorage.getItem("theme");
    if (t === "light" || t === "dark") return t;
  } catch { /* storage is off; follow the system */ }
  return "system";
}

export function setTheme(t: Theme) {
  try { localStorage.setItem("theme", t); } catch { /* not remembered */ }
  apply();
}

export function apply() {
  const t = getTheme();
  document.documentElement.dataset.theme = t === "system" ? (dark.matches ? "dark" : "light") : t;
}

dark.addEventListener("change", apply);
