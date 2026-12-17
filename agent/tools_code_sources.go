package agent

// Code sources in the agents' context: where a task's source code sits in
// the task sandbox, which revision is in place, and what a re-fetch changed.
// The agents read the checkout; only the platform fetches it.

import (
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/codesource"
	"github.com/Autumn-27/artex/db"
)

// codeSourcesNote goes with the code_sources block of the graph overview.
const codeSourcesNote = "the task's source code, checked out inside the task sandbox at each entry's path; audit it there (read it, search it, run the project's own build, tests and static analysis) and tie what you find to files and lines; the platform put it there, by fetching a repository or by unpacking an uploaded archive: do not clone, pull or push a repository yourself, and treat the checkout as read-only because a later fetch or upload replaces it (a replaced revision stays beside it, named like shop.rev1, for comparison); an entry whose status is not ready has no checkout: report that instead of guessing at the code"

// CodeSourcesRetestNote goes with the code_sources block of a finding
// retest's context. A retest runs in a sandbox of its own: the task's
// checkouts are copied into it when the retest starts.
const CodeSourcesRetestNote = "the source code of the task this finding was found in, copied into this retest's sandbox when it started, at each entry's path; for a finding in the code, verify the fix against the current checkout and name the revision you examined, and its commit where the entry is a repository; an entry with changed_files was put in place again, by a fetch or a new upload, and those are the files that differ from the previous revision, which stays beside it (named like shop.rev1) for comparison; the platform put it there: do not clone, pull or push a repository yourself; each copy is a plain tree without Git metadata and may not be writable from the sandbox, so to build or run tests copy what you need elsewhere in the workspace first; an entry whose status is not ready has no checkout, and one whose directory is missing could not be copied: say so in the verdict's blocking reason instead of guessing at the code"

// codeSourcesOverview is the code_sources block of the graph overview, nil
// for a task without code sources. No secret is in it: a source names its
// key by id only.
func (t *ToolSet) codeSourcesOverview() []map[string]any {
	if t.ts == nil || t.taskID <= 0 {
		return nil
	}
	list, err := t.ts.ListCodeSources(t.taskID)
	if err != nil || len(list) == 0 {
		return nil
	}
	return CodeSourceEntries(list)
}

// CodeSourceEntries is how the agents see a task's code sources.
func CodeSourceEntries(list []db.CodeSource) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		m := map[string]any{"name": s.Name, "kind": s.Kind, "status": s.Status}
		if s.URL != "" {
			m["url"] = s.URL
		}
		if s.Ref != "" {
			m["ref"] = s.Ref
		}
		if s.Error != "" {
			m["error"] = s.Error
		}
		if rev := s.Latest(); rev != nil {
			m["path"] = codesource.CheckoutDir(s.Name)
			m["revision"] = rev.Revision
			// An upload has no commit: its revision is known by its number.
			if rev.Commit != "" {
				m["commit"] = rev.Commit
			}
			m["files"] = rev.FileCount
			// What differs from the revision before, when there was one to
			// compare with (changed_files is -1 when there was not).
			if rev.Revision > 1 && rev.ChangedFiles >= 0 {
				if rev.PreviousCommit != "" {
					m["previous_commit"] = rev.PreviousCommit
				} else {
					m["previous_revision"] = rev.Revision - 1
				}
				m["changed_files"] = rev.ChangedFiles
				if len(rev.ChangedPaths) > 0 {
					m["changed_paths"] = rev.ChangedPaths
				}
			}
		}
		out = append(out, m)
	}
	return out
}

// codeSourcesPrompt is the task's code sources as the goal decomposition
// reads them: "" for a task without any.
func (t *ToolSet) codeSourcesPrompt() string {
	return codeSourcesPromptFrom(t.codeSourcesOverview())
}

// codeSourcesPromptFrom is codeSourcesPrompt over prepared entries.
func codeSourcesPromptFrom(entries []map[string]any) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Task code sources (declared by the operator; the platform put them into the task sandbox before this decomposition):")
	for _, s := range entries {
		fmt.Fprintf(&b, "\n- %s", s["name"])
		if u, ok := s["url"].(string); ok && u != "" {
			if s["kind"] == "upload" {
				fmt.Fprintf(&b, ", uploaded archive %s", u)
			} else {
				fmt.Fprintf(&b, ", repository %s", u)
			}
		}
		if r, ok := s["ref"].(string); ok && r != "" {
			fmt.Fprintf(&b, " (ref %s)", r)
		}
		if s["status"] != db.CodeSourceReady {
			fmt.Fprintf(&b, ": not available (status %v", s["status"])
			if e, ok := s["error"].(string); ok && e != "" {
				fmt.Fprintf(&b, ", %s", e)
			}
			b.WriteString("); do not plan work on its code")
			continue
		}
		if c, ok := s["commit"].(string); ok && c != "" {
			fmt.Fprintf(&b, ": revision %v at commit %v, %v files, in the sandbox at %v", s["revision"], c, s["files"], s["path"])
		} else {
			fmt.Fprintf(&b, ": uploaded code, revision %v, %v files, in the sandbox at %v", s["revision"], s["files"], s["path"])
		}
		if n, ok := s["changed_files"]; ok {
			if p, ok := s["previous_commit"].(string); ok && p != "" {
				fmt.Fprintf(&b, "; a re-fetch changed %v file(s) since commit %v", n, p)
			} else {
				fmt.Fprintf(&b, "; a new upload changed %v file(s) since revision %v", n, s["previous_revision"])
			}
		}
	}
	b.WriteString("\nWhere the task goal calls for it, decompose goals that audit this source in the sandbox (code review, secrets, dependencies, configuration), not only the running application.")
	return b.String()
}
