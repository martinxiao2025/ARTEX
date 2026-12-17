import { setSlice } from "@/lib/reducers/slice";
import type { CodeSource } from "@/lib/types";

export type CodeSourcesTabState = {
  /** Null until the first load succeeds. */
  items: CodeSource[] | null;
  /** Last load error; an empty string once a load succeeds. */
  error: string;
};

export type CodeSourcesTabAction = { type: "listLoaded"; items: CodeSource[] } | { type: "failed"; error: string };

export const initialCodeSourcesTabState: CodeSourcesTabState = { items: null, error: "" };

export function codeSourcesTabReducer(state: CodeSourcesTabState, action: CodeSourcesTabAction): CodeSourcesTabState {
  switch (action.type) {
    case "listLoaded":
      // The tab polls; an unchanged list returns the same state object, so React can bail out of the update.
      if (!state.error && JSON.stringify(state.items) === JSON.stringify(action.items)) return state;
      return { ...state, items: action.items, error: "" };
    case "failed":
      return setSlice(state, "error", action.error);
  }
}

/** The states in which the platform is still working on a source. */
export function inProgress(src: CodeSource): boolean {
  return src.status === "pending" || src.status === "fetching";
}

/**
 * canRefetch says whether "Fetch again" applies: a repository always has an upstream to fetch; an
 * archive only while it is not unpacked (its file is still waiting), never once its checkout is in place.
 */
export function canRefetch(src: CodeSource): boolean {
  if (inProgress(src)) return false;
  return src.kind === "git" || src.revisions.length === 0;
}

/** shortCommit is a commit id as the UI shows it. */
export function shortCommit(commit: string): string {
  return commit.length > 8 ? commit.slice(0, 8) : commit;
}

/** revisionName says which code a revision is: a commit on a ref, or the archive it was unpacked from. */
export function revisionName(src: CodeSource, revision: number): string {
  const rev = src.revisions.find((r) => r.revision === revision);
  if (!rev) return "";
  if (src.kind === "upload") return `#${rev.revision}`;
  return `#${rev.revision} · ${shortCommit(rev.commit)}${rev.ref ? ` · ${rev.ref}` : ""}`;
}
