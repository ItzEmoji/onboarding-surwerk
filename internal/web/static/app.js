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
