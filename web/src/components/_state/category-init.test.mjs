import {
  categoryHasInit,
  categoryInitDraft,
  categoryInitError,
  categoryInitPayload,
  cleanInterceptRules,
  emptyCategoryInitDraft,
  MAX_CATEGORY_TIMEOUT_MINUTES,
  setResourceFieldRequired,
  timeoutMinutes,
  timeoutSeconds,
  toggleResourceField,
  withCategoryInitPatch,
} from "./category-init.ts";
import assert from "node:assert/strict";
import test from "node:test";

const filled = {
  description: "Description",
  goal: "Goal",
  intercept_rules: [{ action: "block", kind: "domain_suffix", pattern: "example.com", note: "", enabled: true }],
  task_defaults: {
    task_mode: "coverage",
    coverage_profile: "auth_access",
    coverage_enabled: false,
    seed_first_intent: true,
    timeout_seconds: 5400,
  },
  resource_fields: [
    { key: "deploy_urls", required: true },
    { key: "prod_urls", required: false },
  ],
};

test("a category's info round-trips through the editor's draft and the API payload", () => {
  const draft = categoryInitDraft(filled);
  assert.equal(draft.description, "Description");
  // The payload is what the form sends: trimmed text, as the server stores it.
  assert.equal(categoryInitPayload({ ...draft, description: "  Description  " }).description, "Description");
  assert.equal(draft.coverageMode, true);
  assert.equal(draft.coverageProfile, "auth_access");
  // A coverage mode with the feature off is contradictory as a preset; the draft keeps what is stored, and
  // only an edit makes it consistent.
  assert.equal(draft.coverageEnabled, false);
  assert.equal(draft.seedFirstIntent, true);
  assert.equal(draft.timeoutMinutes, "90");
  assert.deepEqual(categoryInitPayload(draft), filled);
});

test("a category written by hand with task_mode goal reads as no mode preset, which means the same", () => {
  const draft = categoryInitDraft({ ...filled, task_defaults: { task_mode: "goal" } });
  assert.equal(draft.coverageMode, false);
  assert.deepEqual(categoryInitPayload(draft).task_defaults, {});
});

test("an empty draft sends empty values, the shape the server stores for a plain label", () => {
  assert.deepEqual(categoryInitPayload(emptyCategoryInitDraft()), {
    description: "",
    goal: "",
    intercept_rules: [],
    task_defaults: {},
    resource_fields: [],
  });
});

test("only one of description and goal keeps a draft from being saved; so does a timeout that is not whole minutes", () => {
  const draft = emptyCategoryInitDraft();
  assert.equal(categoryInitError(draft), null);
  assert.equal(categoryInitError({ ...draft, description: "x" }), "textPair");
  assert.equal(categoryInitError({ ...draft, goal: "x" }), "textPair");
  assert.equal(categoryInitError({ ...draft, description: "x", goal: "y" }), null);
  assert.equal(categoryInitError({ ...draft, timeoutMinutes: "30" }), null);
  assert.equal(categoryInitError({ ...draft, timeoutMinutes: "1.5" }), "timeout");
  assert.equal(categoryInitError({ ...draft, timeoutMinutes: "-5" }), "timeout");
  assert.equal(categoryInitError({ ...draft, timeoutMinutes: String(MAX_CATEGORY_TIMEOUT_MINUTES + 1) }), "timeout");
  // A timeout of zero minutes is no timeout at all, which is allowed.
  assert.equal(categoryInitError({ ...draft, timeoutMinutes: "0" }), null);
  assert.equal(categoryInitPayload({ ...draft, timeoutMinutes: "0" }).task_defaults.timeout_seconds, undefined);
});

test("coverage mode and the coverage feature stay consistent across edits", () => {
  const off = { ...emptyCategoryInitDraft(), coverageEnabled: false };
  const on = withCategoryInitPatch(off, { coverageMode: true });
  assert.equal(on.coverageMode, true);
  assert.equal(on.coverageEnabled, null);
  const explicit = withCategoryInitPatch(off, { coverageMode: true, coverageEnabled: true });
  assert.equal(explicit.coverageEnabled, true);
  const disabled = withCategoryInitPatch(
    { ...emptyCategoryInitDraft(), coverageMode: true },
    { coverageEnabled: false },
  );
  assert.equal(disabled.coverageMode, false);
  assert.equal(disabled.coverageEnabled, false);
});

test("a declared project resource takes its place in the catalog's order, and can be made required", () => {
  let fields = emptyCategoryInitDraft().resourceFields;
  fields = toggleResourceField(fields, "deploy_urls", true);
  fields = toggleResourceField(fields, "repo_url", true);
  assert.deepEqual(
    fields.map((field) => field.key),
    ["repo_url", "deploy_urls"],
  );
  fields = setResourceFieldRequired(fields, "deploy_urls", true);
  assert.deepEqual(fields, [
    { key: "repo_url", required: false },
    { key: "deploy_urls", required: true },
  ]);
  fields = toggleResourceField(fields, "repo_url", false);
  assert.deepEqual(fields, [{ key: "deploy_urls", required: true }]);
  // Declaring a resource that is already declared leaves it as it is.
  assert.deepEqual(toggleResourceField(fields, "deploy_urls", true), [{ key: "deploy_urls", required: true }]);
});

test("rules are sent with trimmed patterns and without the rows that have none", () => {
  assert.deepEqual(
    cleanInterceptRules([
      { action: "block", kind: "domain_suffix", pattern: "  example.com ", note: "", enabled: true },
      { action: "allow", kind: "cidr", pattern: "   ", note: "", enabled: true },
    ]),
    [{ action: "block", kind: "domain_suffix", pattern: "example.com", note: "", enabled: true }],
  );
});

test("a category that only groups tasks has no initialization info", () => {
  assert.equal(
    categoryHasInit({ description: "", goal: "", intercept_rules: [], task_defaults: {}, resource_fields: [] }),
    false,
  );
  assert.equal(
    categoryHasInit({
      description: "",
      goal: "",
      intercept_rules: [],
      task_defaults: {},
      resource_fields: [{ key: "repo_url", required: true }],
    }),
    true,
  );
  assert.equal(categoryHasInit({ ...filled, resource_fields: [] }), true);
});

test("a preset timeout is shown in whole minutes and read back as seconds", () => {
  assert.equal(timeoutMinutes(undefined), "");
  assert.equal(timeoutMinutes(0), "");
  assert.equal(timeoutMinutes(3600), "60");
  assert.equal(timeoutMinutes(3661), "61");
  assert.equal(timeoutMinutes(30), "1");
  assert.equal(timeoutSeconds(""), 0);
  assert.equal(timeoutSeconds(" 90 "), 5400);
  assert.equal(timeoutSeconds("abc"), null);
  assert.equal(timeoutSeconds("1e3"), null);
});
