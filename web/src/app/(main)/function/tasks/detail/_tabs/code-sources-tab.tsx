"use client";

import * as React from "react";

import { CircleAlertIcon, RefreshCwIcon, TrashIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { formatBytes, formatShortDateTime } from "@/lib/format";
import { setVisibleInterval } from "@/lib/polling";
import type { CodeSource, CodeSourceRevision, CodeSourceStatus } from "@/lib/types";

import {
  canRefetch,
  codeSourcesTabReducer,
  initialCodeSourcesTabState,
  inProgress,
  shortCommit,
} from "../_state/code-sources-tab.reducer";

// Archive types the platform unpacks; matches codesource.ArchiveExt.
const ARCHIVE_NAME = /\.(?:zip|tar|tgz|tar\.gz)$/i;
// How many changed paths a revision lists; the rest are counted.
const MAX_SHOWN_PATHS = 8;

// fetchHint says what to do about a failed fetch, from the cause the platform recorded.
function fetchHint(code: string | undefined): string {
  switch (code) {
    case "sandbox":
      return t(
        "The task sandbox is not available, and code is only put in place inside it. Check the sandbox settings.",
      );
    case "worker_image":
      return t("The worker image is older than code sources. Rebuild it, then fetch again.");
    case "auth":
      return t(
        "The Git server asked for credentials it did not accept. Over HTTPS only a public repository can be read: for a private one use an SSH URL with a deploy key. A refused deploy key needs its public key installed on the Git server, or another key chosen.",
      );
    case "not_found":
      return t("The repository was not found. Check the URL and that the key may read it.");
    case "ref":
      return t("The branch or tag does not exist on the repository.");
    case "credential":
      return t("The deploy key is missing or unusable. Register it again under Git SSH keys.");
    case "host_key":
      return t(
        "The server presented another host key than the pinned one. If its key rotated, replace the pin under Git SSH keys.",
      );
    case "egress":
      return t("The Git host is outside what the task sandbox may reach. Check the task's scope settings.");
    case "egress_private":
    case "egress_management":
      return t("The Git host resolves to a private or protected address the task sandbox may not reach.");
    case "egress_dns":
      return t("The Git host could not be resolved from the task sandbox.");
    case "proxy":
      return t("The egress proxy refused the connection. Check the sandbox's proxy settings.");
    case "unreachable":
      return t("The Git host could not be reached from the task sandbox.");
    case "timeout":
    case "cancelled":
      return t("The fetch did not finish in time or was cancelled. Fetch again.");
    case "upload":
      return t("The archive could not be unpacked. Pack it as a .zip, a .tar or a .tar.gz and upload it again.");
    default:
      return t("The fetch failed. Fetch again, or read the task's activity for what was reported.");
  }
}

function StatusBadge({ status }: { status: CodeSourceStatus }) {
  switch (status) {
    case "ready":
      return <Badge>{t("Ready")}</Badge>;
    case "fetching":
      return (
        <Badge variant="secondary">
          <Spinner data-icon="inline-start" />
          {t("Fetching…")}
        </Badge>
      );
    case "pending":
      return <Badge variant="outline">{t("Waiting")}</Badge>;
    default:
      return <Badge variant="destructive">{t("Failed")}</Badge>;
  }
}

function ChangedFiles({ revision }: { revision: CodeSourceRevision }) {
  if (revision.changed_files < 0) return null;
  if (revision.changed_files === 0) return <span className="text-muted-foreground text-xs">{t("Unchanged")}</span>;
  const previous = revision.previous_commit ? shortCommit(revision.previous_commit) : `#${revision.revision - 1}`;
  const paths = revision.changed_paths ?? [];
  return (
    <span className="text-muted-foreground text-xs">
      {t("{count} file(s) changed since {previous}", { count: revision.changed_files, previous })}
      {paths.length > 0 ? (
        <>
          {": "}
          <code title={paths.join("\n")}>
            {paths.slice(0, MAX_SHOWN_PATHS).join(", ")}
            {paths.length > MAX_SHOWN_PATHS ? `, +${paths.length - MAX_SHOWN_PATHS}` : ""}
          </code>
        </>
      ) : null}
    </span>
  );
}

// CodeSourcesTab: the code the task audits, as the platform put it into the task sandbox: what is in
// place, what the last fetch changed, and how to fetch again or upload the fixed code for a retest.
export function CodeSourcesTab({ taskId }: { taskId: string }) {
  const [state, dispatch] = React.useReducer(codeSourcesTabReducer, initialCodeSourcesTabState);
  const { items, error } = state;
  // The source whose fetch or upload was just asked for, until the list shows it.
  const [busyID, setBusyID] = React.useState<number | null>(null);
  // An archive picked as a new source, with the name it is unpacked under, until it is uploaded.
  const [picked, setPicked] = React.useState<{ file: File; name: string } | null>(null);
  const newInputRef = React.useRef<HTMLInputElement>(null);

  const load = React.useCallback(() => {
    api
      .taskCodeSources(taskId)
      .then((r) => {
        dispatch({ type: "listLoaded", items: r });
        setBusyID((id) => (id !== null && r.some((src) => src.id === id && inProgress(src)) ? id : null));
      })
      .catch((e) => dispatch({ type: "failed", error: (e as Error).message }));
  }, [taskId]);

  const working = items?.some(inProgress) ?? false;
  React.useEffect(() => setVisibleInterval(load, working ? 2000 : 15000), [load, working]);

  async function refetch(src: CodeSource) {
    setBusyID(src.id);
    try {
      const r = await api.fetchTaskCodeSource(taskId, src.id);
      toast.success(
        r.resumes_task
          ? t("Fetching {name}; the task is paused until its checkout is in place.", { name: src.name })
          : t("Fetching {name}", { name: src.name }),
      );
    } catch (e) {
      setBusyID(null);
      toast.error(t("Fetch failed: {error}", { error: (e as Error).message }));
    }
    load();
  }

  async function upload(file: File, name: string | undefined) {
    try {
      const r = await api.uploadTaskCodeSource(taskId, file, name);
      setBusyID(r.id);
      toast.success(
        r.resumes_task
          ? t("Unpacking {name}; the task is paused until its checkout is in place.", { name: r.name })
          : t("Unpacking {name}", { name: r.name }),
      );
    } catch (e) {
      toast.error(t("Upload failed: {error}", { error: (e as Error).message }));
      return;
    }
    setPicked(null);
    load();
  }

  function isArchive(file: File): boolean {
    if (ARCHIVE_NAME.test(file.name)) return true;
    toast.error(t("{name} is not a .zip, a .tar, a .tar.gz or a .tgz archive.", { name: file.name }));
    return false;
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex flex-wrap items-center justify-between gap-2">
          <span>{t("Code sources")}</span>
          <Button size="sm" variant="outline" onClick={() => newInputRef.current?.click()}>
            <UploadIcon data-icon="inline-start" />
            {t("Upload archive")}
          </Button>
          <input
            ref={newInputRef}
            type="file"
            hidden
            accept=".zip,.tar,.tgz,.tar.gz"
            aria-label={t("Upload archive")}
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file && isArchive(file)) {
                setPicked({ file, name: file.name.replace(ARCHIVE_NAME, "") });
              }
              e.target.value = ""; // allow re-picking the same file
            }}
          />
        </CardTitle>
        <CardDescription>
          {t(
            "Code the agents audit, at /workspace/sources inside the task sandbox. The platform fetches each repository and unpacks each archive; a fetch after a fix becomes the next revision and keeps the previous one beside it for a retest.",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {error ? <p className="text-destructive text-sm">{error}</p> : null}
        {picked ? (
          <div className="flex flex-wrap items-center gap-2 rounded-lg border border-dashed p-3">
            <Input
              aria-label={t("Checkout name")}
              className="max-w-60"
              value={picked.name}
              onChange={(e) => setPicked({ ...picked, name: e.target.value })}
            />
            <span className="text-muted-foreground text-sm">
              {picked.file.name} ({formatBytes(picked.file.size)})
            </span>
            <Button
              size="sm"
              disabled={picked.name.trim() === ""}
              onClick={() => void upload(picked.file, picked.name.trim())}
            >
              {t("Upload")}
            </Button>
            <Button size="icon-sm" variant="ghost" aria-label={t("Remove archive")} onClick={() => setPicked(null)}>
              <TrashIcon />
            </Button>
          </div>
        ) : null}
        {items === null && !error ? <Skeleton className="h-24 w-full" /> : null}
        {items && items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t("No code sources")}</EmptyTitle>
              <EmptyDescription>
                {t(
                  "Declare repositories when creating a task, or upload an archive here for code that has no reachable Git host.",
                )}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : null}
        {items?.map((src) => {
          const rev = src.revisions[src.revisions.length - 1];
          const busy = busyID === src.id || inProgress(src);
          // What the upload button of an archive offers: the fixed code once a checkout is in place,
          // the same archive again while its first upload is still waiting to be unpacked.
          let uploadLabel = t("Upload again");
          if (rev) uploadLabel = t("Upload new version");
          if (busy) uploadLabel = t("Uploading…");
          return (
            <div key={src.id} className="flex flex-col gap-2 rounded-lg border p-4">
              <div className="flex flex-wrap items-center gap-2">
                <code className="font-medium text-sm">{src.name}</code>
                <Badge variant="outline">{src.kind === "upload" ? t("archive") : t("repository")}</Badge>
                <StatusBadge status={src.status} />
                <div className="ml-auto flex items-center gap-1">
                  {src.kind === "upload" ? (
                    <>
                      <Button
                        size="sm"
                        variant="outline"
                        title={
                          rev
                            ? t("Upload the fixed code under this name; it becomes the next revision.")
                            : t("Upload the archive again.")
                        }
                        disabled={busy}
                        onClick={() => document.getElementById(`code-source-upload-${src.id}`)?.click()}
                      >
                        <UploadIcon data-icon="inline-start" />
                        {uploadLabel}
                      </Button>
                      <input
                        id={`code-source-upload-${src.id}`}
                        type="file"
                        hidden
                        accept=".zip,.tar,.tgz,.tar.gz"
                        aria-label={t("Upload archive")}
                        onChange={(e) => {
                          const file = e.target.files?.[0];
                          if (file && isArchive(file)) void upload(file, src.name);
                          e.target.value = ""; // allow re-picking the same file
                        }}
                      />
                    </>
                  ) : (
                    <Button size="sm" variant="outline" disabled={!canRefetch(src)} onClick={() => void refetch(src)}>
                      {busy ? <Spinner data-icon="inline-start" /> : <RefreshCwIcon data-icon="inline-start" />}
                      {t("Fetch again")}
                    </Button>
                  )}
                </div>
              </div>
              {src.kind === "git" ? (
                <p className="text-muted-foreground text-xs">
                  <code className="font-mono">{src.url}</code>
                  {src.ref ? ` · ${src.ref}` : ""}
                  {src.credential_name ? ` · ${src.credential_name}` : ""}
                </p>
              ) : (
                <p className="text-muted-foreground text-xs">{t("Uploaded archive {name}", { name: src.url ?? "" })}</p>
              )}
              {rev ? (
                <p className="text-sm">
                  {t("In place: {revision}, {count} files ({size}), {time}", {
                    revision:
                      src.kind === "upload"
                        ? `#${rev.revision}`
                        : `#${rev.revision} · ${shortCommit(rev.commit)}${rev.ref ? ` · ${rev.ref}` : ""}`,
                    count: rev.file_count,
                    size: formatBytes(rev.size_bytes),
                    time: formatShortDateTime(rev.fetched_at),
                  })}
                  <code className="ml-2 font-mono text-muted-foreground text-xs">/workspace/sources/{src.name}</code>
                </p>
              ) : null}
              {src.error ? (
                <div className="flex flex-col gap-1 text-sm">
                  <p className="break-words text-destructive">
                    <CircleAlertIcon className="inline size-4" /> {src.error}
                  </p>
                  {rev ? (
                    <p className="text-muted-foreground text-xs">
                      {t("The last fetch failed; the checkout above is still in place.")}
                    </p>
                  ) : null}
                  <p className="text-muted-foreground text-xs">{fetchHint(src.error_code)}</p>
                </div>
              ) : null}
              {src.revisions.length > 1 ? (
                <details>
                  <summary className="cursor-pointer text-muted-foreground text-xs">
                    {t("{count} revisions", { count: src.revisions.length })}
                  </summary>
                  <ol className="mt-2 flex flex-col gap-1.5">
                    {[...src.revisions].reverse().map((r) => (
                      <li key={r.id} className="flex flex-wrap items-center gap-x-2 text-xs">
                        <span>
                          #{r.revision}
                          {src.kind === "git" ? ` · ${shortCommit(r.commit)}${r.ref ? ` · ${r.ref}` : ""}` : ""}
                        </span>
                        <span className="text-muted-foreground">
                          {t("{count} files", { count: r.file_count })} · {formatBytes(r.size_bytes)} ·{" "}
                          {formatShortDateTime(r.fetched_at)}
                        </span>
                        <ChangedFiles revision={r} />
                      </li>
                    ))}
                  </ol>
                </details>
              ) : null}
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}
