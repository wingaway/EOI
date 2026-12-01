export function parseRoute(hash = location.hash) {
  const raw = String(hash || "").replace(/^#/, "") || "/overview";
  const [pathPart, queryPart = ""] = raw.split("?");
  const parts = pathPart.split("/").filter(Boolean).map((part) => {
    try { return decodeURIComponent(part); } catch { return part; }
  });
  const query = new URLSearchParams(queryPart);
  if (parts[0] === "case" && parts[1] && parts[2]) {
    return {
      name: "case",
      entityType: parts[1],
      entityId: parts[2],
      lens: parts[3] || "understand",
      workspaceId: query.get("ws") || "",
      raw
    };
  }
  if (parts[0] === "atlas") return { name: "atlas", raw };
  if (parts[0] === "governance") return { name: "governance", raw };
  return { name: "overview", raw };
}

export function caseHash({ entityType, entityId, lens = "understand", workspaceId = "" }) {
  const base = `#/case/${encodeURIComponent(entityType)}/${encodeURIComponent(entityId)}/${encodeURIComponent(lens)}`;
  return workspaceId ? `${base}?ws=${encodeURIComponent(workspaceId)}` : base;
}

export function navigate(hash, { replace = false } = {}) {
  if (!hash) return;
  const target = hash.startsWith("#") ? hash : `#${hash}`;
  if (replace) {
    history.replaceState(null, "", target);
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  } else if (location.hash !== target) {
    location.hash = target;
  }
}

export function startRouter(handler) {
  let last = "";
  const run = () => {
    if (location.hash === last) return;
    last = location.hash;
    handler(parseRoute());
  };
  window.addEventListener("hashchange", run);
  run();
  return () => window.removeEventListener("hashchange", run);
}
