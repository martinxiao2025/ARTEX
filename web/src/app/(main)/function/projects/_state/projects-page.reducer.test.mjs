import {
  filterProjects,
  gitRepositoryHost,
  initialProjectsPageState,
  joinLines,
  matchingDeployKeys,
  projectForm,
  projectPayload,
  projectsPageReducer,
  splitLines,
} from "./projects-page.reducer.ts";
import assert from "node:assert/strict";
import test from "node:test";

const reduce = (actions, state = initialProjectsPageState) => actions.reduce(projectsPageReducer, state);

const stored = {
  id: 7,
  name: "Billing Portal",
  company_id: 3,
  company_name: "Acme",
  description: "the billing system",
  resources: {
    repo_url: "git@gitlab.corp.example:acme/billing.git",
    repo_ref: "main",
    repo_credential_id: 12,
    deploy_urls: ["https://billing.example.com/", "billing.example.com"],
    prod_urls: ["billing.acme.invalid"],
    package_name: "com.acme.billing",
    owner: "Alice",
    contact: "alice@example.com",
  },
  created_at: "2026-12-17T00:00:00Z",
  updated_at: "2026-12-17T00:00:00Z",
};

test("gitRepositoryHost reads the host of every repository form the way deploy keys are registered", () => {
  assert.equal(gitRepositoryHost(" git@gitlab.corp.example:acme/app.git "), "gitlab.corp.example");
  assert.equal(gitRepositoryHost("ssh://git@GitLab.Corp.Example:2224/acme/app.git"), "gitlab.corp.example");
  assert.equal(gitRepositoryHost("git+ssh://git@host.example/group/repo.git"), "host.example");
  assert.equal(gitRepositoryHost("https://GitHub.com/acme/app.git"), "github.com");
  assert.equal(gitRepositoryHost("http://203.0.113.10:3000/acme/app.git"), "203.0.113.10");
  assert.equal(gitRepositoryHost("ssh://git@[2001:db8::1]/acme/app.git"), "2001:db8::1");
  // Nothing is offered for a field that does not name a repository.
  assert.equal(gitRepositoryHost(""), "");
  assert.equal(gitRepositoryHost("file:///srv/app"), "");
  assert.equal(gitRepositoryHost("not a url"), "");
});

test("the dialog opens empty for a new project and from the stored one for an edit", () => {
  const added = reduce([{ type: "dialogOpened" }]);
  assert.deepEqual(added.dialog, { open: true, editingId: null });
  assert.deepEqual(added.form, {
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
  });

  const edited = reduce([{ type: "dialogOpened", project: stored }], added);
  assert.deepEqual(edited.dialog, { open: true, editingId: 7 });
  assert.deepEqual(edited.form, {
    name: "Billing Portal",
    company: "3",
    description: "the billing system",
    repoUrl: "git@gitlab.corp.example:acme/billing.git",
    repoRef: "main",
    repoCredential: "12",
    deployUrls: "https://billing.example.com/\nbilling.example.com",
    prodUrls: "billing.acme.invalid",
    packageName: "com.acme.billing",
    owner: "Alice",
    contact: "alice@example.com",
  });
  // A standalone project with no repository and no addresses opens with those fields empty.
  const bare = projectForm({
    ...stored,
    company_id: null,
    resources: {
      repo_url: "",
      repo_ref: "",
      repo_credential_id: 0,
      deploy_urls: [],
      prod_urls: [],
      package_name: "",
      owner: "",
      contact: "",
    },
  });
  // Apart from its own name and description, it opens as the empty form.
  assert.deepEqual({ ...bare, name: "", description: "" }, projectForm());

  const closed = reduce([{ type: "dialogClosed" }], edited);
  assert.equal(closed.dialog, initialProjectsPageState.dialog);
  assert.equal(closed.form, initialProjectsPageState.form);
});

test("the payload sends trimmed values, no company as null and no key as 0, and round-trips", () => {
  const form = {
    ...projectForm(stored),
    name: "  Billing Portal  ",
    company: "",
    repoCredential: "",
    deployUrls: " https://a.example.com/ \r\n\n a.example.com \n",
    owner: " Alice ",
  };
  assert.deepEqual(projectPayload(form), {
    name: "Billing Portal",
    company_id: null,
    description: "the billing system",
    resources: {
      repo_url: "git@gitlab.corp.example:acme/billing.git",
      repo_ref: "main",
      repo_credential_id: 0,
      deploy_urls: ["https://a.example.com/", "a.example.com"],
      prod_urls: ["billing.acme.invalid"],
      package_name: "com.acme.billing",
      owner: "Alice",
      contact: "alice@example.com",
    },
  });
  assert.deepEqual(projectPayload(projectForm(stored)), {
    name: stored.name,
    company_id: 3,
    description: stored.description,
    resources: stored.resources,
  });
});

test("a repository that moves to another host drops the key chosen for the old one; a small edit keeps it", () => {
  const opened = reduce([{ type: "dialogOpened", project: stored }]);
  assert.equal(opened.form.repoCredential, "12");

  const sameHost = reduce(
    [{ type: "formChanged", patch: { repoUrl: "git@gitlab.corp.example:acme/billing-v2.git" } }],
    opened,
  );
  assert.equal(sameHost.form.repoCredential, "12");
  // Editing the ref or another field is not a move either.
  assert.equal(reduce([{ type: "formChanged", patch: { repoRef: "release" } }], opened).form.repoCredential, "12");

  const moved = reduce([{ type: "formChanged", patch: { repoUrl: "https://github.com/acme/billing.git" } }], opened);
  assert.equal(moved.form.repoCredential, "");
  assert.equal(moved.form.repoRef, "main");
  // Clearing the repository drops the key too.
  assert.equal(reduce([{ type: "formChanged", patch: { repoUrl: "" } }], opened).form.repoCredential, "");
  // A move back does not bring the old key back.
  const back = reduce([{ type: "formChanged", patch: { repoUrl: stored.resources.repo_url } }], moved);
  assert.equal(back.form.repoCredential, "");
});

test("matchingDeployKeys offers only the keys registered for the repository's host", () => {
  const keys = [
    { id: 12, host: "gitlab.corp.example" },
    { id: 13, host: "github.com" },
    { id: 14, host: "gitlab.corp.example" },
  ];
  assert.deepEqual(
    matchingDeployKeys(keys, "ssh://git@gitlab.corp.example:2224/acme/app.git").map((k) => k.id),
    [12, 14],
  );
  assert.deepEqual(
    matchingDeployKeys(keys, "https://github.com/acme/app.git").map((k) => k.id),
    [13],
  );
  assert.deepEqual(matchingDeployKeys(keys, ""), []);
  assert.deepEqual(matchingDeployKeys(keys, "not a url"), []);
});

test("filterProjects matches over every resource field and lists everything for a blank search", () => {
  const other = {
    ...stored,
    id: 8,
    name: "Mobile app",
    company_id: null,
    company_name: undefined,
    description: "",
    resources: {
      repo_url: "https://github.com/acme/mobile",
      repo_ref: "release",
      repo_credential_id: 0,
      deploy_urls: [],
      prod_urls: ["mobile.example.invalid"],
      package_name: "com.acme.app",
      owner: "Bob",
      contact: "bob@example.invalid",
    },
  };
  const projects = [stored, other];
  assert.deepEqual(filterProjects(projects, "   "), projects);
  assert.deepEqual(filterProjects(projects, "billing"), projects.slice(0, 1));
  assert.deepEqual(filterProjects(projects, "ACME"), projects);
  assert.deepEqual(filterProjects(projects, "acme.invalid"), projects.slice(0, 1));
  assert.deepEqual(filterProjects(projects, "alice"), projects.slice(0, 1));
  assert.deepEqual(filterProjects(projects, "com.acme.app"), projects.slice(1));
  assert.deepEqual(filterProjects(projects, "example.invalid"), projects.slice(1));
  assert.deepEqual(filterProjects(projects, "GitHub"), projects.slice(1));
  assert.deepEqual(filterProjects(projects, "release"), projects.slice(1));
  assert.deepEqual(filterProjects(projects, "no such project"), []);
  const searched = reduce([{ type: "searchChanged", search: "billing" }], initialProjectsPageState);
  assert.equal(searched.search, "billing");
  assert.equal(reduce([{ type: "searchChanged", search: "billing" }], searched), searched);
});

test("multi-line fields drop blank lines and trim; an empty list is an empty field", () => {
  assert.deepEqual(splitLines(" a.example.com \r\n\r\n  \nhttps://b.example.com/\n"), [
    "a.example.com",
    "https://b.example.com/",
  ]);
  assert.deepEqual(splitLines(""), []);
  assert.equal(joinLines(["a", "b"]), "a\nb");
  assert.equal(joinLines([]), "");
  assert.equal(joinLines(undefined), "");
});
