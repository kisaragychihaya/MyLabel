package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// newRecentApp returns an App whose recently-opened list persists to a file of
// its own under t.TempDir(), so a test never reads or writes the real one in
// mygo.PathUserData.
func newRecentApp(t *testing.T) *App {
	t.Helper()
	a := New()
	a.recentPath = filepath.Join(t.TempDir(), recentFileName)
	a.recent = nil
	return a
}

// reopenRecentApp returns a fresh App persisting to the same file as the one
// that wrote it and loaded from it — the second launch of the app.
func reopenRecentApp(t *testing.T, path string) *App {
	t.Helper()
	a := New()
	a.recentPath = path
	a.loadRecent()
	return a
}

// recentListDirs returns the dirs of the list in order.
func recentListDirs(a *App) []string {
	list := a.recentFolders()
	dirs := make([]string, 0, len(list))
	for _, rf := range list {
		dirs = append(dirs, rf.Dir)
	}
	return dirs
}

// readRecentFile parses the persisted list, failing the test when the file is
// missing or unparsable.
func readRecentFile(t *testing.T, path string) []recentFolder {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s: %v", path, err)
	}
	var list []recentFolder
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("解析 %s: %v", path, err)
	}
	return list
}

// recentTestDirs returns n distinct folder paths under dir, none of which is
// created: the list records what was opened, not what still exists.
func recentTestDirs(dir string, n int) []string {
	dirs := make([]string, n)
	for i := range dirs {
		dirs[i] = filepath.Join(dir, "folder"+string(rune('a'+i)))
	}
	return dirs
}

// TestRecentRememberOrder: remembering moves a folder to the front of the
// list, and the file mirrors it newest first.
func TestRecentRememberOrder(t *testing.T) {
	dirs := recentTestDirs(t.TempDir(), 3)
	a := newRecentApp(t)
	for _, d := range dirs {
		a.rememberRecent(d)
	}

	want := []string{dirs[2], dirs[1], dirs[0]}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Fatalf("recentFolders() = %v，期望 %v（最新的在前）", got, want)
	}
	for i, rf := range a.recentFolders() {
		if rf.OpenedAt <= 0 {
			t.Errorf("条目 %d 的 OpenedAt = %d，应为正的 Unix 时间戳", i, rf.OpenedAt)
		}
	}

	stored := readRecentFile(t, a.recentPath)
	gotStored := make([]string, len(stored))
	for i, rf := range stored {
		gotStored[i] = rf.Dir
	}
	if !slices.Equal(gotStored, want) {
		t.Errorf("落盘列表 = %v，期望 %v", gotStored, want)
	}
}

// TestRecentRememberDedupes: reopening a folder updates its entry instead of
// duplicating it — paths compare after filepath.Clean.
func TestRecentRememberDedupes(t *testing.T) {
	dirs := recentTestDirs(t.TempDir(), 2)
	a := newRecentApp(t)
	a.rememberRecent(dirs[0])
	a.rememberRecent(dirs[1])
	a.rememberRecent(dirs[0] + string(filepath.Separator)) // same folder, unclean spelling

	want := []string{dirs[0], dirs[1]}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Fatalf("去重后 recentFolders() = %v，期望 %v", got, want)
	}
	if stored := readRecentFile(t, a.recentPath); len(stored) != len(want) {
		t.Errorf("落盘 %d 条，期望 %d 条：%+v", len(stored), len(want), stored)
	}
}

// TestRecentMaxEntries: the list keeps the recentMax newest folders and drops
// the oldest ones.
func TestRecentMaxEntries(t *testing.T) {
	dirs := recentTestDirs(t.TempDir(), recentMax+3)
	a := newRecentApp(t)
	for _, d := range dirs {
		a.rememberRecent(d)
	}

	want := make([]string, 0, recentMax)
	for _, d := range slices.Backward(dirs[3:]) {
		want = append(want, d)
	}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Fatalf("recentFolders() = %v，期望 %v", got, want)
	}
	if stored := readRecentFile(t, a.recentPath); len(stored) != recentMax {
		t.Errorf("落盘 %d 条，期望截断到 %d 条", len(stored), recentMax)
	}
}

// TestRecentPersistenceRoundTrip: the list a session wrote is the list the
// next session reads, order and timestamps included.
func TestRecentPersistenceRoundTrip(t *testing.T) {
	dirs := recentTestDirs(t.TempDir(), 3)
	a := newRecentApp(t)
	for _, d := range dirs {
		a.rememberRecent(d)
	}

	b := reopenRecentApp(t, a.recentPath)
	if got, want := b.recentFolders(), a.recentFolders(); !slices.Equal(got, want) {
		t.Fatalf("重开后 recentFolders() = %+v，期望 %+v", got, want)
	}
}

// TestRecentRemove: removing drops the folder from memory and from the file; a
// folder that is not listed is a no-op, file untouched.
func TestRecentRemove(t *testing.T) {
	dirs := recentTestDirs(t.TempDir(), 3)
	a := newRecentApp(t)
	for _, d := range dirs {
		a.rememberRecent(d)
	}

	a.removeRecent(dirs[1] + string(filepath.Separator)) // unclean spelling, same folder
	want := []string{dirs[2], dirs[0]}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Fatalf("removeRecent 后 recentFolders() = %v，期望 %v", got, want)
	}
	stored := readRecentFile(t, a.recentPath)
	if len(stored) != len(want) || stored[0].Dir != want[0] || stored[1].Dir != want[1] {
		t.Errorf("落盘列表 = %+v，期望 %v", stored, want)
	}
	if b := reopenRecentApp(t, a.recentPath); !slices.Equal(recentListDirs(b), want) {
		t.Errorf("重开后 recentFolders() = %v，期望 %v", recentListDirs(b), want)
	}

	// A folder that is not listed changes nothing — the sentinel survives, so
	// removeRecent did not rewrite the file.
	const sentinel = "not a list"
	if err := os.WriteFile(a.recentPath, []byte(sentinel), 0o644); err != nil {
		t.Fatalf("写哨兵: %v", err)
	}
	a.removeRecent(filepath.Join(t.TempDir(), "never-opened"))
	if data, err := os.ReadFile(a.recentPath); err != nil || string(data) != sentinel {
		t.Errorf("removeRecent 对不存在的路径不应落盘：内容 %q, err %v", data, err)
	}
}

// TestRecentLoadEmpty: a missing, corrupt or empty file loads as an empty list
// and never panics — the list is a convenience, not data to fail over.
func TestRecentLoadEmpty(t *testing.T) {
	cases := []struct {
		name    string
		content string // "" leaves the file absent
	}{
		{"missing", ""},
		{"corrupt", "{not json at all"},
		{"null", "null"},
		{"empty array", "[]"},
		{"empty object entry", `[{"dir":"","openedAt":5}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), recentFileName)
			if c.content != "" {
				if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
					t.Fatalf("写 %s: %v", path, err)
				}
			}
			a := New()
			a.recentPath = path
			a.loadRecent()
			if got := a.recentFolders(); len(got) != 0 {
				t.Fatalf("recentFolders() = %+v，期望空列表", got)
			}
			if c.content == "" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("loadRecent 不应创建缺失的文件 %s: %v", path, err)
				}
			}
		})
	}
}

// TestRecentLoadReorders: a hand-edited file is put back in newest-first order
// and truncated to recentMax.
func TestRecentLoadReorders(t *testing.T) {
	stored := make([]recentFolder, 0, recentMax+4)
	base := t.TempDir()
	for i := range recentMax + 4 {
		stored = append(stored, recentFolder{Dir: filepath.Join(base, "folder"+string(rune('a'+i))), OpenedAt: int64(1000 + i)})
	}
	slices.Reverse(stored) // oldest first, as a hand-edited file could be
	data, err := json.Marshal(stored)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(t.TempDir(), recentFileName)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("写 %s: %v", path, err)
	}

	a := New()
	a.recentPath = path
	a.loadRecent()
	got := a.recentFolders()
	if len(got) != recentMax {
		t.Fatalf("载入 %d 条，期望截断到 %d 条", len(got), recentMax)
	}
	newest := recentMax + 4 - 1
	if want := filepath.Join(base, "folder"+string(rune('a'+newest))); got[0].Dir != want {
		t.Errorf("recentFolders()[0].Dir = %q，期望最新的 %q", got[0].Dir, want)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].OpenedAt < got[i].OpenedAt {
			t.Fatalf("列表未按 OpenedAt 倒序：%+v", got)
		}
	}
}

// TestRecentSaveCreatesDir: the default folder may not exist yet, so a write
// makes it first.
func TestRecentSaveCreatesDir(t *testing.T) {
	a := New()
	a.recentPath = filepath.Join(t.TempDir(), "nested", "deeper", recentFileName)
	a.recent = nil

	dir := filepath.Join(t.TempDir(), "opened")
	a.rememberRecent(dir)
	stored := readRecentFile(t, a.recentPath)
	if len(stored) != 1 || stored[0].Dir != filepath.Clean(dir) {
		t.Fatalf("落盘列表 = %+v，期望一条 %q", stored, dir)
	}
}

// TestRecentSaveFailureIsSilent: when the file cannot be written the list
// still works in memory and nothing is reported to the user.
func TestRecentSaveFailureIsSilent(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("写 %s: %v", blocker, err)
	}
	a := New()
	a.recentPath = filepath.Join(blocker, recentFileName) // MkdirAll under a file fails
	a.recent = nil

	dir := filepath.Join(t.TempDir(), "opened")
	a.rememberRecent(dir)
	if got := recentListDirs(a); len(got) != 1 || got[0] != filepath.Clean(dir) {
		t.Errorf("落盘失败后 recentFolders() = %v，期望内存列表照常工作 [%q]", got, dir)
	}
	if a.lastStatus != "" {
		t.Errorf("落盘失败不应写状态栏，lastStatus = %q", a.lastStatus)
	}
}

// TestRecentOpenDir: a folder that opens is remembered, a folder that fails to
// open is not — the failure paths all return before the recording line.
func TestRecentOpenDir(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 8, 8)

	a := newRecentApp(t)
	t.Cleanup(a.Close)
	a.openDir(dir)
	want := []string{filepath.Clean(dir)}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Fatalf("openDir 成功后 recentFolders() = %v，期望 %v：%s", got, want, a.lastStatus)
	}

	missing := filepath.Join(t.TempDir(), "nope")
	a.openDir(missing)
	if a.lastStatus == "" {
		t.Fatalf("openDir(%s) 失败却没有留下状态行", missing)
	}
	if got := recentListDirs(a); !slices.Equal(got, want) {
		t.Errorf("openDir 失败后 recentFolders() = %v，期望仍为 %v", got, want)
	}
}
