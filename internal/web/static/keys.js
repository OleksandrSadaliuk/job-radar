(() => {
  const items = () => [...document.querySelectorAll("main [data-id]")];
  const store = {
    get: (k) => { try { return JSON.parse(sessionStorage.getItem(k)); } catch { return null; } },
    set: (k, v) => { try { sessionStorage.setItem(k, JSON.stringify(v)); } catch {} },
    del: (k) => { try { sessionStorage.removeItem(k); } catch {} },
  };

  const current = () => {
    const all = items();
    return document.activeElement?.closest("[data-id]") || (all.length === 1 ? all[0] : null);
  };

  const focus = (el) => {
    if (!el) return;
    const link = el.querySelector(".row-link");
    (link || el).focus();
    el.scrollIntoView({ block: "nearest" });
  };

  const move = (step) => {
    const all = items();
    if (!all.length) return;
    const i = all.indexOf(current());
    focus(all[i < 0 ? 0 : Math.min(Math.max(i + step, 0), all.length - 1)]);
  };

  const post = (id, state) => {
    const f = document.createElement("form");
    f.method = "post";
    f.action = "/jobs/" + encodeURIComponent(id) + "/state";
    for (const [name, value] of [["state", state], ["back", location.pathname + location.search]]) {
      const input = document.createElement("input");
      input.type = "hidden";
      input.name = name;
      input.value = value;
      f.append(input);
    }
    document.body.append(f);
    if (window.htmx) window.htmx.process(f);
    f.requestSubmit();
  };

  const act = (state) => {
    const el = current();
    if (!el) return;
    store.set("undo", { id: el.dataset.id, state: el.dataset.state });
    store.set("sel", items().indexOf(el));
    post(el.dataset.id, state);
  };

  const undo = () => {
    const last = store.get("undo");
    if (!last) return;
    store.del("undo");
    post(last.id, last.state);
  };

  const restore = () => {
    const sel = store.get("sel");
    if (sel === null) return;
    store.del("sel");
    const all = items();
    if (all.length) focus(all[Math.min(sel, all.length - 1)]);
  };

  const help = () => document.getElementById("help")?.showModal();

  const keys = {
    j: () => move(1),
    k: () => move(-1),
    o: () => {
      const url = current()?.dataset.url;
      if (url && /^https?:\/\//.test(url)) window.open(url, "_blank", "noopener");
    },
    s: () => act("saved"),
    a: () => act("applied"),
    h: () => act("hidden"),
    u: undo,
    r: () => document.getElementById("run-now")?.click(),
    "/": () => document.getElementById("q")?.focus(),
    "?": help,
  };

  document.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return;
    const t = e.target;
    if (t.closest?.("input, textarea, select, dialog, [contenteditable]")) return;
    const fn = keys[e.key];
    if (!fn) return;
    e.preventDefault();
    fn();
  });

  document.addEventListener("click", (e) => {
    if (e.target.closest("[data-help]")) help();
  });

  document.addEventListener("DOMContentLoaded", restore);
  document.addEventListener("htmx:afterSettle", restore);
})();
