"use client";

import { ApprovalRecords } from "@/features/intercept/approval-records";

export function InterceptTab({ taskId }: { taskId: string }) {
  return <ApprovalRecords key={taskId} taskId={taskId} />;
}
