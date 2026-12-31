// Small conveniences. Every page also works without JavaScript.
"use strict";

// The server renders the pages in the language of the person. The few words that
// the script writes itself stand in data attributes of the body.
const words = document.body.dataset;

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
document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-copy]");
  if (!button) return;
  const source = document.getElementById(button.dataset.copy);
  button.dataset.label ??= button.textContent;
  try {
    await navigator.clipboard.writeText(source.textContent);
    button.textContent = words.copied;
  } catch {
    getSelection().selectAllChildren(source);
    button.textContent = words.selected;
  }
  setTimeout(() => { button.textContent = button.dataset.label; }, 3000);
});

// One field for a new password: it can be shown, generated and copied, and the
// rules are ticked off while typing. The server checks all of them again.
document.querySelectorAll("[data-new-password]").forEach((box) => {
  const input = box.querySelector("[autocomplete=new-password]");
  const show = box.querySelector("[data-show]");
  const [showWord, hideWord] = [show.textContent, show.dataset.hide];
  const rules = box.querySelector(".rules");
  const reveal = (visible) => {
    input.type = visible ? "text" : "password";
    show.textContent = visible ? hideWord : showWord;
  };
  const checks = {
    length: (text, rule) => [...text].length >= Number(rule.dataset.min),
    upper: (text) => /\p{Lu}/u.test(text),
    lower: (text) => /\p{Ll}/u.test(text),
    digit: (text) => /\p{Nd}/u.test(text),
    symbol: (text) => /[^\p{L}\p{Nd}]/u.test(text),
    username: (text) => {
      const name = input.form.elements.username.value.trim().toLowerCase();
      return text !== "" && (name.length < 3 || !text.toLowerCase().includes(name));
    },
  };
  const check = () => rules.querySelectorAll("[data-rule]").forEach((rule) => {
    const test = checks[rule.dataset.rule];
    if (!test) { return; } // only the server knows the easy passwords
    const met = test(input.value, rule);
    rule.classList.toggle("met", met);
    rule.querySelector(".state").textContent = met ? rules.dataset.met : rules.dataset.unmet;
  });
  const random = (limit) => { // without the small preference of a plain remainder
    const number = new Uint32Array(1);
    do { crypto.getRandomValues(number); } while (number[0] >= Math.floor(2 ** 32 / limit) * limit);
    return number[0] % limit;
  };
  const generate = () => {
    const sets = ["ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnpqrstuvwxyz", "23456789", "!?+-=%"];
    const length = Math.max(16, Number(rules.querySelector("[data-min]").dataset.min));
    const letters = Array.from({ length }, (_, i) => { const set = sets[i] || sets.join(""); return set[random(set.length)]; });
    for (let i = length - 1; i > 0; i--) {
      const j = random(i + 1);
      [letters[i], letters[j]] = [letters[j], letters[i]];
    }
    return letters.join("");
  };
  const copy = box.querySelector("[data-copy-password]");
  const copyWord = copy.textContent;
  show.addEventListener("click", () => reveal(input.type === "password"));
  box.querySelector("[data-generate]").addEventListener("click", () => {
    input.value = generate();
    reveal(true);
    copy.hidden = false;
    check();
  });
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(input.value);
      copy.textContent = words.copied;
    } catch {
      input.select();
      copy.textContent = words.selected;
    }
    setTimeout(() => { copy.textContent = copyWord; }, 3000);
  });
  input.addEventListener("input", check);
  input.form.elements.username.addEventListener("input", check);
  input.form.addEventListener("submit", () => reveal(false)); // browsers save only hidden passwords
  show.hidden = box.querySelector("[data-generate]").hidden = false;
  check();
});

// After a rejected form the first wrong field gets the focus.
document.querySelector("[aria-invalid=true]")?.focus();

// Light, dark or like the system. Other open tabs follow.
function showTheme() {
  document.querySelectorAll("[data-theme-choice]").forEach((option) => { option.checked = option.value === savedTheme(); });
}
document.querySelectorAll("[data-theme-choice]").forEach((option) => {
  option.addEventListener("change", () => {
    try {
      localStorage.setItem(themeKey, option.value);
    } catch { /* storage is blocked: the choice counts for this page only */ }
    applyTheme(option.value);
    showTheme();
  });
});
window.addEventListener("storage", (event) => {
  if (event.key === themeKey) {
    applyTheme(savedTheme());
    showTheme();
  }
});
showTheme();

// Animations are on until this person switches them off in the profile.
const motionKey = "surrwerk-animation-" + document.body.dataset.account;
let motion = "on";
const animated = () => motion !== "off";
function showMotion() {
  try { motion = localStorage.getItem(motionKey) || "on"; } catch { /* storage is blocked: on */ }
  document.querySelectorAll("[name=animation]").forEach((option) => { option.checked = option.value === motion; });
}
showMotion();
document.querySelectorAll("[name=animation]").forEach((option) => {
  option.addEventListener("change", () => {
    motion = option.value;
    try { localStorage.setItem(motionKey, motion); } catch { /* the choice counts for this page only */ }
  });
});
window.addEventListener("storage", (event) => {
  if (event.key === motionKey) {
    showMotion();
    window.dispatchEvent(new Event("animationchoice"));
  }
});

// The preview shows the square that the server will cut out.
const crop = document.querySelector("[data-crop]");
if (crop) {
  const paper = crop.querySelector("canvas").getContext("2d");
  let photo = null;
  const show = () => {
    if (!photo) { return; }
    const [zoom, x, y] = ["zoom", "x", "y"].map((name) => Number(crop.elements[name].value));
    const side = Math.min(photo.width, photo.height) * 100 / zoom;
    paper.fillStyle = "#fff";
    paper.fillRect(0, 0, 256, 256);
    paper.drawImage(photo, (photo.width - side) * x / 100, (photo.height - side) * y / 100, side, side, 0, 0, 256, 256);
  };
  crop.elements.picture.addEventListener("change", async (event) => {
    try { photo = await createImageBitmap(event.target.files[0]); } catch { photo = null; } // the server explains the problem
    crop.querySelector(".crop").hidden = !photo;
    show();
  });
  crop.addEventListener("input", show);
}

// The form of an API token: levels and single actions follow each other. Without
// this script, single actions count when "Custom" is chosen.
const tokenForm = document.querySelector("[data-token-form]");
if (tokenForm) {
  const boxes = (row) => [...row.querySelectorAll("[data-level]")].filter((box) => !box.disabled);
  const belongs = (level, box) => level === "write" || level === "read" && box.dataset.level === "read";
  const radio = (row, level) => row.querySelector(`[type=radio][value=${level}]`);
  const choose = (row, level) => {
    const option = radio(row, level);
    if (!option || option.disabled) { return false; }
    option.checked = true;
    if (level !== "custom") { boxes(row).forEach((box) => { box.checked = belongs(level, box); }); }
    return true;
  };
  tokenForm.addEventListener("change", (event) => {
    const row = event.target.closest("tr[data-resource]");
    if (!row) { return; }
    if (event.target.type === "radio") {
      choose(row, event.target.value);
      if (event.target.value === "custom") { row.querySelector("details").open = true; }
      return;
    }
    const level = ["none", "read", "write"].find((name) => radio(row, name) && !radio(row, name).disabled &&
      boxes(row).every((box) => box.checked === belongs(name, box)));
    radio(row, level || "custom").checked = true;
  });
  tokenForm.querySelectorAll("[data-set]").forEach((button) => button.addEventListener("click", () => {
    button.closest("[data-group]").querySelectorAll("tr[data-resource]").forEach((row) => {
      choose(row, button.dataset.set) || choose(row, "none"); // some resources have nothing to read
    });
  }));
  const search = document.getElementById("permission-search");
  search.addEventListener("input", () => {
    const wanted = search.value.trim().toLowerCase();
    let found = 0;
    tokenForm.querySelectorAll("[data-group]").forEach((group) => {
      let visible = 0;
      group.querySelectorAll("[data-resource]").forEach((row) => {
        row.hidden = !row.textContent.toLowerCase().includes(wanted);
        if (!row.hidden) { visible++; }
      });
      group.hidden = visible === 0;
      found += visible;
    });
    tokenForm.querySelector("[data-none]").hidden = found > 0;
  });
  search.addEventListener("keydown", (event) => { if (event.key === "Enter") { event.preventDefault(); } });
  tokenForm.querySelectorAll("[data-search], [data-all]").forEach((part) => { part.hidden = false; });

  const [validity, until] = [tokenForm.elements.days, tokenForm.elements.validUntil];
  const showDate = () => {
    until.closest(".field").hidden = validity.value !== "date";
    until.required = validity.value === "date";
  };
  validity.addEventListener("change", showDate);
  showDate();
}

// Menus close with Escape and with a click next to them, but not with one in the
// About window: closing that leads back to the open menu.
document.addEventListener("keydown", (event) => {
  const menu = document.querySelector("details.menu[open]");
  if (event.key === "Escape" && menu && !aboutWindow.open) {
    menu.open = false;
    menu.querySelector("summary").focus();
  }
});
document.addEventListener("click", (event) => {
  document.querySelectorAll("details.menu[open]").forEach((menu) => {
    if (!menu.contains(event.target) && !aboutWindow.contains(event.target)) { menu.open = false; }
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
  const key = "surrwerk-seen-" + (inbox || opened).dataset.user;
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
      if (fresh.length && count) { count.textContent = ", " + words.new.replace("{count}", fresh.length); }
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

  canvas.classList.toggle("moving", animated());

  // look sets the zoom and the point of the drawing in the middle of the canvas.
  const look = (x, y, size) => {
    scale = size;
    drawing.setAttribute("width", width * scale);
    drawing.setAttribute("height", height * scale);
    canvas.scrollTo(x * scale - canvas.clientWidth / 2, y * scale - canvas.clientHeight / 2);
    canvas.classList.toggle("movable", canvas.scrollWidth > canvas.clientWidth || canvas.scrollHeight > canvas.clientHeight);
  };
  const middle = () => [ // a drawing smaller than the canvas is centred
    width * scale <= canvas.clientWidth ? width / 2 : (canvas.scrollLeft + canvas.clientWidth / 2) / scale,
    height * scale <= canvas.clientHeight ? height / 2 : (canvas.scrollTop + canvas.clientHeight / 2) / scale];
  let frame = 0;
  let goal = 1; // the zoom at the end of the movement, for several clicks in a row
  const stop = () => { cancelAnimationFrame(frame); goal = scale; };
  const glide = (x, y, size, time = 450) => {
    stop();
    goal = Math.min(1.5, Math.max(0.2, size));
    if (!animated() || time === 0) { look(x, y, goal); return; }
    const [fromX, fromY] = middle();
    const fromScale = scale;
    const target = goal;
    const start = performance.now();
    const step = (now) => {
      const part = Math.min(1, Math.max(0, (now - start) / time));
      const eased = 1 - (1 - part) ** 3;
      look(fromX + (x - fromX) * eased, fromY + (y - fromY) * eased, fromScale * (target / fromScale) ** eased);
      if (part < 1) { frame = requestAnimationFrame(step); }
    };
    frame = requestAnimationFrame(step);
  };
  const showAll = (time) => glide(width / 2, height / 2, Math.min(1, canvas.clientWidth / width, canvas.clientHeight / height), time);
  const showOpen = (time) => {
    const boxes = [...drawing.querySelectorAll(".node.open, .node.failed")].map((step) => step.parentNode);
    if (!boxes.length) { showAll(time); return; }
    const edges = (list) => [
      Math.min(...list.map((b) => b.x.baseVal.value)), Math.max(...list.map((b) => b.x.baseVal.value + b.width.baseVal.value)),
      Math.min(...list.map((b) => b.y.baseVal.value)), Math.max(...list.map((b) => b.y.baseVal.value + b.height.baseVal.value))];
    let [left, right, top, bottom] = edges(boxes);
    const size = Math.min(1, Math.max(0.65, canvas.clientWidth / (right - left + 96)));
    if ((right - left) * size > canvas.clientWidth) { // not all fit: show the first one
      [left, right, top, bottom] = edges([boxes.sort((a, b) => a.x.baseVal.value - b.x.baseVal.value)[0]]);
    }
    glide((left + right) / 2, (top + bottom) / 2, size, time);
  };

  // power lets the current run along the finished lines: each line is drawn,
  // then the box at its end lights up. Only the given steps take part.
  let playing = [];
  const power = (steps, wait, pace) => {
    playing.forEach((animation) => animation.cancel());
    playing = [];
    const lit = steps.filter((step) => step.matches(".done, .open, .failed"));
    const columns = [...new Set(lit.map((step) => Number(step.dataset.column)))].sort((a, b) => a - b);
    const run = (element, frames, delay, duration, easing = "ease-out") =>
      playing.push(element.animate(frames, { delay, duration, easing, fill: "backwards" }));
    lit.forEach((step) => {
      const arrival = wait + columns.indexOf(Number(step.dataset.column)) * pace;
      drawing.querySelectorAll('path[data-to="' + step.dataset.step + '"]').forEach((line) => {
        if (line.matches(".done")) {
          run(line, [{ strokeDasharray: "1 1", strokeDashoffset: 1 }, { strokeDasharray: "1 1", strokeDashoffset: 0 }], arrival - pace, pace, "linear");
        } else if (line.matches(".flow")) {
          run(line, [{ opacity: 0 }, { opacity: 1 }], arrival, 300);
        }
      });
      run(step, [{ backgroundColor: "var(--surface)", borderColor: "var(--edge)", color: "var(--text)", boxShadow: "0 0 0 0 transparent" }, {}], arrival, 350);
      run(step.querySelector(".icon"), [{ transform: "scale(0)" }, { transform: "scale(1.45)", offset: 0.6 }, { transform: "scale(1)" }], arrival, 420);
    });
    return wait + columns.length * pace + 400;
  };

  const steps = [...drawing.querySelectorAll(".node")];
  let returning = 0;
  const play = () => {
    clearTimeout(returning);
    showAll();
    const time = power(steps, 600, 220);
    if (running) { returning = setTimeout(showOpen, time + 500); }
  };
  const interrupt = () => { clearTimeout(returning); stop(); };

  window.addEventListener("animationchoice", () => {
    canvas.classList.toggle("moving", animated());
    if (animated()) { play(); return; }
    interrupt();
    playing.forEach((animation) => animation.cancel());
    showOpen(0);
  });
  const actions = { open: () => showOpen(), all: () => showAll(), in: () => glide(...middle(), goal * 1.25, 200), out: () => glide(...middle(), goal / 1.25, 200) };
  document.querySelectorAll("[data-zoom]").forEach((button) => {
    button.addEventListener("click", () => { interrupt(); actions[button.dataset.zoom](); });
    button.parentNode.hidden = false;
    if (button.dataset.zoom === "open") { button.hidden = !running; }
  });
  canvas.addEventListener("wheel", (event) => {
    interrupt();
    if (!event.ctrlKey) { return; } // the plain wheel scrolls
    event.preventDefault();
    const box = canvas.getBoundingClientRect();
    const size = Math.min(1.5, Math.max(0.2, scale * Math.exp(-event.deltaY / 400)));
    // The point under the mouse stays where it is.
    const [x, y] = middle();
    const right = event.clientX - box.left - canvas.clientWidth / 2;
    const down = event.clientY - box.top - canvas.clientHeight / 2;
    look(x + right / scale - right / size, y + down / scale - down / size, size);
    goal = size;
  }, { passive: false });

  let grip = null;
  let moved = false;
  canvas.addEventListener("pointerdown", (event) => {
    moved = false;
    interrupt();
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
  if (animated()) {
    showAll(0);
    if (document.hidden) { // opened in a background tab: wait until somebody looks
      document.addEventListener("visibilitychange", play, { once: true });
    } else {
      play();
    }
  } else {
    showOpen(0);
  }
}

// The installer opens the setup with the code behind "#", which browsers never
// send to a server and which no log can contain.
const setupCode = document.getElementById("setup-code");
if (setupCode && location.hash.length > 1) {
  setupCode.value = decodeURIComponent(location.hash.slice(1));
  history.replaceState(null, "", location.pathname);
  setupCode.form.submit();
}

// The About page opens as a window above the current page. Opening it in a new
// tab, or without JavaScript, still shows the page /about.
const aboutWindow = document.getElementById("about-window");
const aboutTabs = [...aboutWindow.querySelectorAll("[role=tab]")];
const aboutPanel = (tab) => document.getElementById(tab.getAttribute("aria-controls"));

async function fetchText(address) {
  const response = await fetch(address);
  if (!response.ok) throw new Error(address + ": " + response.status);
  return response.text();
}

async function textOf(address) {
  const text = document.createElement("pre");
  text.className = "text";
  text.textContent = await fetchText(address);
  return text;
}

function selectAboutTab(selected) {
  for (const tab of aboutTabs) {
    tab.setAttribute("aria-selected", tab === selected);
    tab.tabIndex = tab === selected ? 0 : -1;
    aboutPanel(tab).hidden = tab !== selected;
  }
  if (selected.id === "about-tab-licence" && !aboutPanel(selected).firstChild) {
    textOf("/about/license").then((text) => aboutPanel(selected).replaceChildren(text)).catch(() => { location.href = "/about/license"; });
  }
}

async function openAbout() {
  const [program, , software] = aboutTabs.map(aboutPanel);
  if (!program.firstChild) {
    const page = new DOMParser().parseFromString(await fetchText("/about"), "text/html");
    const article = page.querySelector("article.about");
    const list = article.querySelector("#software");
    list.querySelector("h2").remove();
    const lead = article.querySelector(".lead");
    article.querySelector(".pagehead").replaceWith(lead);
    software.append(...list.childNodes);
    list.remove();
    program.append(...article.childNodes);
  }
  selectAboutTab(aboutTabs[0]);
  aboutWindow.showModal();
}

document.addEventListener("click", (event) => {
  const link = event.target.closest("a[href^='/about']");
  if (!link || event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  const address = link.getAttribute("href");
  if (address === "/about" && location.pathname !== "/about") {
    event.preventDefault();
    openAbout().catch(() => { location.href = address; });
  } else if (aboutWindow.contains(link)) {
    event.preventDefault();
    if (address === "/about/license") {
      selectAboutTab(aboutTabs[1]);
      aboutTabs[1].focus();
    } else {
      textOf(address).then((text) => {
        link.closest("p").replaceWith(text);
        text.tabIndex = -1;
        text.focus();
      }).catch(() => { location.href = address; });
    }
  }
});

aboutWindow.addEventListener("click", (event) => {
  const tab = event.target.closest("[role=tab]");
  if (tab) selectAboutTab(tab);
  // The window has no padding, so a click on the element itself is beside it.
  else if (event.target === aboutWindow || event.target.closest("[data-close]")) aboutWindow.close();
});

aboutWindow.addEventListener("keydown", (event) => {
  const at = aboutTabs.indexOf(event.target);
  const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
  if (at < 0 || !step) return;
  const next = aboutTabs[(at + step + aboutTabs.length) % aboutTabs.length];
  selectAboutTab(next);
  next.focus();
});
