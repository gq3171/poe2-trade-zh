package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"poe2-price-checker/internal/ai"
)

func TestUnknownToolsHandlerSuggestsClosestWebPoBTool(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	handler := sess.unknownToolHandler("幫我做一套範圍攻擊傭兵 BD")

	raw, err := handler(context.Background(), "read_description", "{}")
	if err != nil {
		t.Fatalf("unknownToolHandler must not return Go error (would abort Eino), got %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unknownToolHandler must return valid JSON, got %q: %v", raw, err)
	}
	if asBool(out["ok"]) {
		t.Fatalf("unknownToolHandler ok must be false, got %#v", out)
	}
	if got := asString(out["suggestedTool"]); got != ToolReadDesc {
		t.Fatalf("suggestedTool=%q want %q (out=%#v)", got, ToolReadDesc, out)
	}
	if !strings.Contains(asString(out["hint"]), ToolReadDesc) {
		t.Fatalf("hint must name %s, got %q", ToolReadDesc, asString(out["hint"]))
	}
}

type fakeSpeakOnceModel struct {
	calls          int
	sawDeadline    bool
	minRemaining   time.Duration
	failFirstCount int
	replyText      string
}

func (f *fakeSpeakOnceModel) ChatTurn(ctx context.Context, _ ai.Settings, _ []ai.TurnMessage, _ []ai.ToolDef) (ai.TurnResult, error) {
	f.calls++
	if dl, ok := ctx.Deadline(); ok {
		f.sawDeadline = true
		rem := time.Until(dl)
		if f.minRemaining == 0 || rem < f.minRemaining {
			f.minRemaining = rem
		}
	}
	if f.calls <= f.failFirstCount {
		return ai.TurnResult{}, errors.New("AI 服務連線逾時，請檢查網路或更換模型")
	}
	return ai.TurnResult{Content: f.replyText}, nil
}

func TestSpeakOnceRetriesTransientTimeoutAndUsesChatTurnTimeout(t *testing.T) {
	h := NewHub()
	sess := h.ensureMCP()
	m := &fakeSpeakOnceModel{
		failFirstCount: 1,
		replyText:      "目前視窗為 Lv.99 傭兵配裝，已完成計算與檢查。",
	}
	out := sess.speakOnceAboutLiveWindow(context.Background(), m, ai.Settings{}, nil, "測試收尾")
	if out == "" {
		t.Fatalf("speakOnceAboutLiveWindow must recover after transient timeout, got empty reply (calls=%d)", m.calls)
	}
	if m.calls != 2 {
		t.Fatalf("expected 2 calls (1 timeout + 1 retry), got %d", m.calls)
	}
	if !m.sawDeadline {
		t.Fatal("speakOnceAboutLiveWindow must set a context deadline so generateTurn does not clamp to 35s")
	}
	if m.minRemaining < 120*time.Second {
		t.Fatalf("speakOnceAboutLiveWindow deadline too short (%v); must exceed old 35s RequestTimeout", m.minRemaining)
	}
}

func TestPlusSkillLevelAffixAcceptanceAndExamples(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	ensureItemModCatalog()

	amuletBase := LookupItemBase("Enriched Crimson Amulet")
	if amuletBase == nil {
		t.Fatal("Enriched Crimson Amulet base not found")
	}
	crossbowBase := LookupItemBase("Dyad Crossbow")
	if crossbowBase == nil {
		t.Fatal("Dyad Crossbow base not found")
	}

	// Valid +Level affixes must be accepted.
	if ok, _, _ := affixCanRollOnBaseDetail("+3 to Level of all Projectile Skills", itemSpawnTags(amuletBase)); !ok {
		t.Fatal("+3 to Level of all Projectile Skills must be accepted on Enriched Crimson Amulet")
	}
	if ok, _, _ := affixCanRollOnBaseDetail("+5 to Level of all Projectile Skills", itemSpawnTags(crossbowBase)); !ok {
		t.Fatal("+5 to Level of all Projectile Skills must be accepted on Dyad Crossbow")
	}

	// Invalid hallucinated "+1 to Level of all Crossbow Skill Gems" must suggest Projectile Skills in legalRolled.
	alts := legalRolledAffixesOnBaseAtLevel(amuletBase, "+1 to Level of all Crossbow Skill Gems", 3, 99)
	foundProj := false
	for _, a := range alts {
		if strings.Contains(a, "to Level of all Projectile Skills") {
			foundProj = true
			break
		}
	}
	if !foundProj {
		t.Fatalf("legalRolled for Crossbow Skill Gems on Amulet must suggest Projectile Skills, got %v", alts)
	}

	// skillLevelGearHeadroom must include concrete legal +Level examples for equipped Crossbow & Amulet.
	snap := Snapshot{
		Level:     99,
		ClassName: "Mercenary",
		Skills: []SkillGroup{{
			
			Gems:    []Gem{{SkillID: "poe2_fragmentationrounds", NameSpec: "Fragmentation Rounds", Level: 20}},
		}},
		Items: []Item{
			{Slot: "Weapon 1", Lines: []string{"Rarity: RARE", "Test Bow", "Dyad Crossbow", "120% increased Physical Damage"}},
			{Slot: "Amulet", Lines: []string{"Rarity: RARE", "Test Amulet", "Enriched Crimson Amulet", "+80 to maximum Life"}},
		},
	}
	calc := LiveCalc{Available: true, DPS: 1200, Life: 3000, Armour: 8000, FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75}
	warns := endgameSynergyHeadroomWarnings(snap, calc)
	foundHeadroom := false
	for _, w := range warns {
		if asString(w["reason"]) != "skillLevelGearHeadroom" {
			continue
		}
		foundHeadroom = true
		detail := asString(w["detailTw"])
		if !strings.Contains(detail, "to Level of all Projectile Skills") {
			t.Fatalf("skillLevelGearHeadroom detailTw must include legal Projectile Skills example, got %s", detail)
		}
		ex, ok := w["legalSkillLevelExamples"].(map[string][]string)
		if !ok || len(ex["Amulet"]) == 0 || len(ex["Weapon 1"]) == 0 {
			t.Fatalf("skillLevelGearHeadroom must include legalSkillLevelExamples for Weapon 1 & Amulet, got %#v", w["legalSkillLevelExamples"])
		}
	}
	if !foundHeadroom {
		t.Fatalf("expected skillLevelGearHeadroom warning, got %#v", warns)
	}
}

func TestEditLevelAttachesFrontierWhenPassivesUnspent(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	if out := sess.toolNewBuild(map[string]any{"class": "Mercenary", "level": 99, "skill": "poe2_fragmentationrounds"}); !asBool(out["ok"]) {
		t.Fatalf("new_build failed: %#v", out)
	}
	out := sess.toolEditLevel(map[string]any{"level": 60})
	if !asBool(out["ok"]) {
		t.Fatalf("edit_level 60 failed: %#v", out)
	}
	if _, ok := out["frontier"]; !ok {
		t.Fatalf("webpob_edit_level must attach frontier when passives remain unspent, got keys=%v", out)
	}
}

func TestDeferRouteNaggingWhileEndgameWeakOrOneShotRisk(t *testing.T) {
	if err := LoadGemCatalogFromDisk(); err != nil {
		t.Fatalf("load gems: %v", err)
	}
	if err := LoadBaseCatalogFromDisk(); err != nil {
		t.Fatalf("load bases: %v", err)
	}
	h := NewHub()
	h.UseHonestWindow()
	sess := h.ensureMCP()
	sess.setSnap(filledMercenarySnap())
	sess.markWrotePage()
	sess.mu.Lock()
	sess.wantRoute = true
	sess.mu.Unlock()

	// Case 1: Weak endgame DPS (< 3000) defers 1-99 route nagging.
	h.ReportLiveCalc(0, 1, LiveCalc{
		Available: true, DPS: 700, Life: 4500, EnergyShield: 500,
		Armour: 25000, Evasion: 5000, EffectiveHP: 40000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	})
	if note := sess.missingRouteWorkNote(); note != "" {
		t.Fatalf("missingRouteWorkNote must be deferred while endgame DPS < 3000, got %q", note)
	}
	if hint := sess.inspectWorkHint(); strings.Contains(hint, "1–99 路線尚未寫入") {
		t.Fatalf("inspectWorkHint must not nag about 1-99 route while endgame DPS < 3000, got %q", hint)
	}

	// Case 2: Strong DPS but bossOneShotRisk still defers 1-99 route nagging.
	h.ReportLiveCalc(0, 2, LiveCalc{
		Available: true, DPS: 8000, Life: 1500, EnergyShield: 0,
		Armour: 1000, Evasion: 0, EffectiveHP: 2000,
		FireRes: 0, ColdRes: 0, LightningRes: 0, ChaosRes: 0,
	})
	if note := sess.missingRouteWorkNote(); note != "" {
		t.Fatalf("missingRouteWorkNote must be deferred while bossOneShotRisk exists, got %q", note)
	}

	// Case 3: Strong DPS + survivable defense resumes 1-99 route note.
	h.ReportLiveCalc(0, 3, LiveCalc{
		Available: true, DPS: 12000, Life: 8000, EnergyShield: 2000,
		Armour: 30000, Evasion: 5000, EffectiveHP: 80000,
		FireRes: 75, ColdRes: 75, LightningRes: 75, ChaosRes: 75,
	})
	if note := sess.missingRouteWorkNote(); !strings.Contains(note, "1–99 路線尚未寫入") {
		t.Fatalf("missingRouteWorkNote must resume once endgame is strong and survivable, got %q", note)
	}
}
