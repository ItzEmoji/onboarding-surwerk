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

// After a rejected form the first wrong field gets the focus.
document.querySelector("[aria-invalid=true]")?.focus();
