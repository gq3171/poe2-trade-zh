package webpob

import (
	"encoding/json"
	"io/fs"
	"testing"
)

// embeddedClassStartNodeIDs reads classStartNodeIds straight from the
// embedded poe2-tree-1_0.json so tests compare against the shipped data.
func embeddedClassStartNodeIDs(t *testing.T) map[string]int {
	t.Helper()
	b, err := fs.ReadFile(embeddedWebPoB(), "data/poe2-tree-1_0.json")
	if err != nil {
		t.Fatalf("read embedded tree data: %v", err)
	}
	var file struct {
		ClassStartNodeIds map[string]int `json:"classStartNodeIds"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatalf("parse embedded tree data: %v", err)
	}
	if len(file.ClassStartNodeIds) == 0 {
		t.Fatal("embedded tree data must carry classStartNodeIds")
	}
	return file.ClassStartNodeIds
}

func TestClassStartMatchesEmbeddedTreeData(t *testing.T) {
	ensureTreeIndex()
	data := embeddedClassStartNodeIDs(t)
	// The eight playable classes plus every other key in the data.
	for _, class := range []string{
		"Witch", "Sorceress", "Monk", "Mercenary",
		"Ranger", "Huntress", "Warrior", "Druid",
		"Shadow", "Duelist", "Marauder", "Templar",
	} {
		want, ok := data[class]
		if !ok {
			t.Fatalf("embedded classStartNodeIds missing %q", class)
		}
		got := classStart(class)
		if len(got) != 1 || got[0] != want {
			t.Errorf("classStart(%q) = %v, want [%d] from embedded data", class, got, want)
		}
	}
	// Official zh-TW names of the eight playable classes resolve to the
	// same starts.
	for class, tw := range map[string]string{
		"Witch":     "女巫",
		"Sorceress": "女術者",
		"Monk":      "僧侶",
		"Mercenary": "傭兵",
		"Ranger":    "遊俠",
		"Huntress":  "女獵手",
		"Warrior":   "戰士",
		"Druid":     "德魯伊",
	} {
		want := data[class]
		got := classStart(tw)
		if len(got) != 1 || got[0] != want {
			t.Errorf("classStart(%q) = %v, want [%d]", tw, got, want)
		}
	}
}

func TestClassStartFallbackMapMatchesEmbeddedData(t *testing.T) {
	data := embeddedClassStartNodeIDs(t)
	if len(fallbackClassStartNodeIDs) != len(data) {
		t.Fatalf("fallback has %d entries, embedded data has %d", len(fallbackClassStartNodeIDs), len(data))
	}
	for class, want := range data {
		got, ok := fallbackClassStartNodeIDs[class]
		if !ok || got != want {
			t.Errorf("fallbackClassStartNodeIDs[%q] = %d (found=%v), want %d", class, got, ok, want)
		}
	}
}

func TestClassStartFallsBackWithoutTreeData(t *testing.T) {
	treeIdxMu.Lock()
	saved := classStartIDs
	classStartIDs = nil
	treeIdxMu.Unlock()
	t.Cleanup(func() {
		treeIdxMu.Lock()
		classStartIDs = saved
		treeIdxMu.Unlock()
	})
	for class, want := range fallbackClassStartNodeIDs {
		got := classStart(class)
		if len(got) != 1 || got[0] != want {
			t.Errorf("fallback classStart(%q) = %v, want [%d]", class, got, want)
		}
	}
	// Unknown and empty classes keep the existing default behavior.
	for _, unknown := range []string{"", "   ", "Nobody"} {
		if got := classStart(unknown); len(got) != 1 || got[0] != 54447 {
			t.Errorf("classStart(%q) = %v, want default [54447]", unknown, got)
		}
	}
}

func TestNewBuildSeedsClassStart(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	cases := []struct {
		class string
		want  int
	}{
		{"德魯伊", 61525},
		{"遊俠", 50459},
		{"戰士", 47175},
		{"女獵手", 50459},
		{"女巫", 54447},
	}
	for _, tc := range cases {
		h := NewHub()
		sess := h.ensureMCP()
		out, err := sess.Call(ToolNewBuild, map[string]any{
			"class": tc.class,
			"skill": "ArcPlayer",
		})
		if err != nil || !asBool(out["ok"]) {
			t.Fatalf("new build %s: %v %v", tc.class, err, out)
		}
		live := sess.live()
		if !sameNodeSet(live.Nodes, []int{tc.want}) {
			t.Errorf("new build %s: nodes=%v want [%d]", tc.class, live.Nodes, tc.want)
		}
	}
}

func TestEditMetaClassSwitchReseedsTree(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	seed := Snapshot{
		Name:       "流亡估價師配裝",
		Level:      90,
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Nodes:      append([]int(nil), esManaPath...),
		Skills:     placeholderSkills(),
	}
	sess.setSnap(seed)
	out, err := sess.Call(ToolEditMeta, map[string]any{"class": "德魯伊"})
	if err != nil || !asBool(out["ok"]) {
		t.Fatalf("edit meta: %v %v", err, out)
	}
	live := sess.live()
	if live.ClassName != "Druid" {
		t.Fatalf("class=%q want Druid", live.ClassName)
	}
	if !sameNodeSet(live.Nodes, []int{61525}) {
		t.Fatalf("nodes=%v want [61525]", live.Nodes)
	}
}

func TestResetPassivesUsesClassStart(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	seed := Snapshot{
		Name:      "流亡估價師配裝",
		Level:     90,
		ClassName: "Druid",
		Nodes:     append(append([]int(nil), classStart("Druid")...), 99901),
		Skills:    placeholderSkills(),
	}
	sess.setSnap(seed)
	out, err := sess.Call(ToolResetPassives, nil)
	if err != nil || !asBool(out["ok"]) {
		t.Fatalf("reset: %v %v", err, out)
	}
	live := sess.live()
	if !sameNodeSet(live.Nodes, []int{61525}) {
		t.Fatalf("nodes=%v want [61525]", live.Nodes)
	}
}
