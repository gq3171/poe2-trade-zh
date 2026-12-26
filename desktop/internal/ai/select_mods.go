package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const SelectModsTimeout = 4500 * time.Millisecond

type SelectModsRequest struct {
	Item              ItemPayload `json:"item"`
	League            string      `json:"league,omitempty"`
	ExperienceContext string      `json:"experienceContext,omitempty"`
}

type SelectModsResult struct {
	OK           bool          `json:"ok"`
	SelectedMods []SelectedMod `json:"selectedMods,omitempty"`
	Reason       string        `json:"reason,omitempty"`
	Model        string        `json:"model,omitempty"`
	LatencyMs    int64         `json:"latencyMs,omitempty"`
	Error        string        `json:"error,omitempty"`
	VendorTrash  bool          `json:"vendorTrash,omitempty"`
}

func selectModsPrompt() string {
	return strings.Join([]string{
		"你是《流亡黯道 2》國際服 1.0 市集估價助手。請從詞綴清單挑出 2～4 條真正決定價格的關鍵詞綴。",
		"詞綴階級：在 PoE2 中 T1 是最高／最好的階級（數字越小越好）。T1–T2 是高價值頂階詞綴，T5 以上是低階填充。",
		"選詞時優先 T1–T2 高價值詞綴。若詞綴大多是 T5–T8 低階填充，這是 vendorTrash: true 的強力證據。",
		"物品等級決定底材能出的最高詞綴階級，終局高物等底材通常在 iLvl 81/82 以上。高物等的普通／魔法做裝底材，或高物等且基底、插槽、品質都不錯的稀有裝，不可只因為詞綴少或弱就判定為丟商店。需求等級可用來區分低等過渡裝與終局裝。不要因為某條是 T1 就把它當成核心高價詞綴。攻擊武器的價值首先看實際 DPS。低 DPS 武器上的命中、降低能力值需求、擊殺獲得生命、暈眩門檻、照亮範圍，即使是 T1 也是無效 T1／垃圾 T1，不要選成核心。",
		"只有提示寫「腐化狀態: 已汙染」才代表已汙染。稀有名稱裡的「腐化」不代表已汙染。",
		"武器優先：物理傷害%、附加物理／元素傷害、攻擊速度、暴擊、技能等級。",
		"防具與飾品優先：技能等級、精魂、移動速度、最大生命、能量護盾、高額抗性。",
		"不要選可替換的 [符文] 詞綴，也不要選 +8 智慧、低暈眩門檻、照亮範圍這類填充詞綴。",
		"技能等級或 exact 詞綴的 min 必須等於物品上的精確數值；一般數值詞綴的 min 約為該數值的 80%～90%。",
		"只輸出純 JSON，包含 selectedMods 陣列（每項有 index 與 min）以及 reason。",
		"若這件是明顯的垃圾裝（低階魔法／稀有，沒有任何值錢詞綴），另外輸出 vendorTrash: true；若有高階核心詞綴則 vendorTrash 為 false。",
		"Patch 1.0 與破裂原則：法系武器（法杖／長杖／法器）的 +技能等級為前綴並與更多傷害前綴競爭；手套新增暴擊率、珠寶移除暴擊率；鞋子 35% 移速需 iLv 82；已破裂 T1 核心詞綴的高物等底材有獨立做裝價值，不可輕易標 vendorTrash。",
	}, "\n")
}

func selectModsUserPrompt(req SelectModsRequest) string {
	var b strings.Builder
	it := req.Item
	fmt.Fprintf(&b, "裝備：%s / %s\n種類：%s\n稀有度：%s\n", fallback(it.Name, it.BaseType), it.BaseType, it.ItemClass, it.Rarity)
	b.WriteString(corruptionStatusLine(it.Corrupted))
	b.WriteString(exactStatsLine(it.Metrics))
	if it.Ilvl != nil {
		fmt.Fprintf(&b, "物品等級：%d\n", *it.Ilvl)
	}
	if it.ReqLevel != nil {
		fmt.Fprintf(&b, "需求等級：%d\n", *it.ReqLevel)
	}
	m := it.Metrics
	writeMetric(&b, "物理DPS", m.Pdps)
	writeMetric(&b, "元素DPS", m.Edps)
	writeMetric(&b, "總DPS", m.TotalDps)
	writeMetric(&b, "護甲", m.Armour)
	writeMetric(&b, "閃避", m.Evasion)
	writeMetric(&b, "能量護盾", m.ES)
	if line := affixSummaryLine(it); line != "" {
		b.WriteString(line)
	}
	if line := socketSummaryLine(it); line != "" {
		b.WriteString(line)
	}
	if extra := itemExtraContextLines(it); extra != "" {
		b.WriteString(extra)
	}
	if expCtx := strings.TrimSpace(req.ExperienceContext); expCtx != "" {
		b.WriteString("\n")
		b.WriteString(expCtx)
		b.WriteString("\n")
	}
	b.WriteString("\n詞綴：\n")
	for i, mod := range it.Mods {
		fmt.Fprintf(&b, "[%d] [%s] %s value=%s exact=%v\n", i, mod.Group, formatModForPrompt(mod), floatText(mod.Value), mod.Exact)
	}
	return b.String()
}

func parseSelectedVendorTrash(content string) bool {
	raw := extractJSONObject(content)
	if raw == "" {
		return false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return false
	}
	if v, ok := mapGet(obj, "vendorTrash", "vendor_trash"); ok {
		return asBool(v)
	}
	return false
}

func parseSelectedModsJSON(content string) ([]SelectedMod, string, bool) {
	raw := extractJSONObject(content)
	if raw == "" {
		return nil, "", false
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return nil, "", false
	}
	reason := asString(first(obj, "reason"))
	rawMods, ok := mapGet(obj, "selectedMods", "selected_mods", "keyMods", "key_mods")
	if !ok {
		if parseSelectedVendorTrash(content) {
			return []SelectedMod{}, reason, true
		}
		return nil, reason, false
	}
	arr, ok := rawMods.([]any)
	if !ok {
		return nil, reason, false
	}
	out := []SelectedMod{}
	for _, item := range arr {
		mm, ok := item.(map[string]any)
		if !ok {
			if idx, ok := asInt(item); ok {
				out = append(out, SelectedMod{Index: idx})
			}
			continue
		}
		idx, ok := asInt(first(mm, "index", "idx"))
		if !ok {
			continue
		}
		sel := SelectedMod{Index: idx, Reason: asString(first(mm, "reason"))}
		if v, ok := mapGet(mm, "min"); ok {
			sel.Min = asFloatPtr(v)
		}
		out = append(out, sel)
	}
	return out, reason, true
}

func sanitizeSelectedMods(item ItemPayload, picks []SelectedMod) []SelectedMod {
	out := []SelectedMod{}
	seen := map[int]bool{}
	for _, pick := range picks {
		if pick.Index < 0 || pick.Index >= len(item.Mods) || seen[pick.Index] {
			continue
		}
		mod := item.Mods[pick.Index]
		if mod.StatID == "" || isRuneGroup(mod.Group) {
			continue
		}
		seen[pick.Index] = true
		minV := pick.Min
		if (mod.Exact || isSkillLevelText(mod.Text)) && mod.Value != nil {
			v := *mod.Value
			minV = &v
		} else if minV == nil && mod.Value != nil && *mod.Value > 0 {
			v := math.Floor(*mod.Value * 0.85)
			minV = &v
		}
		pick.Min = minV
		out = append(out, pick)
		if len(out) >= 4 {
			break
		}
	}
	return out
}

// SelectMods asks the model for a fast key-mod selection before the first trade search.
func (c *Client) SelectMods(ctx context.Context, s Settings, req SelectModsRequest) (*SelectModsResult, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, SelectModsTimeout)
	defer cancel()

	content, model, latency, err := c.doChat(ctx, s, chatRequest{
		Model: s.Model,
		Messages: []chatMessage{
			{Role: "system", Content: selectModsPrompt()},
			{Role: "user", Content: selectModsUserPrompt(req)},
		},
		MaxTokens:   420,
		Temperature: 0.1,
	})
	if latency == 0 {
		latency = time.Since(start).Milliseconds()
	}
	if err != nil {
		msg := err.Error()
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(msg), "timeout") || strings.Contains(msg, "逾時") {
			msg = "AI 選詞逾時"
		}
		c.logf("ai select-mods ok=false latency=%dms err=%s", latency, msg)
		return &SelectModsResult{OK: false, Error: msg, LatencyMs: latency, Model: s.Model}, nil
	}
	picks, reason, ok := parseSelectedModsJSON(content)
	if !ok {
		c.logf("ai select-mods ok=false latency=%dms parse failed rawLen=%d", latency, len(content))
		return &SelectModsResult{OK: false, Error: "AI 選詞結果無法解析", LatencyMs: latency, Model: model}, nil
	}
	clean := sanitizeSelectedMods(req.Item, picks)
	vendor := parseSelectedVendorTrash(content)
	c.logf("ai select-mods ok=true count=%d vendorTrash=%v latency=%dms", len(clean), vendor, latency)
	return &SelectModsResult{
		OK:           true,
		SelectedMods: clean,
		Reason:       reason,
		Model:        model,
		LatencyMs:    latency,
		VendorTrash:  vendor,
	}, nil
}
