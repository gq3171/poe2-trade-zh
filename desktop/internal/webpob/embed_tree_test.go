package webpob

import (
	"os"
	"testing"
)

func TestPassiveTreeLoadsFromEmbedWithoutWebDir(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := os.Stat("web"); !os.IsNotExist(err) {
		t.Fatalf("temp CWD must not contain web/: %v", err)
	}
	if _, err := os.ReadFile("web/webpob/app/data/poe2-tree-1_0.json"); err == nil {
		t.Fatal("disk poe2-tree-1_0.json must be absent from CWD")
	}

	resetWebPoBCatalogsForTest()
	if err := LoadDescribedCatalogFromDisk(); err != nil {
		t.Fatalf("embed catalog load: %v", err)
	}

	treeIdxMu.Lock()
	n := len(treeByID)
	treeIdxMu.Unlock()
	if n < 1000 {
		t.Fatalf("embedded poe2-tree-1_0.json must index nodes, got %d", n)
	}
	if _, ok := treeNode(54447); !ok {
		t.Fatal("Sorceress start 54447 must exist in the embedded tree")
	}

	connected := walkNormalPassives(54447, 100)
	if len(connected) < 80 {
		t.Fatalf("walk from class start must connect passives without disk tree, got %d", len(connected))
	}
	asc := ascendancyNodeIDs("Stormweaver", true)
	if len(asc) < 8 {
		t.Fatalf("embedded tree must list Stormweaver ascendancy nodes, got %d", len(asc))
	}
	full := append(append([]int(nil), connected...), asc[:8]...)
	live := Snapshot{
		ClassName:  "Sorceress",
		Ascendancy: "Stormweaver",
		Level:      99,
		Nodes:      append([]int(nil), classStart("Sorceress")...),
	}
	next := applyChosenPassives(live, full, nil, nil)
	have := displayedPassiveCount(next)
	budget := displayedPassiveBudget(99)
	if have*4 < budget*3 {
		t.Fatalf("embedded tree must connect a level-99 path, 已配置天賦 %d/%d nodes=%d", have, budget, allocatedTreeCount(next))
	}
	if displayedAscendancyCount(next) < 6 {
		t.Fatalf("embedded tree must connect ascendancy, 昇華 %d/8", displayedAscendancyCount(next))
	}
	if LookupGem("ArcPlayer") == nil {
		t.Fatal("embedded gems must resolve ArcPlayer without web/ on disk")
	}
}
