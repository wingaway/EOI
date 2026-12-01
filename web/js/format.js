import { getLang } from "./i18n.js";

export function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll("\"", "&quot;")
    .replaceAll("'", "&#39;");
}

export function attr(value) {
  return esc(value).replaceAll("`", "&#96;");
}

export function text(value, fallback = "—") {
  if (value === null || value === undefined || value === "") return fallback;
  if (typeof value === "object") {
    try { return JSON.stringify(value); } catch { return String(value); }
  }
  return String(value);
}

export function short(value, length = 8) {
  const raw = String(value ?? "");
  if (!raw) return "—";
  return raw.length > length ? `${raw.slice(0, length)}…` : raw;
}

export function digest(value, length = 12) {
  return short(value, length);
}

export function asOf(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat(getLang() === "zh" ? "zh-CN" : "en-GB", {
    year: "numeric", month: "short", day: "2-digit",
    hour: "2-digit", minute: "2-digit"
  }).format(date);
}

export function fmtDate(value, withTime = false) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return new Intl.DateTimeFormat(getLang() === "zh" ? "zh-CN" : "en-GB", {
    year: "numeric", month: "short", day: "2-digit",
    ...(withTime ? { hour: "2-digit", minute: "2-digit" } : {})
  }).format(date);
}

export function fmtNumber(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return text(value);
  return new Intl.NumberFormat(getLang() === "zh" ? "zh-CN" : "en-GB", {
    maximumFractionDigits: 2
  }).format(number);
}

export function pct(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return "—";
  return `${Math.round(number)}%`;
}

export function clamp(value, min, max) {
  return Math.max(min, Math.min(max, Number(value) || 0));
}

export function humanize(value) {
  const raw = String(value ?? "").replaceAll("_", " ").replaceAll("-", " ").trim();
  if (!raw) return "—";
  return raw.charAt(0).toUpperCase() + raw.slice(1);
}

export function toArray(value) {
  return Array.isArray(value) ? value : [];
}

export function unique(values) {
  return [...new Set(values.filter(Boolean))];
}

export function sum(values) {
  return values.reduce((total, value) => total + (Number(value) || 0), 0);
}

export function groupBy(values, keyFn) {
  const out = new Map();
  for (const value of values) {
    const key = keyFn(value);
    if (!out.has(key)) out.set(key, []);
    out.get(key).push(value);
  }
  return out;
}

export function sortBy(values, keyFn, direction = "asc") {
  const sign = direction === "desc" ? -1 : 1;
  return [...values].sort((a, b) => {
    const av = keyFn(a);
    const bv = keyFn(b);
    if (av === bv) return 0;
    return av < bv ? -sign : sign;
  });
}

export function toneForStatus(value) {
  const status = String(value || "").toLowerCase();
  if (["succeeded", "completed", "verified", "approved", "active", "published", "granted", "done", "confirmed"].includes(status)) return "good";
  if (["failed", "rejected", "blocked", "cancelled", "error", "retired"].includes(status)) return "bad";
  if (["running", "waiting", "pending", "draft", "proposed", "requested", "canary", "suspended"].includes(status)) return "warn";
  return "";
}

export function isTerminal(value) {
  return ["succeeded", "failed", "cancelled", "rejected", "retired", "verified"].includes(String(value || "").toLowerCase());
}

export function initials(value) {
  const raw = String(value ?? "").trim();
  if (!raw) return "EOI";
  const parts = raw.split(/[\s._/-]+/).filter(Boolean);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
}

export function titleCase(value) {
  return String(value ?? "").replace(/\b\w/g, (char) => char.toUpperCase());
}

export function duration(value) {
  const seconds = Number(value);
  if (!Number.isFinite(seconds) || seconds < 0) return "—";
  if (seconds < 60) return `${Math.round(seconds)}s`;
  if (seconds < 3600) return `${Math.round(seconds / 60)}m`;
  return `${(seconds / 3600).toFixed(1)}h`;
}
