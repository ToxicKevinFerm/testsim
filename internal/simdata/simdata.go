// Package simdata holds what the app reads from the sim's repo besides the Go code: the talent trees and the SIML
// specs (defaults, builds, rotations, gear sets), copied from third_party/forever by `make sim-data`.
package simdata

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/siml"
)

//go:embed files
var files embed.FS

// The wowsims/forever commit the files come from.
func SimCommit() string {
	b, _ := files.ReadFile("files/SIM_COMMIT")
	return strings.TrimSpace(string(b))
}

type TalentDef struct {
	FieldName string `json:"fieldName"`
	FancyName string `json:"fancyName"`
	Location  struct {
		RowIdx int32 `json:"rowIdx"`
		ColIdx int32 `json:"colIdx"`
	} `json:"location"`
	SpellID      int32 `json:"spellId"`
	DefinitionID int32 `json:"definitionId"`
	MaxPoints    int32 `json:"maxPoints"`
}

type TreeDef struct {
	Name    string      `json:"name"`
	Talents []TalentDef `json:"talents"`
}

var classFiles = map[proto.Class]string{
	proto.Class_ClassDruid: "druid", proto.Class_ClassHunter: "hunter", proto.Class_ClassMage: "mage",
	proto.Class_ClassPaladin: "paladin", proto.Class_ClassPriest: "priest", proto.Class_ClassRogue: "rogue",
	proto.Class_ClassShaman: "shaman", proto.Class_ClassWarlock: "warlock", proto.Class_ClassWarrior: "warrior",
}

// The class's three talent trees in the sim's order: digit i of tree t in a talent string is Trees(c)[t].Talents[i].
func Trees(c proto.Class) ([]TreeDef, error) {
	name, ok := classFiles[c]
	if !ok {
		return nil, fmt.Errorf("no talent trees for %s", c)
	}
	b, err := files.ReadFile("files/trees/" + name + ".json")
	if err != nil {
		return nil, err
	}
	var trees []TreeDef
	return trees, json.Unmarshal(b, &trees)
}

// Where a spec's SIML files live, such as specs/hunter/dps.
type SpecFolder struct {
	Spec   proto.Spec
	Folder string
}

var (
	loadOnce sync.Once
	loadErr  error
	defaults map[proto.Spec]*siml.File
	folders  map[proto.Spec]string
	builds   map[proto.Spec][]*siml.File
)

func open(p string) ([]byte, error) {
	return files.ReadFile(path.Join("files", path.Clean(strings.ReplaceAll(p, `\`, "/"))))
}

func parse(p string) (*siml.File, error) {
	src, err := open(p)
	if err != nil {
		return nil, err
	}
	names, err := siml.DefaultNames()
	if err != nil {
		return nil, err
	}
	f, err := siml.Parse(p, src, names, open)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return f, nil
}

func load() {
	defaults = map[proto.Spec]*siml.File{}
	folders = map[proto.Spec]string{}
	builds = map[proto.Spec][]*siml.File{}
	paths, _ := fs.Glob(files, "files/specs/*/*/defaults.siml")
	for _, p := range paths {
		rel := strings.TrimPrefix(p, "files/")
		f, err := parse(rel)
		if err != nil {
			loadErr = err
			continue
		}
		defaults[f.Spec] = f
		folders[f.Spec] = path.Dir(rel)
		buildPaths, _ := fs.Glob(files, path.Join("files", path.Dir(rel), "builds", "*.siml"))
		sort.Strings(buildPaths)
		for _, bp := range buildPaths {
			b, err := parse(strings.TrimPrefix(bp, "files/"))
			if err != nil {
				loadErr = err
				continue
			}
			builds[f.Spec] = append(builds[f.Spec], b)
		}
	}
}

// The spec's defaults.siml, nil when the spec has none yet (its presets are still JSON in the sim's repo).
func Defaults(spec proto.Spec) *siml.File {
	loadOnce.Do(load)
	return defaults[spec]
}

// The spec's preset builds, by file name.
func Builds(spec proto.Spec) []*siml.File {
	loadOnce.Do(load)
	return builds[spec]
}

// The first file that did not read, if any.
func LoadError() error {
	loadOnce.Do(load)
	return loadErr
}

// A build's id: its file name without .siml.
func BuildID(f *siml.File) string {
	return strings.TrimSuffix(path.Base(strings.ReplaceAll(f.Path, `\`, "/")), ".siml")
}

// The page of the spec on the site, such as hunter/dps; "" when the spec has no SIML files here.
func SitePath(spec proto.Spec) string {
	loadOnce.Do(load)
	return strings.TrimPrefix(folders[spec], "specs/")
}
