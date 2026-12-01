let authProvider = () => ({});
let unauthorizedHandler = () => {};

export function configureApi(options = {}) {
  if (options.auth) authProvider = options.auth;
  if (options.unauthorized) unauthorizedHandler = options.unauthorized;
}

export class ApiError extends Error {
  constructor(message, status = 0, data = null) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.data = data;
  }
}

function authHeaders(method) {
  const auth = authProvider();
  const headers = { Accept: "application/json" };
  if (auth.session) {
    if (!["GET", "HEAD", "OPTIONS"].includes(method) && auth.csrf) {
      headers["X-CSRF-Token"] = auth.csrf;
    }
  } else if (auth.token) {
    headers.Authorization = `Bearer ${auth.token}`;
    headers["X-Tenant-ID"] = auth.tenant;
  }
  return headers;
}

export function tenantPath(path) {
  const auth = authProvider();
  const tenant = encodeURIComponent(auth.tenant || "");
  return `/v1/tenants/${tenant}${path.startsWith("/") ? path : `/${path}`}`;
}

export async function raw(path, options = {}) {
  const method = String(options.method || "GET").toUpperCase();
  const headers = authHeaders(method);
  if (options.body !== undefined) headers["Content-Type"] = "application/json";
  let response;
  try {
    response = await fetch(path, {
      method,
      headers,
      credentials: "same-origin",
      body: options.body === undefined ? undefined : JSON.stringify(options.body)
    });
  } catch (error) {
    throw new ApiError("Network unreachable", 0, { cause: String(error) });
  }
  const rawText = await response.text();
  let data = null;
  if (rawText) {
    try { data = JSON.parse(rawText); } catch { data = { raw: rawText }; }
  }
  if (response.status === 401) {
    unauthorizedHandler();
    throw new ApiError("Authentication required", 401, data);
  }
  if (!response.ok) {
    const message = data && (data.error || data.message || data.raw) ? (data.error || data.message || data.raw) : `HTTP ${response.status}`;
    throw new ApiError(String(message), response.status, data);
  }
  return data;
}

export function request(path, options = {}) {
  return raw(tenantPath(path), options);
}

export function get(path, options = {}) {
  return request(path, { ...options, method: "GET" });
}

export function post(path, body, options = {}) {
  return request(path, { ...options, method: "POST", body });
}

export function patch(path, body, options = {}) {
  return request(path, { ...options, method: "PATCH", body });
}

export async function safe(promise) {
  try {
    return { ok: true, data: await promise, error: null, status: 200 };
  } catch (error) {
    return {
      ok: false,
      data: error && error.data ? error.data : null,
      error: error && error.message ? error.message : String(error),
      status: error && error.status ? error.status : 0
    };
  }
}

export async function sessionInfo() {
  return safe(raw("/auth/session", { method: "GET" }));
}

export async function authConfig() {
  return safe(raw("/auth/config", { method: "GET" }));
}
