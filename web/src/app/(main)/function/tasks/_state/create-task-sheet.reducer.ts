import { categoryHasInit, cleanInterceptRules, timeoutMinutes } from "@/components/_state/category-init";
import { projectScopeProposals, type ScopeProposal } from "@/lib/project-resources";
import {
  createRequests,
  isRequestAction,
  type RequestAction,
  type Requests,
  requestReducer,
} from "@/lib/reducers/request";
import { setSlice } from "@/lib/reducers/slice";
import type {
  AssetInterceptRuleInput,
  CodeSourceInput,
  Company,
  CoverageProfile,
  GitCredential,
  LLMProfile,
  Project,
  TaskCategory,
  TaskCategoryPatch,
  TaskCredentialInput,
  TaskMode,
  TaskScopeEntryInput,
} from "@/lib/types";

// UPLOAD_MARKER labels the auto-appended block of uploaded-file paths inside the task
// description, so re-uploads append under the same block instead of adding a new header.
const UPLOAD_MARKER = "[Uploaded Files (Absolute Paths)]";

// appendUploads folds newly-uploaded files' ABSOLUTE paths into the description as a
// Read/Bash-friendly manifest — the worker opens them by path. Keeps one marked block:
// first upload adds the header, later uploads append bullets under it. Each file comes
// in as an already-rendered "- <path> (<size>)" line, so this file needs no formatter.
export function appendUploads(desc: string, lines: string[]): string {
  const bullets = lines.join("\n");
  if (desc.includes(UPLOAD_MARKER)) {
    return `${desc.replace(/\s*$/, "")}\n${bullets}\n`;
  }
  const head = desc.trim() ? `${desc.replace(/\s*$/, "")}\n\n` : "";
  return `${head}${UPLOAD_MARKER} worker can open them by path with Read/Bash:\n${bullets}\n`;
}

/** A Git repository declared with a task; credentialId "" means a public repository. */
export type CodeSourceDraft = {
  /** Identifies the row to React while rows are added and removed around it. */
  id: string;
  url: string;
  ref: string;
  /** Checkout directory; empty takes the repository's name. */
  name: string;
  credentialId: string;
  fullHistory: boolean;
  /** Set on the repository a project brought in: it leaves again when another project is chosen, unless it was edited. */
  fromProject?: boolean;
};

/** An archive picked for the task; it is uploaded with the creation itself. */
export type CodeSourceArchiveDraft = {
  id: string;
  /** Checkout directory the archive is unpacked into. */
  name: string;
  file: File;
};

export type CreateTaskForm = {
  name: string;
  categoryID: number | undefined;
  description: string;
  goal: string;
  sourceTaskIDs: string[];
  companyIDs: number[];
  llmProfileIDs: string[];
  llmRotate: boolean;
  /** Task-level timeout (minutes); empty/0 = no limit. */
  timeoutMin: string;
  /** Planner heartbeat (minutes); default 10, minimum 10 (matching the backend). */
  heartbeatMin: string;
  /** Dispatch a seed intent at creation so the worker starts without waiting for the first planner round; off by default, standard plan-then-execute. */
  seedFirstIntent: boolean;
  /** Asset coverage feature; on by default. Off = no coverage computed/displayed, no scope accumulation, scope-related tools hidden (company links unaffected). */
  coverageEnabled: boolean;
  /** Execution mode: "goal" (default) stops once goals are proven; "coverage" exhausts the surface x risk frontier. */
  taskMode: TaskMode;
  /** Curated risk-class profile used when taskMode is "coverage". */
  coverageProfile: CoverageProfile;
  /** Task-level asset intercept rules (this task only, never entering the global table). */
  interceptRules: AssetInterceptRuleInput[];
  /**
   * Target gate: the switch that decides whether the block rules above are matched against outbound network
   * targets at all. "auto" sends nothing, so the backend keeps its default (on for scoped tasks, off otherwise).
   */
  targetGateMode: "auto" | "on" | "off";
  /** Turbo mode: approvals of this task are accepted automatically; off by default, and only sent when on. */
  turbo: boolean;
  /** Test accounts declared at creation (#3); an empty password = the agent registers that account and records it. */
  credentials: TaskCredentialInput[];
  /** Git repositories the task audits, fetched into the task sandbox before the first agent round. */
  codeSources: CodeSourceDraft[];
  /** Uploaded archives the task audits, unpacked into the sandbox the same way. */
  codeArchives: CodeSourceArchiveDraft[];
  /** The project the task is created for; undefined = none. */
  projectID: number | undefined;
  /** The project's addresses as scope entries; enabled is what the operator ticked. */
  projectScope: ScopeProposal[];
  /** The company the project brought into companyIDs, to take back out when the project changes. */
  companyFromProject: number | null;
};

export type CreateTaskOptions = {
  profiles: LLMProfile[];
  companies: Company[];
  gitCredentials: GitCredential[];
  projects: Project[];
};

/** File upload (method 1): files are staged under drafts/<draftId>/uploads/ before the task is created. */
export type CreateTaskUpload = {
  count: number;
};

export type CreateTaskRequest = "upload" | "create";

export type CreateTaskSheetState = {
  open: boolean;
  form: CreateTaskForm;
  options: CreateTaskOptions;
  upload: CreateTaskUpload;
  requests: Requests<CreateTaskRequest>;
  // A category whose initialization info would overwrite what the form holds, waiting for the operator's answer.
  pendingCategory: TaskCategory | null;
};

export type CreateTaskSheetAction =
  | RequestAction<CreateTaskRequest>
  | { type: "openChanged"; open: boolean }
  | { type: "formFieldChanged"; patch: Partial<CreateTaskForm> }
  // Choosing a category: one with initialization info fills the form with it, a plain label only groups the task.
  | { type: "categoryChosen"; category: TaskCategory | null }
  | { type: "categoryOverwriteRequested"; category: TaskCategory }
  | { type: "categoryOverwriteDismissed" }
  // Choosing a project: its addresses are proposed as scope, its repository becomes a code source and its
  // company is linked. None of it is a grant until the operator creates the task with it.
  | { type: "projectChosen"; project: Project | null }
  | { type: "projectScopeToggled"; index: number; enabled: boolean }
  | { type: "credentialAdded" }
  | { type: "credentialChanged"; index: number; patch: Partial<TaskCredentialInput> }
  | { type: "credentialRemoved"; index: number }
  | { type: "codeSourceAdded"; id: string }
  | { type: "codeSourceChanged"; index: number; patch: Partial<CodeSourceDraft> }
  | { type: "codeSourceRemoved"; index: number }
  | { type: "codeArchivesAdded"; archives: CodeSourceArchiveDraft[] }
  | { type: "codeArchiveChanged"; id: string; patch: Partial<Pick<CodeSourceArchiveDraft, "name">> }
  | { type: "codeArchiveRemoved"; id: string }
  | { type: "profilesLoaded"; profiles: LLMProfile[] }
  | { type: "companiesLoaded"; companies: Company[] }
  | { type: "gitCredentialsLoaded"; gitCredentials: GitCredential[] }
  | { type: "projectsLoaded"; projects: Project[] }
  | { type: "filesUploaded"; manifestLines: string[] }
  | { type: "taskCreated" };

export const initialCreateTaskForm: CreateTaskForm = {
  name: "",
  categoryID: undefined,
  description: "",
  goal: "",
  sourceTaskIDs: [],
  companyIDs: [],
  llmProfileIDs: [],
  llmRotate: false,
  timeoutMin: "",
  heartbeatMin: "10",
  seedFirstIntent: false,
  coverageEnabled: true,
  taskMode: "goal",
  coverageProfile: "web_api",
  interceptRules: [],
  targetGateMode: "auto",
  turbo: true,
  credentials: [],
  codeSources: [],
  codeArchives: [],
  projectID: undefined,
  projectScope: [],
  companyFromProject: null,
};

export const initialCreateTaskSheetState: CreateTaskSheetState = {
  open: false,
  form: initialCreateTaskForm,
  options: { profiles: [], companies: [], gitCredentials: [], projects: [] },
  upload: { count: 0 },
  requests: createRequests(["upload", "create"]),
  pendingCategory: null,
};

function withForm(state: CreateTaskSheetState, patch: Partial<CreateTaskForm>): CreateTaskSheetState {
  return { ...state, form: { ...state.form, ...patch } };
}

/** withCategorySettings keeps a category's presets consistent as the form requires: coverage mode needs the coverage feature. */
function withCategorySettings(form: CreateTaskForm): CreateTaskForm {
  return form.taskMode === "coverage" ? { ...form, coverageEnabled: true } : form;
}

/**
 * categoryFormPatch is what choosing a category writes into the create-task form: its initialization info, each
 * setting it leaves out returning the form to its own default.
 */
export function categoryFormPatch(category: TaskCategory): Partial<CreateTaskForm> {
  const defaults = category.task_defaults ?? {};
  return {
    categoryID: category.id,
    description: category.description ?? "",
    goal: category.goal ?? "",
    interceptRules: (category.intercept_rules ?? []).map((rule) => ({ ...rule })),
    taskMode: defaults.task_mode === "coverage" ? "coverage" : "goal",
    coverageProfile: defaults.coverage_profile ?? "web_api",
    coverageEnabled: defaults.coverage_enabled ?? true,
    seedFirstIntent: defaults.seed_first_intent ?? false,
    timeoutMin: timeoutMinutes(defaults.timeout_seconds),
  };
}

/** createTaskFormIsPristine reports a form that holds nothing a category presets, so applying one overwrites no work. */
export function createTaskFormIsPristine(form: CreateTaskForm): boolean {
  return (
    form.description.trim() === "" &&
    form.goal.trim() === "" &&
    form.interceptRules.length === 0 &&
    form.timeoutMin === "" &&
    !form.seedFirstIntent &&
    form.coverageEnabled &&
    form.taskMode === "goal"
  );
}

/** categoryNeedsOverwriteConfirm reports a choice that would replace what the form already holds. */
export function categoryNeedsOverwriteConfirm(form: CreateTaskForm, category: TaskCategory): boolean {
  return categoryHasInit(category) && !createTaskFormIsPristine(form);
}

/** formTimeoutSeconds is the task timeout of a form, in minutes, as the API takes it in seconds; 0 = no limit. */
export function formTimeoutSeconds(timeoutMin: string): number {
  return Math.max(0, Math.floor(Number(timeoutMin) || 0)) * 60;
}

/**
 * categoryDefaultsPayload is the form saved as the defaults of its category: what a new task of the category
 * starts from. The name and the declared project resources are not the form's and are left out, so they stay.
 */
export function categoryDefaultsPayload(form: CreateTaskForm): TaskCategoryPatch {
  const timeoutSeconds = formTimeoutSeconds(form.timeoutMin);
  return {
    description: form.description.trim(),
    goal: form.goal.trim(),
    intercept_rules: cleanInterceptRules(form.interceptRules),
    task_defaults: {
      ...(form.taskMode === "coverage" ? { task_mode: "coverage", coverage_profile: form.coverageProfile } : {}),
      ...(form.coverageEnabled ? {} : { coverage_enabled: false }),
      ...(form.seedFirstIntent ? { seed_first_intent: true } : {}),
      ...(timeoutSeconds > 0 ? { timeout_seconds: timeoutSeconds } : {}),
    },
  };
}

/** canSaveCategoryDefaults reports a form that can become its category's defaults: a category is chosen, and the text is complete. */
export function canSaveCategoryDefaults(form: CreateTaskForm): boolean {
  return form.categoryID !== undefined && form.description.trim() !== "" && form.goal.trim() !== "";
}

/**
 * projectFormPatch is what choosing a project writes into the create-task form: its addresses as scope
 * proposals, its repository as a code source and its company among the linked companies. What the previous
 * project brought in leaves again; code sources and companies the operator added stay.
 */
export function projectFormPatch(project: Project | null, form: CreateTaskForm): Partial<CreateTaskForm> {
  const companyFromProject = project?.company_id ?? null;
  let companyIDs = form.companyIDs.filter((id) => id !== form.companyFromProject || id === companyFromProject);
  if (companyFromProject !== null && !companyIDs.includes(companyFromProject))
    companyIDs = [...companyIDs, companyFromProject];
  const codeSources = form.codeSources.filter((source) => !source.fromProject);
  if (project?.resources.repo_url) {
    const { repo_url, repo_ref, repo_credential_id } = project.resources;
    codeSources.push({
      id: `project-${project.id}`,
      url: repo_url,
      ref: repo_ref,
      name: "",
      credentialId: repo_credential_id ? String(repo_credential_id) : "",
      fullHistory: false,
      fromProject: true,
    });
  }
  return {
    projectID: project?.id,
    projectScope: projectScopeProposals(project),
    companyIDs,
    companyFromProject,
    codeSources,
  };
}

/** scopeEntries is the scope a creation sends: the project's addresses the operator left ticked. */
export function scopeEntries(form: CreateTaskForm): TaskScopeEntryInput[] {
  return form.projectScope.filter((proposal) => proposal.enabled).map(({ kind, value }) => ({ kind, value }));
}

export function createTaskSheetReducer(
  state: CreateTaskSheetState,
  action: CreateTaskSheetAction,
): CreateTaskSheetState {
  if (isRequestAction<CreateTaskRequest>(action))
    return setSlice(state, "requests", requestReducer(state.requests, action));
  switch (action.type) {
    case "openChanged":
      if (action.open === state.open) return state;
      return { ...state, open: action.open, pendingCategory: action.open ? state.pendingCategory : null };
    case "formFieldChanged": {
      const next = { ...state.form, ...action.patch };
      if (action.patch.taskMode === "coverage") {
        next.coverageEnabled = true;
      } else if (action.patch.coverageEnabled === false) {
        next.taskMode = "goal";
      }
      // A company the operator took out is no longer the project's to take back out.
      if (
        action.patch.companyIDs &&
        next.companyFromProject !== null &&
        !next.companyIDs.includes(next.companyFromProject)
      ) {
        next.companyFromProject = null;
      }
      return { ...state, form: next };
    }
    case "projectChosen":
      return withForm(state, projectFormPatch(action.project, state.form));
    case "projectScopeToggled":
      return withForm(state, {
        projectScope: state.form.projectScope.map((proposal, i) =>
          i === action.index ? { ...proposal, enabled: action.enabled } : proposal,
        ),
      });
    case "categoryChosen":
      // The category's info replaces what the form held, so the uploaded-files note no longer applies.
      if (action.category && categoryHasInit(action.category)) {
        return {
          ...withForm(state, withCategorySettings({ ...state.form, ...categoryFormPatch(action.category) })),
          upload: { ...state.upload, count: 0 },
          pendingCategory: null,
        };
      }
      return { ...withForm(state, { categoryID: action.category?.id }), pendingCategory: null };
    case "categoryOverwriteRequested":
      return { ...state, pendingCategory: action.category };
    case "categoryOverwriteDismissed":
      return { ...state, pendingCategory: null };
    case "credentialAdded":
      return withForm(state, {
        credentials: [...state.form.credentials, { domain: "", username: "", password: "", note: "" }],
      });
    case "credentialChanged":
      return withForm(state, {
        credentials: state.form.credentials.map((credential, i) =>
          i === action.index ? { ...credential, ...action.patch } : credential,
        ),
      });
    case "credentialRemoved":
      return withForm(state, { credentials: state.form.credentials.filter((_, i) => i !== action.index) });
    case "codeSourceAdded":
      return withForm(state, {
        codeSources: [
          ...state.form.codeSources,
          { id: action.id, url: "", ref: "", name: "", credentialId: "", fullHistory: false },
        ],
      });
    case "codeSourceChanged":
      return withForm(state, {
        codeSources: state.form.codeSources.map((source, i) => {
          if (i !== action.index) return source;
          const next = { ...source, ...action.patch };
          // An edited repository that a project brought in is the operator's from now on:
          // a later project change keeps it.
          if (next.fromProject) next.fromProject = false;
          return next;
        }),
      });
    case "codeSourceRemoved":
      return withForm(state, { codeSources: state.form.codeSources.filter((_, i) => i !== action.index) });
    // An archive whose file name is already picked replaces it: one file name is one source.
    case "codeArchivesAdded":
      return withForm(state, {
        codeArchives: [
          ...state.form.codeArchives.filter((a) => !action.archives.some((next) => next.file.name === a.file.name)),
          ...action.archives,
        ],
      });
    case "codeArchiveChanged":
      return withForm(state, {
        codeArchives: state.form.codeArchives.map((a) => (a.id === action.id ? { ...a, ...action.patch } : a)),
      });
    case "codeArchiveRemoved":
      return withForm(state, { codeArchives: state.form.codeArchives.filter((a) => a.id !== action.id) });
    case "profilesLoaded":
      return { ...state, options: { ...state.options, profiles: action.profiles } };
    case "companiesLoaded":
      return { ...state, options: { ...state.options, companies: action.companies } };
    case "gitCredentialsLoaded":
      return { ...state, options: { ...state.options, gitCredentials: action.gitCredentials } };
    case "projectsLoaded":
      return { ...state, options: { ...state.options, projects: action.projects } };
    case "filesUploaded":
      return {
        ...withForm(state, { description: appendUploads(state.form.description, action.manifestLines) }),
        upload: { ...state.upload, count: state.upload.count + action.manifestLines.length },
      };
    case "taskCreated":
      return {
        ...state,
        open: false,
        form: initialCreateTaskForm,
        upload: { ...state.upload, count: 0 },
        pendingCategory: null,
      };
  }
}

/** archiveCheckoutName is the directory an archive is unpacked into by default: its name without the extension. */
export function archiveCheckoutName(fileName: string): string {
  const lower = fileName.toLowerCase();
  const ext = [".tar.gz", ".tgz", ".tar", ".zip"].find((candidate) => lower.endsWith(candidate));
  return ext ? fileName.slice(0, fileName.length - ext.length) : fileName;
}

/** sshHost is the Git host of an SSH remote, "" for any other URL (which needs no deploy key). */
export function sshHost(url: string): string {
  const match = /^(?:ssh:\/\/)?[^@/\s]+@([^:/\s]+)/.exec(url.trim());
  return match ? match[1].toLowerCase() : "";
}

/**
 * codeSourceInputs is what a creation sends for its code: every repository whose URL is filled in, then each
 * archive by its file name. A field left at its default is omitted, so the request reads as an untouched form.
 */
export function codeSourceInputs(
  codeSources: CodeSourceDraft[],
  codeArchives: CodeSourceArchiveDraft[],
): CodeSourceInput[] {
  return [
    ...codeSources
      .filter((source) => source.url.trim() !== "")
      .map((source) => ({
        url: source.url.trim(),
        ref: source.ref.trim() || undefined,
        name: source.name.trim() || undefined,
        credential_id: source.credentialId ? Number(source.credentialId) : undefined,
        full_history: source.fullHistory || undefined,
      })),
    ...codeArchives.map((archive) => ({ upload: archive.file.name, name: archive.name.trim() || undefined })),
  ];
}
