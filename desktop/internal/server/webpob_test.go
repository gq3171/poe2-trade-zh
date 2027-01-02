package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
	"poe2-price-checker/internal/config"
	"poe2-price-checker/internal/trade"
	"poe2-price-checker/internal/webpob"
)

func TestWebPoBStaticIsLocalAndNotPublicSite(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Get(srv.URL() + "/webpob/?lang=zh-TW")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webpob/ status %d", resp.StatusCode)
	}
	html := string(body)
	if !strings.Contains(html, "流亡估價師") {
		t.Fatal("local window must brand 流亡估價師")
	}
	if !strings.Contains(html, "/webpob/assets/") {
		t.Fatal("index must load assets from /webpob/, not the public site")
	}
	if strings.Contains(html, "https://webpob.pages.dev") {
		t.Fatal("local index must not point at the public WebPoB site")
	}
	if strings.Contains(html, "流放之路") {
		t.Fatal("local splash must not use 流放之路")
	}
	if !strings.Contains(html, "流亡估價師 · 本機配裝視窗") {
		t.Fatal("local splash must brand 流亡估價師")
	}
	if !strings.Contains(html, "/webpob/exile-valuer-chat.js") {
		t.Fatal("local window must load the side-panel chat dock")
	}
	for _, bad := range []string{"藏身处战神", "藏身處戰神", "Hideout Warrior"} {
		if strings.Contains(html, bad) {
			t.Errorf("forbidden name %q", bad)
		}
	}

	man, err := http.Get(srv.URL() + "/webpob/data/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(man.Body)
	man.Body.Close()
	if man.StatusCode != http.StatusOK {
		t.Fatalf("GET manifest status %d", man.StatusCode)
	}
	if !strings.Contains(string(raw), `"poe2"`) || !strings.Contains(string(raw), "poe2-tree-1_0.json") {
		t.Fatal("embedded manifest must include PoE2 1.0 tree data")
	}
}

func TestWebPoBDataRequestedAtSlashData(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for _, path := range []string{"/data/manifest.json", "/data/poe2-tree-1_0.json", "/webpob/data/manifest.json"} {
		resp, err := http.Get(srv.URL() + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status %d body %s", path, resp.StatusCode, body[:min(len(body), 200)])
		}
		if strings.Contains(string(body), "webpob.pages.dev") {
			t.Errorf("%s must not depend on the public site", path)
		}
	}
	mod, err := http.Get(srv.URL() + "/webpob/MODIFICATIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(mod.Body)
	mod.Body.Close()
	if mod.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Apache-2.0") {
		t.Fatalf("GET /webpob/MODIFICATIONS.md status %d", mod.StatusCode)
	}
}

func TestWebPoBDemoPushesSequentialAgentSteps(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var mu sync.Mutex
	var actions []string
	srv.SetWindowHandler(func(action, rawURL string) {
		mu.Lock()
		actions = append(actions, action)
		mu.Unlock()
	})

	resp, err := http.Post(srv.URL()+"/api/webpob/demo", "application/json", strings.NewReader(`{"delayMs":5}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("demo status %d body %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"demo":true`) || strings.Contains(string(body), `"agent":true`) {
		t.Fatalf("demo must not claim to be the Agent: %s", body)
	}
	if !strings.Contains(string(body), "固定示範腳本") || !strings.Contains(string(body), "不是 Agent") {
		t.Fatalf("demo response missing script label: %s", body)
	}

	deadline := time.Now().Add(2 * time.Second)
	var pending struct {
		OK       bool `json:"ok"`
		Commands []struct {
			Seq     int    `json:"seq"`
			Kind    string `json:"kind"`
			TitleTW string `json:"titleTw"`
			XML     string `json:"xml"`
			Tab     string `json:"tab"`
		} `json:"commands"`
	}
	for {
		pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(pr.Body).Decode(&pending)
		pr.Body.Close()
		if len(pending.Commands) == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pending commands=%d want 7", len(pending.Commands))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pending.Commands[0].Kind != "import_xml" || !strings.Contains(pending.Commands[0].XML, `className="Witch"`) {
		t.Fatalf("first command %+v", pending.Commands[0])
	}
	if !strings.Contains(pending.Commands[0].XML, `skillId="FlameWallPlayer"`) {
		t.Fatalf("early steps must not rely on default Spark: %s", pending.Commands[0].XML)
	}
	if strings.Contains(pending.Commands[0].XML, `skillId="SparkPlayer"`) {
		t.Fatal("step 1 must not already include Spark")
	}
	spark := pending.Commands[4]
	if spark.Tab != "skills" || !strings.Contains(spark.XML, `skillId="SparkPlayer"`) {
		t.Fatalf("step 5 must add Spark: %+v", spark)
	}
	last := pending.Commands[6]
	if last.Tab != "items" || !strings.Contains(last.XML, `skillId="SparkPlayer"`) || !strings.Contains(last.XML, `name="Weapon 1"`) {
		t.Fatalf("last command %+v", last)
	}

	ack, err := http.Post(srv.URL()+"/api/webpob/ack", "application/json", strings.NewReader(`{"seq":3}`))
	if err != nil {
		t.Fatal(err)
	}
	ack.Body.Close()
	st, err := http.Get(srv.URL() + "/api/webpob/session")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(st.Body)
	st.Body.Close()
	if !strings.Contains(string(raw), `"appliedSeq":3`) {
		t.Fatalf("session after ack: %s", raw)
	}

	prMid, err := http.Get(srv.URL() + "/api/webpob/pending?after=3")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(prMid.Body).Decode(&pending)
	prMid.Body.Close()
	if len(pending.Commands) == 0 || pending.Commands[0].Seq != 4 {
		t.Fatalf("omitting generation must not reset mid-run, got %+v", pending.Commands)
	}

	mu.Lock()
	joined := strings.Join(actions, ",")
	mu.Unlock()
	if !strings.Contains(joined, "open-webpob") {
		t.Fatalf("demo should open the local window, got %s", joined)
	}

	// Second run: window still remembers after=7 in sessionStorage.
	resp, err = http.Post(srv.URL()+"/api/webpob/demo", "application/json", strings.NewReader(`{"delayMs":5}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=7&generation=1")
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewDecoder(pr.Body).Decode(&pending)
	pr.Body.Close()
	if len(pending.Commands) == 0 {
		t.Fatal("second demo run must replay from step 1 even if after=7")
	}
	if pending.Commands[0].Seq != 1 {
		t.Fatalf("second run first seq=%d", pending.Commands[0].Seq)
	}
}

func TestWebPoBAgentChoosesFromGoal(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Post(srv.URL()+"/api/webpob/agent", "application/json", strings.NewReader(`{"delayMs":5,"goalTw":"女術者 風暴編織者 電球"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("agent status %d body %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"agent":true`) || strings.Contains(string(body), `"demo":true`) {
		t.Fatalf("agent response must not be labeled as the demo: %s", body)
	}
	if !strings.Contains(string(body), `"legacyRecipe":true`) {
		t.Fatalf("legacy /agent must be tagged legacyRecipe: %s", body)
	}
	if !strings.Contains(string(body), "固定舊版") && !strings.Contains(string(body), "不是聊天配裝") {
		t.Fatalf("legacy /agent must say it is not the chat agent: %s", body)
	}

	deadline := time.Now().Add(2 * time.Second)
	var pending struct {
		OK       bool `json:"ok"`
		Commands []struct {
			Seq     int    `json:"seq"`
			TitleTW string `json:"titleTw"`
			XML     string `json:"xml"`
			Source  string `json:"source"`
		} `json:"commands"`
	}
	for {
		pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(pr.Body).Decode(&pending)
		pr.Body.Close()
		if len(pending.Commands) >= 6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("agent commands=%d", len(pending.Commands))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pending.Commands[0].Source != "agent" || pending.Commands[0].TitleTW != "讀取目前配裝" {
		t.Fatalf("first agent step %+v", pending.Commands[0])
	}
	if !strings.Contains(pending.Commands[0].XML, `skillId="FlameWallPlayer"`) {
		t.Fatal("agent start must not already be Spark")
	}
	sawSpark := false
	for _, c := range pending.Commands {
		if c.TitleTW == "主技能：電球" {
			sawSpark = true
			if !strings.Contains(c.XML, `skillId="SparkPlayer"`) {
				t.Fatal("agent Spark step missing SparkPlayer")
			}
		}
	}
	if !sawSpark {
		t.Fatal("agent path never chose 電球")
	}
}

func TestWebPoBCalcEndpoint(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Post(srv.URL()+"/api/webpob/agent", "application/json", strings.NewReader(`{"delayMs":3600000,"goalTw":"女術者 風暴編織者 電球"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("agent status %d", resp.StatusCode)
	}
	gen := srv.WebPoB.Generation()
	calc, err := http.Post(srv.URL()+"/api/webpob/calc", "application/json", strings.NewReader(fmt.Sprintf(`{"seq":1,"generation":%d,"available":true,"dps":12.5}`, gen)))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(calc.Body)
	calc.Body.Close()
	if calc.StatusCode != http.StatusOK {
		t.Fatalf("calc status %d body %s", calc.StatusCode, body)
	}
	if !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("calc body %s", body)
	}
	st := srv.WebPoB.Status()
	if live, _ := st["calcLive"].(bool); !live {
		t.Fatalf("session must mark a live calc as connected: %#v", st)
	}
}

func TestBareWebPoBVisitBootstrapsPoE2(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	resp, err := http.Get(srv.URL() + "/webpob/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webpob/ %d", resp.StatusCode)
	}
	pending, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(pending.Body)
	pending.Body.Close()
	got := string(raw)
	if !strings.Contains(got, "PathOfBuilding2") || !strings.Contains(got, "treeVersion") || !strings.Contains(got, "FlameWallPlayer") {
		t.Fatalf("bare /webpob/ visit must bootstrap a PoE2 build, got %s", got)
	}
}

func TestWebPoBAgentHonorsDistinctGoals(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	type cmd struct {
		Seq     int    `json:"seq"`
		TitleTW string `json:"titleTw"`
		XML     string `json:"xml"`
	}
	waitAll := func() []cmd {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		var pending struct {
			Commands []cmd `json:"commands"`
		}
		for {
			pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
			if err != nil {
				t.Fatal(err)
			}
			_ = json.NewDecoder(pr.Body).Decode(&pending)
			pr.Body.Close()
			if len(pending.Commands) >= 6 {
				return pending.Commands
			}
			if time.Now().After(deadline) {
				t.Fatalf("commands=%d", len(pending.Commands))
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	post := func(goal string) []cmd {
		t.Helper()
		resp, err := http.Post(srv.URL()+"/api/webpob/agent", "application/json", strings.NewReader(`{"delayMs":5,"goalTw":`+jsonQuote(goal)+`}`))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("agent %s: %d %s", goal, resp.StatusCode, body)
		}
		return waitAll()
	}

	empty := post("")
	lastEmpty := empty[len(empty)-1]
	if !strings.Contains(lastEmpty.XML, `className="Sorceress"`) || !strings.Contains(lastEmpty.XML, `skillId="SparkPlayer"`) {
		t.Fatalf("empty goal last %s xml %s", lastEmpty.TitleTW, lastEmpty.XML)
	}

	monk := post("僧侶")
	last := monk[len(monk)-1]
	if !strings.Contains(last.XML, `className="Monk"`) || !strings.Contains(last.XML, `ascendClassName="Invoker"`) || !strings.Contains(last.XML, `skillId="IceStrikePlayer"`) {
		t.Fatalf("僧侶 last %+v xml %s", last.TitleTW, last.XML)
	}
	if strings.Contains(last.XML, `className="Sorceress"`) || strings.Contains(last.XML, "SparkPlayer") {
		t.Fatal("僧侶 must not end as 女術者／電球")
	}

	merc := post("傭兵")
	last = merc[len(merc)-1]
	if !strings.Contains(last.XML, `className="Mercenary"`) || !strings.Contains(last.XML, `ascendClassName="Witchhunter"`) || !strings.Contains(last.XML, `skillId="ExplosiveShotPlayer"`) {
		t.Fatalf("傭兵 last %s xml %s", last.TitleTW, last.XML)
	}
	if strings.Contains(last.XML, `className="Sorceress"`) || strings.Contains(last.XML, "SparkPlayer") {
		t.Fatal("傭兵 must not end as 女術者／電球")
	}

	witch := post("女巫")
	last = witch[len(witch)-1]
	if !strings.Contains(last.XML, `className="Witch"`) || !strings.Contains(last.XML, `ascendClassName="Infernalist"`) || !strings.Contains(last.XML, `skillId="EssenceDrainPlayer"`) {
		t.Fatalf("女巫 last %s xml %s", last.TitleTW, last.XML)
	}
	if strings.Contains(last.XML, `className="Sorceress"`) || strings.Contains(last.XML, "Stormweaver") {
		t.Fatal("女巫 must stay 女巫, not 女術者／風暴編織者")
	}
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestWebPoBChatBuildsFromConversation(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var mu sync.Mutex
	gotAction := ""
	srv.SetWindowHandler(func(action, rawURL string) {
		mu.Lock()
		gotAction = action
		mu.Unlock()
	})

	resp, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"帮我做个能打图的电球"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat status %d body %s", resp.StatusCode, body)
	}
	got := string(body)
	if !strings.Contains(got, `"agent":true`) || strings.Contains(got, `"demo":true`) {
		t.Fatalf("chat must be the Agent: %s", got)
	}
	if !strings.Contains(got, `"mcp":true`) {
		t.Fatalf("chat must use MCP tools: %s", got)
	}
	if !strings.Contains(got, `"needsAi":true`) || strings.Contains(got, `"model":true`) {
		t.Fatalf("without AI chat must not pretend to have a model: %s", got)
	}
	if !strings.Contains(got, "這個功能需要 AI 支援。請先在設定中配置 AI。") {
		t.Fatalf("without AI must tell the user this feature needs AI support: %s", got)
	}
	for _, bad := range []string{"已经做好", "我認為", "我认为", "女術者", "電球", "多轮摸索", "本机规则", "AI 未配置"} {
		if strings.Contains(got, bad) {
			t.Fatalf("must not substitute a recipe or canned judgment %q: %s", bad, got)
		}
	}
	if strings.Contains(got, "请选择") || strings.Contains(got, "方案一") {
		t.Fatal("chat must not ask the user to compare options")
	}
	mu.Lock()
	action := gotAction
	mu.Unlock()
	if action != "open-webpob" {
		t.Fatalf("window action=%q", action)
	}

	readPending := func() (title, xml string, n int) {
		t.Helper()
		pr, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
		if err != nil {
			t.Fatal(err)
		}
		defer pr.Body.Close()
		var pending struct {
			Commands []struct {
				Seq     int    `json:"seq"`
				TitleTW string `json:"titleTw"`
				XML     string `json:"xml"`
			} `json:"commands"`
		}
		if err := json.NewDecoder(pr.Body).Decode(&pending); err != nil {
			t.Fatal(err)
		}
		if len(pending.Commands) == 0 {
			return "", "", 0
		}
		return pending.Commands[0].TitleTW, pending.Commands[0].XML, len(pending.Commands)
	}

	_, _, n := readPending()
	if n != 0 {
		t.Fatalf("without AI must not push a recipe build, n=%d", n)
	}

	resp2, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"改成僧侣"}`))
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("follow-up %d %s", resp2.StatusCode, body2)
	}
	if !strings.Contains(string(body2), "這個功能需要 AI 支援。請先在設定中配置 AI。") {
		t.Fatalf("follow-up without AI must still ask for AI support: %s", body2)
	}
	_, _, n2 := readPending()
	if n2 != 0 {
		t.Fatalf("follow-up without AI must not write XML, n=%d", n2)
	}

	empty, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"  "}`))
	if err != nil {
		t.Fatal(err)
	}
	eb, _ := io.ReadAll(empty.Body)
	empty.Body.Close()
	if empty.StatusCode != http.StatusBadRequest || !strings.Contains(string(eb), "請先說你想玩的配裝") {
		t.Fatalf("empty chat %d %s", empty.StatusCode, eb)
	}
}

func TestWebPoBChatUsesAIToolLoopWhenConfigured(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	var n int
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, hasTools := body["tools"]
		if n == 1 && !hasTools {
			t.Error("first model turn must include the MCP tool list")
		}
		msg := map[string]any{"role": "assistant", "content": ""}
		switch n {
		case 1:
			msg["tool_calls"] = []map[string]any{{
				"id": "call_refresh", "type": "function",
				"function": map[string]any{"name": "webpob_refresh_build", "arguments": "{}"},
			}}
		case 2:
			msg["tool_calls"] = []map[string]any{{
				"id": "call_new", "type": "function",
				"function": map[string]any{"name": "webpob_new_build", "arguments": `{"class":"Monk","ascendancy":"Invoker","skill":"IceStrikePlayer"}`},
			}}
		default:
			msg["content"] = "我认为该新开一套炸裂的 BD。原因是你要一套新的。我调用了新建页面。"
			delete(msg, "tool_calls")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "mock-chat",
			"choices": []map[string]any{{"message": msg}},
		})
	}))
	defer llm.Close()

	cfg := config.Default()
	cfg.AIProvider = "custom"
	cfg.AIBaseURL = llm.URL + "/v1"
	cfg.AIAPIKey = "k"
	cfg.AIModel = "mock-chat"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.WebPoB.UseHonestWindow()

	resp, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"我想做一套炸裂的bd"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	got := string(body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d %s", resp.StatusCode, got)
	}
	if !strings.Contains(got, `"model":true`) || strings.Contains(got, `"needsAi":true`) {
		t.Fatalf("must use the model: %s", got)
	}
	if strings.Contains(got, "這個功能需要 AI 支援") || strings.Contains(got, "AI 未配置") {
		t.Fatalf("configured AI must not use the no-key message: %s", got)
	}
	if !strings.Contains(got, "我认为该新开") {
		t.Fatalf("reply must be the model's words: %s", got)
	}
	if !strings.Contains(got, "webpob_new_build") {
		t.Fatalf("model must call new_build: %s", got)
	}
	if !strings.Contains(got, `"class":"Monk"`) || strings.Contains(got, `"class":"Sorceress"`) {
		t.Fatalf("snapshot must follow the model's Monk choice, not GoalFromChat 女術者: %s", got)
	}
	if n < 2 {
		t.Fatalf("model loop must run multiple turns, n=%d", n)
	}
}

func TestWebPoBChatWaitsForWindowApplyFailure(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	var n int
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		msg := map[string]any{"role": "assistant", "content": ""}
		switch n {
		case 1:
			msg["tool_calls"] = []map[string]any{{
				"id": "call_new", "type": "function",
				"function": map[string]any{"name": "webpob_new_build", "arguments": `{"class":"Monk","ascendancy":"Invoker","skill":"IceStrikePlayer"}`},
			}}
		case 2:
			msg["content"] = "我已經做好僧侶配裝，視窗已更新。"
		default:
			msg["content"] = "本機視窗沒有套用這次配裝，不能當成已改好。"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "mock-chat",
			"choices": []map[string]any{{"message": msg}},
		})
	}))
	defer llm.Close()
	cfg := config.Default()
	cfg.AIProvider = "custom"
	cfg.AIBaseURL = llm.URL + "/v1"
	cfg.AIAPIKey = "k"
	cfg.AIModel = "mock-chat"
	if err := config.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.WebPoB.SetWindowApply(func(webpob.Command) webpob.ApplyReport {
		return webpob.ApplyReport{OK: false, Error: "replaceBuild rejected"}
	})

	resp, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"我想做一套炸裂的bd"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	got := string(body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d %s", resp.StatusCode, got)
	}
	if strings.Contains(got, `"done":true`) {
		t.Fatalf("failed window apply must not be done: %s", got)
	}
	if strings.Contains(got, "模型沒有說出判斷") {
		t.Fatalf("must not substitute the canned fallback: %s", got)
	}
	if !strings.Contains(got, "我已經做好僧侶配裝") && !strings.Contains(got, "本機視窗沒有套用") {
		t.Fatalf("failed apply keeps the model's own speech, got %s", got)
	}
}

func TestWebPoBMCPJSONRPC(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	listed, err := http.Get(srv.URL() + "/api/webpob/mcp")
	if err != nil {
		t.Fatal(err)
	}
	lb, _ := io.ReadAll(listed.Body)
	listed.Body.Close()
	if listed.StatusCode != http.StatusOK || !strings.Contains(string(lb), "webpob_new_build") || !strings.Contains(string(lb), "webpob_edit_passives") || !strings.Contains(string(lb), "webpob_refresh_build") {
		t.Fatalf("GET mcp %d %s", listed.StatusCode, lb)
	}

	resp, err := http.Post(srv.URL()+"/api/webpob/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"protocolVersion":"2024-11-05"`) {
		t.Fatalf("initialize %d %s", resp.StatusCode, body)
	}

	call, err := http.Post(srv.URL()+"/api/webpob/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"webpob_read_build","arguments":{}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cb, _ := io.ReadAll(call.Body)
	call.Body.Close()
	if call.StatusCode != http.StatusOK || !strings.Contains(string(cb), `"jsonrpc":"2.0"`) {
		t.Fatalf("tools/call %d %s", call.StatusCode, cb)
	}
	if strings.Contains(string(cb), "webpob.pages.dev") {
		t.Fatal("MCP must stay on local WebPoB")
	}
}

func TestWebPoBOpenWindowAction(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	got := ""
	srv.SetWindowHandler(func(action, rawURL string) { got = action })
	resp, err := http.Post(srv.URL()+"/api/window/open-webpob", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || got != "open-webpob" {
		t.Fatalf("status=%d action=%q", resp.StatusCode, got)
	}
	pending, err := http.Get(srv.URL() + "/api/webpob/pending?after=0")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(pending.Body)
	pending.Body.Close()
	if !strings.Contains(string(raw), "Witch") || !strings.Contains(string(raw), "PathOfBuilding2") {
		t.Fatalf("opening the window should bootstrap a PoE2 build: %s", raw)
	}
}

func TestWebPoBLicenseFilesAndHostPatch(t *testing.T) {
	root := filepath.Join("..", "..", "third_party", "webpob")
	for _, name := range []string{"LICENSE", "NOTICE", "MODIFICATIONS.md", "UPSTREAM.txt"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		text := string(b)
		if name == "LICENSE" && !strings.Contains(text, "Apache License") {
			t.Fatal("LICENSE is not Apache-2.0")
		}
		if name == "NOTICE" && !strings.Contains(text, "Grinding Gear Games") {
			t.Fatal("NOTICE must keep the GGG artwork disclaimer")
		}
		if name == "UPSTREAM.txt" && !strings.Contains(text, "45297c737e818e2656eec591aef648788a1991ef") {
			t.Fatal("UPSTREAM.txt must pin the WebPoB commit")
		}
	}
	host, err := os.ReadFile(filepath.Join(root, "patches", "apps", "web", "src", "host", "exileValuerHost.ts"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(host)
	for _, want := range []string{"/api/webpob/pending", "/api/webpob/calc", "/api/webpob/apply-result", "replaceBuild", "importBuildInWorker", "流亡估價師", "zh-TW", "exileValuerGeneration", "generation=", "generation: readGeneration()", "switchGame", "exile-valuer-detail", "detailTw", "calcReady", "exileValuerWaitForCalc", "exileValuerReportCalc", "exileValuerExportStore", "exileValuerReportApply", "exileValuerRefreshBanner", "treeSpecs", "activeFlaskSlots", "/webpob/exile-valuer-chat.js", "exile-valuer-workspace", "text-overflow:ellipsis", "展開", "flex:0 0 auto", "#app", "h-screen", "min-h-screen", "100dvh", "height:100%", "min-height:0", "speed: calc.speed", "cooldown: calc.cooldown", "projectiles: calc.projectiles"} {
		if !strings.Contains(src, want) {
			t.Errorf("host patch missing %q", want)
		}
	}
	for _, want := range []string{"hitChance: calc.hitChance", "spirit: calc.spirit", "spiritUnreserved: calc.spiritUnreserved", "str: calc.str", "dex: calc.dex", "int: calc.int", "fireResOverCap: calc.fireResOverCap", "coldResOverCap: calc.coldResOverCap", "lightningResOverCap: calc.lightningResOverCap"} {
		if !strings.Contains(src, want) {
			t.Errorf("host patch missing %q", want)
		}
	}
	if strings.Contains(src, "async function waitForCalc") || strings.Contains(src, "async function reportCalc") {
		t.Error("host calc helpers must be uniquely named const arrows, not async function waitForCalc/reportCalc")
	}
	if strings.Contains(src, "location.href") && strings.Contains(src, "webpob.pages.dev") {
		t.Error("host patch must not navigate to the public site")
	}
	if strings.Contains(src, "position:fixed") {
		t.Error("host chrome must sit in document flow, not position:fixed over WebPoB")
	}
	if strings.Contains(src, "max-height:7.2em") || strings.Contains(src, "paddingTop = '82px'") {
		t.Error("host chrome must not grow over the WebPoB toolbar with a tall detail pane")
	}
	matches, err := filepath.Glob(filepath.Join("..", "..", "web", "webpob", "app", "assets", "index-*.js"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("embedded WebPoB index bundle missing: %v %v", matches, err)
	}
	bundle, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	js := string(bundle)
	for _, want := range []string{"/api/webpob/pending", "/api/webpob/calc", "/api/webpob/apply-result", "__exileValuerWebPoB", "replaceBuild", "流亡估價師", "exileValuerGeneration", "generation=", `JSON.stringify({seq:e,generation:`, "switchGame(\"poe2\")", "exile-valuer-detail", "calcReady", "available:", "dps:", "exileValuerExportStore", "exileValuerReportApply", "exileValuerRefreshBanner", "treeSpecs:s.map", "activeFlaskSlots:o.activeFlaskSlots", "exile-valuer-detail-toggle", "max-height:1.5em", "text-overflow:ellipsis", "exile-valuer-viewport-fit", "#app", "h-screen", "100dvh", "height:100%!important", "min-height:0", "speed:t.speed", "cooldown:t.cooldown", "projectiles:t.projectiles", "hitChance:t.hitChance", "spirit:t.spirit", "spiritUnreserved:t.spiritUnreserved", "str:t.str", "dex:t.dex", "int:t.int", "fireResOverCap:t.fireResOverCap", "coldResOverCap:t.coldResOverCap", "lightningResOverCap:t.lightningResOverCap"} {
		if !strings.Contains(js, want) {
			t.Errorf("embedded WebPoB bundle missing host bridge %q", want)
		}
	}
	if strings.Contains(js, `"position:fixed","top:0"`) || strings.Contains(js, "max-height:7.2em") {
		t.Error("embedded chrome must not float over WebPoB with a tall detail pane")
	}
	if strings.Contains(js, `CU=[{id:"tree"`) && strings.Contains(js, "async function CU(") {
		t.Error("embedded bundle redeclares CU (nav tabs vs waitForCalc); splash never leaves")
	}
	if strings.Contains(js, "kU=ai(") && strings.Contains(js, "async function kU(") {
		t.Error("embedded bundle redeclares kU (NotesTab vs reportCalc); splash never leaves")
	}
	if _, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command("node", "--experimental-vm-modules", "--input-type=module", "-e",
			`import vm from 'node:vm'; import fs from 'node:fs';
const src = fs.readFileSync(process.argv[1], 'utf8');
try { new vm.SourceTextModule(src, { identifier: process.argv[1] }); }
catch (e) { console.error(e && e.message ? e.message : e); process.exit(1); }`,
			"--", matches[0])
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("shipped index bundle failed to parse: %v\n%s", err, out)
		}
	}
	if strings.Contains(js, "location.href") && strings.Contains(js, "webpob.pages.dev") {
		t.Error("embedded bundle must not navigate to the public site")
	}
	mod, err := os.ReadFile(filepath.Join("..", "..", "web", "webpob", "app", "MODIFICATIONS.md"))
	if err != nil {
		t.Fatalf("embedded MODIFICATIONS.md: %v", err)
	}
	if !strings.Contains(string(mod), "Apache-2.0") {
		t.Fatal("embedded MODIFICATIONS.md must record the WebPoB license")
	}
	nsi, err := os.ReadFile(filepath.Join("..", "..", "installer", "exile_appraiser.nsi"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nsi), `File "..\third_party\webpob\MODIFICATIONS.md"`) {
		t.Fatal("installer must distribute MODIFICATIONS.md")
	}
}

func TestWebPoBBundleParsesAndReplacesBootSplash(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	if findChrome() == "" {
		t.Skip("chrome not on PATH")
	}

	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "tests", "verify_webpob_boot.mjs")
	shot := filepath.Join(t.TempDir(), "webpob_boot.png")
	if _, err := os.Stat("/opt/cursor/artifacts"); err == nil {
		shot = filepath.Join("/opt/cursor/artifacts", "webpob_boot.png")
	}
	cmd := exec.Command("node", "--experimental-vm-modules", script, srv.URL(), shot)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_webpob_boot.mjs: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "PARSE_OK") {
		t.Fatal("boot check must parse the shipped bundle")
	}
	if !strings.Contains(string(out), "PASS webpob boot splash replaced") {
		t.Fatal("boot splash was not replaced")
	}
}

func TestWebPoBLiveCalculatorReportsLife(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("node is required to drive the live WebPoB calculator check")
	}
	if findChrome() == "" {
		t.Fatal("chrome is required for the live WebPoB calculator check")
	}

	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "tests", "verify_webpob_calc.mjs")
	cmd := exec.Command("node", script, srv.URL())
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatalf("verify_webpob_calc.mjs: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "PASS webpob live calc") {
		t.Fatal("live calculator must report available=true with life>0")
	}
}

func TestOverlayMentionsLocalWebPoBWindow(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("..", "..", "web", "assets", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	for _, want := range []string{"/api/webpob/open", "/api/webpob/demo", "/api/webpob/chat", "開啟本機配裝視窗", "固定示範腳本", "不是 Agent", "webpob-chat-input", "webpob-import", "發送", "研究大師", "指哪打哪", "炸裂的bd", "這個功能需要 AI 支援", "webpob-chat-live", "chatRunning", "chatStatusTw"} {
		if !strings.Contains(src, want) {
			t.Errorf("app.js missing %q", want)
		}
	}
	for _, bad := range []string{"webpob_new_build", "webpob_edit_passives", "webpob_edit_active", "webpob_import_build", "webpob_socket_jewel", "webpob_edit_config", "webpob_undo", "/api/webpob/mcp", "tool_choice"} {
		if strings.Contains(src, bad) {
			t.Errorf("player chat UI must not dump MCP internals %q", bad)
		}
	}
	if strings.Contains(src, "webpob-goal") {
		t.Error("overlay must use chat, not a goal field")
	}
	if strings.Contains(src, "讓 Agent 配裝") || strings.Contains(src, "让 Agent 配装") {
		t.Error("overlay must not ask the user to fill a goal then watch Agent steps")
	}
	if strings.Contains(src, "讓 Agent 逐步配裝") {
		t.Error("demo must not be labeled as the Agent")
	}
	if strings.Contains(src, "goalTw: '女術者 風暴編織者 電球'") {
		t.Error("overlay must not hardcode the 女術者 goal; the user types it")
	}
	win, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	wsrc := string(win)
	for _, want := range []string{"openWebPoBWindow", "/webpob/?lang=zh-TW", "kickWebPoBHost", "本機配裝視窗"} {
		if !strings.Contains(wsrc, want) {
			t.Errorf("app_windows.go missing %q", want)
		}
	}
	if strings.Contains(wsrc, "https://webpob.pages.dev") {
		t.Error("Windows host must not open the public WebPoB website")
	}
	if strings.Contains(wsrc, "本機配裝視窗（WebPoB）") {
		t.Error("tray must not present the app as WebPoB")
	}
}

func TestWebPoBSidePanelChatAssets(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	resp, err := http.Get(srv.URL() + "/webpob/exile-valuer-chat.js")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webpob/exile-valuer-chat.js %d", resp.StatusCode)
	}
	src := string(body)
	for _, want := range []string{
		"BD 研究大師 · 聊天配裝",
		"exile-valuer-chat-dock",
		"exile-valuer-chat-live",
		"/api/webpob/chat",
		"/api/webpob/session",
		"發送",
		"chatStatusTw",
		"exile-valuer-workspace",
		"exile-valuer-shell",
		"展開",
		"text-overflow:ellipsis",
		"#app",
		"h-screen",
		"min-h-screen",
		"100dvh",
		"height:100%",
		"min-height:0",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("side-panel chat missing %q", want)
		}
	}
	for _, bad := range []string{"webpob_new_build", "webpob_edit_passives", "webpob_read_description", "藏身处战神", "藏身處戰神", "Hideout Warrior", "top:82px", "max-height:7.2em"} {
		if strings.Contains(src, bad) {
			t.Errorf("side-panel chat leaked %q", bad)
		}
	}
	if strings.Contains(src, "position:fixed") {
		t.Error("side-panel chat must not use position:fixed over WebPoB")
	}
}

type blockingChatModel struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (m *blockingChatModel) ChatTurn(ctx context.Context, _ ai.Settings, _ []ai.TurnMessage, _ []ai.ToolDef) (ai.TurnResult, error) {
	m.once.Do(func() { close(m.started) })
	select {
	case <-m.release:
	case <-ctx.Done():
		return ai.TurnResult{}, ctx.Err()
	}
	return ai.TurnResult{Content: "我認為先停一下。原因是測試。"}, nil
}

func TestWebPoBSessionExposesLiveChatFields(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	started := make(chan struct{})
	release := make(chan struct{})
	srv.WebPoB.AI = &blockingChatModel{started: started, release: release}
	srv.WebPoB.AISettings = func() ai.Settings {
		return ai.Settings{Provider: "custom", BaseURL: "http://127.0.0.1:9/v1", APIKey: "k", Model: "m"}
	}
	srv.WebPoB.UseHonestWindow()

	done := make(chan struct{})
	go func() {
		defer close(done)
		resp, err := http.Post(srv.URL()+"/api/webpob/chat", "application/json", strings.NewReader(`{"message":"帮我做个能打图的电球"}`))
		if err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(8 * time.Second):
		t.Fatal("chat did not start")
	}
	st, err := http.Get(srv.URL() + "/api/webpob/session")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(st.Body)
	st.Body.Close()
	body := string(raw)
	if !strings.Contains(body, `"chatRunning":true`) {
		t.Fatalf("session must expose chatRunning while Agent is working: %s", body)
	}
	if !strings.Contains(body, `"running":true`) {
		t.Fatalf("running must be true while chat is live: %s", body)
	}
	if !strings.Contains(body, `"chatStatusTw"`) || !strings.Contains(body, "正在") {
		t.Fatalf("session must expose Traditional Chinese chatStatusTw: %s", body)
	}
	if !strings.Contains(body, `"chatActivity"`) {
		t.Fatalf("session must expose chatActivity: %s", body)
	}
	for _, bad := range []string{"webpob_new_build", "webpob_edit_passives", "webpob_read_description"} {
		if strings.Contains(body, bad) {
			t.Fatalf("session leaked MCP tool name %s: %s", bad, body)
		}
	}
	close(release)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("chat did not finish")
	}
}

func TestPresentWebPoBWindowKeepsUserSizeOnChatEnter(t *testing.T) {
	win, err := os.ReadFile(filepath.Join("..", "..", "cmd", "poe2-price-checker", "app_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(win)
	present := extractFunc(src, "func (a *desktopApp) presentWebPoBWindow()")
	if present == "" {
		t.Fatal("missing presentWebPoBWindow")
	}
	if strings.Contains(present, "procSetWindowPos") {
		t.Fatal("presentWebPoBWindow must not call procSetWindowPos; POST /api/webpob/chat fires open-webpob on every Enter")
	}
	if strings.Contains(present, "webpobWidth") || strings.Contains(present, "webpobHeight") {
		t.Fatal("presentWebPoBWindow must not reset to the default 1280×860 size")
	}
	if !strings.Contains(present, "IsIconic") {
		t.Fatal("presentWebPoBWindow must restore only when minimized, so a maximized window stays maximized")
	}
	if !strings.Contains(present, "swRestore") || !strings.Contains(present, "swShow") {
		t.Fatal("presentWebPoBWindow must Show unless iconic, then Restore")
	}
	open := extractFunc(src, "func (a *desktopApp) openWebPoBWindow()")
	if open == "" {
		t.Fatal("missing openWebPoBWindow")
	}
	if !strings.Contains(open, "CreateWindowExW") {
		t.Fatal("first open still creates the window at the default size")
	}
	if !strings.Contains(open, "presentWebPoBWindow") {
		t.Fatal("openWebPoBWindow must present an existing window without recreating it")
	}
	chatSrc, err := os.ReadFile("webpob.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(chatSrc), `s.fireWindow("open-webpob"`) {
		t.Fatal("chat submit still shows the local window")
	}
}
