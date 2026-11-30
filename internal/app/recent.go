package app

// The recently-opened folders the welcome page lists, and the JSON file they
// persist to. The list is a convenience, not data the user would miss: every
// failure to read or write it is silent, and the in-memory list keeps working
// when no file can be resolved at all.

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
)

// recentFileName is the file under mygo.PathUserData that keeps the list
// across runs.
const recentFileName = "recent.json"

// recentFolder is one entry of the welcome page's recently-opened list:
// the folder as opened (after resolveOpenDir widened it) and when.
type recentFolder struct {
	Dir      string `json:"dir"`
	OpenedAt int64  `json:"openedAt"`
}

// recentMax caps the recently-opened list.
const recentMax = 12

// recentFolders returns a copy of the recently-opened list, newest first.
func (a *App) recentFolders() []recentFolder {
	out := make([]recentFolder, len(a.recent))
	copy(out, a.recent)
	return out
}

// rememberRecent records dir as just opened: it moves to the front of the
// list and the list is persisted.
func (a *App) rememberRecent(dir string) {
	if dir == "" {
		return
	}
	dir = filepath.Clean(dir)
	a.dropRecentEntry(dir) // reopening a folder updates it instead of duplicating it
	a.recent = slices.Insert(a.recent, 0, recentFolder{Dir: dir, OpenedAt: time.Now().Unix()})
	if len(a.recent) > recentMax {
		a.recent = a.recent[:recentMax]
	}
	a.saveRecent()
}

// removeRecent drops dir from the list and persists it.
func (a *App) removeRecent(dir string) {
	if dir == "" {
		return
	}
	if !a.dropRecentEntry(filepath.Clean(dir)) {
		return // nothing changed, so nothing to write
	}
	a.saveRecent()
}

// dropRecentEntry removes dir from the list in memory and reports whether it
// was there. Paths compare clean, the same way rememberRecent dedupes them.
func (a *App) dropRecentEntry(dir string) bool {
	i := slices.IndexFunc(a.recent, func(rf recentFolder) bool { return rf.Dir == dir })
	if i < 0 {
		return false
	}
	a.recent = slices.Delete(a.recent, i, i+1)
	return true
}

// loadRecent reads the persisted list into a.recent. A missing or unparsable
// file leaves the list empty: the file is written by this app alone and only
// ever holds this convenience list.
func (a *App) loadRecent() {
	a.recent = nil
	path := a.recentFilePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var stored []recentFolder
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	// The file may have been edited by hand: order it newest first and keep no
	// more than recentMax entries. The sort is stable so entries recorded
	// within the same second keep the order they were written in.
	slices.SortStableFunc(stored, func(x, y recentFolder) int {
		return cmp.Compare(y.OpenedAt, x.OpenedAt)
	})
	list := make([]recentFolder, 0, len(stored))
	for _, rf := range stored {
		if rf.Dir == "" {
			continue // no folder to open, so nothing to list
		}
		rf.Dir = filepath.Clean(rf.Dir)
		list = append(list, rf)
	}
	if len(list) > recentMax {
		list = list[:recentMax]
	}
	a.recent = list
}

// recentFilePath returns the file the list persists to, or "" when no
// directory can be resolved — persistence is then silently off and the list
// lives in memory only. A non-empty recentPath wins over the default (tests
// point it at their own temp file).
func (a *App) recentFilePath() string {
	if a.recentPath != "" {
		return a.recentPath
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, recentFileName)
}

// saveRecent writes a.recent to its file, atomically (tmp file + rename). Any
// failure is ignored: the user has nothing to do about a lost convenience
// list, and the running session keeps the list in memory.
func (a *App) saveRecent() {
	path := a.recentFilePath()
	if path == "" {
		return
	}
	list := a.recent
	if list == nil {
		list = []recentFolder{} // persist an empty array, never null
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	// os.Rename cannot replace an existing file on Windows, so the target is
	// removed first — the trade persist.go's exportJSON makes as well.
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}
