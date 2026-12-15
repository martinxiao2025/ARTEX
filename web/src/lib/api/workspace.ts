// Workspace calls of the ARTEX API.
import { t } from "@/i18n";
import { apiFetch, errorMessage } from "@/lib/api-fetch";
import type { WorkspaceFile, WorkspaceListing } from "@/lib/types";
import { MOCK } from "@/mocks/enabled";

import { del, http, post, readBodyCapped } from "./client";

export const workspace = {
  // ---- workspace file manager (workDir) ----
  workspaceList: (path = "", signal?: AbortSignal) =>
    http<WorkspaceListing>(`/workspace/list?path=${encodeURIComponent(path)}`, { signal }),
  workspaceRead: (path: string, signal?: AbortSignal) =>
    http<WorkspaceFile>(`/workspace/read?path=${encodeURIComponent(path)}`, { signal }),
  workspaceWrite: (path: string, content: string) =>
    post<{ ok: boolean; path: string }>(`/workspace/write`, { path, content }),
  workspaceMkdir: (path: string) => post<{ ok: boolean; path: string }>(`/workspace/mkdir`, { path }),
  workspaceDelete: (path: string) => del<{ ok: boolean }>(`/workspace/delete?path=${encodeURIComponent(path)}`),
  workspaceUpload: async (dir: string, files: File[]) => {
    if (MOCK) return { uploaded: files.length };
    const fd = new FormData();
    for (const f of files) fd.append("file", f);
    const r = await apiFetch(`/workspace/upload?path=${encodeURIComponent(dir)}`, {
      method: "POST",
      body: fd,
    });
    if (!r.ok) throw new Error(t("Upload failed: {error}", { error: r.status }));
    return r.json() as Promise<{ uploaded: number }>;
  },
  workspaceDownload: async (path: string) => {
    let blob: Blob;
    if (MOCK) {
      blob = new Blob([`(demo) Sample download content of ${path}.`], { type: "text/plain" });
    } else {
      const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`);
      if (!r.ok) throw new Error(t("Download failed: {error}", { error: r.status }));
      blob = await r.blob();
    }
    const objUrl = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = objUrl;
    a.download = path.split("/").pop() || "download";
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(objUrl);
  },
  // Loads a workspace image for the preview sheet, or null when it is larger
  // than maxBytes. The Blob takes `type` from the caller's image allow-list,
  // not the server's guess, so a file that really holds HTML never becomes a
  // same-origin page if its object URL is opened in a tab.
  workspaceImage: async (path: string, type: string, maxBytes: number, signal?: AbortSignal) => {
    if (MOCK) throw new Error(t("Binary file; online preview/editing is not supported."));
    const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`, { signal });
    if (!r.ok) throw new Error(await errorMessage(r, t("Download failed: {error}", { error: r.status })));
    if (Number(r.headers.get("Content-Length")) > maxBytes) {
      await r.body?.cancel();
      return null;
    }
    const chunks = await readBodyCapped(r, maxBytes);
    return chunks && new Blob(chunks, { type });
  },
  // Loads up to the last maxBytes of a workspace file with a suffix Range
  // request on the download route, or null when the server sent more than
  // that (it ignored the range).
  workspaceTail: async (path: string, maxBytes: number, signal?: AbortSignal) => {
    if (MOCK) throw new Error(t("File too large for online preview/editing."));
    const r = await apiFetch(`/workspace/download?path=${encodeURIComponent(path)}`, {
      signal,
      headers: { Range: `bytes=-${maxBytes}` },
    });
    if (!r.ok) throw new Error(await errorMessage(r, t("Download failed: {error}", { error: r.status })));
    const chunks = await readBodyCapped(r, maxBytes);
    return chunks && new Uint8Array(await new Blob(chunks).arrayBuffer());
  },
};
