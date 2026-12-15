// Package wow finds the Forever install, watches the addon's export files and writes the addon's inbox
// (docs/CONTRACTS.md §1 and §2).
package wow

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wowsims/forever-desktop/addon"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/luasv"
)

const AddonName = "WoWSimsLink"

// The folders a Forever install is usually in, most likely first.
func Candidates() []string {
	var roots []string
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if v := os.Getenv(env); v != "" {
				roots = append(roots, filepath.Join(v, "World of Warcraft"))
			}
		}
		roots = append(roots, `C:\World of Warcraft`, `D:\World of Warcraft`, `D:\Games\World of Warcraft`)
	} else if runtime.GOOS == "darwin" {
		roots = append(roots, "/Applications/World of Warcraft")
	} else {
		// Linux: the game runs under Wine, Lutris or Steam's Proton, each in its own prefix; WSL sees the Windows drive.
		home, _ := os.UserHomeDir()
		for _, prefix := range []string{
			"Games/battlenet/drive_c", "Games/battle-net/drive_c", "Games/world-of-warcraft/drive_c", ".wine/drive_c",
			".local/share/lutris/prefixes/battlenet/drive_c",
		} {
			roots = append(roots, filepath.Join(home, prefix, "Program Files (x86)", "World of Warcraft"))
		}
		roots = append(roots, "/mnt/c/Program Files (x86)/World of Warcraft", "/mnt/c/Program Files/World of Warcraft")
	}
	out := make([]string, len(roots))
	for i, r := range roots {
		out[i] = filepath.Join(r, "_forever_")
	}
	return out
}

// The first candidate with a WTF folder, or "".
func Find() string {
	for _, c := range Candidates() {
		if Valid(c) {
			return c
		}
	}
	return ""
}

// Whether dir is a Forever install: it holds WTF or Interface.
func Valid(dir string) bool {
	if dir == "" {
		return false
	}
	for _, sub := range []string{"WTF", "Interface"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

// Accepts the World of Warcraft folder or the _forever_ folder.
func Normalize(dir string) string {
	dir = strings.TrimSpace(strings.Trim(dir, `"`))
	if !Valid(dir) && Valid(filepath.Join(dir, "_forever_")) {
		return filepath.Join(dir, "_forever_")
	}
	return dir
}

// The export files, one per account.
func ExportFiles(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "WTF", "Account", "*", "SavedVariables", AddonName+".lua"))
	sort.Strings(files)
	return files
}

func AddonDir(dir string) string { return filepath.Join(dir, "Interface", "AddOns", AddonName) }

// The version of the installed addon, "" when it is not installed.
func InstalledVersion(dir string) string {
	toc, err := os.ReadFile(filepath.Join(AddonDir(dir), AddonName+".toc"))
	if err != nil {
		return ""
	}
	return addon.TocVersion(toc)
}

// Copies the addon the app carries into the install. The inbox the app has written stays.
func InstallAddon(dir string) error {
	target := AddonDir(dir)
	return fs.WalkDir(addon.Files, AddonName, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(target, filepath.FromSlash(strings.TrimPrefix(p, AddonName)))
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		if filepath.Base(p) == "Inbox.lua" {
			if _, err := os.Stat(dest); err == nil {
				return nil
			}
		}
		b, err := addon.Files.ReadFile(p)
		if err != nil {
			return err
		}
		return writeAtomic(dest, b)
	})
}

// Writes the inbox for the addon to read on the next /reload.
func WriteInbox(dir string, inbox luasv.Table) error {
	text := "-- Written by WoWSims Desktop. The addon reads it on /reload; the app writes it again after every sim.\n" +
		luasv.Write("WoWSimsLinkInbox", inbox)
	return writeAtomic(filepath.Join(AddonDir(dir), "Inbox.lua"), []byte(text))
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Watches the export files of an install and keeps the characters they hold. It polls, which works on every system
// and on a drive the app reaches through WSL.
type Watcher struct {
	mu       sync.Mutex
	dir      string
	stamps   map[string]time.Time
	chars    map[string]*character.Export // By key.
	errs     map[string]error
	changed  int64 // Unix seconds of the last change seen.
	onChange func(changed []*character.Export)
}

func NewWatcher(onChange func([]*character.Export)) *Watcher {
	return &Watcher{stamps: map[string]time.Time{}, chars: map[string]*character.Export{}, errs: map[string]error{}, onChange: onChange}
}

func (w *Watcher) SetDir(dir string) {
	w.mu.Lock()
	w.dir = dir
	w.stamps = map[string]time.Time{}
	w.chars = map[string]*character.Export{}
	w.errs = map[string]error{}
	w.mu.Unlock()
	w.Poll()
}

// Reads the export files that changed since the last poll.
func (w *Watcher) Poll() {
	w.mu.Lock()
	dir := w.dir
	w.mu.Unlock()
	if dir == "" {
		return
	}
	var changed []*character.Export
	for _, f := range ExportFiles(dir) {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		w.mu.Lock()
		same := w.stamps[f].Equal(st.ModTime())
		w.mu.Unlock()
		if same {
			continue
		}
		src, err := os.ReadFile(f)
		account := filepath.Base(filepath.Dir(filepath.Dir(f)))
		var list []*character.Export
		if err == nil {
			list, err = character.ParseExportFile(src, account)
		}
		w.mu.Lock()
		w.stamps[f] = st.ModTime()
		if err != nil {
			w.errs[f] = err
			w.mu.Unlock()
			continue
		}
		delete(w.errs, f)
		for _, e := range list {
			if e.Realm == "" {
				e.Realm = realmFromFolders(filepath.Dir(filepath.Dir(f)), e.Name, e.Updated)
			}
			if e.Region == "" {
				e.Region = portal(dir)
			}
			old := w.chars[e.Key]
			if old == nil || old.Updated != e.Updated {
				changed = append(changed, e)
			}
			w.chars[e.Key] = e
		}
		w.changed = time.Now().Unix()
		w.mu.Unlock()
	}
	if len(changed) > 0 && w.onChange != nil {
		w.onChange(changed)
	}
}

// Polls every interval until stop is closed.
func (w *Watcher) Run(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w.Poll()
		}
	}
}

func (w *Watcher) Characters() []*character.Export {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*character.Export, 0, len(w.chars))
	for _, e := range w.chars {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Realm != out[j].Realm {
			return out[i].Realm < out[j].Realm
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (w *Watcher) Character(key string) *character.Export {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.chars[key]
}

// The newest export: its time and character.
func (w *Watcher) Latest() (int64, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var t int64
	name := ""
	for _, e := range w.chars {
		if e.Updated > t {
			t, name = e.Updated, e.Name
		}
	}
	return t, name
}

func (w *Watcher) Errors() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for f, err := range w.errs {
		out = append(out, filepath.Base(filepath.Dir(filepath.Dir(f)))+": "+err.Error())
	}
	return out
}

// The realm of a character whose export names none: the game keeps each character's settings in
// WTF\Account\<account>\<region>\<Name>-<Realm>, and writes that folder's SavedVariables on the same /reload as the
// export, so the folder written closest to the export is the character's.
func realmFromFolders(accountDir, name string, updated int64) string {
	dirs, _ := filepath.Glob(filepath.Join(accountDir, "*", name+"-*"))
	best, bestGap := "", int64(-1)
	for _, d := range dirs {
		st, err := os.Stat(filepath.Join(d, "SavedVariables"))
		if err != nil {
			st, err = os.Stat(d)
		}
		if err != nil {
			continue
		}
		gap := st.ModTime().Unix() - updated
		if gap < 0 {
			gap = -gap
		}
		if bestGap < 0 || gap < bestGap {
			best, bestGap = strings.TrimPrefix(filepath.Base(d), name+"-"), gap
		}
	}
	return best
}

var portalLine = regexp.MustCompile(`(?m)^SET portal "([A-Za-z]+)"`)

// The region the game's Config.wtf connects to (SET portal "EU"), for exports from before the addon wrote one.
func portal(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "WTF", "Config.wtf"))
	if err != nil {
		return ""
	}
	if m := portalLine.FindSubmatch(b); m != nil {
		return character.RegionName(string(m[1]))
	}
	return ""
}
