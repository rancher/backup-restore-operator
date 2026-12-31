package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreateTarAndGzipClosesFile checks that the backup file is closed when CreateTarAndGzip returns. Some storage
// uploads a file only when it is closed, so a backup that is still open can be lost.
//
// Linux shows the open files of a process as links in the directory /proc/self/fd. The test creates a backup and then
// reads these links. When a link points to the backup file, the file is still open and the test fails.
func TestCreateTarAndGzipClosesFile(t *testing.T) {
	const fdDir = "/proc/self/fd"
	if _, err := os.Stat(fdDir); err != nil {
		t.Skipf("%s is not available: %v", fdDir, err)
	}

	backupPath, targetPath := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(backupPath, "resource.json"), []byte("{}"), 0o600))
	require.NoError(t, CreateTarAndGzip(backupPath, targetPath, "backup.tar.gz", "test"))

	fds, err := os.ReadDir(fdDir)
	require.NoError(t, err)

	for _, fd := range fds {
		// Ignore the error, because some of the listed files are already closed again.
		openFile, _ := os.Readlink(filepath.Join(fdDir, fd.Name()))
		assert.NotEqual(t, filepath.Join(targetPath, "backup.tar.gz"), openFile, "Expected the backup file to be closed")
	}
}
