// System calls of the ARTEX API.
import type { LLMCachePolicy, LLMPolicyInput } from "@/lib/types";

import { get, http, post } from "./client";

export const system = {
  previewLLMPolicy: (input: LLMPolicyInput) => post<LLMCachePolicy>("/llm/policy", input),
  // Backend application version (injected via ldflags at release, default "dev").
  // build.commit fills in the source revision for local builds, so the top bar
  // can show `dev (abc1234)` instead of a version that identifies nothing.
  // isolation: result of the startup agent isolation self-test; "degraded" shows a banner on every page.
  health: () =>
    get<{
      ok: boolean;
      service: string;
      version: string;
      build?: {
        version: string;
        commit?: string;
        go_version?: string;
        build_time?: string;
        modified?: boolean;
      };
      latest_version?: string;
      isolation?: { mode: "isolated" | "degraded"; reason?: string };
    }>("/health"),
  targetGatePosture: (signal?: AbortSignal) =>
    http<{
      ungated_unfinished_tasks: number;
      explicit_opt_out_tasks: number;
      turbo_unfinished_tasks?: number; // absent on an older backend; read as 0
      observed_at: string;
    }>("/target-gate/posture", { signal }),
};
