(() => {
  const built = new WeakSet();
  const clean = (list) => [...new Set(list.map((v) => v.trim()).filter(Boolean))];
  const lines = (s) => clean(s.split("\n"));

  const tags = (area) => {
    if (built.has(area)) return;
    built.add(area);
    if (area.nextElementSibling?.matches(".tags")) area.nextElementSibling.remove();
    const typed = area.dataset.tags === "list" ? /[\n,]/ : /\n/;
    const box = document.createElement("div");
    box.className = "tags";
    const entry = document.createElement("input");
    if (area.id) area.dataset.entry = area.id;
    if (area.required) area.dataset.must = "1";
    area.removeAttribute("id");
    area.required = false;
    area.hidden = true;
    entry.id = area.dataset.entry;

    const set = (list) => {
      const values = clean(list);
      area.value = values.join("\n");
      box.querySelectorAll("button").forEach((b) => b.remove());
      for (const v of values) {
        const b = document.createElement("button");
        b.type = "button";
        b.textContent = v;
        b.setAttribute("aria-label", "Remove " + v);
        b.addEventListener("click", () => {
          set(lines(area.value).filter((x) => x !== v));
          entry.focus();
        });
        entry.before(b);
      }
      entry.required = area.dataset.must === "1" && !values.length;
      entry.placeholder = values.length ? "" : area.placeholder;
    };
    const add = (text) => {
      entry.value = "";
      set([...lines(area.value), ...text.split(typed)]);
    };

    entry.addEventListener("keydown", (e) => {
      if (e.isComposing) return;
      if ((e.key === "Enter" || (e.key === "," && typed.test(","))) && entry.value.trim()) {
        e.preventDefault();
        add(entry.value);
      }
      if (e.key === "Backspace" && !entry.value) set(lines(area.value).slice(0, -1));
    });
    entry.addEventListener("paste", (e) => {
      const text = e.clipboardData.getData("text").replaceAll("\r", "");
      if (!typed.test(text)) return;
      e.preventDefault();
      add(entry.value + text);
    });
    entry.addEventListener("blur", () => entry.value.trim() && add(entry.value));
    box.addEventListener("click", (e) => e.target === box && entry.focus());
    box.append(entry);
    area.after(box);
    set(lines(area.value));
  };

  let shown = null;
  const init = () => {
    document.querySelectorAll("textarea[data-tags]").forEach(tags);
    const here = document.querySelector(".top nav [aria-current]");
    if (here && here !== shown) here.parentElement.scrollLeft = here.offsetLeft - 60;
    shown = here;
  };

  document.addEventListener("input", (e) => {
    const out = e.target.closest(".level")?.querySelector("output");
    if (out) out.value = e.target.value;
  });
  document.addEventListener("change", (e) => e.target.closest("form.look")?.requestSubmit());
  document.addEventListener("DOMContentLoaded", init);
  document.addEventListener("htmx:afterSettle", init);
  document.addEventListener("htmx:historyRestore", init);
})();
