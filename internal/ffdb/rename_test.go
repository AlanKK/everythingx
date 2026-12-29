package ffdb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AlanKK/everythingx/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBulkStoreEvents_DirRenameSequences replays several folder renames that
// macOS reported within one flush window (issue #136). Existence is checked at
// flush time, so only the final state of the disk is visible, and a folder
// rename carries no events for the folder's contents.
func TestBulkStoreEvents_DirRenameSequences(t *testing.T) {
	tests := []struct {
		name    string
		indexed []string // before the batch; a trailing slash marks a folder
		onDisk  []string // folders that exist at flush time
		renames []string // rename events, in order
		want    []string
	}{
		{
			name:    "mv A B; mv C A",
			indexed: []string{"A/", "A/a.zip", "C/", "C/c.zip"},
			onDisk:  []string{"A", "B"},
			renames: []string{"A", "B", "C", "A"},
			want:    []string{"A", "A/c.zip", "B", "B/a.zip"},
		},
		{
			// The first event for A is missing, so nothing says where its
			// contents went, but they must not block C's rename.
			name:    "target still indexed",
			indexed: []string{"A/", "A/a.zip", "C/", "C/c.zip"},
			onDisk:  []string{"A", "B"},
			renames: []string{"B", "C", "A"},
			want:    []string{"A", "A/c.zip", "B"},
		},
		{
			name:    "mv A B; mv B A",
			indexed: []string{"A/", "A/a.zip"},
			onDisk:  []string{"A"},
			renames: []string{"A", "B", "B", "A"},
			want:    []string{"A", "A/a.zip"},
		},
		{
			name:    "mv A B; mv B A, merged events",
			indexed: []string{"A/", "A/a.zip"},
			onDisk:  []string{"A"},
			renames: []string{"B", "A"},
			want:    []string{"A", "A/a.zip"},
		},
		{
			// Only when FSEvents keeps T's two events apart. It may merge them,
			// since both are for the same folder, and then the order is lost.
			name:    "swap through a temporary name",
			indexed: []string{"A/", "A/a.zip", "B/", "B/b.zip"},
			onDisk:  []string{"A", "B"},
			renames: []string{"A", "T", "B", "A", "T", "B"},
			want:    []string{"A", "A/b.zip", "B", "B/a.zip"},
		},
		{
			name:    "mv A B; mv B C",
			indexed: []string{"A/", "A/a.zip"},
			onDisk:  []string{"C"},
			renames: []string{"A", "B", "B", "C"},
			want:    []string{"C", "C/a.zip"},
		},
		{
			name:    "chain interleaved with another rename",
			indexed: []string{"A/", "A/a.zip", "D/", "D/d.zip"},
			onDisk:  []string{"C", "E"},
			renames: []string{"A", "B", "D", "E", "B", "C"},
			want:    []string{"C", "C/a.zip", "E", "E/d.zip"},
		},
		{
			name:    "source not indexed",
			onDisk:  []string{"B"},
			renames: []string{"A", "B"},
			want:    []string{"B"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			db, err := CreateDB(filepath.Join(t.TempDir(), "test.db"))
			require.NoError(t, err)
			defer db.Close()
			// Any statement outside the batch's transaction would hang.
			db.SetMaxOpenConns(1)

			var seed []shared.EventRecord
			for _, p := range tc.indexed {
				rec := shared.EventRecord{Filename: filepath.Base(p), Path: filepath.Join(root, p), FoundOnScan: true}
				if p[len(p)-1] == '/' {
					rec.ObjectType = shared.ItemIsDir
				}
				seed = append(seed, rec)
			}
			require.NoError(t, BulkStoreEvents(db, &seed))

			for _, d := range tc.onDisk {
				require.NoError(t, os.Mkdir(filepath.Join(root, d), 0o755))
			}
			// Unrelated files around the renames must survive the batch.
			unrelated := func(name string) shared.EventRecord {
				p := filepath.Join(root, name)
				require.NoError(t, os.WriteFile(p, nil, 0o644))
				return shared.EventRecord{Filename: name, Path: p}
			}
			events := []shared.EventRecord{unrelated("z_before")}
			for _, p := range tc.renames {
				events = append(events, shared.EventRecord{
					Filename: p, Path: filepath.Join(root, p), ObjectType: shared.ItemIsDir, IsRename: true,
				})
			}
			events = append(events, unrelated("z_after"))
			assert.NoError(t, BulkStoreEvents(db, &events))

			rows, err := db.Query("SELECT fullpath, filename FROM files ORDER BY fullpath")
			require.NoError(t, err)
			defer rows.Close()
			var got []string
			for rows.Next() {
				var p, name string
				require.NoError(t, rows.Scan(&p, &name))
				assert.Equal(t, filepath.Base(p), name)
				rel, err := filepath.Rel(root, p)
				require.NoError(t, err)
				got = append(got, rel)
			}
			assert.Equal(t, append(tc.want, "z_after", "z_before"), got)
		})
	}
}
