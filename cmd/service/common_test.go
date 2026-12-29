package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AlanKK/everythingx/internal/ffdb"
	"github.com/AlanKK/everythingx/internal/shared"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Mock implementations for testing
var originalDbChannel chan *shared.EventRecord

func setupTest() {
	originalDbChannel = dbChannel
}

func teardownTest() {
	fileExists = shared.FileExists
	fullPathLikeQueryEach = ffdb.FullPathLikeQueryEach
	dbChannel = originalDbChannel
}

func TestDeleteMissing(t *testing.T) {
	setupTest()
	defer teardownTest()

	testCases := []struct {
		name           string
		root           string
		dbPaths        []string
		existingFiles  map[string]bool
		expectedEvents int
	}{
		{
			name:           "All files exist",
			root:           "/test/path",
			dbPaths:        []string{"/test/path/file1.txt", "/test/path/file2.txt", "/test/path/subdir/file3.txt"},
			existingFiles:  map[string]bool{"/test/path/file1.txt": true, "/test/path/file2.txt": true, "/test/path/subdir/file3.txt": true},
			expectedEvents: 0,
		},
		{
			name:           "Some files missing",
			root:           "/test/path",
			dbPaths:        []string{"/test/path/file1.txt", "/test/path/file2.txt", "/test/path/subdir/file3.txt"},
			existingFiles:  map[string]bool{"/test/path/file1.txt": true, "/test/path/file2.txt": false, "/test/path/subdir/file3.txt": false},
			expectedEvents: 2,
		},
		{
			name:           "All files missing",
			root:           "/test/path",
			dbPaths:        []string{"/test/path/file1.txt", "/test/path/file2.txt", "/test/path/subdir/file3.txt"},
			existingFiles:  map[string]bool{},
			expectedEvents: 3,
		},
		{
			name:           "Empty path list",
			root:           "/test/path",
			dbPaths:        []string{},
			existingFiles:  map[string]bool{},
			expectedEvents: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {

			// Mock FileExists
			fileExists = func(path string) bool {
				exists, found := tc.existingFiles[path]
				return found && exists
			}

			testChannel := make(chan *shared.EventRecord, len(tc.dbPaths))
			dbChannel = testChannel

			// Mock FullPathLikeQueryEach
			fullPathLikeQueryEach = func(root string, fn func(string)) error {
				assert.Equal(t, tc.root+"/", root, "deleteMissing should query under root + \"/\"")
				for _, p := range tc.dbPaths {
					fn(p)
				}
				return nil
			}

			// Execute function in a goroutine
			done := make(chan struct{})
			go func() {
				deleteMissing(tc.root)
				close(done)
			}()

			// Collect events from channel
			var receivedEvents []*shared.EventRecord
			timeout := time.After(1 * time.Second)

		collectLoop:
			for i := 0; i < tc.expectedEvents; i++ {
				select {
				case event := <-testChannel:
					receivedEvents = append(receivedEvents, event)
				case <-timeout:
					break collectLoop
				}
			}

			<-done

			// Verify results
			assert.Equal(t, tc.expectedEvents, len(receivedEvents), "should have received expected number of events")

			// Check individual events
			for _, event := range receivedEvents {
				assert.Equal(t, "", event.Filename, "filename should be empty")
				assert.Contains(t, tc.dbPaths, event.Path, "path should be in original list")
				assert.Equal(t, shared.ObjectType(0), event.ObjectType, "object type should be 0")
				assert.Equal(t, uint64(0), event.EventID, "event ID should be 0")
				assert.Equal(t, int64(0), event.EventTime, "event time should be 0")

				// Verify this was actually a missing file
				exists, found := tc.existingFiles[event.Path]
				assert.False(t, found && exists, "event should only be generated for missing files")
			}
		})
	}
}

// TestDatabaseWriterStoresWalkChunks checks that the writer stores both event
// records and folder-walk chunks, with caching off as with --nocache.
func TestDatabaseWriterStoresWalkChunks(t *testing.T) {
	setupTest()
	defer teardownTest()
	originalWalkChannel := walkChannel
	defer func() { walkChannel = originalWalkChannel }()

	dir := t.TempDir()
	db, err := ffdb.CreateDB(filepath.Join(dir, "test.db"))
	assert.NoError(t, err)
	defer db.Close()

	files := filepath.Join(dir, "files")
	assert.NoError(t, os.Mkdir(files, 0o755))
	var chunk []shared.EventRecord
	for i := 0; i < 1500; i++ {
		p := filepath.Join(files, fmt.Sprintf("f%04d", i))
		assert.NoError(t, os.WriteFile(p, nil, 0o644))
		chunk = append(chunk, shared.EventRecord{Filename: filepath.Base(p), Path: p})
	}

	dbChannel = make(chan *shared.EventRecord, 10)
	walkChannel = make(chan []shared.EventRecord, 1)
	walkChannel <- chunk
	dbChannel <- &shared.EventRecord{Filename: "files", Path: files, ObjectType: shared.ItemIsDir}

	go databaseWriter(db, true)
	defer close(dbChannel)

	assert.Eventually(t, func() bool {
		n, err := ffdb.RecordCount(db)
		return err == nil && n == 1501
	}, 5*time.Second, 20*time.Millisecond)
}

// startRenameWriter indexes a folder "old" with nested contents, renames it
// to "new" on disk and starts a writer with the given flush delay. It returns
// the two halves of the rename as macOS reports them, and a function that
// lists the indexed paths relative to the test folder.
func startRenameWriter(t *testing.T, delay time.Duration) (oldRec, newRec *shared.EventRecord, indexed func() []string) {
	t.Helper()
	setupTest()

	dir := t.TempDir()
	db, err := ffdb.CreateDB(filepath.Join(dir, "test.db"))
	require.NoError(t, err)

	oldPath, newPath := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	seed := []shared.EventRecord{
		{Filename: "old", Path: oldPath, ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "n.txt", Path: oldPath + "/n.txt", FoundOnScan: true},
		{Filename: "sub", Path: oldPath + "/sub", ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "k.txt", Path: oldPath + "/sub/k.txt", FoundOnScan: true},
	}
	require.NoError(t, ffdb.BulkStoreEvents(db, &seed))
	require.NoError(t, os.Mkdir(newPath, 0o755))

	dbChannel = make(chan *shared.EventRecord, 10)
	events, done := dbChannel, make(chan struct{})
	go func() {
		defer close(done)
		runDatabaseWriter(db, 100000, delay)
	}()
	t.Cleanup(func() {
		close(events)
		<-done
		db.Close()
		teardownTest()
	})

	indexed = func() []string {
		rows, err := db.Query("SELECT fullpath FROM files ORDER BY fullpath")
		require.NoError(t, err)
		defer rows.Close()
		var paths []string
		for rows.Next() {
			var p string
			require.NoError(t, rows.Scan(&p))
			rel, err := filepath.Rel(dir, p)
			require.NoError(t, err)
			paths = append(paths, rel)
		}
		return paths
	}
	oldRec = &shared.EventRecord{Filename: "old", Path: oldPath, ObjectType: shared.ItemIsDir, IsRename: true}
	newRec = &shared.EventRecord{Filename: "new", Path: newPath, ObjectType: shared.ItemIsDir, IsRename: true}
	return oldRec, newRec, indexed
}

var renamedPaths = []string{"new", "new/n.txt", "new/sub", "new/sub/k.txt"}

// TestDatabaseWriterRenameAfterIdle covers issue #135: the first event after
// an idle period must wait for the rest of its burst, or a folder rename is
// split over two batches and its contents stay under the old path.
func TestDatabaseWriterRenameAfterIdle(t *testing.T) {
	const delay = 300 * time.Millisecond
	oldRec, newRec, indexed := startRenameWriter(t, delay)

	time.Sleep(delay + delay/2)
	dbChannel <- oldRec
	time.Sleep(delay / 6)
	dbChannel <- newRec

	time.Sleep(3 * delay)
	assert.Equal(t, renamedPaths, indexed())
}

// TestDatabaseWriterDelayStartsAtFirstEvent checks that the flush delay runs
// from the first queued event and not on a free-running clock, which could
// go off between the two halves of a rename.
func TestDatabaseWriterDelayStartsAtFirstEvent(t *testing.T) {
	const delay = 600 * time.Millisecond
	oldRec, newRec, indexed := startRenameWriter(t, delay)

	// The halves land on either side of one full delay after startup.
	time.Sleep(delay * 2 / 3)
	dbChannel <- oldRec
	time.Sleep(delay * 2 / 3)
	dbChannel <- newRec

	time.Sleep(2 * delay)
	assert.Equal(t, renamedPaths, indexed())
}
