// Package store keeps the app's settings and the last results per character in the user's config folder.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/wowsims/forever-desktop/internal/api"
)

type Data struct {
	WowDir     string                     `json:"wowDir"`
	Playstyles map[string]string          `json:"playstyles"` // "key#group" -> playstyle id
	DPS        map[string]float64         `json:"dps"`        // "key#group" -> last Quick Sim DPS
	Upgrades   map[string]map[string]Hint `json:"upgrades"`   // "key#group" -> slot -> best upgrade
	Inbox      map[string]*InboxCharacter `json:"inbox"`      // key -> what the inbox holds for it
	Seen       map[string]int64           `json:"seen"`       // key -> the export time the auto sims ran for
	Rulesets   map[string]string          `json:"rulesets"`   // "region/realm" -> PvP, Normal, RP, RP-PvP or Hardcore
}

type Hint struct {
	api.UpgradeHint
	Fight string `json:"fight"`
}

type InboxCharacter struct {
	DPS      float64        `json:"dps"`
	Spec     string         `json:"spec"`
	Fight    string         `json:"fight"`
	Upgrades map[int32]Hint `json:"upgrades"`
	Sets     []InboxSet     `json:"sets"`
}

type InboxSet struct {
	Name  string          `json:"name"`
	Items map[int32]int32 `json:"items"` // inventory slot -> item id
}

type Store struct {
	mu   sync.Mutex
	path string
	data Data
}

// Opens the store at the user's config folder, or at path when it is not "".
func Open(path string) *Store {
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			dir = "."
		}
		path = filepath.Join(dir, "WoWSimsDesktop", "state.json")
	}
	s := &Store{path: path}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	s.init()
	return s
}

func (s *Store) init() {
	d := &s.data
	if d.Playstyles == nil {
		d.Playstyles = map[string]string{}
	}
	if d.DPS == nil {
		d.DPS = map[string]float64{}
	}
	if d.Upgrades == nil {
		d.Upgrades = map[string]map[string]Hint{}
	}
	if d.Inbox == nil {
		d.Inbox = map[string]*InboxCharacter{}
	}
	if d.Seen == nil {
		d.Seen = map[string]int64{}
	}
	if d.Rulesets == nil {
		d.Rulesets = map[string]string{}
	}
}

// Runs f on the data under the lock and saves it.
func (s *Store) Update(f func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.data)
	if b, err := json.MarshalIndent(s.data, "", "  "); err == nil {
		_ = os.MkdirAll(filepath.Dir(s.path), 0o755)
		tmp := s.path + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			_ = os.Rename(tmp, s.path)
		}
	}
}

// Runs f on the data under the lock.
func (s *Store) Read(f func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.data)
}
