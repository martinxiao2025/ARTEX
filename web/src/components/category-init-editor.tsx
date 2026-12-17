"use client";

import { AssetInterceptRulesEditor } from "@/components/asset-intercept-rules-editor";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { PROJECT_RESOURCE_KEYS, PROJECT_RESOURCE_LABELS } from "@/lib/project-resources";
import type { CoverageProfile } from "@/lib/types";

import { type CategoryInitDraft, setResourceFieldRequired, toggleResourceField } from "./_state/category-init";

// A setting the category may leave to the task, preset on, or preset off.
type TriState = "default" | "on" | "off";

function toTriState(value: boolean | null): TriState {
  return value === null ? "default" : value ? "on" : "off";
}

function fromTriState(value: TriState): boolean | null {
  return value === "default" ? null : value === "on";
}

const COVERAGE_PROFILE_LABELS: Record<CoverageProfile, string> = {
  web_api: "Web / API",
  auth_access: "Auth & Access",
  recon_surface: "Recon Surface",
  android_apk: "Android APK",
};

type CategoryInitEditorProps = {
  draft: CategoryInitDraft;
  onChange: (patch: Partial<CategoryInitDraft>) => void;
  // The prefix of the field ids, so that two editors on one page never share one.
  idPrefix: string;
};

// CategoryInitEditor edits what a category presets for the tasks created from it: the text they start from,
// their task-level rules, a few task settings, and the project resources they expect. It edits a draft; the
// caller validates it and sends it.
export function CategoryInitEditor({ draft, onChange, idPrefix }: CategoryInitEditorProps) {
  return (
    <>
      <Field>
        <FieldLabel htmlFor={`${idPrefix}-description`}>{t("Description")}</FieldLabel>
        <Textarea
          id={`${idPrefix}-description`}
          className="min-h-28"
          value={draft.description}
          placeholder={t("Test target and background")}
          onChange={(event) => onChange({ description: event.target.value })}
        />
      </Field>
      <Field>
        <FieldLabel htmlFor={`${idPrefix}-goal`}>{t("Goal")}</FieldLabel>
        <Textarea
          id={`${idPrefix}-goal`}
          className="min-h-28"
          value={draft.goal}
          placeholder={t("Goals the task needs to achieve")}
          onChange={(event) => onChange({ goal: event.target.value })}
        />
        <FieldDescription>
          {t("The description and the goal go together: fill in both, or leave both empty.")}
        </FieldDescription>
      </Field>
      <Field>
        <FieldLabel>{t("Task-level intercept / allow rules")}</FieldLabel>
        <AssetInterceptRulesEditor
          value={draft.interceptRules}
          onChange={(interceptRules) => onChange({ interceptRules })}
        />
        <FieldDescription>
          {t(
            "These task-level rules are prefilled when the category is chosen (intercept/allow, effective only for the new task, never global).",
          )}
        </FieldDescription>
      </Field>
      <Field>
        <FieldLabel>{t("Task defaults")}</FieldLabel>
        <FieldDescription>
          {t(
            "What a task of this category starts with. A setting left as not preset keeps the task's own default; the approval switches are never presets.",
          )}
        </FieldDescription>
        <div className="grid gap-4 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <label htmlFor={`${idPrefix}-mode`} className="font-medium text-sm">
              {t("Task mode")}
            </label>
            <NativeSelect
              id={`${idPrefix}-mode`}
              className="w-full"
              value={draft.coverageMode ? "coverage" : "default"}
              onChange={(event) => onChange({ coverageMode: event.target.value === "coverage" })}
            >
              <NativeSelectOption value="default">{t("Not preset")}</NativeSelectOption>
              <NativeSelectOption value="coverage">
                {t("Coverage (exhaust surface x risk frontier)")}
              </NativeSelectOption>
            </NativeSelect>
          </div>
          {draft.coverageMode && (
            <div className="grid gap-1.5">
              <label htmlFor={`${idPrefix}-profile`} className="font-medium text-sm">
                {t("Coverage profile")}
              </label>
              <NativeSelect
                id={`${idPrefix}-profile`}
                className="w-full"
                value={draft.coverageProfile}
                onChange={(event) => onChange({ coverageProfile: event.target.value as CoverageProfile })}
              >
                {(Object.keys(COVERAGE_PROFILE_LABELS) as CoverageProfile[]).map((profile) => (
                  <NativeSelectOption key={profile} value={profile}>
                    {t(COVERAGE_PROFILE_LABELS[profile])}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          )}
          <div className="grid gap-1.5">
            <label htmlFor={`${idPrefix}-coverage`} className="font-medium text-sm">
              {t("Asset coverage feature")}
            </label>
            <NativeSelect
              id={`${idPrefix}-coverage`}
              className="w-full"
              value={toTriState(draft.coverageEnabled)}
              onChange={(event) => onChange({ coverageEnabled: fromTriState(event.target.value as TriState) })}
            >
              <NativeSelectOption value="default">{t("Not preset")}</NativeSelectOption>
              <NativeSelectOption value="on">{t("Preset: on")}</NativeSelectOption>
              <NativeSelectOption value="off">{t("Preset: off")}</NativeSelectOption>
            </NativeSelect>
          </div>
          <div className="grid gap-1.5">
            <label htmlFor={`${idPrefix}-first-intent`} className="font-medium text-sm">
              {t("Dispatch the first intent directly (description + goal)")}
            </label>
            <NativeSelect
              id={`${idPrefix}-first-intent`}
              className="w-full"
              value={toTriState(draft.seedFirstIntent)}
              onChange={(event) => onChange({ seedFirstIntent: fromTriState(event.target.value as TriState) })}
            >
              <NativeSelectOption value="default">{t("Not preset")}</NativeSelectOption>
              <NativeSelectOption value="on">{t("Preset: on")}</NativeSelectOption>
              <NativeSelectOption value="off">{t("Preset: off")}</NativeSelectOption>
            </NativeSelect>
          </div>
          <div className="grid gap-1.5">
            <label htmlFor={`${idPrefix}-timeout`} className="font-medium text-sm">
              {t("Task timeout (minutes, optional)")}
            </label>
            <Input
              id={`${idPrefix}-timeout`}
              type="number"
              min={0}
              className="w-40"
              placeholder={t("Empty = no limit")}
              value={draft.timeoutMinutes}
              onChange={(event) => onChange({ timeoutMinutes: event.target.value })}
            />
          </div>
        </div>
      </Field>
      <Field>
        <FieldLabel>{t("Project resources")}</FieldLabel>
        <FieldDescription>
          {t(
            "What a task of this category expects its project to carry. A required resource blocks the creation of a task whose project lacks it; the others are prefilled when the project has them.",
          )}
        </FieldDescription>
        <div className="grid gap-2 sm:grid-cols-2">
          {PROJECT_RESOURCE_KEYS.map((key) => {
            const declared = draft.resourceFields.find((field) => field.key === key);
            return (
              <div key={key} className="flex items-center gap-4 text-sm">
                <label htmlFor={`${idPrefix}-resource-${key}`} className="flex items-center gap-2">
                  <Checkbox
                    id={`${idPrefix}-resource-${key}`}
                    checked={declared !== undefined}
                    onCheckedChange={(checked) =>
                      onChange({ resourceFields: toggleResourceField(draft.resourceFields, key, checked === true) })
                    }
                  />
                  {t(PROJECT_RESOURCE_LABELS[key])}
                </label>
                {declared && (
                  <label
                    htmlFor={`${idPrefix}-required-${key}`}
                    className="flex items-center gap-1.5 text-muted-foreground"
                  >
                    <Checkbox
                      id={`${idPrefix}-required-${key}`}
                      checked={declared.required}
                      onCheckedChange={(checked) =>
                        onChange({
                          resourceFields: setResourceFieldRequired(draft.resourceFields, key, checked === true),
                        })
                      }
                    />
                    {t("Required")}
                  </label>
                )}
              </div>
            );
          })}
        </div>
      </Field>
    </>
  );
}
