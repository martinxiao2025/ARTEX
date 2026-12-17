"use client";

import * as React from "react";

import { Checkbox } from "@/components/ui/checkbox";
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxItem,
  ComboboxList,
  ComboboxValue,
} from "@/components/ui/combobox";
import { t } from "@/i18n";
import type { ScopeProposal } from "@/lib/project-resources";
import { PROJECT_RESOURCE_LABELS } from "@/lib/project-resources";
import type { Project, TaskScopeKind } from "@/lib/types";

// The English source strings naming what one scope entry is, the task assets page's terms; translate with t().
const SCOPE_KIND_LABELS: Record<TaskScopeKind, string> = {
  root_domain: "Root domain",
  subdomain: "Subdomain",
  ip: "IP",
  cidr: "CIDR",
  app: "App",
};

// ProjectPicker is the single-project picker of the create-task form. It only searches: a project carries
// validated resources and is created on the projects page, never on the fly.
export function ProjectPicker({
  projects,
  value,
  onValueChange,
  portalContainer,
  inputId,
}: {
  projects: Project[];
  value: number | undefined;
  onValueChange: (project: Project | null) => void;
  portalContainer?: React.RefObject<HTMLElement | null>;
  inputId: string;
}) {
  const [inputValue, setInputValue] = React.useState("");
  const byID = React.useMemo(() => new Map(projects.map((project) => [String(project.id), project])), [projects]);
  const selected = value === undefined ? undefined : byID.get(String(value));

  return (
    <Combobox
      items={projects.map((project) => String(project.id))}
      itemToStringValue={(id) => byID.get(id)?.name ?? id}
      multiple
      value={selected ? [String(value)] : []}
      onValueChange={(next: string[]) => {
        // Single select: keep the most recently chosen one; removing the chip clears the project.
        const last = next[next.length - 1];
        onValueChange(last ? (byID.get(last) ?? null) : null);
        setInputValue("");
      }}
      inputValue={inputValue}
      onInputValueChange={setInputValue}
    >
      <ComboboxChips>
        <ComboboxValue>{selected ? <ComboboxChip>{selected.name}</ComboboxChip> : null}</ComboboxValue>
        <ComboboxChipsInput id={inputId} placeholder={selected ? "" : t("Search projects")} />
      </ComboboxChips>
      <ComboboxContent portalContainer={portalContainer}>
        <ComboboxList>
          {(id: string) => (
            <ComboboxItem key={id} value={id}>
              {byID.get(id)?.name ?? id}
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
}

// ProjectScopeCard shows what a chosen project brings to the task: the resources it records, and its
// addresses as scope entries for the operator to tick. Nothing here is a grant; the ticked entries are
// written as operator-approved scope only when the task is created.
export function ProjectScopeCard({
  project,
  proposals,
  onToggle,
}: {
  project: Project;
  proposals: ScopeProposal[];
  onToggle: (index: number, enabled: boolean) => void;
}) {
  const ids = React.useId();
  const resources = project.resources;
  const rows = (
    [
      [t("Company"), project.company_name ?? ""],
      [t(PROJECT_RESOURCE_LABELS.repo_url), resources.repo_url],
      [t(PROJECT_RESOURCE_LABELS.repo_ref), resources.repo_ref],
      [t(PROJECT_RESOURCE_LABELS.package_name), resources.package_name],
      [t(PROJECT_RESOURCE_LABELS.owner), resources.owner],
      [t(PROJECT_RESOURCE_LABELS.contact), resources.contact],
    ] as [string, string][]
  ).filter(([, value]) => value !== "");

  return (
    <div className="grid gap-3 rounded-lg border p-3 text-sm">
      {rows.length > 0 && (
        <dl className="grid gap-1 sm:grid-cols-[auto_1fr] sm:gap-x-3">
          {rows.map(([label, value]) => (
            <React.Fragment key={label}>
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="break-all">{value}</dd>
            </React.Fragment>
          ))}
        </dl>
      )}
      <div>
        <div className="font-medium">{t("Proposed scope")}</div>
        <p className="text-muted-foreground">
          {t(
            "Tick the addresses this task may test. They become operator-approved scope when the task is created; production addresses stay unticked unless you tick them yourself.",
          )}
        </p>
        {proposals.length === 0 ? (
          <p className="text-muted-foreground">
            {t("The project records no address and no package name, so nothing is proposed as scope.")}
          </p>
        ) : (
          <ul className="mt-2 grid gap-1.5">
            {proposals.map((proposal, index) => {
              const id = `${ids}-${index}`;
              return (
                <li key={`${proposal.kind} ${proposal.value}`}>
                  <label htmlFor={id} className="flex flex-wrap items-center gap-2">
                    <Checkbox
                      id={id}
                      checked={proposal.enabled}
                      onCheckedChange={(checked) => onToggle(index, checked === true)}
                    />
                    <span className="font-mono">{proposal.value}</span>
                    <span className="text-muted-foreground">{t(SCOPE_KIND_LABELS[proposal.kind])}</span>
                    {proposal.source === "prod" && (
                      <span className="rounded bg-muted px-1.5 py-0.5 text-muted-foreground">
                        {t("Production address")}
                      </span>
                    )}
                  </label>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </div>
  );
}
