package ffdb

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AlanKK/everythingx/internal/shared"
)

func TestCreateDB(t *testing.T) {
	testDBPath := "test.db"

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()

	// Check if the table exists
	row := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='files'")
	var tableName string
	err = row.Scan(&tableName)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if tableName != "files" {
		t.Fatalf("Expected table name to be 'files', got %s", tableName)
	}

	// Check if the filename search index exists
	row = db.QueryRow("SELECT name FROM sqlite_master WHERE type='index' AND name='idx_filename_search'")
	var indexName string
	err = row.Scan(&indexName)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if indexName != "idx_filename_search" {
		t.Fatalf("Expected index name to be 'idx_filename_search', got %s", indexName)
	}
}

func TestGetRecord(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert test data
	for i := 1; i < 100; i++ {
		result := shared.SearchResult{
			Fullpath:   fmt.Sprintf("/path/to/testfile%02d.txt", i),
			ObjectType: shared.ItemIsFile,
		}
		_, err = db.Exec("INSERT INTO files (filename, fullpath, object_type, search_name) VALUES (?, ?, ?, ?)", filepath.Base(result.Fullpath), result.Fullpath, result.ObjectType, SearchName(filepath.Base(result.Fullpath)))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Test prefixSearch function
	numResults := 5
	results, err := PrefixSearch("testfile", numResults)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expectedResults := []shared.SearchResult{
		{Fullpath: "/path/to/testfile01.txt", ObjectType: shared.ItemIsFile},
		{Fullpath: "/path/to/testfile02.txt", ObjectType: shared.ItemIsFile},
		{Fullpath: "/path/to/testfile03.txt", ObjectType: shared.ItemIsFile},
		{Fullpath: "/path/to/testfile04.txt", ObjectType: shared.ItemIsFile},
		{Fullpath: "/path/to/testfile05.txt", ObjectType: shared.ItemIsFile},
	}
	if len(results) != len(expectedResults) {
		t.Fatalf("Expected %d results, got %d", len(expectedResults), len(results))
	}

	for i, result := range results {
		if result.Fullpath != expectedResults[i].Fullpath || result.ObjectType != expectedResults[i].ObjectType {
			t.Fatalf("Expected result %s/%d, got %s/%d", expectedResults[i].Fullpath, expectedResults[i].ObjectType, result.Fullpath, result.ObjectType)
		}
	}
}

// func TestGetCaseSensitiveRecord(t *testing.T) {
// 	testDBPath := "test.db"
// 	os.Remove(testDBPath)

// 	db, err := CreateDB(testDBPath)
// 	if err != nil {
// 		t.Fatalf("Expected no error, got %v", err)
// 	}
// 	defer db.Close()
// 	defer os.Remove(testDBPath)

// 	// Insert test data
// 	for i := 1; i < 100; i++ {
// 		_, err = db.Exec("INSERT INTO files (filename, fullpath) VALUES (?, ?)", fmt.Sprintf("testfile%02d.txt", i), fmt.Sprintf("/path/to/testfile%02d.txt", i))
// 		if err != nil {
// 			t.Fatalf("Expected no error, got %v", err)
// 		}
// 	}
// 	_, err = db.Exec("INSERT INTO files (filename, fullpath) VALUES (?, ?)", "Testfile01.txt", "/path/to/Testfile01.txt")
// 	if err != nil {
// 		t.Fatalf("Expected no error, got %v", err)
// 	}

// 	// Test prefixSearch function
// 	results, err := PrefixSearch("Test", 5)
// 	if err != nil {
// 		t.Fatalf("Expected no error, got %v", err)
// 	}

// 	if len(results) != 1 {
// 		t.Log(results)
// 		t.Fatalf("Expected 1 result, got %d", len(results))
// 	}
// }

func TestDeleteRecord(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert test data
	_, err = db.Exec("INSERT INTO files (filename, fullpath) VALUES (?, ?)", "testfile1.txt", "/path/to/testfile1.txt")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Delete the record
	err = DeleteRecord(db, "/path/to/testfile1.txt")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify the record was deleted
	row := db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath = ?", "/path/to/testfile1.txt")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}
}
func TestInsertRecord(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert a record
	err = InsertRecord(db, "testfile1.txt", "/path/to/testfile1.txt", 0, shared.ItemIsFile)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify the record was inserted
	row := db.QueryRow("SELECT filename, fullpath FROM files WHERE filename = ?", "testfile1.txt")
	var filename, fullpath string
	err = row.Scan(&filename, &fullpath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if filename != "testfile1.txt" || fullpath != "/path/to/testfile1.txt" {
		t.Fatalf("Expected filename 'testfile1.txt' and fullpath '/path/to/testfile1.txt', got filename '%s' and fullpath '%s'", filename, fullpath)
	}
}

func TestBulkInsertRecords(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert less than 100 records to test intermediate state
	for i := 1; i <= 50; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%02d.txt", i), fmt.Sprintf("/path/to/testfile%02d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify records are not yet committed
	row := db.QueryRow("SELECT COUNT(*) FROM files")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}

	// Insert more records to trigger bulk insert
	for i := 51; i <= 100; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%02d.txt", i), fmt.Sprintf("/path/to/testfile%02d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	err = CommitRecords(db)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify all records are committed
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 100 {
		t.Fatalf("Expected 100 records, got %d", count)
	}

	// Insert additional records to test subsequent bulk insert
	for i := 101; i <= 150; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%02d.txt", i), fmt.Sprintf("/path/to/testfile%02d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify intermediate state
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 100 {
		t.Fatalf("Expected 100 records, got %d", count)
	}

	// Commit remaining records
	err = CommitRecords(db)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify all records are committed
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 150 {
		t.Fatalf("Expected 150 records, got %d", count)
	}
}

func TestBulkStoreEvents(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	events := []shared.EventRecord{
		{Filename: "testfile1.txt", Path: "/tmp/testfile1.txt", EventID: 1, ObjectType: 0},
		{Filename: "testfile2.txt", Path: "/tmp/testfile2.txt", EventID: 2, ObjectType: 0},
		{Filename: "testfile3.txt", Path: "/tmp/testfile3.txt", EventID: 3, ObjectType: 0},
	}

	// Create the first file only, leaving the second to mimick FSE behavior of sending create events when no
	// file is actually created (or it is quickly deleted)
	file, err := os.Create(events[0].Path)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	file.Close()
	defer os.Remove(events[0].Path)

	// Insert the event that should be deleted
	err = InsertRecord(db, "testfile3.txt", "/tmp/testfile3.txt", 0, shared.ItemIsFile)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	err = BulkStoreEvents(db, &events)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify the records were inserted and deleted correctly
	row := db.QueryRow("SELECT COUNT(*) FROM files WHERE filename = ?", "testfile1.txt")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 1 {
		t.Fatalf("Expected 1 record, got %d", count)
	}

	row = db.QueryRow("SELECT COUNT(*) FROM files WHERE filename = ?", "testfile2.txt")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 1 record, got %d", count)
	}

	row = db.QueryRow("SELECT COUNT(*) FROM files WHERE filename = ?", "testfile3.txt")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}
}

func TestBulkStoreDuplicates(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	events := []shared.EventRecord{
		{Filename: "testfile1.txt", Path: "/tmp/testfile1.txt", EventID: 1, ObjectType: 0},
		{Filename: "testfile2.txt", Path: "/tmp/testfile2.txt", EventID: 2, ObjectType: 0},
		{Filename: "testfile3.txt", Path: "/tmp/testfile3.txt", EventID: 3, ObjectType: 0},
	}

	// Create the files so they get inserted into the db
	for i := range events {
		f, err := os.Create(events[i].Path)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
		f.Close()
		defer os.Remove(events[i].Path)
	}

	// Insert one file
	err = InsertRecord(db, events[0].Filename, events[0].Path, events[0].EventID, events[0].ObjectType)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Insert all and make sure we have three in the db
	err = BulkStoreEvents(db, &events)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	row := db.QueryRow("SELECT COUNT(*) FROM files")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 3 {
		t.Fatalf("Expected 3 records, got %d", count)
	}
}

func TestOpenDB(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	// Create a new database
	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	db.Close()
	defer os.Remove(testDBPath)

	// Test opening the existing database
	db, err = OpenDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()

	// Verify PRAGMA settings
	// case_sensitive_like pragma doesn't seem to respone to the query so it is omitted
	row := db.QueryRow("PRAGMA journal_mode")
	var journalMode string
	err = row.Scan(&journalMode)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("Expected PRAGMA journal_mode to be 'wal', got %s", journalMode)
	}

	// Verify the prepared search statement.
	if prefixSearchStmt == nil {
		t.Fatalf("Expected prefixSearchStmt to be prepared, but it is nil")
	}
}

func TestOpenDB_FileNotExist(t *testing.T) {
	testDBPath := "nonexistent.db"

	// Test opening a non-existent database
	_, err := OpenDB(testDBPath)
	if err == nil {
		t.Fatalf("Expected an error, got nil")
	}
}
func TestBulkInsertRecords1000(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert less than 1000 records to test intermediate state
	for i := 1; i <= 500; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%03d.txt", i), fmt.Sprintf("/path/to/testfile%03d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify records are not yet committed
	row := db.QueryRow("SELECT COUNT(*) FROM files")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}

	// Insert more records to trigger bulk insert
	for i := 501; i <= 1000; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%03d.txt", i), fmt.Sprintf("/path/to/testfile%03d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify all records are committed
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 1000 {
		t.Fatalf("Expected 1000 records, got %d", count)
	}

	// Insert additional records to test subsequent bulk insert
	for i := 1001; i <= 1500; i++ {
		err = BulkInsertRecords(db, fmt.Sprintf("testfile%03d.txt", i), fmt.Sprintf("/path/to/testfile%03d.txt", i))
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify intermediate state
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 1000 {
		t.Fatalf("Expected 1000 records, got %d", count)
	}

	// Commit remaining records
	err = CommitRecords(db)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Verify all records are committed
	row = db.QueryRow("SELECT COUNT(*) FROM files")
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 1500 {
		t.Fatalf("Expected 1500 records, got %d", count)
	}
}
func TestRecordCount(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Verify initial record count
	count, err := RecordCount(db)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}

	// Insert test data
	for i := 1; i <= 10; i++ {
		err = InsertRecord(db, fmt.Sprintf("testfile%02d.txt", i), fmt.Sprintf("/path/to/testfile%02d.txt", i), 0, shared.ItemIsFile)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Verify record count after insertion
	count, err = RecordCount(db)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 10 {
		t.Fatalf("Expected 10 records, got %d", count)
	}
}

// Verify order given to BulkStoreEvents is maintainded in DB for creates/deletes
func TestBulkStoreOrdering(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	numItems := 1000
	events := []shared.EventRecord{}
	for i := 1; i <= numItems; i++ {
		events = append(events, shared.EventRecord{
			Filename:   fmt.Sprintf("testfile%d.txt", i),
			Path:       fmt.Sprintf("/tmp/testfile%d.txt", i),
			EventID:    uint64(i),
			ObjectType: 0,
		})
	}

	for i := 1; i <= numItems; i++ {
		events = append(events, shared.EventRecord{
			Filename:   fmt.Sprintf("testfile%d.txt", i),
			Path:       fmt.Sprintf("/tmp/testfile%d.txt", i),
			EventID:    uint64(i),
			ObjectType: 0,
		})
	}

	// Insert all and make sure we have three in the db
	err = BulkStoreEvents(db, &events)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	row := db.QueryRow("SELECT COUNT(*) FROM files")
	var count int
	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}

	// Part 2, interleave the events
	events = events[:0]

	for i := 1; i <= numItems; i++ {
		events = append(events, shared.EventRecord{
			Filename:   fmt.Sprintf("testfile%d.txt", i),
			Path:       fmt.Sprintf("/tmp/testfile%d.txt", i),
			EventID:    uint64(i),
			ObjectType: 0,
		})
		events = append(events, shared.EventRecord{
			Filename:   fmt.Sprintf("testfile%d.txt", i),
			Path:       fmt.Sprintf("/tmp/testfile%d.txt", i),
			EventID:    uint64(i),
			ObjectType: 0,
		})
	}
	// Insert all and make sure we have three in the db
	err = BulkStoreEvents(db, &events)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	row = db.QueryRow("SELECT COUNT(*) FROM files")

	err = row.Scan(&count)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 records, got %d", count)
	}
}
func TestFullPathLikeQuery(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Insert test data
	testData := []struct {
		filename string
		fullpath string
	}{
		{"file1.txt", "/path/to/file1.txt"},
		{"file2.txt", "/path/to/file2.txt"},
		{"file3.txt", "/path/to/file3.txt"},
		{"anotherfile.txt", "/another/path/to/file.txt"},
	}

	for _, data := range testData {
		err = InsertRecord(db, data.filename, data.fullpath, 0, shared.ItemIsFile)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	}

	// Test FullPathLikeQuery function
	results, err := FullPathLikeQuery("/path/to/file")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expectedResults := []string{
		"/path/to/file1.txt",
		"/path/to/file2.txt",
		"/path/to/file3.txt",
	}

	if len(*results) != len(expectedResults) {
		t.Fatalf("Expected %d results, got %d", len(expectedResults), len(*results))
	}

	for i, result := range *results {
		if result != expectedResults[i] {
			t.Fatalf("Expected result %s, got %s", expectedResults[i], result)
		}
	}

	// Test with a different prefix
	results, err = FullPathLikeQuery("/another/path/to")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expectedResults = []string{
		"/another/path/to/file.txt",
	}

	if len(*results) != len(expectedResults) {
		t.Fatalf("Expected %d results, got %d", len(expectedResults), len(*results))
	}

	for i, result := range *results {
		if result != expectedResults[i] {
			t.Fatalf("Expected result %s, got %s", expectedResults[i], result)
		}
	}
}

// TestBulkStoreEvents_DirDeleteCascade tests the rm -rf scenario:
// A directory and its children are in the DB. The directory is deleted from
// disk. An event arrives with ObjectType=ItemIsDir and FileExists returns false.
// The cascade delete should remove the directory AND all children.
func TestBulkStoreEvents_DirDeleteCascade(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Seed DB with a directory and children (simulating prior scan)
	seed := []shared.EventRecord{
		{Filename: "project", Path: "/tmp/project", ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "main.go", Path: "/tmp/project/main.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "util.go", Path: "/tmp/project/util.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "sub", Path: "/tmp/project/sub", ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "helper.go", Path: "/tmp/project/sub/helper.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
	}
	err = BulkStoreEvents(db, &seed)
	if err != nil {
		t.Fatalf("Expected no error seeding DB, got %v", err)
	}

	assertCount(t, db, 5, "after seeding")

	// Directory has been rm -rf'd, so it no longer exists on disk.
	// The FS watcher fires a delete event for the dir only (children events dropped).
	deleteEvents := []shared.EventRecord{
		{Filename: "project", Path: "/tmp/project", ObjectType: shared.ItemIsDir},
	}
	err = BulkStoreEvents(db, &deleteEvents)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Cascade should have removed the dir and all 4 children
	assertCount(t, db, 0, "after cascade dir delete")
}

// TestBulkStoreEvents_DirRename tests the rename/move scenario:
// A directory is renamed (mv /tmp/projectA /tmp/projectB). The FS watcher
// fires a delete event for the old path and a create event for the new path.
// Only the directory events fire; children don't get individual events.
func TestBulkStoreEvents_DirRename(t *testing.T) {
	testDBPath := "test.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// Seed DB with a directory and children
	seed := []shared.EventRecord{
		{Filename: "projectA", Path: "/tmp/projectA", ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "main.go", Path: "/tmp/projectA/main.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "util.go", Path: "/tmp/projectA/util.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "sub", Path: "/tmp/projectA/sub", ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "helper.go", Path: "/tmp/projectA/sub/helper.go", ObjectType: shared.ItemIsFile, FoundOnScan: true},
	}
	err = BulkStoreEvents(db, &seed)
	if err != nil {
		t.Fatalf("Expected no error seeding DB, got %v", err)
	}

	assertCount(t, db, 5, "after seeding")

	// Create the new directory on disk so the create event's FileExists check passes
	os.MkdirAll("/tmp/projectB", 0755)
	defer os.RemoveAll("/tmp/projectB")

	// Rename events: old path removed (IsRename=true), new path created (IsRename=true).
	// FSEvents fires ItemRenamed on both old and new paths.
	renameEvents := []shared.EventRecord{
		{Filename: "projectA", Path: "/tmp/projectA", ObjectType: shared.ItemIsDir, IsRename: true},
		{Filename: "projectB", Path: "/tmp/projectB", ObjectType: shared.ItemIsDir, IsRename: true},
	}
	err = BulkStoreEvents(db, &renameEvents)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// Dir entry should be updated to new path
	row := db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath = ?", "/tmp/projectB")
	var newDirCount int
	err = row.Scan(&newDirCount)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if newDirCount != 1 {
		t.Fatalf("Expected dir /tmp/projectB in DB, got count %d", newDirCount)
	}

	// Dir entry should have updated filename
	row = db.QueryRow("SELECT filename FROM files WHERE fullpath = ?", "/tmp/projectB")
	var dirFilename string
	err = row.Scan(&dirFilename)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if dirFilename != "projectB" {
		t.Fatalf("Expected dir filename 'projectB', got '%s'", dirFilename)
	}

	// Children should have paths updated from /tmp/projectA/... to /tmp/projectB/...
	row = db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath LIKE ?", "/tmp/projectB/%")
	var newChildCount int
	err = row.Scan(&newChildCount)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if newChildCount != 4 {
		t.Fatalf("Expected 4 children under /tmp/projectB, got %d", newChildCount)
	}

	// No records should remain under the old path
	row = db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath LIKE ?", "/tmp/projectA%")
	var oldCount int
	err = row.Scan(&oldCount)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if oldCount != 0 {
		t.Fatalf("Expected 0 records under old path /tmp/projectA, got %d", oldCount)
	}

	// Verify specific child paths were rewritten correctly
	row = db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath = ?", "/tmp/projectB/sub/helper.go")
	var helperCount int
	err = row.Scan(&helperCount)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if helperCount != 1 {
		t.Fatalf("Expected /tmp/projectB/sub/helper.go in DB, got count %d", helperCount)
	}

	// Total should still be 5 (dir + 4 children, no data loss)
	assertCount(t, db, 5, "after rename")
}

func assertCount(t *testing.T, db *sql.DB, expected int, context string) {
	t.Helper()
	count := countAll(t, db)
	if count != expected {
		t.Fatalf("Expected %d records %s, got %d", expected, context, count)
	}
}

func countAll(t *testing.T, db *sql.DB) int {
	t.Helper()
	row := db.QueryRow("SELECT COUNT(*) FROM files")
	var count int
	if err := row.Scan(&count); err != nil {
		t.Fatalf("Expected no error counting, got %v", err)
	}
	return count
}

// TestBulkStoreEvents_DeleteAppliedWhenPathReused covers "mv A B; mv C A"
// within one flush window: by flush time A exists again (it is C now), but
// the delete event for the old A must still remove the old A's rows, and the
// later create event must re-insert A.
func TestBulkStoreEvents_DeleteAppliedWhenPathReused(t *testing.T) {
	testDBPath := "test_reuse.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	// A real directory, so FileExists(A) is true at flush time.
	dirA := t.TempDir()

	seed := []shared.EventRecord{
		{Filename: filepath.Base(dirA), Path: dirA, ObjectType: shared.ItemIsDir, FoundOnScan: true},
		{Filename: "old_a.zip", Path: dirA + "/old_a.zip", ObjectType: shared.ItemIsFile, FoundOnScan: true},
	}
	if err = BulkStoreEvents(db, &seed); err != nil {
		t.Fatalf("Expected no error seeding DB, got %v", err)
	}
	assertCount(t, db, 2, "after seeding")

	events := []shared.EventRecord{
		{Filename: filepath.Base(dirA), Path: dirA, ObjectType: shared.ItemIsDir, IsDelete: true}, // old A moved away
		{Filename: filepath.Base(dirA), Path: dirA, ObjectType: shared.ItemIsDir},                 // C moved into A
	}
	if err = BulkStoreEvents(db, &events); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	assertCount(t, db, 1, "after delete + re-create of the same path")
	var n int
	if err = db.QueryRow("SELECT COUNT(*) FROM files WHERE fullpath = ?", dirA+"/old_a.zip").Scan(&n); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if n != 0 {
		t.Fatalf("Expected the old A's child to be removed, still found %d row(s)", n)
	}
}

// TestBulkStoreEvents_ExistenceCheckWithoutDeleteFlag keeps the old
// behaviour for records that are not flagged as deletes (macOS events,
// deleteMissing): a path that exists at flush time is inserted, not deleted.
func TestBulkStoreEvents_ExistenceCheckWithoutDeleteFlag(t *testing.T) {
	testDBPath := "test_noflag.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)

	dir := t.TempDir()
	events := []shared.EventRecord{
		{Filename: filepath.Base(dir), Path: dir, ObjectType: shared.ItemIsDir},
	}
	if err = BulkStoreEvents(db, &events); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	assertCount(t, db, 1, "existing path without IsDelete is inserted")
}

// TestBulkStoreEvents_WritesInsideTransaction guards against executing the
// package-level statements outside the batch's transaction. With a single
// pooled connection, the transaction holds that connection, so any write
// that is not bound to the transaction waits for a free connection forever.
func TestBulkStoreEvents_WritesInsideTransaction(t *testing.T) {
	testDBPath := "test_tx.db"
	os.Remove(testDBPath)

	db, err := CreateDB(testDBPath)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	defer db.Close()
	defer os.Remove(testDBPath)
	db.SetMaxOpenConns(1)

	events := []shared.EventRecord{
		{Filename: "a.txt", Path: "/tmp/tx/a.txt", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "b.txt", Path: "/tmp/tx/b.txt", ObjectType: shared.ItemIsFile, FoundOnScan: true},
		{Filename: "a.txt", Path: "/tmp/tx/a.txt", ObjectType: shared.ItemIsFile, FoundOnScan: true}, // duplicate
		{Filename: "gone", Path: "/tmp/tx/does-not-exist", ObjectType: shared.ItemIsFile},            // delete
	}

	done := make(chan error, 1)
	go func() { done <- BulkStoreEvents(db, &events) }()
	select {
	case err = <-done:
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("BulkStoreEvents blocked: a write is not using the transaction's connection")
	}

	assertCount(t, db, 2, "after a batch with a duplicate and a delete")
}

func TestWritesAfterOpeningAnotherDB(t *testing.T) {
	first, err := CreateDB(filepath.Join(t.TempDir(), "first.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	first.SetMaxOpenConns(1)

	second, err := CreateDB(filepath.Join(t.TempDir(), "second.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	events := []shared.EventRecord{
		{Filename: "event.txt", Path: "/event.txt", ObjectType: shared.ItemIsFile, FoundOnScan: true},
	}
	if err := BulkStoreEvents(first, &events); err != nil {
		t.Errorf("writing events to first DB: %v", err)
	}

	// Fill one complete batch so BulkInsertRecords flushes it.
	defer func() { records = nil }()
	for i := 0; i < 1000; i++ {
		name := fmt.Sprintf("file-%d", i)
		if err := BulkInsertRecords(first, name, "/"+name); err != nil {
			t.Fatalf("inserting into first DB: %v", err)
		}
	}
	assertCount(t, first, 1001, "all writes target the first DB")
	assertCount(t, second, 0, "the second DB should be untouched")
}
