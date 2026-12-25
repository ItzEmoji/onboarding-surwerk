// Small conveniences. Every page also works without JavaScript.
"use strict";

// A second click must not send the same form twice.
document.addEventListener("submit", (event) => {
  const button = event.submitter;
  if (button && event.target.method === "post") {
    setTimeout(() => { button.disabled = true; }, 0);
  }
});

// A page from the browser history would otherwise keep its disabled button.
window.addEventListener("pageshow", () => {
  document.querySelectorAll("button:disabled").forEach((button) => { button.disabled = false; });
});

document.querySelectorAll("[data-print]").forEach((button) => {
  button.addEventListener("click", () => window.print());
});

// Copying needs a secure connection. Without one, the text gets selected.
document.querySelectorAll("[data-copy]").forEach((button) => {
  const source = document.getElementById(button.dataset.copy);
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(source.textContent);
      button.textContent = "Kopiert";
    } catch {
      getSelection().selectAllChildren(source);
      button.textContent = "Markiert, mit Ctrl+C kopieren";
    }
    setTimeout(() => { button.textContent = "Kopieren"; }, 3000);
  });
});

// After a rejected form the first wrong field gets the focus.
document.querySelector("[aria-invalid=true]")?.focus();

// Light, dark or like the system. Other open tabs follow.
function showTheme() {
  document.querySelectorAll("[name=theme]").forEach((option) => { option.checked = option.value === savedTheme(); });
}
document.querySelectorAll("[name=theme]").forEach((option) => {
  option.addEventListener("change", () => {
    try {
      localStorage.setItem(themeKey, option.value);
    } catch { /* storage is blocked: the choice counts for this page only */ }
    applyTheme(option.value);
  });
});
window.addEventListener("storage", (event) => {
  if (event.key === themeKey) {
    applyTheme(savedTheme());
    showTheme();
  }
});
showTheme();

// Menus close with Escape and with a click next to them.
document.addEventListener("keydown", (event) => {
  const menu = document.querySelector("details.menu[open]");
  if (event.key === "Escape" && menu) {
    menu.open = false;
    menu.querySelector("summary").focus();
  }
});
document.addEventListener("click", (event) => {
  document.querySelectorAll("details.menu[open]").forEach((menu) => {
    if (!menu.contains(event.target)) { menu.open = false; }
  });
});

// On narrow screens the sections of the administration start closed.
const sections = document.querySelector("details.sections");
if (sections && window.matchMedia("(max-width: 64rem)").matches) { sections.open = false; }

// Filters apply at once. Without JavaScript there is a button.
document.querySelectorAll("select[data-submit]").forEach((select) => {
  select.addEventListener("change", () => select.form.requestSubmit());
});

// A ticket counts as new until this person has opened it in this browser. The
// tickets of the very first visit are the starting point.
const inbox = document.querySelector("[data-inbox]");
const opened = document.querySelector("[data-opened]");
if (inbox || opened) {
  const key = "surrwerk-gesehen-" + (inbox || opened).dataset.user;
  let known = null;
  try { known = JSON.parse(localStorage.getItem(key)); } catch { /* start again */ }
  const save = (list) => { try { localStorage.setItem(key, JSON.stringify(list.slice(-2000))); } catch { /* storage is blocked */ } };
  if (opened) {
    if (Array.isArray(known) && !known.includes(opened.dataset.opened)) { save([...known, opened.dataset.opened]); }
  } else {
    const rows = [...inbox.querySelectorAll("[data-ticket]")];
    if (Array.isArray(known)) {
      const fresh = rows.filter((row) => !known.includes(row.dataset.ticket));
      fresh.forEach((row) => { row.querySelector(".new").hidden = false; });
      const count = document.querySelector("[data-new-count]");
      if (fresh.length && count) { count.textContent = ", " + fresh.length + " neu"; }
    } else if ("complete" in inbox.dataset) {
      save(rows.map((row) => row.dataset.ticket));
    }
  }
}
