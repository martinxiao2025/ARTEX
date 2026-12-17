"use client";

import * as React from "react";

import Link from "next/link";

import { RotateCcwIcon } from "lucide-react";

import { FindingRetestDialog } from "@/components/finding-retest-dialog";
import { Markdown } from "@/components/markdown";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import { intlLocale, t } from "@/i18n";
import { api } from "@/lib/api";
import type { FindingRetest } from "@/lib/types";

const statusLabels = {
  pending: t("Waiting to start"),
  running: t("Retesting"),
  completed: t("Completed"),
  failed: t("Retest failed"),
  stopped: t("Stopped"),
};
const verdictLabels = { reproduced: t("Still reproducible"), fixed: t("Fixed"), inconclusive: t("Inconclusive") };

// How long the panel keeps waiting for a retest that was queued behind a code fetch. The backend
// bounds each fetch by an hour; past this the retest is not coming.
const CODE_FETCH_WAIT_MS = 20 * 60 * 1000;

function active(r: FindingRetest) {
  return r.status === "pending" || r.status === "running";
}

export function FindingRetestPanel({
  findingId,
  findingName,
  taskId,
  readOnly = false,
  onCompleted,
}: {
  findingId: string;
  findingName?: string;
  /** The task the finding comes from; lets a retest wait for its code to be fetched again. */
  taskId?: string;
  readOnly?: boolean;
  onCompleted?: () => void;
}) {
  const [items, setItems] = React.useState<FindingRetest[] | null>(null);
  const [error, setError] = React.useState("");
  const [open, setOpen] = React.useState(false);
  // A retest queued behind a code fetch opens by itself once the code is in place; the list is
  // polled for it until it shows up, for as long as the fetches may take.
  const [waitingForCode, setWaitingForCode] = React.useState(false);
  const requestSeq = React.useRef(0);
  const previousItems = React.useRef<FindingRetest[]>([]);

  const load = React.useCallback(async () => {
    const seq = ++requestSeq.current;
    try {
      const rows = await api.findingRetests(findingId);
      if (seq !== requestSeq.current) return;
      const completed = previousItems.current.some(
        (item) => active(item) && rows.some((row) => row.id === item.id && !active(row)),
      );
      previousItems.current = rows;
      setItems(rows);
      setError("");
      if (rows.some(active)) setWaitingForCode(false);
      if (completed) onCompleted?.();
    } catch (e) {
      if (seq === requestSeq.current) setError((e as Error).message);
    }
  }, [findingId, onCompleted]);

  React.useEffect(() => {
    void load();
    return () => {
      requestSeq.current++;
    };
  }, [load]);

  React.useEffect(() => {
    if (error || !items?.some(active)) return;
    const timer = setTimeout(() => void load(), 3000);
    return () => clearTimeout(timer);
  }, [error, items, load]);

  React.useEffect(() => {
    if (!waitingForCode || error || items?.some(active)) return;
    const timer = setTimeout(() => void load(), 5000);
    // A fetch is bounded; past this the retest is not coming and the operator can start one.
    const giveUp = setTimeout(() => setWaitingForCode(false), CODE_FETCH_WAIT_MS);
    return () => {
      clearTimeout(timer);
      clearTimeout(giveUp);
    };
  }, [error, items, load, waitingForCode]);

  const running = items?.find(active);

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1.5">
          <CardTitle>{t("Vulnerability retest")}</CardTitle>
          <CardDescription>
            {t("Verifies the current state in a separate session, keeping each retest's verdict and evidence.")}
          </CardDescription>
        </div>
        {running?.conversation_id != null ? (
          <Button asChild variant="outline" size="sm">
            <Link href={`/chat?c=${running.conversation_id}`} title={t("View the running retest session")}>
              <Spinner data-icon="inline-start" aria-hidden="true" />
              {t("Retesting")}
            </Link>
          </Button>
        ) : null}
        {!running && !readOnly ? (
          <Button size="sm" onClick={() => setOpen(true)} disabled={items === null || !!error}>
            <RotateCcwIcon data-icon="inline-start" />
            {t("Start retest")}
          </Button>
        ) : null}
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        {waitingForCode && !error ? (
          <p className="flex items-center gap-2 text-muted-foreground text-sm">
            <Spinner data-icon="inline-start" />
            {t("Fetching the task's code again; the retest starts once it is in place.")}
          </p>
        ) : null}
        {error ? (
          <Alert variant="destructive">
            <AlertDescription>
              {t("Failed to load retest records: {error}", { error })}
              <Button variant="outline" size="sm" onClick={() => void load()}>
                {t("Retry")}
              </Button>
            </AlertDescription>
          </Alert>
        ) : null}
        {!error && items === null ? <Skeleton className="h-16 w-full" /> : null}
        {!error && items?.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t("No retest records")}</EmptyTitle>
              <EmptyDescription>
                {t("Once the fix is deployed, start a retest to compare new and old evidence.")}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : null}
        {!error && items
          ? items.map((item) => (
              <div key={item.id} className="flex min-w-0 flex-col gap-2 rounded-lg border p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge
                    variant={item.status === "completed" && item.verdict === "reproduced" ? "destructive" : "secondary"}
                  >
                    {item.status === "completed" && item.verdict
                      ? verdictLabels[item.verdict]
                      : statusLabels[item.status]}
                  </Badge>
                  <span className="text-muted-foreground text-xs">
                    #{item.id} · {new Date(item.created_at).toLocaleString(intlLocale)}
                  </span>
                  {item.conversation_id != null ? (
                    <Button asChild variant="ghost" size="sm" className="ml-auto">
                      <Link href={`/chat?c=${item.conversation_id}`}>{t("View session")}</Link>
                    </Button>
                  ) : (
                    <span className="text-muted-foreground text-xs">{t("Conversation deleted")}</span>
                  )}
                </div>
                {item.status === "completed" && item.summary ? (
                  <p className="whitespace-pre-wrap break-words text-sm">{item.summary}</p>
                ) : null}
                {item.error ? (
                  <p className="whitespace-pre-wrap break-words text-destructive text-sm">{item.error}</p>
                ) : null}
                {item.notes ? (
                  <p className="whitespace-pre-wrap break-words text-muted-foreground text-xs">
                    {t("Notes: {notes}", { notes: item.notes })}
                  </p>
                ) : null}
                {item.status === "completed" && item.evidence ? (
                  <details className="min-w-0">
                    <summary className="cursor-pointer text-sm">{t("Retest evidence")}</summary>
                    <div className="mt-3 overflow-x-auto">
                      <Markdown text={item.evidence} />
                    </div>
                  </details>
                ) : null}
              </div>
            ))
          : null}
      </CardContent>
      {open ? (
        <FindingRetestDialog
          findingId={findingId}
          findingName={findingName}
          taskId={taskId}
          onClose={() => setOpen(false)}
          onQueued={() => {
            setWaitingForCode(true);
            void load();
          }}
          onStarted={(retest) => {
            requestSeq.current++;
            const rows = [retest, ...previousItems.current.filter((item) => item.id !== retest.id)];
            previousItems.current = rows;
            setItems(rows);
            setError("");
            void load();
          }}
        />
      ) : null}
    </Card>
  );
}
