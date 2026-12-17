"use client";

import * as React from "react";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PencilIcon, PlusIcon, SearchIcon, TrashIcon } from "lucide-react";
import { toast } from "sonner";

import { categoryInitError, withCategoryInitPatch } from "@/components/_state/category-init";
import { CategoryInitEditor } from "@/components/category-init-editor";
import { ReadErrorNotice } from "@/components/read-error-notice";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { formatShortDateTime } from "@/lib/format";
import { PROJECT_RESOURCE_LABELS } from "@/lib/project-resources";
import { queryKeys } from "@/lib/query/keys";
import type { CoverageProfile, TaskCategory } from "@/lib/types";

import {
  categoryPayload,
  filterCategories,
  initialTaskCategoriesPageState,
  taskCategoriesPageReducer,
} from "./_state/task-categories-page.reducer";

const COVERAGE_PROFILE_LABELS: Record<CoverageProfile, string> = {
  web_api: "Web / API",
  auth_access: "Auth & Access",
  recon_surface: "Recon Surface",
  android_apk: "Android APK",
};

/** defaultsSummary names the settings a category presets; "" when it presets none. */
function defaultsSummary(category: TaskCategory): string {
  const defaults = category.task_defaults ?? {};
  const parts: string[] = [];
  if (defaults.task_mode === "coverage") {
    parts.push(`${t("Coverage")} · ${t(COVERAGE_PROFILE_LABELS[defaults.coverage_profile ?? "web_api"])}`);
  }
  if (defaults.coverage_enabled === false) parts.push(t("Coverage off"));
  if (defaults.seed_first_intent === true) parts.push(t("First intent"));
  if (defaults.timeout_seconds) {
    parts.push(t("{minutes} min", { minutes: Math.round(defaults.timeout_seconds / 60) }));
  }
  return parts.join(" · ");
}

function CategoriesTable({
  categories,
  onEdit,
  onDelete,
}: {
  categories: TaskCategory[];
  onEdit: (category: TaskCategory) => void;
  onDelete: (category: TaskCategory) => void;
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("Name")}</TableHead>
          <TableHead>{t("Tasks")}</TableHead>
          <TableHead>{t("Task defaults")}</TableHead>
          <TableHead>{t("Rules")}</TableHead>
          <TableHead>{t("Project resources")}</TableHead>
          <TableHead>{t("Updated")}</TableHead>
          {/* Sticky, as on the projects page: the row actions stay reachable when the table scrolls. */}
          <TableHead className="sticky right-0 z-10 bg-card text-right shadow-[-1px_0_0_0_hsl(var(--border))]" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {categories.map((category) => {
          const defaults = defaultsSummary(category);
          const rules = category.intercept_rules ?? [];
          const resources = category.resource_fields ?? [];
          return (
            <TableRow key={category.id} className="group">
              <TableCell className="max-w-64">
                <div className="truncate font-medium" title={category.name}>
                  {category.name}
                </div>
                {category.description && (
                  <div className="truncate text-muted-foreground text-xs" title={category.description}>
                    {category.description}
                  </div>
                )}
              </TableCell>
              <TableCell className="text-xs">{category.task_count}</TableCell>
              <TableCell className="max-w-56 text-xs">
                {defaults ? (
                  <div className="truncate" title={defaults}>
                    {defaults}
                  </div>
                ) : (
                  <span className="text-muted-foreground">{t("none")}</span>
                )}
              </TableCell>
              <TableCell className="text-xs">
                {rules.length > 0 ? (
                  t("Rules: {count}", { count: rules.length })
                ) : (
                  <span className="text-muted-foreground">{t("none")}</span>
                )}
              </TableCell>
              <TableCell className="max-w-72 text-xs">
                {resources.length === 0 ? (
                  <span className="text-muted-foreground">{t("none")}</span>
                ) : (
                  <div className="flex flex-wrap gap-1">
                    {resources.map((field) => (
                      // An asterisk marks a resource a task cannot be created without.
                      <span key={field.key} className="rounded bg-muted px-1.5 py-0.5">
                        {t(PROJECT_RESOURCE_LABELS[field.key])}
                        {field.required && <span className="text-muted-foreground"> *</span>}
                      </span>
                    ))}
                  </div>
                )}
              </TableCell>
              <TableCell className="text-xs">{formatShortDateTime(category.updated_at, { year: true })}</TableCell>
              <TableCell className="sticky right-0 z-10 bg-card text-right shadow-[-1px_0_0_0_hsl(var(--border))] group-hover:bg-muted/50">
                <div className="flex items-center justify-end gap-1">
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    className="size-7"
                    aria-label={t("Edit category")}
                    onClick={() => onEdit(category)}
                  >
                    <PencilIcon />
                  </Button>
                  <AlertDialog>
                    <AlertDialogTrigger asChild>
                      <Button size="icon-sm" variant="ghost" className="size-7" aria-label={t("Delete category")}>
                        <TrashIcon />
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent>
                      <AlertDialogHeader>
                        <AlertDialogTitle>{t('Delete category "{name}"?', { name: category.name })}</AlertDialogTitle>
                        <AlertDialogDescription>
                          {t(
                            'After the category is deleted, its {count} tasks move to "Uncategorized" automatically; task data is not deleted.',
                            { count: category.task_count },
                          )}
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
                        <AlertDialogAction variant="destructive" onClick={() => onDelete(category)}>
                          {t("Delete")}
                        </AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                </div>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

export default function TaskCategoriesPage() {
  const [state, dispatch] = React.useReducer(taskCategoriesPageReducer, initialTaskCategoriesPageState);
  const { dialog, form, search } = state;
  const queryClient = useQueryClient();
  const ids = React.useId();

  const categories = useQuery({ queryKey: queryKeys.taskCategories(), queryFn: () => api.taskCategories() });

  const editing = dialog.editingId !== null;
  const save = useMutation({
    mutationFn: () =>
      dialog.editingId === null
        ? api.createTaskCategory(categoryPayload(form))
        : api.patchTaskCategory(dialog.editingId, categoryPayload(form)),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.taskCategories() });
      dispatch({ type: "dialogClosed" });
      toast.success(editing ? t("Category updated") : t("Category created"));
    },
  });
  const remove = useMutation({
    mutationFn: (category: TaskCategory) => api.deleteTaskCategory(category.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.taskCategories() });
      toast.success(t("Category deleted; its tasks moved to Uncategorized"));
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  const initError = categoryInitError(form.init);
  const canSave = form.name.trim() !== "" && initError === null;
  const saving = save.isPending;
  const saveError = save.error?.message ?? "";

  let body: React.ReactNode;
  if (categories.isError) {
    body = <ReadErrorNotice error={categories.error} onRetry={() => void categories.refetch()} />;
  } else if (categories.data === undefined) {
    body = <Skeleton className="h-24 w-full" />;
  } else {
    const visible = filterCategories(categories.data, search);
    if (visible.length === 0) {
      body =
        categories.data.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            {t("No categories yet. Create one to group tasks, or to carry the initialization info of a kind of task.")}
          </p>
        ) : (
          <p className="text-muted-foreground text-sm">{t("No category matches the search.")}</p>
        );
    } else {
      body = (
        <CategoriesTable
          categories={visible}
          onEdit={(category) => dispatch({ type: "dialogOpened", category })}
          onDelete={(category) => remove.mutate(category)}
        />
      );
    }
  }

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="font-semibold text-xl tracking-tight">{t("Task categories")}</h1>
        <p className="text-muted-foreground text-sm">
          {t(
            "Categories group tasks and can carry the initialization info of one kind of task: the text, rules and settings the create-task form starts from, and the project resources it expects.",
          )}
        </p>
      </div>

      <Card className="gap-3">
        <CardHeader>
          <CardTitle className="flex flex-wrap items-center justify-between gap-2 text-base">
            <span>{t("All categories")}</span>
            <div className="flex flex-wrap items-center gap-2">
              <InputGroup className="w-full sm:w-64">
                <InputGroupInput
                  type="search"
                  value={search}
                  onChange={(event) => dispatch({ type: "searchChanged", search: event.target.value })}
                  placeholder={t("Search categories")}
                  aria-label={t("Search categories")}
                />
                <InputGroupAddon>
                  <SearchIcon aria-hidden="true" />
                </InputGroupAddon>
              </InputGroup>
              <Button size="sm" onClick={() => dispatch({ type: "dialogOpened" })}>
                <PlusIcon data-icon="inline-start" />
                {t("New category")}
              </Button>
            </div>
          </CardTitle>
          <CardDescription>
            {t(
              "A category chosen in the create-task form fills the form with its initialization info. An existing task is never changed by an edit here.",
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>{body}</CardContent>
      </Card>

      <Dialog open={dialog.open} onOpenChange={(open) => !open && dispatch({ type: "dialogClosed" })}>
        <DialogContent className="sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>{editing ? t("Edit category") : t("New category")}</DialogTitle>
            <DialogDescription>
              {t(
                "A category groups tasks and can carry the initialization info of one kind of task. Choosing it in the create-task form copies that info into the form; an existing task is never changed.",
              )}
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={`${ids}-name`}>{t("Category name")}</FieldLabel>
              <Input
                id={`${ids}-name`}
                maxLength={80}
                value={form.name}
                placeholder={t("e.g. External assessment")}
                onChange={(event) => dispatch({ type: "formChanged", patch: { name: event.target.value } })}
              />
            </Field>
            <div className="pt-2 font-medium">{t("Initialization info")}</div>
            <p className="text-muted-foreground text-sm">
              {t("Optional. Leave everything empty for a category that only groups tasks.")}
            </p>
            <CategoryInitEditor
              draft={form.init}
              onChange={(patch) =>
                dispatch({ type: "formChanged", patch: { init: withCategoryInitPatch(form.init, patch) } })
              }
              idPrefix={ids}
            />
            {initError === "timeout" && (
              <p className="text-destructive text-sm">
                {t("The timeout must be a whole number of minutes, at most one year.")}
              </p>
            )}
            {saveError ? <p className="text-destructive text-sm">{saveError}</p> : null}
          </FieldGroup>
          <DialogFooter>
            <Button variant="outline" disabled={saving} onClick={() => dispatch({ type: "dialogClosed" })}>
              {t("Cancel")}
            </Button>
            <Button disabled={!canSave || saving} onClick={() => save.mutate()}>
              {saving ? t("Saving") : t("Save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
