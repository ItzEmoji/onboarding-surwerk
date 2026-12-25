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

// The workflow graph. Scrolling works without this script; dragging with the
// mouse, zooming and the first position come on top.
const canvas = document.querySelector("[data-canvas]");
if (canvas) {
  const drawing = canvas.querySelector("svg");
  const width = drawing.width.baseVal.value;
  const height = drawing.height.baseVal.value;
  let scale = 1;
  // The height stays the same at every zoom. Finished cases start as an overview and need less.
  const running = drawing.querySelector(".open, .failed");
  const overview = Math.max(260, height * Math.min(1, canvas.clientWidth / width) + 40);
  canvas.style.height = (running ? canvas.offsetHeight : Math.min(canvas.offsetHeight, overview)) + "px";

  // zoom keeps the point (x, y) of the canvas where it is.
  const zoom = (wanted, x = canvas.clientWidth / 2, y = canvas.clientHeight / 2) => {
    const next = Math.min(1.5, Math.max(0.2, wanted));
    const left = (canvas.scrollLeft + x) / scale;
    const top = (canvas.scrollTop + y) / scale;
    scale = next;
    drawing.setAttribute("width", width * scale);
    drawing.setAttribute("height", height * scale);
    canvas.scrollTo(left * scale - x, top * scale - y);
    canvas.classList.toggle("movable", canvas.scrollWidth > canvas.clientWidth || canvas.scrollHeight > canvas.clientHeight);
  };
  const showAll = () => zoom(Math.min(1, canvas.clientWidth / width, canvas.clientHeight / height));
  const showOpen = () => {
    const boxes = [...drawing.querySelectorAll(".open, .failed")].map((n) => n.parentNode).filter((n) => n.x);
    if (!boxes.length) { showAll(); return; }
    let from = Math.min(...boxes.map((b) => b.x.baseVal.value));
    let to = Math.max(...boxes.map((b) => b.x.baseVal.value + b.width.baseVal.value));
    let top = Math.min(...boxes.map((b) => b.y.baseVal.value));
    let bottom = Math.max(...boxes.map((b) => b.y.baseVal.value + b.height.baseVal.value));
    zoom(Math.min(1, Math.max(0.65, canvas.clientWidth / (to - from + 96))));
    if ((to - from) * scale > canvas.clientWidth) { // not all fit: show the first one
      const first = boxes.sort((a, b) => a.x.baseVal.value - b.x.baseVal.value)[0];
      from = first.x.baseVal.value;
      to = from + first.width.baseVal.value;
      top = first.y.baseVal.value;
      bottom = top + first.height.baseVal.value;
    }
    canvas.scrollTo((from + to) / 2 * scale - canvas.clientWidth / 2, (top + bottom) / 2 * scale - canvas.clientHeight / 2);
  };
  const actions = { open: showOpen, all: showAll, in: () => zoom(scale * 1.25), out: () => zoom(scale / 1.25) };
  document.querySelectorAll("[data-zoom]").forEach((button) => {
    button.addEventListener("click", actions[button.dataset.zoom]);
    button.parentNode.hidden = false;
    if (button.dataset.zoom === "open") { button.hidden = !running; }
  });
  canvas.addEventListener("wheel", (event) => {
    if (!event.ctrlKey) { return; } // the plain wheel scrolls
    event.preventDefault();
    const box = canvas.getBoundingClientRect();
    zoom(scale * Math.exp(-event.deltaY / 400), event.clientX - box.left, event.clientY - box.top);
  }, { passive: false });

  let grip = null;
  let moved = false;
  canvas.addEventListener("pointerdown", (event) => {
    moved = false;
    if (event.pointerType !== "mouse" || event.button !== 0) { return; } // fingers scroll by themselves
    grip = { x: event.clientX, y: event.clientY, left: canvas.scrollLeft, top: canvas.scrollTop };
  });
  window.addEventListener("pointermove", (event) => {
    if (!grip) { return; }
    const x = event.clientX - grip.x;
    const y = event.clientY - grip.y;
    if (!moved && Math.hypot(x, y) < 5) { return; }
    moved = true;
    canvas.classList.add("dragging");
    canvas.scrollTo(grip.left - x, grip.top - y);
  });
  const release = () => { grip = null; canvas.classList.remove("dragging"); };
  window.addEventListener("pointerup", release);
  window.addEventListener("pointercancel", release);
  canvas.addEventListener("click", (event) => { if (moved) { event.preventDefault(); } }, true); // a drag opens no ticket
  showOpen();
}
