package sims

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/wowsims/forever/sim/core/proto"
	"github.com/wowsims/forever/sim/core/rounds"

	"github.com/wowsims/forever-desktop/internal/api"
	"github.com/wowsims/forever-desktop/internal/character"
	"github.com/wowsims/forever-desktop/internal/simdata"
)

// The talent comparison sims the character's gear under other talents: its own, its other spec group's, every preset
// build of its class, and talent strings the player pastes. Each build plays the rotation made for it, as the site
// plays a preset; the character's own and pasted talents play every rotation their main tree has and keep the best.

// A talent string as the site and Wowhead write it, such as 0053-500230230050221051-5: three trees of ranks, dashes
// between them, trailing zeros dropped.
var talentString = regexp.MustCompile(`[\d-]*\d[\d-]*`)

// The talent string in what the player pasted: the string itself or a link that ends in one.
func ParseTalents(pasted string, trees []simdata.TreeDef) (string, error) {
	// A link holds the string last, after the path; a run of digits and dashes before it is no talent string.
	trimmed := strings.TrimRight(strings.TrimSpace(pasted), "/")
	if i := strings.LastIndexAny(trimmed, "/="); i >= 0 {
		trimmed = trimmed[i+1:]
	}
	if !talentString.MatchString(trimmed) || strings.Trim(trimmed, "0123456789-") != "" {
		return "", fmt.Errorf("no talent string in %q", pasted)
	}
	s := strings.TrimRight(trimmed, "-")
	parts := strings.Split(s, "-")
	if len(parts) > len(trees) {
		return "", fmt.Errorf("%q has %d trees; the class has %d", s, len(parts), len(trees))
	}
	total := 0
	for i, p := range parts {
		if len(p) > len(trees[i].Talents) {
			return "", fmt.Errorf("%q has %d talents in %s, which has %d", s, len(p), trees[i].Name, len(trees[i].Talents))
		}
		for _, c := range p {
			total += int(c - '0')
		}
	}
	if total == 0 || total > 51 {
		return "", fmt.Errorf("%q spends %d points; a level 60 character has 51", s, total)
	}
	return s, nil
}

// The metric's mean and the standard error of that mean for the player.
func metricOf(res *proto.RaidSimResult, metric string) (float64, float64) {
	pm := playerMetrics(res)
	d := res.GetRaidMetrics().GetDps()
	switch metric {
	case "tps":
		d = pm.GetThreat()
	case "dtps":
		d = pm.GetDtps()
	case "tmi":
		d = pm.GetTmi()
	}
	return d.GetAvg(), d.GetStdev() / math.Sqrt(float64(max(res.IterationsDone, 1)))
}

type talentCandidate struct {
	build api.TalentBuild
	group *Group // The group the talents make: its spec, defaults and builds.
	// The rotations to play: a preset's own, or every one the talents' main tree has.
	playstyles []*Playstyle
}

// The group under other talents: the spec those talents make, with that spec's defaults and builds.
func groupWith(e *character.Export, g *Group, talents string) *Group {
	points := pointsOf(talents)
	main := character.MainTree(points)
	spec := character.SimSpec(e.SimClass(), main)
	out := &Group{Group: g.Group, Trees: g.Trees, Points: points, Main: main, Spec: spec, Talents: talents, Defaults: simdata.Defaults(spec)}
	for _, b := range simdata.Builds(spec) {
		if character.MainTree(pointsOf(b.Settings.GetPlayer().GetTalentsString())) == main {
			out.Playstyles = append(out.Playstyles, Playstyle{ID: simdata.BuildID(b), Build: b, Usable: true})
		}
	}
	if len(out.Playstyles) == 0 {
		out.Playstyles = append(out.Playstyles, Playstyle{ID: "default", Usable: true})
	}
	return out
}

func treeNames(trees []simdata.TreeDef, points []int32) string {
	if len(trees) == 0 {
		return ""
	}
	return trees[character.MainTree(points)].Name
}

// Sims the character's gear under each talent build against the fight: its own first, then the rest best first.
func CompareTalents(e *character.Export, g *Group, own *Playstyle, f api.Fight, pasted []string, progress func(float64)) (*api.TalentCompare, error) {
	start := time.Now()
	if progress == nil {
		progress = func(float64) {}
	}
	metric := RankingMetrics(g.Spec)[0]
	out := &api.TalentCompare{Metric: metric}
	var cands []talentCandidate
	seen := map[string]bool{}
	add := func(b api.TalentBuild, grp *Group, playstyles []*Playstyle) {
		b.Points = pointsOf(b.Talents)
		b.Tree = treeNames(g.Trees, b.Points)
		cands = append(cands, talentCandidate{build: b, group: grp, playstyles: playstyles})
	}
	// The character's own talents with the rotation it plays.
	add(api.TalentBuild{ID: "yours", Name: "Your talents", Kind: "yours", Talents: g.Talents}, g, []*Playstyle{own})
	seen[g.Talents+"/"+own.ID] = true
	// The other spec group's.
	for _, other := range e.GroupOrder() {
		if other == g.Group {
			continue
		}
		og, err := ReadGroup(e, other)
		if err != nil || og.Talents == "" {
			continue
		}
		ps := og.Playstyle("")
		if ps == nil || og.Defaults == nil || seen[og.Talents+"/"+ps.ID] {
			continue
		}
		seen[og.Talents+"/"+ps.ID] = true
		add(api.TalentBuild{ID: fmt.Sprintf("group:%d", other), Name: "Your other spec", Kind: "dual", Talents: og.Talents}, og, []*Playstyle{ps})
	}
	// Every preset build of the class, each with its own rotation.
	specs := map[proto.Spec]bool{}
	for main := range g.Trees {
		specs[character.SimSpec(e.SimClass(), main)] = true
	}
	var specList []proto.Spec
	for s := range specs {
		specList = append(specList, s)
	}
	sort.Slice(specList, func(i, j int) bool { return specList[i] < specList[j] })
	for _, spec := range specList {
		for _, b := range simdata.Builds(spec) {
			talents := b.Settings.GetPlayer().GetTalentsString()
			id := simdata.BuildID(b)
			if talents == "" || seen[talents+"/"+id] {
				continue
			}
			seen[talents+"/"+id] = true
			bg := groupWith(e, g, talents)
			ps := &Playstyle{ID: id, Build: b, Usable: true}
			name, _, _, _ := playstyleName(id)
			add(api.TalentBuild{ID: "build:" + id, Name: name, Kind: "preset", Talents: talents}, bg, []*Playstyle{ps})
		}
	}
	// What the player pasted, with every rotation its main tree has. One that does not read goes last.
	var unread []api.TalentBuild
	for i, p := range pasted {
		talents, err := ParseTalents(p, g.Trees)
		b := api.TalentBuild{ID: fmt.Sprintf("pasted:%d", i), Name: "Pasted", Kind: "pasted", Talents: talents, Pasted: p}
		if err != nil {
			b.Error = err.Error()
			b.Talents = ""
			unread = append(unread, b)
			continue
		}
		pg := groupWith(e, g, talents)
		var ps []*Playstyle
		for k := range pg.Playstyles {
			ps = append(ps, &pg.Playstyles[k])
		}
		add(b, pg, ps)
	}

	total := 0
	for _, c := range cands {
		total += len(c.playstyles)
	}
	done := 0
	var yours api.TalentBuild
	var yoursErr float64
	for i, c := range cands {
		b := c.build
		bg := c.group
		if ok, why := bg.Supported(); !ok {
			b.Error = why
			out.Builds = append(out.Builds, b)
			done += len(c.playstyles)
			continue
		}
		bestErr := 0.0
		first := true
		for _, ps := range c.playstyles {
			s, _, err := Settings(e, bg, ps)
			if err == nil {
				s.Player.TalentsString = b.Talents
				var res *proto.RaidSimResult
				if res, err = run(Request(s, Encounter(BaseEncounter(s), f), QuickIterations, seed)); err == nil {
					v, se := metricOf(res, metric)
					if first || lead(v-b.Value, metric) > 0 {
						name, _, _, _ := playstyleName(ps.ID)
						b.Value, bestErr, b.Playstyle, first = v, se, name, false
					}
				}
			}
			if err != nil && first {
				b.Error = err.Error()
			}
			done++
			progress(float64(done) / float64(total))
		}
		if !first {
			b.Error = ""
		}
		if i == 0 {
			yours, yoursErr = b, bestErr
		} else if b.Error == "" {
			b.Delta = b.Value - yours.Value
			b.Margin = rounds.Z95 * math.Hypot(bestErr, yoursErr)
			b.Better = lead(b.Delta, metric) > b.Margin
		}
		if b.Talents == yours.Talents && i > 0 {
			b.Same = true
		}
		out.Builds = append(out.Builds, b)
	}
	if len(out.Builds) > 1 {
		rest := out.Builds[1:]
		sort.SliceStable(rest, func(i, j int) bool {
			if (rest[i].Error == "") != (rest[j].Error == "") {
				return rest[i].Error == ""
			}
			return lead(rest[i].Delta, metric) > lead(rest[j].Delta, metric)
		})
	}
	out.Builds = append(out.Builds, unread...)
	out.Seconds = time.Since(start).Seconds()
	return out, nil
}
