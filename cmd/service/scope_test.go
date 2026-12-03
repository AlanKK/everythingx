package main

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AlanKK/everythingx/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parseTestArgs parses args with no default config file present.
func parseTestArgs(t *testing.T, args ...string) (Config, error) {
	t.Helper()
	return parseTestArgsWithDefault(t, filepath.Join(t.TempDir(), "absent.conf"), args...)
}

func parseTestArgsWithDefault(t *testing.T, defaultConfig string, args ...string) (Config, error) {
	t.Helper()
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cfg, _, err := parseArgs(fs, args, defaultConfig)
	return cfg, err
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "everythingxd.conf")
	require.NoError(t, os.WriteFile(p, []byte(content), 0644))
	return p
}

func TestParseArgsMonitorPathsAndExcludes(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		roots    []string
		excludes []string
	}{
		{"default", nil, []string{"/"}, nil},
		{"explicit path replaces default", []string{"--monitor_path=/home"}, []string{"/home"}, nil},
		{"comma list", []string{"--monitor_path=/home,/mnt/sdb*"}, []string{"/home", "/mnt/sdb*"}, nil},
		{"semicolon list", []string{"--monitor_path=/home;/mnt/sdb*;/mnt/nvme*"}, []string{"/home", "/mnt/sdb*", "/mnt/nvme*"}, nil},
		{"repeated flag", []string{"--monitor_path=/home", "--monitor_path=/data/"}, []string{"/home", "/data"}, nil},
		{"excludes", []string{"--exclude=/home/*/.snapshots, /.snapshots", "--exclude", "/mnt/live"}, []string{"/"}, []string{"/home/*/.snapshots", "/.snapshots", "/mnt/live"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := parseTestArgs(t, tt.args...)
			require.NoError(t, err)
			assert.Equal(t, tt.roots, cfg.MonitorPaths)
			assert.Equal(t, tt.excludes, cfg.Excludes)
		})
	}
}

func TestParseArgsRejectsBadPaths(t *testing.T) {
	for _, args := range [][]string{
		{"--monitor_path=home"},
		{"--exclude=~/.snapshots"},
		{"--monitor_path=/mnt/[sdb"},
		{"--monitor_path=,"},
		{"stray"},
	} {
		_, err := parseTestArgs(t, args...)
		assert.Error(t, err, "args %v", args)
	}
}

func TestScopeInScope(t *testing.T) {
	s := newScope(
		[]string{"/home", "/mnt/sdb*", "/mnt/nvme*"},
		[]string{"/home/*/.snapshots", "/mnt/sdb1/tmp"},
	)
	tests := []struct {
		path string
		want bool
	}{
		{"/home", true},
		{"/home/alan/doc.txt", true},
		{"/homework/doc.txt", false},
		{"/mnt", false},
		{"/mnt/sdb1", true},
		{"/mnt/sdb2/music/a.mp3", true},
		{"/mnt/nvme0n1p1/x", true},
		{"/mnt/live/memory/images/000-kernel.xzm/lib", false},
		{"/home/alan/.snapshots", false},
		{"/home/alan/.snapshots/1/snapshot/file", false},
		{"/home/alan/.snapshotsx", true},
		{"/home/.snapshots", true}, // the pattern needs a user component
		{"/mnt/sdb1/tmp/a", false},
		{"/mnt/sdb1/tmpx", true},
		{"/usr/bin/ls", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, s.inScope(tt.path), "inScope(%q)", tt.path)
	}
}

func TestConfigFileThenCommandLine(t *testing.T) {
	conf := writeConfig(t, `
# comment
monitor_path = /home, /mnt/sdb*
monitor_path = /data
exclude = /proc
--exclude=/sys
db_path = /tmp/x.db
nocache = true
`)
	cfg, err := parseTestArgsWithDefault(t, conf)
	require.NoError(t, err)
	assert.Equal(t, conf, cfg.ConfigPath)
	assert.Equal(t, []string{"/home", "/mnt/sdb*", "/data"}, cfg.MonitorPaths)
	assert.Equal(t, []string{"/proc", "/sys"}, cfg.Excludes)
	assert.Equal(t, "/tmp/x.db", cfg.DBPath)
	assert.True(t, cfg.NoCache)

	// The command line replaces monitor_path but adds to exclude, so a
	// hand-started daemon keeps the file's system exclusions.
	cfg, err = parseTestArgsWithDefault(t, conf, "--monitor_path=/srv", "--exclude=/srv/tmp", "--db_path=/tmp/y.db")
	require.NoError(t, err)
	assert.Equal(t, []string{"/srv"}, cfg.MonitorPaths)
	assert.Equal(t, []string{"/proc", "/sys", "/srv/tmp"}, cfg.Excludes)
	assert.Equal(t, "/tmp/y.db", cfg.DBPath)
}

func TestConfigFlagPicksFile(t *testing.T) {
	conf := writeConfig(t, "monitor_path = /home\n")
	for _, args := range [][]string{{"--config=" + conf}, {"-config", conf}, {"--verbose", "--config", conf}} {
		cfg, err := parseTestArgs(t, args...)
		require.NoError(t, err, "%v", args)
		assert.Equal(t, []string{"/home"}, cfg.MonitorPaths, "%v", args)
	}
}

func TestConfigFileErrors(t *testing.T) {
	// A missing default file is fine; a missing --config file is not.
	cfg, err := parseTestArgs(t)
	require.NoError(t, err)
	assert.Equal(t, []string{"/"}, cfg.MonitorPaths)
	_, err = parseTestArgs(t, "--config=/nonexistent/everythingxd.conf")
	assert.Error(t, err)

	for _, content := range []string{
		"monitor_path /home\n",   // no "="
		"bogus = 1\n",            // unknown option
		"config = /etc/x\n",      // not settable from the file
		"exclude = relative\n",   // not absolute
		"nocache = maybe\n",      // bad bool
		"monitor_path = /[bad\n", // bad pattern
	} {
		_, err := parseTestArgsWithDefault(t, writeConfig(t, content))
		assert.Error(t, err, "%q", content)
	}
}

// The shipped config files carry the system exclusions that used to be
// hard-coded. Check they still parse and still exclude what they must.
func TestShippedConfigFiles(t *testing.T) {
	tests := []struct {
		file     string
		excluded []string
		included []string
	}{
		{
			"../../package/config/everythingxd-linux.conf",
			[]string{"/proc", "/proc/1/status", "/sys/kernel", "/run/systemd", "/dev/null", "/snap/firefox/current"},
			[]string{"/home/alan/file.txt", "/usr/local/bin/ev", "/procedure/readme.txt", "/system/file"},
		},
		{
			"../../package/config/everythingxd-macos.conf",
			[]string{"/System/Volumes/Data/Users/alan/a.txt", "/Volumes/.timemachine/x"},
			[]string{"/Users/alan/a.txt", "/Volumes/External/a.txt", "/System/Library/x"},
		},
	}
	for _, tt := range tests {
		t.Run(filepath.Base(tt.file), func(t *testing.T) {
			cfg, err := parseTestArgs(t, "--config="+tt.file)
			require.NoError(t, err)
			assert.Equal(t, []string{"/"}, cfg.MonitorPaths)
			s := newScope(cfg.MonitorPaths, cfg.Excludes)
			for _, p := range tt.excluded {
				assert.False(t, s.inScope(p), "%s should be excluded", p)
			}
			for _, p := range tt.included {
				assert.True(t, s.inScope(p), "%s should be indexed", p)
			}
		})
	}
}

// An index from before the config file existed, with the shipped config
// unchanged, must not be purged on upgrade.
func TestUpgradeFromBuiltinExcludesIsNoChange(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "files.db")
	cfg, err := parseTestArgs(t, "--config=../../package/config/everythingxd-linux.conf")
	require.NoError(t, err)
	if len(legacyExcludes) != len(cfg.Excludes) {
		t.Skip("legacy list is for the other platform")
	}
	assert.Equal(t,
		scopeFingerprint(savedScope(dbPath)),
		scopeFingerprint(newScope(cfg.MonitorPaths, cfg.Excludes)))
}

func TestScopeMountRelevant(t *testing.T) {
	s := newScope([]string{"/home", "/mnt/sdb*"}, []string{"/mnt/sdb9"})
	tests := []struct {
		mount string
		want  bool
	}{
		{"/", true},     // /home lives on the root filesystem
		{"/home", true}, // a separate /home partition
		{"/home/alan/usb", true},
		{"/mnt", true},
		{"/mnt/sdb1", true},
		{"/mnt/sdb9", false}, // excluded
		{"/mnt/live", false},
		{"/mnt/live/memory/images/000-kernel.xzm", false},
		{"/boot", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, s.mountRelevant(tt.mount), "mountRelevant(%q)", tt.mount)
	}
}

func TestIsUnderPath(t *testing.T) {
	assert.True(t, isUnderPath("/home", "/home"))
	assert.True(t, isUnderPath("/home/a", "/home"))
	assert.False(t, isUnderPath("/homework", "/home"))
	assert.True(t, isUnderPath("/anything", "/"))
	assert.True(t, isUnderPath("/..foo", "/"))
}

func TestExpandRoots(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"sdb1", "sdb2", "sdc1", "home/alan", "sdb2/inner"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, d), 0755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sdbfile"), nil, 0644))

	s := newScope([]string{
		filepath.Join(dir, "sdb*"),
		filepath.Join(dir, "sdb2/inner"), // nested in sdb2
		filepath.Join(dir, "home"),
		filepath.Join(dir, "missing"),
	}, []string{filepath.Join(dir, "sdb1")})

	assert.Equal(t, []string{
		filepath.Join(dir, "home"),
		filepath.Join(dir, "sdb2"),
	}, s.expandRoots())

	assert.Equal(t, []string{dir}, s.cleanupRoots())
}

func TestSavedScopeRoundTrip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "files.db")
	assert.Equal(t, scopeFingerprint(newScope([]string{"/"}, legacyExcludes)), scopeFingerprint(savedScope(dbPath)),
		"a missing scope file means the scope of versions before the config file")

	s := newScope([]string{"/mnt/sdb*", "/home"}, []string{"/home/*/.snapshots"})
	saveScope(dbPath, s)
	assert.Equal(t, scopeFingerprint(s), scopeFingerprint(savedScope(dbPath)))
}

// withScope swaps activeScope and the DB hooks for one test.
func withScope(t *testing.T, s *scope, dbPaths []string) chan *shared.EventRecord {
	t.Helper()
	oldScope, oldQuery, oldChan, oldWait := activeScope, fullPathLikeQueryEach, dbChannel, waitForWriter
	t.Cleanup(func() {
		activeScope, fullPathLikeQueryEach, dbChannel, waitForWriter = oldScope, oldQuery, oldChan, oldWait
	})
	activeScope = s
	waitForWriter = func() {}
	fullPathLikeQueryEach = func(prefix string, fn func(string)) error {
		for _, p := range dbPaths {
			if len(p) >= len(prefix) && p[:len(prefix)] == prefix {
				fn(p)
			}
		}
		return nil
	}
	ch := make(chan *shared.EventRecord, len(dbPaths)+1)
	dbChannel = ch
	return ch
}

func drain(ch chan *shared.EventRecord) []*shared.EventRecord {
	var out []*shared.EventRecord
	for {
		select {
		case r := <-ch:
			out = append(out, r)
		case <-time.After(50 * time.Millisecond):
			return out
		}
	}
}

func TestPurgeOutOfScope(t *testing.T) {
	ch := withScope(t,
		newScope([]string{"/home", "/mnt/sdb*"}, []string{"/home/*/.snapshots"}),
		[]string{
			"/home/alan/a.txt",
			"/home/alan/.snapshots",
			"/home/alan/.snapshots/1/a.txt",
			"/mnt/sdb1/b.txt",
			"/mnt/live/memory/images/x.xzm/c",
			"/usr/bin/ls",
		})

	purgeOutOfScope()
	var purged []string
	for _, r := range drain(ch) {
		assert.True(t, r.IsDelete, "purge must send deletes, or the writer keeps files that still exist: %s", r.Path)
		purged = append(purged, r.Path)
	}
	assert.ElementsMatch(t, []string{
		"/home/alan/.snapshots",
		"/home/alan/.snapshots/1/a.txt",
		"/mnt/live/memory/images/x.xzm/c",
		"/usr/bin/ls",
	}, purged)
}

func TestReconcileScopeSkipsUnchangedDefault(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "files.db")
	ch := withScope(t, newScope([]string{"/"}, legacyExcludes), []string{"/usr/bin/ls", "/usr/share/doc"})

	// An install from before scope settings has no scope file and the
	// default scope: nothing is purged, and the scope is recorded.
	reconcileScope(dbPath, false)
	assert.Empty(t, drain(ch))
	assert.FileExists(t, scopeFile(dbPath))
}

func TestCoversEverything(t *testing.T) {
	assert.True(t, newScope([]string{"/"}, []string{"/proc"}).coversEverything())
	assert.False(t, newScope([]string{"/home"}, nil).coversEverything())
}

func TestReconcileScopePurgesAfterExcludeAdded(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "files.db")
	saveScope(dbPath, newScope([]string{"/"}, nil))

	s := newScope([]string{"/"}, []string{"/home/*/.snapshots"})
	ch := withScope(t, s, []string{"/home/alan/a.txt", "/home/alan/.snapshots/1/a.txt"})

	// Roots are unchanged, so no rescan runs; only the purge.
	reconcileScope(dbPath, false)
	recs := drain(ch)
	require.Len(t, recs, 1)
	assert.Equal(t, "/home/alan/.snapshots/1/a.txt", recs[0].Path)
	assert.True(t, recs[0].IsDelete)
	assert.Equal(t, scopeFingerprint(s), scopeFingerprint(savedScope(dbPath)))
}
