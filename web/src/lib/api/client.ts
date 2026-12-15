// The transport of the ARTEX API client. /api/* is proxied to the Go backend
// (next.config rewrites). It returns the domain types in lib/types. Shapes
// match the backend handlers; a few fields the backend serializes differently
// (e.g. created_at as a unix int) are passed through and formatted at the
// call site. The resource modules import http() and the helpers from here;
// callers import from "@/lib/api".
import { ApiError, apiFetch, errorMessage } from "@/lib/api-fetch";
import { clearSession, readToken } from "@/lib/auth";
import { SSEStream } from "@/lib/sse";
import type { FindingQuery, InterceptApprovalFilter } from "@/lib/types";
import { MOCK } from "@/mocks/enabled";
import { mockHandle } from "@/mocks/handler";

// Combined file data per attachment upload; matches maxChatUpload in internal/interfaces/httpapi/chatupload.go.
export const MAX_CHAT_UPLOAD_BYTES = 512 * 1024 * 1024;

export { ApiError, ForbiddenError } from "@/lib/api-fetch";

export const TARGET_GATE_POSTURE_REFRESH_EVENT = "artex:target-gate-posture-refresh";

function changesTargetGatePosture(method: string | undefined, path: string): boolean {
  if (method === "POST" && path === "/tasks") return true;
  if (method === "PATCH" && /^\/tasks\/[^/]+$/.test(path)) return true;
  if (method === "DELETE" && /^\/tasks\/[^/]+$/.test(path)) return true;
  if (method === "PATCH" && /^\/tasks\/[^/]+\/goals\/[^/]+$/.test(path)) return true;
  if (method === "POST") {
    return (
      /^\/tasks\/[^/]+\/(?:control|goals)$/.test(path) ||
      /^\/tasks\/[^/]+\/intents\/(?:[^/]+\/rerun|rerun-blocked)$/.test(path) ||
      /^\/exploration\/findings\/[^/]+\/deepen$/.test(path)
    );
  }
  return false;
}

export async function http<T>(path: string, init?: RequestInit): Promise<T> {
  if (MOCK) {
    const result = await mockHandle<T>(init?.method ?? "GET", path, init?.body ?? null);
    if (typeof window !== "undefined" && changesTargetGatePosture(init?.method, path)) {
      window.dispatchEvent(new Event(TARGET_GATE_POSTURE_REFRESH_EVENT));
    }
    return result;
  }
  const r = await apiFetch(path, {
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers as Record<string, string> | undefined),
    },
  });
  if (!r.ok) {
    throw new ApiError(await errorMessage(r, `${init?.method ?? "GET"} ${path}: ${r.status}`), r.status);
  }
  // The global posture banner reads the committed state immediately after task
  // changes, including the target-gate switch supplied by the task UI.
  if (typeof window !== "undefined" && changesTargetGatePosture(init?.method, path)) {
    window.dispatchEvent(new Event(TARGET_GATE_POSTURE_REFRESH_EVENT));
  }
  if (r.status === 204) return undefined as T;
  return r.json();
}

// sseUrl builds a URL for Server-Sent Events streams.
//
// Production (static export / Docker): the Go backend serves the web UI *and* the
// SSE streams on the same port, so we default to a same-origin (relative) URL.
// This is what makes reverse-proxy deploys work: a page loaded from
// https://<domain>/ connects to https://<domain>/api/..., which the proxy forwards
// to the backend — no need to expose :8787 publicly. Hardcoding :8787 here used to
// break exactly that (https://<domain>:8787/... is unreachable when only 443 is open).
//
// Dev (next dev): SSE must NOT go through the Next.js `/api` rewrite — that proxy
// buffers the streamed response, so event frames never reach the browser (the
// EventSource opens but receives 0 messages). So in dev only we connect straight
// to the Go backend on :8787, whose CORS is open.
//
// Override either default with NEXT_PUBLIC_SSE_BASE (set it to "" to force same-origin).
// openSSE sends Authorization on both same-origin and direct development streams;
// a reusable session token never becomes part of the URL.
// mockReport returns a canned Markdown report for the demo.
export function mockReport(_task?: string): string {
  return `# ARTEX Penetration Test Report — Acme Corp

## Overview
- Scope: acme.com (incl. www / admin / api / shop / vpn subdomains)
- Confirmed findings: 6 (High 3 · Medium 3 · Low 2)
- Engine mode: exploring

## Key findings
1. **[High] Default admin credentials** admin.acme.com admin/admin123 → full backend takeover.
2. **[High] SQL injection** www.acme.com/search?q= → can read the acme_prod database.
3. **[High] IDOR** api.acme.com/v1/orders?id= → can read other users' orders without authorization (incl. phone numbers/addresses).
4. **[Medium] Reflected XSS**, **exposed .git source**, **login without rate limiting**.

## Recommendations
- Enforce admin password changes + enable MFA and ban default credentials.
- Parameterize search endpoint queries and encode output.
- Add object-level authorization checks to the API (IDOR) and rotate to a strong JWT secret.

> (demo) This report is generated from mock data for UI demonstration only.`;
}

export function sseUrl(path: string): string {
  const base =
    process.env.NEXT_PUBLIC_SSE_BASE ??
    (process.env.NODE_ENV !== "production" && typeof window !== "undefined"
      ? `${window.location.protocol}//${window.location.hostname}:8787`
      : "");
  if (!base) {
    return path;
  }
  return `${base}${path}`;
}

export function openSSE(path: string): SSEStream {
  return new SSEStream(sseUrl(path), readToken, clearSession);
}

export const get = <T>(p: string) => http<T>(p);
export const post = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "POST", body: body ? JSON.stringify(body) : undefined });
export const put = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "PUT", body: body ? JSON.stringify(body) : undefined });
export const patch = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "PATCH", body: body ? JSON.stringify(body) : undefined });
export const del = <T>(p: string, body?: unknown) =>
  http<T>(p, { method: "DELETE", body: body ? JSON.stringify(body) : undefined });

// Go serializes nil slices as JSON null — coerce to [].
export const arr = <T>(x: T[] | null | undefined): T[] => x ?? [];
export const tq = (task?: string, sep: "?" | "&" = "?") => (task ? `${sep}task=${encodeURIComponent(task)}` : "");

// findingFilterParams serializes the findings page filters into a query string. List /
// groups / asset tree / export all share this one copy; add new filters only here (the backend parses only this one too).
export function findingFilterParams(q: Omit<FindingQuery, "page" | "pageSize">): URLSearchParams {
  const p = new URLSearchParams();
  if (q.severity && q.severity !== "all") p.set("severity", q.severity);
  if (q.status && q.status !== "all") p.set("status", q.status);
  if (q.reportState && q.reportState !== "all") p.set("report_state", q.reportState);
  if (q.verificationStatus && q.verificationStatus !== "all") p.set("verification_status", q.verificationStatus);
  if (q.vulnclass && q.vulnclass !== "all") p.set("vulnclass", q.vulnclass);
  if (q.task && q.task !== "all") p.set("task_id", q.task);
  if (q.query?.trim()) p.set("q", q.query.trim());
  if (q.sort) p.set("sort", q.sort);
  if (q.assetScope) p.set("asset_scope", q.assetScope);
  if (q.company) p.set("company", q.company);
  return p;
}

export function interceptPageQuery(page: number, size: number, filter: InterceptApprovalFilter) {
  const query = new URLSearchParams({ page: String(page), size: String(size) });
  if (filter.status) query.set("status", filter.status);
  if (filter.decision_source) query.set("decision_source", filter.decision_source);
  if (filter.decided_by) query.set("decided_by", filter.decided_by);
  return query.toString();
}

// readBodyCapped reads a response body into chunks, or cancels it and returns
// null once it passes maxBytes: a body sent without Content-Length, or a file
// that grew after it was listed, is never loaded whole.
export async function readBodyCapped(r: Response, maxBytes: number): Promise<Uint8Array<ArrayBuffer>[] | null> {
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  if (!r.body) return chunks;
  const reader = r.body.getReader();
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return chunks;
    total += value.byteLength;
    if (total > maxBytes) {
      await reader.cancel();
      return null;
    }
    chunks.push(value);
  }
}

// Task egress view: the allowlist the per-task proxy enforces and the recent decisions read from its
// audit file. Degraded reads stay 200 (empty entries, scope_error), so every field is optional at runtime.
export type TaskEgressEntry = {
  task_id: string;
  ts: string;
  host: string;
  port: number;
  resolved_ip: string;
  protocol: string;
  decision: string;
  bytes: number;
};

export type TaskEgressView = {
  sandbox_mode: string;
  domains: string[] | null;
  cidrs: string[] | null;
  allow_rule_count: number;
  scope_error: string;
  audit_written: boolean;
  audit_size: number;
  audit_mtime: string;
  entries: TaskEgressEntry[] | null;
  entries_truncated: boolean;
};
