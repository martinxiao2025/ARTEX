import type { ProjectResourceKey, ProjectResources } from "@/lib/types";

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
