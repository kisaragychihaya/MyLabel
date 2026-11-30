package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mylabel/locales"
)

// Tests for the startup navigation page (welcome.go): what View builds while
// no folder is open, the cards of the recent folders, what a click on one does,
// and the enumeration behind a card's picture mosaic.
//
// One Tester per test function (mygo issue #1902), no sleeps, and the clock
// only moves through tt.Advance, which each test calls before clicking so the
// first click does not arrive as the second of a sequence.

// welcomeTester shows the real App.View of a and returns its Tester.
func welcomeTester(t *testing.T, a *App) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.View, testWinW, testWinH)
	tt.Advance(400 * time.Millisecond) // break any click sequence carried over
	return tt
}

// isolateRecent keeps a test off the recent-folders file of whoever runs the
// tests: New loads that list (recent.go) and a click on a card, or the folder
// dialog's folder, writes it back. The list starts empty here instead.
func isolateRecent(t *testing.T, a *App) {
	t.Helper()
	a.recent = nil
	a.recentPath = filepath.Join(t.TempDir(), "recent.json")
}

// TestWelcomePageWithoutFolder: with no folder open the window shows the
// navigation page — title, drop hint, the folder button, the recent section —
// and none of the workspace's chrome: no canvas, no tool strip, no category
// panel, no toolbar, no status bar.
func TestWelcomePageWithoutFolder(t *testing.T) {
	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	tt := welcomeTester(t, a)

	for _, text := range []string{
		locales.WelcomeTitle(),
		locales.WelcomeDropHint(),
		locales.WelcomeOpenFolder(),
		locales.WelcomeRecent(),
		locales.WelcomeEmpty(),
	} {
		if !tt.HasText(text) {
			t.Errorf("欢迎页缺少 %q：%v", text, tt.Texts())
		}
	}
	// The pieces the page replaces are not built at all — the toolbar
	// included: everything on it acts on an open folder, and the page has its
	// own open button. Their names are looked up exactly: the toolbar's
	// shortcut hint says 改类别, which a substring search for the category
	// panel's title would find, and the page's own 打开文件夹… button would
	// match a substring search for the toolbar's 打开文件夹.
	for _, piece := range []struct{ name, text string }{
		{"画布", locales.HintCanvasName()},
		{"工具条", locales.ToolStripSelect()},
		{"类别面板", locales.CatPanelTitle()},
		{"工具栏打开按钮", locales.ToolbarOpenFolder()},
		{"工具栏保存按钮", locales.ToolbarSave()},
		{"工具栏导入按钮", locales.ToolbarImportAnnotations()},
		{"工具栏导出按钮", locales.ToolbarExportDataset()},
	} {
		if _, ok := tt.Find(piece.text); ok {
			t.Errorf("未打开文件夹时不该构建%s（%q）", piece.name, piece.text)
		}
	}
	// The status bar belongs to the workspace too: nothing on the page reports
	// through it, so it is not built either.
	if _, ok := tt.Find(locales.StatusImageOf(0, 0)); ok {
		t.Errorf("未打开文件夹时不该构建状态栏：%v", tt.Texts())
	}
	// The page's own way in: the main button that opens the folder dialog (it
	// is shared with the toolbar, and a click would open the system dialog).
	if info, ok := tt.AccessByRole(ui.RoleButton, locales.WelcomeOpenFolder()); !ok || info.Disabled {
		t.Errorf("欢迎页缺少「打开文件夹」主按钮：ok=%v info=%+v", ok, info)
	}
}

// TestWelcomeShowsRecentCard: an entry of the recent list becomes a card
// carrying the folder's name and its full path, in place of the empty hint.
func TestWelcomeShowsRecentCard(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 2, 2)

	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	a.recent = []recentFolder{{Dir: dir, OpenedAt: time.Now().Unix()}}
	tt := welcomeTester(t, a)

	if name := filepath.Base(dir); !tt.HasText(name) {
		t.Errorf("卡片缺少文件夹名 %q：%v", name, tt.Texts())
	} else if r, ok := tt.Find(name); !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > testWinW || r.Y+r.H > testWinH {
		t.Errorf("卡片名没有画在窗口里：ok=%v rect=%+v（窗口 %d×%d）", ok, r, testWinW, testWinH)
	}
	if !tt.HasText(dir) {
		t.Errorf("卡片缺少完整路径 %q：%v", dir, tt.Texts())
	}
	if tt.HasText(locales.WelcomeEmpty()) {
		t.Errorf("有最近记录时不该显示空提示：%v", tt.Texts())
	}
	// Without a window nothing enumerates pictures (ensureRecentThumbs), so the
	// card is all empty tiles — the maps exist but hold no entry for the folder.
	if pics, ok := a.recentPics[dir]; ok || len(pics) != 0 {
		t.Errorf("无窗口时不该枚举图片，recentPics[%q] = %v", dir, pics)
	}
}

// TestWelcomeCardOpensFolder: clicking a card opens its folder for real, and
// the page gives way to the workspace.
func TestWelcomeCardOpensFolder(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "a.png"), 20, 10)

	a := New()
	t.Cleanup(a.Close) // releases mylabel.db in the temporary folder
	isolateRecent(t, a)
	a.recent = []recentFolder{{Dir: dir, OpenedAt: time.Now().Unix()}}
	tt := welcomeTester(t, a)

	if err := tt.Click(filepath.Base(dir)); err != nil {
		t.Fatalf("点击最近文件夹卡片：%v", err)
	}
	if a.dir != dir {
		t.Fatalf("点击卡片后 dir = %q，期望 %q（%s）", a.dir, dir, a.lastStatus)
	}
	if len(a.images) != 1 || a.images[0].Name != "a.png" {
		t.Errorf("打开后 images = %+v，期望只有 a.png", a.images)
	}
	if !tt.HasText(locales.HintCanvasName()) {
		t.Errorf("打开文件夹后应换成工作区（看不到画布）：%v", tt.Texts())
	}
}

// TestWelcomeCardMissingFolderLeavesList: a card whose folder is gone drops out
// of the list and says so on the status bar, without opening anything.
func TestWelcomeCardMissingFolderLeavesList(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	a.recent = []recentFolder{{Dir: gone, OpenedAt: time.Now().Unix()}}
	tt := welcomeTester(t, a)

	if err := tt.Click(filepath.Base(gone)); err != nil {
		t.Fatalf("点击失效的最近文件夹卡片：%v", err)
	}
	if a.dir != "" {
		t.Errorf("文件夹不存在却打开了目录：dir = %q", a.dir)
	}
	if a.lastStatus != locales.WelcomeFolderMissing() {
		t.Errorf("lastStatus = %q，期望 %q", a.lastStatus, locales.WelcomeFolderMissing())
	}
	// The page has no status bar, so the message goes out as a toast.
	if !tt.HasText(locales.WelcomeFolderMissing()) {
		t.Errorf("失效提示没有以 toast 显示：%v", tt.Texts())
	}
	if len(a.recent) != 0 {
		t.Errorf("失效的条目仍在 recent 列表：%+v", a.recent)
	}
	tt.Frame()
	if tt.HasText(filepath.Base(gone)) {
		t.Errorf("失效的卡片仍画在页面上：%v", tt.Texts())
	}
	if !tt.HasText(locales.WelcomeEmpty()) {
		t.Errorf("移除最后一条后应显示空提示：%v", tt.Texts())
	}
}

// TestWelcomeRemoveButton: the card's own button drops the folder from the list
// without opening it, and its pictures leave the page's caches with it.
func TestWelcomeRemoveButton(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "a.png")
	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	a.recent = []recentFolder{{Dir: dir, OpenedAt: time.Now().Unix()}}
	tt := welcomeTester(t, a)
	// The caches as the background pass leaves them: the folder's picture and
	// its thumbnail.
	a.recentPics = map[string][]string{dir: {pic}}
	a.recentThumbs = map[string]*ui.Bitmap{pic: testImage(8, 8)}
	tt.Frame()

	if err := tt.Click(locales.WelcomeRemove()); err != nil {
		t.Fatalf("点击移除按钮：%v", err)
	}
	if len(a.recent) != 0 {
		t.Errorf("移除后 recent = %+v，期望空", a.recent)
	}
	if a.dir != "" {
		t.Errorf("移除按钮打开了文件夹：dir = %q", a.dir)
	}
	if _, ok := a.recentPics[dir]; ok {
		t.Errorf("移除后 recentPics 仍留着 %q", dir)
	}
	if _, ok := a.recentThumbs[pic]; ok {
		t.Errorf("移除后 recentThumbs 仍留着 %q", pic)
	}
}

// TestWelcomeMosaicDrawsThumbnails: a card paints the thumbnails it has in its
// mosaic instead of empty tiles. Without a window nothing enumerates pictures
// (ensureRecentThumbs), so the maps are filled here as that pass would.
func TestWelcomeMosaicDrawsThumbnails(t *testing.T) {
	dir := t.TempDir()
	pic := filepath.Join(dir, "a.png")
	writePNG(t, pic, 2, 2)
	data, err := os.ReadFile(pic)
	if err != nil {
		t.Fatal(err)
	}
	bmp, err := ui.DecodeBitmapScaled(data, thumbMaxSide)
	if err != nil {
		t.Fatalf("解码缩略图：%v", err)
	}

	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	a.recent = []recentFolder{{Dir: dir, OpenedAt: time.Now().Unix()}}
	tt := welcomeTester(t, a)
	a.recentPics = map[string][]string{dir: {pic}}
	a.recentThumbs = map[string]*ui.Bitmap{pic: bmp}
	tt.Frame()

	// writePNG paints (0,0,128) over nearly the whole picture (its gradient is
	// two pixels wide), so a tile full of it is the picture and not the empty
	// tile's theme gray.
	n := countColor(tt.Image(), ui.Rect{X: 0, Y: 0, W: testWinW, H: testWinH}, ui.RGB(0, 0, 128), 8)
	if n < 1000 {
		t.Errorf("卡片拼图只有 %d 个图片像素，期望将近一整格（约 %d）", n, welcomeCardW/2*welcomeTileH)
	}
}

// TestWelcomeCardsWrapAtMinimumSize: the whole list, twelve folders, lays out
// and scrolls on a window at the minimum size (960×600) instead of overflowing
// it: the cards wrap into rows, and every one of them is built.
func TestWelcomeCardsWrapAtMinimumSize(t *testing.T) {
	base := t.TempDir()
	a := New()
	t.Cleanup(a.Close)
	isolateRecent(t, a)
	for i := range recentMax {
		dir := filepath.Join(base, fmt.Sprintf("f%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		a.recent = append(a.recent, recentFolder{Dir: dir, OpenedAt: int64(recentMax - i)})
	}

	tt := ui.NewTester(a.View, 960, 600)
	tt.Advance(400 * time.Millisecond)
	for i := range recentMax {
		if name := fmt.Sprintf("f%02d", i); !tt.HasText(name) {
			t.Errorf("最小窗口下缺少第 %d 张卡片（%q）", i, name)
		}
	}
	if n := strings.Count(strings.Join(tt.Texts(), "\x00"), locales.WelcomeRemove()); n != recentMax {
		t.Errorf("页面上有 %d 张卡片，期望 %d：%v", n, recentMax, tt.Texts())
	}
}

// TestRecentPicsOfStopsAtFour: the mosaic's enumeration takes the first four
// pictures by name, skips everything else, and looks in subfolders too.
func TestRecentPicsOfStopsAtFour(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.png", "c.png", "d.png", "e.png"} {
		writePNG(t, filepath.Join(dir, name), 2, 2)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("not a picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The walk is recursive, and it stops at four: a0.png sorts into the four,
	// e.png stays out.
	if err := os.MkdirAll(filepath.Join(dir, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join(dir, "a", "a0.png"), 2, 2)

	pics := recentPicsOf(dir)
	if len(pics) != welcomePics {
		t.Fatalf("枚举到 %d 张图片，期望 %d：%v", len(pics), welcomePics, pics)
	}
	want := []string{"a0.png", "b.png", "c.png", "d.png"}
	for i, w := range want {
		if got := filepath.Base(pics[i]); got != w {
			t.Errorf("pics[%d] = %q，期望按文件名排序的 %q：%v", i, got, w, pics)
		}
	}
}

// TestRecentPicsOfMissingFolder: a folder that is gone enumerates to no
// picture rather than an error the page would have to handle.
func TestRecentPicsOfMissingFolder(t *testing.T) {
	if pics := recentPicsOf(filepath.Join(t.TempDir(), "gone")); len(pics) != 0 {
		t.Errorf("不存在的文件夹枚举到 %v，期望空", pics)
	}
}
