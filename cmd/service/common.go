package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/AlanKK/everythingx/internal/ffdb"
	"github.com/AlanKK/everythingx/internal/shared"
	"github.com/AlanKK/everythingx/internal/version"
)

var dbChannel chan *shared.EventRecord

// walkChannel carries entries found by walking a renamed or moved folder
// (Linux only; nil elsewhere, so the writer never selects it). It is separate
// from dbChannel so a large walk never takes up the buffer the event reader
// depends on, and it carries chunks so a walk costs one flush per chunk
// rather than one per entry when caching is off.
var walkChannel chan []shared.EventRecord
var fullPathLikeQueryEach = ffdb.FullPathLikeQueryEach
var fileExists = shared.FileExists

var verbose bool

type Config struct {
	ConfigPath   string
	MonitorPaths []string
	Excludes     []string
	DBPath       string
	NoCache      bool
	Verbose      bool
}

var config Config

// defaultConfigPath is where the service looks for its settings when
// --config is not given. The same path on Linux and macOS.
const defaultConfigPath = "/usr/local/etc/everythingxd.conf"

// parseArgs builds the Config from the config file and the command line.
// The file is read first and the command line overrides it: a command-line
// --monitor_path replaces the file's, a command-line --exclude adds to the
// file's. A missing file is fine unless --config named it. showVersion is set
// when --version was given.
func parseArgs(flags *flag.FlagSet, args []string, defaultConfig string) (cfg Config, showVersion bool, err error) {
	monitorPaths := &pathList{values: []string{"/"}}
	excludes := &pathList{}
	var configPath string
	flags.StringVar(&configPath, "config", defaultConfig, "Settings file, read before the command line")
	flags.Var(monitorPaths, "monitor_path", "Paths to index, comma-separated or repeated. Glob patterns such as /mnt/sdb* are allowed")
	flags.Var(excludes, "exclude", "Paths to leave out of the index, comma-separated or repeated. Glob patterns such as /home/*/.snapshots are allowed")
	flags.StringVar(&cfg.DBPath, "db_path", "/var/lib/everythingx/files.db", "Path to the database file")
	flags.BoolVar(&cfg.NoCache, "nocache", false, "Disable caching")
	flags.BoolVar(&cfg.Verbose, "verbose", false, "Enable verbose logging")
	flags.BoolVar(&showVersion, "version", false, "Display version information and exit")

	path, explicit := findConfigArg(args, defaultConfig)
	if err = loadConfigFile(flags, path, explicit); err != nil {
		return cfg, false, err
	}
	monitorPaths.set = false // a command-line --monitor_path replaces the file's

	if err = flags.Parse(args); err != nil {
		return cfg, false, err
	}
	if flags.NArg() > 0 {
		return cfg, false, fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	cfg.ConfigPath = path
	cfg.MonitorPaths = monitorPaths.values
	cfg.Excludes = excludes.values
	if len(cfg.MonitorPaths) == 0 {
		return cfg, false, errors.New("at least one monitor_path is required")
	}
	return cfg, showVersion, nil
}

// findConfigArg finds --config in args ahead of the full parse, since the
// file has to be applied before the command line. explicit reports whether
// it was given.
func findConfigArg(args []string, defaultConfig string) (path string, explicit bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || !strings.HasPrefix(a, "-") {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name != "config" {
			continue
		}
		if hasValue {
			return value, true
		}
		if i+1 < len(args) {
			return args[i+1], true
		}
	}
	return defaultConfig, false
}

// loadConfigFile applies a settings file to flags. Each line is
// "option = value", using the command-line option names without dashes;
// a list option may appear on several lines. Blank lines and lines starting
// with # are ignored.
func loadConfigFile(flags *flag.FlagSet, path string, required bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !required {
			log.Printf("No config file at %s; indexing everything under / with nothing excluded", path)
			return nil
		}
		return fmt.Errorf("reading config file: %w", err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(key), "-"))
		value = strings.TrimSpace(value)
		if !ok || key == "" {
			return fmt.Errorf("%s:%d: expected \"option = value\", got %q", path, i+1, line)
		}
		if key == "config" || key == "version" || flags.Lookup(key) == nil {
			return fmt.Errorf("%s:%d: unknown option %q", path, i+1, key)
		}
		if err := flags.Set(key, value); err != nil {
			return fmt.Errorf("%s:%d: %s: %v", path, i+1, key, err)
		}
	}
	log.Printf("Read settings from %s", path)
	return nil
}

func getCommandLineArgs() Config {
	cfg, showVersion, err := parseArgs(flag.CommandLine, os.Args[1:], defaultConfigPath)
	if err != nil {
		log.Fatal(err)
	}
	config = cfg
	activeScope = newScope(config.MonitorPaths, config.Excludes)

	if config.DBPath == "" {
		log.Fatal("Database path is required")
	}
	if config.NoCache {
		log.Println("--nocache is enabled.")
	}
	if config.Verbose {
		log.Println("--verbose logging is enabled.")
		verbose = true
	}
	if showVersion {
		fmt.Println("everythingxd service", version.Info())
		os.Exit(0)
	}
	log.Printf("Index scope: %s", activeScope)

	return config
}

func setupDatabase(databasePath string) (*sql.DB, bool) {
	var err error
	var db *sql.DB
	var new = false

	if shared.FileExists(databasePath) {
		db, err = ffdb.OpenDB(databasePath)
		if err != nil {
			log.Println("Database does not exist: ", databasePath)
		}
	} else {
		log.Println("Database does not exist. Creating ", databasePath)
		if err = os.MkdirAll(filepath.Dir(databasePath), 0755); err != nil {
			log.Fatal("Error creating database directory: ", err)
		}
		db, err = ffdb.CreateDB(databasePath)
		if err != nil {
			log.Fatal("Error creating database: ", err)
		}
		new = true
	}

	count, err := ffdb.RecordCount(db)
	if err != nil {
		log.Fatal("Error getting record count: ", err)
	}
	log.Printf("Opened database %s. %d records", databasePath, count)

	return db, new
}

func scanHomeDirs() {
	startTime := time.Now()

	homeDir := shared.GetHomeDirPath()
	if !activeScope.inScope(homeDir) {
		return
	}
	log.Printf("Scanning %s", homeDir)

	scanDisk(homeDir, "")
	deleteMissing(homeDir)

	elapsedTime := time.Since(startTime)
	log.Printf("Scan of %s completed in %s", homeDir, elapsedTime)
}

// Create a delay before writing to the db. FSEvents / fanotify may send
// create events for files that are quickly deleted or don't exist yet.
// The delay runs from the first queued event, so the events of one burst (such
// as the two halves of a folder rename on macOS) are stored together.
func databaseWriter(db *sql.DB, noCache bool) {
	log.Println("databaseWriter thread started.")

	maxQueueSize := 100000
	delayTime := 10 * time.Second
	if noCache {
		maxQueueSize = 1
		delayTime = 500 * time.Millisecond
	}
	runDatabaseWriter(db, maxQueueSize, delayTime)
}

// runDatabaseWriter is databaseWriter with the queue limits as parameters.
func runDatabaseWriter(db *sql.DB, maxQueueSize int, delayTime time.Duration) {
	var eventRecordQueue = []shared.EventRecord{}
	log.Printf("Queue %p", &eventRecordQueue)

	// flushTimer runs only while the queue is non-empty.
	var flushDue time.Time
	flushTimer := time.NewTimer(delayTime)
	flushTimer.Stop()
	defer flushTimer.Stop()

	flush := func() {
		flushTimer.Stop()
		err := ffdb.BulkStoreEvents(db, &eventRecordQueue)
		if err != nil {
			log.Println("Error writing to db: ", err)
		}
		eventRecordQueue = eventRecordQueue[:0]
		if cap(eventRecordQueue) > 10000 {
			eventRecordQueue = make([]shared.EventRecord, 0, 1000)
		}
	}

	enqueue := func(records ...shared.EventRecord) {
		// The timer is not served while events keep coming, so check here
		// too. An overdue queue is flushed before adding to it: the new
		// record may be the first half of a rename.
		if len(eventRecordQueue) > 0 && !time.Now().Before(flushDue) {
			flush()
		}
		if len(eventRecordQueue) == 0 {
			flushDue = time.Now().Add(delayTime)
			flushTimer.Reset(delayTime)
		}
		eventRecordQueue = append(eventRecordQueue, records...)
		if len(eventRecordQueue) >= maxQueueSize {
			flush()
		}
	}

	events, walks := dbChannel, walkChannel
	for {
		// Drain dbChannel first so the event reader never waits behind a
		// folder walk; walk chunks are taken only when no event is pending.
		select {
		case event, ok := <-events:
			if !ok {
				return
			}
			enqueue(*event)
			continue
		default:
		}

		select {
		case event, ok := <-events:
			if !ok {
				return
			}
			enqueue(*event)
		case chunk, ok := <-walks:
			if !ok {
				walks = nil
				continue
			}
			enqueue(chunk...)
		case <-flushTimer.C:
			if len(eventRecordQueue) > 0 {
				flush()
			}
		}
	}
}

// If a file is missing, create an EventRecord with a delete action.
func deleteMissing(root string) {
	startTime := time.Now()

	var totalFiles, filesExist, filesMissing int

	// Query root + "/" so a sweep of /home does not also cover /homework.
	prefix := root
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	err := fullPathLikeQueryEach(prefix, func(fullpath string) {
		if !fileExists(fullpath) {
			eventRecord := &shared.EventRecord{
				Filename:   "",
				Path:       fullpath,
				ObjectType: 0,
				EventID:    0,
				EventTime:  0,
			}

			dbChannel <- eventRecord
			filesMissing++
		} else {
			filesExist++
		}
		totalFiles++
	})
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("DB cleanup complete. Total files %d, found %d, missing %d, elapsed time %s", totalFiles, filesExist, filesMissing, time.Since(startTime).String())
}

// deleteMissingAll runs deleteMissing over every monitored area. It sweeps
// the literal prefix of each root pattern (/mnt for /mnt/sdb*), so files from
// a drive that has since been removed are cleaned up too.
func deleteMissingAll() {
	for _, root := range activeScope.cleanupRoots() {
		deleteMissing(root)
	}
}

// scanAll scans every monitor root. The home directory goes first when it is
// in scope, since that is where people search most, and is then skipped in
// the root that contains it.
func scanAll() {
	homeDir := shared.GetHomeDirPath()
	homeFirst := activeScope.inScope(homeDir)
	if homeFirst {
		scanDisk(homeDir, "")
	}
	for _, root := range activeScope.expandRoots() {
		if homeFirst && root == homeDir {
			continue
		}
		skip := ""
		if homeFirst && isUnderPath(homeDir, root) {
			skip = homeDir
		}
		scanDisk(root, skip)
	}
}

// isUnderPath reports whether path is root or lies below it. Both must be
// clean absolute paths.
func isUnderPath(path string, root string) bool {
	if root == "/" {
		return strings.HasPrefix(path, "/")
	}
	return path == root || strings.HasPrefix(path, root+"/")
}

// scopeFile is the sidecar file that records the scope the index was built
// with, so a change of --monitor_path or --exclude can be detected at startup.
func scopeFile(dbPath string) string {
	return dbPath + ".scope"
}

func scopeFingerprint(s *scope) string {
	var b strings.Builder
	roots := append([]string(nil), s.rootPatterns()...)
	excludes := append([]string(nil), s.excludePatterns()...)
	sort.Strings(roots)
	sort.Strings(excludes)
	for _, r := range roots {
		b.WriteString("root " + r + "\n")
	}
	for _, e := range excludes {
		b.WriteString("exclude " + e + "\n")
	}
	return b.String()
}

// savedScope reads the scope recorded for the index at dbPath. A missing file
// means the index predates scope settings: it covered "/" minus the paths
// those versions excluded in code.
func savedScope(dbPath string) *scope {
	data, err := os.ReadFile(scopeFile(dbPath))
	if err != nil {
		return newScope([]string{"/"}, legacyExcludes)
	}
	var roots, excludes []string
	for _, line := range strings.Split(string(data), "\n") {
		if r, ok := strings.CutPrefix(line, "root "); ok {
			roots = append(roots, r)
		} else if e, ok := strings.CutPrefix(line, "exclude "); ok {
			excludes = append(excludes, e)
		}
	}
	return newScope(roots, excludes)
}

func saveScope(dbPath string, s *scope) {
	if err := os.WriteFile(scopeFile(dbPath), []byte(scopeFingerprint(s)), 0644); err != nil {
		log.Printf("Warning: could not record index scope in %s: %v", scopeFile(dbPath), err)
	}
}

// purgeOutOfScope deletes every indexed path that the current scope leaves
// out, e.g. after adding an --exclude. deleteMissing cannot do this, because
// those files still exist.
func purgeOutOfScope() {
	startTime := time.Now()
	var total, purged int
	err := fullPathLikeQueryEach("/", func(fullpath string) {
		total++
		if activeScope.inScope(fullpath) {
			return
		}
		// IsDelete is required: without it the writer checks existence and
		// would keep the row, since the file is still on disk.
		dbChannel <- &shared.EventRecord{Path: fullpath, IsDelete: true}
		purged++
	})
	if err != nil {
		log.Printf("Error purging out-of-scope paths: %v", err)
		return
	}
	log.Printf("Purged %d of %d indexed paths that are outside the monitored paths or excluded, elapsed time %s", purged, total, time.Since(startTime))
}

// waitForWriter blocks until dbChannel is empty and the writer has had time
// to flush what it took from it (it flushes at least every 10s). Swappable in
// tests.
var waitForWriter = func() {
	for len(dbChannel) > 0 {
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(15 * time.Second)
}

// reconcileScope brings an existing index in line with the configured scope
// when --monitor_path or --exclude changed since it was built: paths now out
// of scope are removed and, if the roots changed, the roots are scanned. The
// new scope is recorded only once that is done, so an interrupted run is
// retried at the next start. Run it in the background after monitoring has
// started.
func reconcileScope(dbPath string, dbIsNew bool) {
	if dbIsNew {
		waitForWriter()
		saveScope(dbPath, activeScope)
		return
	}
	old := savedScope(dbPath)
	if scopeFingerprint(old) == scopeFingerprint(activeScope) {
		if !shared.FileExists(scopeFile(dbPath)) {
			saveScope(dbPath, activeScope)
		}
		return
	}
	log.Printf("Index scope changed (was %s), updating the index", old)
	purgeOutOfScope()
	if scopeFingerprint(newScope(old.rootPatterns(), nil)) != scopeFingerprint(newScope(activeScope.rootPatterns(), nil)) {
		scanAll()
	}
	waitForWriter()
	saveScope(dbPath, activeScope)
	log.Println("Index scope update complete")
}

// objectTypeFromDirEntry maps the type bits WalkDir already read to an
// ObjectType, avoiding an extra lstat per entry.
func objectTypeFromDirEntry(d fs.DirEntry) shared.ObjectType {
	t := d.Type()
	switch {
	case t.IsRegular():
		return shared.ItemIsFile
	case t.IsDir():
		return shared.ItemIsDir
	case t&fs.ModeSymlink != 0:
		return shared.ItemIsSymlink
	case t&fs.ModeNamedPipe != 0:
		return shared.ItemIsNamedPipe
	case t&fs.ModeSocket != 0:
		return shared.ItemIsSocket
	case t&fs.ModeCharDevice != 0:
		return shared.ItemIsCharDevice
	case t&fs.ModeDevice != 0:
		return shared.ItemIsBlockDevice
	default:
		return shared.ItemIsFile
	}
}

func scanDisk(path string, skipPath string) {
	startTime := time.Now()

	var fileCount, dirCount, linkCount, pipeCount, socketCount, charDeviceCount, blockDeviceCount int
	var objType shared.ObjectType = shared.ItemIsFile

	filepath.WalkDir(path, func(path string, file fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				reportPermissionError(path)
				if file == nil || file.IsDir() {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if skipPath != "" && path == skipPath {
			if file.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !activeScope.inScope(path) {
			if file.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case file.Type().IsRegular():
			fileCount++
			objType = shared.ItemIsFile
		case file.IsDir():
			dirCount++
			objType = shared.ItemIsDir
		case file.Type()&fs.ModeSymlink != 0:
			linkCount++
			objType = shared.ItemIsSymlink
		case file.Type()&fs.ModeNamedPipe != 0:
			pipeCount++
			objType = shared.ItemIsNamedPipe
		case file.Type()&fs.ModeSocket != 0:
			socketCount++
			objType = shared.ItemIsSocket
		case file.Type()&fs.ModeCharDevice != 0:
			charDeviceCount++
			objType = shared.ItemIsCharDevice
		case file.Type()&fs.ModeDevice != 0:
			blockDeviceCount++
			objType = shared.ItemIsBlockDevice
		default:
			log.Printf("Unknown file type: %s", path)
		}

		eventRecord := &shared.EventRecord{
			Filename:    file.Name(),
			Path:        path,
			ObjectType:  objType,
			EventID:     0,
			EventTime:   0,
			FoundOnScan: true,
		}

		dbChannel <- eventRecord

		return nil
	})

	log.Printf("Scan complete. Files/dirs: %d/%d. Pipes: %d, Sockets: %d, Char Devices: %d, Block Devices: %d. Elapsed time: %s", fileCount, dirCount, pipeCount, socketCount, charDeviceCount, blockDeviceCount, time.Since(startTime).String())
}

// Scan the database for file paths and check if they still exist on the filesystem.
