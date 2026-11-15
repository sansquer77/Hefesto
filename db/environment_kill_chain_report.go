package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type EnvironmentKillChainReport struct {
	Report           string    `json:"report"`
	FindingCount     int       `json:"finding_count"`
	SourceUpdatedAt  time.Time `json:"source_updated_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (d *DB) FindingInventoryState() (int, time.Time, error) {
	var count int
	var latestUpdate time.Time
	err := d.QueryRow(`
		SELECT COUNT(*), COALESCE(MAX(updated_at), 'epoch'::timestamptz)
		FROM findings`).Scan(&count, &latestUpdate)
	return count, latestUpdate, err
}

func (d *DB) ListEnvironmentFindingsPage(ctx context.Context, page, pageSize int) ([]*DBFinding, int, time.Time, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	tx, err := d.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	defer tx.Rollback()

	var count int
	var latestUpdate time.Time
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(MAX(updated_at), 'epoch'::timestamptz)
		FROM findings`).Scan(&count, &latestUpdate); err != nil {
		return nil, 0, time.Time{}, err
	}
	if count == 0 || page > (count-1)/pageSize+1 {
		if err := tx.Commit(); err != nil {
			return nil, 0, time.Time{}, err
		}
		return []*DBFinding{}, count, latestUpdate, nil
	}
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s
		FROM findings f
		LEFT JOIN tasks t ON f.task_id = t.id
		ORDER BY f.created_at DESC, f.id DESC
		LIMIT $1 OFFSET $2`, findingSelectCols), pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	findings, err := scanFindings(rows)
	closeErr := rows.Close()
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	if closeErr != nil {
		return nil, 0, time.Time{}, closeErr
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, time.Time{}, err
	}
	return findings, count, latestUpdate, nil
}

func (d *DB) GetEnvironmentKillChainReport() (*EnvironmentKillChainReport, error) {
	r := &EnvironmentKillChainReport{}
	err := d.QueryRow(`
		SELECT report, finding_count, source_updated_at, updated_at
		FROM environment_kill_chain_reports
		WHERE id = 1`).Scan(&r.Report, &r.FindingCount, &r.SourceUpdatedAt, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (d *DB) SaveEnvironmentKillChainReport(report string, expectedCount int, expectedUpdatedAt time.Time) (bool, error) {
	result, err := d.Exec(`
		INSERT INTO environment_kill_chain_reports (id, report, finding_count, source_updated_at)
		SELECT 1, $1, COUNT(*), COALESCE(MAX(updated_at), 'epoch'::timestamptz)
		FROM findings
		HAVING COUNT(*) = $2
		   AND COALESCE(MAX(updated_at), 'epoch'::timestamptz) = $3
		ON CONFLICT (id) DO UPDATE SET
			report = EXCLUDED.report,
			finding_count = EXCLUDED.finding_count,
			source_updated_at = EXCLUDED.source_updated_at,
			updated_at = now()`, report, expectedCount, expectedUpdatedAt)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}
