import {
  archiveCheckoutName,
  codeSourceInputs,
  createTaskSheetReducer,
  initialCreateTaskSheetState,
  sshHost,
} from "./create-task-sheet.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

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
