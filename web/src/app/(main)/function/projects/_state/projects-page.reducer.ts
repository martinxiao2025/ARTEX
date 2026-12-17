import { mergePatch, setSlice } from "@/lib/reducers/slice";
import type { Project, ProjectInput } from "@/lib/types";

/**
 * The project form. Ids are kept as the strings the inputs edit; "" is "none". The two address
 * fields hold one address per line.
 */
export type ProjectForm = {
  name: string;
  /** The company the project belongs to; "" for a standalone project. */
  company: string;
  description: string;
  repoUrl: string;
  repoRef: string;
  /** The deploy key of the repository; "" for none. */
  repoCredential: string;
  deployUrls: string;
  prodUrls: string;
  packageName: string;
  owner: string;
  contact: string;
};

/** The dialog: editingId names the project an edit changes; null for a new one. */
export type ProjectDialog = { open: boolean; editingId: number | null };

// Requests are react-query mutations: the state here is only what the operator is editing.
export type ProjectsPageState = {
  dialog: ProjectDialog;
  form: ProjectForm;
  /** What the list is narrowed to, over names, companies, repositories and addresses. */
  search: string;
};

export type ProjectsPageAction =
  | { type: "dialogOpened"; project?: Project }
  | { type: "dialogClosed" }
  | { type: "formChanged"; patch: Partial<ProjectForm> }
  | { type: "searchChanged"; search: string };

const emptyForm: ProjectForm = {
  name: "",
  company: "",
  description: "",
  repoUrl: "",
  repoRef: "",
  repoCredential: "",
  deployUrls: "",
  prodUrls: "",
  packageName: "",
  owner: "",
  contact: "",
};
const closedDialog: ProjectDialog = { open: false, editingId: null };

export const initialProjectsPageState: ProjectsPageState = {
  dialog: closedDialog,
  form: emptyForm,
  search: "",
};

/** splitLines reads a multi-line field: trimmed lines, blank ones dropped. */
export function splitLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== "");
}

/** joinLines writes a list into a multi-line field. A missing list is an empty field. */
export function joinLines(lines?: string[]): string {
  return (lines ?? []).join("\n");
}

function stripBrackets(host: string): string {
  return host.replace(/^\[|\]$/g, "").toLowerCase();
}

/**
 * gitRepositoryHost is the host a repository URL names, the way deploy keys are registered for
 * it: lower case and without brackets. "" when the URL is not a repository URL. It only narrows
 * the keys offered for a repository; the server decides whether a key fits it.
 */
export function gitRepositoryHost(url: string): string {
  const raw = url.trim();
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(raw)) {
    try {
      return stripBrackets(new URL(raw).hostname);
    } catch {
      return "";
    }
  }
  const scpLike = /^([A-Za-z_][A-Za-z0-9_.-]{0,63})@(\[[0-9a-fA-F:.]+\]|[^:/@]+):(.+)$/.exec(raw);
  return scpLike ? stripBrackets(scpLike[2]) : "";
}

/** projectForm is the form of a stored project; the empty form for a new one. */
export function projectForm(project?: Project): ProjectForm {
  if (!project) return emptyForm;
  const r = project.resources;
  return {
    name: project.name,
    company: project.company_id === null ? "" : String(project.company_id),
    description: project.description,
    repoUrl: r.repo_url,
    repoRef: r.repo_ref,
    repoCredential: r.repo_credential_id ? String(r.repo_credential_id) : "",
    deployUrls: joinLines(r.deploy_urls),
    prodUrls: joinLines(r.prod_urls),
    packageName: r.package_name,
    owner: r.owner,
    contact: r.contact,
  };
}

/** projectPayload is what the form sends, on a create and on an edit alike. */
export function projectPayload(form: ProjectForm): ProjectInput {
  return {
    name: form.name.trim(),
    company_id: form.company === "" ? null : Number(form.company),
    description: form.description.trim(),
    resources: {
      repo_url: form.repoUrl.trim(),
      repo_ref: form.repoRef.trim(),
      repo_credential_id: form.repoCredential === "" ? 0 : Number(form.repoCredential),
      deploy_urls: splitLines(form.deployUrls),
      prod_urls: splitLines(form.prodUrls),
      package_name: form.packageName.trim(),
      owner: form.owner.trim(),
      contact: form.contact.trim(),
    },
  };
}

/** matchingDeployKeys lists the keys registered for the repository's host; none without a host. */
export function matchingDeployKeys<T extends { host: string }>(credentials: T[], repoUrl: string): T[] {
  const host = gitRepositoryHost(repoUrl);
  return host === "" ? [] : credentials.filter((credential) => credential.host === host);
}

/**
 * filterProjects narrows the list to the projects a search mentions, over name, company,
 * description, repository, addresses, package name and owner. An empty search lists everything.
 */
export function filterProjects(projects: Project[], search: string): Project[] {
  const needle = search.trim().toLowerCase();
  if (needle === "") return projects;
  return projects.filter((project) => {
    const r = project.resources;
    const haystack = [
      project.name,
      project.company_name ?? "",
      project.description,
      r.repo_url,
      r.repo_ref,
      ...r.deploy_urls,
      ...r.prod_urls,
      r.package_name,
      r.owner,
    ]
      .join("\n")
      .toLowerCase();
    return haystack.includes(needle);
  });
}

export function projectsPageReducer(state: ProjectsPageState, action: ProjectsPageAction): ProjectsPageState {
  switch (action.type) {
    case "dialogOpened":
      return {
        ...state,
        dialog: { open: true, editingId: action.project ? action.project.id : null },
        form: projectForm(action.project),
      };
    case "dialogClosed":
      return { ...state, dialog: closedDialog, form: emptyForm };
    case "formChanged": {
      let form = mergePatch(state.form, action.patch);
      // A key is bound to one host: when the repository moves to another host, the key chosen for
      // the old one no longer fits and is dropped rather than sent.
      if (
        action.patch.repoUrl !== undefined &&
        gitRepositoryHost(action.patch.repoUrl) !== gitRepositoryHost(state.form.repoUrl)
      ) {
        form = { ...form, repoCredential: "" };
      }
      return setSlice(state, "form", form);
    }
    case "searchChanged":
      return setSlice(state, "search", action.search);
  }
}
