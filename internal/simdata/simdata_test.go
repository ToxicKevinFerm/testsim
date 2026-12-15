package simdata

import (
	"testing"

	"github.com/wowsims/forever/sim/core/proto"
)

func TestSpecsRead(t *testing.T) {
	if err := LoadError(); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []proto.Spec{proto.Spec_SpecHunter, proto.Spec_SpecRetributionPaladin, proto.Spec_SpecDpsPriest, proto.Spec_SpecElementalShaman} {
		d := Defaults(spec)
		if d == nil || d.Settings.GetPlayer() == nil {
			t.Fatalf("%s: no defaults", spec)
		}
	}
	if n := len(Builds(proto.Spec_SpecHunter)); n < 3 {
		t.Fatalf("hunter builds: %d", n)
	}
	for _, b := range Builds(proto.Spec_SpecHunter) {
		if b.Rotation() == nil || b.Settings.GetPlayer().GetTalentsString() == "" {
			t.Errorf("%s: no rotation or talents", BuildID(b))
		}
	}
	trees, err := Trees(proto.Class_ClassHunter)
	if err != nil || len(trees) != 3 || trees[0].Talents[0].DefinitionID == 0 {
		t.Fatalf("hunter trees: %v %v", err, trees)
	}
}
