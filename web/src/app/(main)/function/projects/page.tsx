"use client";

import * as React from "react";

import Link from "next/link";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRoundIcon, PencilIcon, PlusIcon, SearchIcon, TrashIcon } from "lucide-react";
import { toast } from "sonner";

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
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { formatShortDateTime } from "@/lib/format";
import { queryKeys } from "@/lib/query/keys";
import type { Project } from "@/lib/types";
import { useActiveCompanyID } from "@/stores/company/company-store";

import {
  filterProjects,
  gitRepositoryHost,
  initialProjectsPageState,
  matchingDeployKeys,
  projectPayload,
  projectsPageReducer,
} from "./_state/projects-page.reducer";

const NO_COMPANY = "none";
const NO_KEY = "none";

/** deployKeyHint says which deploy keys are offered for the repository in the form. */
function deployKeyHint(repoUrl: string, offered: number): string {
  if (gitRepositoryHost(repoUrl) === "") {
    return t("Enter a repository to pick the deploy key registered for its host.");
  }
  return offered > 0
    ? t("Only the keys registered for the repository's host are offered.")
    : t("No deploy key is registered for this repository's host yet.");
}

/** AddressesCell lists up to two addresses and counts the rest; the title carries all of them. */
function AddressesCell({ addresses }: { addresses?: string[] }) {
  const list = addresses ?? [];
  if (list.length === 0) {
    return <span className="text-muted-foreground text-xs">{t("none")}</span>;
  }
  return (
    <div className="font-mono text-xs" title={list.join("\n")}>
      {list.slice(0, 2).map((address) => (
        <div key={address} className="max-w-40 truncate">
          {address}
        </div>
      ))}
      {list.length > 2 ? <span className="text-muted-foreground">+{list.length - 2}</span> : null}
    </div>
  );
}

/** TasksCell counts the tasks of one project; the count leads to the task list filtered to the project. */
function TasksCell({ count }: { count: number | undefined }) {
  return (
    <span className="text-xs">
      {count === undefined ? "…" : count === 0 ? t("No tasks yet") : t("{count} tasks", { count })}
    </span>
  );
}

/** FindingsCell counts the findings a project's tasks recorded; the count leads to the findings filtered to the project. */
function FindingsCell({ findings }: { findings: Project["findings"] }) {
  const total = findings?.total ?? 0;
  return (
    <span
      className="text-xs"
      title={findings ? t("Critical: {critical} · High: {high} · Medium: {medium} · Low: {low}", findings) : undefined}
    >
      {total === 0 ? t("No findings yet") : t("{count} findings", { count: total })}
    </span>
  );
}

function ProjectsTable({
  projects,
  taskCounts,
  onEdit,
  onDelete,
}: {
  projects: Project[];
  /** Tasks per project ID; undefined while the tasks are still being read. */
  taskCounts: ReadonlyMap<number, number> | undefined;
  onEdit: (project: Project) => void;
  onDelete: (project: Project) => void;
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("Name")}</TableHead>
          <TableHead>{t("Repository")}</TableHead>
          <TableHead>{t("Deployment addresses")}</TableHead>
          <TableHead>{t("Production addresses")}</TableHead>
          <TableHead>{t("Owner")}</TableHead>
          <TableHead>{t("Tasks")}</TableHead>
          <TableHead>{t("Findings")}</TableHead>
          <TableHead>{t("Updated")}</TableHead>
          {/* Sticky, as on the tasks page: the row actions stay reachable when the table scrolls. */}
          <TableHead className="sticky right-0 z-10 bg-card text-right shadow-[-1px_0_0_0_hsl(var(--border))]" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {projects.map((project) => (
          <TableRow key={project.id} className="group">
            <TableCell className="max-w-56">
              <div className="truncate font-medium" title={project.name}>
                {project.name}
              </div>
              {/* The company rides under the name: it keeps the row actions in view at common widths. */}
              <div
                className="truncate text-muted-foreground text-xs"
                title={[project.company_name ?? t("standalone"), project.description].filter(Boolean).join(" · ")}
              >
                {[project.company_name ?? t("standalone"), project.description].filter(Boolean).join(" · ")}
              </div>
            </TableCell>
            <TableCell className="max-w-52">
              {project.resources.repo_url ? (
                <div className="flex items-center gap-1">
                  <div className="truncate font-mono text-xs" title={project.resources.repo_url}>
                    {project.resources.repo_url}
                  </div>
                  {project.resources.repo_ref ? (
                    <span className="shrink-0 rounded bg-muted px-1 font-mono text-xs">
                      {project.resources.repo_ref}
                    </span>
                  ) : null}
                  {project.resources.repo_credential_id ? (
                    <KeyRoundIcon
                      aria-label={t("Fetches with a deploy key")}
                      className="size-3.5 shrink-0 text-muted-foreground"
                    />
                  ) : null}
                </div>
              ) : (
                <span className="text-muted-foreground text-xs">{t("none")}</span>
              )}
            </TableCell>
            <TableCell>
              <AddressesCell addresses={project.resources.deploy_urls} />
            </TableCell>
            <TableCell>
              <AddressesCell addresses={project.resources.prod_urls} />
            </TableCell>
            <TableCell className="max-w-44 text-xs">
              <div className="truncate">{project.resources.owner || t("none")}</div>
              {project.resources.package_name ? (
                <div
                  className="truncate font-mono text-muted-foreground text-xs"
                  title={project.resources.package_name}
                >
                  {project.resources.package_name}
                </div>
              ) : null}
            </TableCell>
            <TableCell>
              <Link href={`/function/tasks?project=${project.id}`} className="underline-offset-4 hover:underline">
                <TasksCell count={taskCounts && (taskCounts.get(project.id) ?? 0)} />
              </Link>
            </TableCell>
            <TableCell>
              <Link href={`/function/findings?project=${project.id}`} className="underline-offset-4 hover:underline">
                <FindingsCell findings={project.findings} />
              </Link>
            </TableCell>
            <TableCell className="text-xs">{formatShortDateTime(project.updated_at, { year: true })}</TableCell>
            <TableCell className="sticky right-0 z-10 bg-card text-right shadow-[-1px_0_0_0_hsl(var(--border))] group-hover:bg-muted/50">
              <div className="flex items-center justify-end gap-1">
                {/* Starts a task with the project chosen and its addresses proposed as scope. */}
                <Button size="icon-sm" variant="ghost" className="size-7" asChild>
                  <Link
                    href={`/function/tasks?project=${project.id}&new=1`}
                    aria-label={t("New task for this project")}
                  >
                    <PlusIcon />
                  </Link>
                </Button>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="size-7"
                  aria-label={t("Edit project")}
                  onClick={() => onEdit(project)}
                >
                  <PencilIcon />
                </Button>
                <AlertDialog>
                  <AlertDialogTrigger asChild>
                    <Button size="icon-sm" variant="ghost" className="size-7" aria-label={t("Delete project")}>
                      <TrashIcon />
                    </Button>
                  </AlertDialogTrigger>
                  <AlertDialogContent>
                    <AlertDialogHeader>
                      <AlertDialogTitle>{t("Delete project {name}?", { name: project.name })}</AlertDialogTitle>
                      <AlertDialogDescription>
                        {t("The project and the resources recorded for it are removed. This cannot be undone.")}
                      </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                      <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
                      <AlertDialogAction onClick={() => onDelete(project)}>{t("Delete")}</AlertDialogAction>
                    </AlertDialogFooter>
                  </AlertDialogContent>
                </AlertDialog>
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

export default function ProjectsPage() {
  const [state, dispatch] = React.useReducer(projectsPageReducer, initialProjectsPageState);
  const { dialog, form, search } = state;
  const queryClient = useQueryClient();
  const ids = React.useId();
  // The sidebar's company switcher narrows the list; null shows every project.
  const companyId = useActiveCompanyID();

  const projects = useQuery({
    queryKey: queryKeys.projects(companyId),
    queryFn: () => api.projects(companyId),
  });
  const companies = useQuery({ queryKey: ["companies"], queryFn: () => api.companies() });
  // The tasks column counts what its link leads to. One read of every task when the page opens is
  // enough: the task list is where tasks change.
  const tasks = useQuery({ queryKey: ["tasks"], queryFn: () => api.tasks(null) });
  const taskCounts = React.useMemo(() => {
    if (tasks.data === undefined) return undefined;
    const counts = new Map<number, number>();
    for (const task of tasks.data.tasks) {
      if (task.project_id === undefined) continue;
      counts.set(task.project_id, (counts.get(task.project_id) ?? 0) + 1);
    }
    return counts;
  }, [tasks.data]);
  // The deploy keys are only needed to pick one for a repository, so they are read with the dialog.
  const deployKeys = useQuery({
    queryKey: queryKeys.gitCredentials(),
    queryFn: () => api.gitCredentials(),
    enabled: dialog.open,
  });
  // A company created elsewhere since the page loaded shows the next time the dialog opens.
  const { refetch: refetchCompanies } = companies;
  React.useEffect(() => {
    if (dialog.open) void refetchCompanies();
  }, [dialog.open, refetchCompanies]);

  const editing = dialog.editingId !== null;
  const save = useMutation({
    mutationFn: () =>
      dialog.editingId === null
        ? api.createProject(projectPayload(form))
        : api.updateProject(dialog.editingId, projectPayload(form)),
    // The list is read again rather than patched: a changed company moves the project out of the
    // company in view.
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["projects"] });
      dispatch({ type: "dialogClosed" });
      toast.success(editing ? t("Project saved") : t("Project created"));
    },
  });
  const remove = useMutation({
    mutationFn: (project: Project) => api.deleteProject(project.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["projects"] });
      toast.success(t("Project deleted"));
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  const canSave = form.name.trim() !== "";
  const saving = save.isPending;
  const saveError = save.error?.message ?? "";
  // A key is offered only for the host of the repository in the form.
  const offeredKeys = matchingDeployKeys(deployKeys.data ?? [], form.repoUrl);
  const companyLabel = companies.data?.find((c) => c.id === companyId)?.name ?? "";

  let body: React.ReactNode;
  if (projects.isError) {
    body = <ReadErrorNotice error={projects.error} onRetry={() => void projects.refetch()} />;
  } else if (projects.data === undefined) {
    body = <Skeleton className="h-24 w-full" />;
  } else {
    const visible = filterProjects(projects.data, search);
    if (visible.length === 0) {
      body =
        projects.data.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            {t("No projects yet. Create one to record where a system's code is and where it runs.")}
          </p>
        ) : (
          <p className="text-muted-foreground text-sm">{t("No project matches the search.")}</p>
        );
    } else {
      body = (
        <ProjectsTable
          projects={visible}
          taskCounts={taskCounts}
          onEdit={(project) => dispatch({ type: "dialogOpened", project })}
          onDelete={(project) => remove.mutate(project)}
        />
      );
    }
  }

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="font-semibold text-xl tracking-tight">{t("Projects")}</h1>
        <p className="text-muted-foreground text-sm">
          {t(
            "The systems you test, with where their code is and where they run. A project is context, never a grant: its addresses become a task's scope only when you choose them for that task.",
          )}
        </p>
      </div>

      <Card className="gap-3">
        <CardHeader>
          <CardTitle className="flex flex-wrap items-center justify-between gap-2 text-base">
            <span>{companyId !== null ? t("Projects of {name}", { name: companyLabel }) : t("All projects")}</span>
            <div className="flex flex-wrap items-center gap-2">
              <InputGroup className="w-full sm:w-64">
                <InputGroupInput
                  type="search"
                  value={search}
                  onChange={(event) => dispatch({ type: "searchChanged", search: event.target.value })}
                  placeholder={t("Search projects")}
                  aria-label={t("Search projects")}
                />
                <InputGroupAddon>
                  <SearchIcon aria-hidden="true" />
                </InputGroupAddon>
              </InputGroup>
              <Button size="sm" onClick={() => dispatch({ type: "dialogOpened" })}>
                <PlusIcon data-icon="inline-start" />
                {t("New project")}
              </Button>
            </div>
          </CardTitle>
          <CardDescription>
            {companyId !== null
              ? t("Only the projects of the company selected in the sidebar are shown.")
              : t("Every company's projects, and the standalone ones.")}
          </CardDescription>
        </CardHeader>
        <CardContent>{body}</CardContent>
      </Card>

      <Dialog open={dialog.open} onOpenChange={(open) => !open && dispatch({ type: "dialogClosed" })}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{editing ? t("Edit project") : t("New project")}</DialogTitle>
            <DialogDescription>
              {t(
                "Record where the system's code is and where it runs. Nothing here is a grant: an address becomes a task's scope only when you choose it for that task.",
              )}
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={`${ids}-name`}>{t("Name")}</FieldLabel>
              <Input
                id={`${ids}-name`}
                value={form.name}
                placeholder={t("e.g. billing portal")}
                onChange={(e) => dispatch({ type: "formChanged", patch: { name: e.target.value } })}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-company`}>{t("Company")}</FieldLabel>
              <Select
                value={form.company === "" ? NO_COMPANY : form.company}
                onValueChange={(value) =>
                  dispatch({ type: "formChanged", patch: { company: value === NO_COMPANY ? "" : value } })
                }
              >
                <SelectTrigger id={`${ids}-company`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={NO_COMPANY}>{t("No company (standalone project)")}</SelectItem>
                  {(companies.data ?? []).map((company) => (
                    <SelectItem key={company.id} value={String(company.id)}>
                      {company.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-description`}>{t("Description")}</FieldLabel>
              <Textarea
                id={`${ids}-description`}
                rows={3}
                value={form.description}
                onChange={(e) => dispatch({ type: "formChanged", patch: { description: e.target.value } })}
              />
            </Field>

            <div className="pt-2 font-medium">{t("Resources")}</div>
            <Field>
              <FieldLabel htmlFor={`${ids}-repo`}>{t("Repository")}</FieldLabel>
              <Input
                id={`${ids}-repo`}
                className="font-mono"
                spellCheck={false}
                value={form.repoUrl}
                placeholder="git@gitlab.example.com:group/repo.git"
                onChange={(e) => dispatch({ type: "formChanged", patch: { repoUrl: e.target.value } })}
              />
              <FieldDescription>
                {t("Where the code is. A task created for the project can audit it as a code source.")}
              </FieldDescription>
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field>
                <FieldLabel htmlFor={`${ids}-ref`}>{t("Branch or tag")}</FieldLabel>
                <Input
                  id={`${ids}-ref`}
                  className="font-mono"
                  spellCheck={false}
                  value={form.repoRef}
                  placeholder="main"
                  onChange={(e) => dispatch({ type: "formChanged", patch: { repoRef: e.target.value } })}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor={`${ids}-key`}>{t("Deploy key")}</FieldLabel>
                <Select
                  value={form.repoCredential === "" ? NO_KEY : form.repoCredential}
                  onValueChange={(value) =>
                    dispatch({ type: "formChanged", patch: { repoCredential: value === NO_KEY ? "" : value } })
                  }
                >
                  <SelectTrigger id={`${ids}-key`} className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value={NO_KEY}>{t("No deploy key (public or HTTPS repository)")}</SelectItem>
                    {offeredKeys.map((key) => (
                      <SelectItem key={key.id} value={String(key.id)}>
                        {key.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <FieldDescription>{deployKeyHint(form.repoUrl, offeredKeys.length)}</FieldDescription>
              </Field>
            </div>
            <Field>
              <FieldLabel htmlFor={`${ids}-deploy`}>{t("Deployment addresses")}</FieldLabel>
              <Textarea
                id={`${ids}-deploy`}
                rows={3}
                className="font-mono"
                spellCheck={false}
                placeholder={"https://staging.example.com\n203.0.113.10:8080"}
                value={form.deployUrls}
                onChange={(e) => dispatch({ type: "formChanged", patch: { deployUrls: e.target.value } })}
              />
              <FieldDescription>
                {t("One per line: an http or https URL, or a host name with an optional port and path.")}
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-prod`}>{t("Production addresses")}</FieldLabel>
              <Textarea
                id={`${ids}-prod`}
                rows={3}
                className="font-mono"
                spellCheck={false}
                value={form.prodUrls}
                onChange={(e) => dispatch({ type: "formChanged", patch: { prodUrls: e.target.value } })}
              />
              <FieldDescription>
                {t(
                  "Recorded for reference. They are never proposed as scope: testing production takes a deliberate choice for each task.",
                )}
              </FieldDescription>
            </Field>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field>
                <FieldLabel htmlFor={`${ids}-package`}>{t("Package name")}</FieldLabel>
                <Input
                  id={`${ids}-package`}
                  className="font-mono"
                  spellCheck={false}
                  value={form.packageName}
                  placeholder="com.example.app"
                  onChange={(e) => dispatch({ type: "formChanged", patch: { packageName: e.target.value } })}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor={`${ids}-owner`}>{t("Owner")}</FieldLabel>
                <Input
                  id={`${ids}-owner`}
                  value={form.owner}
                  onChange={(e) => dispatch({ type: "formChanged", patch: { owner: e.target.value } })}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor={`${ids}-contact`}>{t("Contact")}</FieldLabel>
                <Input
                  id={`${ids}-contact`}
                  value={form.contact}
                  onChange={(e) => dispatch({ type: "formChanged", patch: { contact: e.target.value } })}
                />
              </Field>
            </div>
            {saveError ? <p className="text-destructive text-sm">{saveError}</p> : null}
          </FieldGroup>
          <DialogFooter>
            <Button variant="outline" disabled={saving} onClick={() => dispatch({ type: "dialogClosed" })}>
              {t("Cancel")}
            </Button>
            <Button disabled={!canSave || saving} onClick={() => save.mutate()}>
              {saving ? t("Saving…") : t("Save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
