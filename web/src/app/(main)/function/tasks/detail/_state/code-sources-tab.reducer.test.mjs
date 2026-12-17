import {
  canRefetch,
  codeSourcesTabReducer,
  initialCodeSourcesTabState,
  inProgress,
  revisionName,
} from "./code-sources-tab.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const reduce = (actions, state = initialCodeSourcesTabState) => actions.reduce(codeSourcesTabReducer, state);

const commit = "0123456789abcdef0123456789abcdef01234567";

test("an unchanged poll keeps the state object; a failed load keeps the last list", () => {
  const items = [{ id: 1, name: "shop", status: "ready", revisions: [] }];
  const loaded = reduce([{ type: "listLoaded", items }]);
  assert.equal(loaded.items, items);
  assert.equal(
    reduce([{ type: "listLoaded", items: [{ id: 1, name: "shop", status: "ready", revisions: [] }] }], loaded),
    loaded,
  );
  const failed = reduce([{ type: "failed", error: "offline" }], loaded);
  assert.equal(failed.error, "offline");
  assert.equal(failed.items, items);
  // After an error the same list is accepted again: it clears the error.
  const recovered = reduce([{ type: "listLoaded", items }], failed);
  assert.equal(recovered.error, "");
});

test("a repository is always fetched again; an archive only while its file is still waiting", () => {
  const base = { name: "shop", revisions: [] };
  assert.equal(canRefetch({ ...base, id: 1, kind: "git", status: "ready" }), true);
  assert.equal(canRefetch({ ...base, id: 1, kind: "git", status: "failed" }), true);
  assert.equal(canRefetch({ ...base, id: 1, kind: "upload", status: "failed" }), true);
  // Unpacked: its archive is gone, only a new upload replaces the checkout.
  assert.equal(
    canRefetch({ ...base, id: 1, kind: "upload", status: "ready", revisions: [{ id: 1, revision: 1, commit: "" }] }),
    false,
  );
  assert.equal(canRefetch({ ...base, id: 1, kind: "git", status: "fetching" }), false);
  assert.equal(canRefetch({ ...base, id: 1, kind: "git", status: "pending" }), false);
  assert.equal(inProgress({ ...base, id: 1, status: "pending" }), true);
  assert.equal(inProgress({ ...base, id: 1, status: "ready" }), false);
});

test("a revision is named by its commit and ref, or by its number for an upload", () => {
  const revisions = [
    { id: 1, revision: 1, commit, ref: "main" },
    { id: 2, revision: 2, commit, ref: "" },
  ];
  assert.equal(revisionName({ id: 1, kind: "git", name: "shop", revisions }, 1), "#1 · 01234567 · main");
  assert.equal(revisionName({ id: 1, kind: "git", name: "shop", revisions }, 2), "#2 · 01234567");
  assert.equal(revisionName({ id: 1, kind: "upload", name: "web", revisions }, 2), "#2");
  assert.equal(revisionName({ id: 1, kind: "git", name: "shop", revisions }, 3), "");
});
