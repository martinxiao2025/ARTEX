import { missingProjectResources, projectScopeProposals, scopeProposalFor } from "@/lib/project-resources";

import {
  archiveCheckoutName,
  canSaveCategoryDefaults,
  categoryDefaultsPayload,
  categoryFormPatch,
  categoryNeedsOverwriteConfirm,
  codeSourceInputs,
  createTaskFormIsPristine,
  createTaskSheetReducer,
  formTimeoutSeconds,
  initialCreateTaskSheetState,
  scopeEntries,
  sshHost,
} from "./create-task-sheet.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const rule = { action: "block", kind: "domain_suffix", pattern: "example.com", note: "", enabled: true };
const dast = {
  id: 5,
  name: "DAST",
  task_count: 0,
  description: "Test the running application from outside.",
  goal: "Find runtime vulnerabilities.",
  intercept_rules: [rule],
  task_defaults: {
    task_mode: "coverage",
    coverage_profile: "recon_surface",
    timeout_seconds: 5400,
    seed_first_intent: true,
  },
  resource_fields: [{ key: "deploy_urls", required: true }],
  created_at: "",
  updated_at: "",
};
const label = {
  ...dast,
  id: 9,
  name: "Plain label",
  description: "",
  goal: "",
  intercept_rules: [],
  task_defaults: {},
  resource_fields: [],
};

test("choosing a category fills an untouched form with its initialization info", () => {
  assert.equal(createTaskFormIsPristine(initialCreateTaskSheetState.form), true);
  // The coverage feature was switched off beforehand: coverage mode needs it, so the category turns it back on.
  const before = reduce([{ type: "formFieldChanged", patch: { coverageEnabled: false } }]);
  assert.equal(before.form.coverageEnabled, false);

  const s = reduce([{ type: "categoryChosen", category: dast }], before);
  assert.equal(s.form.categoryID, 5);
  assert.equal(s.form.description, dast.description);
  assert.equal(s.form.goal, dast.goal);
  assert.deepEqual(s.form.interceptRules, [rule]);
  assert.equal(s.form.taskMode, "coverage");
  assert.equal(s.form.coverageProfile, "recon_surface");
  assert.equal(s.form.coverageEnabled, true);
  assert.equal(s.form.seedFirstIntent, true);
  assert.equal(s.form.timeoutMin, "90");
  assert.equal(s.pendingCategory, null);
  // turbo and the target gate are the task's own decisions: a category never presets them.
  assert.equal(s.form.turbo, true);
  assert.equal(s.form.targetGateMode, "auto");
});

test("a form that holds something is not overwritten before the operator answers", () => {
  const typed = reduce([{ type: "formFieldChanged", patch: { description: "My own notes" } }]);
  assert.equal(createTaskFormIsPristine(typed.form), false);
  assert.equal(categoryNeedsOverwriteConfirm(typed.form, dast), true);
  // A plain label overwrites nothing, so it never asks.
  assert.equal(categoryNeedsOverwriteConfirm(typed.form, label), false);
  assert.equal(categoryNeedsOverwriteConfirm(initialCreateTaskSheetState.form, dast), false);

  const asked = reduce([{ type: "categoryOverwriteRequested", category: dast }], typed);
  assert.equal(asked.pendingCategory, dast);
  assert.equal(asked.form.description, "My own notes");
  const dismissed = reduce([{ type: "categoryOverwriteDismissed" }], asked);
  assert.equal(dismissed.pendingCategory, null);
  assert.equal(dismissed.form.description, "My own notes");

  // A plain label chosen over a category with info keeps the text: a label overwrites nothing.
  const switched = reduce(
    [{ type: "categoryChosen", category: label }],
    reduce([{ type: "categoryChosen", category: dast }]),
  );
  assert.equal(switched.form.categoryID, 9);
  assert.equal(switched.form.description, dast.description);
  assert.equal(switched.form.taskMode, "coverage");
});

test("a plain category only groups the task; one that leaves a setting out returns the form to its default", () => {
  const withDast = reduce([{ type: "categoryChosen", category: dast }]);
  const partial = {
    ...dast,
    id: 6,
    description: "Another text",
    goal: "Another goal",
    intercept_rules: [],
    task_defaults: {},
  };
  const s = reduce([{ type: "categoryChosen", category: partial }], withDast);
  assert.equal(s.form.description, "Another text");
  assert.equal(s.form.goal, "Another goal");
  assert.deepEqual(s.form.interceptRules, []);
  assert.equal(s.form.taskMode, "goal");
  assert.equal(s.form.coverageProfile, "web_api");
  assert.equal(s.form.coverageEnabled, true);
  assert.equal(s.form.seedFirstIntent, false);
  assert.equal(s.form.timeoutMin, "");
  assert.equal(s.form.categoryID, 6);
});

test("closing the sheet forgets a pending overwrite, and so does a creation", () => {
  const asked = reduce([
    { type: "openChanged", open: true },
    { type: "formFieldChanged", patch: { description: "notes" } },
    { type: "categoryOverwriteRequested", category: dast },
    { type: "openChanged", open: false },
  ]);
  assert.equal(asked.pendingCategory, null);
  const created = reduce([
    { type: "openChanged", open: true },
    { type: "categoryOverwriteRequested", category: dast },
    { type: "taskCreated" },
  ]);
  assert.equal(created.pendingCategory, null);
  assert.deepEqual(created.form, initialCreateTaskSheetState.form);
});

test("the form is saved as its category's defaults without touching what is not the form's", () => {
  const s = reduce([
    { type: "categoryChosen", category: dast },
    {
      type: "formFieldChanged",
      patch: {
        interceptRules: [
          { ...rule, pattern: "  example.org " },
          { ...rule, pattern: "  " },
        ],
      },
    },
  ]);
  assert.equal(canSaveCategoryDefaults(s.form), true);
  const payload = categoryDefaultsPayload(s.form);
  assert.equal(payload.description, dast.description);
  assert.equal(payload.goal, dast.goal);
  assert.deepEqual(payload.intercept_rules, [{ ...rule, pattern: "example.org" }]);
  assert.deepEqual(payload.task_defaults, {
    task_mode: "coverage",
    coverage_profile: "recon_surface",
    seed_first_intent: true,
    timeout_seconds: 5400,
  });
  // The name and the declared project resources are left out of the patch, so the server keeps them.
  assert.equal("name" in payload, false);
  assert.equal("resource_fields" in payload, false);

  // A form left at its own defaults presets nothing but its text.
  const plain = reduce([
    { type: "categoryChosen", category: label },
    { type: "formFieldChanged", patch: { description: "  Text  ", goal: " Goal " } },
  ]);
  assert.deepEqual(categoryDefaultsPayload(plain.form), {
    description: "Text",
    goal: "Goal",
    intercept_rules: [],
    task_defaults: {},
  });
  // The feature switched off is a preset worth keeping: it is not the default.
  assert.deepEqual(
    categoryDefaultsPayload(reduce([{ type: "formFieldChanged", patch: { coverageEnabled: false } }]).form)
      .task_defaults,
    { coverage_enabled: false },
  );
});

test("the defaults of a category need a chosen category and a complete text", () => {
  const s = reduce([
    { type: "categoryChosen", category: label },
    { type: "formFieldChanged", patch: { description: "Text", goal: "Goal" } },
  ]);
  assert.equal(canSaveCategoryDefaults(s.form), true);
  assert.equal(canSaveCategoryDefaults({ ...s.form, goal: "  " }), false);
  assert.equal(canSaveCategoryDefaults({ ...s.form, categoryID: undefined }), false);
});

test("the timeout of the form is sent in whole minutes; one that is not a number is no limit", () => {
  assert.equal(formTimeoutSeconds(""), 0);
  assert.equal(formTimeoutSeconds("90"), 5400);
  assert.equal(formTimeoutSeconds("1.9"), 60);
  assert.equal(formTimeoutSeconds("-5"), 0);
  assert.equal(formTimeoutSeconds("abc"), 0);
  // A category's preset comes back in minutes for the form.
  assert.equal(categoryFormPatch({ ...dast, task_defaults: { timeout_seconds: 7200 } }).timeoutMin, "120");
});

const reduce = (actions, state = initialCreateTaskSheetState) => actions.reduce(createTaskSheetReducer, state);

test("defaults to goal mode with web_api profile, coverage enabled, and turbo enabled", () => {
  assert.equal(initialCreateTaskSheetState.form.taskMode, "goal");
  assert.equal(initialCreateTaskSheetState.form.coverageProfile, "web_api");
  assert.equal(initialCreateTaskSheetState.form.coverageEnabled, true);
  assert.equal(initialCreateTaskSheetState.form.turbo, true);
});

test("switching to coverage mode forces coverageEnabled on; disabling coverage resets mode to goal", () => {
  const s1 = reduce([
    { type: "formFieldChanged", patch: { coverageEnabled: false } },
    { type: "formFieldChanged", patch: { taskMode: "coverage", coverageProfile: "auth_access" } },
  ]);
  assert.equal(s1.form.taskMode, "coverage");
  assert.equal(s1.form.coverageEnabled, true);
  assert.equal(s1.form.coverageProfile, "auth_access");

  const s2 = reduce([{ type: "formFieldChanged", patch: { coverageEnabled: false } }], s1);
  assert.equal(s2.form.coverageEnabled, false);
  assert.equal(s2.form.taskMode, "goal");
});

test("taskCreated resets taskMode, coverageProfile, and turbo to defaults", () => {
  const s = reduce([
    { type: "openChanged", open: true },
    { type: "formFieldChanged", patch: { taskMode: "coverage", coverageProfile: "recon_surface", turbo: false } },
    { type: "taskCreated" },
  ]);
  assert.equal(s.open, false);
  assert.equal(s.form.taskMode, "goal");
  assert.equal(s.form.coverageProfile, "web_api");
  assert.equal(s.form.turbo, true);
});

test("android_apk coverage profile can be selected and resets on taskCreated", () => {
  const selected = reduce([
    { type: "formFieldChanged", patch: { taskMode: "coverage", coverageProfile: "android_apk" } },
  ]);
  assert.equal(selected.form.taskMode, "coverage");
  assert.equal(selected.form.coverageProfile, "android_apk");
  assert.equal(selected.form.coverageEnabled, true);

  const reset = reduce([{ type: "taskCreated" }], selected);
  assert.equal(reset.form.coverageProfile, "web_api");
});

test("code sources are edited in place; archives replace a picked file of the same name and go with a reset", () => {
  const file = (name) => ({ name, size: 10 });
  const s1 = reduce([
    { type: "codeSourceAdded", id: "r1" },
    {
      type: "codeSourceChanged",
      index: 0,
      patch: { url: "git@gitlab.example.com:group/shop.git", credentialId: "3", fullHistory: true },
    },
    { type: "codeArchivesAdded", archives: [{ id: "a", name: "web", file: file("web.zip") }] },
    {
      type: "codeArchivesAdded",
      archives: [
        { id: "b", name: "web", file: file("web.zip") },
        { id: "c", name: "api", file: file("api.tar.gz") },
      ],
    },
    { type: "codeArchiveChanged", id: "b", patch: { name: "frontend" } },
  ]);
  assert.deepEqual(s1.form.codeSources, [
    { id: "r1", url: "git@gitlab.example.com:group/shop.git", ref: "", name: "", credentialId: "3", fullHistory: true },
  ]);
  // "web.zip" was already picked: the new choice replaced it, and "api.tar.gz" joined the list.
  assert.deepEqual(
    s1.form.codeArchives.map((a) => [a.id, a.name]),
    [
      ["b", "frontend"],
      ["c", "api"],
    ],
  );

  const s2 = reduce(
    [
      { type: "codeSourceRemoved", index: 0 },
      { type: "codeArchiveRemoved", id: "c" },
    ],
    s1,
  );
  assert.equal(s2.form.codeSources.length, 0);
  assert.deepEqual(
    s2.form.codeArchives.map((a) => a.id),
    ["b"],
  );

  const s3 = reduce([{ type: "taskCreated" }], s2);
  assert.deepEqual(s3.form.codeArchives, []);
  assert.deepEqual(s3.form.codeSources, []);

  const s4 = reduce([{ type: "gitCredentialsLoaded", gitCredentials: [{ id: 1 }] }]);
  assert.deepEqual(s4.options.gitCredentials, [{ id: 1 }]);
});

test("a creation sends its repositories without default fields, and its archives by file name", () => {
  const sources = [
    {
      id: "a",
      url: " git@gitlab.example.com:group/shop.git ",
      ref: "main",
      name: "",
      credentialId: "4",
      fullHistory: false,
    },
    { id: "b", url: "https://github.com/org/web.git", ref: "", name: "frontend", credentialId: "", fullHistory: true },
    { id: "c", url: "   ", ref: "", name: "", credentialId: "", fullHistory: false }, // an empty row is not sent
  ];
  const archives = [
    { id: "a", name: "web", file: { name: "web.zip" } },
    { id: "b", name: "  ", file: { name: "API.tar.gz" } },
  ];
  // Through JSON, as the request is written: a field left undefined is not sent.
  assert.deepEqual(JSON.parse(JSON.stringify(codeSourceInputs(sources, archives))), [
    { url: "git@gitlab.example.com:group/shop.git", ref: "main", credential_id: 4 },
    { url: "https://github.com/org/web.git", name: "frontend", full_history: true },
    { upload: "web.zip", name: "web" },
    { upload: "API.tar.gz" },
  ]);
});

test("an archive's checkout keeps its name's case without the extension; an SSH remote names its host", () => {
  assert.equal(archiveCheckoutName("Shop.ZIP"), "Shop");
  assert.equal(archiveCheckoutName("shop-backup.tar.gz"), "shop-backup");
  assert.equal(archiveCheckoutName("api_v2-v1.0.0.tgz"), "api_v2-v1.0.0");
  assert.equal(archiveCheckoutName("web.tgz"), "web");
  assert.equal(sshHost("git@gitlab.example.com:group/shop.git"), "gitlab.example.com");
  assert.equal(sshHost("ssh://git@gitlab.example.com:2222/group/shop.git"), "gitlab.example.com");
  assert.equal(sshHost("https://github.com/org/shop.git"), "");
  assert.equal(sshHost(""), "");
});

const billing = {
  id: 7,
  name: "Billing",
  company_id: 3,
  description: "",
  resources: {
    repo_url: "git@gitlab.example.com:acme/billing",
    repo_ref: "main",
    repo_credential_id: 12,
    deploy_urls: ["https://203.0.113.10:8443/", "Billing.Example.invalid/app"],
    prod_urls: ["billing.example.com", "203.0.113.10:8443"],
    package_name: "com.example.billing",
    owner: "",
    contact: "",
  },
};

test("a project address becomes one scope entry: the IP itself, or the host alone", () => {
  assert.deepEqual(scopeProposalFor("https://203.0.113.10:8443/"), { kind: "ip", value: "203.0.113.10" });
  assert.deepEqual(scopeProposalFor("Billing.Example.invalid/app"), {
    kind: "subdomain",
    value: "billing.example.invalid",
  });
  assert.deepEqual(scopeProposalFor("billing.example.com:8080"), { kind: "subdomain", value: "billing.example.com" });
  assert.deepEqual(scopeProposalFor("http://[2001:db8::1]:8080/"), { kind: "ip", value: "2001:db8::1" });
  assert.equal(scopeProposalFor("  "), null);
  assert.equal(scopeProposalFor("http://"), null);
});

test("a project's addresses are proposed as scope: deployment ticked, production unticked", () => {
  assert.deepEqual(projectScopeProposals(billing), [
    { kind: "subdomain", value: "billing.example.com", enabled: false, source: "prod" },
    // Listed as both deployment and production: proposed once, unticked.
    { kind: "ip", value: "203.0.113.10", enabled: false, source: "prod" },
    { kind: "subdomain", value: "billing.example.invalid", enabled: true, source: "deploy" },
    { kind: "app", value: "com.example.billing", enabled: true, source: "package" },
  ]);
  assert.deepEqual(projectScopeProposals(null), []);
  assert.deepEqual(projectScopeProposals(undefined), []);
});

test("choosing a project proposes its scope, brings in its repository and links its company", () => {
  const s = reduce([{ type: "projectChosen", project: billing }]);
  assert.equal(s.form.projectID, 7);
  assert.deepEqual(
    s.form.projectScope.map((proposal) => proposal.enabled),
    [false, false, true, true],
  );
  assert.deepEqual(s.form.codeSources, [
    {
      id: "project-7",
      url: "git@gitlab.example.com:acme/billing",
      ref: "main",
      name: "",
      credentialId: "12",
      fullHistory: false,
      fromProject: true,
    },
  ]);
  assert.deepEqual(s.form.companyIDs, [3]);
  assert.equal(s.form.companyFromProject, 3);
  // A project presets no text, so the form still counts as untouched for a category.
  assert.equal(createTaskFormIsPristine(s.form), true);

  // Only the ticked addresses are sent.
  const ticked = reduce([{ type: "projectScopeToggled", index: 0, enabled: true }], s);
  assert.deepEqual(scopeEntries(ticked.form), [
    { kind: "subdomain", value: "billing.example.com" },
    { kind: "subdomain", value: "billing.example.invalid" },
    { kind: "app", value: "com.example.billing" },
  ]);
});

test("changing the project takes back out what the previous one brought and keeps what the operator added", () => {
  const own = reduce([
    { type: "codeSourceAdded", id: "own" },
    { type: "codeSourceChanged", index: 0, patch: { url: "https://github.com/org/web.git" } },
    { type: "formFieldChanged", patch: { companyIDs: [4] } },
  ]);
  const first = reduce([{ type: "projectChosen", project: billing }], own);
  assert.deepEqual(first.form.companyIDs, [4, 3]);
  // The repository the project brought in is edited: it is the operator's from now on.
  const edited = reduce([{ type: "codeSourceChanged", index: 1, patch: { ref: "release" } }], first);

  const shop = {
    ...billing,
    id: 8,
    name: "Shop",
    company_id: 5,
    resources: {
      ...billing.resources,
      repo_url: "",
      repo_ref: "",
      repo_credential_id: 0,
      deploy_urls: ["shop.example.invalid"],
      prod_urls: [],
      package_name: "",
    },
  };
  const next = reduce([{ type: "projectChosen", project: shop }], edited);
  assert.equal(next.form.projectID, 8);
  assert.deepEqual(next.form.companyIDs, [4, 5]);
  assert.deepEqual(
    next.form.codeSources.map((source) => [source.url, source.ref]),
    [
      ["https://github.com/org/web.git", ""],
      ["git@gitlab.example.com:acme/billing", "release"],
    ],
  );
  assert.deepEqual(next.form.projectScope, [
    { kind: "subdomain", value: "shop.example.invalid", enabled: true, source: "deploy" },
  ]);

  const none = reduce([{ type: "projectChosen", project: null }], next);
  assert.equal(none.form.projectID, undefined);
  assert.deepEqual(none.form.projectScope, []);
  assert.deepEqual(none.form.companyIDs, [4]);
});

test("a company the operator took out is no longer the project's to take back out", () => {
  const removed = reduce([
    { type: "projectChosen", project: billing },
    { type: "formFieldChanged", patch: { companyIDs: [] } },
  ]);
  assert.equal(removed.form.companyFromProject, null);
  // Re-added by hand: it stays when the project changes.
  const readded = reduce([{ type: "formFieldChanged", patch: { companyIDs: [3] } }], removed);
  const standalone = { ...billing, id: 9, company_id: null };
  assert.deepEqual(reduce([{ type: "projectChosen", project: standalone }], readded).form.companyIDs, [3]);
});

test("a category's required resources are read against the chosen project", () => {
  assert.deepEqual(missingProjectResources(dast, undefined), ["deploy_urls"]);
  assert.deepEqual(missingProjectResources(dast, billing), []);
  assert.deepEqual(missingProjectResources(label, undefined), []);
  const bare = { ...billing, resources: { ...billing.resources, deploy_urls: [], prod_urls: [] } };
  const picky = {
    ...dast,
    resource_fields: [
      { key: "deploy_urls", required: true },
      { key: "repo_url", required: true },
      { key: "owner", required: false },
    ],
  };
  assert.deepEqual(missingProjectResources(picky, bare), ["deploy_urls"]);
  assert.deepEqual(missingProjectResources(undefined, bare), []);
});
