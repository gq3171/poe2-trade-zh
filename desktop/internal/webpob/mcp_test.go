package webpob

import (
	"encoding/json"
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
		ToolReadBuild, ToolNewBuild, ToolEditPassives, ToolEditSkill,
		ToolEditSupport, ToolEditEquipment, ToolEditClass, ToolReadDesc,
		ToolJudgePair, ToolCalc,
	} {
		if !names[want] {
			t.Errorf("missing tool %s", want)
		}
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
	if !strings.Contains(string(listBody), ToolNewBuild) || !strings.Contains(string(listBody), ToolEditPassives) {
		t.Fatalf("tools/list %s", listBody)
	}

	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"webpob_new_build","arguments":{"request":"我想做一套炸裂的bd"}}}`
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
	h := NewHub()
	res := h.StartChat("我想做一套炸裂的bd", "")
	if !res.MCP {
		t.Fatal("chat must go through MCP")
	}
	joined := strings.Join(res.Tools, ",")
	if !strings.Contains(joined, ToolNewBuild) {
		t.Fatalf("new BD speech must call %s, tools=%v", ToolNewBuild, res.Tools)
	}
	if !strings.Contains(joined, ToolReadBuild) {
		t.Fatalf("model must read the build, tools=%v", res.Tools)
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
}

func TestMCPEditSkillKeepsClassAndTree(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load: %v", err)
	}
	h := NewHub()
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
