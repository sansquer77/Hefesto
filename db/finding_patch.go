package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// FindingPatch is a partial update of one standalone finding. Nil fields are not
// touched. CWE, when set, replaces the whole assignment; the caller validates it
// against the active catalog before calling PatchFinding.
type FindingPatch struct {
	Name      *string
	VulnClass *string
	Severity  *string
	Status    *string
	CWE       *FindingCWEPatch
}

// FindingCWEPatch is a validated CWE assignment for FindingPatch.
type FindingCWEPatch struct {
	IDs     []string
	Primary string
	Source  string
	Catalog *CWECatalogVersion
}

// PatchFinding applies every present field in one transaction, so a failure in any
// step leaves the finding unchanged. found=false (with nothing written) means the
// finding does not exist. from is the status before the change; notified reports
// whether a status-change event was registered.
func (d *DB) PatchFinding(ctx context.Context, id int64, p FindingPatch) (found bool, from string, notified bool, err error) {
	err = d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		var txErr error
		found, from, notified, txErr = patchFindingTx(ctx, tx, id, p)
		return txErr
	})
	if errors.Is(err, errFindingPatchVanished) {
		// The row disappeared mid-transaction: the rollback already discarded every write.
		return false, "", false, nil
	}
	if err != nil {
		return false, "", false, err
	}
	return found, from, notified, nil
}

var errFindingPatchVanished = errors.New("finding disappeared during patch")

func patchFindingTx(ctx context.Context, tx *sql.Tx, id int64, p FindingPatch) (found bool, from string, notified bool, err error) {
	var nodeID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT node_id FROM findings WHERE id=$1 FOR UPDATE`, id).Scan(&nodeID); err == sql.ErrNoRows {
		return false, "", false, nil
	} else if err != nil {
		return false, "", false, err
	}

	keys := map[string]any{}
	var sets []string
	args := []any{id}
	addField := func(col, key string, value *string) {
		if value == nil {
			return
		}
		args = append(args, *value)
		sets = append(sets, fmt.Sprintf("%s=$%d", col, len(args)))
		keys[key] = *value
	}
	addField("name", "name", p.Name)
	addField("vulnclass", "vulnclass", p.VulnClass)
	addField("severity", "severity", p.Severity)
	if len(sets) > 0 {
		var returned sql.NullInt64
		if err := tx.QueryRowContext(ctx, `UPDATE findings SET `+strings.Join(sets, ", ")+` WHERE id=$1 RETURNING node_id`, args...).Scan(&returned); err != nil {
			return false, "", false, err
		}
		if err := mirrorFindingNodePayload(ctx, tx, returned, keys); err != nil {
			return false, "", false, err
		}
	}

	if p.Status != nil {
		var statusFound bool
		from, statusFound, _, notified, err = SetFindingStatusTx(ctx, tx, id, *p.Status)
		if err != nil {
			return false, from, false, err
		}
		if !statusFound {
			return false, "", false, errFindingPatchVanished
		}
	}

	if p.CWE != nil {
		n, err := setFindingCWEsTx(tx, id, p.CWE.IDs, p.CWE.Primary, p.CWE.Source, p.CWE.Catalog)
		if err != nil {
			return false, from, false, err
		}
		if n == 0 {
			return false, from, false, errFindingPatchVanished
		}
	}
	return true, from, notified, nil
}

// mirrorFindingNodePayload copies the changed scalar fields onto the originating
// exploration node so the per-task view stays in sync.
func mirrorFindingNodePayload(ctx context.Context, tx *sql.Tx, nodeID sql.NullInt64, keys map[string]any) error {
	if !nodeID.Valid || len(keys) == 0 {
		return nil
	}
	payload, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE exploration_nodes SET payload = payload || $1::jsonb WHERE id=$2`, string(payload), nodeID.Int64)
	return err
}
