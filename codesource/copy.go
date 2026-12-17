package codesource

// Copying a checkout for another sandbox: the retest of a finding runs in a
// worker of its own, with a workspace of its own, so the task's checkouts are
// put into it when the retest starts.

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// MaxCopyErrors is how many entries a copy may leave out (a link that points
// outside the tree, a device) before it is given up.
const MaxCopyErrors = 1000

// CopySummary says what a copy holds.
type CopySummary struct {
	Files int64
	Bytes int64
	// Skipped counts the entries left out: links that point outside the tree,
	// and anything that is not a file, a directory or a link.
	Skipped int
}

// CopyTree copies the working tree at src to dst: every file below src, with
// its executable bit, without Git metadata (a .git directory is never read),
// and with a link recreated only when it points inside the tree, as an
// uploaded archive's links are checked. It is a copy, not a link, so nothing
// the reader writes reaches the original.
//
// The source is read through one open root, so a checkout replaced meanwhile
// (a re-fetch keeps the old tree beside the new one by renaming it) is still
// read whole, and a link swapped in for a file by a process in the task's
// sandbox is never followed out of the tree. The copy is bounded like an
// extraction (MaxExtractFiles, MaxExtractBytes), lands in a staging directory
// and replaces dst only once it is complete.
func CopyTree(ctx context.Context, src, dst string) (summary CopySummary, err error) {
	root, err := os.OpenRoot(src)
	if err != nil {
		return CopySummary{}, err
	}
	defer root.Close()
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return CopySummary{}, err
	}
	staging, err := os.MkdirTemp(parent, ".copy-")
	if err != nil {
		return CopySummary{}, err
	}
	defer os.RemoveAll(staging)
	tree := filepath.Join(staging, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		return CopySummary{}, err
	}
	fsys := root.FS()
	budget := &extractBudget{}
	skipped := 0
	walkErr := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case ctx.Err() != nil:
			return ctx.Err()
		case p == ".":
			return nil
		case d.IsDir():
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(tree, filepath.FromSlash(p)), 0o755)
		}
		target := filepath.Join(tree, filepath.FromSlash(p))
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			// ReadLink reads the link itself; a link out of the tree is left out.
			link, err := fs.ReadLink(fsys, p)
			if err != nil {
				return err
			}
			if safeLinkTarget(p, link) != nil {
				skipped++
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			return os.Symlink(filepath.FromSlash(link), target)
		case d.Type().IsRegular():
			if err := budget.file(p); err != nil {
				return err
			}
			n, err := copyFileIn(ctx, root, p, target, budget)
			summary.Files++
			summary.Bytes += n
			return err
		default:
			skipped++
			if skipped > MaxCopyErrors {
				return fmt.Errorf("%s: more than %d entries could not be copied", p, MaxCopyErrors)
			}
			return nil
		}
	})
	if walkErr != nil {
		if ctx.Err() != nil {
			return CopySummary{}, &FetchError{Message: "the copy was interrupted: " + ctx.Err().Error(), Code: "canceled"}
		}
		return CopySummary{}, &FetchError{Message: "cannot copy the checkout: " + walkErr.Error(), Code: "tool"}
	}
	if err := os.RemoveAll(dst); err != nil {
		return CopySummary{}, &FetchError{Message: "cannot replace the previous copy", Code: "tool"}
	}
	if err := os.Rename(tree, dst); err != nil {
		return CopySummary{}, &FetchError{Message: "cannot move the copy into place", Code: "tool"}
	}
	summary.Skipped = skipped
	return summary, nil
}

// copyFileIn copies one file, opened through the root so that a link put in
// its place is not followed out of the tree, and counts against the budget.
func copyFileIn(ctx context.Context, root *os.Root, rel, target string, budget *extractBudget) (int64, error) {
	f, err := root.Open(rel)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a file", rel)
	}
	perm := fs.FileMode(0o644)
	if info.Mode().Perm()&0o111 != 0 {
		perm = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return 0, err
	}
	w := &copyWriter{w: out, budget: budget, name: rel}
	n, err := copyWithContext(ctx, w, f)
	if err != nil {
		_ = out.Close()
		return n, err
	}
	return n, out.Close()
}

// copyWriter counts what is written against the budget.
type copyWriter struct {
	w      io.Writer
	budget *extractBudget
	name   string
}

func (c *copyWriter) Write(p []byte) (int, error) {
	if c.budget.bytes+int64(len(p)) > MaxExtractBytes {
		return 0, fmt.Errorf("%s: the checkout is larger than the %d bytes a copy may hold", c.name, MaxExtractBytes)
	}
	n, err := c.w.Write(p)
	c.budget.bytes += int64(n)
	return n, err
}

// copyWithContext copies src to dst and stops when ctx ends.
func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	return io.Copy(dst, &ctxReader{ctx: ctx, r: src})
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
