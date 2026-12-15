package luasv

import "testing"

const sample = `
WoWSimsLinkDB = {
	["format"] = 1,
	["characters"] = {
		["Isold/Neteyes"] = {
			["name"] = "Neteyes",
			["guild"] = "Ashen \"Vigil\"\n",
			["level"] = 60,
			["ratio"] = -1.5e2,
			["ok"] = true,
			["groups"] = {
				{
					["talents"] = {
						[134422] = 5,
					},
				}, -- [1]
			},
			["bags"] = {
				{ item = "item:19107::::::", count = 1 },
				{ item = "item:1:2", count = 0x10 },
			},
			["long"] = [==[a]]b]==],
		},
	},
}
Other = nil
`

func TestParse(t *testing.T) {
	vars, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	db := vars["WoWSimsLinkDB"].(Table)
	c := db.Table("characters").Table("Isold/Neteyes")
	if c.String("name") != "Neteyes" || c.String("guild") != "Ashen \"Vigil\"\n" || c.Int("level") != 60 {
		t.Fatalf("identity read wrong: %v", c)
	}
	if c.Number("ratio") != -150 || c["ok"] != true || c.String("long") != "a]]b" {
		t.Fatalf("scalars read wrong: %v", c)
	}
	groups := c.Table("groups").List()
	if len(groups) != 1 || groups[0].(Table).Table("talents").Int(134422.0) != 5 {
		t.Fatalf("groups read wrong: %v", groups)
	}
	bags := c.Table("bags").List()
	if len(bags) != 2 || bags[1].(Table).Int("count") != 16 || bags[0].(Table).String("item") != "item:19107::::::" {
		t.Fatalf("bags read wrong: %v", bags)
	}
	if _, ok := vars["Other"]; !ok || vars["Other"] != nil {
		t.Fatalf("Other should be nil")
	}
}

func TestWriteReadsBack(t *testing.T) {
	in := Table{"format": 1.0, "id": "x\"y", "list": []any{"a", 2.5}, "n": Table{280020.0: Table{"dps": 31.2}}}
	vars, err := Parse([]byte(Write("WoWSimsLinkInbox", in)))
	if err != nil {
		t.Fatal(err)
	}
	out := vars["WoWSimsLinkInbox"].(Table)
	if out.String("id") != "x\"y" || out.Table("n").Table(280020.0).Number("dps") != 31.2 || out.Table("list").List()[1] != 2.5 {
		t.Fatalf("round trip lost data: %v", out)
	}
}
