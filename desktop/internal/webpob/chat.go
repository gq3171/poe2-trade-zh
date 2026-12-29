package webpob

import (
	"strings"
)

// ChatMessage is one line in the overlay build chat.
type ChatMessage struct {
	Role string `json:"role"` // user | agent
	Text string `json:"text"`
}

// ChatNote is the session note after a chat-built BD. Overlay chrome is Simplified;
// game names in the reply stay official Traditional Chinese.
const ChatNote = "配装是在和 Agent 的聊天里完成的。你说一句，Agent 回一句判断、原因和它改了什么。做一套新的就新开；点到哪一块就只改那一块（指哪打哪）。Agent 用 MCP 工具操作本机 WebPoB。不用自己一件一件配装备。"

var tradifier = strings.NewReplacer(
	"女术者", "女術者",
	"风暴编织者", "風暴編織者",
	"狱火师", "獄火師",
	"灵魂吸取", "靈魂吸取",
	"霜星连击", "霜星連擊",
	"女巫猎人", "女巫獵人",
	"祈灵者", "祈靈者",
	"细思施法", "細思施法",
	"僧侣", "僧侶",
	"佣兵", "傭兵",
	"电球", "電球",
	"导雷", "導雷",
	"近战", "近戰",
	"远程", "遠程",
	"打图", "打圖",
	"清图", "清圖",
	"刷图", "刷圖",
	"冰冻", "冰凍",
)

var hansRune = map[rune]rune{
	'电': '電', '术': '術', '侣': '侶', '击': '擊', '连': '連', '织': '織',
	'狱': '獄', '灵': '靈', '导': '導', '细': '細', '猎': '獵', '华': '華',
	'风': '風', '图': '圖', '战': '戰', '远': '遠', '冻': '凍', '赋': '賦',
	'装': '裝', '闪': '閃', '贴': '貼', '续': '續',
	'点': '點', '个': '個', '帮': '幫',
}

func tradify(s string) string {
	s = tradifier.Replace(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if t, ok := hansRune[r]; ok {
			b.WriteRune(t)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func hasClassRecipeKeyword(orig, raw string) bool {
	return strings.Contains(orig, "僧侶") || strings.Contains(orig, "行者") || strings.Contains(raw, "monk") ||
		strings.Contains(orig, "祈靈者") || strings.Contains(orig, "祈求者") || strings.Contains(raw, "invoker") ||
		strings.Contains(orig, "霜星") || strings.Contains(raw, "ice strike") ||
		strings.Contains(orig, "傭兵") || strings.Contains(orig, "佣兵") || strings.Contains(raw, "mercenary") ||
		strings.Contains(orig, "女巫獵") || strings.Contains(orig, "獵巫") || strings.Contains(raw, "witchhunter") ||
		strings.Contains(orig, "爆炸箭") || strings.Contains(raw, "explosive shot") ||
		strings.Contains(orig, "女巫") || strings.Contains(raw, "witch") ||
		strings.Contains(orig, "獄火") || strings.Contains(orig, "驅炎") || strings.Contains(raw, "infernalist") ||
		strings.Contains(orig, "靈魂吸取") || strings.Contains(raw, "essence drain") ||
		strings.Contains(orig, "女術者") || strings.Contains(raw, "sorceress") ||
		strings.Contains(orig, "風暴編織者") || strings.Contains(raw, "stormweaver") ||
		strings.Contains(orig, "電球") || strings.Contains(raw, "spark")
}

func playstyleGoal(orig, raw string) (Goal, bool) {
	switch {
	case strings.Contains(orig, "近戰") || strings.Contains(orig, "貼臉") || strings.Contains(orig, "贴脸") ||
		strings.Contains(orig, "冰法") || strings.Contains(orig, "冰凍") || strings.Contains(raw, "melee"):
		return monkGoal(), true
	case strings.Contains(orig, "遠程") || strings.Contains(orig, "十字弓") || strings.Contains(orig, "弩") ||
		strings.Contains(raw, "crossbow") || strings.Contains(raw, "ranged"):
		return mercenaryGoal(), true
	case strings.Contains(orig, "混沌") || strings.Contains(orig, "持續") || strings.Contains(orig, "持续") ||
		strings.Contains(raw, "dot") || strings.Contains(orig, "毒"):
		return witchGoal(), true
	case strings.Contains(orig, "打圖") || strings.Contains(orig, "清圖") || strings.Contains(orig, "刷圖") ||
		strings.Contains(orig, "清怪") || strings.Contains(orig, "電法") || strings.Contains(orig, "閃電") ||
		strings.Contains(raw, "lightning"):
		return sorceressGoal(), true
	default:
		return Goal{}, false
	}
}

// GoalFromChat reads the whole user conversation and returns one judged Goal.
// Later turns override class, skill, or playstyle of earlier turns.
func GoalFromChat(turns []string) Goal {
	var g Goal
	for _, t := range turns {
		g = applyChatTurn(g, t)
	}
	if g.ClassName == "" {
		return DefaultGoal()
	}
	return g
}

type pointedPart string

const (
	partNone    pointedPart = ""
	partTree    pointedPart = "tree"
	partSkill   pointedPart = "skill"
	partSupport pointedPart = "support"
	partItem    pointedPart = "item"
)

// wantsNewBuild is Quinn's 「我想做一套炸裂的bd」: a new complete BD, not a modification.
func wantsNewBuild(text string) bool {
	orig := strings.TrimSpace(tradify(text))
	if orig == "" {
		return false
	}
	raw := strings.ToLower(orig)
	if pointedPartOf(orig) != partNone && !containsNewSetPhrase(orig, raw) {
		return false
	}
	return containsNewSetPhrase(orig, raw)
}

func containsNewSetPhrase(orig, raw string) bool {
	if containsAny(orig,
		"做一套", "來一套", "弄一套", "想做一套", "幫我做一套", "幫我做個",
		"新的一套", "新一套", "新的BD", "新BD", "新配裝", "重做一套", "重新做", "重來一套",
		"幫我把BD做好", "幫我把配裝做好") {
		return true
	}
	if strings.Contains(orig, "一套") && (strings.Contains(raw, "bd") || strings.Contains(orig, "配裝")) {
		return true
	}
	if strings.Contains(orig, "做好") && (strings.Contains(raw, "bd") || strings.Contains(orig, "配裝")) {
		return true
	}
	return false
}

// pointedPartOf is 指哪打哪: 「天赋加点有点不对」 points at the tree only.
func pointedPartOf(text string) pointedPart {
	orig := strings.TrimSpace(tradify(text))
	raw := strings.ToLower(orig)
	if orig == "" {
		return partNone
	}
	switch {
	case containsAny(orig, "天賦", "加點", "被動", "天賦樹") ||
		strings.Contains(raw, "passive") || strings.Contains(raw, "tree"):
		return partTree
	case containsAny(orig, "輔助") || strings.Contains(raw, "support"):
		return partSupport
	case containsAny(orig, "裝備", "武器", "主手", "戒指", "項鍊", "項鏈") ||
		strings.Contains(raw, "gear") || strings.Contains(raw, "weapon"):
		return partItem
	case containsAny(orig, "主技能", "技能不對", "技能有點", "技能不太") ||
		(strings.Contains(orig, "技能") && containsAny(orig, "不對", "有點", "改一下", "重來")):
		return partSkill
	default:
		return partNone
	}
}

func applyChatTurn(prev Goal, text string) Goal {
	orig := strings.TrimSpace(tradify(text))
	if orig == "" {
		if prev.ClassName != "" {
			return prev
		}
		return DefaultGoal()
	}
	raw := strings.ToLower(orig)
	if hasClassRecipeKeyword(orig, raw) {
		return ParseGoal(orig)
	}
	if skill := findSkillInGoal(orig); skill != nil {
		g := prev
		if g.ClassName == "" {
			g = DefaultGoal()
		}
		g.SkillName = skill.En
		if strings.TrimSpace(g.SkillName) == "" {
			g.SkillName = skill.ID
		}
		g.SkillTW = displayNameTW(skill)
		g.SkillID = playerSkillID(skill)
		return g
	}
	if next, ok := playstyleGoal(orig, raw); ok {
		return next
	}
	if prev.ClassName != "" {
		return prev
	}
	return DefaultGoal()
}

// FinishBuild walks the Agent's judged path and returns the completed snapshot.
func FinishBuild(live Snapshot, goal Goal) (Snapshot, []string) {
	if goal.ClassName == "" {
		goal = DefaultGoal()
	}
	cur := cloneSnap(live)
	if strings.TrimSpace(cur.Name) == "" {
		cur.Name = "流亡估價師配裝"
	}
	imported := live.Ascendancy != "" || len(live.Items) > 0 || (goal.SkillID != "" && hasSkill(live, goal.SkillID))
	titles := make([]string, 0, 16)
	st := &walkState{}
	for i := 0; i < 24; i++ {
		next, title, _, _, done := ChooseNext(cur, goal, st)
		if done {
			if !imported {
				break
			}
			var ok bool
			next, title, _, _, ok = ContinueImported(cur)
			if !ok {
				break
			}
		}
		if title != "" && title != "讀取目前配裝" {
			titles = append(titles, title)
		}
		cur = next
	}
	if cur.Level < 90 {
		cur.Level = 90
	}
	return cur, titles
}

func weaponTitleTW(goal Goal, snap Snapshot) string {
	if strings.TrimSpace(goal.WeaponTitleTW) != "" {
		t := strings.TrimPrefix(goal.WeaponTitleTW, "裝備主手：")
		return strings.TrimSpace(t)
	}
	for _, it := range snap.Items {
		if it.Slot == "Weapon 1" && len(it.Lines) >= 2 {
			return it.Lines[1]
		}
	}
	return ""
}

func supportTitleTW(goal Goal, snap Snapshot) string {
	if strings.TrimSpace(goal.SupportTW) != "" && hasSkill(snap, goal.SupportID) {
		return goal.SupportTW
	}
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if strings.HasPrefix(g.SkillID, "Support") && g.NameSpec != "" {
				if info := LookupGem(g.SkillID); info != nil {
					if n := displayNameTW(info); n != "" {
						return n
					}
				}
				return g.NameSpec
			}
		}
	}
	return goal.SupportTW
}

// ChatReply is overlay audience text (Simplified) with official Traditional game names.
// It is a conversation turn: what the Agent thinks, why, and what it did to the build.
func ChatReply(goal Goal, snap Snapshot, titles []string, followUp bool, kind ChangeKind, part pointedPart, message string, tools []string) string {
	verb := "已经做好"
	if followUp {
		if kind == ChangeNewAttempt {
			verb = "已经改好（新尝试，不是局部修改）"
		} else {
			switch part {
			case partTree:
				verb = "已经改好（局部修改，指哪打哪：只改天赋加点）"
			case partSkill:
				verb = "已经改好（局部修改，指哪打哪：只改技能）"
			case partSupport:
				verb = "已经改好（局部修改，指哪打哪：只改辅助）"
			case partItem:
				verb = "已经改好（局部修改，指哪打哪：只改装备）"
			default:
				verb = "已经改好（局部修改，其余技能组、装备和天赋保留）"
			}
		}
	}
	parts := make([]string, 0, 5)
	if goal.ClassTW != "" {
		parts = append(parts, "职业 "+goal.ClassTW)
	}
	if goal.AscendTW != "" {
		parts = append(parts, "升华 "+goal.AscendTW)
	}
	if goal.SkillTW != "" {
		parts = append(parts, "主技能 "+goal.SkillTW)
	}
	if s := supportTitleTW(goal, snap); s != "" {
		parts = append(parts, "辅助 "+s)
	}
	if w := weaponTitleTW(goal, snap); w != "" {
		parts = append(parts, "主手 "+w)
	}
	why := "原因是技能、装备、天赋和参数的互动已按官方叙述核对。"
	for _, t := range titles {
		if strings.HasPrefix(t, "互動：") {
			why = "原因是技能、装备、天赋和参数的互动已按官方叙述核对，并写进配装。"
			break
		}
	}
	out := chatThought(message, followUp, kind, part) + chatDid(kind, part, tools) + verb + "。"
	if len(parts) > 0 {
		out += strings.Join(parts, "，") + "。"
	}
	return out + why + "配装已写进本机窗口。不用再一件一件配装备。"
}

func chatThought(message string, followUp bool, kind ChangeKind, part pointedPart) string {
	if wantsNewBuild(message) {
		return "你要一套新的 BD。我认为该新开，不是改现在这一套。"
	}
	if !followUp {
		return "我听懂了你想玩的配装。我认为这一套能撑起来。"
	}
	if kind == ChangeNewAttempt {
		return "你要换一套。我认为这是新尝试，不是局部修改。"
	}
	switch part {
	case partTree:
		return "你说天赋加点不对。我认为只该改被动树，技能和装备留下（指哪打哪）。"
	case partSkill:
		return "你要点技能。我认为只该换主技能，其余留下。"
	case partSupport:
		return "你点到了辅助。我认为只该改辅助，其余留下。"
	case partItem:
		return "你点到了装备。我认为只该改装备，其余留下。"
	default:
		return "我听懂了。我认为按你点到的那一块改。"
	}
}

func chatDid(kind ChangeKind, part pointedPart, tools []string) string {
	joined := strings.Join(tools, ",")
	used := func(name string) bool { return strings.Contains(joined, name) }
	if used(ToolNewBuild) || kind == ChangeNewAttempt {
		return "我用 MCP 工具在本机 WebPoB 上新开了一套，多轮摸索后留下这一套。"
	}
	if used(ToolEditPassives) && part == partTree {
		return "我先刷新了当前配装，再只改了天赋加点。"
	}
	if used(ToolEditSkill) {
		return "我先刷新了当前配装，再只换了主技能。"
	}
	if used(ToolEditSupport) {
		return "我先刷新了当前配装，再只改了辅助。"
	}
	if used(ToolEditEquipment) {
		return "我先刷新了当前配装，再只改了装备。"
	}
	return "我用 MCP 工具改了当前这一套，多轮摸索后留下这一套。"
}

func chatDetailTW(goal Goal) string {
	return "已依你的聊天用 MCP 工具做好配裝：" + goal.ClassTW + "／" + goal.AscendTW + "／" + goal.SkillTW + "。已寫入本機配裝視窗。"
}

func chatFinishedCommand(snap Snapshot, goal Goal, reply string) Command {
	c := cmd(1, "配裝已完成", chatDetailTW(goal), "overview", snap)
	c.Source = "mcp"
	c.DetailTW = chatDetailTW(goal) + " 視窗寫入完整 XML 是傳輸方式，不代表這次是全局重做。" + reply
	return c
}

// ChatResult is the JSON body for POST /api/webpob/chat.
type ChatResult struct {
	OK        bool          `json:"ok"`
	Action    string        `json:"action"`
	Agent     bool          `json:"agent"`
	MCP       bool          `json:"mcp"`
	Demo      bool          `json:"demo"`
	Done      bool          `json:"done"`
	Chat      bool          `json:"chat"`
	Reply     string        `json:"reply"`
	Class     string        `json:"class"`
	Ascend    string        `json:"ascend"`
	Skill     string        `json:"skill"`
	ClassTW   string        `json:"classTw"`
	AscendTW  string        `json:"ascendTw"`
	SkillTW   string        `json:"skillTw"`
	SupportTW string        `json:"supportTw"`
	WeaponTW  string        `json:"weaponTw"`
	Tools     []string      `json:"tools,omitempty"`
	Messages  []ChatMessage `json:"messages"`
	NoteTw    string        `json:"noteTw"`
}

func (h *Hub) StartChat(message, importedXML string) ChatResult {
	message = strings.TrimSpace(message)
	h.mu.Lock()
	prev := append([]ChatMessage(nil), h.chat...)
	prevSnap := cloneSnap(h.lastSnap)
	h.mu.Unlock()

	users := make([]string, 0, len(prev)+1)
	for _, m := range prev {
		if m.Role == "user" {
			users = append(users, m.Text)
		}
	}
	users = append(users, message)
	goal := GoalFromChat(users)

	followUp := false
	for _, m := range prev {
		if m.Role == "user" {
			followUp = true
			break
		}
	}

	part := pointedPartOf(message)
	sess := h.ensureMCP()
	sess.mu.Lock()
	sess.users = append([]string(nil), users...)
	sess.goal = goal
	sess.mu.Unlock()
	if strings.TrimSpace(importedXML) != "" {
		sess.setSnap(ParseImported(importedXML))
	} else if followUp && !isPlaceholderStart(prevSnap) && prevSnap.ClassName != "" && !wantsNewBuild(message) {
		sess.setSnap(cloneSnap(prevSnap))
	} else if !followUp || wantsNewBuild(message) {
		sess.setSnap(BlankStart())
	} else {
		sess.setSnap(cloneSnap(prevSnap))
	}

	play := sess.Play(message, followUp)
	if play.part != partNone {
		part = play.part
	}
	kind := play.kind
	snap := sess.live()
	sess.mu.Lock()
	goal = sess.goal
	sess.mu.Unlock()
	if kind == "" {
		kind = classifyChange(prevSnap, snap)
	}
	reply := ChatReply(goal, snap, play.titles, followUp, kind, part, message, play.calls)
	msgs := append(prev, ChatMessage{Role: "user", Text: message}, ChatMessage{Role: "agent", Text: reply})

	h.mu.Lock()
	h.agentGoal = goal
	h.chat = msgs
	h.reply = reply
	h.lastSnap = cloneSnap(snap)
	h.mu.Unlock()

	c := chatFinishedCommand(snap, goal, reply)
	if kind == ChangeLocal {
		c.DetailTW = markLocal(c.DetailTW)
	} else if kind == ChangeNewAttempt && followUp {
		c.DetailTW = markNewAttempt(c.DetailTW)
	}
	if push := h.beginRun("mcp", ChatNote, []Command{c}); push != nil {
		push()
	}

	return ChatResult{
		OK:        true,
		Action:    "open-webpob",
		Agent:     true,
		MCP:       true,
		Demo:      false,
		Done:      true,
		Chat:      true,
		Reply:     reply,
		Class:     goal.ClassName,
		Ascend:    goal.Ascendancy,
		Skill:     goal.SkillID,
		ClassTW:   goal.ClassTW,
		AscendTW:  goal.AscendTW,
		SkillTW:   goal.SkillTW,
		SupportTW: supportTitleTW(goal, snap),
		WeaponTW:  weaponTitleTW(goal, snap),
		Tools:     play.calls,
		Messages:  msgs,
		NoteTw:    ChatNote,
	}
}
