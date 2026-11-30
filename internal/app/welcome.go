package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/egoist/mygo/ui"

	"mylabel/internal/imaging"
	"mylabel/locales"
)

// welcome.go is the startup navigation page: what the app shows while no
// folder is open (App.View) — the window's only content then, toolbar and
// status bar included. It offers the folder dialog and one card per recently
// opened folder, each card carrying a mosaic of that folder's first pictures.
// Clicking a card reopens its folder; a card whose folder is gone leaves the
// list with a toast saying so.

const (
	// welcomeCardW and welcomeCardH are one card's size in DIP: the picture
	// mosaic takes its top welcomeTileRows rows of welcomeTileH, the folder's
	// name and path the rest.
	welcomeCardW = 200
	welcomeCardH = 180
	// welcomePics is how many pictures a card shows, one per mosaic tile: the
	// mosaic is welcomeTileRows by welcomeTileCols tiles.
	welcomePics     = 4
	welcomeTileCols = 2
	welcomeTileRows = welcomePics / welcomeTileCols
	welcomeTileH    = 60 // one row of tiles
	// welcomeMaxWidth caps the centred column the page lays out in.
	welcomeMaxWidth = 1200
	// recentScanLimit bounds the filesystem entries one folder's enumeration
	// visits: a tree of thousands of folders with no picture in sight must not
	// keep a background goroutine walking it.
	recentScanLimit = 2000
)

// errEnoughPictures ends a walk that has found everything a card shows.
var errEnoughPictures = errors.New("welcome: enough pictures")

// welcomeView builds the navigation page: the title, the folder dialog's
// button and the recent folders' cards, everything on the page's centre axis.
// The page scrolls, since twelve cards need three rows on a window of the
// minimum size.
func (a *App) welcomeView(c *ui.Context) {
	a.ensureRecentThumbs()
	t := c.Theme()
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(welcomeMaxWidth).Margin(0, ui.Auto).
			Padding(64, 32, 48, 32).Gap(36).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, locales.WelcomeTitle()).FontSize(30).Bold()
				ui.Text(c, locales.WelcomeDropHint()).FontSize(13).TextColor(t.TextMuted)
				ui.Box(c).Height(16)
				ui.PrimaryButton(c.Key("welcomeOpen"), locales.WelcomeOpenFolder()).OnClick(a.openDirDialog)
			})
			a.recentSection(c)
		})
	})
}

// recentSection is the "recent folders" heading and its cards, or the empty
// hint while nothing has been opened yet: all centred, the cards wrapping
// into rows around the page's centre.
func (a *App) recentSection(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).FillWidth().Gap(14).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Text(c, locales.WelcomeRecent()).FontSize(13).Bold().TextColor(t.TextMuted)
		})
		dirs := recentDirs(a.recentFolders())
		if len(dirs) == 0 {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Text(c, locales.WelcomeEmpty()).FontSize(12).TextColor(t.TextMuted)
			})
			return
		}
		ui.Row(c).FillWidth().Wrap().Justify(ui.Center).Gap(12).Children(func() {
			for _, dir := range dirs {
				a.recentCard(c, dir)
			}
		})
	})
}

// recentDirs returns the directories of list in order, each one once: the
// cards key themselves by them, and a key twice under one parent panics.
func recentDirs(list []recentFolder) []string {
	out := make([]string, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, r := range list {
		if r.Dir == "" || seen[r.Dir] {
			continue
		}
		seen[r.Dir] = true
		out = append(out, r.Dir)
	}
	return out
}

// recentCard builds one recent folder: its pictures' mosaic, its name and its
// path on a card that reopens it when clicked, and a button that drops it from
// the list. The button is the deeper control, so a click on it never reaches
// the card's own click.
func (a *App) recentCard(c *ui.Context, dir string) {
	t := c.Theme()
	card := ui.Column(c.Key(dir)).Width(welcomeCardW).Height(welcomeCardH).Shrink(0).
		Radius(8).Border(1, t.Border).Background(t.Surface).Clip().
		OnClick(func() { a.openRecent(dir) })
	card.Children(func() {
		a.recentMosaic(c, dir, t)
		ui.Row(c).Grow(1).Padding(8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, filepath.Base(dir)).FontSize(13).Bold().SingleLine().TruncateMiddle()
				ui.Text(c, dir).FontSize(10).TextColor(t.TextMuted).SingleLine().TruncateMiddle()
			})
			ui.Button(c.Key("remove:"+dir), locales.WelcomeRemove()).FontSize(11).
				OnClick(func() { a.forgetRecent(dir) })
		})
	})
}

// recentMosaic draws the card's grid of tiles: a thumbnail for each of the
// folder's first pictures, an empty tile for the rest. Tiles grow, so a row's
// tiles share the card's width.
func (a *App) recentMosaic(c *ui.Context, dir string, t *ui.Theme) {
	pics := a.recentPics[dir]
	for row := range welcomeTileRows {
		ui.Row(c).Gap(1).Height(welcomeTileH).Children(func() {
			for col := range welcomeTileCols {
				i := row*welcomeTileCols + col
				tile := ui.Box(c).Grow(1).Height(welcomeTileH).Background(t.SurfacePressed).Clip()
				if i >= len(pics) {
					continue
				}
				bmp := a.recentThumbs[pics[i]]
				if bmp == nil {
					continue // still decoding: the tile stays empty
				}
				tile.Children(func() {
					ui.Image(c, bmp).Fill().Fit(ui.Cover)
				})
			}
		})
	}
}

// ensureRecentThumbs fills recentPics and recentThumbs for the page's cards,
// once, off the main thread. recentPics doubles as the "already started" flag:
// a nil map means nothing has been enumerated yet.
//
// Without a window there is no main thread to hand the bitmaps to (unit
// tests) and no synchronization for the maps, so nothing runs and the cards
// show their empty tiles, as startThumbWorkers leaves the thumbnails pending.
func (a *App) ensureRecentThumbs() {
	if a.recentPics != nil {
		return
	}
	a.recentPics = make(map[string][]string)
	if a.recentThumbs == nil {
		a.recentThumbs = make(map[string]*ui.Bitmap)
	}
	if a.win == nil {
		return
	}
	dirs := recentDirs(a.recentFolders())
	if len(dirs) == 0 {
		return
	}
	go a.loadRecentThumbs(dirs)
}

// loadRecentThumbs enumerates and decodes the recent folders' pictures off the
// main thread, one folder at a time, handing each result to the main thread
// through win.Update (design rule 2). It touches no App state itself: whether
// a folder is still in the list is decided in the update, on the main thread,
// so a folder removed meanwhile is never written back.
func (a *App) loadRecentThumbs(dirs []string) {
	for _, dir := range dirs {
		pics := recentPicsOf(dir)
		a.win.Update(func() {
			if a.inRecent(dir) {
				a.recentPics[dir] = pics
			}
		})
		for _, path := range pics {
			data, err := os.ReadFile(path)
			if err != nil || len(data) > thumbBytesLimit {
				continue
			}
			bmp, err := ui.DecodeBitmapScaled(data, thumbMaxSide)
			if err != nil {
				continue
			}
			a.win.Update(func() {
				// The folder's own entry is gone when the card was removed,
				// and a folder whose pictures were replaced must not collect
				// thumbnails of the ones it dropped.
				if !a.inRecent(dir) || a.recentPics[dir] == nil {
					return
				}
				a.recentThumbs[path] = bmp
			})
		}
	}
}

// inRecent reports whether dir is still one of the recent folders. It runs on
// the main thread, inside win.Update (design rule 2).
func (a *App) inRecent(dir string) bool {
	for _, r := range a.recent {
		if r.Dir == dir {
			return true
		}
	}
	return false
}

// recentPicsOf returns up to welcomePics image files under dir, sorted by name:
// a walk that stops as soon as it has them. It stands in for imaging.Scan,
// which straightens JPEGs and hashes them as well — a card needs neither, and
// pays for neither.
func recentPicsOf(dir string) []string {
	var pics []string
	visited := 0
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an entry we may not read: keep looking
		}
		visited++
		if visited > recentScanLimit {
			return errEnoughPictures
		}
		if d.IsDir() || !imaging.IsImagePath(path) {
			return nil
		}
		pics = append(pics, path)
		if len(pics) >= welcomePics {
			return errEnoughPictures
		}
		return nil
	})
	sort.Slice(pics, func(i, j int) bool { return filepath.Base(pics[i]) < filepath.Base(pics[j]) })
	return pics
}

// openRecent reopens one of the recent folders, or drops it from the list when
// it is no longer a folder: the user deleted, renamed or unplugged it since.
// The page has no status bar, so the message goes out as a toast as well.
func (a *App) openRecent(dir string) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		a.forgetRecent(dir)
		a.lastStatus = locales.WelcomeFolderMissing()
		a.toast = locales.WelcomeFolderMissing()
		return
	}
	a.openDir(dir)
}

// forgetRecent drops dir from the list (removeRecent owns it and its file,
// recent.go) and its pictures from the page's caches.
func (a *App) forgetRecent(dir string) {
	a.removeRecent(dir)
	for _, path := range a.recentPics[dir] {
		delete(a.recentThumbs, path)
	}
	delete(a.recentPics, dir)
}
