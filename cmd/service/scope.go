package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// scope decides which paths the service indexes: a path is in scope when it
// lies under one of the monitor roots and is not under an exclude.
//
// Roots and excludes are absolute, cleaned patterns. Each path component may
// hold glob metacharacters (filepath.Match syntax), so /mnt/sdb* covers
// /mnt/sdb1 and everything below it, and /home/*/.snapshots covers every
// user's snapshot folder.
type scope struct {
	roots    []scopePattern
	excludes []scopePattern
}

type scopePattern struct {
	raw   string
	comps []string // components after the leading "/"; nil for "/"
	glob  bool
}

// activeScope is the scope the service runs with, set from the command line
// in getCommandLineArgs. The default indexes everything under "/".
var activeScope = newScope([]string{"/"}, nil)

func newScope(roots, excludes []string) *scope {
	s := &scope{}
	for _, r := range roots {
		s.roots = append(s.roots, newScopePattern(r))
	}
	for _, e := range excludes {
		s.excludes = append(s.excludes, newScopePattern(e))
	}
	return s
}

func newScopePattern(p string) scopePattern {
	p = filepath.Clean(p)
	return scopePattern{raw: p, comps: splitPath(p), glob: hasGlobMeta(p)}
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, `*?[\`)
}

// splitPath splits a cleaned absolute path into its components.
func splitPath(p string) []string {
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// covers reports whether path equals the pattern or lies below it.
func (sp scopePattern) covers(path string) bool {
	if !sp.glob {
		return isUnderPath(path, sp.raw)
	}
	rest := strings.TrimPrefix(path, "/")
	for _, pc := range sp.comps {
		if rest == "" {
			return false
		}
		comp, tail, _ := strings.Cut(rest, "/")
		if ok, err := filepath.Match(pc, comp); err != nil || !ok {
			return false
		}
		rest = tail
	}
	return true
}

// leadsTo reports whether dir is the pattern itself or an ancestor of
// something the pattern can match: "/" and "/mnt" both lead to /mnt/sdb*.
func (sp scopePattern) leadsTo(dir string) bool {
	dc := splitPath(filepath.Clean(dir))
	if len(dc) > len(sp.comps) {
		return false
	}
	for i, c := range dc {
		if ok, err := filepath.Match(sp.comps[i], c); err != nil || !ok {
			return false
		}
	}
	return true
}

// literalPrefix is the longest leading part of the pattern without glob
// metacharacters: /mnt for /mnt/sdb*, /home for /home.
func (sp scopePattern) literalPrefix() string {
	n := 0
	for n < len(sp.comps) && !hasGlobMeta(sp.comps[n]) {
		n++
	}
	return "/" + strings.Join(sp.comps[:n], "/")
}

// coversEverything reports whether the whole filesystem tree is monitored
// (--monitor_path=/), whatever is excluded.
func (s *scope) coversEverything() bool {
	return len(s.roots) == 1 && s.roots[0].raw == "/"
}

func (s *scope) underRoot(path string) bool {
	for _, r := range s.roots {
		if r.covers(path) {
			return true
		}
	}
	return false
}

// excluded reports whether path is under one of the user's --exclude patterns.
func (s *scope) excluded(path string) bool {
	for _, e := range s.excludes {
		if e.covers(path) {
			return true
		}
	}
	return false
}

// inScope reports whether path belongs in the index.
func (s *scope) inScope(path string) bool {
	return s.underRoot(path) && !s.excluded(path)
}

// mountRelevant reports whether a filesystem mounted at mountPath can hold
// anything in scope, so that it is worth watching: the mount point is under a
// root, or is an ancestor of one (a root on that filesystem).
func (s *scope) mountRelevant(mountPath string) bool {
	if s.excluded(mountPath) {
		return false
	}
	for _, r := range s.roots {
		if r.covers(mountPath) || r.leadsTo(mountPath) {
			return true
		}
	}
	return false
}

// expandRoots resolves the root patterns to existing directories to walk.
// Globs are expanded now, so a drive mounted later is picked up on the next
// rescan. Roots nested in another root, and excluded roots, are dropped.
func (s *scope) expandRoots() []string {
	seen := map[string]bool{}
	var dirs []string
	for _, r := range s.roots {
		matches := []string{r.raw}
		if r.glob {
			var err error
			matches, err = filepath.Glob(r.raw)
			if err != nil {
				log.Printf("Warning: bad monitor path pattern %q: %v", r.raw, err)
				continue
			}
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil || !info.IsDir() {
				if !r.glob {
					log.Printf("Warning: monitor path %s does not exist or is not a directory, skipping", m)
				}
				continue
			}
			if s.excluded(m) || seen[m] {
				continue
			}
			seen[m] = true
			dirs = append(dirs, m)
		}
	}
	return dropNested(dirs)
}

// cleanupRoots lists the directories deleteMissing should sweep: the literal
// prefix of each root pattern, so rows left behind by a drive that matched
// /mnt/sdb* but has since been removed are still found.
func (s *scope) cleanupRoots() []string {
	var dirs []string
	for _, r := range s.roots {
		dirs = append(dirs, r.literalPrefix())
	}
	return dropNested(dirs)
}

// dropNested sorts dirs, removes duplicates and any directory that lies
// inside another one in the list.
func dropNested(dirs []string) []string {
	sort.Strings(dirs)
	var out []string
	for _, d := range dirs {
		nested := false
		for _, o := range out {
			if isUnderPath(d, o) {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, d)
		}
	}
	return out
}

func (s *scope) rootPatterns() []string {
	out := make([]string, len(s.roots))
	for i, r := range s.roots {
		out[i] = r.raw
	}
	return out
}

func (s *scope) excludePatterns() []string {
	out := make([]string, len(s.excludes))
	for i, e := range s.excludes {
		out[i] = e.raw
	}
	return out
}

func (s *scope) String() string {
	str := "monitor paths: " + strings.Join(s.rootPatterns(), ", ")
	if len(s.excludes) > 0 {
		str += "; excluded: " + strings.Join(s.excludePatterns(), ", ")
	}
	return str
}

// pathList is a flag.Value holding a list of absolute paths or patterns. The
// flag may be repeated and each value may hold several entries separated by
// commas or semicolons. The first explicit value replaces the default.
type pathList struct {
	values []string
	set    bool
}

func (l *pathList) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(l.values, ",")
}

func (l *pathList) Set(v string) error {
	if !l.set {
		l.values = nil
		l.set = true
	}
	for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%q is not an absolute path (~ is not expanded; write /home/<user>/... or /home/*/...)", p)
		}
		if _, err := filepath.Match(p, ""); err != nil {
			return fmt.Errorf("%q is not a valid pattern: %v", p, err)
		}
		l.values = append(l.values, filepath.Clean(p))
	}
	return nil
}
