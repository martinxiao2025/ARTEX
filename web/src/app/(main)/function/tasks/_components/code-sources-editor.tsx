"use client";

import * as React from "react";

import { PlusIcon, TrashIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { t } from "@/i18n";
import { formatBytes } from "@/lib/format";
import type { GitCredential } from "@/lib/types";

import {
  archiveCheckoutName,
  type CodeSourceArchiveDraft,
  type CodeSourceDraft,
  type CreateTaskSheetAction,
  sshHost,
} from "../_state/create-task-sheet.reducer";

// Archive types the platform unpacks; matches codesource.ArchiveExt.
const ARCHIVE_NAME = /\.(?:zip|tar|tgz|tar\.gz)$/i;
// One uploaded archive; matches codesource.MaxUploadBytes.
const MAX_ARCHIVE_BYTES = 256 * 1024 * 1024;
// A checkout directory name; matches codesource.CheckDirName.
const DIR_NAME = /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/;

/** duplicateNames lists the checkout names given twice, up to case: they would be one directory on some file systems. */
function duplicateNames(sources: CodeSourceDraft[], archives: CodeSourceArchiveDraft[]): string[] {
  const seen = new Set<string>();
  const twice = new Set<string>();
  for (const name of [...sources.map((s) => s.name), ...archives.map((a) => a.name)]) {
    const key = name.trim().toLowerCase();
    if (key === "") continue;
    if (seen.has(key)) twice.add(key);
    seen.add(key);
  }
  return [...twice];
}

type CodeSourcesFieldProps = {
  sources: CodeSourceDraft[];
  archives: CodeSourceArchiveDraft[];
  credentials: GitCredential[];
  dispatch: React.Dispatch<CreateTaskSheetAction>;
};

// CodeSourcesField is the "Code sources" field of the create-task sheet: the Git repositories the task
// audits, each with the deploy key it fetches with, and archives uploaded with the creation for code that
// has no reachable Git host. The platform puts all of it into the task sandbox before the first agent round.
export function CodeSourcesField({ sources, archives, credentials, dispatch }: CodeSourcesFieldProps) {
  const fileInputRef = React.useRef<HTMLInputElement>(null);
  const historyCheckboxId = React.useId();

  // draftID tells two rows added in the same millisecond apart.
  const draftID = () => `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;

  function pickArchives(files: FileList | null) {
    const picked: CodeSourceArchiveDraft[] = [];
    for (const file of Array.from(files ?? [])) {
      if (!ARCHIVE_NAME.test(file.name)) {
        toast.error(t("{name} is not a .zip, a .tar, a .tar.gz or a .tgz archive.", { name: file.name }));
        continue;
      }
      if (file.size > MAX_ARCHIVE_BYTES) {
        toast.error(t("{name} exceeds the 256 MiB upload limit.", { name: file.name }));
        continue;
      }
      picked.push({
        id: draftID(),
        name: archiveCheckoutName(file.name),
        file,
      });
    }
    if (picked.length > 0) dispatch({ type: "codeArchivesAdded", archives: picked });
    if (fileInputRef.current) fileInputRef.current.value = ""; // allow re-picking the same file
  }

  const twice = duplicateNames(sources, archives);

  return (
    <div className="grid gap-2">
      <FieldLabel htmlFor="task-code-sources">{t("Code sources (optional)")}</FieldLabel>
      <div id="task-code-sources" className="grid gap-2">
        {sources.map((source, i) => {
          // A deploy key is bound to one host: only the keys of this repository's host can fetch it.
          const host = sshHost(source.url);
          const keys = host ? credentials.filter((c) => c.host === host) : credentials;
          return (
            <div key={source.id} className="grid gap-2 rounded-lg border p-3">
              <div className="flex gap-2">
                <Input
                  aria-label={t("Repository URL")}
                  className="flex-1"
                  placeholder={t(
                    "Repository, e.g. git@gitlab.example.com:group/shop.git or https://github.com/org/shop",
                  )}
                  value={source.url}
                  onChange={(e) => dispatch({ type: "codeSourceChanged", index: i, patch: { url: e.target.value } })}
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t("Remove repository")}
                  onClick={() => dispatch({ type: "codeSourceRemoved", index: i })}
                >
                  <TrashIcon />
                </Button>
              </div>
              <div className="grid gap-2 sm:grid-cols-[1fr_1fr_minmax(10rem,1fr)_auto]">
                <Input
                  aria-label={t("Branch or tag")}
                  placeholder={t("Branch or tag (optional)")}
                  value={source.ref}
                  onChange={(e) => dispatch({ type: "codeSourceChanged", index: i, patch: { ref: e.target.value } })}
                />
                <Input
                  aria-label={t("Checkout name")}
                  placeholder={t("Checkout name (optional)")}
                  value={source.name}
                  onChange={(e) => dispatch({ type: "codeSourceChanged", index: i, patch: { name: e.target.value } })}
                />
                <NativeSelect
                  aria-label={t("Deploy key")}
                  className="w-full"
                  disabled={!host}
                  value={source.credentialId}
                  onChange={(e) =>
                    dispatch({ type: "codeSourceChanged", index: i, patch: { credentialId: e.target.value } })
                  }
                >
                  <NativeSelectOption value="">
                    {host ? t("No deploy key") : t("Public repository (no key)")}
                  </NativeSelectOption>
                  {keys.map((c) => (
                    <NativeSelectOption key={c.id} value={String(c.id)}>
                      {c.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
                <div className="flex items-center gap-2 whitespace-nowrap text-sm">
                  <Checkbox
                    id={`${historyCheckboxId}-${source.id}`}
                    checked={source.fullHistory}
                    onCheckedChange={(v) =>
                      dispatch({ type: "codeSourceChanged", index: i, patch: { fullHistory: v === true } })
                    }
                  />
                  <label htmlFor={`${historyCheckboxId}-${source.id}`}>{t("Full history")}</label>
                </div>
              </div>
              {host && keys.length === 0 ? (
                <p className="text-amber-600 text-xs dark:text-amber-400">
                  {t(
                    "No deploy key for {host} yet. Add one under Git SSH keys, or the task cannot fetch this repository.",
                    { host },
                  )}
                </p>
              ) : null}
            </div>
          );
        })}

        {archives.length > 0 ? (
          <div className="grid gap-2 rounded-lg border border-dashed p-3">
            {archives.map((archive) => (
              <div key={archive.id} className="flex items-center gap-2">
                <Input
                  aria-label={t("Checkout name")}
                  className="max-w-60"
                  title={t("Checkout name")}
                  aria-invalid={!DIR_NAME.test(archive.name)}
                  value={archive.name}
                  onChange={(e) =>
                    dispatch({ type: "codeArchiveChanged", id: archive.id, patch: { name: e.target.value } })
                  }
                />
                <span className="min-w-0 flex-1 truncate text-muted-foreground text-sm">
                  {archive.file.name} ({formatBytes(archive.file.size)})
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t("Remove archive")}
                  onClick={() => dispatch({ type: "codeArchiveRemoved", id: archive.id })}
                >
                  <TrashIcon />
                </Button>
              </div>
            ))}
            <p className="text-muted-foreground text-xs">
              {t(
                "Each archive is unpacked into the sandbox under the name on its left. Once the task exists, upload the fixed code on its Code sources tab.",
              )}
            </p>
          </div>
        ) : null}

        {sources.length === 0 && archives.length === 0 ? (
          <p className="text-muted-foreground text-xs">
            {t("No code source: the agents audit the running application only, as before.")}
          </p>
        ) : null}
        {twice.length > 0 ? (
          <p className="text-amber-600 text-xs dark:text-amber-400">
            {t("These checkout names are given twice: {names}. Give each code source its own name.", {
              names: twice.join(", "),
            })}
          </p>
        ) : null}

        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => dispatch({ type: "codeSourceAdded", id: draftID() })}
          >
            <PlusIcon className="size-4" /> {t("Add repository")}
          </Button>
          <Button type="button" size="sm" variant="outline" onClick={() => fileInputRef.current?.click()}>
            <UploadIcon className="size-4" /> {t("Upload archive")}
          </Button>
          <input
            ref={fileInputRef}
            type="file"
            multiple
            hidden
            accept=".zip,.tar,.tgz,.tar.gz"
            onChange={(e) => pickArchives(e.target.files)}
          />
        </div>
      </div>
      <FieldDescription>
        {t(
          "Code the agents audit inside the task sandbox before they start: Git repositories are fetched with the selected deploy key and pinned to the commit they meet, archives are unpacked. After a fix, fetch again or upload the fixed code and retest against it. The Git server is reached for the fetch only; it is not a target of the task.",
        )}
      </FieldDescription>
    </div>
  );
}
