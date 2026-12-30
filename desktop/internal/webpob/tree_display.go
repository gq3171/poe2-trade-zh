package webpob

import (
	"encoding/json"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

// Passive-point display matches WebPoB overview 已配置天賦 x/123:
// class start and ascendancy nodes are not counted. Quest points and the
// level ≥ 65 martyr point match lh() in the vendored WebPoB bundle.

var poe2QuestByArea = []struct {
	area   int
	points int
}{
	{1, 0},
	{16, 4},
	{33, 8},
	{46, 12},
	{54, 16},
	{61, 20},
	{65, 24},
}

type treeNodeMeta struct {
	kind string
	asc  string
	sid  string
	adj  []int
}

var (
	treeIdxMu   sync.Mutex
	treeByID    map[int]treeNodeMeta
	treeLoaded  bool
	treeLoadErr error
)

type treeIndexFile struct {
	ClassStartNodeIds map[string]int  `json:"classStartNodeIds"`
	Nodes             []treeIndexNode `json:"nodes"`
}

type treeIndexNode struct {
	ID  int    `json:"id"`
	K   string `json:"k"`
	Asc string `json:"asc"`
	Sid string `json:"sid"`
	Adj []int  `json:"adj"`
}

func ensureTreeIndex() {
	treeIdxMu.Lock()
	ready := treeLoaded
	treeIdxMu.Unlock()
	if ready {
		return
	}
	_ = LoadTreeIndexFS(embeddedWebPoB())
}

// LoadTreeIndexFS reads poe2-tree-1_0.json (nodes + adjacency) from a WebPoB app/ root.
func LoadTreeIndexFS(root fs.FS) error {
	treeIdxMu.Lock()
	if treeLoaded {
		err := treeLoadErr
		treeIdxMu.Unlock()
		return err
	}
	treeIdxMu.Unlock()
	b, err := fs.ReadFile(root, "data/poe2-tree-1_0.json")
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	if treeLoaded {
		return treeLoadErr
	}
	if err != nil {
		treeLoaded = true
		treeLoadErr = err
		return err
	}
	treeLoadErr = setTreeIndex(b)
	treeLoaded = true
	return treeLoadErr
}

func setTreeIndex(raw []byte) error {
	var file treeIndexFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	idx := make(map[int]treeNodeMeta, len(file.Nodes))
	for _, n := range file.Nodes {
		if n.ID == 0 {
			continue
		}
		idx[n.ID] = treeNodeMeta{
			kind: n.K,
			asc:  strings.TrimSpace(n.Asc),
			sid:  n.Sid,
			adj:  append([]int(nil), n.Adj...),
		}
	}
	treeByID = idx
	return nil
}

func treeNode(id int) (treeNodeMeta, bool) {
	ensureTreeIndex()
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	n, ok := treeByID[id]
	return n, ok
}

func nodeIsClassStart(id int, className string) bool {
	for _, sid := range classStart(className) {
		if sid == id {
			return true
		}
	}
	n, ok := treeNode(id)
	return ok && n.kind == "S"
}

func nodeIsAscendancy(id int) bool {
	n, ok := treeNode(id)
	return ok && n.asc != ""
}

func nodeIsFreeAscendancyStart(id int) bool {
	n, ok := treeNode(id)
	if !ok || n.asc == "" {
		return false
	}
	return strings.Contains(n.sid, "Start")
}

// displayedPassiveCount is the overview 已配置天賦 numerator: allocated
// nodes minus class start minus ascendancy (including the free start).
func displayedPassiveCount(snap Snapshot) int {
	seen := map[int]bool{}
	n := 0
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if nodeIsClassStart(id, snap.ClassName) {
			continue
		}
		if nodeIsAscendancy(id) {
			continue
		}
		n++
	}
	return n
}

// displayedAscendancyCount is 昇華 x/8: paid ascendancy nodes, not the free start.
func displayedAscendancyCount(snap Snapshot) int {
	seen := map[int]bool{}
	n := 0
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if !nodeIsAscendancy(id) || nodeIsFreeAscendancyStart(id) {
			continue
		}
		n++
	}
	return n
}

// displayedPassiveBudget is the overview denominator (123 at level 99).
func displayedPassiveBudget(level int) int {
	if level < 1 {
		level = 1
	}
	if level > 100 {
		level = 100
	}
	quest := 0
	for _, q := range poe2QuestByArea {
		if level >= q.area {
			quest = q.points
		}
	}
	martyr := 0
	if level >= 65 {
		martyr = 1
	}
	return (level - 1) + quest + martyr
}

func treeFitsLevel(snap Snapshot) bool {
	budget := displayedPassiveBudget(snap.Level)
	if budget < 1 {
		budget = 1
	}
	return displayedPassiveCount(snap) <= budget
}

func treeShortOfLevel(message string, snap Snapshot) bool {
	want := requestedCharLevel(message)
	if want <= 0 {
		want = snap.Level
	}
	if treeIsOnlyClassStart(snap) {
		return true
	}
	displayed := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(want)
	if want < 20 {
		return displayed < 8
	}
	minPassives := budget * 3 / 4
	if minPassives < 16 {
		minPassives = 16
	}
	if displayed < minPassives {
		return true
	}
	if want >= 60 && displayedAscendancyCount(snap) < 6 {
		return true
	}
	return false
}

func ascendancyNodeIDs(asc string, paidOnly bool) []int {
	ensureTreeIndex()
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	var out []int
	for id, n := range treeByID {
		if n.asc != asc {
			continue
		}
		if paidOnly && strings.Contains(n.sid, "Start") {
			continue
		}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func walkNormalPassives(start, want int) []int {
	ensureTreeIndex()
	if want < 0 {
		want = 0
	}
	seen := map[int]bool{start: true}
	q := []int{start}
	out := []int{start}
	for len(q) > 0 && len(out) < want+1 {
		id := q[0]
		q = q[1:]
		n, ok := treeNode(id)
		if !ok {
			continue
		}
		for _, nb := range n.adj {
			if seen[nb] {
				continue
			}
			seen[nb] = true
			nn, ok := treeNode(nb)
			if !ok || nn.kind == "S" || nn.asc != "" {
				continue
			}
			out = append(out, nb)
			q = append(q, nb)
			if len(out) >= want+1 {
				break
			}
		}
	}
	return out
}
