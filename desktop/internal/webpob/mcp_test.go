package webpob

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestMCPToolsCoverLocalWebPoB(t *testing.T) {
	names := map[string]bool{}
	for _, tool := range MCPTools() {
		n, _ := tool["name"].(string)
		names[n] = true
		if strings.TrimSpace(n) == "" {
			t.Fatal("tool missing name")
		}
		if strings.TrimSpace(asString(tool["description"])) == "" {
			t.Fatalf("%s missing description", n)
		}
	}
	for _, want := range []string{
		ToolRefreshBuild, ToolReadBuild, ToolNewBuild, ToolEditPassives, ToolEditSkill,
		ToolEditActive, ToolEditSupport, ToolEditEquipment, ToolEditGem, ToolEditLevel,
		ToolReadNotes, ToolEditNotes, ToolImportBuild, ToolExportBuild,
		ToolEditClass, ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolBossBenchmarks, ToolCalc, ToolApply,
		ToolUndo, ToolRedo, ToolEditMeta, ToolResetPassives, ToolEditAttribute,
		ToolEditMastery, ToolEditNodeOverride, ToolSocketJewel, ToolEditTreeSpec,
		ToolEditWeaponSetNodes, ToolSetMainSkillGroup, ToolToggleSkillGroup,
		ToolUpdateSkillGroup, ToolAddGrantedSkill, ToolEditSkillSet, ToolToggleFlask,
		ToolEditItemSet, ToolEditConfig, ToolEditPlanner,
	} {
		if !names[want] {
			t.Errorf("missing tool %s", want)
		}
	}
}

func TestMCPToolArraySchemasHaveItems(t *testing.T) {
	var walk func(path string, v any)
	walk = func(path string, v any) {
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		if m["type"] == "array" {
			if _, ok := m["items"]; !ok {
				t.Errorf("%s is type array without items (Gemini rejects this)", path)
			}
		}
		for k, child := range m {
			walk(path+"."+k, child)
		}
	}
	for _, tool := range MCPTools() {
		name, _ := tool["name"].(string)
		walk(name, tool["inputSchema"])
	}
}

func TestMCPJSONRPCInitializeAndCall(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	initBody := h.HandleMCP([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal(initBody, &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != MCPProtocol {
		t.Fatalf("protocol=%q", initResp.Result.ProtocolVersion)
	}
	if initResp.Result.ServerInfo.Name != "exile-valuer-webpob" {
		t.Fatalf("server=%q", initResp.Result.ServerInfo.Name)
	}

	listBody := h.HandleMCP([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	listed := string(listBody)
	if !strings.Contains(listed, ToolNewBuild) || !strings.Contains(listed, ToolEditPassives) || !strings.Contains(listed, ToolRefreshBuild) {
		t.Fatalf("tools/list %s", listBody)
	}
	if !strings.Contains(listed, `"kind":"refresh"`) || !strings.Contains(listed, `"kind":"new_page"`) || !strings.Contains(listed, `"kind":"local"`) {
		t.Fatalf("tools must be separate operations, list=%s", listed)
	}

	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"webpob_new_build","arguments":{"class":"Sorceress","ascendancy":"Stormweaver","skill":"SparkPlayer"}}}`
	out := h.HandleMCP([]byte(call))
	got := string(out)
	if !strings.Contains(got, `className="Sorceress"`) && !strings.Contains(got, `"class":"Sorceress"`) {
		t.Fatalf("new_build %s", got)
	}
	if strings.Contains(got, "藏身处战神") || strings.Contains(got, "藏身處戰神") || strings.Contains(got, "Hideout Warrior") {
		t.Fatal("forbidden name in MCP output")
	}

	read := h.HandleMCP([]byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"webpob_read_build","arguments":{}}}`))
	if !strings.Contains(string(read), "Sorceress") {
		t.Fatalf("read_build %s", read)
	}

	desc := h.HandleMCP([]byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"webpob_read_description","arguments":{"query":"SparkPlayer"}}}`))
	if !strings.Contains(string(desc), "ok") {
		t.Fatalf("read_description %s", desc)
	}
}

func TestStartChatUsesMCPNewBuildTool(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	res := h.StartChat("我想做一套炸裂的bd", "")
	if !res.MCP {
		t.Fatal("chat must go through MCP")
	}
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("new BD speech must call %s (new page), tools=%v", ToolNewBuild, res.Tools)
	}
	if !strings.Contains(joined, ToolRefreshBuild) {
		t.Fatalf("model must refresh/reread the current build first, tools=%v", res.Tools)
	}
	if strings.Contains(res.Reply, "局部修改") {
		t.Fatalf("new BD must not be a modification: %s", res.Reply)
	}
}

func TestStartChatTreeComplaintUsesEditPassives(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	first := h.StartChat("帮我做个能打图的电球", "")
	if first.Skill != "SparkPlayer" {
		t.Fatalf("first %+v", first)
	}
	before := cloneSnap(h.lastSnap)
	res := h.StartChat("天赋加点有点不对", "")
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolEditPassives) {
		t.Fatalf("tree complaint must call %s, tools=%v", ToolEditPassives, res.Tools)
	}
	if strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("tree complaint must not create a new BD, tools=%v", res.Tools)
	}
	if skillSignature(h.lastSnap) != skillSignature(before) {
		t.Fatal("edit_passives must not rebuild skills")
	}
	if itemSignature(h.lastSnap) != itemSignature(before) {
		t.Fatal("edit_passives must not rebuild equipment")
	}
	if sameNodeSet(before.Nodes, h.lastSnap.Nodes) {
		t.Fatal("edit_passives must change the tree")
	}
	if !strings.Contains(joined, ToolRefreshBuild) {
		t.Fatalf("tree complaint still refreshes the current page first, tools=%v", res.Tools)
	}
}

func TestMCPRefreshDoesNotReplaceBuild(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	_ = h.StartChat("帮我做个能打图的电球", "")
	before := cloneSnap(h.lastSnap)
	if before.ClassName != "Sorceress" || !hasSkill(before, "SparkPlayer") {
		t.Fatalf("need a live BD first: %+v", before)
	}
	sess := h.ensureMCP()
	out, err := sess.Call(ToolRefreshBuild, nil)
	if err != nil {
		t.Fatal(err)
	}
	if asString(out["operation"]) != OpRefresh {
		t.Fatalf("operation=%v", out["operation"])
	}
	if asBool(out["replaced"]) {
		t.Fatal("refresh must not replace the BD")
	}
	after := sess.live()
	if after.ClassName != before.ClassName || after.Ascendancy != before.Ascendancy {
		t.Fatal("refresh must keep class")
	}
	if skillSignature(after) != skillSignature(before) {
		t.Fatal("refresh must not rebuild skills")
	}
	if itemSignature(after) != itemSignature(before) {
		t.Fatal("refresh must not rebuild equipment")
	}
	if !sameNodeSet(before.Nodes, after.Nodes) {
		t.Fatal("refresh must not rewrite the tree")
	}
}

func TestEditEquipmentSchemaExposesRarity(t *testing.T) {
	var found map[string]any
	for _, tool := range MCPTools() {
		if asString(tool["name"]) == ToolEditEquipment {
			found = tool
			break
		}
	}
	if found == nil {
		t.Fatal("missing webpob_edit_equipment")
	}
	schema, _ := found["inputSchema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	rarity, _ := props["rarity"].(map[string]any)
	if rarity == nil {
		t.Fatalf("rarity must be in the equipment schema, got %#v", props)
	}
	if asString(rarity["type"]) != "string" {
		t.Fatalf("rarity type=%v", rarity["type"])
	}
	enum, _ := rarity["enum"].([]any)
	got := strings.Join(func() []string {
		out := make([]string, 0, len(enum))
		for _, v := range enum {
			out = append(out, fmt.Sprint(v))
		}
		return out
	}(), ",")
	for _, want := range []string{"NORMAL", "MAGIC", "RARE", "UNIQUE"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rarity enum missing %s, got %v", want, enum)
		}
	}
	if strings.TrimSpace(asString(rarity["description"])) == "" {
		t.Fatal("rarity must have a description")
	}
	jewelFound := false
	for _, tool := range MCPTools() {
		if asString(tool["name"]) != ToolSocketJewel {
			continue
		}
		jewelFound = true
		js, _ := tool["inputSchema"].(map[string]any)
		jp, _ := js["properties"].(map[string]any)
		base, _ := jp["base"].(map[string]any)
		if base == nil || !strings.Contains(asString(base["description"]), "Ruby") {
			t.Fatalf("socket_jewel base must describe catalog jewel names, got %#v", base)
		}
		jenum, _ := base["enum"].([]any)
		joined := fmt.Sprint(jenum)
		if !strings.Contains(joined, "Ruby") || strings.Contains(joined, "Ruby Jewel") {
			t.Fatalf("socket_jewel enum must use Ruby not Ruby Jewel, got %v", jenum)
		}
	}
	if !jewelFound {
		t.Fatal("missing webpob_socket_jewel")
	}
}

func TestMCPOperationsAreSeparateBrowserActions(t *testing.T) {
	byName := map[string]string{}
	for _, tool := range MCPTools() {
		n, _ := tool["name"].(string)
		k, _ := tool["kind"].(string)
		byName[n] = k
		desc := asString(tool["description"])
		if k == "" {
			t.Errorf("%s missing kind", n)
		}
		if strings.TrimSpace(desc) == "" {
			t.Errorf("%s missing description", n)
		}
	}
	if byName[ToolNewBuild] != OpNewPage {
		t.Fatalf("new build must be a new page, got %q", byName[ToolNewBuild])
	}
	if byName[ToolRefreshBuild] != OpRefresh || byName[ToolReadBuild] != OpRefresh {
		t.Fatal("refresh/read must be refresh, not new_page")
	}
	if byName[ToolEditPassives] != OpLocal {
		t.Fatalf("tree edit must be local, got %q", byName[ToolEditPassives])
	}
	if byName[ToolNewBuild] == byName[ToolEditPassives] {
		t.Fatal("new page and local tree edit must be different operations")
	}
}

func TestMCPEditSkillKeepsClassAndTree(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
	h.useExploreModel()
	_ = h.StartChat("帮我做个能打图的电球", "")
	before := cloneSnap(h.lastSnap)
	sess := h.ensureMCP()
	sess.setSnap(before)
	out, err := sess.Call(ToolEditSkill, map[string]any{"skill": "LightningConduitPlayer"})
	if err != nil {
		t.Fatal(err)
	}
	if asString(out["part"]) != string(partSkill) {
		t.Fatalf("part=%v", out["part"])
	}
	after := sess.live()
	if after.ClassName != before.ClassName {
		t.Fatal("skill edit must keep class")
	}
	if !sameNodeSet(before.Nodes, after.Nodes) {
		t.Fatal("skill edit must keep the tree")
	}
	if mainSkillID(after) != "LightningConduitPlayer" {
		t.Fatalf("main=%s", mainSkillID(after))
	}
	if hasSkill(after, "SparkPlayer") {
		t.Fatal("must replace 電球")
	}
}

func TestBlueprintAndRouteSchemasDeclareRequiredFields(t *testing.T) {
	has := func(raw any, want string) bool {
		switch t := raw.(type) {
		case []any:
			for _, x := range t {
				if asString(x) == want {
					return true
				}
			}
		case []string:
			for _, x := range t {
				if x == want {
					return true
				}
			}
		}
		return false
	}
	for _, tool := range MCPTools() {
		name, _ := tool["name"].(string)
		schema, _ := tool["inputSchema"].(map[string]any)
		switch name {
		case ToolSetBlueprint:
			props, _ := schema["properties"].(map[string]any)
			for _, k := range []string{"explanation", "unusedInteraction", "chosenVsSamples", "comparedDirections", "damage_delivery", "clear", "boss", "defense", "sustain", "spirit"} {
				if _, ok := props[k]; !ok {
					t.Errorf("blueprint schema missing %s", k)
				}
			}
			if !has(schema["required"], "explanation") || !has(schema["required"], "comparedDirections") {
				t.Fatalf("blueprint required=%v", schema["required"])
			}
		case ToolSetRoute:
			if !has(schema["required"], "stages") {
				t.Fatalf("route required=%v", schema["required"])
			}
		}
	}
}
