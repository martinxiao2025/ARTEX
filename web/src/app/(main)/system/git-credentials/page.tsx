"use client";

import * as React from "react";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileUpIcon, PencilIcon, PlusIcon, ShieldCheckIcon, TrashIcon } from "lucide-react";
import { toast } from "sonner";

import { CopyButton } from "@/components/copy-button";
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
import { Badge } from "@/components/ui/badge";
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
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { formatShortDateTime } from "@/lib/format";
import { writeQueryData } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import type { GitCredential, GitHostKey } from "@/lib/types";

import {
  gitCredentialPayload,
  gitCredentialsPageReducer,
  hostKeyPayload,
  initialGitCredentialsPageState,
  MAX_PRIVATE_KEY_BYTES,
  type PrivateKeyImportError,
} from "./_state/git-credentials-page.reducer";

const keysQuery = () => ({ queryKey: queryKeys.gitCredentials(), queryFn: () => api.gitCredentials() });
const hostKeysQuery = () => ({ queryKey: queryKeys.gitHostKeys(), queryFn: api.gitHostKeys });

/** importErrorText is the message shown for a key file that was refused. */
function importErrorText(error: PrivateKeyImportError): string {
  switch (error) {
    case "tooLarge":
      return t("The file is larger than {max} bytes", { max: MAX_PRIVATE_KEY_BYTES });
    case "empty":
      return t("The file is empty");
    case "binary":
      return t("The file is not a text private key (PuTTY .ppk files need converting with puttygen)");
  }
}

// firstKeyLine is the first known_hosts line of a pinned host key, for the table's one line.
function firstKeyLine(keys: string): string {
  return keys.split("\n").find((line) => line.trim() !== "") ?? "";
}

function DeployKeysTable({
  keys,
  onEdit,
  onDelete,
}: {
  keys: GitCredential[];
  onEdit: (credential: GitCredential) => void;
  onDelete: (credential: GitCredential) => void;
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("Name")}</TableHead>
          <TableHead>{t("Host")}</TableHead>
          <TableHead>{t("User")}</TableHead>
          <TableHead>{t("Fingerprint")}</TableHead>
          <TableHead>{t("Used by")}</TableHead>
          <TableHead>{t("Last used")}</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {keys.map((c) => (
          <TableRow key={c.id}>
            <TableCell className="font-medium">
              {c.name}
              {c.note ? <span className="text-muted-foreground text-xs">{c.note}</span> : null}
            </TableCell>
            <TableCell className="font-mono text-xs">{c.host}</TableCell>
            <TableCell className="font-mono text-xs">{c.username}</TableCell>
            <TableCell className="font-mono text-xs">{c.fingerprint}</TableCell>
            <TableCell>
              {c.in_use > 0 ? (
                <Badge variant="secondary">{t("{count} code source(s) or project(s)", { count: c.in_use })}</Badge>
              ) : (
                <span className="text-muted-foreground text-xs">{t("not in use")}</span>
              )}
            </TableCell>
            <TableCell className="text-xs">
              {c.last_used_at ? formatShortDateTime(c.last_used_at) : t("never")}
            </TableCell>
            <TableCell>
              <div className="flex items-center justify-end gap-1">
                <CopyButton
                  size="icon-sm"
                  className="size-7"
                  text={c.public_key}
                  label={null}
                  ariaLabel={t("Copy public key")}
                  successMessage={t("Public key copied")}
                />
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="size-7"
                  aria-label={t("Edit deploy key")}
                  onClick={() => onEdit(c)}
                >
                  <PencilIcon />
                </Button>
                {c.in_use > 0 ? (
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    className="size-7"
                    disabled
                    title={t("A key a code source or project still uses cannot be deleted")}
                  >
                    <TrashIcon />
                  </Button>
                ) : (
                  <AlertDialog>
                    <AlertDialogTrigger asChild>
                      <Button size="icon-sm" variant="ghost" className="size-7" aria-label={t("Delete deploy key")}>
                        <TrashIcon />
                      </Button>
                    </AlertDialogTrigger>
                    <AlertDialogContent>
                      <AlertDialogHeader>
                        <AlertDialogTitle>{t("Delete deploy key {name}?", { name: c.name })}</AlertDialogTitle>
                        <AlertDialogDescription>
                          {t(
                            "Code sources and projects that name this key will no longer be able to fetch their code. This cannot be undone.",
                          )}
                        </AlertDialogDescription>
                      </AlertDialogHeader>
                      <AlertDialogFooter>
                        <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
                        <AlertDialogAction onClick={() => onDelete(c)}>{t("Delete")}</AlertDialogAction>
                      </AlertDialogFooter>
                    </AlertDialogContent>
                  </AlertDialog>
                )}
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function HostKeysTable({
  keys,
  onReplace,
  onRemove,
}: {
  keys: GitHostKey[];
  onReplace: (key: GitHostKey) => void;
  onRemove: (key: GitHostKey) => void;
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("Server")}</TableHead>
          <TableHead>{t("Pinned by")}</TableHead>
          <TableHead>{t("Updated")}</TableHead>
          <TableHead>{t("Key")}</TableHead>
          <TableHead className="w-0" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {keys.map((k) => (
          <TableRow key={`${k.host}:${k.port}`}>
            <TableCell className="font-mono text-xs">
              {k.host}
              {k.port !== 22 ? `:${k.port}` : ""}
            </TableCell>
            <TableCell>
              {k.set_by === "auto" ? (
                <Badge variant="outline">
                  <ShieldCheckIcon data-icon="inline-start" />
                  {t("first fetch")}
                </Badge>
              ) : (
                <span className="text-xs">{k.set_by || t("operator")}</span>
              )}
            </TableCell>
            <TableCell className="text-xs">{formatShortDateTime(k.updated_at, { year: true })}</TableCell>
            <TableCell className="max-w-72">
              <code className="block truncate font-mono text-xs" title={k.keys}>
                {firstKeyLine(k.keys)}
              </code>
            </TableCell>
            <TableCell>
              <div className="flex items-center justify-end gap-1">
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="size-7"
                  aria-label={t("Replace host key")}
                  title={t("Replace host key")}
                  onClick={() => onReplace(k)}
                >
                  <PencilIcon />
                </Button>
                <AlertDialog>
                  <AlertDialogTrigger asChild>
                    <Button size="icon-sm" variant="ghost" className="size-7" aria-label={t("Remove host key")}>
                      <TrashIcon />
                    </Button>
                  </AlertDialogTrigger>
                  <AlertDialogContent>
                    <AlertDialogHeader>
                      <AlertDialogTitle>{t("Remove the host key of {host}?", { host: k.host })}</AlertDialogTitle>
                      <AlertDialogDescription>
                        {t(
                          "The next fetch of this server trusts whichever key it presents and pins that. Do this only when the server's key changed and you cannot obtain its new key.",
                        )}
                      </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                      <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
                      <AlertDialogAction onClick={() => onRemove(k)}>{t("Remove")}</AlertDialogAction>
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

export default function GitCredentialsPage() {
  const [state, dispatch] = React.useReducer(gitCredentialsPageReducer, initialGitCredentialsPageState);
  const { dialog, form, hostKey, importError } = state;
  const queryClient = useQueryClient();
  const ids = React.useId();
  const keyFileInputRef = React.useRef<HTMLInputElement>(null);

  // importKeyFile reads a picked private key file into the form. One that is too large to be a
  // key is refused by its size alone, without being read.
  async function importKeyFile(file: File | undefined) {
    if (!file) return;
    let text = "";
    if (file.size <= MAX_PRIVATE_KEY_BYTES) {
      try {
        text = await file.text();
      } catch (e) {
        toast.error(t("Could not read the file: {error}", { error: (e as Error).message }));
        return;
      }
    }
    dispatch({ type: "privateKeyFileImported", name: file.name, size: file.size, text });
  }

  const keys = useQuery(keysQuery());
  const pinned = useQuery(hostKeysQuery());

  const editing = dialog.editingId !== null;
  const save = useMutation({
    mutationFn: async () => {
      const payload = gitCredentialPayload(form, dialog.editingId);
      return dialog.editingId === null
        ? api.createGitCredential(payload)
        : api.updateGitCredential(dialog.editingId, payload);
    },
    onSuccess: (saved) => {
      void writeQueryData<GitCredential[]>(queryClient, queryKeys.gitCredentials(), (list = []) => {
        const others = list.filter((c) => c.id !== saved.id);
        return [...others, saved];
      });
      dispatch({ type: "dialogClosed" });
      toast.success(
        editing
          ? t("Deploy key saved")
          : t("Deploy key added. Install its public key on {host} as the repository's deploy key.", {
              host: saved.host,
            }),
      );
    },
  });
  const remove = useMutation({
    mutationFn: (credential: GitCredential) => api.deleteGitCredential(credential.id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.gitCredentials() });
      toast.success(t("Deploy key deleted"));
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });
  const pin = useMutation({
    mutationFn: () => api.setGitHostKey(hostKeyPayload(hostKey)),
    onSuccess: (saved) => {
      void writeQueryData<GitHostKey[]>(queryClient, queryKeys.gitHostKeys(), (list = []) => [
        ...list.filter((k) => !(k.host === saved.host && k.port === saved.port)),
        saved,
      ]);
      dispatch({ type: "hostKeyDialogClosed" });
      toast.success(t("Host key pinned"));
    },
  });
  const unpin = useMutation({
    mutationFn: (key: GitHostKey) => api.deleteGitHostKey(key.host, key.port),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.gitHostKeys() });
      toast.success(t("Host key removed. The next fetch pins the key the server presents."));
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  const canSave = form.name.trim() !== "" && form.host.trim() !== "" && (editing || form.privateKey.trim() !== "");
  const saving = save.isPending;
  const saveError = save.error?.message ?? "";
  const pinning = pin.isPending;
  const pinError = pin.error?.message ?? "";

  let keysBody: React.ReactNode;
  if (keys.isError) {
    keysBody = <ReadErrorNotice error={keys.error} onRetry={() => void keys.refetch()} />;
  } else if (keys.data === undefined) {
    keysBody = <Skeleton className="h-24 w-full" />;
  } else if (keys.data.length === 0) {
    keysBody = (
      <p className="text-muted-foreground text-sm">
        {t("No deploy keys yet. Public repositories need none; add a key for a private one.")}
      </p>
    );
  } else {
    keysBody = (
      <DeployKeysTable
        keys={keys.data}
        onEdit={(credential) => dispatch({ type: "dialogOpened", credential })}
        onDelete={(credential) => remove.mutate(credential)}
      />
    );
  }

  let hostKeysBody: React.ReactNode;
  if (pinned.isError) {
    hostKeysBody = <ReadErrorNotice error={pinned.error} onRetry={() => void pinned.refetch()} />;
  } else if (pinned.data === undefined) {
    hostKeysBody = <Skeleton className="h-24 w-full" />;
  } else if (pinned.data.length === 0) {
    hostKeysBody = (
      <p className="text-muted-foreground text-sm">
        {t("No host key is pinned yet. The first fetch of each Git server pins the key it presents.")}
      </p>
    );
  } else {
    hostKeysBody = (
      <HostKeysTable
        keys={pinned.data}
        onReplace={(key) => dispatch({ type: "hostKeyDialogOpened", host: key.host, port: key.port, keys: key.keys })}
        onRemove={(key) => unpin.mutate(key)}
      />
    );
  }

  return (
    <div className="flex flex-1 flex-col gap-4 md:gap-6">
      <div>
        <h1 className="font-semibold text-xl tracking-tight">{t("Git SSH keys")}</h1>
        <p className="text-muted-foreground text-sm">
          {t(
            "Deploy keys for the private repositories a task audits, and the SSH host keys pinned for their servers. A task's code source fetches with its key inside the task sandbox; the private key is never shown again after it is stored.",
          )}
        </p>
      </div>

      <Card className="gap-3">
        <CardHeader>
          <CardTitle className="flex items-center justify-between gap-2 text-base">
            <span>{t("Deploy keys")}</span>
            <Button size="sm" onClick={() => dispatch({ type: "dialogOpened" })}>
              <PlusIcon data-icon="inline-start" />
              {t("Add deploy key")}
            </Button>
          </CardTitle>
          <CardDescription>
            {t(
              "Each key is bound to one Git host, so a source on another host can never use it. Give it read-only access to the repository on the Git server. A key a task still uses is not deleted.",
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>{keysBody}</CardContent>
      </Card>

      <Card className="gap-3">
        <CardHeader>
          <CardTitle className="text-base">{t("Host keys")}</CardTitle>
          <CardDescription>
            {t(
              "The SSH host key pinned for each Git server. It is learned on the first fetch; a server that later presents a different key is refused. Replace a pin when the server's key legitimately rotates, with the lines ssh-keyscan prints.",
            )}
          </CardDescription>
        </CardHeader>
        <CardContent>
          {hostKeysBody}
          <div className="mt-3">
            <Button size="sm" variant="outline" onClick={() => dispatch({ type: "hostKeyDialogOpened" })}>
              <PlusIcon data-icon="inline-start" />
              {t("Pin a host key")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <Dialog open={dialog.open} onOpenChange={(open) => !open && dispatch({ type: "dialogClosed" })}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editing ? t("Edit deploy key") : t("Add deploy key")}</DialogTitle>
            <DialogDescription>
              {editing
                ? t("Leave the private key empty to keep the stored one. A new key replaces the old one on this host.")
                : t(
                    "Paste the private key of a key pair generated for this purpose. It is stored sealed, sent only to the task sandbox for a fetch, and never shown again.",
                  )}
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={`${ids}-name`}>{t("Name")}</FieldLabel>
              <Input
                id={`${ids}-name`}
                value={form.name}
                placeholder={t("e.g. gitlab deploy (read-only)")}
                onChange={(e) => dispatch({ type: "formChanged", patch: { name: e.target.value } })}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-host`}>{t("Git host")}</FieldLabel>
              <Input
                id={`${ids}-host`}
                value={form.host}
                placeholder="gitlab.example.com"
                onChange={(e) => dispatch({ type: "formChanged", patch: { host: e.target.value } })}
              />
              <FieldDescription>
                {t("The key works only for sources on this host. A key for another server is a new entry.")}
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-user`}>{t("SSH user")}</FieldLabel>
              <Input
                id={`${ids}-user`}
                value={form.username}
                placeholder="git"
                onChange={(e) => dispatch({ type: "formChanged", patch: { username: e.target.value } })}
              />
            </Field>
            <Field>
              <div className="flex items-center justify-between gap-2">
                <FieldLabel htmlFor={`${ids}-key`}>{t("Private key")}</FieldLabel>
                <div className="flex items-center gap-2">
                  {form.privateKeyFileName && (
                    <span className="text-muted-foreground text-xs">
                      {t("Imported from {name}", { name: form.privateKeyFileName })}
                    </span>
                  )}
                  <input
                    ref={keyFileInputRef}
                    type="file"
                    className="hidden"
                    onChange={(e) => {
                      void importKeyFile(e.target.files?.[0]);
                      e.target.value = ""; // allow the same file to be picked again
                    }}
                  />
                  <Button type="button" variant="ghost" size="sm" onClick={() => keyFileInputRef.current?.click()}>
                    <FileUpIcon data-icon="inline-start" />
                    {t("Import private key file")}
                  </Button>
                </div>
              </div>
              <Textarea
                id={`${ids}-key`}
                rows={5}
                className="font-mono"
                autoComplete="off"
                spellCheck={false}
                placeholder={editing ? t("stored; leave empty to keep it") : "-----BEGIN OPENSSH PRIVATE KEY-----"}
                value={form.privateKey}
                onChange={(e) => dispatch({ type: "formChanged", patch: { privateKey: e.target.value } })}
              />
              {importError ? <p className="text-destructive text-sm">{importErrorText(importError)}</p> : null}
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-passphrase`}>{t("Passphrase (optional)")}</FieldLabel>
              <Input
                id={`${ids}-passphrase`}
                type="password"
                autoComplete="new-password"
                value={form.passphrase}
                onChange={(e) => dispatch({ type: "formChanged", patch: { passphrase: e.target.value } })}
              />
              <FieldDescription>
                {t("Only if the key is encrypted. Leave empty to keep the stored one.")}
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-note`}>{t("Note (optional)")}</FieldLabel>
              <Input
                id={`${ids}-note`}
                value={form.note}
                onChange={(e) => dispatch({ type: "formChanged", patch: { note: e.target.value } })}
              />
            </Field>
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

      <Dialog open={hostKey.open} onOpenChange={(open) => !open && dispatch({ type: "hostKeyDialogClosed" })}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Pin host key")}</DialogTitle>
            <DialogDescription>
              {t(
                "Paste the known_hosts lines of the Git server, as ssh-keyscan prints them. A fetch is refused when the server presents any other key.",
              )}
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={`${ids}-hk-host`}>{t("Git host")}</FieldLabel>
              <Input
                id={`${ids}-hk-host`}
                value={hostKey.host}
                placeholder="gitlab.example.com"
                onChange={(e) => dispatch({ type: "hostKeyChanged", patch: { host: e.target.value } })}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-hk-port`}>{t("SSH port")}</FieldLabel>
              <Input
                id={`${ids}-hk-port`}
                inputMode="numeric"
                value={hostKey.port}
                onChange={(e) => dispatch({ type: "hostKeyChanged", patch: { port: e.target.value } })}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor={`${ids}-hk-keys`}>{t("known_hosts lines")}</FieldLabel>
              <Textarea
                id={`${ids}-hk-keys`}
                rows={5}
                className="font-mono"
                spellCheck={false}
                placeholder={"gitlab.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI…"}
                value={hostKey.keys}
                onChange={(e) => dispatch({ type: "hostKeyChanged", patch: { keys: e.target.value } })}
              />
            </Field>
            {pinError ? <p className="text-destructive text-sm">{pinError}</p> : null}
          </FieldGroup>
          <DialogFooter>
            <Button variant="outline" disabled={pinning} onClick={() => dispatch({ type: "hostKeyDialogClosed" })}>
              {t("Cancel")}
            </Button>
            <Button
              disabled={pinning || hostKey.host.trim() === "" || hostKey.keys.trim() === ""}
              onClick={() => pin.mutate()}
            >
              {pinning ? t("Saving…") : t("Pin")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
