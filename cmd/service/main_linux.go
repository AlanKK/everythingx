//go:build linux

package main

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/AlanKK/everythingx/internal/shared"
	"github.com/AlanKK/everythingx/internal/version"
	"golang.org/x/sys/unix"
)

// legacyExcludes are the paths versions before the config file excluded in
// code. They are not applied: the shipped config file lists them. They only
// describe how an index built by such a version was scoped, so upgrading
// does not trigger a needless purge (see savedScope).
var legacyExcludes = []string{"/proc", "/sys", "/run", "/dev", "/snap"}

func reportPermissionError(path string) {
	log.Printf("Permission denied scanning %s", path)
}

// fanotify event metadata layout from <linux/fanotify.h>
type fanotifyEventMetadata struct {
	EventLen    uint32
	Vers        uint8
	Reserved    uint8
	MetadataLen uint16
	Mask        uint64
	Fd          int32
	Pid         int32
}

const (
	fanotifyMetadataVersion = 3
	sizeofEventMetadata     = uint32(unsafe.Sizeof(fanotifyEventMetadata{}))
)

// resolvePathFromFD resolves a file descriptor to its path via /proc/self/fd.
func resolvePathFromFD(fd int32) string {
	link := fmt.Sprintf("/proc/self/fd/%d", fd)
	path, err := os.Readlink(link)
	if err != nil {
		return ""
	}
	return path
}

// parseFanotifyEvents reads raw bytes from the fanotify fd and returns EventRecords.
// mountFDMap maps filesystem IDs (fsid) to O_PATH file descriptors, used by
// parseDFIDNamePath to resolve parent directory file handles via open_by_handle_at.
// overflowed reports whether the kernel signaled FAN_Q_OVERFLOW, meaning events
// were dropped before we ever read them, so the index can no longer be trusted
// to be complete and a rescan is required.
//
// movedInDirs lists directories that appeared through a rename or move
// (FAN_MOVED_TO with FAN_ONDIR). fanotify reports only the directory itself,
// not its contents, and the old path is deleted from the index together with
// everything under it, so the caller must index the contents again.
func parseFanotifyEvents(buf []byte, mountFDMap map[[2]int32]int) (records []*shared.EventRecord, movedInDirs []string, overflowed bool) {
	n := len(buf)

	for offset := 0; offset+int(sizeofEventMetadata) <= n; {
		eventLen := binary.NativeEndian.Uint32(buf[offset:])
		vers := buf[offset+4]
		mask := binary.NativeEndian.Uint64(buf[offset+8:])
		fd := int32(binary.NativeEndian.Uint32(buf[offset+16:]))

		if vers != fanotifyMetadataVersion {
			break
		}

		eventEnd := offset + int(eventLen)
		if eventEnd > n {
			break
		}

		extraStart := offset + int(sizeofEventMetadata)
		offset = eventEnd

		if mask&unix.FAN_Q_OVERFLOW != 0 {
			overflowed = true
			continue
		}

		var path string
		if fd >= 0 {
			path = resolvePathFromFD(fd)
			unix.Close(int(fd))
		} else if extraStart < eventEnd {
			// no copy needed
			path = parseDFIDNamePath(buf[extraStart:eventEnd], mountFDMap)
		}

		if path == "" || !activeScope.inScope(path) {
			continue
		}

		isCreate := mask&unix.FAN_CREATE != 0 || mask&unix.FAN_MOVED_TO != 0
		isDelete := mask&unix.FAN_DELETE != 0 || mask&unix.FAN_MOVED_FROM != 0

		if !isCreate && !isDelete {
			continue
		}

		// For a pure delete the path is either gone or already taken by a new
		// object, so lstat says nothing about what was removed; FAN_ONDIR
		// below is the only reliable signal. Otherwise a file replaced by a
		// directory of the same name would be deleted as a directory.
		objType := shared.ItemIsFile
		if !(isDelete && !isCreate) {
			objType = objectTypeFromStat(path)
		}
		// objectTypeFromStat returns ItemIsFile when the item is already gone
		// (deleted, or renamed again before we got here). FAN_ONDIR is set by
		// the kernel for any directory event, so trust it over lstat.
		if mask&unix.FAN_ONDIR != 0 {
			objType = shared.ItemIsDir
		}

		if mask&unix.FAN_MOVED_TO != 0 && mask&unix.FAN_ONDIR != 0 {
			movedInDirs = append(movedInDirs, path)
		}

		newRecord := func(isDelete bool) *shared.EventRecord {
			recType := objType
			if isDelete && mask&unix.FAN_ONDIR == 0 {
				// As for a pure delete, lstat describes whatever is at the
				// path now, not what was removed.
				recType = shared.ItemIsFile
			}
			return &shared.EventRecord{
				Filename:   filepath.Base(path),
				Path:       path,
				ObjectType: recType,
				EventID:    0,
				EventTime:  time.Now().UnixNano(),
				IsDelete:   isDelete,
			}
		}
		if isDelete && isCreate {
			// The kernel merged a create and a delete of the same name, made
			// by the same process, that were still queued (for example a
			// program that removes and recreates a folder). Emit a
			// delete followed by an existence-checked record: whichever came
			// first, the old object's rows are removed and the path ends up
			// indexed only if something exists there at flush time.
			records = append(records, newRecord(true))
		}
		// A create, or the second half of a merged event, is left to the
		// existence check at flush time.
		records = append(records, newRecord(isDelete && !isCreate))
	}
	return records, movedInDirs, overflowed
}

// dfidNameInfo is the decoded content of a DFID_NAME info record: the parent
// directory's file handle plus the child filename.
type dfidNameInfo struct {
	fsid       [2]int32
	handleType int32
	handleData []byte
	name       string
}

// parseDFIDNameInfo decodes a DFID_NAME info record, reporting false if the
// record is truncated or carries no usable name.
//
// Info record layout (after fanotify_event_metadata):
//
//	header:       4 bytes  (info_type, pad, len)
//	fsid:         8 bytes  (two int32s)
//	handle_bytes: 4 bytes
//	handle_type:  4 bytes  (int32)
//	f_handle:     handle_bytes bytes
//	filename:     null-terminated string
//	[padding to FANOTIFY_EVENT_ALIGN, after the filename]
//
// The kernel (fanotify_fid_info_len / copy_fid_info_to_user in
// fs/notify/fanotify/fanotify_user.c) only pads the *end* of the whole info
// record to FANOTIFY_EVENT_ALIGN (4 bytes) so the next info record (or the
// next event) starts aligned. The filename itself is placed immediately
// after f_handle, with no padding in between.
func parseDFIDNameInfo(info []byte) (dfidNameInfo, bool) {
	const headerSize = 4                            // info_type(1) + pad(1) + len(2)
	const fsidSize = 8                              // __kernel_fsid_t = {int val[2]}
	const handleHeaderSize = 8                      // handle_bytes(4) + handle_type(4)
	const headerAndFsidSize = headerSize + fsidSize // = 12
	if len(info) < headerAndFsidSize+handleHeaderSize+1 {
		return dfidNameInfo{}, false
	}

	parsed := dfidNameInfo{
		fsid: [2]int32{
			int32(binary.NativeEndian.Uint32(info[headerSize:])),
			int32(binary.NativeEndian.Uint32(info[headerSize+4:])),
		},
		handleType: int32(binary.NativeEndian.Uint32(info[headerAndFsidSize+4:])),
	}

	handleBytes := int(binary.NativeEndian.Uint32(info[headerAndFsidSize:]))
	handleStart := headerAndFsidSize + handleHeaderSize
	if handleStart+handleBytes > len(info) {
		return dfidNameInfo{}, false
	}
	parsed.handleData = info[handleStart : handleStart+handleBytes]

	nameOffset := handleStart + handleBytes
	if nameOffset >= len(info) {
		return dfidNameInfo{}, false
	}
	parsed.name = unix.ByteSliceToString(info[nameOffset:])
	if parsed.name == "" || parsed.name == "." {
		return dfidNameInfo{}, false
	}

	return parsed, true
}

// parseDFIDNamePath resolves a full path from a DFID_NAME info record.
// With FAN_REPORT_DFID_NAME the kernel provides a file handle for the parent
// directory plus the child filename. We look up the correct mountFD from the
// event's fsid, open the parent dir via open_by_handle_at, read its path from
// /proc/self/fd, then join with the filename.
func parseDFIDNamePath(info []byte, mountFDMap map[[2]int32]int) string {
	parsed, ok := parseDFIDNameInfo(info)
	if !ok {
		return ""
	}

	mountFD, ok := mountFDMap[parsed.fsid]
	if !ok {
		log.Printf("parseDFIDNamePath: unknown fsid=%v (filesystem not monitored)", parsed.fsid)
		return ""
	}

	// Open the parent directory from its file handle.
	dirFD, err := unix.OpenByHandleAt(mountFD, unix.NewFileHandle(parsed.handleType, parsed.handleData), unix.O_PATH)
	if err != nil {
		// ESTALE is expected: the parent directory was deleted between the event
		// and our resolution attempt (e.g. short-lived temp dirs). Drop silently.
		if err != unix.ESTALE && verbose {
			log.Printf("OpenByHandleAt failed (fsid=%v, handle_bytes=%d, name=%q): %v",
				parsed.fsid, len(parsed.handleData), parsed.name, err)
		}
		return ""
	}
	defer unix.Close(dirFD)

	dirPath, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", dirFD))
	if err != nil {
		return ""
	}

	return filepath.Join(dirPath, parsed.name)
}

// objectTypeFromStat returns the ObjectType for the given path using lstat.
func objectTypeFromStat(path string) shared.ObjectType {
	info, err := os.Lstat(path)
	if err != nil {
		return shared.ItemIsFile
	}
	mode := info.Mode()
	switch {
	case mode.IsDir():
		return shared.ItemIsDir
	case mode&os.ModeSymlink != 0:
		return shared.ItemIsSymlink
	case mode&os.ModeNamedPipe != 0:
		return shared.ItemIsNamedPipe
	case mode&os.ModeSocket != 0:
		return shared.ItemIsSocket
	case mode&os.ModeCharDevice != 0:
		return shared.ItemIsCharDevice
	case mode&os.ModeDevice != 0:
		return shared.ItemIsBlockDevice
	default:
		return shared.ItemIsFile
	}
}

// skipFsTypes lists virtual and pseudo filesystem types that should not be monitored.
var skipFsTypes = map[string]bool{
	"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true,
	"securityfs": true, "cgroup": true, "cgroup2": true, "pstore": true,
	"bpf": true, "tracefs": true, "debugfs": true, "hugetlbfs": true,
	"mqueue": true, "fusectl": true, "nsfs": true, "autofs": true,
	"efivarfs": true, "squashfs": true, "overlay": true, "tmpfs": true,
}

// buildMountFDMap reads /proc/mounts and for each real (non-virtual, non-ignored)
// filesystem: marks it for fanotify monitoring and opens an O_PATH fd on it.
// Returns a map of fsid -> fd. Caller must close all returned fds.
func buildMountFDMap(fanotifyFD int, watchMask uint64) map[[2]int32]int {
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		log.Printf("Warning: could not read /proc/mounts: %v", err)
		return nil
	}

	fdMap := make(map[[2]int32]int)
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		mountPath := fields[1]
		fsType := fields[2]

		if skipFsTypes[fsType] {
			continue
		}
		// Only watch filesystems that can hold something in scope. With
		// --monitor_path=/home this leaves out e.g. /mnt/live/... entirely,
		// so the kernel never queues events we would throw away.
		if !activeScope.mountRelevant(mountPath) {
			if verbose {
				log.Printf("Not monitoring filesystem %s: outside the monitored paths", mountPath)
			}
			continue
		}

		var stat unix.Statfs_t
		if err := unix.Statfs(mountPath, &stat); err != nil {
			continue
		}
		fsid := [2]int32{stat.Fsid.Val[0], stat.Fsid.Val[1]}

		if _, exists := fdMap[fsid]; exists {
			continue // already watching this filesystem
		}

		mountfd, err := unix.Open(mountPath, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		if err != nil {
			log.Printf("Warning: could not open mount point %s: %v", mountPath, err)
			continue
		}

		if err := unix.FanotifyMark(fanotifyFD, unix.FAN_MARK_ADD|unix.FAN_MARK_FILESYSTEM, watchMask, unix.AT_FDCWD, mountPath); err != nil {
			log.Printf("Warning: fanotify_mark failed for %s: %v", mountPath, err)
			unix.Close(mountfd)
			continue
		}

		fdMap[fsid] = mountfd
		log.Printf("Monitoring filesystem: %s (type=%s)", mountPath, fsType)
	}

	return fdMap
}

// fanotifyHandle holds the fanotify fd and the per-filesystem mount fd map,
// guarded by a mutex so the event reader can replace them (on reconnect)
// while the signal handler still sees a consistent pair for shutdown.
type fanotifyHandle struct {
	mu         sync.Mutex
	fd         int
	mountFDMap map[[2]int32]int
	closing    bool
}

func (h *fanotifyHandle) get() (int, map[[2]int32]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.fd, h.mountFDMap
}

// beginClose marks the handle as shutting down and returns the fd and mount map
// to release. The event reader is parked in read() on that fd without holding
// the lock, so closing it wakes the reader with EBADF. The flag is what tells
// it to exit rather than treat that as a fault and reinitialize.
func (h *fanotifyHandle) beginClose() (int, map[[2]int32]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closing = true
	return h.fd, h.mountFDMap
}

func (h *fanotifyHandle) isClosing() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closing
}

func (h *fanotifyHandle) replace(fd int, mountFDMap map[[2]int32]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	unix.Close(h.fd)
	closeMountFDMap(h.mountFDMap)
	h.fd = fd
	h.mountFDMap = mountFDMap
}

func closeMountFDMap(mountFDMap map[[2]int32]int) {
	for _, mfd := range mountFDMap {
		unix.Close(mfd)
	}
}

// setupFanotify opens a fanotify fd (preferring FAN_REPORT_DFID_NAME, kernel
// 5.9+) and marks every real filesystem found in /proc/mounts for watchMask
// events. It is called both at startup and whenever the event reader needs
// to reinitialize after a fatal read error.
func setupFanotify(watchMask uint64) (int, map[[2]int32]int, error) {
	fanotifyFlags := uint(unix.FAN_CLASS_NOTIF)
	// FAN_REPORT_DFID_NAME is kernel 5.9+; try it first, fall back to basic mode.
	const fanReportDfidName = 0x00000C00 // FAN_REPORT_DFID | FAN_REPORT_NAME
	fd, err := unix.FanotifyInit(fanotifyFlags|fanReportDfidName, unix.O_RDONLY|unix.O_LARGEFILE)
	if err != nil {
		log.Printf("FAN_REPORT_DFID_NAME not available (%v), falling back to basic fanotify (kernel 5.1+ required)", err)
		fd, err = unix.FanotifyInit(fanotifyFlags, unix.O_RDONLY|unix.O_LARGEFILE)
		if err != nil {
			return -1, nil, fmt.Errorf("fanotify_init failed: %w (are you root, kernel >= 5.1?)", err)
		}
	}

	mountFDMap := buildMountFDMap(fd, watchMask)
	if len(mountFDMap) == 0 {
		if activeScope.coversEverything() {
			unix.Close(fd)
			return -1, nil, fmt.Errorf("no filesystems could be monitored (are you root?)")
		}
		// With narrowed monitor paths this is legitimate: e.g. only
		// /mnt/sdb* is monitored and no such drive is mounted yet. Keep
		// running; scans still index whatever appears.
		log.Printf("Warning: no filesystem under the monitored paths could be watched for live changes (%s); changes are picked up only by rescans", activeScope)
	}

	return fd, mountFDMap, nil
}

func gracefulShutdown(db *sql.DB, fh *fanotifyHandle) {
	fd, mountFDMap := fh.beginClose()
	if fd >= 0 {
		unix.Close(fd)
	}
	closeMountFDMap(mountFDMap)
	if err := db.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
	os.Exit(0)
}

func setupSignalHandlers(db *sql.DB, fh *fanotifyHandle) {
	termChan := make(chan os.Signal, 1)
	signal.Notify(termChan, syscall.SIGTERM)

	intChan := make(chan os.Signal, 1)
	signal.Notify(intChan, syscall.SIGINT)

	usr1Chan := make(chan os.Signal, 1)
	signal.Notify(usr1Chan, syscall.SIGUSR1)

	go func() {
		log.Println("Signal handler thread started.")
		for {
			select {
			case <-termChan:
				log.Println("Received SIGTERM, shutting down.")
				gracefulShutdown(db, fh)
			case <-intChan:
				log.Println("Received SIGINT (Ctrl+C), shutting down.")
				gracefulShutdown(db, fh)
			case <-usr1Chan:
				log.Println("Received SIGUSR1. Starting scan...")
				scanAll()
				deleteMissingAll()
			}
		}
	}()
}

// triggerRescan runs a full rescan in the background. A request arriving while
// a rescan is already running is remembered and runs another pass afterwards
// rather than being dropped: a rescan walks the whole tree, which is itself the
// kind of I/O burst that overflows the queue, so the events it is meant to
// recover frequently arrive mid-scan. Coalescing is per-pass, so a burst still
// costs at most one extra scan.
var (
	rescanMu      sync.Mutex
	rescanRunning bool
	rescanAgain   bool
)

// Renamed or moved folders waiting for indexMovedDir. Paths go into a
// deduplicated set instead of a bounded channel, so the fanotify reader never
// blocks or drops a folder while the walker is busy, and a burst of renames
// does not turn into a full rescan per dropped folder. Only if the set grows
// past maxPendingMovedDirs is it cleared and a single rescan requested.
const (
	maxPendingMovedDirs = 100000
	movedDirChunkSize   = 1000
)

type movedDirSet struct {
	mu      sync.Mutex
	pending map[string]struct{}
	order   []string
	wake    chan struct{}
}

func newMovedDirSet() *movedDirSet {
	return &movedDirSet{pending: map[string]struct{}{}, wake: make(chan struct{}, 1)}
}

// add queues dir and reports false if the set was full and has been cleared.
func (m *movedDirSet) add(dir string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.pending[dir]; ok {
		return true
	}
	if len(m.pending) >= maxPendingMovedDirs {
		m.clearLocked()
		return false
	}
	m.pending[dir] = struct{}{}
	m.order = append(m.order, dir)
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return true
}

// next returns the oldest queued folder, or false if none is queued.
func (m *movedDirSet) next() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.order) == 0 {
		return "", false
	}
	dir := m.order[0]
	m.order[0] = ""
	m.order = m.order[1:]
	delete(m.pending, dir)
	if len(m.order) == 0 {
		m.order = nil
	}
	return dir, true
}

func (m *movedDirSet) clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clearLocked()
}

func (m *movedDirSet) clearLocked() {
	m.pending = map[string]struct{}{}
	m.order = nil
}

func (m *movedDirSet) len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.order)
}

var movedDirs = newMovedDirSet()

// requestRescan is triggerRescan, swappable in tests.
var requestRescan = triggerRescan

func startMovedDirIndexer() {
	go func() {
		for range movedDirs.wake {
			for {
				dir, ok := movedDirs.next()
				if !ok {
					break
				}
				indexMovedDir(dir)
			}
		}
	}()
}

func queueMovedDir(dir string) {
	if !movedDirs.add(dir) {
		requestRescan("too many renamed or moved folders to index one by one")
	}
}

// indexMovedDir walks a directory that was renamed or moved into place and
// sends everything under it to the database writer in chunks on walkChannel.
// Records are not marked FoundOnScan, so anything that disappears again
// before the next flush is dropped there. A directory that no longer exists
// (renamed again) is skipped; the later rename event covers it.
//
// The writer only takes walk chunks when dbChannel is empty, so during a full
// rescan (which keeps dbChannel busy) the walk waits until the scan is done.
// That is harmless: the rescan covers the folder anyway.
func indexMovedDir(root string) {
	count := 0
	chunk := make([]shared.EventRecord, 0, movedDirChunkSize)
	send := func() {
		if len(chunk) == 0 {
			return
		}
		walkChannel <- chunk
		chunk = make([]shared.EventRecord, 0, movedDirChunkSize)
	}
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		if !activeScope.inScope(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		chunk = append(chunk, shared.EventRecord{
			Filename:   d.Name(),
			Path:       path,
			ObjectType: objectTypeFromDirEntry(d),
			EventTime:  time.Now().UnixNano(),
		})
		count++
		if len(chunk) >= movedDirChunkSize {
			send()
		}
		return nil
	})
	send()
	if verbose {
		log.Printf("Indexed %d entries under moved folder %s", count, root)
	}
}

func triggerRescan(reason string) {
	rescanMu.Lock()
	if rescanRunning {
		rescanAgain = true
		rescanMu.Unlock()
		return
	}
	rescanRunning = true
	rescanMu.Unlock()

	go func() {
		for {
			// Folders still waiting to be walked exist on disk now, so the
			// scan below finds their contents; walking them too is redundant.
			if n := movedDirs.len(); n > 0 {
				movedDirs.clear()
				if verbose {
					log.Printf("Dropped %d queued folder walks covered by the rescan", n)
				}
			}
			log.Printf("%s, starting full rescan to recover", reason)
			scanAll()
			deleteMissingAll()

			rescanMu.Lock()
			if !rescanAgain {
				rescanRunning = false
				rescanMu.Unlock()
				return
			}
			rescanAgain = false
			rescanMu.Unlock()
			reason = "events were lost while the previous rescan was running"
		}
	}()
}

func main() {
	config := getCommandLineArgs()
	log.Printf("Starting service with PID %d (%s)", os.Getpid(), version.Info())

	db, dbIsNew := setupDatabase(config.DBPath)
	if db == nil {
		log.Fatal("Failed to open database")
	}
	defer func() {
		log.Println("Closing database")
		db.Close()
	}()

	dbChannel = make(chan *shared.EventRecord, 5000)
	walkChannel = make(chan []shared.EventRecord, 4)
	go databaseWriter(db, config.NoCache)

	if dbIsNew {
		log.Println("Database is new. Scanning disk.")
		scanAll()
	}

	if len(activeScope.expandRoots()) == 0 {
		log.Printf("Warning: none of the monitored paths exist yet (%s)", activeScope)
	}

	// FAN_REPORT_DFID_NAME requires kernel 5.9+. It gives us the parent directory
	// FID plus the filename in each event, allowing path reconstruction without
	// keeping a watch table for every directory.
	watchMask := uint64(unix.FAN_CREATE | unix.FAN_DELETE | unix.FAN_MOVED_FROM | unix.FAN_MOVED_TO | unix.FAN_ONDIR)
	fd, mountFDMap, err := setupFanotify(watchMask)
	if err != nil {
		log.Fatal(err)
	}
	fh := &fanotifyHandle{fd: fd, mountFDMap: mountFDMap}

	setupSignalHandlers(db, fh)
	startMovedDirIndexer()
	go reconcileScope(config.DBPath, dbIsNew)

	// Event reader goroutine. Uses blocking reads (no FAN_NONBLOCK),
	// so the goroutine parks with zero CPU until events arrive. On a fatal
	// read error it reinitializes fanotify from scratch (with backoff)
	// instead of dying, since the process otherwise keeps running with
	// monitoring silently and permanently dead.
	go func() {
		log.Println("Event listener ready.")
		buf := make([]byte, 4096*32)
		for {
			curFD, curMountFDMap := fh.get()

			n, err := unix.Read(curFD, buf)
			if err != nil {
				if err == unix.EINTR || err == unix.EAGAIN {
					continue
				}
				if fh.isClosing() {
					return
				}
				log.Printf("fanotify read error: %v; reinitializing fanotify", err)
				for {
					newFD, newMountFDMap, initErr := setupFanotify(watchMask)
					if initErr == nil {
						fh.replace(newFD, newMountFDMap)
						break
					}
					log.Printf("fanotify reinitialization failed: %v; retrying in 5s", initErr)
					time.Sleep(5 * time.Second)
				}
				triggerRescan("fanotify was reinitialized after a read error, events may have been missed")
				continue
			}
			if n == 0 {
				continue
			}
			if verbose {
				log.Printf("fanotify read: %d bytes", n)
			}

			records, movedInDirs, overflowed := parseFanotifyEvents(buf[:n], curMountFDMap)
			if overflowed {
				triggerRescan("fanotify event queue overflowed, some filesystem events were lost")
			}
			if verbose && len(records) <= 5 {
				for _, rec := range records {
					action := "created"
					if rec.IsDelete || !shared.FileExists(rec.Path) {
						action = "deleted"
					}
					log.Printf("Event: %s %s", action, rec.Path)
				}
			}
			for _, rec := range records {
				dbChannel <- rec
			}
			for _, dir := range movedInDirs {
				queueMovedDir(dir)
			}
		}
	}()

	// Periodic re-scan of home directories
	go func() {
		ticker := time.NewTicker(2 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			scanHomeDirs()
		}
	}()

	// Keep the program running
	select {}
}
