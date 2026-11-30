// Local load and pagination check. Usage:
// node scripts/load_test.mjs [baseURL] [requests] [concurrency]
const baseURL = process.argv[2] || "http://127.0.0.1:18100";
const total = Number(process.argv[3] || 600);
const concurrency = Number(process.argv[4] || 24);
const token = process.env.EOI_TOKEN || "config-test-token-0123456789abcdef";
const outFile = new URL("../artifacts/load_test.json", import.meta.url);

const headers = (tenant) => ({
  Authorization: `Bearer ${token}`,
  "X-Tenant-ID": tenant,
  Accept: "application/json",
});

async function get(path, tenant) {
  const started = performance.now();
  const response = await fetch(`${baseURL}${path}`, { headers: headers(tenant) });
  const body = await response.text();
  return { status: response.status, ms: performance.now() - started, body, path };
}

async function getWithRetry(path, tenant) {
  for (let attempt = 0; attempt < 8; attempt++) {
    const response = await get(path, tenant);
    if (response.status !== 429) return response;
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  return get(path, tenant);
}

async function paginate(tenant, entityType, pageSize) {
  let token = "";
  const ids = [];
  for (let page = 0; page < 20; page++) {
    const suffix = `&paged=1&limit=${pageSize}${token ? `&page_token=${encodeURIComponent(token)}` : ""}`;
    const response = await getWithRetry(`/v1/tenants/${tenant}/entities?entity_type=${entityType}${suffix}`, tenant);
    if (response.status !== 200) throw new Error(`page ${page} status ${response.status}: ${response.body}`);
    const data = JSON.parse(response.body);
    for (const entity of data.entities || []) ids.push(entity.id);
    token = data.next_page_token || "";
    if (!token) break;
  }
  return ids;
}

const paths = [
  { tenant: "demo", path: "/v1/tenants/demo/workspaces/manager/schema" },
  { tenant: "demo", path: "/v1/tenants/demo/entities?entity_type=SalesOrder&limit=10" },
  { tenant: "clinic", path: "/v1/tenants/clinic/workspaces/clinic-ops/schema" },
  { tenant: "clinic", path: "/v1/tenants/clinic/entities?entity_type=ClinicVisit&limit=5" },
];

const results = [];
let next = 0;
async function worker() {
  while (true) {
    const index = next++;
    if (index >= total) return;
    const item = paths[index % paths.length];
    try {
      results.push(await get(item.path, item.tenant));
    } catch (error) {
      results.push({ status: 0, ms: 0, path: item.path, error: String(error) });
    }
  }
}

const started = performance.now();
await Promise.all(Array.from({ length: concurrency }, worker));
const wallMs = performance.now() - started;
const sorted = results.map((r) => r.ms).sort((a, b) => a - b);
const pct = (p) => sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * p))] || 0;
const rateLimited = results.filter((r) => r.status === 429);
const failures = results.filter((r) => r.status === 0 || (r.status >= 400 && r.status !== 429));
const latencies = { p50_ms: Math.round(pct(0.5)), p95_ms: Math.round(pct(0.95)), p99_ms: Math.round(pct(0.99)), max_ms: Math.round(sorted.at(-1) || 0) };

const clinicPages = await paginate("clinic", "ClinicVisit", 5);
const teamPages = await paginate("demo", "TeamTask", 2);
const pagingOk = clinicPages.length === 20 && new Set(clinicPages).size === 20 && teamPages.length === 3 && new Set(teamPages).size === 3;

const report = {
  base_url: baseURL,
  requests: total,
  concurrency,
  wall_ms: Math.round(wallMs),
  requests_per_second: Math.round((total / wallMs) * 10000) / 10,
  failures: failures.length,
  rate_limited: rateLimited.length,
  failure_samples: failures.slice(0, 3).map((r) => ({ status: r.status, path: r.path, error: r.error })),
  latencies,
  paging: { clinic_visits: clinicPages.length, clinic_unique: new Set(clinicPages).size, team_tasks: teamPages.length, team_unique: new Set(teamPages).size, ok: pagingOk },
  ok: failures.length === 0 && pagingOk && latencies.p95_ms < 750,
};
await import("node:fs/promises").then((fs) => fs.writeFile(outFile, JSON.stringify(report, null, 2)));
console.log(JSON.stringify(report, null, 2));
if (!report.ok) process.exit(1);
