package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/rancher/backup-restore-operator/pkg/apis/resources.cattle.io/v1"
	"github.com/stretchr/testify/require"
)

// A backup that cannot remove its old objects still has to keep its schedule.
// Failing the reconcile there leaves the snapshot due, so the controller writes
// another backup and retries the same deletion on every pass.
func TestRetentionFailureKeepsTheSnapshotSchedule(t *testing.T) {
	const (
		name = "retention-test"
		ns   = "kube-system"
	)
	dir := t.TempDir()
	// os.Remove fails with ENOTEMPTY on a non-empty directory whatever user the
	// test runs as, unlike a permission bit that root ignores.
	stuck := filepath.Join(dir, name+"-"+ns+"-1.tar.gz")
	require.NoError(t, os.Mkdir(stuck, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(stuck, "keep"), []byte("x"), 0o644))
	newest := filepath.Join(dir, name+"-"+ns+"-2.tar.gz")
	require.NoError(t, os.WriteFile(newest, []byte("x"), 0o644))
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(stuck, old, old))

	h := &handler{defaultBackupMountPath: dir, kubeSystemNS: ns}
	backup := &v1.Backup{Spec: v1.BackupSpec{Schedule: "@hourly", RetentionCount: 1}}
	backup.SetName(name)

	// The deletion does fail.
	require.Error(t, h.deleteBackupsFollowingRetentionPolicy(backup))

	// The snapshot still gets its next run.
	schedule, err := h.pruneAndSchedule(backup)
	require.NoError(t, err)
	require.False(t, schedule.Next(time.Now()).IsZero())
}

// The schedule itself is still validated: an unusable schedule is an error.
func TestPruneAndScheduleRejectsAnInvalidSchedule(t *testing.T) {
	h := &handler{defaultBackupMountPath: t.TempDir(), kubeSystemNS: "kube-system"}
	backup := &v1.Backup{Spec: v1.BackupSpec{Schedule: "not a cron schedule"}}
	backup.SetName("invalid")
	_, err := h.pruneAndSchedule(backup)
	require.Error(t, err)
}
