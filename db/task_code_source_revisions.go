package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const revisionCols = `id, revision, commit, ref, commit_date, file_count, size_bytes, previous_commit, changed_files, changed_paths, duration_ms, fetched_at`

func scanRevision(row interface{ Scan(...any) error }) (CodeSourceRevision, error) {
	var r CodeSourceRevision
	var paths string
	err := row.Scan(&r.ID, &r.Revision, &r.Commit, &r.Ref, &r.CommitDate, &r.FileCount, &r.SizeBytes, &r.PreviousCommit, &r.ChangedFiles, &paths, &r.DurationMS, &r.FetchedAt)
	if paths != "" {
		r.ChangedPaths = strings.Split(strings.TrimSuffix(paths, "\n"), "\n")
	}
	return r, err
}

// skipRow scans leading columns before handing the rest to the caller.
type skipRow struct {
	row     interface{ Scan(...any) error }
	leading []any
}

func (s skipRow) Scan(dest ...any) error {
	return s.row.Scan(append(s.leading, dest...)...)
}

// ListCodeSourceRevisions returns a task's revisions by source id. A sourceID
// above zero narrows the read to that source.
func (d *DB) ListCodeSourceRevisions(ctx context.Context, taskID int64, sourceID int64) (map[int64][]CodeSourceRevision, error) {
	rows, err := d.QueryContext(ctx, `SELECT task_code_source_id, `+revisionCols+` FROM task_code_source_revisions WHERE task_id=$1 AND ($2 = 0 OR task_code_source_id=$2) ORDER BY task_code_source_id, revision`, taskID, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]CodeSourceRevision{}
	for rows.Next() {
		var id int64
		r, err := scanRevision(skipRow{rows, []any{&id}})
		if err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// ErrCodeSourceAlreadyBusy is a fetch of the same source still running.
var ErrCodeSourceAlreadyBusy = errors.New("a fetch of this code source is already running")

// claimStaleAfter is how long a source may stay "fetching" before its claim
// is treated as abandoned (a fetch itself is bounded by one hour): the panel
// that started it did not get to record how it ended.
const claimStaleAfter = "interval '2 hours'"

// ClaimCodeSourceFetch moves a source to fetching. A fetch that is already
// running keeps its claim, because two fetches of one source would race for
// the same directory; one that is older than claimStaleAfter is abandoned and
// may be claimed again.
func (d *DB) ClaimCodeSourceFetch(ctx context.Context, taskID, id int64) (CodeSource, error) {
	s, err := scanCodeSource(d.QueryRowContext(ctx, `
		UPDATE task_code_sources SET status='fetching', error='', error_code='', updated_at=now()
		WHERE id=$1 AND task_id=$2 AND (status <> 'fetching' OR updated_at < now() - `+claimStaleAfter+`)
		RETURNING `+codeSourceCols, id, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := d.CodeSource(ctx, taskID, id); err != nil {
			return CodeSource{}, err
		}
		return CodeSource{}, ErrCodeSourceAlreadyBusy
	}
	return s, err
}

// FinishCodeSourceFetch records how a fetch ended. A success stores its
// revision and marks the source ready. A failure leaves a source that has a
// checkout ready, with the error attached, and marks one without it failed.
func (d *DB) FinishCodeSourceFetch(ctx context.Context, id int64, rev *CodeSourceRevision, errMsg, errCode string) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if rev == nil {
		var hasRevision bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_code_source_revisions WHERE task_code_source_id=$1)`, id).Scan(&hasRevision)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCodeSourceNotFound
		}
		if err != nil {
			return err
		}
		status := CodeSourceFailed
		if hasRevision {
			status = CodeSourceReady
		}
		if _, err := tx.ExecContext(ctx, `UPDATE task_code_sources SET status=$2, error=$3, error_code=$4, updated_at=now() WHERE id=$1`, id, status, errMsg, errCode); err != nil {
			return err
		}
		return tx.Commit()
	}
	var next int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(revision),0)+1 FROM task_code_source_revisions WHERE task_code_source_id=$1`, id).Scan(&next); err != nil {
		return err
	}
	if len(rev.ChangedPaths) > 0 {
		rev.ChangedPaths = rev.ChangedPaths[:min(len(rev.ChangedPaths), 200)]
	}
	var stored CodeSourceRevision
	stored, err = scanRevision(tx.QueryRowContext(ctx, `
		INSERT INTO task_code_source_revisions (task_id, task_code_source_id, revision, commit, ref, commit_date, file_count, size_bytes, previous_commit, changed_files, changed_paths, duration_ms)
		SELECT task_id, id, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11 FROM task_code_sources WHERE id=$1
		RETURNING `+revisionCols,
		id, next, rev.Commit, rev.Ref, rev.CommitDate, rev.FileCount, rev.SizeBytes, rev.PreviousCommit, rev.ChangedFiles, strings.Join(rev.ChangedPaths, "\n"), rev.DurationMS))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE task_code_sources SET status='ready', error='', error_code='', updated_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	*rev = stored
	return tx.Commit()
}
