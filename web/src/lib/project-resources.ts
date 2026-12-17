import type { Project, ProjectResourceKey, ProjectResources, TaskCategory, TaskScopeEntryInput } from "@/lib/types";

// The keys of a project's resources (ProjectResources), in the order the project form shows them. A task
// category names the keys it expects a project to carry; the server validates the same list (ProjectResourceKeys
// in db/projects.go). Pure data, so forms and their tests can read it without the translations.
export const PROJECT_RESOURCE_KEYS = [
  "repo_url",
  "repo_ref",
  "repo_credential_id",
  "deploy_urls",
  "prod_urls",
  "package_name",
  "owner",
  "contact",
] as const satisfies readonly ProjectResourceKey[];

// The English source strings of the resources' names, the ones the project form shows; translate with t().
export const PROJECT_RESOURCE_LABELS: Record<ProjectResourceKey, string> = {
  repo_url: "Repository",
  repo_ref: "Branch or tag",
  repo_credential_id: "Deploy key",
  deploy_urls: "Deployment addresses",
  prod_urls: "Production addresses",
  package_name: "Package name",
  owner: "Owner",
  contact: "Contact",
};

/** projectHasResource reports whether a project carries a resource of the catalog, by the server's rule. */
export function projectHasResource(project: Project, key: ProjectResourceKey): boolean {
  const r: ProjectResources = project.resources;
  switch (key) {
    case "repo_url":
      return r.repo_url !== "";
    case "repo_ref":
      return r.repo_ref !== "";
    case "repo_credential_id":
      return r.repo_credential_id !== 0;
    case "deploy_urls":
      return r.deploy_urls.length > 0;
    case "prod_urls":
      return r.prod_urls.length > 0;
    case "package_name":
      return r.package_name !== "";
    case "owner":
      return r.owner !== "";
    case "contact":
      return r.contact !== "";
  }
}

/**
 * missingProjectResources lists, in the category's order, the resources a category requires that the project of
 * its task does not carry. A category that is only a label requires nothing, and without a project nothing is carried.
 */
export function missingProjectResources(
  category: TaskCategory | undefined,
  project: Project | undefined,
): ProjectResourceKey[] {
  return (category?.resource_fields ?? [])
    .filter((field) => field.required && !(project && projectHasResource(project, field.key)))
    .map((field) => field.key);
}

/**
 * ScopeProposal is one address of a project as a scope entry, with whether the operator ticked it and which
 * resource it came from.
 */
export type ScopeProposal = TaskScopeEntryInput & { enabled: boolean; source: "deploy" | "prod" | "package" };

function isIPLiteral(host: string): boolean {
  return /^\d{1,3}(?:\.\d{1,3}){3}$/.test(host) || host.includes(":");
}

/**
 * scopeProposalFor is the scope entry one address of a project becomes: an IP literal is that address, any other
 * host is that host alone, never its parent domain and never the path. An address that names no host is not proposed.
 */
export function scopeProposalFor(address: string): TaskScopeEntryInput | null {
  const trimmed = address.trim();
  if (trimmed === "") return null;
  let parsed: URL;
  try {
    parsed = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`);
  } catch {
    return null;
  }
  // An IPv6 host keeps its brackets in a URL's hostname.
  const host = parsed.hostname.toLowerCase().replace(/^\[|\]$/g, "");
  if (host === "") return null;
  return { kind: isIPLiteral(host) ? "ip" : "subdomain", value: host };
}

/**
 * projectScopeProposals are a project's resources as scope entries: deployment addresses ticked, production
 * addresses unticked (they are recorded for the operator and never proposed as scope by default), the package
 * name ticked. An address listed as both deployment and production is proposed once, unticked.
 */
export function projectScopeProposals(project: Project | null | undefined): ScopeProposal[] {
  const resources = project?.resources;
  if (!resources) return [];
  const out: ScopeProposal[] = [];
  const seen = new Set<string>();
  const add = (entry: TaskScopeEntryInput | null, enabled: boolean, source: ScopeProposal["source"]) => {
    if (!entry) return;
    const key = `${entry.kind} ${entry.value}`;
    if (seen.has(key)) return;
    seen.add(key);
    out.push({ ...entry, enabled, source });
  };
  for (const address of resources.prod_urls ?? []) add(scopeProposalFor(address), false, "prod");
  for (const address of resources.deploy_urls ?? []) add(scopeProposalFor(address), true, "deploy");
  if (resources.package_name) add({ kind: "app", value: resources.package_name }, true, "package");
  return out;
}
