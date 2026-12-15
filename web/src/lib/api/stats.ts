// Stats calls of the ARTEX API.
import type { CoverageFrontierReport, CoverageGraphData, FrontierKey, Stats, UsageStats } from "@/lib/types";

import { get, post, tq } from "./client";

export const stats = {
  // ---- stats ----
  stats: (task?: string) => get<Stats>(`/stats${tq(task)}`),
  // Asset test coverage (rough estimate, for reference): share of in-scope assets touched by facts + total/tested per type.
  taskCoverage: (id: string) =>
    get<{
      enabled: boolean; // whether the asset coverage feature is on; when false the other fields are zero values
      scope_rows: number;
      denominator: number;
      tested: number;
      pct: number | null;
      by_type: { type: string; total: number; tested: number }[];
      // coverage ledger (absent when the feature is off): gaps = open items; an unexamined class is never clean
      gaps?: { kind: string; surface?: string; risk_area: string }[];
      completeness?: { complete: boolean; state: string; caveat: string };
      frontier?: CoverageFrontierReport;
    }>(`/tasks/${id}/coverage`),
  // Asset coverage graph: every in-scope asset + root-domain/company nodes used for connection, with tested/in_scope.
  taskCoverageGraph: (id: string) => get<CoverageGraphData>(`/tasks/${id}/coverage-graph`),
  // Active-SLAM coverage frontier (coverage mode): state counts + top uncovered cells.
  taskCoverageFrontier: (id: string, limit = 50) =>
    get<CoverageFrontierReport>(`/tasks/${encodeURIComponent(id)}/coverage/frontier?limit=${limit}`),
  // Operator waiver for open coverage frontier cells (requires a non-empty reason).
  waiveTaskCoverageFrontier: (id: string, cells: FrontierKey[], reason: string) =>
    post<{ waived: number; frontier: CoverageFrontierReport }>(`/tasks/${encodeURIComponent(id)}/coverage/waive`, {
      cells,
      reason,
    }),
  // Global llm_usage aggregate (the dashboard's new token view): totals per profile + daily buckets.
  usageStats: (days = 365) => get<UsageStats>(`/tokens/usage?days=${days}`),
};
