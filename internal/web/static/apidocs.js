// Shows the OpenAPI file with Swagger UI and sends real requests. Without this
// script, the page still lists all endpoints with their examples.
"use strict";

(() => {
  const place = document.getElementById("swagger");
  if (!place || !window.SwaggerUIBundle) return;
  const words = place.dataset;
  const signedIn = words.signedIn === "true";

  // The token stays in this variable: never in the storage of the browser and
  // never in an address. Leaving the page forgets it.
  let token = null;
  let prepare = null; // only for people who are signed in

  const box = document.getElementById("test-token");
  if (box) {
    const [create, active, value, state, message] = ["[data-create]", "[data-active]", "code", "[data-state]", "[data-message]"].map((name) => box.querySelector(name));
    const secret = box.querySelector(".secret");
    const choose = box.querySelector("[data-choose]");
    const scope = () => box.querySelector("[name=scope]:checked").value;
    const showScope = () => {
      box.querySelector("[data-for=endpoint]").hidden = scope() !== "endpoint";
      box.querySelector("[data-for=other]").hidden = scope() === "endpoint";
    };
    box.querySelectorAll("[name=scope]").forEach((option) => option.addEventListener("change", showScope));
    const wishes = () => {
      const form = new URLSearchParams({ scope: scope() });
      if (scope() === "endpoint") {
        form.set("endpoint", document.getElementById("test-endpoint").value);
      } else {
        box.querySelectorAll("[data-level]:checked").forEach((action) => form.append("sensitive", action.name.replace("permission_", "")));
      }
      return form;
    };
    let timer = 0;
    const show = (text) => {
      choose.hidden = token !== null;
      active.hidden = token === null;
      if (token === null) value.textContent = "";
      message.textContent = text;
    };
    const send = async (path, body) => {
      const answer = await fetch(path, { method: "POST", redirect: "error", body });
      if (!answer.ok) throw new Error(String(answer.status));
      return answer;
    };
    create.addEventListener("click", async () => {
      create.disabled = true;
      try {
        token = await (await send("/api/docs/token", wishes())).json();
        value.textContent = token.token;
        secret.hidden = false;
        const end = new Date(token.expiresAt);
        state.textContent = words.active.replace("{time}", end.toLocaleTimeString(document.documentElement.lang, { hour: "2-digit", minute: "2-digit" }));
        clearTimeout(timer);
        timer = setTimeout(() => { token = null; show(words.ended); }, end - Date.now());
        show("");
        value.focus();
      } catch {
        show(words.failed);
      }
      create.disabled = false;
    });
    box.querySelector("[data-seen]").addEventListener("click", () => {
      value.textContent = "";
      secret.hidden = true;
    });
    box.querySelector("[data-revoke]").addEventListener("click", async () => {
      try {
        await send(`/api/docs/token/${token.id}/revoke`);
        clearTimeout(timer);
        token = null;
        show(words.revoked);
        create.focus();
      } catch {
        show(words.failed);
      }
    });
    // The button at an endpoint chooses it and leads to the token.
    prepare = async (endpoint) => {
      if (token !== null) box.querySelector("[data-revoke]").click();
      box.querySelector("[name=scope][value=endpoint]").checked = true;
      document.getElementById("test-endpoint").value = endpoint;
      showScope();
      box.scrollIntoView({ block: "center" });
      create.focus();
    };
    box.hidden = false;
  }

  // Only reading needs no question.
  const dialog = document.getElementById("confirm-request");
  const confirmed = (method, path) => new Promise((resolve) => {
    if (method === "GET") {
      resolve(true);
      return;
    }
    dialog.querySelector("[data-request]").textContent = `${method} ${path}`;
    dialog.returnValue = "cancel";
    dialog.addEventListener("close", () => resolve(dialog.returnValue === "send"), { once: true });
    dialog.showModal();
  });

  const nothing = () => () => null;

  const plugin = ({ React }) => {
    const h = React.createElement;

    // The examples come from the list that the server has written.
    const Examples = ({ endpoint }) => {
      const source = document.querySelector(`[data-endpoint="${CSS.escape(endpoint)}"]`);
      if (!source) return null;
      return h("details", { className: "examples" }, h("summary", null, "PowerShell, curl"),
        [...source.querySelectorAll("pre")].map((example, index) => h("div", { className: "example", key: example.id },
          h("strong", null, ["PowerShell", "curl"][index]),
          h("pre", { tabIndex: 0 }, h("code", null, example.textContent)),
          h("button", { type: "button", "data-copy": example.id }, words.copyWord))));
    };

    return {
      wrapComponents: {
        info: nothing,
        authorizeBtn: nothing, // the test token above replaces it
        authorizeOperationBtn: nothing,
        curl: nothing, // it would show the token
        RequestSnippets: nothing,

        parameters: (Original) => (props) => {
          const [path, method] = props.pathMethod;
          // A group of settings has its own permission, so there can be several.
          const one = props.operation.get("x-permission");
          const groups = props.operation.get("x-permission-by-group");
          const all = one ? [one] : groups ? groups.valueSeq().toArray() : []; // none: every valid token may ask
          const levels = { read: words.levelRead, write: words.levelWrite, sensitive: words.levelSensitive };
          const names = [...new Set(all.map((permission) => `${permission.get("name")} (${levels[permission.get("level")]})`))];
          return h(React.Fragment, null,
            h("p", { className: "permission" }, words.permission, names.length ? names.flatMap((name) => [" ", h("code", { key: name }, name)]) : ` ${words.every}`),
            prepare && h("p", null, h("button", { type: "button", onClick: () => prepare(`${method.toUpperCase()} ${path}`) }, words.forThis)),
            h(Examples, { endpoint: `${method.toUpperCase()} ${path}` }),
            h(Original, props));
        },

        execute: (Original) => class extends Original {
          render() {
            const button = super.render();
            const { path, method } = this.props;
            return React.cloneElement(button, {
              onClick: async (event) => {
                event.persist?.();
                if (token === null) {
                  const message = box.querySelector("[data-message]");
                  message.textContent = words.noToken;
                  box.querySelector("[data-create]").focus();
                  return;
                }
                if (await confirmed(method.toUpperCase(), path)) button.props.onClick(event);
              },
            }, words.send);
          }
        },
      },
    };
  };

  SwaggerUIBundle({
    url: "/api/openapi.json",
    domNode: place,
    presets: [SwaggerUIBundle.presets.apis],
    layout: "BaseLayout",
    plugins: [plugin],
    deepLinking: true,
    docExpansion: "list",
    filter: true,
    defaultModelsExpandDepth: -1,
    displayRequestDuration: true,
    persistAuthorization: false,
    validatorUrl: null, // it would be a request to another server
    supportedSubmitMethods: signedIn ? ["get", "post", "put", "patch", "delete"] : [],
    requestInterceptor: (request) => {
      const address = new URL(request.url, location.href);
      if (token !== null && address.origin === location.origin && address.pathname.startsWith("/api/v1/")) {
        request.headers.Authorization = `Bearer ${token.token}`;
        request.credentials = "omit";
      }
      return request;
    },
    onComplete: () => { document.getElementById("endpoints").hidden = true; },
  });

  // Swagger UI has its own switch for the dark mode. It follows the program.
  const dark = matchMedia("(prefers-color-scheme: dark)");
  const root = document.documentElement;
  const follow = () => {
    const theme = root.dataset.theme || (dark.matches ? "dark" : "light");
    root.classList.toggle("dark-mode", theme === "dark");
  };
  dark.addEventListener("change", follow);
  new MutationObserver(follow).observe(root, { attributes: true, attributeFilter: ["data-theme"] });
  follow();
})();
