// Settings calls of the ARTEX API.
import type { Settings } from "@/lib/types";

import { get, patch, post, put } from "./client";

export const settings = {
  // ---- app settings (runtime toggles) ----
  dnslogSettings: () =>
    get<{ enabled: boolean; server: string; domain: string; token_set: boolean }>(`/settings/dnslog`),
  setDNSLogSettings: (value: { enabled: boolean; server: string; domain: string; token?: string }) =>
    put<{ enabled: boolean; server: string; domain: string; token_set: boolean }>(`/settings/dnslog`, value),
  testDNSLog: () => post<{ ok: boolean }>(`/settings/dnslog/test`, {}),
  ssrfVerification: () => get<{ url: string }>(`/settings/ssrf-verification`),
  setSSRFVerification: (url: string) => put<{ url: string }>(`/settings/ssrf-verification`, { url }),
  settings: () => get<Settings>(`/settings`),
  setSettings: (patch: Partial<Settings>) => put<Settings>(`/settings`, patch),
  noiseStatus: () => get<import("@/lib/types").NoiseStatus>(`/settings/noise`),
  // Run a real "test" search with the given (or saved) config to verify it works.
  testWebSearch: (patch: {
    web_search_backend?: string;
    web_search_proxy?: string;
    brave_search_api_key?: string;
    tavily_search_api_key?: string;
    keenable_search_api_key?: string;
  }) => post<{ ok: boolean; error?: string; count?: number; backend?: string }>(`/settings/web-search/test`, patch),
  // Fetch a public endpoint through the given (or, when masked, the saved) global proxy. Saves nothing.
  testGlobalProxy: (global_proxy: string) =>
    post<{ ok: boolean; error?: string; latency_ms?: number; ip?: string }>(`/settings/global-proxy/test`, {
      global_proxy,
    }),
};
