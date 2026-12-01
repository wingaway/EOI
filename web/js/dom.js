import { esc } from "./format.js";
import { t } from "./i18n.js";

const ICONS = {
  workspace: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v18H6.5A2.5 2.5 0 0 1 4 18.5v-13Z"/><path d="M8 3v18M12 8h5M12 12h5"/>',
  understand: '<path d="M2.5 12s3.5-6 9.5-6 9.5 6 9.5 6-3.5 6-9.5 6-9.5-6-9.5-6Z"/><circle cx="12" cy="12" r="2.6"/>',
  define: '<path d="M4 4h16v16H4z"/><path d="M8 8h8M8 12h5M8 16h7"/>',
  organize: '<circle cx="12" cy="5" r="2.2"/><circle cx="5" cy="18" r="2.2"/><circle cx="19" cy="18" r="2.2"/><path d="M12 7.2v4.2M10.5 12.8 6.3 16.2M13.5 12.8l4.2 3.4"/>',
  execute: '<path d="M8 5.5v13l10-6.5-10-6.5Z"/>',
  evaluate: '<path d="M4 19V5M4 19h16"/><path d="m7.5 15 3.2-4 3 2.4L18 8.5"/>',
  evolve: '<path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v5h-5"/><path d="M12 8v4l2.5 1.5"/>',
  atlas: '<path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v18H6.5A2.5 2.5 0 0 1 4 18.5v-13Z"/><path d="M8 3v18M11.5 7.5h5M11.5 11.5h5"/>',
  governance: '<path d="M12 3 4.5 6v5.5c0 4.4 3.1 7.7 7.5 9.5 4.4-1.8 7.5-5.1 7.5-9.5V6L12 3Z"/><path d="m9 12 2 2 4-4"/>',
  search: '<circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 4.5 4.5"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  refresh: '<path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v5h-5"/>',
  file: '<path d="M6 3h8l4 4v14H6V3Z"/><path d="M14 3v5h5M9 12h6M9 16h6"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  alert: '<path d="M12 3 2.8 20h18.4L12 3Z"/><path d="M12 9v4.5M12 17h.01"/>',
  check: '<path d="m5 12 4.5 4.5L19 7"/>',
  x: '<path d="m6 6 12 12M18 6 6 18"/>',
  arrow: '<path d="M5 12h14M14 7l5 5-5 5"/>',
  chevron: '<path d="m9 6 6 6-6 6"/>',
  layers: '<path d="m12 3 9 5-9 5-9-5 9-5Z"/><path d="m3 12 9 5 9-5M3 16l9 5 9-5"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.5.5l2-2A5 5 0 0 0 12.5 4.5l-1 1"/><path d="M14 11a5 5 0 0 0-7.5-.5l-2 2A5 5 0 0 0 11.5 19.5l1-1"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  lock: '<rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
  external: '<path d="M14 4h6v6M20 4l-9 9"/><path d="M19 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  side: '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13"/>',
  play: '<path d="M8 5.5v13l10-6.5-10-6.5Z"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="1"/>',
  target: '<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/>',
  branch: '<circle cx="6" cy="6" r="2"/><circle cx="18" cy="6" r="2"/><circle cx="12" cy="18" r="2"/><path d="M8 6h8M7.5 7.5 11 16M16.5 7.5 13 16"/>',
  dot: '<circle cx="12" cy="12" r="3"/>'
};

export function icon(name, cls = "") {
  const body = ICONS[name] || ICONS.dot;
  return `<svg class="${esc(cls)}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
}

export function $(selector, root = document) {
  return root.querySelector(selector);
}

export function $$(selector, root = document) {
  return [...root.querySelectorAll(selector)];
}

export function on(root, selector, event, handler) {
  if (!root) return () => {};
  const listener = (ev) => {
    const target = ev.target.closest(selector);
    if (target && root.contains(target)) handler(ev, target);
  };
  root.addEventListener(event, listener);
  return () => root.removeEventListener(event, listener);
}

export function clear(node) {
  if (node) node.replaceChildren();
}

export function node(tag, className = "", content = null) {
  const el = document.createElement(tag);
  if (className) el.className = className;
  if (content !== null && content !== undefined) el.textContent = String(content);
  return el;
}

export function toast(message, tone = "ok") {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = message;
  el.className = `toast${tone === "error" ? " error" : ""}`;
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 4800);
}

let activeModal = null;

export function openModal({ title, eyebrow = "", body = "", footer = "", wide = false, onMount = null }) {
  closeModal();
  const root = document.getElementById("modal-root");
  if (!root) return;
  const previous = document.activeElement;
  root.innerHTML = `
    <div class="modal-backdrop" data-close="modal"></div>
    <section class="modal${wide ? " wide" : ""}" role="dialog" aria-modal="true" aria-labelledby="modal-title">
      <header class="modal-head">
        <div class="modal-head-copy">
          ${eyebrow ? `<div class="modal-eyebrow">${esc(eyebrow)}</div>` : ""}
          <h2 class="modal-title" id="modal-title">${esc(title)}</h2>
        </div>
        <button class="icon-btn" type="button" data-close="modal" aria-label="${esc(t("modal.close"))}">${icon("close")}</button>
      </header>
      <div class="modal-body">${body}</div>
      ${footer ? `<footer class="modal-foot">${footer}</footer>` : ""}
    </section>`;
  root.hidden = false;
  document.body.style.overflow = "hidden";
  const keyHandler = (ev) => {
    if (ev.key === "Escape") closeModal();
    if (ev.key !== "Tab") return;
    const focusables = [...root.querySelectorAll("button, input, select, textarea, a[href]")].filter((el) => !el.disabled && el.offsetParent !== null);
    if (!focusables.length) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (ev.shiftKey && document.activeElement === first) { ev.preventDefault(); last.focus(); }
    if (!ev.shiftKey && document.activeElement === last) { ev.preventDefault(); first.focus(); }
  };
  document.addEventListener("keydown", keyHandler);
  const clickHandler = (ev) => {
    if (ev.target.closest("[data-close='modal']")) closeModal();
  };
  root.addEventListener("click", clickHandler);
  activeModal = { root, keyHandler, clickHandler, previous };
  if (onMount) onMount(root);
  const first = root.querySelector("input, select, textarea, button");
  if (first) first.focus();
  return closeModal;
}

export function closeModal() {
  const root = document.getElementById("modal-root");
  if (!root || root.hidden) return;
  root.hidden = true;
  root.innerHTML = "";
  document.body.style.overflow = "";
  if (activeModal) {
    document.removeEventListener("keydown", activeModal.keyHandler);
    if (activeModal.clickHandler) root.removeEventListener("click", activeModal.clickHandler);
    if (activeModal.previous && activeModal.previous.focus) activeModal.previous.focus();
    activeModal = null;
  }
}

export function emptyState({ mark = "dot", title, copy = "", action = "" }) {
  return `<div class="empty-state">
    <div class="empty-mark">${icon(mark)}</div>
    <div class="empty-title">${esc(title)}</div>
    ${copy ? `<p class="empty-copy">${esc(copy)}</p>` : ""}
    ${action ? `<div class="empty-actions">${action}</div>` : ""}
  </div>`;
}

export function badge(status, label = null) {
  const normalized = String(status || "standard").toLowerCase();
  return `<span class="status ${esc(normalized)}">${esc(label || normalized)}</span>`;
}

export function skeleton(lines = 3) {
  return `<div class="panel-body">
    ${Array.from({ length: lines }, (_, i) => `<div class="skeleton skeleton-line${i === lines - 1 ? " short" : ""}"></div>`).join("")}
  </div>`;
}

export function copyText(value) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    return navigator.clipboard.writeText(String(value));
  }
  return Promise.reject(new Error("clipboard unavailable"));
}
