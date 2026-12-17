import {
  categoryForm,
  categoryPayload,
  filterCategories,
  initialTaskCategoriesPageState,
  taskCategoriesPageReducer,
} from "./task-categories-page.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const reduce = (actions, state = initialTaskCategoriesPageState) => actions.reduce(taskCategoriesPageReducer, state);

const stored = {
  id: 7,
  name: "API security testing",
  task_count: 2,
  description: "Test the API's authentication and object-level authorization.",
  goal: "Confirm whether IDOR and BOLA exist.",
  intercept_rules: [{ action: "block", kind: "domain_suffix", pattern: "example.com", note: "", enabled: true }],
  task_defaults: { task_mode: "coverage", coverage_profile: "web_api", timeout_seconds: 7200 },
  resource_fields: [{ key: "deploy_urls", required: true }],
  created_at: "2026-12-01T00:00:00Z",
  updated_at: "2026-12-02T00:00:00Z",
};

test("the dialog opens empty for a new category, and the form is sent with a trimmed name and empty info", () => {
  const s = reduce([{ type: "dialogOpened" }]);
  assert.equal(s.dialog.open, true);
  assert.equal(s.dialog.editingId, null);
  assert.deepEqual(s.form, { name: "", init: categoryForm().init });
  assert.deepEqual(categoryPayload(s.form), {
    name: "",
    description: "",
    goal: "",
    intercept_rules: [],
    task_defaults: {},
    resource_fields: [],
  });
});

test("opening a stored category fills its name and a draft of its info, which is sent back as it was stored", () => {
  const s = reduce([{ type: "dialogOpened", category: stored }]);
  assert.equal(s.dialog.editingId, 7);
  assert.equal(s.form.name, "API security testing");
  assert.equal(s.form.init.coverageMode, true);
  assert.equal(s.form.init.timeoutMinutes, "120");
  // Editing sends every key, so the server replaces the stored info with the form.
  assert.deepEqual(categoryPayload(s.form), {
    name: "API security testing",
    description: stored.description,
    goal: stored.goal,
    intercept_rules: stored.intercept_rules,
    task_defaults: stored.task_defaults,
    resource_fields: stored.resource_fields,
  });
});

test("a form edit changes only what it names, and a changed draft is what the payload carries", () => {
  const s = reduce([
    { type: "dialogOpened", category: stored },
    { type: "formChanged", patch: { name: "  Renamed  " } },
    {
      type: "formChanged",
      patch: { init: { ...categoryForm(stored).init, description: "New text", timeoutMinutes: "" } },
    },
  ]);
  assert.equal(s.form.name, "  Renamed  ");
  assert.equal(s.form.init.goal, stored.goal);
  const payload = categoryPayload(s.form);
  assert.equal(payload.name, "Renamed");
  assert.equal(payload.description, "New text");
  assert.deepEqual(payload.task_defaults, { task_mode: "coverage", coverage_profile: "web_api" });
});

test("closing the dialog forgets which category was edited; closing a closed dialog changes nothing", () => {
  const open = reduce([{ type: "dialogOpened", category: stored }]);
  const closed = reduce([{ type: "dialogClosed" }], open);
  assert.equal(closed.dialog.open, false);
  assert.equal(closed.dialog.editingId, null);
  assert.equal(reduce([{ type: "dialogClosed" }], closed), closed);
});

test("the search matches the name, the description and the goal, whatever the case", () => {
  const other = { ...stored, id: 8, name: "Plain label", description: "", goal: "" };
  const all = [stored, other];
  assert.equal(filterCategories(all, ""), all);
  assert.equal(filterCategories(all, "   "), all);
  assert.deepEqual(filterCategories(all, "api sec"), [stored]);
  assert.deepEqual(filterCategories(all, "IDor"), [stored]);
  assert.deepEqual(filterCategories(all, "authorization"), [stored]);
  assert.deepEqual(filterCategories(all, "label"), [other]);
  assert.deepEqual(filterCategories(all, "nothing"), []);
  const searched = reduce([{ type: "searchChanged", search: "api" }]);
  assert.equal(searched.search, "api");
  assert.equal(reduce([{ type: "searchChanged", search: "api" }], searched), searched);
});
