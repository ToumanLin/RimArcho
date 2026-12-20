import { icon } from "./icons.js";
import { el, T } from "./state.js";

// One source of truth: the same local calendar token as a hand-written search.
export function dateRange(bar) {
  const toggle = el("button", "btn vh-calendar");
  toggle.type = "button";
  toggle.title = T("Date range");
  toggle.setAttribute("aria-label", toggle.title);
  toggle.innerHTML = icon.calendarRange;
  const panel = el("div", "vh-range");
  panel.setAttribute("role", "group");
  panel.setAttribute("aria-label", toggle.title);
  function endpoint(name) {
    const input = el("input");
    input.type = "date";
    input.min = "0001-01-01";
    input.max = "9999-12-31";
    input.setAttribute("aria-label", name);
    const label = el("label", "", name);
    label.append(input);
    panel.append(label);
    return input;
  }
  const start = endpoint(T("Start date")), end = endpoint(T("End date"));
  const apply = el("button", "btn small", T("Apply"));
  const clear = el("button", "btn small quiet", T("Clear"));
  panel.append(apply, clear);
  function validate() {
    apply.disabled = !start.value || !end.value || start.value > end.value ||
      !start.checkValidity() || !end.checkValidity();
  }
  start.oninput = end.oninput = validate;
  function open(show) {
    panel.hidden = !show;
    toggle.setAttribute("aria-expanded", String(show));
    if (!show) return;
    const match = /(?:^|\s)time:(\d{4}-\d\d-\d\d)(?:-(\d{4}-\d\d-\d\d))?(?=\s|$)/i.exec(bar.input.value);
    start.value = match?.[1] || "";
    end.value = match?.[2] || start.value;
    validate();
    start.focus();
  }
  function commit(token) {
    const terms = bar.input.value.split(/\s+/).filter(s => s && !/^time:/i.test(s));
    if (token) terms.push("time:" + token);
    open(false);
    bar.type(terms.join(" "));
    toggle.focus(); // Close typing suggestions so the first match stays visible.
  }
  toggle.onclick = () => open(panel.hidden);
  apply.onclick = () => {
    if (!apply.disabled) commit(start.value === end.value ? start.value : start.value + "-" + end.value);
  };
  clear.onclick = () => commit("");
  panel.onkeydown = e => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      open(false);
      toggle.focus();
    } else if (e.key === "Enter" && (e.target === start || e.target === end)) {
      e.preventDefault();
      e.stopPropagation();
      if (e.target === start) end.focus();
      else apply.onclick();
    }
  };
  open(false);
  (bar.el.querySelector(".fbar-row") || bar.el).append(toggle);
  bar.el.append(panel);
}
