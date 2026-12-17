import { PROJECT_RESOURCE_KEYS } from "@/lib/project-resources";
import type {
  AssetInterceptRuleInput,
  CoverageProfile,
  ProjectResourceKey,
  TaskCategory,
  TaskCategoryDefaults,
  TaskCategoryPatch,
  TaskCategoryResourceField,
} from "@/lib/types";

// One year in minutes, the longest task timeout a category may preset; the server refuses more.
export const MAX_CATEGORY_TIMEOUT_MINUTES = 365 * 24 * 60;

// The initialization info of a category, as the API returns it.
export type CategoryInfo = Pick<
  TaskCategory,
  "description" | "goal" | "intercept_rules" | "task_defaults" | "resource_fields"
>;

// The initialization info of a category as a form holds it. A setting the category leaves to the task is
// null or "" here, so it can be told from a preset that is off or empty.
export type CategoryInitDraft = {
  description: string;
  goal: string;
  interceptRules: AssetInterceptRuleInput[];
  // Coverage mode exhausts a surface x risk frontier; without it a task stops once its goals are proven.
  coverageMode: boolean;
  coverageProfile: CoverageProfile;
  coverageEnabled: boolean | null;
  seedFirstIntent: boolean | null;
  // Minutes as typed; "" presets no timeout.
  timeoutMinutes: string;
  resourceFields: TaskCategoryResourceField[];
};

// What a category write sends for its initialization info. The name is the caller's: a category can be
// renamed without its info being written again.
export type CategoryInitPayload = Pick<
  TaskCategoryPatch,
  "description" | "goal" | "intercept_rules" | "task_defaults" | "resource_fields"
>;

// Why a draft cannot be saved; the caller words the message.
export type CategoryInitError = "textPair" | "timeout";

export const emptyCategoryInitDraft = (): CategoryInitDraft => ({
  description: "",
  goal: "",
  interceptRules: [],
  coverageMode: false,
  coverageProfile: "web_api",
  coverageEnabled: null,
  seedFirstIntent: null,
  timeoutMinutes: "",
  resourceFields: [],
});

/** categoryHasInit reports a category that is more than a grouping label. */
export function categoryHasInit(category: CategoryInfo): boolean {
  return (
    (category.description ?? "").trim() !== "" ||
    (category.goal ?? "").trim() !== "" ||
    (category.intercept_rules ?? []).length > 0 ||
    (category.resource_fields ?? []).length > 0 ||
    Object.keys(category.task_defaults ?? {}).length > 0
  );
}

/** timeoutMinutes renders a preset timeout for a form: whole minutes, the nearest one when the seconds are not. */
export function timeoutMinutes(seconds: number | undefined): string {
  return seconds ? String(Math.max(1, Math.round(seconds / 60))) : "";
}

/**
 * timeoutSeconds reads a form's minutes: 0 when nothing is preset, null when the text is not a whole number
 * of minutes within the limit.
 */
export function timeoutSeconds(minutes: string): number | null {
  const trimmed = minutes.trim();
  if (trimmed === "") return 0;
  if (!/^\d+$/.test(trimmed)) return null;
  const value = Number(trimmed);
  return Number.isSafeInteger(value) && value <= MAX_CATEGORY_TIMEOUT_MINUTES ? value * 60 : null;
}

/** cleanInterceptRules is what is sent for rules typed into a form: patterns trimmed, rows without one dropped. */
export function cleanInterceptRules(rules: AssetInterceptRuleInput[]): AssetInterceptRuleInput[] {
  return rules.map((rule) => ({ ...rule, pattern: rule.pattern.trim() })).filter((rule) => rule.pattern !== "");
}

/** categoryInitDraft is the editor's draft of a category's initialization info. */
export function categoryInitDraft(category: CategoryInfo): CategoryInitDraft {
  const defaults: TaskCategoryDefaults = category.task_defaults ?? {};
  return {
    description: category.description ?? "",
    goal: category.goal ?? "",
    interceptRules: (category.intercept_rules ?? []).map((rule) => ({ ...rule })),
    coverageMode: defaults.task_mode === "coverage",
    coverageProfile: defaults.coverage_profile ?? "web_api",
    coverageEnabled: defaults.coverage_enabled ?? null,
    seedFirstIntent: defaults.seed_first_intent ?? null,
    timeoutMinutes: timeoutMinutes(defaults.timeout_seconds),
    resourceFields: inCatalogOrder(category.resource_fields ?? []),
  };
}

/**
 * withCategoryInitPatch applies one edit, keeping the settings consistent the way the create-task form does:
 * coverage mode needs the coverage feature, so it never presets the feature off.
 */
export function withCategoryInitPatch(draft: CategoryInitDraft, patch: Partial<CategoryInitDraft>): CategoryInitDraft {
  const next = { ...draft, ...patch };
  if (patch.coverageMode === true && next.coverageEnabled === false) next.coverageEnabled = null;
  if (patch.coverageEnabled === false) next.coverageMode = false;
  return next;
}

/** categoryInitPayload is the initialization info as the API takes it; what is left to the task is omitted. */
export function categoryInitPayload(draft: CategoryInitDraft): CategoryInitPayload {
  const seconds = timeoutSeconds(draft.timeoutMinutes) ?? 0;
  return {
    description: draft.description.trim(),
    goal: draft.goal.trim(),
    intercept_rules: cleanInterceptRules(draft.interceptRules),
    task_defaults: {
      ...(draft.coverageMode ? { task_mode: "coverage", coverage_profile: draft.coverageProfile } : {}),
      ...(draft.coverageEnabled === null ? {} : { coverage_enabled: draft.coverageEnabled }),
      ...(draft.seedFirstIntent === null ? {} : { seed_first_intent: draft.seedFirstIntent }),
      ...(seconds > 0 ? { timeout_seconds: seconds } : {}),
    },
    resource_fields: inCatalogOrder(draft.resourceFields).map((field) => ({
      key: field.key,
      required: field.required,
    })),
  };
}

/** categoryInitError reports what keeps a draft from being saved, or null. */
export function categoryInitError(draft: CategoryInitDraft): CategoryInitError | null {
  if ((draft.description.trim() !== "") !== (draft.goal.trim() !== "")) return "textPair";
  if (timeoutSeconds(draft.timeoutMinutes) === null) return "timeout";
  return null;
}

/**
 * toggleResourceField declares or drops one project resource. A declared resource takes its place in the
 * catalog's order whatever the order of the clicks.
 */
export function toggleResourceField(
  fields: TaskCategoryResourceField[],
  key: ProjectResourceKey,
  declared: boolean,
): TaskCategoryResourceField[] {
  if (!declared) return inCatalogOrder(fields.filter((field) => field.key !== key));
  if (fields.some((field) => field.key === key)) return fields;
  return inCatalogOrder([...fields, { key, required: false }]);
}

/** setResourceFieldRequired marks a declared resource as one a task cannot be created without. */
export function setResourceFieldRequired(
  fields: TaskCategoryResourceField[],
  key: ProjectResourceKey,
  required: boolean,
): TaskCategoryResourceField[] {
  return fields.map((field) => (field.key === key ? { ...field, required } : field));
}

function inCatalogOrder(fields: TaskCategoryResourceField[]): TaskCategoryResourceField[] {
  return [...fields].sort((a, b) => PROJECT_RESOURCE_KEYS.indexOf(a.key) - PROJECT_RESOURCE_KEYS.indexOf(b.key));
}
