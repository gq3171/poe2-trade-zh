package webpob

import (
	"context"
	"strings"
	"time"

	"poe2-price-checker/internal/ai"
)

// ChatMessage is one line in the overlay build chat.
type ChatMessage struct {
	Role string `json:"role"` // user | agent
	Text string `json:"text"`
}

// ChatNote is the session note after a chat-built BD. Desktop UI is Traditional Chinese;
// game names in the reply stay official Traditional Chinese.
const ChatNote = "配裝是在和專業的流亡黯道 2 BD 研究大師聊天裡完成的。你說一句，它接這句話用自己的判斷回你。做一套新的就新開；點到哪一塊就只改那一塊（指哪打哪）。"

// NeedAISupportReply is the only chat answer when no AI is configured.
// Do not substitute a keyword recipe or canned judgment.
const NeedAISupportReply = "這個功能需要 AI 支援。請先在設定中配置 AI。"

// webpobChatTimeout covers a full local/reasoning ReAct build. 8 minutes
// timed out mid-campaign on slower intranet models; this is not a raise of
// MaxIterations.
const webpobChatTimeout = 20 * time.Minute

// webpobTimeoutReply is the player-facing error when the ReAct run hits
// webpobChatTimeout. Do not substitute a stale intermediate assistant line.
const webpobTimeoutReply = "本次配裝執行逾時。尚未完成，請再試一次。"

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
	"珠宝", "珠寶",
	"宝石", "寶石",
	"药剂", "藥劑",
	"等于", "等於",
)

var hansRune = map[rune]rune{
	'电': '電', '术': '術', '侣': '侶', '击': '擊', '连': '連', '织': '織',
	'狱': '獄', '灵': '靈', '导': '導', '细': '細', '猎': '獵', '华': '華',
	'风': '風', '图': '圖', '战': '戰', '远': '遠', '冻': '凍', '赋': '賦',
	'装': '裝', '闪': '閃', '贴': '貼', '续': '續',
	'点': '點', '个': '個', '帮': '幫',
	'宝': '寶', '护': '護', '药': '藥',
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
	if (strings.Contains(orig, "配個") || strings.Contains(orig, "幫我配") || strings.Contains(orig, "配一套")) &&
		(strings.Contains(raw, "bd") || strings.Contains(orig, "配裝")) {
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

// ChatReply is kept for MCP apply. Chat itself never uses this as the player's
// spoken line: the model writes its own judgment, or NeedAISupportReply.
func ChatReply(goal Goal, snap Snapshot, titles []string, followUp bool, kind ChangeKind, part pointedPart, message string, tools []string) string {
	_, _, _, _, _ = titles, followUp, kind, part, message
	_ = tools
	return chatDetailTW(goal)
}

func chatDetailTW(goal Goal) string {
	return "已依你的聊天用 MCP 工具做好配裝：" + goal.ClassTW + "／" + goal.AscendTW + "／" + goal.SkillTW + "。已寫入本機配裝視窗。"
}

func (h *Hub) pushAndWaitApply(snap Snapshot, goal Goal, reply string) (ApplyReport, Command, bool) {
	c := chatFinishedCommand(snap, goal, reply)
	c.XML = RenderXML(snap)
	c.DetailTW = ""
	nextGen, waiter, sim, timeout := h.prepareWindowWait(c.Seq)
	if push := h.beginRun("mcp", ChatNote, []Command{c}); push != nil {
		push()
	}
	report := h.waitWindowApply(c, nextGen, waiter, sim, timeout)
	return report, c, report.OK
}

func chatFinishedCommand(snap Snapshot, goal Goal, reply string) Command {
	reply, _ = cleanSpeak(reply)
	title := chatBannerTitle(snap, reply)
	c := cmd(1, title, applyBannerDetail(title, goal, snap, LiveCalc{}), "overview", snap)
	c.Source = "mcp"
	c.DetailTW = applyBannerDetail(title, goal, snap, LiveCalc{})
	return c
}

func unfinishedBannerDetail(goal Goal) string {
	who := strings.TrimSpace(goal.ClassTW + "／" + goal.AscendTW + "／" + goal.SkillTW)
	who = strings.Trim(who, "／")
	detail := "配裝尚未完成。"
	if who != "" {
		detail = "配裝尚未完成：" + who + "。"
	}
	return detail + "本機視窗已寫入目前這一套，請繼續改到完成。"
}

func applyBannerDetail(title string, goal Goal, snap Snapshot, calc LiveCalc) string {
	var line string
	if title == "配裝尚未完成" {
		line = unfinishedBannerDetail(goal)
	} else {
		line = chatDetailTW(goal)
	}
	if warn := unmetAttributeStatusLine(snap, calc); warn != "" {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasSuffix(line, "。") {
			line += "。"
		}
		line += warn
		if !strings.HasSuffix(line, "。") {
			line += "。"
		}
	}
	return oneLineBanner(line)
}

func oneLineBanner(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = reMultiSpace.ReplaceAllString(s, " ")
	for strings.Contains(s, "。。") {
		s = strings.ReplaceAll(s, "。。", "。")
	}
	return strings.TrimSpace(s)
}

func chatBannerTitle(snap Snapshot, reply string) string {
	if replyIsNotPlayerExplanation(reply) || buildNotReadyToAnnounceDone(snap, reply) {
		return "配裝尚未完成"
	}
	return "配裝已完成"
}

func applyBannerTitle(s *MCPSession, snap Snapshot, calc LiveCalc, reply string) string {
	if calc.Available && calc.DPS <= 0 {
		return "配裝尚未完成"
	}
	if liveBuildIncomplete(s) {
		return "配裝尚未完成"
	}
	return chatBannerTitle(snap, reply)
}

func (h *Hub) finishedBannerTitle(snap Snapshot, reply string) string {
	if replyIsNotPlayerExplanation(reply) {
		return "配裝尚未完成"
	}
	if buildNotReadyToAnnounceDone(snap, reply) {
		return "配裝尚未完成"
	}
	if h != nil {
		if calc := h.liveCalc(); calc.Available && calc.DPS <= 0 {
			return "配裝尚未完成"
		}
		h.mu.Lock()
		mcp := h.mcp
		h.mu.Unlock()
		if liveBuildIncomplete(mcp) {
			return "配裝尚未完成"
		}
	}
	return "配裝已完成"
}

func replyIsNotPlayerExplanation(reply string) bool {
	return spokenText(reply) == ""
}

func spokenText(reply string) string {
	s, _ := cleanSpeak(reply)
	s = strings.TrimSpace(s)
	if s == "" || isNoJudgmentFallback(s) || isCannedWindowHeld(s) || isSnapshotOneLiner(s) {
		return ""
	}
	if !hasCJK(s) {
		return ""
	}
	return s
}

func spokenByModel(reply string) bool {
	return spokenText(reply) != ""
}

func (h *Hub) playerSpeech() string {
	if h == nil {
		return ""
	}
	h.mu.Lock()
	mcp := h.mcp
	h.mu.Unlock()
	if mcp == nil {
		return ""
	}
	mcp.mu.Lock()
	defer mcp.mu.Unlock()
	if len(mcp.users) == 0 {
		return ""
	}
	return mcp.users[len(mcp.users)-1]
}

func buildNotReadyToAnnounceDone(snap Snapshot, reply string) bool {
	if snap.Level >= 20 && displayedAscendancyCount(snap) == 0 {
		return true
	}
	if replyLooksUnfinished(reply) {
		return true
	}
	return false
}

func replyLooksUnfinished(reply string) bool {
	s := tradify(reply)
	for _, p := range []string{"還沒完成", "尚未完成", "沒做完", "未完成", "還沒點完", "配裝還沒", "這套還沒", "還沒完成這套"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func finishedDetailTW(snap Snapshot, goal Goal, reply string, kind ChangeKind, followUp bool) string {
	c := chatFinishedCommand(snap, goal, reply)
	if kind == ChangeLocal {
		return markLocal(c.DetailTW)
	}
	if kind == ChangeNewAttempt && followUp {
		return markNewAttempt(c.DetailTW)
	}
	return c.DetailTW
}

// alignReplyToSnap officializes gem names and, if the speech still contradicts
// the window or omits official support names, rewrites before the banner is pushed.
func (h *Hub) alignReplyToSnap(ctx context.Context, model ai.ChatModel, settings ai.Settings, reply string, snap Snapshot) string {
	original, _ := cleanSpeak(reply)
	reply = tidyBrokenReplyPunct(officializeGemNames(original))
	reply = alignDisplayedTreeCounts(reply, snap)
	if ctx != nil && ctx.Err() != nil {
		out, _ := cleanSpeak(tidyBrokenReplyPunct(reply))
		return out
	}
	if !replyNeedsWindowRewrite(reply, snap) {
		out, _ := cleanSpeak(tidyBrokenReplyPunct(reply))
		return out
	}
	missing := replyNamesAbsentFromWindow(reply, snap)
	fact := "本機配裝視窗實際持有：" + windowHeldTW(snap) + windowConstraintFact(snap)
	if len(missing) > 0 {
		fact += " 你提到了視窗沒有的：" + strings.Join(missing, "、") + "。"
	}
	if unofficial := unofficialSupportClaims(reply, snap); len(unofficial) > 0 {
		fact += " 你用了非正式名稱：" + strings.Join(unofficial, "、") + "，請改成視窗裡的官方繁中。"
	}
	if mismatches := replyFactMismatches(reply, snap); len(mismatches) > 0 {
		fact += " " + strings.Join(mismatches, " ")
	}
	if asksPlayerToChoose(reply) {
		fact += " 不要問玩家選哪邊、哪個方向或要不要繼續；不要叫玩家下次再說，不要提工具額度；你自己給判斷和要做的下一步。"
	}
	fact += " 遊戲內技能與輔助名稱必須用官方繁中。保留你自己的判斷、原因和你改了什麼，只把名稱改成視窗裡的官方繁中，只改跟視窗不符的部分。不可說視窗沒有的職業（例如把女術者說成女巫）。天賦點數必須用視窗「已配置天賦 x/123」那個數字，昇華必須用視窗「昇華 x/8」那個數字，不要把職業起點算進去。不可說視窗沒有的天賦點數或沒裝備的副手／法器／盾牌／焦點／護符／戒指／頭身手套鞋。主技能組裡的主動技能不要說成輔助，也不要說成其他技能組或第二輸出。輔助沒寫進視窗時不可說資料庫找不到官方繁中。不可說視窗還是起始配裝、原本那一套或沒有套用。不要用「本機配裝視窗目前是」開頭。"
	out := officializeGemNames(h.rewriteReplyToWindowFact(ctx, model, settings, reply, fact, snap))
	if isCannedWindowHeld(out) && !isCannedWindowHeld(original) && !isNoJudgmentFallback(original) &&
		len(replyNamesAbsentFromWindow(reply, snap)) == 0 && len(replyFactMismatches(reply, snap)) == 0 {
		cleaned, _ := cleanSpeak(tidyBrokenReplyPunct(reply))
		return cleaned
	}
	if (isCannedWindowHeld(out) || replyNeedsWindowRewrite(out, snap)) && !isCannedWindowHeld(original) {
		if stripped := stripFalseTreeAndGearClaims(reply, snap); stripped != "" && !isCannedWindowHeld(stripped) &&
			!asksPlayerToChoose(stripped) &&
			len(replyNamesAbsentFromWindow(stripped, snap)) == 0 && len(replyFactMismatches(stripped, snap)) == 0 {
			cleaned, _ := cleanSpeak(tidyBrokenReplyPunct(officializeGemNames(stripped)))
			return cleaned
		}
	}
	cleaned, _ := cleanSpeak(tidyBrokenReplyPunct(alignDisplayedTreeCounts(out, snap)))
	return cleaned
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
	Model     bool          `json:"model"`
	NeedsAI   bool          `json:"needsAi"`
	Error     string        `json:"error,omitempty"`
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

	followUp := false
	for _, m := range prev {
		if m.Role == "user" {
			followUp = true
			break
		}
	}

	model, settings, useModel := h.modelReady()
	if !useModel {
		return h.needAIChat(prev, message)
	}

	h.beginChatLive(message)
	defer h.endChatLive()

	sess := h.ensureMCP()
	sess.mu.Lock()
	sess.users = append([]string(nil), users...)
	sess.goal = Goal{}
	sess.mu.Unlock()
	if strings.TrimSpace(importedXML) != "" {
		sess.setSnap(ParseImported(importedXML))
	} else if followUp && !isPlaceholderStart(prevSnap) && prevSnap.ClassName != "" {
		sess.setSnap(cloneSnap(prevSnap))
	} else {
		sess.setSnap(BlankStart())
	}

	ctx, cancel := context.WithTimeout(context.Background(), webpobChatTimeout)
	play := sess.PlayWithModel(ctx, model, settings, prev, message)
	if play.err != nil && isTimeoutErr(play.err) {
		cancel()
		reply := webpobTimeoutReply
		msgs := append(prev, ChatMessage{Role: "user", Text: message}, ChatMessage{Role: "agent", Text: reply})
		h.mu.Lock()
		h.chat = msgs
		h.reply = reply
		h.mu.Unlock()
		return ChatResult{
			OK:       false,
			Action:   "open-webpob",
			Agent:    true,
			MCP:      true,
			Chat:     true,
			Reply:    reply,
			Tools:    play.calls,
			Messages: msgs,
			NoteTw:   ChatNote,
			Model:    play.model,
			Error:    reply,
		}
	}
	postCtx, postCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer postCancel()
	kind := play.kind
	snap := sess.live()
	sess.mu.Lock()
	goal := sess.goal
	sess.mu.Unlock()
	goal = fillDisplayNames(goal, snap)
	if kind == "" {
		kind = classifyChange(prevSnap, snap)
	}
	reply, _ := cleanSpeak(play.reply)
	reply = scrubForbidden(reply)
	reply, _ = cleanSpeak(reply)

	applied := !isPlaceholderStart(snap)
	xml := ""
	windowSnap := Snapshot{}
	if applied {
		xml = RenderXML(snap)
		if lost := xmlReadBackLost(snap, xml); len(lost) > 0 {
			applied = false
			xml = ""
		}
	}
	if applied {
		h.setChatStatus("正在寫入本機配裝視窗並核對…")
		written := cloneSnap(snap)
		report, cmd, applyOK := h.pushAndWaitApply(written, goal, reply)
		if !applyOK {
			applied = false
		} else {
			windowSnap = report.Snap
			if isPlaceholderStart(windowSnap) {
				applied = false
			} else {
				for cycle := 0; cycle < 2 && treeMostlyDropped(written, windowSnap); cycle++ {
					sess.setSnap(windowSnap)
					extra := sess.continueDroppedTree(postCtx, model, settings, prev, message)
					play.calls = extra.calls
					if strings.TrimSpace(extra.reply) != "" {
						reply = extra.reply
					}
					if extra.kind != "" {
						kind = extra.kind
					}
					written = cloneSnap(sess.live())
					xml = RenderXML(written)
					if lost := xmlReadBackLost(written, xml); len(lost) > 0 {
						break
					}
					report, cmd, applyOK = h.pushAndWaitApply(written, goal, reply)
					if !applyOK || isPlaceholderStart(report.Snap) {
						break
					}
					windowSnap = report.Snap
				}
				goal = fillDisplayNames(goal, windowSnap)
				reply = tidyBrokenReplyPunct(scrubForbidden(reply))
				h.updateCommandBanner(cmd.Seq, h.finishedBannerTitle(windowSnap, reply), finishedDetailTW(windowSnap, goal, reply, kind, followUp))
			}
		}
	}
	cancel()
	reply = tidyBrokenReplyPunct(scrubForbidden(reply))
	reply, _ = cleanSpeak(reply)
	msgs := append(prev, ChatMessage{Role: "user", Text: message}, ChatMessage{Role: "agent", Text: reply})

	shown := prevSnap
	if !isPlaceholderStart(windowSnap) {
		shown = windowSnap
	} else if applied {
		shown = snap
	}
	goal = fillDisplayNames(goal, shown)

	h.mu.Lock()
	h.agentGoal = goal
	h.chat = msgs
	h.reply = reply
	if applied {
		h.lastSnap = cloneSnap(windowSnap)
		if isPlaceholderStart(h.lastSnap) {
			h.lastSnap = cloneSnap(snap)
		}
	} else if !isPlaceholderStart(windowSnap) {
		h.lastSnap = cloneSnap(windowSnap)
	}
	h.mu.Unlock()

	return ChatResult{
		OK:        true,
		Action:    "open-webpob",
		Agent:     true,
		MCP:       true,
		Demo:      false,
		Done:      applied,
		Chat:      true,
		Reply:     reply,
		Class:     goal.ClassName,
		Ascend:    goal.Ascendancy,
		Skill:     goal.SkillID,
		ClassTW:   goal.ClassTW,
		AscendTW:  goal.AscendTW,
		SkillTW:   goal.SkillTW,
		SupportTW: supportTitleTW(goal, shown),
		WeaponTW:  weaponTitleTW(goal, shown),
		Tools:     play.calls,
		Messages:  msgs,
		NoteTw:    ChatNote,
		Model:     play.model,
		NeedsAI:   false,
	}
}

func (h *Hub) needAIChat(prev []ChatMessage, message string) ChatResult {
	reply := NeedAISupportReply
	msgs := append(prev, ChatMessage{Role: "user", Text: message}, ChatMessage{Role: "agent", Text: reply})
	h.mu.Lock()
	h.chat = msgs
	h.reply = reply
	h.mu.Unlock()
	return ChatResult{
		OK:       true,
		Action:   "open-webpob",
		Agent:    true,
		MCP:      true,
		Demo:     false,
		Done:     false,
		Chat:     true,
		Reply:    reply,
		Messages: msgs,
		NoteTw:   NeedAISupportReply,
		Model:    false,
		NeedsAI:  true,
	}
}

func (h *Hub) modelReady() (ai.ChatModel, ai.Settings, bool) {
	if h == nil || h.AI == nil {
		return nil, ai.Settings{}, false
	}
	var s ai.Settings
	if h.AISettings != nil {
		s = h.AISettings()
	}
	if !s.Configured() {
		return h.AI, s, false
	}
	return h.AI, s, true
}

func fillDisplayNames(g Goal, snap Snapshot) Goal {
	if id := mainSkillID(snap); id != "" && id != g.SkillID {
		g.SkillID = id
		g.SkillTW = ""
		g.SkillName = ""
	} else if g.SkillID == "" {
		g.SkillID = id
	}
	if snap.ClassName != "" {
		g.ClassName = snap.ClassName
		if _, tw := resolveClassName(snap.ClassName); tw != "" {
			g.ClassTW = tw
		} else {
			g.ClassTW = ""
		}
	} else if g.ClassName == "" {
		g.ClassName = snap.ClassName
	}
	if snap.Ascendancy != "" {
		g.Ascendancy = snap.Ascendancy
		if _, tw := resolveAscendancy(snap.Ascendancy); tw != "" && tw != snap.Ascendancy {
			g.AscendTW = tw
		} else if g.AscendTW == "" {
			g.AscendTW = ""
		}
	} else if g.Ascendancy == "" {
		g.Ascendancy = snap.Ascendancy
	}
	if g.ClassTW == "" {
		switch g.ClassName {
		case "Sorceress":
			g.ClassTW = "女術者"
		case "Witch":
			g.ClassTW = "女巫"
		case "Monk":
			g.ClassTW = "僧侶"
		case "Mercenary":
			g.ClassTW = "傭兵"
		}
	}
	if g.AscendTW == "" {
		switch g.Ascendancy {
		case "Stormweaver":
			g.AscendTW = "風暴編織者"
		case "Infernalist":
			g.AscendTW = "獄火師"
		case "Invoker":
			g.AscendTW = "祈靈者"
		case "Witchhunter":
			g.AscendTW = "女巫獵人"
		}
	}
	if g.SkillTW == "" && g.SkillID != "" {
		if info := LookupGem(g.SkillID); info != nil {
			g.SkillTW = displayNameTW(info)
			if g.SkillName == "" {
				g.SkillName = info.En
			}
		}
	}
	return g
}
