"use client";

import * as React from "react";

import { RotateCcwIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Spinner } from "@/components/ui/spinner";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import type { FindingRetest } from "@/lib/types";

interface FindingRetestDialogProps {
  findingId: string;
  findingName?: string;
  /** The task the finding comes from: its Git code sources can be fetched again before the retest. */
  taskId?: string;
  onClose: () => void;
  onStarted?: (retest: FindingRetest) => void;
  /** Called instead of onStarted when the retest waits for the task's code to be fetched again. */
  onQueued?: () => void;
}

// Mounted only while open; notes cleared on close. The list and detail share the submit lock and error handling; stays on the current page after starting.
export function FindingRetestDialog({
  findingId,
  findingName,
  taskId,
  onClose,
  onStarted,
  onQueued,
}: FindingRetestDialogProps) {
  const notesId = React.useId();
  const refetchId = React.useId();
  const [notes, setNotes] = React.useState("");
  const [submitting, setSubmitting] = React.useState(false);
  // Only a repository that is in place has an upstream to fetch again; an upload is replaced by a new upload.
  const [canRefetch, setCanRefetch] = React.useState(false);
  const [refetch, setRefetch] = React.useState(true);
  const submitLock = React.useRef(false);

  React.useEffect(() => {
    if (!taskId) return;
    let alive = true;
    api
      .taskCodeSources(taskId)
      .then((sources) => {
        if (alive) setCanRefetch(sources.some((source) => source.kind === "git" && source.revisions.length > 0));
      })
      .catch(() => {
        if (alive) setCanRefetch(false);
      });
    return () => {
      alive = false;
    };
  }, [taskId]);

  async function start() {
    if (submitLock.current) return;
    submitLock.current = true;
    setSubmitting(true);
    try {
      const result = await api.startFindingRetest(findingId, notes.trim(), refetch && canRefetch);
      if (!("retest" in result)) {
        // The code is fetched first; the retest session opens by itself once it is in place.
        onQueued?.();
        onClose();
        toast.success(t("Fetching the code again; the retest starts once it is in place."));
        return;
      }
      onStarted?.(result.retest);
      onClose();
      toast.success(
        result.created
          ? t("Retest started; click 'Retesting' to view the session")
          : t("This vulnerability is already being retested; view the existing session"),
      );
    } catch (e) {
      toast.error(t("Failed to start retest: {error}", { error: (e as Error).message }));
    } finally {
      submitLock.current = false;
      setSubmitting(false);
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !submitting && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Retest vulnerability #{id}", { id: findingId })}</DialogTitle>
          <DialogDescription className="break-words">
            {findingName ? <span className="mb-2 block">{findingName}</span> : null}
            {t(
              'Retest Agent reads the original evidence and test constraints, then runs targeted verification in a separate session. When the retest completes successfully and confirms the fix, the vulnerability status automatically becomes "Fixed"; other verdicts keep the current status.',
            )}
          </DialogDescription>
        </DialogHeader>
        <FieldGroup>
          {canRefetch ? (
            <Field data-disabled={submitting} orientation="horizontal">
              <Checkbox
                id={refetchId}
                checked={refetch}
                disabled={submitting}
                onCheckedChange={(v) => setRefetch(v === true)}
              />
              <FieldContent>
                <FieldLabel htmlFor={refetchId} className="font-normal">
                  {t("Fetch the task's code again first")}
                </FieldLabel>
                <FieldDescription>
                  {t(
                    "Each repository is fetched again and the retest verifies the fix against the new revision. A running task is paused for the fetch.",
                  )}
                </FieldDescription>
              </FieldContent>
            </Field>
          ) : null}
          <Field data-disabled={submitting}>
            <FieldLabel htmlFor={notesId}>{t("Notes (optional)")}</FieldLabel>
            <Textarea
              id={notesId}
              value={notes}
              maxLength={4000}
              rows={4}
              disabled={submitting}
              onChange={(e) => setNotes(e.target.value)}
              placeholder={t("e.g. verify the original endpoint with the original test account; fix version is v2.")}
            />
            <FieldDescription>
              {t("Add the fix version, test conditions, or limitations of this run.")}
            </FieldDescription>
          </Field>
        </FieldGroup>
        <DialogFooter>
          <Button variant="outline" disabled={submitting} onClick={onClose}>
            {t("Cancel")}
          </Button>
          <Button disabled={submitting} onClick={() => void start()}>
            {submitting ? <Spinner data-icon="inline-start" /> : <RotateCcwIcon data-icon="inline-start" />}
            {submitting ? t("Creating…") : t("Start retest")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
