// Loaded in the head without "defer", so that the page never appears in the wrong mode.
"use strict";

const themeKey = "surrwerk-theme";

function applyTheme(theme) {
  if (theme === "light" || theme === "dark") {
    document.documentElement.dataset.theme = theme;
  } else {
    delete document.documentElement.dataset.theme; // the system decides
  }
}

function savedTheme() {
  try {
    return localStorage.getItem(themeKey) || "system";
  } catch {
    return "system"; // storage is blocked
  }
}

applyTheme(savedTheme());
