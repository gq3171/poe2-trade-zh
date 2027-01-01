package webpob

import (
	"encoding/json"
	"io/fs"
	"sort"
	"strconv"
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
	kind              string
	asc               string
	sid               string
	en                string
	st                []string
	isAttributeChoice bool
	unlockAsc         string
	unlockNodes       []int
	adj               []int
}

var (
	treeIdxMu sync.Mutex
	treeByID  map[int]treeNodeMeta
	// classStartIDs holds classStartNodeIds from poe2-tree-1_0.json;
	// guarded by treeIdxMu.
	classStartIDs map[string]int
	treeLoaded    bool
	treeLoadErr   error
)

type treeIndexFile struct {
	ClassStartNodeIds map[string]int  `json:"classStartNodeIds"`
	Nodes             []treeIndexNode `json:"nodes"`
}

type treeUnlockJSON struct {
	Asc string `json:"asc"`
	N   []int  `json:"n"`
}

type treeIndexNode struct {
	ID  int             `json:"id"`
	K   string          `json:"k"`
	Asc string          `json:"asc"`
	Sid string          `json:"sid"`
	En  string          `json:"en"`
	St  []string        `json:"st"`
	Adj []int           `json:"adj"`
	UC  *treeUnlockJSON `json:"uc"`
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
		meta := treeNodeMeta{
			kind: n.K,
			asc:  strings.TrimSpace(n.Asc),
			sid:  n.Sid,
			en:   n.En,
			st:   append([]string(nil), n.St...),
			adj:  append([]int(nil), n.Adj...),
		}
		if n.UC != nil {
			meta.unlockAsc = strings.TrimSpace(n.UC.Asc)
			meta.unlockNodes = append([]int(nil), n.UC.N...)
		}
		meta.isAttributeChoice = nodeMetaIsAttributeChoice(meta)
		idx[n.ID] = meta
	}
	treeByID = idx
	if file.ClassStartNodeIds != nil {
		starts := make(map[string]int, len(file.ClassStartNodeIds))
		for k, v := range file.ClassStartNodeIds {
			starts[k] = v
		}
		classStartIDs = starts
	} else {
		classStartIDs = nil
	}
	return nil
}

func treeNode(id int) (treeNodeMeta, bool) {
	ensureTreeIndex()
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	n, ok := treeByID[id]
	return n, ok
}

// classStartNodeID reports the class start node recorded in the loaded tree
// data (classStartNodeIds of poe2-tree-1_0.json).
func classStartNodeID(className string) (int, bool) {
	treeIdxMu.Lock()
	defer treeIdxMu.Unlock()
	id, ok := classStartIDs[className]
	return id, ok
}

func nodeMetaIsAttributeChoice(n treeNodeMeta) bool {
	if n.asc != "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(n.en), "Attribute") {
		return true
	}
	for _, st := range n.st {
		low := strings.ToLower(strings.TrimSpace(st))
		if strings.Contains(low, "+5 to any attribute") {
			return true
		}
	}
	if n.kind != "s" {
		return false
	}
	sid := strings.ToLower(strings.TrimSpace(n.sid))
	return strings.HasPrefix(sid, "strength") ||
		strings.HasPrefix(sid, "dexterity") ||
		strings.HasPrefix(sid, "intelligence") ||
		strings.HasPrefix(sid, "attributes")
}

func nodeIsAttributeTravel(id int) bool {
	n, ok := treeNode(id)
	return ok && (n.isAttributeChoice || nodeMetaIsAttributeChoice(n))
}

func allocatedTravelNodeIDs(snap Snapshot) []int {
	return allocatedAttributeChoiceNodeIDs(snap)
}

func allocatedAttributeChoiceNodeIDs(snap Snapshot) []int {
	seen := map[int]bool{}
	out := make([]int, 0)
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] || !nodeIsAttributeTravel(id) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Ints(out)
	return out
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

func nodeForeignAscendancy(id int, current string) bool {
	n, ok := treeNode(id)
	if !ok {
		return false
	}
	current = strings.TrimSpace(current)
	if current == "" {
		return false
	}
	if n.asc != "" && !strings.EqualFold(n.asc, current) {
		return true
	}
	if n.unlockAsc != "" && !strings.EqualFold(n.unlockAsc, current) {
		return true
	}
	return false
}

func nodeExclusiveAscendancy(id int) string {
	n, ok := treeNode(id)
	if !ok {
		return ""
	}
	if n.asc != "" {
		return n.asc
	}
	return n.unlockAsc
}

func nodeIsJewelSocket(id int) bool {
	n, ok := treeNode(id)
	if !ok {
		return false
	}
	if n.kind == "J" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(n.en), "Jewel Socket")
}

func allocatedJewelSocketIDs(snap Snapshot) []int {
	seen := map[int]bool{}
	var out []int
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] || !nodeIsJewelSocket(id) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func nodeAttributeOverride(snap Snapshot, nodeID int) string {
	if hasInt(snap.AttrStr, nodeID) {
		return "str"
	}
	if hasInt(snap.AttrDex, nodeID) {
		return "dex"
	}
	if hasInt(snap.AttrInt, nodeID) {
		return "int"
	}
	return ""
}

func allocatedKeystoneID(snap Snapshot, en string) int {
	en = strings.TrimSpace(en)
	if en == "" {
		return 0
	}
	for _, id := range snap.Nodes {
		n, ok := treeNode(id)
		if !ok || n.kind != "K" {
			continue
		}
		if strings.EqualFold(n.en, en) {
			return id
		}
	}
	return 0
}

type foreignAscNode struct {
	ID  int
	Asc string
}

func foreignAscendancyRequested(current string, groups ...[]int) []foreignAscNode {
	seen := map[int]bool{}
	var out []foreignAscNode
	for _, ids := range groups {
		for _, id := range ids {
			if id == 0 || seen[id] || !nodeForeignAscendancy(id, current) {
				continue
			}
			seen[id] = true
			out = append(out, foreignAscNode{ID: id, Asc: nodeExclusiveAscendancy(id)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func dropForeignAscendancyIDs(current string, ids []int) []int {
	if len(ids) == 0 {
		return ids
	}
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id == 0 || nodeForeignAscendancy(id, current) {
			continue
		}
		out = append(out, id)
	}
	return out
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

func looksLikeSequentialDummyNodes(ids []int) bool {
	seen := map[int]bool{}
	var cleaned []int
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	if len(cleaned) < 20 {
		return false
	}
	sort.Ints(cleaned)
	run, maxRun := 1, 1
	for i := 1; i < len(cleaned); i++ {
		if cleaned[i] == cleaned[i-1]+1 {
			run++
			if run > maxRun {
				maxRun = run
			}
		} else {
			run = 1
		}
	}
	return cleaned[0] <= 10 && maxRun >= 20 && maxRun*4 >= len(cleaned)*3
}

func unspentPassiveCount(snap Snapshot) int {
	n := displayedPassiveBudget(snap.Level) - displayedPassiveCount(snap)
	if n < 0 {
		return 0
	}
	return n
}

func unspentAscendancyCount(snap Snapshot) int {
	n := maxAscendancyForLevel(snap.Level) - displayedAscendancyCount(snap)
	if n < 0 {
		return 0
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

func allocatedAscendancyNotableNames(snap Snapshot) []string {
	seen := map[int]bool{}
	type row struct {
		id   int
		name string
	}
	var rows []row
	current := strings.TrimSpace(snap.Ascendancy)
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		n, ok := treeNode(id)
		if !ok || n.asc == "" || nodeIsFreeAscendancyStart(id) {
			continue
		}
		if n.kind != "n" && n.kind != "K" {
			continue
		}
		if current != "" && !strings.EqualFold(n.asc, current) {
			continue
		}
		name := strings.TrimSpace(n.en)
		if g := LookupDescribed(strconv.Itoa(id)); g != nil {
			if tw := strings.TrimSpace(g.ZhTw); tw != "" {
				name = tw
			} else if en := strings.TrimSpace(g.En); en != "" {
				name = en
			}
		}
		if name == "" {
			continue
		}
		rows = append(rows, row{id: id, name: name})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.name)
	}
	return out
}

func attachAllocatedAscendancyNotables(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	names := allocatedAscendancyNotableNames(snap)
	if len(names) == 0 {
		return
	}
	out["allocatedAscendancyNotables"] = names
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
			if !ok || nn.kind == "S" || nn.asc != "" || nn.unlockAsc != "" {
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

func scaleSnapshotGemsToWearable(snap Snapshot) Snapshot {
	out := cloneSnap(snap)
	wear := maxWearableGemLevel(out.Level)
	if wear < 1 {
		wear = 1
	}
	scale := func(groups []SkillGroup) {
		for i := range groups {
			for j := range groups[i].Gems {
				if groups[i].Gems[j].Level > wear {
					groups[i].Gems[j].Level = wear
				}
			}
		}
	}
	scale(out.Skills)
	for i := range out.SkillSets {
		scale(out.SkillSets[i].Skills)
	}
	return out
}

func fitSnapshotToLevel(snap Snapshot) Snapshot {
	out := cloneSnap(snap)
	lv := out.Level
	if lv < 1 {
		lv = 1
	}
	out = scaleSnapshotGemsToWearable(out)
	budget := displayedPassiveBudget(lv)
	maxAsc := maxAscendancyForLevel(lv)
	if displayedPassiveCount(out) <= budget && displayedAscendancyCount(out) <= maxAsc {
		return out
	}
	out.Nodes = trimNodesToLevel(out, budget, maxAsc)
	return out
}

func trimNodesToLevel(snap Snapshot, budget, maxAsc int) []int {
	if budget < 0 {
		budget = 0
	}
	if maxAsc < 0 {
		maxAsc = 0
	}
	allocated := map[int]bool{}
	for _, id := range snap.Nodes {
		if id != 0 {
			allocated[id] = true
		}
	}
	starts := classStart(snap.ClassName)
	keep := make([]int, 0, len(snap.Nodes))
	seen := map[int]bool{}
	add := func(id int) {
		if id == 0 || seen[id] {
			return
		}
		seen[id] = true
		keep = append(keep, id)
	}
	q := make([]int, 0, len(starts)+len(snap.Nodes))
	for _, id := range starts {
		add(id)
		q = append(q, id)
	}
	paid, ascPaid := 0, 0
	for len(q) > 0 {
		id := q[0]
		q = q[1:]
		n, ok := treeNode(id)
		if !ok {
			continue
		}
		for _, nb := range n.adj {
			if !allocated[nb] || seen[nb] {
				continue
			}
			if nodeIsClassStart(nb, snap.ClassName) {
				add(nb)
				q = append(q, nb)
				continue
			}
			if nodeIsAscendancy(nb) {
				if nodeIsFreeAscendancyStart(nb) {
					add(nb)
					q = append(q, nb)
					continue
				}
				if ascPaid >= maxAsc {
					continue
				}
				ascPaid++
				add(nb)
				q = append(q, nb)
				continue
			}
			if paid >= budget {
				continue
			}
			paid++
			add(nb)
			q = append(q, nb)
		}
	}
	if paid == 0 && displayedPassiveCount(snap) > 0 {
		return prefixNodesToLevel(snap, budget, maxAsc)
	}
	return keep
}

func prefixNodesToLevel(snap Snapshot, budget, maxAsc int) []int {
	keep := make([]int, 0, len(snap.Nodes))
	seen := map[int]bool{}
	add := func(id int) {
		if id == 0 || seen[id] {
			return
		}
		seen[id] = true
		keep = append(keep, id)
	}
	for _, id := range classStart(snap.ClassName) {
		add(id)
	}
	paid, ascPaid := 0, 0
	for _, id := range snap.Nodes {
		if seen[id] {
			continue
		}
		if nodeIsClassStart(id, snap.ClassName) {
			add(id)
			continue
		}
		if nodeIsAscendancy(id) {
			if nodeIsFreeAscendancyStart(id) {
				add(id)
				continue
			}
			if ascPaid >= maxAsc {
				continue
			}
			ascPaid++
			add(id)
			continue
		}
		if paid >= budget {
			continue
		}
		paid++
		add(id)
	}
	return keep
}
