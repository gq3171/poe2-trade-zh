package webpob

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"poe2-price-checker/internal/ai"
)

const elementalResCap = 75.0
const severeOvercapWaste = 50.0
const maxCompatibleSupports = 12
const maxCompatibleSupportPage = 24
const maxChatHistoryMsgs = 16

// PoE2 skill gems have 5 support sockets. Embedded gem JSON has no socket
// count, so 6 supports are invalid unless that data later names more.
const defaultSkillSupportSlots = 5

const followUpHistoryPreamble = "接續先前來回，不要用視窗快照帶過，不要用「本機配裝視窗目前是」開頭。玩家要你繼續或全部搞定時，必須真的呼叫工具把配裝做完，不可只複誦目前視窗。"

const rejectCannedNudge = "不要用「本機配裝視窗目前是」或「視窗已套用」這種視窗快照帶過。對玩家的說明必須你自己根據本機視窗目前裝備的技能／輔助／昇華／物品寫，每一個名稱都要對得上視窗；不要把只讀過敘述沒裝備的技能寫進去。請接續先前對話，繼續呼叫工具，一次改一件再 webpob_calc。"

const speakWithoutCanned = "模型沒有說出判斷。本機視窗以目前這一套為準。"

// LiveCalc is the last number set the local WebPoB window reported.
type LiveCalc struct {
	Available           bool
	DPS                 float64
	Life                float64
	EnergyShield        float64
	EffectiveHP         float64
	FireRes             float64
	ColdRes             float64
	LightningRes        float64
	ChaosRes            float64
	Armour              float64
	Evasion             float64
	Block               float64
	Speed               float64
	Cooldown            float64
	Projectiles         float64
	HitDPS              float64
	AverageHit          float64
	HitChance           float64
	Spirit              float64
	UnreservedSpirit    float64
	Str                 int
	Dex                 int
	Int                 int
	FireResOverCap      float64
	ColdResOverCap      float64
	LightningResOverCap float64
	ResOverCapKnown     bool
}

func emptyCoreSlots(snap Snapshot) []string {
	cores := []string{"Weapon 1", "Helmet", "Body Armour", "Gloves", "Boots", "Amulet", "Ring 1", "Ring 2", "Belt"}
	if !weaponBlocksOffhand(snap) {
		cores = append(cores, "Weapon 2")
	}
	var empty []string
	for _, slot := range cores {
		if !slotFilledNormalized(snap, slot) {
			empty = append(empty, slot)
		}
	}
	return empty
}

func slotFilledNormalized(snap Snapshot, slot string) bool {
	slot = normalizeEquipmentSlot(slot)
	if slot == "" {
		return false
	}
	for _, it := range snap.Items {
		if normalizeEquipmentSlot(it.Slot) != slot {
			continue
		}
		if itemSlotFilled(it) {
			return true
		}
	}
	return false
}

func weaponIsTwoHanded(snap Snapshot) bool {
	it := slotItem(snap, "Weapon 1")
	if !itemSlotFilled(it) {
		return false
	}
	if b := itemBaseOf(it); b != nil && b.TwoHanded {
		return true
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n"))
	for _, k := range []string{
		"two hand", "two-hand", "twohanded", "2h ",
		"crossbow", "quarterstaff",
		"雙手", "十字弓", "長杖", "細杖",
		"短弓", "長弓", "戰弓",
	} {
		if strings.Contains(blob, k) {
			return true
		}
	}
	if strings.Contains(blob, " bow") || strings.HasSuffix(strings.TrimSpace(blob), "bow") {
		return true
	}
	return false
}

func slotItem(snap Snapshot, slot string) Item {
	slot = normalizeEquipmentSlot(slot)
	for _, it := range snap.Items {
		if normalizeEquipmentSlot(it.Slot) == slot {
			return it
		}
	}
	return Item{}
}

func itemBaseOf(it Item) *ItemBase {
	if b := LookupItemBase(itemDeclaredBase(it.Lines)); b != nil {
		return b
	}
	return LookupItemBase(itemRareName(it.Lines))
}

// maxAscendancyForLevel follows campaign trial breakpoints used by quest
// passive awards (areas 16/33/54/65). Level 12 cannot have 8/8.
func maxAscendancyForLevel(level int) int {
	switch {
	case level >= 65:
		return 8
	case level >= 54:
		return 6
	case level >= 33:
		return 4
	case level >= 16:
		return 2
	default:
		return 0
	}
}

func itemRequiredLevel(it Item) int {
	for _, line := range it.Lines {
		s := strings.TrimSpace(line)
		low := strings.ToLower(s)
		idx := -1
		if i := strings.Index(low, "requires level"); i >= 0 {
			idx = i + len("requires level")
		} else if i := strings.Index(s, "需求等級"); i >= 0 {
			idx = i + len("需求等級")
		} else if i := strings.Index(s, "需求等级"); i >= 0 {
			idx = i + len("需求等级")
		}
		if idx >= 0 {
			if n := leadingInt(s[idx:]); n > 0 {
				return n
			}
		}
	}
	if b := itemBaseOf(it); b != nil && b.Level > 0 {
		return b.Level
	}
	return 0
}

func leadingInt(s string) int {
	s = strings.TrimLeft(s, " :：")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil {
		return 0
	}
	return n
}

func highestGemLevel(snap Snapshot) int {
	best := 0
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			if g.Level > best {
				best = g.Level
			}
		}
	}
	return best
}

// maxSkillGemLevel is the highest gem level PoE2 skill gems can reach.
const maxSkillGemLevel = 20

func gemRequiredCharacterLevel(gemLevel int) int {
	if gemLevel <= 1 {
		return 1
	}
	if gemLevel >= maxSkillGemLevel {
		return 90
	}
	return 1 + (gemLevel-1)*89/19
}

func maxWearableGemLevel(charLevel int) int {
	if charLevel < 1 {
		charLevel = 1
	}
	max := 1
	for n := 1; n <= maxSkillGemLevel; n++ {
		if gemRequiredCharacterLevel(n) <= charLevel {
			max = n
		}
	}
	return max
}

func gemUnlockCharacterLevel(tier int) int {
	if tier <= 1 {
		return 1
	}
	return 1 + (tier-1)*4
}

// supportGemUnlockCharacterLevel maps ordinary PoE2 support gem tiers (1..5 in
// poe2-gems.json, corresponding to Uncut Support Gem Level I..V) to the
// character level at which that tier unlocks during campaign progression:
// Tier 1 (Act 1): Lv.1, Tier 2 (Act 2): Lv.16, Tier 3 (Act 3): Lv.31,
// Tier 4 (Act 4 / Cruel): Lv.46, Tier 5 (Late Campaign / Endgame): Lv.58.
func supportGemUnlockCharacterLevel(tier int) int {
	switch {
	case tier <= 1:
		return 1
	case tier == 2:
		return 16
	case tier == 3:
		return 31
	case tier == 4:
		return 46
	default:
		return 58
	}
}

// effectiveSupportTier returns a support gem's catalog tier, or infers tiers
// II-V from the English Roman-numeral suffix when poe2-gems.json omits tier.
func effectiveSupportTier(info *GemInfo) int {
	if info == nil {
		return 0
	}
	if info.Tier > 0 {
		return info.Tier
	}
	if !strings.EqualFold(info.Cat, "support") && info.Kind != KindSupport {
		return 0
	}
	en := strings.TrimSpace(info.En)
	switch {
	case strings.HasSuffix(en, " V"):
		return 5
	case strings.HasSuffix(en, " IV"):
		return 4
	case strings.HasSuffix(en, " III"):
		return 3
	case strings.HasSuffix(en, " II"):
		return 2
	default:
		return 0
	}
}

func skillGemUnlockTooHigh(info *GemInfo, charLevel int) bool {
	if info == nil || charLevel < 1 {
		return false
	}
	if gemCatalogRequiredLevel(info) > charLevel {
		return true
	}
	if strings.EqualFold(info.Cat, "support") || info.Kind == KindSupport {
		tier := effectiveSupportTier(info)
		if tier < 2 {
			return false
		}
		return supportGemUnlockCharacterLevel(tier) > charLevel
	}
	if info.Tier < 2 {
		return false
	}
	return gemUnlockCharacterLevel(info.Tier) > charLevel
}

// lineageSupportCharacterLevel is the PoE2 character level required by lineage
// support gems. Most catalog rows leave reqLv as [0, 0], so the lineage tag is
// the reliable signal that the gem is an endgame support.
const lineageSupportCharacterLevel = 65

func gemIsLineageSupport(info *GemInfo) bool {
	if info == nil {
		return false
	}
	if !strings.EqualFold(info.Cat, "support") && info.Kind != KindSupport {
		return false
	}
	return hasTag(info, "lineage")
}

// gemCatalogRequiredLevel is the character level a gem needs according to
// catalog reqLv, or 65 for a lineage support whose reqLv was left unset.
func gemCatalogRequiredLevel(info *GemInfo) int {
	if info == nil {
		return 0
	}
	need := 0
	if len(info.ReqLv) > 0 && info.ReqLv[0] > 1 {
		need = info.ReqLv[0]
	}
	if gemIsLineageSupport(info) && need < lineageSupportCharacterLevel {
		need = lineageSupportCharacterLevel
	}
	return need
}

func gemRequiredLevelForCharacter(info *GemInfo) int {
	if info == nil {
		return 0
	}
	need := gemCatalogRequiredLevel(info)
	tier := info.Tier
	if strings.EqualFold(info.Cat, "support") || info.Kind == KindSupport {
		tier = effectiveSupportTier(info)
	}
	if tier >= 2 {
		var tierNeed int
		if strings.EqualFold(info.Cat, "support") || info.Kind == KindSupport {
			tierNeed = supportGemUnlockCharacterLevel(tier)
		} else {
			tierNeed = gemUnlockCharacterLevel(tier)
		}
		if tierNeed > need {
			need = tierNeed
		}
	}
	return need
}

func charLevelOrTier(info *GemInfo) int {
	if info == nil || info.Tier < 2 {
		return 0
	}
	if strings.EqualFold(info.Cat, "support") || info.Kind == KindSupport {
		return supportGemUnlockCharacterLevel(info.Tier)
	}
	return gemUnlockCharacterLevel(info.Tier)
}

func lookupSkillGem(g Gem) *GemInfo {
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	return info
}

func overTierSkillNames(snap Snapshot) []string {
	lv := snap.Level
	if lv < 1 {
		lv = 1
	}
	var out []string
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := lookupSkillGem(g)
			if !skillGemUnlockTooHigh(info, lv) {
				continue
			}
			label := gemNameTW(g)
			if label == "" && info != nil {
				label = strings.TrimSpace(info.ZhTw)
			}
			if label == "" {
				label = strings.TrimSpace(g.NameSpec)
			}
			if label == "" {
				label = strings.TrimSpace(g.SkillID)
			}
			need := gemRequiredLevelForCharacter(info)
			line := fmt.Sprintf("技能 %s 是寶石階層 %d（約需角色等級 %d），目前只有 %d", label, info.Tier, need, lv)
			if gemCatalogRequiredLevel(info) > charLevelOrTier(info) {
				line = fmt.Sprintf("技能 %s 需要角色等級 %d，目前只有 %d", label, need, lv)
			}
			if seen[line] {
				continue
			}
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

func blankEquippedItem(it Item) bool {
	if !itemSlotFilled(it) || skipAffixSlot(normalizeEquipmentSlot(it.Slot)) {
		return false
	}
	if itemRarityIsUnique(it.Lines) {
		return false
	}
	if itemRarityKind(it.Lines) == "normal" {
		return false
	}
	return len(itemExplicitModLines(it.Lines)) == 0
}

func stageSetupProblems(snap Snapshot) []string {
	lv := snap.Level
	if lv < 1 {
		lv = 1
	}
	var problems []string
	if !treeFitsLevel(snap) {
		problems = append(problems, fmt.Sprintf("已配置天賦 %d/%d 超過這等級預算", displayedPassiveCount(snap), displayedPassiveBudget(lv)))
	}
	asc := displayedAscendancyCount(snap)
	maxAsc := maxAscendancyForLevel(lv)
	if asc > maxAsc {
		problems = append(problems, fmt.Sprintf("昇華 %d/%d，等級 %d 最多 %d", asc, maxAsc, lv, maxAsc))
	}
	if gem := highestGemLevel(snap); gem > maxWearableGemLevel(lv) {
		problems = append(problems, fmt.Sprintf("寶石等級 %d 超過角色等級 %d 能裝備的上限 %d（需求等級 %d）", gem, lv, maxWearableGemLevel(lv), gemRequiredCharacterLevel(gem)))
	}
	if wear := maxWearableGemLevel(lv); lv >= 20 && highestGemLevel(snap) > 0 && highestGemLevel(snap) < wear-2 {
		problems = append(problems, fmt.Sprintf("寶石等級 %d 遠低於角色等級 %d 能裝備的上限 %d，請 webpob_edit_gem 升到接近 %d", highestGemLevel(snap), lv, wear, wear))
	}
	for _, name := range overTierSkillNames(snap) {
		problems = append(problems, name)
	}
	havePassives := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(lv)
	if havePassives > budget {
		problems = append(problems, fmt.Sprintf("已配置天賦 %d/%d，超過這等級能點的點數", havePassives, budget))
	}
	if budget >= 10 && havePassives*2 < budget {
		if havePassives == 0 {
			problems = append(problems, fmt.Sprintf("已配置天賦 0/%d，這一階段還沒點天賦", budget))
		} else {
			problems = append(problems, fmt.Sprintf("已配置天賦 %d/%d，還不到這階段預算的一半", havePassives, budget))
		}
	}
	if maxAscendancyForLevel(lv) > 0 {
		ascHave := displayedAscendancyCount(snap)
		ascWant := maxAscendancyForLevel(lv)
		if ascWant >= 2 && ascHave == 0 {
			problems = append(problems, fmt.Sprintf("昇華 0/%d，這一階段還沒點昇華（ascendancyUnallocated）", ascWant))
		} else if lv >= 60 && ascHave < ascWant {
			problems = append(problems, fmt.Sprintf("昇華 %d/%d，這等級還差 %d 點昇華", ascHave, ascWant, ascWant-ascHave))
		}
	}
	if disconnected := allocatedDisconnectedIDs(snap); len(disconnected) > 0 {
		problems = append(problems, fmt.Sprintf("天賦樹有斷開的節點（disconnectedPassives）：%s", joinInts(disconnected, "、")))
	}
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" {
			slot = it.Slot
		}
		req := itemRequiredLevel(it)
		if req > lv {
			problems = append(problems, fmt.Sprintf("%s 需求等級 %d，角色只有 %d", slot, req, lv))
			continue
		}
		if ilvl := itemDeclaredItemLevel(it); ilvl > lv {
			problems = append(problems, fmt.Sprintf("%s 物品等級 %d 高過角色等級 %d", slot, ilvl, lv))
			continue
		}
		if baseName := itemDeclaredBase(it.Lines); isGenericJewelleryName(baseName) {
			problems = append(problems, fmt.Sprintf("%s 底材是泛稱 %s，請改用真實戒指／護符／腰帶底材", slot, baseName))
			continue
		}
		if need := itemHighestAffixItemLevel(it); need > lv {
			problems = append(problems, fmt.Sprintf("%s 有詞綴需要物品等級 %d，角色只有 %d", slot, need, lv))
			continue
		}
		if blankEquippedItem(it) {
			problems = append(problems, fmt.Sprintf("%s 沒有詞綴（空白裝備），請寫入該等級能骰的生命／抗性／傷害詞綴", slot))
			continue
		}
		if leftover, base := campaignLeftoverItem(snap, it); leftover {
			name := base.Name
			if tw := strings.TrimSpace(base.ZhTw); tw != "" {
				name = name + "（" + tw + "）"
			}
			kind := "戰役底材"
			if base.Level > 16 {
				kind = "較低等級底材"
			}
			problems = append(problems, fmt.Sprintf("%s 仍是%s %s（需求 %d），角色等級 %d 應換成接近該等級的底材，只改天賦不算重建", slot, kind, name, base.Level, lv))
		}
	}
	if lv >= 60 && lv < 90 {
		if unset := unsetAttributeChoiceNodeIDs(snap); len(unset) > 0 {
			problems = append(problems, "屬性旅行節點尚未覆蓋："+joinInts(unset, "、")+"。請一次 webpob_edit_attribute 傳 nodeIds 設成 str 或 dex")
		}
	}
	for _, w := range unmetAttributeWarnings(snap, LiveCalc{}) {
		switch asString(w["reason"]) {
		case "unmetStrength", "unmetDexterity", "unmetIntelligence",
			"supportStrLimit", "supportDexLimit", "supportIntLimit":
			if d := strings.TrimSpace(asString(w["detailTw"])); d != "" {
				problems = append(problems, d)
			}
		}
	}
	return problems
}

func stageFitsLevel(snap Snapshot) bool {
	return len(stageSetupProblems(snap)) == 0
}

func stageProblemsHint(snap Snapshot) string {
	return stageProblemsHintFor(stageSetupProblems(snap))
}

func stageProblemsHintFor(probs []string) string {
	if len(probs) == 0 {
		return ""
	}
	return "這次不算 1–99 抽查：" + strings.Join(probs, "；") + "。不要只再 edit_level／apply 終局裝。host 不會幫你換成該等級能用的技能或能穿的裝備；看 cannotUseSkills／cannotWearItems 的 unlockLevel／requiredLevel／need／have，立刻 webpob_edit_skill／edit_active／edit_equipment 自己換。請立刻 webpob_edit_passives 把這階段天賦與昇華點到接近 passiveBudget、webpob_edit_gem 把寶石降到該角色能裝備的等級（最高 20，不能把寶石等級設成角色等級）、把裝備換成接近該等級的真實底材與該階段能骰的詞綴（只改天賦不算重建），再 apply。終局裝、20 等寶石、滿昇華、ilvl 65 詞綴、泛稱 Ring 留在 lv12／30／60 不是過渡配裝；上一階段那一套裝備留在更高戰役等級也不算重建。"
}

func stageCannotUseSkills(snap Snapshot) []map[string]any {
	lv := snap.Level
	if lv < 1 {
		lv = 1
	}
	var out []map[string]any
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := lookupSkillGem(g)
			if !skillGemUnlockTooHigh(info, lv) {
				continue
			}
			label := gemNameTW(g)
			if label == "" && info != nil {
				label = strings.TrimSpace(info.ZhTw)
			}
			if label == "" {
				label = strings.TrimSpace(g.NameSpec)
			}
			if label == "" {
				label = strings.TrimSpace(g.SkillID)
			}
			id := ""
			tier := 0
			if info != nil {
				id = info.ID
				tier = info.Tier
			}
			need := gemRequiredLevelForCharacter(info)
			key := id + "|" + label + "|" + strconv.Itoa(need)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, map[string]any{
				"skill":          id,
				"skillTw":        label,
				"gemTier":        tier,
				"unlockLevel":    need,
				"characterLevel": lv,
				"reason":         "gemTierTooHigh",
				"hint":           fmt.Sprintf("技能「%s」約需角色等級 %d，目前只有 %d。請立刻換成解鎖等級 ≤ %d 的技能。host 不會幫你換。", label, need, lv, lv),
			})
		}
	}
	return out
}

func stageCannotWearItems(snap Snapshot) []map[string]any {
	return stageCannotWearItemsCalc(snap, LiveCalc{})
}

func stageCannotWearItemsCalc(snap Snapshot, calc LiveCalc) []map[string]any {
	lv := snap.Level
	if lv < 1 {
		lv = 1
	}
	haveStr, haveDex, haveInt := characterAttributes(snap, calc)
	var out []map[string]any
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		if slot == "" {
			slot = it.Slot
		}
		req := itemRequiredLevel(it)
		if req > lv {
			out = append(out, map[string]any{
				"slot":           slot,
				"reason":         "itemReqLevelTooHigh",
				"requiredLevel":  req,
				"characterLevel": lv,
				"hint":           fmt.Sprintf("%s 需求等級 %d，角色只有 %d。請立刻換成這個等級能穿的底材。host 不會幫你換。", slot, req, lv),
			})
		}
		label, needStr, needDex, needInt := itemAttributeNeedOnBuild(snap, it)
		if label == "" {
			continue
		}
		if needStr > haveStr {
			out = append(out, map[string]any{
				"slot": slot, "reason": "unmetStrength", "need": needStr, "have": haveStr,
				"attr": "str", "characterLevel": lv,
				"hint": fmt.Sprintf("%s 需要 %d 力量，目前只有 %d。請換底材／詞綴或補屬性。host 不會幫你換。", slot, needStr, haveStr),
			})
		}
		if needDex > haveDex {
			out = append(out, map[string]any{
				"slot": slot, "reason": "unmetDexterity", "need": needDex, "have": haveDex,
				"attr": "dex", "characterLevel": lv,
				"hint": fmt.Sprintf("%s 需要 %d 敏捷，目前只有 %d。請換底材／詞綴或補屬性。host 不會幫你換。", slot, needDex, haveDex),
			})
		}
		if needInt > haveInt {
			out = append(out, map[string]any{
				"slot": slot, "reason": "unmetIntelligence", "need": needInt, "have": haveInt,
				"attr": "int", "characterLevel": lv,
				"hint": fmt.Sprintf("%s 需要 %d 智慧，目前只有 %d。請換底材／詞綴或補屬性。host 不會幫你換。", slot, needInt, haveInt),
			})
		}
	}
	return out
}

func itemSlotFingerprint(it Item) string {
	if !itemSlotFilled(it) {
		return ""
	}
	base := itemCatalogBase(it)
	if base == "" {
		base = itemDeclaredBase(it.Lines)
	}
	if base == "" {
		base = itemRareName(it.Lines)
	}
	base = strings.ToLower(strings.TrimSpace(base))
	ilvl := itemDeclaredItemLevel(it)
	var aff []string
	for _, line := range itemExplicitModLines(it.Lines) {
		n := strings.ToLower(strings.TrimSpace(tradify(line)))
		n = strings.ReplaceAll(n, "％", "%")
		if n == "" {
			continue
		}
		aff = append(aff, n)
	}
	sort.Strings(aff)
	return fmt.Sprintf("%s|ilvl=%d|%s", base, ilvl, strings.Join(aff, ";"))
}

func snapshotItemsWearableAt(snap Snapshot, lv int) bool {
	if lv <= 0 {
		return true
	}
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		if !isEquipmentFingerprintSlot(slot) {
			continue
		}
		req := itemRequiredLevel(it)
		if b := itemBaseOf(it); b != nil && b.Level > req {
			req = b.Level
		}
		if req > lv {
			return false
		}
	}
	return true
}

func isEquipmentFingerprintSlot(slot string) bool {
	switch slot {
	case "Helmet", "Body Armour", "Gloves", "Boots", "Weapon 1", "Weapon 2", "Amulet", "Belt", "Ring 1", "Ring 2":
		return true
	default:
		return false
	}
}

func equipmentSetFingerprint(snap Snapshot) string {
	var parts []string
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if !isEquipmentFingerprintSlot(slot) {
			continue
		}
		fp := itemSlotFingerprint(it)
		if fp == "" {
			continue
		}
		parts = append(parts, slot+":"+fp)
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func (s *MCPSession) slotsUnchangedFromEarlierStage(snap Snapshot) []map[string]any {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	type hit struct {
		from int
		base string
	}
	best := map[string]hit{}
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if !isEquipmentFingerprintSlot(slot) {
			continue
		}
		fp := itemSlotFingerprint(it)
		if fp == "" {
			continue
		}
		for lv, prev := range s.stageSnaps {
			if lv >= snap.Level {
				continue
			}
			if !snapshotItemsWearableAt(prev, lv) {
				continue
			}
			prevFP := itemSlotFingerprint(slotItem(prev, slot))
			if prevFP == "" || prevFP != fp {
				continue
			}
			base := itemCatalogBase(it)
			if base == "" {
				base = fp
			}
			if cur, ok := best[slot]; !ok || lv > cur.from {
				best[slot] = hit{from: lv, base: base}
			}
		}
	}
	if len(best) == 0 {
		return nil
	}
	slots := make([]string, 0, len(best))
	for slot := range best {
		slots = append(slots, slot)
	}
	sort.Strings(slots)
	out := make([]map[string]any, 0, len(slots))
	for _, slot := range slots {
		h := best[slot]
		out = append(out, map[string]any{
			"slot":      slot,
			"base":      h.base,
			"fromLevel": h.from,
		})
	}
	return out
}

func slotCarriedFromEarlierStage(row map[string]any, snap Snapshot) bool {
	from := asInt(row["fromLevel"])
	if from <= 0 {
		return false
	}
	slot := asString(row["slot"])
	it := slotItem(snap, slot)
	itemLv := itemRequiredLevel(it)
	if b := itemBaseOf(it); b != nil && b.Level > itemLv {
		itemLv = b.Level
	}
	if itemLv > from {
		return false
	}
	if snap.Level >= 90 {
		ok, _ := campaignLeftoverItem(snap, it)
		return ok
	}
	ok, _ := campaignLeftoverItem(snap, it)
	return ok
}

func (s *MCPSession) gearUnchangedFromLevel(snap Snapshot) int {
	if s == nil {
		return 0
	}
	fp := equipmentSetFingerprint(snap)
	if fp == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	from := 0
	for lv, prev := range s.stageSnaps {
		if lv >= snap.Level {
			continue
		}
		if !snapshotItemsWearableAt(prev, lv) {
			continue
		}
		if equipmentSetFingerprint(prev) == fp && lv > from {
			from = lv
		}
	}
	return from
}

func (s *MCPSession) stageSetupProblemsHere(snap Snapshot) []string {
	calc := LiveCalc{}
	if s != nil {
		calc = sessionCalc(s)
	}
	return s.stageSetupProblemsWithCalc(snap, calc)
}

func (s *MCPSession) stageSetupProblemsWithCalc(snap Snapshot, calc LiveCalc) []string {
	probs := stageSetupProblems(snap)
	if calc.Available || liveAttributesReported(calc) {
		probs = appendUnmetAndGaps(probs, snap, calc)
	}
	if s == nil {
		return probs
	}
	if from := s.gearUnchangedFromLevel(snap); from > 0 {
		probs = append(probs, fmt.Sprintf("裝備仍是 %d 級那一套，只改天賦不算這個階段重建", from))
	}
	for _, row := range s.slotsUnchangedFromEarlierStage(snap) {
		if !slotCarriedFromEarlierStage(row, snap) {
			continue
		}
		slot := asString(row["slot"])
		base := asString(row["base"])
		from := asInt(row["fromLevel"])
		if slot == "" || from <= 0 {
			continue
		}
		probs = append(probs, fmt.Sprintf("%s 仍是 %d 級的 %s，這個階段要把武器／腰帶／護符／戒指也換成該等級底材，不要只換護甲", slot, from, base))
	}
	if spiritOverReserved(snap, calc) {
		reserved := spiritReservedAmount(calc)
		probs = append(probs, fmt.Sprintf("精魂超額保留：已保留 %.0f / 上限 %.0f（剩餘 %.0f）", reserved, calc.Spirit, calc.UnreservedSpirit))
	}
	if d := dpsZeroComplianceProblem(snap, calc); d != "" {
		probs = append(probs, d)
	}
	if s != nil && s.endgameWeakerThanMeasuredStage() {
		probs = append(probs, s.endgameWeakerThanStageProblem())
	}
	return probs
}

func dpsZeroComplianceProblem(snap Snapshot, calc LiveCalc) string {
	if mainSkillID(snap) == "" {
		return ""
	}
	if !calc.Available || !calcLooksLive(calc) || calc.DPS != 0 {
		return ""
	}
	if unk := unknownItemBases(snap); len(unk) > 0 {
		var parts []string
		for _, u := range unk {
			parts = append(parts, fmt.Sprintf("%s:%s", asString(u["slot"]), asString(u["base"])))
		}
		return fmt.Sprintf("主技能已設定但 DPS 為 0（偵測到非真實底材：%s）。請用真實 PoE2 英文底材重寫裝備，再重新 webpob_apply。", strings.Join(parts, "、"))
	}
	return "主技能已設定但 DPS 為 0。請核對武器類型是否符合主技能、雙手武器是否重複寫進 Weapon 2、底材是否為真實 PoE2 物品，以及主動技能是否啟用。"
}

func jewelleryLeftoverProblemLine(p string) bool {
	for _, prefix := range []string{"Amulet ", "Belt ", "Ring 1 ", "Ring 2 "} {
		if strings.HasPrefix(p, prefix) && (strings.Contains(p, "仍是") || strings.Contains(p, "戰役底材") || strings.Contains(p, "較低等級底材")) {
			return true
		}
	}
	return false
}

func campaignGearHintIsJewelleryOnly(snap Snapshot, p string) bool {
	hint := campaignGearHint(snap)
	if hint == "" || p != hint {
		return false
	}
	left := campaignGearLeft(snap)
	if len(left) == 0 {
		return false
	}
	for _, row := range left {
		switch asString(row["slot"]) {
		case "Amulet", "Belt", "Ring 1", "Ring 2":
		default:
			return false
		}
	}
	return true
}

func isJewelleryOnlyLeftoverProblem(p string, snap Snapshot) bool {
	return jewelleryLeftoverProblemLine(p) || campaignGearHintIsJewelleryOnly(snap, p)
}

func (s *MCPSession) stageBlocksMeasurement(snap Snapshot) bool {
	calc := LiveCalc{}
	if s != nil {
		calc = sessionCalc(s)
	}
	return s.stageBlocksMeasurementCalc(snap, calc)
}

func (s *MCPSession) stageBlocksMeasurementCalc(snap Snapshot, calc LiveCalc) bool {
	if len(stageCannotUseSkills(snap)) > 0 {
		return true
	}
	if len(stageCannotWearItemsCalc(snap, calc)) > 0 {
		return true
	}
	for _, p := range s.stageSetupProblemsWithCalc(snap, calc) {
		if isJewelleryOnlyLeftoverProblem(p, snap) {
			continue
		}
		return true
	}
	return false
}

func appendUnmetAndGaps(probs []string, snap Snapshot, calc LiveCalc) []string {
	seen := map[string]bool{}
	for _, p := range probs {
		seen[p] = true
	}
	for _, w := range unmetAttributeWarnings(snap, calc) {
		switch asString(w["reason"]) {
		case "unmetStrength", "unmetDexterity", "unmetIntelligence",
			"supportStrLimit", "supportDexLimit", "supportIntLimit":
			d := strings.TrimSpace(asString(w["detailTw"]))
			if d == "" || seen[d] {
				continue
			}
			probs = append(probs, d)
			seen[d] = true
		}
	}
	for _, gap := range campaignCombatGaps(snap, calc) {
		if seen[gap] {
			continue
		}
		probs = append(probs, gap)
		seen[gap] = true
	}
	return probs
}

func jewelleryLeftoverMeasureHint(snap Snapshot, probs []string) string {
	var named []string
	for _, p := range probs {
		if isJewelleryOnlyLeftoverProblem(p, snap) {
			named = append(named, p)
		}
	}
	if len(named) == 0 {
		return ""
	}
	return "這次已量過這個階段。仍請換成接近該等級的護符／戒指／腰帶：" + strings.Join(named, "；") + "。不要把 leftover 護符當成沒抽查。"
}

func (s *MCPSession) stageFitsHere(snap Snapshot) bool {
	if s == nil {
		return stageFitsLevel(snap)
	}
	return len(s.stageSetupProblemsHere(snap)) == 0
}

func (s *MCPSession) attachStageFit(out map[string]any, snap Snapshot) {
	calc := LiveCalc{}
	if s != nil {
		calc = sessionCalc(s)
	}
	s.attachStageFitCalc(out, snap, calc)
}

func (s *MCPSession) attachStageFitCalc(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	probs := s.stageSetupProblemsWithCalc(snap, calc)
	out["stageFitsLevel"] = len(probs) == 0
	if len(probs) > 0 {
		out["stageProblems"] = probs
	}
	skills := stageCannotUseSkills(snap)
	if len(skills) > 0 {
		out["cannotUseSkills"] = skills
		out["replaceThese"] = true
	}
	items := stageCannotWearItemsCalc(snap, calc)
	if len(items) > 0 {
		out["cannotWearItems"] = items
		out["replaceThese"] = true
	}
	out["compliant"] = len(probs) == 0 && len(skills) == 0 && len(items) == 0
	if maxAscendancyForLevel(snap.Level) >= 2 && displayedAscendancyCount(snap) == 0 {
		out["ascendancyUnallocated"] = true
	}
	if disconnected := allocatedDisconnectedIDs(snap); len(disconnected) > 0 {
		out["disconnectedPassives"] = disconnected
	}
	if len(probs) > 0 {
		out["complianceProblems"] = append([]string(nil), probs...)
		const stageNoncompliantTail = "離開這階段或對玩家說做完之前，先自己換成這個等級能用的技能／能穿的裝備，再 webpob_calc 或 webpob_audit_build 核對。host 不會幫你換，也不會擋住 webpob_edit_level。"
		prev := asString(out["hint"])
		var fresh []string
		for _, p := range probs {
			p = strings.TrimSpace(p)
			if p == "" || strings.Contains(prev, p) {
				continue
			}
			fresh = append(fresh, p)
		}
		if len(fresh) > 0 {
			extra := "這次檢查不合規：" + strings.Join(fresh, "；") + "。" + stageNoncompliantTail
			if prev == "" {
				out["hint"] = extra
			} else {
				out["hint"] = prev + " " + extra
			}
		} else if prev != "" && !strings.Contains(prev, "這次檢查不合規") && !strings.Contains(prev, stageNoncompliantTail) {
			out["hint"] = prev + " " + stageNoncompliantTail
		}
	}
	if note := s.unmeasuredCurrentStageNoteFor(snap); note != "" {
		out["unmeasuredCurrentStage"] = true
		out["stageMeasured"] = false
		if prev := asString(out["hint"]); prev == "" {
			out["hint"] = note
		} else if !strings.Contains(prev, "不算 1–99 抽查") {
			out["hint"] = prev + " " + note
		}
	}
	if from := s.gearUnchangedFromLevel(snap); from > 0 {
		out["gearUnchangedFromStage"] = from
	}
	if slots := s.slotsUnchangedFromEarlierStage(snap); len(slots) > 0 {
		out["slotsUnchangedFromStage"] = slots
	}
}

func typeBlocksOffhand(t string) bool {
	low := strings.ToLower(strings.TrimSpace(t))
	switch low {
	case "crossbow", "staff", "quarterstaff", "two hand mace", "two hand sword", "two hand axe":
		return true
	default:
		return strings.Contains(low, "crossbow")
	}
}

func weaponBlocksOffhand(snap Snapshot) bool {
	it := slotItem(snap, "Weapon 1")
	if !itemSlotFilled(it) {
		return false
	}
	if b := itemBaseOf(it); b != nil {
		if b.Type == "Bow" {
			return false
		}
		if typeBlocksOffhand(b.Type) || (b.TwoHanded && b.Type != "Bow") {
			return true
		}
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n"))
	for _, k := range []string{
		"crossbow", "quarterstaff", "two hand", "two-hand", "twohanded",
		"雙手", "十字弓", "長杖", "細杖",
	} {
		if strings.Contains(blob, k) {
			return true
		}
	}
	if strings.Contains(blob, "staff") && !strings.Contains(blob, "wand") {
		return true
	}
	return false
}

func offhandPermitted(main, off Item) bool {
	if !itemSlotFilled(off) {
		return true
	}
	if !itemSlotFilled(main) {
		return true
	}
	mb := itemBaseOf(main)
	ob := itemBaseOf(off)
	if mb != nil && strings.EqualFold(mb.Type, "Bow") {
		return ob != nil && strings.EqualFold(ob.Type, "Quiver")
	}
	if mb != nil && (typeBlocksOffhand(mb.Type) || (mb.TwoHanded && !strings.EqualFold(mb.Type, "Bow"))) {
		return false
	}
	if weaponBlocksOffhand(Snapshot{Items: []Item{{Slot: "Weapon 1", Lines: main.Lines}}}) {
		return false
	}
	if ob != nil && (typeBlocksOffhand(ob.Type) || ob.TwoHanded) {
		return false
	}
	return true
}

func sanitizeTwoHandedOffhand(s Snapshot) (Snapshot, []string) {
	main := slotItem(s, "Weapon 1")
	off := slotItem(s, "Weapon 2")
	if offhandPermitted(main, off) {
		return s, nil
	}
	var dropped []string
	if itemSlotFilled(off) {
		if label := itemWindowLabel(off); label != "" {
			dropped = append(dropped, label)
		} else {
			dropped = append(dropped, "Weapon 2")
		}
	}
	return removeItemSlot(s, "Weapon 2"), dropped
}

func itemLooksLikeQuiver(it Item) bool {
	if b := itemBaseOf(it); b != nil && strings.EqualFold(b.Type, "Quiver") {
		return true
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n") + " " + it.Slot)
	return strings.Contains(blob, "quiver") || strings.Contains(blob, "箭袋")
}

func itemLooksLikeCrossbow(it Item) bool {
	if b := itemBaseOf(it); b != nil && typeBlocksOffhand(b.Type) && strings.Contains(strings.ToLower(b.Type), "crossbow") {
		return true
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n"))
	return strings.Contains(blob, "crossbow") || strings.Contains(blob, "十字弓") || strings.Contains(blob, "十字弩")
}

func illegalOffhandWarning(main, off Item) map[string]any {
	if offhandPermitted(main, off) {
		return nil
	}
	mainName := itemCatalogBase(main)
	if mainName == "" {
		mainName = itemDeclaredBase(main.Lines)
	}
	offName := itemCatalogBase(off)
	if offName == "" {
		offName = itemDeclaredBase(off.Lines)
	}
	reason := "twoHandedOffhand"
	detail := "主手是雙手武器，PoE2 不能再裝備副手。Weapon 1 已是 " + mainName + "，不要再寫 Weapon 2（" + offName + "）。雙手武器只放 Weapon 1。"
	if itemLooksLikeCrossbow(main) && itemLooksLikeQuiver(off) {
		reason = "crossbowNoQuiver"
		detail = "十字弓是雙手武器，PoE2 不能裝備箭袋。Weapon 1 已是 " + mainName + "，不要再寫 Weapon 2（" + offName + "）。十字弓只放 Weapon 1，箭袋只能配弓。"
	} else if itemLooksLikeCrossbow(main) {
		reason = "crossbowNoQuiver"
		detail = "十字弓是雙手武器，PoE2 不能裝備副手／箭袋。Weapon 1 已是 " + mainName + "，不要再寫 Weapon 2（" + offName + "）。"
	}
	return map[string]any{
		"reason":   reason,
		"slot":     "Weapon 2",
		"detailTw": detail,
		"from":     offName,
		"to":       "",
	}
}

func dropIllegalOffhands(items []Item) ([]Item, []map[string]any) {
	if len(items) == 0 {
		return items, nil
	}
	var main Item
	for _, it := range items {
		if normalizeEquipmentSlot(it.Slot) == "Weapon 1" {
			main = it
			break
		}
	}
	if !itemSlotFilled(main) {
		return items, nil
	}
	kept := make([]Item, 0, len(items))
	var warns []map[string]any
	for _, it := range items {
		if normalizeEquipmentSlot(it.Slot) != "Weapon 2" {
			kept = append(kept, it)
			continue
		}
		if w := illegalOffhandWarning(main, it); w != nil {
			warns = append(warns, w)
			continue
		}
		kept = append(kept, it)
	}
	return kept, warns
}

func resGaps(c LiveCalc) map[string]float64 {
	if !c.Available {
		return map[string]float64{}
	}
	gaps := map[string]float64{}
	add := func(name string, have float64) {
		if have < elementalResCap {
			gaps[name] = elementalResCap - have
		}
	}
	add("fire", c.FireRes)
	add("cold", c.ColdRes)
	add("lightning", c.LightningRes)
	return gaps
}

func windowResGaps(snap Snapshot, c LiveCalc) map[string]float64 {
	if snap.Level < 65 {
		return map[string]float64{}
	}
	gaps := resGaps(c)
	if snap.Level >= 80 && c.Available && c.ChaosRes < elementalResCap {
		gaps["chaos"] = elementalResCap - c.ChaosRes
	}
	return gaps
}

func endgameOutputLow(snap Snapshot, calc LiveCalc) bool {
	return false
}

func endgameChaosOpen(snap Snapshot, calc LiveCalc) bool {
	return snap.Level >= 80 && calc.Available && calc.ChaosRes < elementalResCap
}

func endgameDefenseLayers(calc LiveCalc) map[string]any {
	if !calc.Available {
		return nil
	}
	return map[string]any{
		"life":         calc.Life,
		"energyShield": calc.EnergyShield,
		"armour":       calc.Armour,
		"evasion":      calc.Evasion,
		"block":        calc.Block,
		"effectiveHP":  calc.EffectiveHP,
	}
}

func endgameDefenseThin(snap Snapshot, calc LiveCalc) bool {
	return false
}

func liveCalcJSON(c LiveCalc) map[string]any {
	return liveWindowCalcJSON(Snapshot{}, c)
}

func liveWindowCalcJSON(snap Snapshot, c LiveCalc) map[string]any {
	out := map[string]any{
		"available":        c.Available,
		"dps":              c.DPS,
		"life":             c.Life,
		"energyShield":     c.EnergyShield,
		"effectiveHP":      c.EffectiveHP,
		"fireRes":          c.FireRes,
		"coldRes":          c.ColdRes,
		"lightningRes":     c.LightningRes,
		"chaosRes":         c.ChaosRes,
		"armour":           c.Armour,
		"evasion":          c.Evasion,
		"block":            c.Block,
		"speed":            c.Speed,
		"cooldown":         c.Cooldown,
		"projectiles":      c.Projectiles,
		"hitDps":           c.HitDPS,
		"averageHit":       c.AverageHit,
		"hitChance":        c.HitChance,
		"spirit":           c.Spirit,
		"spiritReserved":   spiritReservedAmount(c),
		"spiritUnreserved": c.UnreservedSpirit,
		"spiritRemaining":  c.UnreservedSpirit,
		"str":              c.Str,
		"dex":              c.Dex,
		"int":              c.Int,
		"resGaps":          windowResGaps(snap, c),
	}
	if c.ResOverCapKnown {
		out["fireResOverCap"] = c.FireResOverCap
		out["coldResOverCap"] = c.ColdResOverCap
		out["lightningResOverCap"] = c.LightningResOverCap
		out["fireResUncapped"] = c.FireRes + c.FireResOverCap
		out["coldResUncapped"] = c.ColdRes + c.ColdResOverCap
		out["lightningResUncapped"] = c.LightningRes + c.LightningResOverCap
	}
	return out
}

func (h *Hub) liveCalc() LiveCalc {
	if h == nil {
		return LiveCalc{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lastCalc.Available {
		return h.lastCalc
	}
	if h.lastDPSValid {
		return LiveCalc{Available: true, DPS: h.lastDPS}
	}
	return LiveCalc{}
}

func (s *MCPSession) attachLiveFeedback(out map[string]any, snap Snapshot) map[string]any {
	if out == nil {
		out = map[string]any{}
	}
	empty := emptyCoreSlots(snap)
	out["emptySlots"] = empty
	warns := skillWarnings(snap)
	if len(warns) > 0 {
		out["skillWarnings"] = warns
	} else {
		delete(out, "skillWarnings")
	}
	if merged := mergeWarningMaps(warningMaps(out["itemWarnings"]), itemAffixWarningsWithCalc(snap, sessionCalc(s))); len(merged) > 0 {
		out["itemWarnings"] = merged
	} else {
		delete(out, "itemWarnings")
	}
	attachGearTiers(out, snap)
	calc := sessionCalc(s)
	calcJSON := liveWindowCalcJSON(snap, calc)
	if s != nil && s.calcNeedsRefresh() {
		for _, k := range []string{"dps", "life", "energyShield", "effectiveHP", "fireRes", "coldRes", "lightningRes", "chaosRes", "armour", "evasion", "block", "speed", "hitDps", "averageHit", "hitChance", "spirit", "spiritReserved", "spiritUnreserved", "spiritRemaining", "spiritSummary", "str", "dex", "int", "resGaps"} {
			delete(out, k)
			delete(calcJSON, k)
		}
		calcJSON["stale"] = true
		calcJSON["quoteTheseNumbers"] = false
		out["calcStale"] = true
		out["quoteTheseNumbers"] = false
		staleNote := "calcStale=true。這個 calc／appliedWindow 的 DPS／抗性不是最後一次寫入後的視窗。對玩家說明請用目前 items（含稀有名）／emptySlots／已配置天賦／昇華。數字要先 webpob_apply 再 webpob_calc，不要報更早一次 apply 的生命／抗性／空欄。"
		prev := strings.TrimSpace(asString(out["hint"]))
		if prev == "" {
			out["hint"] = staleNote
		} else if !strings.Contains(prev, "calcStale") {
			out["hint"] = prev + " " + staleNote
		}
	} else if calc.Available {
		calcJSON["quoteTheseNumbers"] = true
		out["quoteTheseNumbers"] = true
	}
	out["calc"] = calcJSON
	if s != nil {
		if win := s.appliedWindowJSON(); len(win) > 0 {
			out["appliedWindow"] = win
			if asBool(win["appliedWindowNotCurrentLevel"]) {
				out["quoteTheseNumbers"] = false
				calcJSON["quoteTheseNumbers"] = false
				out["calc"] = calcJSON
			}
		}
	}
	out["skillGroups"] = skillGroupsJSON(snap)
	out["allocatedPassives"] = displayedPassiveCount(snap)
	out["passiveBudget"] = displayedPassiveBudget(snap.Level)
	out["unspentPassives"] = unspentPassiveCount(snap)
	attachStageCompletenessFacts(out, snap, calc)
	out["ascendancyUsed"] = displayedAscendancyCount(snap)
	out["ascendancyBudget"] = maxAscendancyForLevel(snap.Level)
	out["unspentAscendancy"] = unspentAscendancyCount(snap)
	attachAllocatedAscendancyNotables(out, snap)
	attachEquippedSpiritSkillEffects(out, snap)
	attachEquippedSupportEffects(out, snap)
	attachEquippedUniqueEffects(out, snap)
	attachMainSkillBaseFacts(out, snap)
	if s == nil || !s.calcNeedsRefresh() {
		attachSpiritSummary(out, snap, calc)
	}
	attachSocketedJewelFacts(out, snap)
	attachEquippedActiveSkillsTW(out, snap)
	if s != nil {
		s.attachSessionProgress(out)
		s.attachUnappliedDraftHint(out)
	}
	if s != nil {
		s.mu.Lock()
		prev := s.lastCalc
		s.lastCalc = calc
		s.mu.Unlock()
		if prev.Available && calc.Available {
			out["calcDelta"] = map[string]any{
				"dps":          calc.DPS - prev.DPS,
				"life":         calc.Life - prev.Life,
				"effectiveHP":  calc.EffectiveHP - prev.EffectiveHP,
				"fireRes":      calc.FireRes - prev.FireRes,
				"coldRes":      calc.ColdRes - prev.ColdRes,
				"lightningRes": calc.LightningRes - prev.LightningRes,
			}
		}
	}
	if s != nil {
		s.attachSpiritReservation(out, snap)
	}
	// Restoring a saved stage recalculates that stage, but apply/calc are the
	// only tools that used to attach bossBenchmark. Without a fresh block here,
	// the model quotes the previous stage's bossBenchmark (Lv.90) as Lv.99.
	if asBool(out["restoredStage"]) && asBool(out["restoredCalcFresh"]) && calcLooksLive(calc) && (s == nil || !s.calcNeedsRefresh()) {
		attachBossBenchmark(out, snap, calc)
		if bb, ok := out["bossBenchmark"].(map[string]any); ok {
			bb["forLevel"] = snap.Level
			bb["noteTw"] = fmt.Sprintf("這是還原後等級 %d 目前視窗的頭目對照，不是離開前那個等級的 bossBenchmark。回覆終局頭目存活時用這一塊。", snap.Level)
		}
	}
	cwarns := calcWarnings(snap, calc)
	if s != nil {
		s.noteTestedUniqueItems(snap)
		cwarns = s.dropExploredUniquesWarning(cwarns)
	}
	if s != nil && s.endgameWeakerThanMeasuredStage() {
		cmp := s.stageDPSComparison()
		warn := map[string]any{
			"reason":         "endgameWeakerThanStage",
			"detailTw":       s.endgameWeakerThanStageProblem(),
			"higherDPSStage": cmp.PeakLevel,
			"higherDPS":      cmp.PeakDPS,
		}
		if diff := s.strongerStageDiff(cmp.PeakLevel); len(diff) > 0 {
			warn["strongerStageDiff"] = diff
		}
		cwarns = append(cwarns, warn)
	}
	if s != nil && s.endgameEHPWeakerThanMeasuredStage() {
		cmp := s.stageEHPComparison()
		cwarns = append(cwarns, map[string]any{
			"reason":         "endgameEHPWeakerThanStage",
			"detailTw":       fmt.Sprintf("目前 %d 級有效生命 %.0f 低於已量測的 %d 級有效生命 %.0f。終局有效生命比更低等級的快照弱。", cmp.CurrentLevel, cmp.CurrentEHP, cmp.PeakLevel, cmp.PeakEHP),
			"higherEHPStage": cmp.PeakLevel,
			"higherEHP":      cmp.PeakEHP,
		})
	}
	s.attachEndgameCeilingFacts(out, snap, calc)
	if len(cwarns) > 0 {
		out["calcWarnings"] = cwarns
	} else {
		delete(out, "calcWarnings")
	}
	attachNearestJewelSocketFacts(out, snap, cwarns)
	unknown := unknownItemBases(snap)
	if len(unknown) > 0 {
		out["unknownItemBases"] = unknown
	} else {
		delete(out, "unknownItemBases")
	}
	summary := map[string]any{
		"emptySlots": empty,
		"calc":       out["calc"],
	}
	if len(warns) > 0 {
		summary["skillWarnings"] = warns
	}
	if len(cwarns) > 0 {
		summary["calcWarnings"] = cwarns
	}
	if len(unknown) > 0 {
		summary["unknownItemBases"] = unknown
	}
	if affix, ok := out["itemWarnings"]; ok {
		summary["itemWarnings"] = affix
	}
	out["treeFitsLevel"] = treeFitsLevel(snap)
	probs := stageSetupProblems(snap)
	if s != nil {
		s.attachStageFit(out, snap)
		probs = s.stageSetupProblemsHere(snap)
	} else {
		out["stageFitsLevel"] = stageFitsLevel(snap)
		if len(probs) > 0 {
			out["stageProblems"] = probs
		}
	}
	if len(probs) > 0 {
		summary["stageProblems"] = probs
		if _, ok := out["hint"]; !ok {
			out["hint"] = stageProblemsHintFor(probs)
		}
	}
	if o := samplePackageOverlap(snap); o != "" {
		out["sampleOverlap"] = o
		summary["sampleOverlap"] = o
		if _, ok := out["hint"]; !ok {
			out["hint"] = o
		}
	}
	if w := treeHarmWarnings(snap); len(w) > 0 {
		out["treeWarnings"] = w
		summary["treeWarnings"] = w
		if _, ok := out["hint"]; !ok {
			out["hint"] = asString(w[0]["detailTw"])
		}
	}
	out["summary"] = summary
	if hint := liveFeedbackHint(empty, warns, snap, calc, cwarns, unknown); hint != "" {
		if _, ok := out["hint"]; !ok {
			out["hint"] = hint
		}
	}
	if s != nil {
		if extra := s.stageDPSWorkHint(); extra != "" {
			prev := strings.TrimSpace(asString(out["hint"]))
			if prev == "" {
				out["hint"] = extra
			} else if !strings.Contains(prev, "endgameWeakerThanStage") {
				out["hint"] = prev + " " + extra
			}
		}
		if extra := s.stageEHPWorkHint(); extra != "" {
			prev := strings.TrimSpace(asString(out["hint"]))
			if prev == "" {
				out["hint"] = extra
			} else if !strings.Contains(prev, "有效生命") {
				out["hint"] = prev + " " + extra
			}
		}
		if !s.endgameNeedsPhase1Work() {
			if extra := s.missingLevel1RouteNote(); extra != "" {
				prev := strings.TrimSpace(asString(out["hint"]))
				if prev == "" {
					out["hint"] = extra
				} else if !strings.Contains(prev, extra) {
					out["hint"] = prev + " " + extra
				}
			}
		}
		if extra := endgameWindowWorkHint(snap, calc); extra != "" {
			prev := strings.TrimSpace(asString(out["hint"]))
			if prev == "" {
				out["hint"] = extra
			} else if !strings.Contains(prev, extra) {
				out["hint"] = prev + " " + extra
			}
		}
		s.attachStaleBuildNotes(out, snap, calc)
	}
	attachAttributeShortfall(out, snap, calc)
	attachSupportLimitFix(out, snap, calc)
	if h := asString(out["hint"]); h != "" {
		out["hint"] = dedupeHintText(h)
	}
	return out
}

func normalizeHintClause(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "。；;,. ")
	s = strings.Join(strings.Fields(s), " ")
	for _, prefix := range []string{"這次檢查不合規：", "這次不算 1–99 抽查："} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			s = strings.TrimSpace(rest)
			break
		}
	}
	return s
}

func dedupeHintText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var parts []string
	var buf strings.Builder
	flush := func() {
		part := strings.TrimSpace(buf.String())
		buf.Reset()
		if part != "" {
			parts = append(parts, part)
		}
	}
	for _, r := range s {
		if r == '。' || r == '；' || r == '\n' {
			flush()
			continue
		}
		buf.WriteRune(r)
	}
	flush()
	if len(parts) == 0 {
		return ""
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		norm := normalizeHintClause(part)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, part)
	}
	if len(out) == 0 {
		return s
	}
	return strings.Join(out, "。") + "。"
}

func appendWorkHint(out map[string]any, extra string) {
	extra = strings.TrimSpace(extra)
	if out == nil || extra == "" {
		return
	}
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = extra
		return
	}
	if strings.Contains(prev, extra) {
		return
	}
	out["hint"] = prev + " " + extra
}

func liveFeedbackHint(empty []string, warns []map[string]any, snap Snapshot, calc LiveCalc, cwarns []map[string]any, unknown []map[string]any) string {
	var parts []string
	if len(empty) > 0 {
		parts = append(parts, "emptySlots 仍空："+strings.Join(empty, "、")+"。請用真實 PoE2 底材／傳奇與詞綴填滿所有核心欄位，不要只放 4 件占位。")
	}
	if len(warns) > 0 {
		sawSupport := false
		for _, w := range warns {
			switch asString(w["reason"]) {
			case "classMismatch":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "主技能與職業不符"
				}
				parts = append(parts, "skillWarnings classMismatch："+detail+" 請立刻用 webpob_edit_skill 或 webpob_new_build 換成該職業能用、也符合玩家要求的技能。")
			case "copiedSample":
				// Copy detection is not a loop driver. Study facts already named unused interactions.
			case "areaReduced":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "有輔助在縮小範圍技能的範圍。"
				}
				parts = append(parts, "skillWarnings areaReduced："+detail)
			case "tooManySupports":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "技能組輔助數量超過寶石插槽。"
				}
				parts = append(parts, "skillWarnings tooManySupports："+detail)
			default:
				sawSupport = true
			}
		}
		if sawSupport {
			parts = append(parts, "skillWarnings：有輔助的 requireSkillTypes／tags 與主動技能不符，或把主動／精魂技能當成輔助。請立刻換成匹配該技能標籤的輔助，主動技能改用 webpob_edit_active。")
		}
	}
	if calc.Available {
		if gaps := windowResGaps(snap, calc); len(gaps) > 0 {
			parts = append(parts, resistHeadroomHint(snap, calc, gaps))
		}
	}
	if len(cwarns) > 0 {
		if calcWarningHas(cwarns, "rateCollapsed") || calcWarningHas(cwarns, "cooldownSupport") {
			parts = append(parts, "calcWarnings：主技能頻率被冷卻或輔助壓垮（常見約 0.13/s）。立刻換掉加冷卻的輔助（例如新星投射物 II），再 webpob_calc；兩位數 DPS 不是完成的 90/99 配裝。")
		} else if calcWarningHas(cwarns, "dpsTooLow") {
			parts = append(parts, "calcWarnings：90/99 級主技能 DPS 只有兩位數。這套還沒完成，請改輔助／武器／天賦後再 calc。")
		} else if calcWarningHas(cwarns, "endgameDefenseThin") {
			parts = append(parts, "calcWarnings：終局防禦層偏薄（能量護盾／格擋／護甲／閃避／生命）。DPS 達不達角色等級×100 不是做完的定義，請繼續改裝備／天賦把防禦層拉起來。")
		} else if calcWarningHas(cwarns, "endgameOutputLow") {
			parts = append(parts, "calcWarnings：終局 DPS 還是視窗上的低輸出。這是視窗事實，不是完成定義。請繼續改裝備／天賦／輔助把輸出和防禦層一起拉上去。")
		} else if calcWarningHas(cwarns, "endgameWeakerThanStage") {
			parts = append(parts, "calcWarnings：終局 DPS 低於已量測的較低等級。把較強那一套帶回 Lv.99。")
		} else {
			used := false
			for _, w := range cwarns {
				reason := strings.TrimSpace(asString(w["reason"]))
				if reason == "" {
					continue
				}
				detail := strings.TrimSpace(asString(w["detailTw"]))
				if detail == "" {
					detail = reason
				}
				parts = append(parts, "calcWarnings "+reason+"："+detail)
				used = true
			}
			if !used {
				parts = append(parts, "calcWarnings：視窗回報了計算警告。")
			}
		}
	}
	if len(unknown) > 0 {
		parts = append(parts, "unknownItemBases：有裝備底材不在 WebPoB 資料庫，武器傷害／護甲會是 0。請改用真實 PoE2 底材（見 resolvedBases）。")
	}
	return strings.Join(parts, " ")
}

func skillWarnings(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, grp := range snap.Skills {
		var active *GemInfo
		var activeGem Gem
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info != nil {
				active = info
				activeGem = g
				break
			}
		}
		if active == nil {
			continue
		}
		if n := groupSupportCount(grp); n > skillSupportSlotLimit(active) {
			limit := skillSupportSlotLimit(active)
			out = append(out, map[string]any{
				"skill":    activeGem.SkillID,
				"skillTw":  displayNameTW(active),
				"count":    n,
				"limit":    limit,
				"reason":   "tooManySupports",
				"detailTw": fmt.Sprintf("%s 這組掛了 %d 個輔助，超過技能寶石允許的 %d 個插槽。請拿掉多的輔助，不要把 6 連當成有效。", displayNameTW(active), n, limit),
			})
		}
		for _, g := range grp.Gems {
			if gemIDsEqual(g.SkillID, activeGem.SkillID) {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info == nil {
				continue
			}
			if !isSupportGem(g) && !strings.EqualFold(info.Cat, "support") && !strings.EqualFold(info.Kind, KindSupport) {
				out = append(out, map[string]any{
					"skill":     activeGem.SkillID,
					"skillTw":   displayNameTW(active),
					"support":   g.SkillID,
					"supportTw": displayNameTW(info),
					"reason":    "notSupportGem",
					"detailTw":  displayNameTW(info) + " 是主動／精魂持續技能，不是輔助寶石。請用 webpob_edit_active 放到獨立技能組，並換成真正匹配主技能 tags 的輔助。",
				})
				continue
			}
			if !isSupportGem(g) {
				continue
			}
			reason := ""
			if supportExcluded(info, active) {
				reason = "excludedTypes"
			} else if len(supportReqTypes(info)) > 0 && !supportMatches(info, active) {
				reason = "requireSkillTypes"
			}
			if reason == "" && skillIsArea(active) && supportReducesArea(info) {
				reason = "areaReduced"
			}
			if reason == "" {
				continue
			}
			row := map[string]any{
				"skill":     activeGem.SkillID,
				"skillTw":   displayNameTW(active),
				"support":   g.SkillID,
				"supportTw": displayNameTW(info),
				"reason":    reason,
			}
			if reason == "areaReduced" {
				row["detailTw"] = displayNameTW(info) + " 會縮小範圍。主技能 " + displayNameTW(active) + " 是範圍技能；範圍清圖不要掛縮小範圍的輔助，請換成放大範圍或傷害機制匹配的輔助。"
			}
			out = append(out, row)
		}
	}
	if main := LookupGem(mainSkillID(snap)); main != nil && !skillUsableByClass(main, snap.ClassName) {
		out = append(out, map[string]any{
			"skill":    main.ID,
			"skillTw":  displayNameTW(main),
			"class":    snap.ClassName,
			"reason":   "classMismatch",
			"detailTw": displayNameTW(main) + " 只能給 " + strings.Join(main.Cls, "、") + " 用，不是 " + snap.ClassName + " 的技能。傭兵範圍攻擊請改用傭兵能用的範圍技能（用 webpob_read_description 查傭兵可用的範圍技能再比較），不要用戰士錘擊（例如大地震擊／震地）。",
		})
	}
	out = append(out, duplicateSupportWarnings(snap)...)
	return out
}

func samplePackageOverlap(snap Snapshot) string {
	var b strings.Builder
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			b.WriteString(strings.ToLower(g.SkillID))
			b.WriteByte(' ')
			b.WriteString(strings.ToLower(g.NameSpec))
			b.WriteByte(' ')
			if info := LookupGem(g.SkillID); info != nil {
				b.WriteString(strings.ToLower(displayNameTW(info)))
				b.WriteByte(' ')
			}
		}
	}
	text := b.String()
	has := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(text, strings.ToLower(k)) {
				return true
			}
		}
		return false
	}
	if has("explosivegrenade", "爆炸擲彈", "explosive grenade") &&
		has("oilgrenade", "燃油擲彈", "oil grenade") &&
		has("incendiary", "烈焰射擊", "incendiary shot") {
		pkg := "爆炸擲彈＋燃油擲彈＋烈焰射擊"
		if has("heraldofash", "灰燼之捷", "herald of ash") {
			pkg += "＋灰燼之捷"
		}
		return "目前技能組（" + pkg + "）和已研究樣本的副技能套餐相同。研究是為了拆機制再自己組，不是複製樣本。請改副技能／輔助，用 unusedInteractions。"
	}
	return ""
}

func duplicateSupportWarnings(snap Snapshot) []map[string]any {
	type loc struct {
		id   string
		tw   string
		grps []string
	}
	order := make([]string, 0)
	byID := map[string]*loc{}
	for _, grp := range snap.Skills {
		seen := map[string]bool{}
		activeTW := ""
		for _, g := range grp.Gems {
			if !isSupportGem(g) {
				if info := LookupGem(g.SkillID); info != nil {
					activeTW = displayNameTW(info)
				} else if g.NameSpec != "" {
					activeTW = g.NameSpec
				}
				continue
			}
			id := g.SkillID
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			info := LookupGem(id)
			if supportAllowsDuplicate(info) {
				continue
			}
			row, ok := byID[id]
			if !ok {
				tw := id
				if info != nil {
					tw = displayNameTW(info)
				} else if g.NameSpec != "" {
					tw = g.NameSpec
				}
				row = &loc{id: id, tw: tw}
				byID[id] = row
				order = append(order, id)
			}
			grpName := activeTW
			if grpName == "" {
				grpName = groupActiveID(grp)
			}
			row.grps = append(row.grps, grpName)
		}
	}
	var out []map[string]any
	for _, id := range order {
		row := byID[id]
		if len(row.grps) < 2 {
			continue
		}
		out = append(out, map[string]any{
			"support":   row.id,
			"supportTw": row.tw,
			"reason":    "duplicateSupport",
			"detailTw":  "輔助「" + row.tw + "」插在多個技能組（" + strings.Join(row.grps, "、") + "）。PoE2 同一顆輔助寶石不能同時插在兩個技能組。請只留一組。",
		})
	}
	return out
}

func groupSupportCount(grp SkillGroup) int {
	n := 0
	for _, g := range grp.Gems {
		if isSupportGem(g) {
			n++
		}
	}
	return n
}

func skillSupportSlotLimit(g *GemInfo) int {
	if g == nil {
		return defaultSkillSupportSlots
	}
	return defaultSkillSupportSlots
}

func skillIsArea(g *GemInfo) bool {
	if g == nil {
		return false
	}
	for _, t := range g.Tags {
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "area" || low == "aoe" {
			return true
		}
	}
	for _, t := range g.Stypes {
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "area" || low == "aoe" || strings.Contains(low, "area") {
			return true
		}
	}
	return false
}

func supportReducesArea(g *GemInfo) bool {
	if g == nil {
		return false
	}
	blob := strings.ToLower(strings.Join([]string{g.En, g.ZhTw, g.Desc, g.DescZhTw}, "\n"))
	if strings.Contains(g.DescZhTw, "範圍變得更小") || strings.Contains(g.DescZhTw, "範圍較小") ||
		strings.Contains(g.Desc, "范围变得更小") {
		return true
	}
	if strings.Contains(blob, "less area") || strings.Contains(blob, "smaller area") ||
		strings.Contains(blob, "reduced area") || strings.Contains(blob, "concentrated area") {
		return true
	}
	return false
}

func skillUsableByClass(g *GemInfo, class string) bool {
	if g == nil || strings.TrimSpace(class) == "" || len(g.Cls) == 0 {
		return true
	}
	for _, c := range g.Cls {
		if strings.EqualFold(strings.TrimSpace(c), class) {
			return true
		}
	}
	return false
}

func calcWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	mainID := mainSkillID(snap)
	if mainID == "" {
		return nil
	}
	var out []map[string]any
	add := func(reason, detail string) {
		out = append(out, map[string]any{
			"reason":   reason,
			"detailTw": detail,
			"skill":    mainID,
		})
	}
	liveNums := calc.Available && calcLooksLive(calc)
	if !liveNums {
		add("calcUnavailable", "視窗尚未回報有效計算（或全是 0）。請等 webpob_apply 後的新 calc，不要把全 0 說成真實數字。")
	}
	if !calc.Available || calc.DPS == 0 {
		add("dpsZero", "主技能已設定但 DPS 為 0。請核對武器類型是否符合主技能、雙手武器是否重複寫進 Weapon 2、底材是否為真實 PoE2 物品，以及主動技能是否啟用。")
	}
	if twoHandedDuplicated(snap) {
		add("twoHandedDuplicated", "主手是雙手武器，Weapon 2 不該再放同一把或另一件雙手武器。請卸下副手。")
	}
	if mainSkillDisabled(snap) {
		add("skillDisabled", "主技能或主技能組被關掉，計算會是 0。請啟用。")
	}
	if !slotFilledNormalized(snap, "Weapon 1") {
		add("missingWeapon", "主手是空的，攻擊技能 DPS 會是 0。請放真實 PoE2 底材。")
	}
	if calc.Available && calc.Speed > 0 && calc.Speed <= 0.25 {
		if mainSkillLooksGrenade(snap) && calc.DPS >= 100 && snap.Level < 90 {
			// Campaign grenades often display <1/s; hundreds of thousands of DPS at 0.2/s is not the broken 18 DPS / 0.13/s case.
		} else if snap.Level < 90 || calc.DPS < 100 {
			add("rateCollapsed", fmt.Sprintf("主技能頻率約 %.2f/s 且 DPS 只有 %.0f，像被冷卻鎖死（例如 8 秒冷卻 → 0.13/s 配兩位數傷害）。這不是完成的 90/99 配裝。請檢查輔助裡誰加了冷卻（例如新星投射物 II），換成不鎖冷卻的輔助，再 webpob_calc。擲彈在 DPS 很高時，顯示 <1/s 不一定是壞的。", calc.Speed, calc.DPS))
		}
	}
	if cds := cooldownSupportsOnMain(snap); len(cds) > 0 {
		add("cooldownSupport", "主技能掛了會加上冷卻的輔助："+strings.Join(cds, "、")+"。這會把攻速／施速壓垮（常見到約 0.13/s）。立刻換掉，不要把兩位數 DPS 當成完成。")
	}
	if calc.Available && calc.DPS > 0 && calc.DPS < 100 && snap.Level >= 90 {
		add("dpsTooLow", fmt.Sprintf("角色已是 %d 級但主技能 DPS 只有 %.0f（兩位數）。這是視窗現在的輸出事實，不是完成定義。", snap.Level, calc.DPS))
	}
	if snap.Level >= 90 && calc.Available {
		if hint := resistHeadroomLine(snap, calc); hint != "" {
			add("resistHeadroom", hint)
		}
	}
	if rows := snapshotGearTiers(snap); len(rows) > 0 {
		var low []string
		for _, row := range rows {
			if !asBool(row["lowAffixTier"]) {
				continue
			}
			slot := asString(row["slot"])
			base := asString(row["base"])
			ilvl := asInt(row["itemLevelCap"])
			if slot == "" {
				continue
			}
			label := slot
			if base != "" {
				label += " " + base
			}
			if ilvl > 0 {
				label += fmt.Sprintf("（物品等級上限 %d）", ilvl)
			}
			low = append(low, label)
		}
		if len(low) > 0 {
			add("lowAffixTier", "裝備請同時看物品等級、底材可穿戴／需求等級與詞綴 T 階層（T1 最高）："+strings.Join(low, "、")+" 目前 T 低於這件物品等級能骰的最高 T。高物等底材配低 T 不一定比較強；可穿底材裡較高等級通常更強，但仍要對每條詞綴看 T。這是診斷，不要用 75% 抗性當完成條件。")
		}
	}
	if hitChanceLow(calc) {
		add("hitChanceLow", fmt.Sprintf("命中率 %.0f%%。這是視窗現在的命中事實。", calc.HitChance))
	}
	if unusedSpirit(snap, calc) {
		w := map[string]any{
			"reason":   "unusedSpirit",
			"detailTw": unusedSpiritDetailFor(snap, calc),
			"skill":    mainID,
		}
		if snap.Level >= 90 {
			if cands := spiritReservationCandidates(snap, calc.UnreservedSpirit); len(cands) > 0 {
				w["spiritCandidates"] = cands
			}
		}
		out = append(out, w)
	} else if leftoverSpirit(snap, calc) {
		w := map[string]any{
			"reason":   "leftoverSpirit",
			"detailTw": leftoverSpiritDetailFor(snap, calc),
			"skill":    mainID,
		}
		if snap.Level >= 90 && calc.UnreservedSpirit >= 30 {
			if cands := spiritReservationCandidates(snap, calc.UnreservedSpirit); len(cands) > 0 {
				w["spiritCandidates"] = cands
			}
		}
		out = append(out, w)
	}
	if snap.Level >= 90 {
		if w := openMainSupportSlotsWarning(snap); w != nil {
			out = append(out, w)
		}
	}
	if spiritOverReserved(snap, calc) {
		add("spiritOverReserved", spiritOverReservedDetail(snap, calc))
	}
	for _, row := range endgameHeadroomLines(snap, calc) {
		out = append(out, row)
	}
	for _, w := range mechanicConflictWarnings(snap, calc) {
		out = append(out, w)
	}
	for _, w := range skillGearSynergyWarnings(snap) {
		out = append(out, w)
	}
	for _, w := range endgameSynergyHeadroomWarnings(snap, calc) {
		out = append(out, w)
	}
	for _, w := range lowLevelGemProgressionWarnings(snap) {
		out = append(out, w)
	}
	if snap.Level >= 20 && snap.Level < 90 {
		if n := unspentPassiveCount(snap); n > 0 {
			add("stageUnspentPassives", fmt.Sprintf("Lv.%d 已配置天賦 %d/%d，未花 %d 點。這是視窗現在的天賦事實。", snap.Level, displayedPassiveCount(snap), displayedPassiveBudget(snap.Level), n))
		}
	}
	if maxAscendancyForLevel(snap.Level) > 0 {
		if n := unspentAscendancyCount(snap); n > 0 {
			add("unspentAscendancy", fmt.Sprintf("昇華天賦還有 %d 點未分配（目前 %d/%d）。這是視窗現在的昇華事實。", n, displayedAscendancyCount(snap), maxAscendancyForLevel(snap.Level)))
		}
	}
	if under := underlinkedSkillGroups(snap); len(under) > 0 {
		add("underlinkedSupports", "副技能輔助還沒掛滿："+strings.Join(under, "、")+"。請用 webpob_edit_support 把符合機制的輔助補到該組。")
	}
	if wear := maxWearableGemLevel(snap.Level); snap.Level >= 20 && highestGemLevel(snap) > 0 && highestGemLevel(snap) < wear-2 {
		add("gemLevelTooLow", fmt.Sprintf("寶石等級 %d 遠低於角色等級 %d 能裝備的上限 %d。請 webpob_edit_gem 升到接近 %d。", highestGemLevel(snap), snap.Level, wear, wear))
	}
	if snap.Level >= 90 {
		if mainLv := mainActiveGemLevel(snap); mainLv > 0 && mainLv < 19 {
			wear := maxWearableGemLevel(snap.Level)
			add("mainGemTooLow", fmt.Sprintf("主技能寶石只有 Lv.%d，角色已是 %d 級（可裝備上限 %d）。請 webpob_edit_gem 把主技能升到 %d（品質 20），不要用戰役等級 1 的寶石當終局。", mainLv, snap.Level, wear, wear))
		}
		if ammo, label := mainSkillIsWeakAmmunition(snap); ammo {
			add("ammunitionAsMain", fmt.Sprintf("主技能「%s」是彈藥技能，視窗平均擊中／DPS 會偏低（常見只有兩三百擊中、五百 DPS）。請用 webpob_read_description 查其他可用的弩技能並用 webpob_calc 比較後換主技能，並把技能寶石維持 Lv.20／品質 20；同時確認裝填（reload）與多重弩箭，不要把永凍弩箭當終局主 DPS。", label))
		}
	}
	var blank []string
	for _, it := range snap.Items {
		if blankEquippedItem(it) {
			slot := normalizeEquipmentSlot(it.Slot)
			if slot == "" {
				slot = it.Slot
			}
			blank = append(blank, slot)
		}
	}
	if len(blank) > 0 {
		add("blankItems", "空白裝備（0 詞綴）："+strings.Join(blank, "、")+"。戰役階段也要寫入該等級能骰的生命／抗性／傷害詞綴，不要只放底材。")
	}
	if over := overTierSkillNames(snap); len(over) > 0 {
		add("gemTierTooHigh", strings.Join(over, "；")+"。請換成目前角色能解鎖的技能。")
	}
	for _, w := range unmetAttributeWarnings(snap, calc) {
		out = append(out, w)
	}
	if unset := unsetAttributeChoiceNodeIDs(snap); len(unset) > 0 {
		add("unsetAttributeChoice", "樹上有 "+strconv.Itoa(len(unset))+" 個屬性旅行節點尚未覆蓋："+joinInts(unset, "、")+"。請一次 webpob_edit_attribute 把尚未覆蓋的全部 nodeIds 傳進去設成 str 或 dex，不要拆成多輪、也不要對已覆蓋的節點再寫。")
	}
	return out
}

func resistHeadroomLine(snap Snapshot, calc LiveCalc) string {
	if !calc.Available {
		return ""
	}
	nums := fmt.Sprintf("目前抗性 火 %.0f%%、冰 %.0f%%、電 %.0f%%、混沌 %.0f%%。", calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes)
	if snap.Level < 90 {
		extra := ""
		if snap.Level >= 12 && calc.FireRes <= 0 && calc.ColdRes <= 0 && calc.LightningRes <= 0 {
			extra = "目前三系元素抗偏低，建議同時換上該等級合適的稀有／魔法防具與飾品（帶生命與抗性詞綴）並掛上該等級合適的輔助寶石，不要讓戰役防具與飾品空著或零抗。"
		}
		return nums + "戰役抗性會依章節懲罰下降，按這套能做到的上限來配，不必追求固定 75%，不到 75% 也不算沒做完。" + extra + "不要對玩家說四抗拉滿。"
	}
	return nums + "Lv.90+ 終局要把火／冰／電抗實際配出來；某一系明顯缺口（例如電抗 -50%）是嚴重防禦缺口，請用 Fire／Cold／Lightning Resistance 後綴補齊，不要把戰役負抗說明套用到終局。"
}

func resistHeadroomHint(snap Snapshot, calc LiveCalc, gaps map[string]float64) string {
	line := resistHeadroomLine(snap, calc)
	if len(gaps) == 0 {
		return line
	}
	if snap.Level < 90 {
		return line + " resGaps 只是距離 75% 上限還有多少空間，不要只因為抗性低於 75% 就停在戰役或改橫幅。"
	}
	return line
}

func campaignCombatGaps(snap Snapshot, calc LiveCalc) []string {
	if snap.Level >= 90 || snap.Level < 1 {
		return nil
	}
	var gaps []string
	if hint := campaignGearHint(snap); hint != "" {
		gaps = append(gaps, hint)
	}
	return gaps
}

func thinCampaignAffixSlots(snap Snapshot) []string {
	var out []string
	for _, row := range snapshotGearTiers(snap) {
		slot := asString(row["slot"])
		if slot == "" || skipAffixSlot(normalizeEquipmentSlot(slot)) {
			continue
		}
		affixes, _ := row["affixes"].([]map[string]any)
		n := len(affixes)
		if n == 0 {
			if raw, ok := row["affixes"].([]any); ok {
				n = len(raw)
			}
		}
		if n < 1 || n > 2 {
			continue
		}
		base := asString(row["base"])
		if tw := asString(row["zhTw"]); tw != "" {
			base = tw
		}
		out = append(out, fmt.Sprintf("%s %s（%d 詞綴）", slot, base, n))
	}
	return out
}

func campaignStageGaps(snap Snapshot, calc LiveCalc) []string {
	gaps := campaignCombatGaps(snap, calc)
	if snap.Level >= 1 && snap.Level < 90 {
		if calc.Available && hitChanceLow(calc) {
			gaps = append(gaps, fmt.Sprintf("命中率只有 %.0f%%，這個階段打不中的比例偏高。可補命中值（Accuracy）詞綴、命中天賦或提高敏捷，再用 calc 比較。", calc.HitChance))
		}
		if thin := thinCampaignAffixSlots(snap); len(thin) > 0 {
			gaps = append(gaps, "只有 1–2 條詞綴的戰役裝備："+strings.Join(thin, "、")+"。這個階段可把這些欄位補到該等級能骰的更多詞綴（生命、抗性、命中、傷害），再用 calc 比較。")
		}
	}
	if snap.Level >= 20 && snap.Level < 90 {
		if unset := unsetAttributeChoiceNodeIDs(snap); len(unset) > 0 {
			gaps = append(gaps, "屬性旅行節點尚未覆蓋："+joinInts(unset, "、")+"。請一次 webpob_edit_attribute 傳 nodeIds 設成 str 或 dex")
		}
	}
	return gaps
}

func attachCampaignStageGaps(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	gaps := campaignStageGaps(snap, calc)
	if len(gaps) == 0 {
		return
	}
	out["stageGaps"] = gaps
	extra := "戰役階段缺口：" + strings.Join(gaps, "；") + "。離開這階段前請先補上，不要把 stageFitsLevel 當成已過關。"
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = extra
	} else if !strings.Contains(prev, "戰役階段缺口") {
		out["hint"] = prev + " " + extra
	}
}

func calcWarningHas(warns []map[string]any, reason string) bool {
	for _, w := range warns {
		if asString(w["reason"]) == reason {
			return true
		}
	}
	return false
}

func attachMissingSkillResearchHint(out map[string]any, warns []map[string]any) {
	if out == nil || !calcWarningHas(warns, "missingSkillCondition") {
		return
	}
	extra := "技能觸發條件拿不準時，請 webpob_research 查該技能公開原文（含 URL），不要只把「沒有凍結來源」寫進筆記。"
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = extra
		return
	}
	if !strings.Contains(prev, "webpob_research") {
		out["hint"] = prev + " " + extra
	}
}

func offenceLooksBroken(snap Snapshot, calc LiveCalc) bool {
	liveAttrs := liveAttributesReported(calc)
	for _, w := range calcWarnings(snap, calc) {
		switch asString(w["reason"]) {
		case "rateCollapsed", "cooldownSupport", "dpsTooLow", "dpsZero", "hitChanceLow", "unusedSpirit", "supportStrLimit", "supportDexLimit", "supportIntLimit", "weaponTypeMismatch", "spiritKeystoneConflict", "spiritZeroConflict", "timedFuseNoDetonator", "giantsBloodReq":
			return true
		case "unmetStrength", "unmetDexterity", "unmetIntelligence":
			if liveAttrs {
				return true
			}
		}
	}
	return false
}

func sessionCalc(s *MCPSession) LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	if s.calcNeedsRefresh() {
		return LiveCalc{}
	}
	liveLv := s.live().Level
	hubCalc := LiveCalc{}
	calcLv := 0
	if s.hub != nil {
		hubCalc = s.hub.liveCalc()
		calcLv = s.hub.liveCalcLevel()
	}
	levelOK := calcLv == 0 || liveLv == 0 || calcLv == liveLv
	if levelOK && calcLooksLive(hubCalc) {
		return hubCalc
	}
	if saved, ok := s.loadStageCalc(liveLv); ok {
		return saved
	}
	if levelOK {
		return hubCalc
	}
	return LiveCalc{}
}

func twoHandedDuplicated(snap Snapshot) bool {
	return !offhandPermitted(slotItem(snap, "Weapon 1"), slotItem(snap, "Weapon 2"))
}

func lookupTreeNode(id int) *GemInfo {
	for _, g := range allPassives() {
		if g != nil && g.NodeID == id {
			return g
		}
	}
	for _, g := range allAscendancies() {
		if g != nil && g.NodeID == id {
			return g
		}
	}
	return nil
}

func grenadeDamageReducedLine(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(s, "擲彈傷害") && strings.Contains(s, "減少") {
		return true
	}
	return strings.Contains(low, "grenade damage") && strings.Contains(low, "reduced")
}

func treeHarmWarnings(snap Snapshot) []map[string]any {
	if !mainSkillLooksGrenade(snap) {
		return nil
	}
	var out []map[string]any
	seen := map[int]bool{}
	for _, id := range snap.Nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		g := lookupTreeNode(id)
		if g == nil {
			continue
		}
		lines := append([]string(nil), g.StatLines...)
		if g.DescZhTw != "" {
			lines = append(lines, strings.Split(g.DescZhTw, "\n")...)
		}
		if g.Desc != "" {
			lines = append(lines, strings.Split(g.Desc, "\n")...)
		}
		for _, line := range lines {
			if !grenadeDamageReducedLine(line) {
				continue
			}
			name := strings.TrimSpace(g.ZhTw)
			if name == "" {
				name = strings.TrimSpace(g.En)
			}
			out = append(out, map[string]any{
				"nodeId":   id,
				"nameTw":   name,
				"stat":     strings.TrimSpace(line),
				"reason":   "mainSkillDamageReduced",
				"detailTw": fmt.Sprintf("%s（%d）%s。擲彈主技能不要留這個點，請 webpob_edit_passives remove %d。", name, id, strings.TrimSpace(line), id),
			})
			break
		}
	}
	return out
}

func mainSkillLooksGrenade(snap Snapshot) bool {
	idx := mainSkillGroupIndex(snap)
	var names []string
	if idx >= 0 && idx < len(snap.Skills) {
		for _, g := range snap.Skills[idx].Gems {
			if isSupportGem(g) {
				continue
			}
			names = append(names, g.SkillID, g.NameSpec)
			break
		}
	}
	if id := mainSkillID(snap); id != "" {
		names = append(names, id)
	}
	for _, n := range names {
		info := LookupGem(n)
		if info == nil {
			continue
		}
		if gemHasType(info, "Grenade") {
			return true
		}
		if strings.Contains(strings.ToLower(info.En+" "+info.ZhTw+" "+info.Zh), "grenade") ||
			strings.Contains(info.ZhTw, "擲彈") || strings.Contains(info.Zh, "手雷") {
			return true
		}
	}
	return false
}

func mainSkillDisabled(snap Snapshot) bool {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return false
	}
	if snap.Skills[idx].Disabled {
		return true
	}
	want := mainSkillID(snap)
	for _, g := range snap.Skills[idx].Gems {
		if g.SkillID == want && g.Disabled {
			return true
		}
	}
	return false
}

type scoredSupport struct {
	g     *GemInfo
	score int
}

func compatibleSupports(skill *GemInfo, limit int) []map[string]any {
	rows, _, _ := compatibleSupportPage(skill, "", 0, limit)
	return rows
}

func clampCompatiblePage(offset, limit int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = maxCompatibleSupports
	}
	if limit > maxCompatibleSupportPage {
		limit = maxCompatibleSupportPage
	}
	return offset, limit
}

func compatibleSupportHits(skill *GemInfo, query string) []scoredSupport {
	if skill == nil {
		return nil
	}
	q := strings.TrimSpace(query)
	var hits []scoredSupport
	for _, g := range allGems() {
		if g == nil || !strings.EqualFold(g.Cat, "support") {
			continue
		}
		if hasTag(g, "lineage") && q == "" {
			continue
		}
		if supportClearlyIncompatible(g, skill) {
			continue
		}
		if q != "" && !supportMatchesQuery(g, q) {
			continue
		}
		hits = append(hits, scoredSupport{g: g, score: supportSpecificity(g, skill)})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return displayNameTW(hits[i].g) < displayNameTW(hits[j].g)
	})
	return hits
}

func compatibleSupportPage(skill *GemInfo, query string, offset, limit int) (rows []map[string]any, total int, truncated bool) {
	hits := compatibleSupportHits(skill, query)
	total = len(hits)
	offset, limit = clampCompatiblePage(offset, limit)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	if offset < end {
		rows = make([]map[string]any, 0, end-offset)
		for _, h := range hits[offset:end] {
			rows = append(rows, compatibleSupportRecord(h.g))
		}
	}
	truncated = total > len(rows)
	return rows, total, truncated
}

func compatibleSupportRecord(g *GemInfo) map[string]any {
	if g == nil {
		return nil
	}
	return map[string]any{
		"id":       g.ID,
		"en":       g.En,
		"zhTw":     displayNameTW(g),
		"reqTypes": append([]string(nil), g.ReqTypes...),
		"tags":     append([]string(nil), g.Tags...),
		"summary":  supportEffectSummary(g),
	}
}

const supportSummaryBudget = 220

// bareSupportOpener reports whether a sentence only says which skills a support
// gem supports ("輔助攻擊。", "Supports Attacks.") and carries no effect.
func bareSupportOpener(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsDigit(r) {
			return false
		}
	}
	if strings.HasPrefix(s, "輔助") || strings.HasPrefix(s, "辅助") {
		body := strings.TrimRight(s, "。.!！")
		// No length cutoff: long target clauses such as
		// 「輔助對一片範圍造成傷害的攻擊技能」 are still only the opener.
		// A clause after 「，」 or an effect verb means the sentence itself
		// already describes what the support does.
		for _, mark := range []string{"，", ",", "使", "更多", "增加", "提高", "獲得", "但"} {
			if strings.Contains(body, mark) {
				return false
			}
		}
		return true
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "supports ") {
		body := strings.TrimRight(low, ".!")
		if len(strings.Fields(body)) > 6 || strings.Contains(body, ",") {
			return false
		}
		for _, mark := range []string{"causing", "which", "more", "increased", "grant", "deal"} {
			if strings.Contains(body, mark) {
				return false
			}
		}
		return true
	}
	return false
}

// supportTargetOnlyOpener reports a first sentence that only names which skills
// are supported, even when it is long or says 「造成傷害」 as part of the target
// description (「輔助對一片範圍造成傷害的攻擊技能。」). It requires that later
// sentences exist, so a one-sentence description is never treated as an opener.
func supportTargetOnlyOpener(first string, rest []string) bool {
	first = strings.TrimSpace(first)
	if first == "" || len(rest) == 0 {
		return false
	}
	hasMore := false
	for _, r := range rest {
		if strings.TrimSpace(r) != "" {
			hasMore = true
			break
		}
	}
	if !hasMore {
		return false
	}
	for _, r := range first {
		if unicode.IsDigit(r) {
			return false
		}
	}
	body := strings.TrimRight(first, "。.!！")
	if strings.HasPrefix(body, "輔助") || strings.HasPrefix(body, "辅助") {
		if strings.Contains(body, "，") || strings.Contains(body, ",") {
			return false
		}
		for _, mark := range []string{"使", "更多", "增加", "提高", "獲得", "但"} {
			if strings.Contains(body, mark) {
				return false
			}
		}
		return strings.HasSuffix(body, "技能") || strings.Contains(body, "技能")
	}
	low := strings.ToLower(body)
	if strings.HasPrefix(low, "supports ") {
		if strings.Contains(low, ",") {
			return false
		}
		for _, mark := range []string{"causing", "which", "more", "increased", "grant", "deal"} {
			if strings.Contains(low, mark) {
				return false
			}
		}
		return true
	}
	return false
}

// supportNumericStatLines returns the catalog stat lines of a support gem that
// carry a number (the actual magnitudes and downsides), skipping lines already
// quoted in the summary text.
func supportNumericStatLines(g *GemInfo, summary string) []string {
	if g == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	lowSum := strings.ToLower(summary)
	for _, st := range g.StatLines {
		st = strings.TrimSpace(st)
		if st == "" || seen[st] || !strings.ContainsAny(st, "0123456789") {
			continue
		}
		seen[st] = true
		if strings.Contains(lowSum, strings.ToLower(st)) {
			continue
		}
		out = append(out, st)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func supportEffectSummary(g *GemInfo) string {
	if g == nil {
		return ""
	}
	raw := strings.TrimSpace(g.DescZhTw)
	zh := true
	if raw == "" {
		raw = strings.TrimSpace(g.Desc)
		zh = false
	}
	ss := sentences(raw, zh)
	if len(ss) == 0 {
		ss = []string{raw}
	}
	var kept []string
	if len(ss) > 0 {
		first := strings.TrimSpace(ss[0])
		kept = append(kept, first)
		if bareSupportOpener(first) || supportTargetOnlyOpener(first, ss[1:]) {
			// "輔助攻擊。" / "Supports Attacks." only names what is supported.
			// Keep reading so the actual effect sentences are not dropped.
			budget := len([]rune(first))
			for _, sent := range ss[1:] {
				sent = strings.TrimSpace(sent)
				if sent == "" || supportRestrictionSentence(sent) {
					continue
				}
				n := len([]rune(sent))
				if budget+n > supportSummaryBudget {
					break
				}
				kept = append(kept, sent)
				budget += n
			}
		}
	}
	for _, sent := range ss[1:] {
		if supportRestrictionSentence(sent) {
			kept = append(kept, strings.TrimSpace(sent))
		}
	}
	// If the Traditional text dropped a restriction that the English text still has, keep that clause too.
	if zh && strings.TrimSpace(g.Desc) != "" {
		for _, sent := range sentences(g.Desc, false) {
			if supportRestrictionSentence(sent) && !summaryHasRestriction(kept) {
				kept = append(kept, strings.TrimSpace(sent))
			}
		}
	}
	s := strings.TrimSpace(scrubForbidden(strings.Join(kept, "")))
	if !zh {
		s = strings.TrimSpace(scrubForbidden(strings.Join(kept, " ")))
	}
	runes := []rune(s)
	if len(runes) > 220 {
		// Keep restriction clauses even if the lead sentence is long.
		var restr []string
		for _, sent := range kept[1:] {
			if supportRestrictionSentence(sent) {
				restr = append(restr, sent)
			}
		}
		head := []rune(strings.TrimSpace(kept[0]))
		if len(head) > 96 {
			head = append(head[:96], '…')
		}
		s = string(head)
		if len(restr) > 0 {
			sep := ""
			if !zh {
				sep = " "
			}
			s += sep + strings.Join(restr, sep)
		}
	}
	s = strings.TrimSpace(s)
	// Catalog stat lines carry the real numbers (e.g. 40% increased Area of
	// Effect, 80% less Accuracy Rating, Damage Penetrates 30% Cold Resistance)
	// that the prose description only paraphrases.
	if stats := supportNumericStatLines(g, s); len(stats) > 0 {
		if s != "" && !strings.HasSuffix(s, "。") && !strings.HasSuffix(s, ".") {
			if zh {
				s += "。"
			} else {
				s += "."
			}
		}
		sep := "；"
		if !zh {
			sep = "; "
		}
		if s != "" {
			s += " "
		}
		s += "數值：" + strings.Join(stats, sep)
		if !zh {
			s = strings.Replace(s, "數值：", "Stats: ", 1)
		}
	}
	return strings.TrimSpace(s)
}

func supportRestrictionSentence(s string) bool {
	low := strings.ToLower(s)
	for _, mark := range []string{
		"cannot support", "cannot inflict", "cannot cause", "cannot apply",
		"無法輔助", "無法造成", "不能輔助", "不能造成", "無法施加",
		"不會累積", "cannot inflict", "cannot cause",
	} {
		if strings.Contains(low, mark) || strings.Contains(s, mark) {
			return true
		}
	}
	return false
}

func summaryHasRestriction(parts []string) bool {
	for _, p := range parts {
		if supportRestrictionSentence(p) {
			return true
		}
	}
	return false
}

func supportMatchesQuery(g *GemInfo, query string) bool {
	if g == nil {
		return false
	}
	q := strings.ToLower(tradify(strings.TrimSpace(query)))
	if q == "" {
		return true
	}
	parts := []string{g.ID, g.En, g.Zh, g.ZhTw, g.Desc, g.DescZhTw}
	parts = append(parts, g.Tags...)
	parts = append(parts, g.Stypes...)
	parts = append(parts, g.ReqTypes...)
	parts = append(parts, g.StatLines...)
	blob := strings.ToLower(tradify(strings.Join(parts, " ")))
	return strings.Contains(blob, q)
}

func attachCompatibleSupportPage(out map[string]any, skill *GemInfo, query string, offset, limit int) {
	if out == nil || skill == nil {
		return
	}
	rows, total, truncated := compatibleSupportPage(skill, query, offset, limit)
	offset, limit = clampCompatiblePage(offset, limit)
	out["compatibleSupports"] = rows
	out["compatibleSupportsTotal"] = total
	out["compatibleSupportsOffset"] = offset
	out["compatibleSupportsLimit"] = limit
	if truncated {
		out["compatibleSupportsTruncated"] = true
	}
	if total == 0 {
		return
	}
	shown := len(rows)
	from := offset + 1
	to := offset + shown
	if shown == 0 {
		from, to = 0, 0
	}
	skillTw := displayNameTW(skill)
	if truncated {
		next := offset + shown
		if next < offset+limit {
			next = offset + limit
		}
		appendSkippedHint(out, fmt.Sprintf("「%s」相容輔助共 %d 顆，這頁只列出 %d–%d。不是只有這些。請 webpob_read_description kind=support skill=%s query=穿透／元素／範圍／傷害／點燃 offset=%d 看下一頁或依效果搜尋。", skillTw, total, from, to, skillTw, next))
	}
}

func supportClearlyIncompatible(sup, skill *GemInfo) bool {
	if sup == nil || skill == nil {
		return true
	}
	if supportExcluded(sup, skill) || !supportMatches(sup, skill) {
		return true
	}
	return supportWeaponFamilyMismatch(sup, skill)
}

func supportWeaponFamilyMismatch(sup, skill *GemInfo) bool {
	if sup == nil || skill == nil {
		return false
	}
	melee := []string{"melee", "slam", "unarmed"}
	ranged := []string{"projectile", "grenade", "bow", "crossbow", "crossbowammoskill", "rangedattack", "wand"}
	skillMelee := gemHasAnyType(skill, melee...)
	skillRanged := gemHasAnyType(skill, ranged...)
	supMelee := gemHasAnyType(sup, melee...) || supportHasReq(sup, melee...)
	supRanged := gemHasAnyType(sup, ranged...) || supportHasReq(sup, ranged...)
	return supMelee && !supRanged && skillRanged && !skillMelee
}

func gemHasAnyType(g *GemInfo, names ...string) bool {
	for _, n := range names {
		if gemHasType(g, n) {
			return true
		}
	}
	return false
}

func supportHasReq(sup *GemInfo, names ...string) bool {
	for _, req := range supportReqTypes(sup) {
		for _, n := range names {
			if strings.EqualFold(req, n) {
				return true
			}
		}
	}
	return false
}

func supportSpecificity(sup, skill *GemInfo) int {
	if sup == nil || skill == nil {
		return 0
	}
	score := 0
	for _, req := range supportReqTypes(sup) {
		if !gemHasType(skill, req) {
			continue
		}
		switch strings.ToLower(req) {
		case "grenade", "detonator", "detonatesaftertime", "cooldown", "crossbowammoskill", "crossbow",
			"fire", "cold", "lightning", "chaos", "area", "damage", "ailment", "charge", "fragment", "duration":
			score += 4
		case "projectile", "attack", "spell", "hit", "projectilenumber", "projectilespeed", "rangedattack":
			score += 2
		default:
			score += 3
		}
	}
	grantedExtra := hasTag(sup, "grants_active_skill") || hasTag(sup, "trigger")
	if !grantedExtra {
		for _, t := range gemTypeList(sup) {
			switch strings.ToLower(t) {
			case "fire", "cold", "lightning", "chaos", "area", "grenade", "detonator", "damage":
				if gemHasType(skill, t) {
					score += 4
				}
			}
		}
	}
	blob := strings.ToLower(sup.Desc + " " + sup.DescZhTw + " " + strings.Join(sup.StatLines, " "))
	tw := sup.DescZhTw
	if gemHasType(skill, "Fire") && (strings.Contains(blob, "fire") || strings.Contains(tw, "火焰") || strings.Contains(tw, "燃燒") || strings.Contains(tw, "點燃")) {
		if strings.Contains(blob, "penetrat") || strings.Contains(tw, "穿透") ||
			strings.Contains(blob, "more") || strings.Contains(tw, "更多") ||
			strings.Contains(blob, "added") || strings.Contains(tw, "附加") ||
			strings.Contains(blob, "gain") || strings.Contains(tw, "獲得") ||
			strings.Contains(tw, "元素傷害") {
			score += 3
		}
	}
	if (gemHasType(skill, "Fire") || gemHasType(skill, "Cold") || gemHasType(skill, "Lightning")) &&
		(strings.Contains(blob, "elemental") || strings.Contains(tw, "元素傷害")) {
		score += 3
	}
	return score
}

func supportReqTypes(sup *GemInfo) []string {
	if sup == nil {
		return nil
	}
	var out []string
	for _, req := range sup.ReqTypes {
		switch strings.ToLower(strings.TrimSpace(req)) {
		case "", "not", "and", "or":
			continue
		default:
			out = append(out, req)
		}
	}
	return out
}

func gemTypeList(g *GemInfo) []string {
	if g == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[strings.ToLower(v)] {
			return
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	for _, t := range g.Stypes {
		add(t)
	}
	for _, t := range g.Tags {
		add(t)
	}
	return out
}

func weaponRequirementTypes(g *GemInfo) []string {
	var out []string
	for _, t := range gemTypeList(g) {
		switch strings.ToLower(t) {
		case "crossbow", "bow", "wand", "staff", "quarterstaff", "mace", "spear", "sword",
			"axe", "claw", "dagger", "flail", "unarmed", "melee", "rangedattack", "crossbowammoskill":
			out = append(out, t)
		}
	}
	return out
}

func decorateSkillDescription(out map[string]any, info *GemInfo, offset, limit int) {
	if out == nil || info == nil {
		return
	}
	out["tags"] = append([]string(nil), info.Tags...)
	out["skillTypes"] = append([]string(nil), info.Stypes...)
	out["requireSkillTypes"] = append([]string(nil), info.ReqTypes...)
	out["excludedSkillTypes"] = append([]string(nil), info.ExcTypes...)
	if weap := weaponRequirementTypes(info); len(weap) > 0 {
		out["weaponRequirements"] = weap
	}
	if parts := gemPartsPayload(info); len(parts) > 0 {
		out["skillParts"] = parts
		out["skillPartsNote"] = fmt.Sprintf("此技能有 %d 個計算分段（skillPart），WebPoB 預設只計算第 1 段；若技能組已實際裝備對應觸發／前置技能，可用 webpob_edit_gem({skill, skillPart}) 切換對應分段實算。", len(parts))
	}
	if info.Kind == KindSkill && !strings.EqualFold(info.Cat, "support") && info.Kind != KindItem {
		attachCompatibleSupportPage(out, info, "", offset, limit)
	}
}

func sessionSkillWarnings(s *MCPSession, snap Snapshot) []map[string]any {
	_ = s
	return skillWarnings(snap)
}

func mergeWarningMaps(dst, src []map[string]any) []map[string]any {
	key := func(w map[string]any) string {
		return asString(w["reason"]) + "|" + asString(w["slot"]) + "|" + asString(w["line"]) + "|" + asString(w["support"]) + "|" + asString(w["from"])
	}
	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(dst)+len(src))
	for _, w := range append(dst, src...) {
		k := key(w)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, w)
	}
	return out
}

func warningMaps(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return append([]map[string]any(nil), t...)
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, x := range t {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

func jewelleryLegalAtEndgame(it Item, b *ItemBase) bool {
	req := itemRequiredLevel(it)
	affix := itemHighestAffixItemLevel(it)
	baseLv := 0
	if b != nil {
		baseLv = b.Level
	}
	best := req
	if affix > best {
		best = affix
	}
	if baseLv > best {
		best = baseLv
	}
	return best >= 40
}

func jewelleryEquippedLevel(it Item, b *ItemBase) int {
	n := 0
	if b != nil {
		n = b.Level
	}
	if req := itemRequiredLevel(it); req > n {
		n = req
	}
	return n
}

// jewelleryNearSlotCeiling is true when the equipped jewellery base is already
// at/near the highest catalog req available for that slot up to the character
// level. PoE2 rings/amulets/belts cap around req 40–52, so Gold Ring 40 at
// Lv.60 must not be flagged as an underleveled leftover.
const jewelleryTopMargin = 8

func jewelleryNearSlotCeiling(slot string, charLevel int, it Item, b *ItemBase) bool {
	maxSlot := maxCatalogBaseLevelForSlot(slot, charLevel)
	if maxSlot <= 0 {
		return false
	}
	equipped := jewelleryEquippedLevel(it, b)
	return equipped >= maxSlot-jewelleryTopMargin
}

func campaignLeftoverItem(snap Snapshot, it Item) (bool, *ItemBase) {
	if !itemSlotFilled(it) || itemRarityIsUnique(it.Lines) {
		return false, nil
	}
	switch normalizeEquipmentSlot(it.Slot) {
	case "Helmet", "Body Armour", "Gloves", "Boots", "Weapon 1", "Weapon 2", "Amulet", "Belt", "Ring 1", "Ring 2":
	default:
		return false, nil
	}
	b := itemBaseOf(it)
	if b == nil {
		return false, nil
	}
	baseLv := b.Level
	if baseLv == 0 {
		baseLv = 1
	}
	slot := normalizeEquipmentSlot(it.Slot)
	jewellery := slot == "Amulet" || slot == "Belt" || slot == "Ring 1" || slot == "Ring 2"
	if jewellery {
		if snap.Level >= 90 && jewelleryLegalAtEndgame(it, b) {
			return false, nil
		}
		if jewelleryNearSlotCeiling(slot, snap.Level, it, b) {
			return false, nil
		}
		if snap.Level >= 60 && baseLv <= 16 {
			return true, b
		}
		maxSlot := maxCatalogBaseLevelForSlot(slot, snap.Level)
		equipped := jewelleryEquippedLevel(it, b)
		if snap.Level >= 60 && snap.Level < 90 && maxSlot > 0 && equipped > 0 && equipped <= maxSlot-20 {
			return true, b
		}
		if snap.Level >= 60 && snap.Level < 90 && maxSlot == 0 && baseLv > 0 && baseLv <= snap.Level-20 {
			return true, b
		}
		return false, nil
	}
	if snap.Level >= 25 && baseLv <= 16 {
		return true, b
	}
	if snap.Level >= 45 && snap.Level < 90 && baseLv > 0 && baseLv <= snap.Level-20 {
		return true, b
	}
	return false, nil
}

func campaignGearLeft(snap Snapshot) []map[string]any {
	if snap.Level < 25 {
		return nil
	}
	var out []map[string]any
	for _, it := range snap.Items {
		ok, b := campaignLeftoverItem(snap, it)
		if !ok {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		row := map[string]any{
			"slot":      slot,
			"base":      b.Name,
			"baseLevel": b.Level,
			"zhTw":      strings.TrimSpace(b.ZhTw),
		}
		if suggest := suggestWearableBases(baseHint{Slot: slot, Level: snap.Level}, 6); len(suggest) > 0 {
			row["suggestedBases"] = suggest
		}
		out = append(out, row)
	}
	return out
}

func campaignGearHint(snap Snapshot) string {
	left := campaignGearLeft(snap)
	if len(left) == 0 {
		return ""
	}
	parts := make([]string, 0, len(left))
	for _, row := range left {
		slot := asString(row["slot"])
		base := asString(row["base"])
		tw := asString(row["zhTw"])
		if slot == "" || base == "" {
			continue
		}
		if tw != "" {
			parts = append(parts, slot+"："+base+"（"+tw+"）")
		} else {
			parts = append(parts, slot+"："+base)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if snap.Level >= 80 {
		return "角色等級 " + strconv.Itoa(snap.Level) + " 仍穿戰役底材（" + strings.Join(parts, "、") + "）。先 webpob_edit_equipment 換成終局底材（含手套），suggestedBases 是該欄可穿的英文底材，items 視窗標籤含稀有名。不要把剩餘輪次花在升寶石或重寫同一件戰役底材上。"
	}
	return "角色等級 " + strconv.Itoa(snap.Level) + " 仍穿更低等的底材（" + strings.Join(parts, "、") + "）。這個階段要把裝備換成接近該等級可穿的底材（suggestedBases），不要只改天賦、不要留上一階段那一套。這次不算重建抽查。"
}

func (s *MCPSession) unmeasuredCurrentStageNote() string {
	if s == nil {
		return ""
	}
	return s.unmeasuredCurrentStageNoteFor(s.live())
}

func (s *MCPSession) unmeasuredCurrentStageNoteFor(snap Snapshot) string {
	if s == nil || snap.Level < 1 {
		return ""
	}
	if snap.Level >= 90 && !s.routeHasLevel(snap.Level) {
		return ""
	}
	for _, lv := range s.measuredLevelList() {
		if lv == snap.Level {
			return ""
		}
	}
	if !s.hasAppliedAtLevel(snap.Level) {
		return fmt.Sprintf("目前 lv%d 尚未套用到本機視窗，這個等級不在 measuredLevels。compliant=true／stageFitsLevel=true 只代表目前這套能穿能用，不是已經列入抽查。這次呼叫沒有被擋住。", snap.Level)
	}
	reason := s.unmeasuredStageReason(snap)
	if reason == "" {
		reason = "尚未列入抽查"
	}
	return fmt.Sprintf("目前 lv%d 已套用到本機視窗，但沒有列入 measuredLevels：%s。compliant=true／stageFitsLevel=true 不是已經抽查。這次呼叫沒有被擋住。", snap.Level, reason)
}

func (s *MCPSession) hasAppliedAtLevel(lv int) bool {
	if s == nil || lv < 1 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hasAppliedWindow && s.appliedSnap.Level == lv
}

func (s *MCPSession) unmeasuredStageReason(snap Snapshot) string {
	if s == nil {
		return ""
	}
	calc := sessionCalc(s)
	if s.stageBlocksMeasurementCalc(snap, calc) {
		var parts []string
		for _, p := range s.stageSetupProblemsWithCalc(snap, calc) {
			if isJewelleryOnlyLeftoverProblem(p, snap) {
				continue
			}
			parts = append(parts, p)
		}
		for _, sk := range stageCannotUseSkills(snap) {
			label := asString(sk["skillTw"])
			if label == "" {
				label = asString(sk["hint"])
			}
			if label != "" {
				parts = append(parts, "cannotUseSkills："+label)
			}
		}
		for _, it := range stageCannotWearItemsCalc(snap, calc) {
			label := asString(it["slot"])
			if extra := asString(it["hint"]); extra != "" {
				if label != "" {
					label += " "
				}
				label += extra
			}
			if label != "" {
				parts = append(parts, "cannotWearItems："+label)
			}
		}
		if len(parts) > 0 {
			if len(parts) > 4 {
				parts = parts[:4]
			}
			return strings.Join(parts, "；")
		}
		return "cannotUseSkills／cannotWearItems 仍不合規"
	}
	if s.calcNeedsRefresh() {
		return "套用後又改過，視窗計算已過期"
	}
	return "尚未列入抽查"
}

func (s *MCPSession) campaignBeforeEndgameNote() string {
	if s == nil {
		return ""
	}
	measured99 := false
	for _, lv := range s.measuredLevelList() {
		if lv >= 90 {
			measured99 = true
			break
		}
	}
	snap := s.live()
	if snap.Level < 90 {
		if saved, ok := s.loadStageSnap(99); ok {
			snap = saved
		} else if saved, ok := s.loadStageSnap(100); ok {
			snap = saved
		}
	}
	asc := displayedAscendancyCount(snap)
	var parts []string
	if !measured99 {
		parts = append(parts, "Lv.99 尚未列入 measuredLevels。這套終局已存成快照。")
	}
	if asc == 0 {
		parts = append(parts, fmt.Sprintf("終局昇華仍是 0/%d。", maxAscendancyForLevel(99)))
	}
	return strings.Join(parts, " ")
}

func liveBuildIncomplete(s *MCPSession) bool {
	if s == nil {
		return false
	}
	snap := s.live()
	if isPlaceholderStart(snap) || strings.TrimSpace(snap.ClassName) == "" {
		return false
	}
	if len(campaignGearLeft(snap)) > 0 {
		return true
	}
	if len(bareSkillGroups(snap)) > 0 {
		return true
	}
	if len(emptyCoreSlots(snap)) > 0 {
		return true
	}
	if len(sessionSkillWarnings(s, snap)) > 0 {
		return true
	}
	if len(itemAffixWarnings(snap)) > 0 {
		return true
	}
	if snap.Level >= 60 && displayedAscendancyCount(snap) == 0 {
		return true
	}
	calc := sessionCalc(s)
	if !calc.Available {
		return true
	}
	if calc.DPS <= 0 {
		return true
	}
	if liveAttributesReported(calc) && len(unmetAttributeWarnings(snap, calc)) > 0 {
		return true
	}
	if offenceLooksBroken(snap, calc) {
		return true
	}
	if s.wroteNewPage() && !s.hasMechanismPlan() && s.hub != nil && len(s.hub.studySamples()) > 0 {
		return true
	}
	if s.needsLevelingRoute() && s.wroteNewPage() && !s.hasLevelingRoute() {
		return true
	}
	if s.needsLevelingRoute() && s.wroteNewPage() && s.hasLevelingRoute() && !s.routeStagesMeasured() {
		return true
	}
	if s.calcNeedsRefresh() {
		return true
	}
	if parked, _, _ := s.parkedOffEndgame(); parked {
		return true
	}
	if s.endgameWeakerThanMeasuredStage() {
		return true
	}
	if spiritOverReserved(snap, calc) {
		return true
	}
	if len(underlinkedSkillGroups(snap)) > 0 {
		return true
	}
	if snap.Level >= 90 && unspentPassiveCount(snap) >= 5 {
		return true
	}
	return false
}

func incompleteBuildNudge(s *MCPSession) string {
	if s == nil {
		return rejectCannedNudge
	}
	snap := s.live()
	parts := []string{"目前這套還沒做完。請繼續呼叫工具補齊，不要用視窗快照帶過。"}
	if empty := emptyCoreSlots(snap); len(empty) > 0 {
		parts = append(parts, "空欄位："+strings.Join(empty, "、")+"。請用真實底材／傳奇與詞綴填滿所有核心欄位。")
	}
	if bare := bareSkillGroups(snap); len(bare) > 0 {
		parts = append(parts, "副技能還沒掛輔助："+strings.Join(bare, "、")+"。請用 webpob_edit_support 補上符合機制的輔助。")
	}
	if under := underlinkedSkillGroups(snap); len(under) > 0 {
		parts = append(parts, "副技能輔助還沒掛滿："+strings.Join(under, "、")+"。請用 webpob_edit_support 把該組輔助補齊。")
	}
	if left := campaignGearLeft(snap); len(left) > 0 {
		parts = append(parts, campaignGearHint(snap))
	}
	if warns := sessionSkillWarnings(s, snap); len(warns) > 0 {
		sawSupport := false
		for _, w := range warns {
			switch asString(w["reason"]) {
			case "classMismatch":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "主技能與職業不符。"
				}
				parts = append(parts, detail+" 請立刻用 webpob_edit_skill 或 webpob_new_build 換成該職業能用、也符合玩家要求的技能（用 webpob_read_description 查該職業可用的技能再比較）。")
			case "copiedSample":
			case "areaReduced":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "有輔助在縮小範圍。"
				}
				parts = append(parts, detail)
			case "tooManySupports":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "技能組輔助數量超過寶石插槽。"
				}
				parts = append(parts, detail+" 這套還沒完成，請拿掉多的輔助。")
			case "duplicateSupport":
				detail := asString(w["detailTw"])
				if detail == "" {
					detail = "同一顆輔助插在兩個技能組。"
				}
				parts = append(parts, detail+" 請拿掉重複的輔助。")
			default:
				sawSupport = true
			}
		}
		if sawSupport {
			parts = append(parts, "有輔助寶石的 requireSkillTypes 與主動技能不符，請換成真正匹配技能標籤與機制的輔助。")
		}
	}
	if affix := itemAffixWarnings(snap); len(affix) > 0 {
		sawDup := false
		for _, w := range affix {
			if asString(w["reason"]) == "duplicateModGroup" {
				sawDup = true
				break
			}
		}
		if sawDup {
			parts = append(parts, "itemWarnings duplicateModGroup：同一詞綴家族不能在同一件上疊兩條。請只留一條該家族詞綴再寫。")
		} else {
			sawRange := false
			for _, w := range affix {
				if asString(w["reason"]) == "unrolledAffix" {
					sawRange = true
					break
				}
			}
			if sawRange {
				parts = append(parts, "itemWarnings unrolledAffix：詞綴還是層級範圍，不是骰出的成品。請寫單一數值，不要寫 +(60-79) 或 Adds (93-119) to (142-182)。")
			} else {
				parts = append(parts, "itemWarnings unobtainableAffix：有詞綴不能在該底材上骰出。請改成嵌入 PoE2 詞綴資料裡這個底材能出現的詞綴，不要發明詞綴。")
			}
		}
	}
	calc := sessionCalc(s)
	if calc.Available {
		if gaps := windowResGaps(snap, calc); len(gaps) > 0 {
			parts = append(parts, resistHeadroomHint(snap, calc, gaps))
		} else if snap.Level >= 90 {
			parts = append(parts, resistHeadroomLine(snap, calc))
		}
	}
	if extra := endgameWindowWorkHint(snap, calc); extra != "" {
		parts = append(parts, extra)
	}
	if extra := unfinishedWindowWorkHint(snap, calc); extra != "" {
		parts = append(parts, extra)
	}
	if offenceLooksBroken(snap, calc) {
		parts = append(parts, "主技能頻率或 DPS 不像完成的 90/99 配裝（常見約 0.13/s 或兩位數 DPS）。請檢查輔助裡誰加了冷卻，換成不鎖冷卻的輔助，再 webpob_calc。")
	}
	if extra := s.stageDPSWorkHint(); extra != "" {
		parts = append(parts, extra)
	}
	if maxAscendancyForLevel(snap.Level) > 0 && displayedAscendancyCount(snap) == 0 {
		parts = append(parts, fmt.Sprintf("昇華還是 0/%d。這是視窗現在的昇華事實。", maxAscendancyForLevel(snap.Level)))
	}
	if treeIsOnlyClassStart(snap) {
		parts = append(parts, "目前只有職業起點，還沒點其他天賦。這是視窗現在的天賦事實。")
	}
	if s.wroteNewPage() && !s.hasMechanismPlan() && s.hub != nil && len(s.hub.studySamples()) > 0 {
		parts = append(parts, "還沒寫機制藍圖。請先 webpob_set_blueprint：比較兩個以上方向、說明與樣本的差異、填 coverage（damage_delivery／clear／boss／defense／sustain／spirit），再組裝備與技能。")
	}
	if extra := s.missingRouteWorkNote(); extra != "" {
		parts = append(parts, extra)
	}
	if s.needsLevelingRoute() && s.wroteNewPage() && s.hasLevelingRoute() && !s.routeStagesMeasured() {
		if unmeasured := s.unmeasuredRouteStages(); len(unmeasured) > 0 {
			parts = append(parts, "1–99 路線已寫入。尚未列入抽查："+joinInts(unmeasured, "／")+"。")
		} else {
			parts = append(parts, "1–99 路線已寫入。尚未列入抽查的階段仍有。")
		}
	}
	if extra := s.parkedOffEndgameNote(); extra != "" {
		parts = append(parts, extra)
	}
	if s.calcNeedsRefresh() {
		parts = append(parts, "改過裝備／技能／天賦／等級後還沒用目前這一套 webpob_calc。視窗裡舊的 DPS／生命不能當成這次量測。請先 webpob_apply 再 webpob_calc，同時看主技能 DPS 與生命／護甲／抗性／有效生命，再一次改一件。不要停在骨架。")
	}
	parts = append(parts, "選輔助前先看主動技能的 tags／skillTypes 與 compatibleSupports，並用 webpob_calc 核對有掛上。一次改一件，輸出和防禦一起拉，自己根據 live calc 判斷還要不要繼續。同時配上符合機制的副技能與精魂（Spirit）持續增益。不要整組複製樣本技能套餐。對玩家說明時技能／輔助／昇華／物品必須和視窗一致。")
	return strings.Join(parts, " ")
}

func (s *MCPSession) countCalls(name string) int {
	n := 0
	for _, c := range s.Calls() {
		if c == name {
			n++
		}
	}
	return n
}

func shouldAttachInspectWork(name string) bool {
	switch name {
	case ToolReadDesc, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolCalc, ToolReadBuild, ToolAuditBuild, ToolBossBenchmarks:
		return true
	}
	return false
}

func (s *MCPSession) attachInspectWork(out map[string]any) {
	if s == nil || out == nil {
		return
	}
	if s.windowHoldsDraft() {
		out["windowExists"] = true
	}
	out["descReads"] = s.countCalls(ToolReadDesc)
	out["editLevelCalls"] = s.countCalls(ToolEditLevel)
	s.attachSessionProgress(out)
}

func (s *MCPSession) endgameNeedsPhase1Work() bool {
	if s == nil || !s.wroteNewPage() {
		return false
	}
	snap := s.live()
	calc := sessionCalc(s)
	if snap.Level < 90 {
		if saved, ok := s.loadStageSnap(99); ok {
			snap = saved
			calc, _ = s.loadStageCalc(99)
		} else if saved, ok := s.loadStageSnap(100); ok {
			snap = saved
			calc, _ = s.loadStageCalc(100)
		} else {
			return false
		}
	}
	if !calcLooksLive(calc) {
		return false
	}
	for _, w := range endgameSynergyHeadroomWarnings(snap, calc) {
		r := asString(w["reason"])
		if r == "endgameOffenseWeak" || r == "bossOneShotRisk" {
			return true
		}
	}
	return false
}

func (s *MCPSession) missingRouteWorkNote() string {
	if s == nil || s.hasLevelingRoute() || !s.wroteNewPage() {
		return ""
	}
	if s.endgameNeedsPhase1Work() {
		return ""
	}
	return "1–99 路線尚未寫入。"
}

var standardRouteMilestones = []int{1, 12, 30, 60, 90}

func (s *MCPSession) missingRouteMilestones() []int {
	if s == nil || !s.hasLevelingRoute() {
		return nil
	}
	have := map[int]bool{}
	for _, lv := range s.routeLevelList() {
		have[lv] = true
	}
	for _, lv := range s.measuredLevelList() {
		have[lv] = true
	}
	var missing []int
	for _, lv := range standardRouteMilestones {
		if !have[lv] {
			missing = append(missing, lv)
		}
	}
	return missing
}

func (s *MCPSession) missingRouteMilestoneNote() string {
	missing := s.missingRouteMilestones()
	if len(missing) == 0 {
		return ""
	}
	var parts []string
	for _, lv := range missing {
		parts = append(parts, fmt.Sprintf("Lv.%d 尚未寫入升級路線，也尚未量測。", lv))
	}
	return strings.Join(parts, " ")
}

func (s *MCPSession) missingLevel1Route() bool {
	for _, lv := range s.missingRouteMilestones() {
		if lv == 1 {
			return true
		}
	}
	return false
}

func (s *MCPSession) missingLevel1RouteNote() string {
	return s.missingRouteMilestoneNote()
}

func (s *MCPSession) inspectWorkHint() string {
	if s == nil {
		return ""
	}
	nDesc := s.countCalls(ToolReadDesc)
	nStudy := s.countCalls(ToolStudyBuilds)
	nLevel := s.countCalls(ToolEditLevel)
	nCalc := s.countCalls(ToolCalc)
	nNew := s.countCalls(ToolNewBuild)
	nEquip := s.countCalls(ToolEditEquipment)
	wrote := s.wroteNewPage()
	liveWindow := s.windowHoldsDraft()
	hasRoute := s.hasLevelingRoute()
	var parts []string
	if extra := s.missingRouteWorkNote(); extra != "" {
		parts = append(parts, extra)
	}
	if nDesc >= 4 && nNew == 0 && !wrote {
		parts = append(parts, "已 webpob_read_description "+strconv.Itoa(nDesc)+" 次，這只是檢視。視窗還沒寫入 BD。請選定機制後 webpob_set_blueprint，再用 webpob_new_build 寫入（玩家要 lv1–99 就 level=99），不要再連讀同一批敘述。")
	}
	if wrote && !liveWindow {
		parts = append(parts, "終局草稿還沒套用到本機視窗。請立刻 webpob_apply 再 webpob_calc，不要把草稿當成視窗上的配裝。")
	}
	if liveWindow && !hasRoute {
		if s.endgameNeedsPhase1Work() {
			parts = append(parts, "終局已在本機視窗，但目前終局仍有輸出偏弱或頭目致命風險：請先完成第一階段（拉高終局 DPS 與防禦，必要時用 webpob_edit_active + webpob_apply 實算對比其他候選主動技能），達標後再進入 1–99 升級路線。")
		} else {
			parts = append(parts, "終局已在本機視窗。1–99 路線尚未寫入。edit_level 次數="+strconv.Itoa(nLevel)+"。")
		}
	}
	if wrote && hasRoute {
		levels := s.routeLevelList()
		parts = append(parts, "1–99 路線已寫入（階段 "+joinInts(levels, "／")+"）。已量測等級："+joinInts(s.measuredLevelList(), "／")+"。")
		if unmeasured := s.unmeasuredRouteStages(); len(unmeasured) > 0 {
			parts = append(parts, "尚未列入 measuredLevels："+joinInts(unmeasured, "／")+"。")
		}
		if extra := s.appliedNoncompliantWorkNote(); extra != "" {
			parts = append(parts, extra)
		}
		if extra := s.parkedOffEndgameNote(); extra != "" {
			parts = append(parts, extra)
		}
	}
	if wrote && nEquip >= 8 && nLevel == 0 && nCalc == 0 {
		parts = append(parts, "已 webpob_edit_equipment "+strconv.Itoa(nEquip)+" 次。已量測等級："+joinInts(s.measuredLevelList(), "／")+"。")
	}
	if wrote && nCalc > 0 && nStudy > 0 && nLevel == 0 && !hasRoute && !s.endgameNeedsPhase1Work() {
		parts = append(parts, "已有 live 視窗與 calc。1–99 路線尚未寫入。已量測等級："+joinInts(s.measuredLevelList(), "／")+"。")
	}
	if s.calcNeedsRefresh() {
		parts = append(parts, "上次寫入後還沒 apply＋calc。不要引用上一次 apply 的 DPS／平均擊中／投射物。")
	}
	if hint := campaignGearHint(s.live()); hint != "" {
		parts = append(parts, hint)
	}
	if extra := s.stageDPSWorkHint(); extra != "" {
		parts = append(parts, extra)
	}
	if extra := s.stageEHPWorkHint(); extra != "" {
		parts = append(parts, extra)
	}
	if !s.endgameNeedsPhase1Work() {
		if extra := s.missingLevel1RouteNote(); extra != "" {
			parts = append(parts, extra)
		}
	}
	if extra := endgameWindowWorkHint(s.live(), sessionCalc(s)); extra != "" {
		parts = append(parts, extra)
	}
	if extra := unfinishedWindowWorkHint(s.live(), sessionCalc(s)); extra != "" {
		parts = append(parts, extra)
	}
	if live := s.live(); len(s.stageSetupProblemsHere(live)) > 0 {
		parts = append(parts, "目前階段不合規（compliant=false／stageFitsLevel=false）。看 cannotUseSkills／cannotWearItems／complianceProblems，先換成這個等級能用的再離開。可選 webpob_audit_build，不會自動跑，也不會擋住 webpob_edit_level。")
	}
	if extra := s.unmeasuredCurrentStageNote(); extra != "" {
		parts = append(parts, extra)
	}
	if extra := s.appliedNoncompliantWorkNote(); extra != "" {
		found := false
		for _, p := range parts {
			if strings.Contains(p, extra) {
				found = true
				break
			}
		}
		if !found {
			parts = append(parts, extra)
		}
	}
	return dedupeHintText(strings.Join(parts, " "))
}

func endgameWindowWorkHint(snap Snapshot, calc LiveCalc) string {
	var parts []string
	if endgameOutputLow(snap, calc) {
		parts = append(parts, fmt.Sprintf("目前 %d 級 DPS %.2f。這是視窗現在的輸出事實，不是做完的定義；不要因為高於更弱的戰役階段就停。請繼續改裝備／天賦／輔助把輸出和防禦層一起拉上去。", snap.Level, calc.DPS))
	}
	if endgameDefenseThin(snap, calc) {
		parts = append(parts, fmt.Sprintf("目前 %d 級防禦層偏薄（生命 %.0f、能量護盾 %.0f、護甲 %.0f、閃避 %.0f、格擋 %.0f、有效生命 %.0f）。DPS 達不達角色等級×100 不是完成定義；請繼續改裝備／天賦把能量護盾／格擋／護甲／閃避／生命拉起來。", snap.Level, calc.Life, calc.EnergyShield, calc.Armour, calc.Evasion, calc.Block, calc.EffectiveHP))
	}
	if snap.Level >= 90 && calc.Available {
		if hint := resistHeadroomLine(snap, calc); hint != "" {
			parts = append(parts, hint)
		}
	}
	for _, row := range endgameHeadroomLines(snap, calc) {
		if d := asString(row["detailTw"]); d != "" {
			parts = append(parts, d)
		}
	}
	if leftoverSpirit(snap, calc) {
		parts = append(parts, leftoverSpiritDetailFor(snap, calc))
	}
	return strings.Join(parts, " ")
}

func hitChanceLow(calc LiveCalc) bool {
	return calc.Available && calc.HitChance > 0 && calc.HitChance < 90
}

func mechanicConflictWarnings(snap Snapshot, calc LiveCalc) []map[string]any {
	var out []map[string]any
	add := func(reason, detail string) {
		out = append(out, map[string]any{
			"reason":   reason,
			"detailTw": detail,
		})
	}
	for _, w := range weaponTypeMismatchWarnings(snap) {
		out = append(out, w)
	}
	if id := allocatedKeystoneID(snap, "Embrace the Night"); id != 0 {
		if names := enabledSpiritSkillNames(snap); len(names) > 0 {
			add("spiritKeystoneConflict", "天賦「擁抱黑夜」會把精魂變成 0，但還啟用了精魂技能："+strings.Join(names, "、")+"。請立刻 webpob_edit_passives remove "+strconv.Itoa(id)+" 拿掉擁抱黑夜，或關掉／拿掉那些之捷。")
		} else if calc.Available && calc.Spirit <= 0 {
			add("spiritKeystoneConflict", "天賦「擁抱黑夜」把精魂變成 0/0。不要再掛之捷。若這套需要精魂技能，請 remove nodeId "+strconv.Itoa(id)+"。")
		}
	} else if calc.Available && calc.Spirit <= 0 {
		if names := enabledSpiritSkillNames(snap); len(names) > 0 {
			add("spiritZeroConflict", "目前最大精魂是 0，但還啟用了精魂技能："+strings.Join(names, "、")+"。請關掉那些技能，或拿掉把精魂歸零的天賦。")
		}
	}
	if id := allocatedKeystoneID(snap, "Giant's Blood"); id != 0 {
		add("giantsBloodReq", "天賦「巨人之血」會把軍用武器（含十字弓）的力量／敏捷／智慧需求變成三倍。未滿足屬性警告已按三倍計算。若裝備因此穿不上、DPS 崩掉，請 webpob_edit_passives remove "+strconv.Itoa(id)+" 拿掉巨人之血。")
	}
	if names := plannedFuseWithoutDetonator(snap); len(names) > 0 {
		add("timedFuseNoDetonator", timedFuseNoDetonatorDetail(snap, names))
	}
	if id := allocatedKeystoneID(snap, "Withering Disintegration"); id != 0 {
		if names := enabledDoTOrIgniteSupportNames(snap); len(names) > 0 {
			add("witheringDisintegrationDot", "天賦「凋零崩解」會讓你造成的持續傷害為 0，但還掛了持續傷害／點燃輔助："+strings.Join(names, "、")+"。請立刻 webpob_edit_passives remove "+strconv.Itoa(id)+" 拿掉凋零崩解，或拿掉那些輔助。")
		}
	}
	return out
}

func weaponTypeMismatchWarnings(snap Snapshot) []map[string]any {
	weapon := slotItem(snap, "Weapon 1")
	base := LookupItemBase(itemCatalogBase(weapon))
	if base == nil {
		return nil
	}
	have := strings.ToLower(strings.TrimSpace(base.Type) + " " + strings.Join(base.Tags, " "))
	hasCrossbow := strings.Contains(have, "crossbow")
	hasBow := strings.Contains(have, "bow") && !hasCrossbow
	var out []map[string]any
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info == nil {
				continue
			}
			need := weaponRequirementTypes(info)
			needBow, needXbow := false, false
			for _, t := range need {
				switch strings.ToLower(t) {
				case "bow":
					needBow = true
				case "crossbow", "crossbowammoskill":
					needXbow = true
				}
			}
			skillTw := displayNameTW(info)
			if skillTw == "" {
				skillTw = info.En
			}
			if needBow && !needXbow && hasCrossbow {
				out = append(out, map[string]any{
					"reason":   "weaponTypeMismatch",
					"skill":    g.SkillID,
					"skillTw":  skillTw,
					"weapon":   base.Name,
					"detailTw": "技能「" + skillTw + "」需要弓，但主手是十字弓（" + base.Name + "）。請換成弓，或把技能改成這把十字弓能用的技能（用 webpob_read_description 查 weaponRequirements）。",
				})
			}
			if needXbow && !needBow && hasBow {
				out = append(out, map[string]any{
					"reason":   "weaponTypeMismatch",
					"skill":    g.SkillID,
					"skillTw":  skillTw,
					"weapon":   base.Name,
					"detailTw": "技能「" + skillTw + "」需要十字弓，但主手是弓（" + base.Name + "）。請換成十字弓，或改技能。",
				})
			}
		}
	}
	return out
}

func enabledSpiritSkillNames(snap Snapshot) []string {
	return spiritSkillNames(snap, false)
}

func disabledSpiritSkillNames(snap Snapshot) []string {
	return spiritSkillNames(snap, true)
}

func spiritSkillNames(snap Snapshot, disabledOnly bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			off := grp.Disabled || g.Disabled
			if disabledOnly != off {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if !gemIsSpiritSkill(g, info) {
				continue
			}
			name := g.NameSpec
			if info != nil {
				if tw := displayNameTW(info); tw != "" {
					name = tw
				} else if info.En != "" {
					name = info.En
				}
			}
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func gemIsSpiritSkill(g Gem, info *GemInfo) bool {
	blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
	if info != nil {
		blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw+" "+strings.Join(info.Tags, " "))
	}
	if strings.Contains(blob, "herald") || strings.Contains(blob, "之捷") ||
		strings.Contains(blob, "aura") || strings.Contains(blob, "光環") || strings.Contains(blob, "光环") ||
		strings.Contains(blob, "spirit") || strings.Contains(blob, "精魂") ||
		strings.Contains(blob, "banner") {
		return true
	}
	if info == nil {
		return false
	}
	for _, t := range info.Tags {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "herald", "aura", "spirit", "persistent", "banner":
			return true
		}
	}
	return false
}

func plannedFuseWithoutDetonator(snap Snapshot) []string {
	var fused []string
	hasOtherDetonator := false
	fusedIDs := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		var active Gem
		var activeInfo *GemInfo
		hasFuse := false
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if isSupportGem(g) || (info != nil && strings.EqualFold(info.Cat, "support")) {
				if gemIsPlannedFuse(g, info) {
					hasFuse = true
				}
				continue
			}
			if active.SkillID == "" && active.NameSpec == "" {
				active = g
				activeInfo = info
			}
		}
		if hasFuse && (activeInfo != nil || active.SkillID != "" || active.NameSpec != "") {
			name := strings.TrimSpace(active.NameSpec)
			if activeInfo != nil {
				if tw := displayNameTW(activeInfo); tw != "" {
					name = tw
				} else if activeInfo.En != "" {
					name = activeInfo.En
				}
			}
			if name == "" {
				name = active.SkillID
			}
			if name == "" {
				name = "計妥引線所在技能"
			}
			fused = append(fused, name)
			fusedIDs[strings.ToLower(active.SkillID)] = true
			if activeInfo != nil {
				fusedIDs[strings.ToLower(activeInfo.ID)] = true
				fusedIDs[strings.ToLower(activeInfo.En)] = true
			}
		}
	}
	if len(fused) == 0 {
		return nil
	}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if info == nil || !skillIsDetonator(info) {
				continue
			}
			id := strings.ToLower(g.SkillID + " " + info.ID + " " + info.En)
			skip := false
			for k := range fusedIDs {
				if k != "" && strings.Contains(id, k) {
					skip = true
					break
				}
			}
			if !skip {
				hasOtherDetonator = true
				break
			}
		}
	}
	if hasOtherDetonator {
		return nil
	}
	return fused
}

func timedFuseNoDetonatorDetail(snap Snapshot, names []string) string {
	msg := "輔助「計妥引線」掛在 " + strings.Join(names, "、") + " 上。計妥引線會阻止擲彈自己爆炸，必須用有 Detonator 標籤的技能引爆。目前配裝沒有引爆技能，技能不會爆炸（冷卻擲彈只是在等引爆）。閃光擲彈沒有 Detonator 標籤，不能引爆。"
	dets := catalogDetonatorSkillNames(snap, names, 4)
	if len(dets) > 0 {
		msg += "請 webpob_edit_active 掛這套可用的引爆技能（" + strings.Join(dets, "、") + "），或拿掉／換成其他輔助再 webpob_calc。不要把閃光擲彈等非 Detonator 技能當成引爆。"
	} else {
		msg += "請拿掉／換成其他輔助，或裝備真正有 Detonator 標籤的技能再 webpob_calc。不要把閃光擲彈等非 Detonator 技能當成引爆。"
	}
	return msg
}

func catalogDetonatorSkillNames(snap Snapshot, skipNames []string, limit int) []string {
	if limit <= 0 {
		limit = 3
	}
	skip := map[string]bool{}
	for _, n := range skipNames {
		if k := strings.ToLower(strings.TrimSpace(n)); k != "" {
			skip[k] = true
		}
	}
	type cand struct {
		score int
		label string
	}
	var list []cand
	for _, g := range allGems() {
		if g == nil || !skillIsDetonator(g) {
			continue
		}
		if strings.EqualFold(g.Cat, "support") || strings.EqualFold(g.Kind, KindSupport) {
			continue
		}
		if skillIsGrenade(g) {
			continue
		}
		if !skillUsableByClass(g, snap.ClassName) {
			continue
		}
		tw := displayNameTW(g)
		en := strings.TrimSpace(g.En)
		if tw == "" {
			tw = en
		}
		if tw == "" {
			continue
		}
		if skip[strings.ToLower(tw)] || skip[strings.ToLower(en)] || skip[strings.ToLower(g.ID)] {
			continue
		}
		label := tw
		if en != "" && !strings.EqualFold(en, tw) {
			label = tw + "／" + en
		}
		list = append(list, cand{score: detonatorWeaponScore(g, snap), label: label})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].label < list[j].label
	})
	seen := map[string]bool{}
	var out []string
	for _, c := range list {
		key := strings.ToLower(c.label)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c.label)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func detonatorWeaponScore(info *GemInfo, snap Snapshot) int {
	if info == nil {
		return 0
	}
	score := 0
	if len(info.Cls) > 0 {
		score++
	}
	want := equippedWeaponType(snap)
	skillW := skillWeaponType(info)
	if want != "" && skillW != "" && strings.EqualFold(want, skillW) {
		score += 3
	}
	if strings.EqualFold(want, "Crossbow") {
		for _, t := range append(append([]string{}, info.Tags...), info.Stypes...) {
			low := strings.ToLower(strings.TrimSpace(t))
			if low == "crossbowammoskill" || low == "ammunition" {
				score += 2
			}
		}
	}
	return score
}

func equippedWeaponType(snap Snapshot) string {
	if it := slotItem(snap, "Weapon 1"); itemSlotFilled(it) {
		if b := itemBaseOf(it); b != nil && strings.TrimSpace(b.Type) != "" {
			return b.Type
		}
	}
	if t := classWeaponType[snap.ClassName]; t != "" {
		return t
	}
	return ""
}

func gemIsPlannedFuse(g Gem, info *GemInfo) bool {
	blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
	if info != nil {
		blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw)
	}
	return strings.Contains(blob, "planned fuse") || strings.Contains(blob, "plannedfuse") ||
		strings.Contains(blob, "計妥引線") || strings.Contains(blob, "预设引信") || strings.Contains(blob, "預設引信")
}

func enabledDoTOrIgniteSupportNames(snap Snapshot) []string {
	var out []string
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if !gemIsDoTOrIgniteSupport(g, info) {
				continue
			}
			name := g.NameSpec
			if info != nil {
				if tw := displayNameTW(info); tw != "" {
					name = tw
				} else if info.En != "" {
					name = info.En
				}
			}
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func gemIsDoTOrIgniteSupport(g Gem, info *GemInfo) bool {
	isSup := isSupportGem(g)
	if info != nil && (strings.EqualFold(info.Cat, "support") || info.Kind == KindSupport) {
		isSup = true
	}
	if !isSup {
		return false
	}
	blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
	if info != nil {
		blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw+" "+info.Zh+" "+strings.Join(info.Tags, " ")+" "+info.Desc+" "+info.DescZhTw)
	}
	keys := []string{
		"combustion", "ignite", "burning", "poison", "bleed", "wither", "decay",
		"damage over time",
		"燃燒", "燃烧", "點燃", "点燃", "中毒", "流血", "凋零", "持續傷害", "持续伤害",
	}
	for _, k := range keys {
		if strings.Contains(blob, k) {
			return true
		}
	}
	return false
}

func skillIsGrenade(info *GemInfo) bool {
	if info == nil {
		return false
	}
	for _, t := range append(append([]string{}, info.Tags...), info.Stypes...) {
		if strings.EqualFold(strings.TrimSpace(t), "grenade") {
			return true
		}
	}
	blob := strings.ToLower(info.En + " " + info.ZhTw)
	return strings.Contains(blob, "grenade") || strings.Contains(blob, "擲彈") || strings.Contains(blob, "榴弹")
}

func skillIsDetonator(info *GemInfo) bool {
	if info == nil {
		return false
	}
	for _, t := range append(append([]string{}, info.Tags...), info.Stypes...) {
		if strings.EqualFold(strings.TrimSpace(t), "detonator") {
			return true
		}
	}
	return false
}

func unusedSpirit(snap Snapshot, calc LiveCalc) bool {
	if snap.Level < 40 {
		return false
	}
	if spiritSkillEquipped(snap) {
		return false
	}
	if !calc.Available || calc.Spirit <= 0 {
		return false
	}
	return calc.UnreservedSpirit >= calc.Spirit
}

func leftoverSpirit(snap Snapshot, calc LiveCalc) bool {
	if snap.Level < 90 || !calc.Available || unusedSpirit(snap, calc) || spiritOverReserved(snap, calc) {
		return false
	}
	return calc.Spirit > 0 && calc.UnreservedSpirit >= 5
}

func unusedSpiritDetail(calc LiveCalc) string {
	if calc.Spirit > 0 && calc.UnreservedSpirit >= calc.Spirit-0.5 {
		return fmt.Sprintf("精魂剩餘 %.0f/%.0f，完全沒用。持續精魂技能／之捷／Herald／防禦增益是免費的輸出與防禦層。", calc.UnreservedSpirit, calc.Spirit)
	}
	return fmt.Sprintf("精魂剩餘 %.0f/%.0f，計算上還沒花掉。持續精魂技能／之捷／Herald／防禦增益是免費的輸出與防禦層。", calc.UnreservedSpirit, calc.Spirit)
}

func leftoverSpiritDetail(calc LiveCalc) string {
	msg := fmt.Sprintf("精魂剩餘 %.0f/%.0f。持續精魂技能／之捷／Herald／防禦增益是免費的輸出與防禦層。", calc.UnreservedSpirit, calc.Spirit)
	if calc.UnreservedSpirit >= 30 {
		msg += fmt.Sprintf("精魂還剩 %.0f 沒用（>=30），這是缺少的終局層。", calc.UnreservedSpirit)
	}
	return msg
}

func unusedSpiritDetailFor(snap Snapshot, calc LiveCalc) string {
	return appendSpiritCandidates(unusedSpiritDetail(calc), snap, calc)
}

func leftoverSpiritDetailFor(snap Snapshot, calc LiveCalc) string {
	return appendSpiritCandidates(leftoverSpiritDetail(calc), snap, calc)
}

func disabledSpiritSkillsTW(snap Snapshot) []string {
	var out []string
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			if !grp.Disabled && !g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if !gemIsSpiritSkill(g, info) {
				continue
			}
			zhTw := strings.TrimSpace(gemNameTW(g))
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.NameSpec)
			}
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.SkillID)
			}
			key := strings.ToLower(zhTw)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, zhTw)
		}
	}
	return out
}

func appendSpiritCandidates(msg string, snap Snapshot, calc LiveCalc) string {
	if snap.Level < 90 || calc.UnreservedSpirit < 30 {
		return msg
	}
	if disabled := disabledSpiritSkillsTW(snap); len(disabled) > 0 {
		msg += "目前技能組裡還有已停用的精魂技能（" + strings.Join(disabled, "、") + "），可直接啟用或換上協同精魂技能，不要把 30+ 精魂空著。"
	}
	cands := spiritReservationCandidates(snap, calc.UnreservedSpirit)
	if len(cands) == 0 {
		return msg
	}
	return msg + "可掛真實精魂技能：" + formatSpiritCandidates(cands) + "。"
}

func gemHasReservation(g *GemInfo) bool {
	if g == nil {
		return false
	}
	if g.SpiritReserve > 0 {
		return true
	}
	for _, t := range g.Stypes {
		if strings.EqualFold(strings.TrimSpace(t), "HasReservation") {
			return true
		}
	}
	return false
}

func spiritReservationCandidates(snap Snapshot, leftover float64) []map[string]any {
	if leftover < 30 {
		return nil
	}
	equipped := map[string]bool{}
	mark := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			equipped[s] = true
		}
	}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			mark(g.SkillID)
			mark(g.NameSpec)
			if info := LookupGem(g.SkillID); info != nil {
				mark(info.ID)
				mark(info.En)
				mark(displayNameTW(info))
			} else if info := LookupGem(g.NameSpec); info != nil {
				mark(info.ID)
				mark(info.En)
				mark(displayNameTW(info))
			}
		}
	}
	type cand struct {
		g     *GemInfo
		cost  int
		score int
	}
	var list []cand
	for _, g := range allGems() {
		if g == nil || g.Kind != KindSkill || strings.EqualFold(g.Cat, "support") {
			continue
		}
		if !gemHasReservation(g) {
			continue
		}
		id := strings.ToLower(g.ID)
		if strings.Contains(id, "ascendancy") || strings.Contains(id, "unique") ||
			strings.Contains(id, "banner") || strings.Contains(id, "cultural") {
			continue
		}
		if equipped[strings.ToLower(g.ID)] || equipped[strings.ToLower(g.En)] || equipped[strings.ToLower(displayNameTW(g))] {
			continue
		}
		cost := g.SpiritReserve
		if cost > 0 && leftover > 0 && float64(cost) > leftover+0.5 {
			continue
		}
		if cost <= 0 && leftover < 30 {
			continue
		}
		list = append(list, cand{g: g, cost: cost, score: spiritReservationScore(g, cost)})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		if list[i].cost != list[j].cost {
			return list[i].cost < list[j].cost
		}
		return displayNameTW(list[i].g) < displayNameTW(list[j].g)
	})
	const maxSpiritCandidates = 8
	if len(list) > maxSpiritCandidates {
		list = list[:maxSpiritCandidates]
	}
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		row := map[string]any{
			"zhTw":  displayNameTW(c.g),
			"en":    c.g.En,
			"skill": playerSkillID(c.g),
		}
		if c.cost > 0 {
			row["spirit"] = c.cost
		}
		if sum := gemCatalogSummary(c.g); sum != "" {
			row["summary"] = sum
		}
		if need := spiritCandidateNeed(c.g); need != "" {
			row["need"] = need
		}
		out = append(out, row)
	}
	return out
}

func spiritReservationScore(g *GemInfo, cost int) int {
	if g == nil {
		return 0
	}
	id := strings.ToLower(strings.TrimSpace(g.ID) + " " + g.En + " " + displayNameTW(g))
	score := 0
	switch {
	case strings.Contains(id, "heraldofash") || strings.Contains(id, "herald of ash") || strings.Contains(id, "灰燼之捷"):
		score += 50
	case strings.Contains(id, "heraldofthunder") || strings.Contains(id, "herald of thunder") || strings.Contains(id, "閃電之捷"):
		score += 50
	case strings.Contains(id, "winddancer") || strings.Contains(id, "wind dancer") || strings.Contains(id, "風魔舞者"):
		score += 50
	case strings.Contains(id, "purityoffire") || strings.Contains(id, "purity of fire") || strings.Contains(id, "火焰淨化"):
		score += 48
	case strings.Contains(id, "purityofice") || strings.Contains(id, "purity of ice") || strings.Contains(id, "purityoflightning") || strings.Contains(id, "purity of lightning"):
		score += 36
	case strings.Contains(id, "heraldofice") || strings.Contains(id, "herald of ice") || strings.Contains(id, "冰霜之捷"):
		score += 40
	case strings.Contains(id, "heraldofblood") || strings.Contains(id, "herald of blood") || strings.Contains(id, "鮮血之捷"):
		score += 40
	case strings.Contains(id, "heraldofplague") || strings.Contains(id, "herald of plague") || strings.Contains(id, "瘟疫之捷"):
		score += 40
	}
	for _, t := range append(append([]string{}, g.Tags...), g.Stypes...) {
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "herald":
			score += 18
		case "aura":
			score += 8
		case "persistent", "buff":
			score += 2
		case "createsminion", "minion":
			score -= 20
		}
	}
	if strings.Contains(id, "warmth") || strings.Contains(id, "溫暖") {
		score -= 25
	}
	if cost > 0 {
		score += cost / 10
	}
	return score
}

func formatSpiritCandidates(cands []map[string]any) string {
	var parts []string
	for _, c := range cands {
		tw := strings.TrimSpace(asString(c["zhTw"]))
		if tw == "" {
			tw = strings.TrimSpace(asString(c["en"]))
		}
		if tw == "" {
			continue
		}
		if n := asInt(c["spirit"]); n > 0 {
			tw = fmt.Sprintf("%s（%d 精魂）", tw, n)
		}
		if need := strings.TrimSpace(asString(c["need"])); need != "" {
			tw += "（需" + need + "）"
		}
		if sum := strings.TrimSpace(asString(c["summary"])); sum != "" {
			tw += "：" + sum
		}
		parts = append(parts, tw)
	}
	return strings.Join(parts, "、")
}

func spiritCandidateNeed(g *GemInfo) string {
	if g == nil {
		return ""
	}
	f := factsOf(g)
	if f == nil || len(f.Require) == 0 {
		return ""
	}
	var needs []string
	seen := map[string]bool{}
	order := []token{tokShock, tokBleed, tokFreeze, tokIgnite, tokPoison}
	add := func(t token) {
		label := strings.TrimSpace(tokenLabelTW(t))
		if label == "" || seen[label] {
			return
		}
		seen[label] = true
		needs = append(needs, label)
	}
	for _, t := range order {
		if _, ok := f.Require[t]; ok {
			add(t)
		}
	}
	for t := range f.Require {
		add(t)
	}
	return strings.Join(needs, "／")
}

func formatNearestJewelSocketHint(rows []map[string]any) string {
	var parts []string
	for _, row := range rows {
		id := asInt(row["nodeId"])
		if id == 0 {
			continue
		}
		steps := asInt(row["nodesToAllocate"])
		parts = append(parts, fmt.Sprintf("nodeId %d（最短 %d 點）", id, steps))
	}
	if len(parts) == 0 {
		return ""
	}
	return "最近可連珠寶孔：" + strings.Join(parts, "／") + "。請 webpob_edit_passives add 該 path，再用那個 nodeId 鑲真實珠寶。"
}

func equippedSpiritSkillEffects(snap Snapshot) []map[string]any {
	var out []map[string]any
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			if !gemIsSpiritSkill(g, info) {
				continue
			}
			zhTw := strings.TrimSpace(g.NameSpec)
			en := ""
			if info != nil {
				if tw := displayNameTW(info); tw != "" {
					zhTw = tw
				}
				en = strings.TrimSpace(info.En)
			}
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.SkillID)
			}
			key := strings.ToLower(zhTw)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			row := map[string]any{"zhTw": zhTw}
			if en != "" {
				row["en"] = en
			}
			if info != nil {
				row["spiritReserve"] = info.SpiritReserve
				if sum := gemCatalogSummary(info); sum != "" {
					row["summary"] = sum
				}
				if need := spiritCandidateNeed(info); need != "" {
					row["need"] = need
				}
			}
			out = append(out, row)
		}
	}
	return out
}

// equippedSupportEffects lists every enabled support gem currently socketed,
// grouped by the active skill it supports, with the catalog's own effect text.
// Restriction clauses (Cannot support / 無法輔助 / Cannot inflict / 無法造成) are kept.
func equippedSupportEffects(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		parent := ""
		for _, g := range grp.Gems {
			if g.Disabled || isSupportGem(g) {
				continue
			}
			parent = gemDisplayTW(g)
			break
		}
		for _, g := range grp.Gems {
			if g.Disabled || !isSupportGem(g) {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			zhTw := gemDisplayTW(g)
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.NameSpec)
			}
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.SkillID)
			}
			row := map[string]any{
				"zhTw":    zhTw,
				"quality": g.Quality,
			}
			if g.Level > 0 {
				row["level"] = g.Level
			}
			if info != nil {
				if tw := strings.TrimSpace(displayNameTW(info)); tw != "" {
					row["zhTw"] = tw
				}
				if en := strings.TrimSpace(info.En); en != "" {
					row["en"] = en
				}
				if sum := supportEffectSummary(info); sum != "" {
					row["summary"] = sum
				}
				if stats := supportNumericStatLines(info, ""); len(stats) > 0 {
					row["statLines"] = stats
				}
			}
			if parent != "" {
				row["supports"] = parent
			}
			out = append(out, row)
		}
	}
	return out
}

func attachEquippedSupportEffects(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	rows := equippedSupportEffects(snap)
	if len(rows) == 0 {
		return
	}
	out["equippedSupportEffects"] = rows
}

func equippedUniqueEffects(snap Snapshot) []map[string]any {
	var out []map[string]any
	for _, it := range snap.Items {
		if !itemSlotFilled(it) || !itemRarityIsUnique(it.Lines) {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		g := uniqueCatalogIdentity(it)
		var mods []string
		nameTw := strings.TrimSpace(itemRareName(it.Lines))
		nameEn := ""
		base := itemCatalogBase(it)
		if g != nil {
			if tw := strings.TrimSpace(displayNameTW(g)); tw != "" {
				nameTw = tw
			}
			nameEn = strings.TrimSpace(g.En)
			if strings.TrimSpace(g.Base) != "" {
				base = strings.TrimSpace(g.Base)
			}
			mods = officialUniqueModLines(g)
		}
		if len(mods) == 0 {
			mods = itemExplicitModLines(it.Lines)
		}
		row := map[string]any{
			"slot": slot,
			"zhTw": nameTw,
			"base": base,
			"mods": mods,
		}
		if nameEn != "" {
			row["en"] = nameEn
		}
		out = append(out, row)
	}
	return out
}

func attachEquippedUniqueEffects(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	rows := equippedUniqueEffects(snap)
	if len(rows) == 0 {
		return
	}
	out["equippedUniqueEffects"] = rows
}

func mainSkillBaseFacts(snap Snapshot) map[string]any {
	gem, info, curPart := mainSkillPartInfo(snap)
	if info == nil {
		return nil
	}
	row := map[string]any{
		"zhTw":    displayNameTW(info),
		"en":      strings.TrimSpace(info.En),
		"level":   gem.Level,
		"quality": gem.Quality,
	}
	if info.Cooldown > 0 {
		row["baseCooldownSec"] = info.Cooldown
	}
	if info.CastTime > 0 {
		row["baseCastTimeSec"] = info.CastTime
	}
	if info.AttackSpeedMult > 0 {
		row["attackSpeedMultiplier"] = info.AttackSpeedMult
	}
	statSource := info.StatLines
	var activePart *GemPartInfo
	if len(info.Parts) > 1 {
		for i := range info.Parts {
			if info.Parts[i].Index == curPart {
				activePart = &info.Parts[i]
				break
			}
		}
		if activePart == nil && curPart >= 1 && curPart <= len(info.Parts) {
			activePart = &info.Parts[curPart-1]
		}
	}
	gemLevel := gem.Level
	if gemLevel <= 0 {
		gemLevel = 1
	}
	bonus, bonusSources := skillLevelBonusForGem(snap, info)
	effLevel := gemLevel + bonus
	row["level"] = gemLevel
	if bonus > 0 {
		row["bonusLevels"] = bonus
		row["bonusLevelSources"] = bonusSources
	}
	row["effectiveLevel"] = effLevel

	mult := info.AttackMult
	multLevels := info.LevelAttackMult
	if activePart != nil && activePart.AttackMultiplier > 0 {
		mult = activePart.AttackMultiplier
		if len(activePart.LevelAttackMult) > 0 {
			multLevels = activePart.LevelAttackMult
		} else if info.AttackMult > 0 && activePart.AttackMultiplier == info.AttackMult {
			multLevels = info.LevelAttackMult
		} else {
			multLevels = nil
		}
		if info.AttackMult > 0 && info.AttackMult != activePart.AttackMultiplier {
			skillMult := info.AttackMult
			if activePart.Index == 1 || len(info.Parts) == 0 {
				skillMult = attackMultiplierAtLevel(info.AttackMult, info.LevelAttackMult, effLevel)
			} else if p1 := gemPartByIndex(info, 1); p1 != nil && p1.AttackMultiplier > 0 {
				// skillAttackDamageMultiplierPct is the skill's own (part 1) multiplier.
				if p1.AttackMultiplier == info.AttackMult || len(p1.LevelAttackMult) > 0 {
					l1 := p1.LevelAttackMult
					if len(l1) == 0 {
						l1 = info.LevelAttackMult
					}
					skillMult = attackMultiplierAtLevel(p1.AttackMultiplier, l1, effLevel)
				}
			}
			row["skillAttackDamageMultiplierPct"] = skillMult
		}
	}
	if mult > 0 {
		used := effLevel
		lvlMult := attackMultiplierAtLevel(mult, multLevels, effLevel)
		if len(multLevels) > 0 {
			used = clampCatalogLevel(multLevels, effLevel)
		}
		row["attackDamageMultiplierPct"] = lvlMult
		row["attackDamageMultiplierLevel"] = used
		if mult != lvlMult {
			row["attackDamageMultiplierLv20Pct"] = mult
		}
	}
	if activePart != nil {
		statSource = activePartStatLines(info, activePart)
	}
	var conversions []string
	var keyStats []string
	for _, st := range statSource {
		s := strings.TrimSpace(st)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		if strings.Contains(low, "converted to") || strings.Contains(s, "轉換為") {
			conversions = append(conversions, s)
		}
		if len(keyStats) < 5 {
			keyStats = append(keyStats, s)
		}
	}
	if len(conversions) > 0 {
		row["damageConversions"] = conversions
	}
	if len(keyStats) > 0 {
		row["keyStatLines"] = keyStats
	}
	if len(info.Parts) > 1 {
		row["selectedPart"] = curPart
		if pname := selectedPartName(info, curPart); pname != "" {
			row["selectedPartName"] = pname
		}
	}
	return row
}

// activePartStatLines returns the stat lines that apply to the selected skill part:
// the part's own lines, plus skill-wide lines that are not specific to another part.
// Top-level StatLines merge every part's level stats, so a conversion that only
// exists on another part must not be reported for the active part.
func activePartStatLines(info *GemInfo, active *GemPartInfo) []string {
	if info == nil || active == nil {
		return nil
	}
	own := map[string]bool{}
	var out []string
	for _, st := range active.StatLines {
		st = strings.TrimSpace(st)
		if st == "" || own[st] {
			continue
		}
		own[st] = true
		out = append(out, st)
	}
	other := map[string]bool{}
	for _, p := range info.Parts {
		if p.Index == active.Index {
			continue
		}
		for _, st := range p.StatLines {
			st = strings.TrimSpace(st)
			if st != "" && !own[st] {
				other[st] = true
			}
		}
	}
	for _, st := range info.StatLines {
		st = strings.TrimSpace(st)
		if st == "" || own[st] || other[st] {
			continue
		}
		own[st] = true
		out = append(out, st)
	}
	return out
}

// attachStageCompletenessFacts reports objective stage state that compliant=true
// does not cover: compliant only means the current setup can be worn and used at
// this level. Significant unspent passive points and empty core equipment slots
// are listed as plain facts. This never blocks a tool and never changes compliant.
func attachStageCompletenessFacts(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	facts := map[string]any{}
	var notes []string
	if n := unspentPassiveCount(snap); n >= 5 {
		used := displayedPassiveCount(snap)
		budget := displayedPassiveBudget(snap.Level)
		facts["unspentPassives"] = n
		facts["allocatedPassives"] = used
		facts["passiveBudget"] = budget
		notes = append(notes, fmt.Sprintf("天賦 %d/%d，未分配 %d 點", used, budget, n))
	}
	if snap.Level >= 30 {
		var empty []string
		for _, slot := range emptyCoreSlots(snap) {
			empty = append(empty, slot)
		}
		if len(empty) > 0 {
			facts["emptyCoreSlots"] = empty
			notes = append(notes, "空的核心裝備欄："+strings.Join(empty, "、"))
		}
	}
	if calc.Available {
		if rem := spiritRemainingOf(calc); rem >= 30 {
			facts["spiritRemaining"] = rem
			notes = append(notes, fmt.Sprintf("精魂剩餘 %.0f", rem))
		}
	}
	if len(notes) == 0 {
		delete(out, "stageCompleteness")
		return
	}
	facts["level"] = snap.Level
	facts["noteTw"] = fmt.Sprintf("Lv.%d 目前狀態：%s。compliant=true 只代表這套在這個等級能穿能用，不代表這些欄位已配置。這是視窗現在的客觀狀態。", snap.Level, strings.Join(notes, "；"))
	out["stageCompleteness"] = facts
}

func spiritRemainingOf(calc LiveCalc) float64 {
	if calc.UnreservedSpirit > 0 {
		return calc.UnreservedSpirit
	}
	return 0
}

func attachMainSkillBaseFacts(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	facts := mainSkillBaseFacts(snap)
	if len(facts) == 0 {
		return
	}
	out["mainSkillBaseFacts"] = facts
}

func attachEquippedSpiritSkillEffects(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	rows := equippedSpiritSkillEffects(snap)
	if len(rows) == 0 {
		return
	}
	out["equippedSpiritSkillEffects"] = rows
}

// spiritReservationBreakdown itemizes every enabled gem whose catalog entry reserves
// Spirit: persistent Spirit skills and Spirit-reserving support gems (catalog field sr).
// Values come only from the gem catalog; nothing is estimated.
func spiritReservationBreakdown(snap Snapshot) ([]map[string]any, float64) {
	var rows []map[string]any
	sum := 0.0
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		parent := ""
		for _, g := range grp.Gems {
			if g.Disabled || isSupportGem(g) {
				continue
			}
			parent = gemDisplayTW(g)
			break
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			support := isSupportGem(g)
			if support {
				if info == nil || info.SpiritReserve <= 0 {
					continue
				}
			} else if !gemIsSpiritSkill(g, info) && (info == nil || info.SpiritReserve <= 0) {
				continue
			}
			row := map[string]any{"zhTw": gemDisplayTW(g)}
			if info != nil && strings.TrimSpace(info.En) != "" {
				row["en"] = strings.TrimSpace(info.En)
			}
			if support {
				row["kind"] = "support"
				if parent != "" {
					row["supports"] = parent
				}
			} else {
				row["kind"] = "skill"
			}
			if info != nil {
				row["spiritReserve"] = info.SpiritReserve
				sum += float64(info.SpiritReserve)
			}
			rows = append(rows, row)
		}
	}
	return rows, sum
}

func gemDisplayTW(g Gem) string {
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	if info != nil {
		if tw := strings.TrimSpace(displayNameTW(info)); tw != "" {
			return tw
		}
		if info.En != "" {
			return info.En
		}
	}
	if n := strings.TrimSpace(g.NameSpec); n != "" {
		return n
	}
	return strings.TrimSpace(g.SkillID)
}

func attachSpiritSummary(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil || !calc.Available || !calcLooksLive(calc) {
		return
	}
	reserved := spiritReservedAmount(calc)
	summary := map[string]any{
		"total":      calc.Spirit,
		"reserved":   reserved,
		"unreserved": calc.UnreservedSpirit,
		"labelTw":    fmt.Sprintf("已保留 %.0f / 上限 %.0f（未保留 %.0f）", reserved, calc.Spirit, calc.UnreservedSpirit),
	}
	if rows, itemized := spiritReservationBreakdown(snap); len(rows) > 0 {
		summary["skills"] = rows
		summary["itemizedReserved"] = itemized
		if diff := reserved - itemized; math.Abs(diff) > 0.5 {
			summary["unitemizedReserved"] = diff
			summary["note"] = fmt.Sprintf("逐項列出的精魂保留合計 %.0f，與視窗實算已保留 %.0f 相差 %.0f；差額來自未列出的來源（例如裝備、天賦或目錄未標精魂的寶石），不要把差額算到已列出的技能上。", itemized, reserved, diff)
		}
	} else if reserved > 0.5 {
		summary["itemizedReserved"] = 0
		summary["unitemizedReserved"] = reserved
		summary["note"] = fmt.Sprintf("視窗實算已保留 %.0f，但目前啟用的技能與輔助在目錄中沒有列出精魂保留；這 %.0f 來自未列出的來源。", reserved, reserved)
	}
	out["spiritReserved"] = reserved
	out["spiritUnreserved"] = calc.UnreservedSpirit
	out["spiritSummary"] = summary
}

func socketedJewelsFacts(snap Snapshot) (int, []map[string]any) {
	byID := map[int]Item{}
	for _, it := range snap.Items {
		if it.ID > 0 {
			byID[it.ID] = it
		}
	}
	allocated := map[int]bool{}
	for _, id := range allocatedJewelSocketIDs(snap) {
		allocated[id] = true
	}
	nodeIDs := make([]int, 0, len(snap.Jewels))
	for nodeID := range snap.Jewels {
		if allocated[nodeID] {
			nodeIDs = append(nodeIDs, nodeID)
		}
	}
	sort.Ints(nodeIDs)
	rows := make([]map[string]any, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		itemID := snap.Jewels[nodeID]
		if itemID <= 0 {
			continue
		}
		it, ok := byID[itemID]
		if !ok {
			continue
		}
		label := jewelBaseTW(itemCatalogBase(it), itemBaseOf(it))
		if label == "" {
			if base := itemCatalogBase(it); base != "" {
				label = base
			} else {
				label = "珠寶"
			}
		}
		rows = append(rows, map[string]any{
			"nodeId":     nodeID,
			"base":       label,
			"affixCount": len(itemExplicitModLines(it.Lines)),
			"affixes":    append([]string{}, itemExplicitModLines(it.Lines)...),
		})
	}
	return len(rows), rows
}

func attachSocketedJewelFacts(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	count, rows := socketedJewelsFacts(snap)
	out["socketedJewelCount"] = count
	out["socketedJewels"] = rows
}

func equippedActiveSkillsTW(snap Snapshot) []string {
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			zhTw := strings.TrimSpace(gemNameTW(g))
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.NameSpec)
			}
			if zhTw == "" {
				zhTw = strings.TrimSpace(g.SkillID)
			}
			key := strings.ToLower(zhTw)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, zhTw)
		}
	}
	return out
}

func attachEquippedActiveSkillsTW(out map[string]any, snap Snapshot) {
	if out == nil {
		return
	}
	out["equippedActiveSkillsTw"] = equippedActiveSkillsTW(snap)
}

func attachAttributeShortfall(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	sf := buildAttributeShortfall(snap, calc)
	if len(sf) == 0 {
		delete(out, "attributeShortfall")
		return
	}
	out["attributeShortfall"] = sf
	if summary := strings.TrimSpace(asString(sf["summaryTw"])); summary != "" {
		prev := strings.TrimSpace(asString(out["hint"]))
		if prev == "" {
			out["hint"] = summary
		} else if !strings.Contains(prev, summary) {
			out["hint"] = prev + " " + summary
		}
	}
}

func buildAttributeShortfall(snap Snapshot, calc LiveCalc) map[string]any {
	haveStr, haveDex, haveInt := characterAttributes(snap, calc)
	maxReqStr, maxReqDex, maxReqInt := 0, 0, 0
	var failingItems []map[string]any
	var failingWeapons []struct {
		it   Item
		base *ItemBase
	}
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		label, needStr, needDex, needInt := itemAttributeNeedOnBuild(snap, it)
		if label == "" {
			continue
		}
		if needStr > maxReqStr {
			maxReqStr = needStr
		}
		if needDex > maxReqDex {
			maxReqDex = needDex
		}
		if needInt > maxReqInt {
			maxReqInt = needInt
		}
		if needStr > haveStr || needDex > haveDex || needInt > haveInt {
			base := LookupItemBase(itemCatalogBase(it))
			row := map[string]any{
				"slot": strings.TrimSpace(it.Slot),
				"name": label,
			}
			if base != nil {
				row["base"] = base.Name
				if zh := strings.TrimSpace(base.ZhTw); zh != "" {
					row["zhTw"] = zh
				}
			}
			if needStr > haveStr {
				row["needStr"] = needStr
				row["strDeficit"] = needStr - haveStr
			}
			if needDex > haveDex {
				row["needDex"] = needDex
				row["dexDeficit"] = needDex - haveDex
			}
			if needInt > haveInt {
				row["needInt"] = needInt
				row["intDeficit"] = needInt - haveInt
			}
			failingItems = append(failingItems, row)
			if base != nil && (isMainHandType(base.Type) || isMartialWeaponItem(it)) {
				failingWeapons = append(failingWeapons, struct {
					it   Item
					base *ItemBase
				}{it: it, base: base})
			}
		}
	}

	strN, dexN, intN := supportAttributeCounts(snap)
	if req := strN * 5; req > maxReqStr {
		maxReqStr = req
	}
	if req := dexN * 5; req > maxReqDex {
		maxReqDex = req
	}
	if req := intN * 5; req > maxReqInt {
		maxReqInt = req
	}
	var failingSupports []map[string]any
	addSuppFail := func(attr string, count, have int) {
		capN := supportAttributeCapacity(have)
		if count <= capN {
			return
		}
		needAttr := count * 5
		row := map[string]any{
			"attr":         attr,
			"haveSupports": count,
			"limit":        capN,
			"needAttr":     needAttr,
			"deficit":      needAttr - have,
		}
		if names := overflowingSupportNames(snap, attr); len(names) > 0 {
			row["supports"] = names
		}
		failingSupports = append(failingSupports, row)
	}
	addSuppFail("str", strN, haveStr)
	addSuppFail("dex", dexN, haveDex)
	addSuppFail("int", intN, haveInt)

	strNeed := max(0, maxReqStr-haveStr)
	dexNeed := max(0, maxReqDex-haveDex)
	intNeed := max(0, maxReqInt-haveInt)
	if strNeed == 0 && dexNeed == 0 && intNeed == 0 {
		return nil
	}

	out := map[string]any{
		"have": map[string]any{
			"str": haveStr,
			"dex": haveDex,
			"int": haveInt,
		},
		"strNeed": strNeed,
		"dexNeed": dexNeed,
		"intNeed": intNeed,
	}
	if len(failingItems) > 0 {
		out["failingItems"] = failingItems
	}
	if len(failingSupports) > 0 {
		out["failingSupports"] = failingSupports
	}

	surplusIDs, surplusByAttr := surplusAttributeChoiceNodes(snap, haveStr, haveDex, haveInt, maxReqStr, maxReqDex, maxReqInt, 8)
	if len(surplusIDs) > 0 {
		out["surplusAttributeNodeIds"] = surplusIDs
		out["surplusAttributeNodesByAttr"] = surplusByAttr
	}

	if affixes := legalAttributeAffixExamples(snap, snap.Level, strNeed > 0, dexNeed > 0, intNeed > 0); len(affixes) > 0 {
		out["legalAttributeAffixes"] = affixes
	}

	var lowerWeapons []map[string]any
	seenWeapon := map[string]bool{}
	for _, fw := range failingWeapons {
		for _, cand := range lowerRequirementSameClassWeaponBases(snap, fw.it, fw.base, haveStr, haveDex, haveInt, snap.Level, 4) {
			key := strings.ToLower(asString(cand["name"]))
			if key == "" || seenWeapon[key] {
				continue
			}
			seenWeapon[key] = true
			lowerWeapons = append(lowerWeapons, cand)
			if len(lowerWeapons) >= 4 {
				break
			}
		}
		if len(lowerWeapons) >= 4 {
			break
		}
	}
	if len(lowerWeapons) > 0 {
		out["lowerRequirementWeaponBases"] = lowerWeapons
	}

	var parts []string
	var needLabels []string
	if strNeed > 0 {
		needLabels = append(needLabels, fmt.Sprintf("力量差 %d（目前 %d／需 %d）", strNeed, haveStr, maxReqStr))
	}
	if dexNeed > 0 {
		needLabels = append(needLabels, fmt.Sprintf("敏捷差 %d（目前 %d／需 %d）", dexNeed, haveDex, maxReqDex))
	}
	if intNeed > 0 {
		needLabels = append(needLabels, fmt.Sprintf("智慧差 %d（目前 %d／需 %d）", intNeed, haveInt, maxReqInt))
	}
	parts = append(parts, "屬性缺口："+strings.Join(needLabels, "、")+"。")
	if len(surplusIDs) > 0 {
		parts = append(parts, fmt.Sprintf("可一次改掉過剩屬性旅行節點 nodeIds=[%s]（每點 +5，請一次傳多個不同節點，不要反覆來回切同一顆節點）。", joinInts(surplusIDs, ",")))
	}
	if len(lowerWeapons) > 0 {
		var wlabels []string
		for _, w := range lowerWeapons {
			nm := asString(w["zhTw"])
			if nm == "" {
				nm = asString(w["name"])
			}
			wlabels = append(wlabels, fmt.Sprintf("%s(Lv.%d 需力%d/敏%d/智%d)", nm, asInt(w["level"]), asInt(w["reqStr"]), asInt(w["reqDex"]), asInt(w["reqInt"])))
		}
		parts = append(parts, "或換同類較低需求武器底材："+strings.Join(wlabels, "、")+"。")
	}
	if affixes, ok := out["legalAttributeAffixes"].([]map[string]any); ok && len(affixes) > 0 {
		parts = append(parts, "或在稀有飾品／防具補合法屬性詞綴（見 attributeShortfall.legalAttributeAffixes）。")
	}
	out["summaryTw"] = strings.Join(parts, " ")
	return out
}

func surplusAttributeChoiceNodes(snap Snapshot, haveStr, haveDex, haveInt, maxReqStr, maxReqDex, maxReqInt, limit int) ([]int, map[string]any) {
	if limit <= 0 {
		limit = 8
	}
	surplus := map[string]int{
		"str": haveStr - maxReqStr,
		"dex": haveDex - maxReqDex,
		"int": haveInt - maxReqInt,
	}
	grouped := map[string][]int{}
	for _, id := range allocatedAttributeChoiceNodeIDs(snap) {
		cur := nodeAttributeOverride(snap, id)
		if cur == "" {
			ds, dd, di := nodeDefaultAttributeBonus(id)
			switch {
			case ds > 0:
				cur = "str"
			case dd > 0:
				cur = "dex"
			case di > 0:
				cur = "int"
			default:
				cur = "unset"
			}
		}
		if cur == "unset" {
			grouped["unset"] = append(grouped["unset"], id)
			continue
		}
		if surplus[cur] >= 5 {
			grouped[cur] = append(grouped[cur], id)
		}
	}
	type bucket struct {
		attr    string
		surplus int
		ids     []int
	}
	var buckets []bucket
	for attr, ids := range grouped {
		if len(ids) == 0 {
			continue
		}
		s := surplus[attr]
		if attr == "unset" {
			s = 1_000_000 // unset nodes can always be assigned without losing any attribute
		}
		buckets = append(buckets, bucket{attr: attr, surplus: s, ids: ids})
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].surplus != buckets[j].surplus {
			return buckets[i].surplus > buckets[j].surplus
		}
		return buckets[i].attr < buckets[j].attr
	})
	var ids []int
	byAttr := map[string]any{}
	for _, b := range buckets {
		if len(ids) >= limit {
			break
		}
		rem := limit - len(ids)
		take := b.ids
		if len(take) > rem {
			take = take[:rem]
		}
		ids = append(ids, take...)
		entry := map[string]any{
			"nodeIds": take,
		}
		if b.attr != "unset" {
			entry["surplus"] = b.surplus
		}
		byAttr[b.attr] = entry
	}
	return ids, byAttr
}

func legalAttributeAffixExamples(snap Snapshot, charLevel int, needStr, needDex, needInt bool) []map[string]any {
	ensureItemModCatalog()
	ensureBaseCatalog()
	wantKinds := map[string]bool{"all attributes": true}
	if needStr {
		wantKinds["strength"] = true
	}
	if needDex {
		wantKinds["dexterity"] = true
	}
	if needInt {
		wantKinds["intelligence"] = true
	}
	equippedBySlot := map[string]*ItemBase{}
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		if b := LookupItemBase(itemCatalogBase(it)); b != nil {
			equippedBySlot[strings.ToLower(strings.TrimSpace(it.Slot))] = b
		}
	}
	slots := []string{"Amulet", "Ring 1", "Belt", "Gloves", "Helmet", "Boots"}
	itemModMu.Lock()
	mods := itemModCatalog
	itemModMu.Unlock()

	var rows []map[string]any
	for _, slot := range slots {
		base := equippedBySlot[strings.ToLower(slot)]
		if base == nil {
			base = pickWearableBase(baseHint{Slot: slot, Level: charLevel})
		}
		if base == nil {
			continue
		}
		tags := itemSpawnTags(base)
		type hit struct {
			line string
			lvl  int
			mag  float64
		}
		best := map[string]hit{}
		for _, m := range mods {
			if m == nil || strings.ToUpper(strings.TrimSpace(m.Kind)) != "S" {
				continue
			}
			if charLevel > 0 && m.Level > charLevel {
				continue
			}
			if !modSpawnsOn(m, tags) {
				continue
			}
			for _, stat := range m.Stats {
				rolled := rollCatalogStat(stat)
				if rolled == "" || affixLineIsCatalogRange(rolled) {
					continue
				}
				match := reFlatAttribute.FindStringSubmatch(strings.TrimSpace(rolled))
				if len(match) < 3 {
					continue
				}
				kind := strings.ToLower(strings.Join(strings.Fields(match[2]), " "))
				if !wantKinds[kind] {
					continue
				}
				mag, err := strconv.ParseFloat(match[1], 64)
				if err != nil {
					continue
				}
				prev, ok := best[kind]
				if !ok || m.Level > prev.lvl || (m.Level == prev.lvl && mag > prev.mag) {
					best[kind] = hit{line: rolled, lvl: m.Level, mag: mag}
				}
			}
		}
		var affixes []string
		for _, k := range []string{"strength", "dexterity", "intelligence", "all attributes"} {
			if h, ok := best[k]; ok {
				affixes = append(affixes, h.line)
			}
		}
		if len(affixes) > 0 {
			rows = append(rows, map[string]any{
				"slot":    slot,
				"affixes": affixes,
			})
		}
	}
	return rows
}

func lowerRequirementSameClassWeaponBases(snap Snapshot, it Item, failingBase *ItemBase, haveStr, haveDex, haveInt, charLevel, limit int) []map[string]any {
	if failingBase == nil {
		return nil
	}
	if limit <= 0 {
		limit = 4
	}
	ensureBaseCatalog()
	mult := 1
	if allocatedKeystoneID(snap, "Giant's Blood") != 0 && isMartialWeaponItem(it) {
		mult = 3
	}
	failDeficit := max(0, failingBase.Str*mult-haveStr) + max(0, failingBase.Dex*mult-haveDex) + max(0, failingBase.Int*mult-haveInt)

	type candidate struct {
		base    *ItemBase
		reqStr  int
		reqDex  int
		reqInt  int
		deficit int
	}
	var cands []candidate
	baseMu.Lock()
	for _, b := range baseCatalog {
		if b == nil || !strings.EqualFold(b.Type, failingBase.Type) {
			continue
		}
		if strings.EqualFold(b.Name, failingBase.Name) {
			continue
		}
		if hasBaseTag(b, "runeforged") || hasBaseTag(b, "cannon") {
			continue
		}
		if charLevel > 0 && b.Level > charLevel {
			continue
		}
		rStr, rDex, rInt := b.Str*mult, b.Dex*mult, b.Int*mult
		def := max(0, rStr-haveStr) + max(0, rDex-haveDex) + max(0, rInt-haveInt)
		if def >= failDeficit {
			continue
		}
		cands = append(cands, candidate{
			base:    b,
			reqStr:  rStr,
			reqDex:  rDex,
			reqInt:  rInt,
			deficit: def,
		})
	}
	baseMu.Unlock()

	sort.Slice(cands, func(i, j int) bool {
		wi, wj := cands[i].deficit == 0, cands[j].deficit == 0
		if wi != wj {
			return wi
		}
		if !wi && cands[i].deficit != cands[j].deficit {
			return cands[i].deficit < cands[j].deficit
		}
		if cands[i].base.Level != cands[j].base.Level {
			return cands[i].base.Level > cands[j].base.Level
		}
		return cands[i].base.Name < cands[j].base.Name
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out := make([]map[string]any, 0, len(cands))
	for _, c := range cands {
		row := map[string]any{
			"name":        c.base.Name,
			"type":        c.base.Type,
			"level":       c.base.Level,
			"reqStr":      c.reqStr,
			"reqDex":      c.reqDex,
			"reqInt":      c.reqInt,
			"wearableNow": c.deficit == 0,
		}
		if zh := strings.TrimSpace(c.base.ZhTw); zh != "" {
			row["zhTw"] = zh
		}
		out = append(out, row)
	}
	return out
}

func attachNearestJewelSocketFacts(out map[string]any, snap Snapshot, warns []map[string]any) {
	if out == nil {
		return
	}
	for _, w := range warns {
		if asString(w["reason"]) != "emptyJewelSockets" {
			continue
		}
		if rows, ok := w["nearestJewelSockets"].([]map[string]any); ok && len(rows) > 0 {
			out["nearestJewelSockets"] = rows
			return
		}
	}
	if snap.Level < 90 || equippedJewelCount(snap) > 0 || len(allocatedJewelSocketIDs(snap)) > 0 {
		return
	}
	rows := nearestReachableJewelSockets(snap, 2)
	if len(rows) > 0 {
		out["nearestJewelSockets"] = rows
	}
}

func gemCatalogSummary(g *GemInfo) string {
	if g == nil {
		return ""
	}
	raw := strings.TrimSpace(g.DescZhTw)
	if raw == "" {
		raw = strings.TrimSpace(g.Desc)
	}
	raw = strings.Join(strings.Fields(strings.ReplaceAll(raw, "\n", " ")), " ")
	if raw == "" {
		return ""
	}
	cut := raw
	sentences := 0
	for i, r := range raw {
		if r == '。' || r == '！' || r == '!' || r == '？' || r == '?' {
			sentences++
			end := i + len(string(r))
			cut = strings.TrimSpace(raw[:end])
			if sentences >= 2 {
				break
			}
		}
	}
	runes := []rune(cut)
	const maxSummaryRunes = 96
	if len(runes) > maxSummaryRunes {
		cut = string(runes[:maxSummaryRunes]) + "…"
	}
	return strings.TrimSpace(cut)
}

func buildNotesFingerprint(snap Snapshot, calc LiveCalc) string {
	var skills []string
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			name := gemNameTW(g)
			if name == "" {
				name = strings.TrimSpace(g.NameSpec)
			}
			if name == "" {
				name = strings.TrimSpace(g.SkillID)
			}
			if name != "" {
				skills = append(skills, name)
			}
		}
	}
	sort.Strings(skills)
	return fmt.Sprintf("%.2f|%.0f|%.0f|%.0f|%s", calc.DPS, calc.EffectiveHP, calc.Armour, calc.Evasion, strings.Join(skills, ","))
}

func (s *MCPSession) notesWindowCalc() LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hasAppliedWindow && s.appliedCalc.Available {
		return s.appliedCalc
	}
	return s.lastCalc
}

func (s *MCPSession) rememberNotesFingerprint(snap Snapshot) {
	if s == nil {
		return
	}
	fp := buildNotesFingerprint(snap, s.notesWindowCalc())
	s.mu.Lock()
	s.notesFingerprint = fp
	s.hasNotesFingerprint = true
	s.mu.Unlock()
}

func (s *MCPSession) attachStaleBuildNotes(out map[string]any, snap Snapshot, calc LiveCalc) {
	if s == nil || out == nil || strings.TrimSpace(snap.Notes) == "" || !calcLooksLive(calc) {
		return
	}
	s.mu.Lock()
	has := s.hasNotesFingerprint
	old := s.notesFingerprint
	s.mu.Unlock()
	if !has {
		return
	}
	fp := buildNotesFingerprint(snap, calc)
	if fp == old {
		return
	}
	out["staleBuildNotes"] = true
	detail := "staleBuildNotes：筆記還是更早一次 apply 的數字／技能，目前視窗已變。請 webpob_edit_notes 改成最後一次 webpob_apply 的 live 快照。"
	out["staleBuildNotesDetail"] = detail
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = detail
	} else if !strings.Contains(prev, "staleBuildNotes") {
		out["hint"] = prev + " " + detail
	}
}

func mainSkillSupportUsage(snap Snapshot) (used, limit int, skillTw string) {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return 0, 0, ""
	}
	grp := snap.Skills[idx]
	used = groupSupportCount(grp)
	var active *GemInfo
	for _, g := range grp.Gems {
		if isSupportGem(g) {
			continue
		}
		info := LookupGem(g.SkillID)
		if info == nil {
			info = LookupGem(g.NameSpec)
		}
		if info != nil {
			active = info
			skillTw = displayNameTW(info)
			break
		}
		if skillTw == "" {
			skillTw = strings.TrimSpace(g.NameSpec)
			if skillTw == "" {
				skillTw = g.SkillID
			}
		}
	}
	limit = skillSupportSlotLimit(active)
	return used, limit, skillTw
}

func openMainSupportSlotsWarning(snap Snapshot) map[string]any {
	used, limit, skillTw := mainSkillSupportUsage(snap)
	if limit <= 0 || used >= limit {
		return nil
	}
	label := strings.TrimSpace(skillTw)
	if label == "" {
		label = "主技能"
	}
	open := limit - used
	detail := fmt.Sprintf("%s 目前掛了 %d/%d 輔助，還有 %d 個插槽空著。", label, used, limit, open)
	if used < 4 {
		detail += fmt.Sprintf("少於 4 個輔助。Lv.90+ 請補到接近上限，不要停在 %d 個。", used)
	}
	return map[string]any{
		"reason":           "openSupportSlots",
		"skillTw":          label,
		"mainSupportCount": used,
		"mainSupportLimit": limit,
		"openSupportSlots": open,
		"detailTw":         detail,
	}
}

func (s *MCPSession) attachEndgameCeilingFacts(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	used, limit, skillTw := mainSkillSupportUsage(snap)
	if limit > 0 {
		open := limit - used
		if open < 0 {
			open = 0
		}
		out["mainSupportCount"] = used
		out["mainSupportLimit"] = limit
		out["openSupportSlots"] = open
		if skillTw != "" {
			out["mainSkillTw"] = skillTw
		}
	}
	if calc.Available && calc.Spirit > 0 {
		out["spirit"] = calc.Spirit
		out["spiritUnreserved"] = calc.UnreservedSpirit
		out["spiritRemaining"] = calc.UnreservedSpirit
		if snap.Level >= 90 && calc.UnreservedSpirit >= 30 {
			if cands := spiritReservationCandidates(snap, calc.UnreservedSpirit); len(cands) > 0 {
				out["spiritCandidates"] = cands
			}
		}
	}
	if s != nil {
		cmp := s.stageDPSComparison()
		if cmp.Weaker {
			out["endgameWeakerThanStage"] = true
			out["higherDPSStage"] = cmp.PeakLevel
			out["higherDPS"] = cmp.PeakDPS
			if diff := s.strongerStageDiff(cmp.PeakLevel); len(diff) > 0 {
				out["strongerStageDiff"] = diff
			}
		}
		ehp := s.stageEHPComparison()
		if ehp.Weaker {
			out["endgameEHPWeakerThanStage"] = true
			out["higherEHPStage"] = ehp.PeakLevel
			out["higherEHP"] = ehp.PeakEHP
		}
	}
}

func spiritOverReserved(snap Snapshot, calc LiveCalc) bool {
	if !calc.Available || calc.Spirit <= 0 {
		return false
	}
	if calc.UnreservedSpirit < -0.05 {
		return true
	}
	reserved := calc.Spirit - calc.UnreservedSpirit
	return reserved > calc.Spirit+0.05
}

func spiritReservedAmount(calc LiveCalc) float64 {
	return calc.Spirit - calc.UnreservedSpirit
}

func spiritOverReservedDetail(snap Snapshot, calc LiveCalc) string {
	reserved := spiritReservedAmount(calc)
	msg := fmt.Sprintf("精魂超額保留：已保留 %.0f / 上限 %.0f（剩餘 %.0f）", reserved, calc.Spirit, calc.UnreservedSpirit)
	if on := enabledSpiritSkillNames(snap); len(on) > 0 {
		msg += "。目前啟用：" + strings.Join(on, "、")
	} else {
		msg += "。目前沒有啟用的精魂技能"
	}
	if off := disabledSpiritSkillNames(snap); len(off) > 0 {
		msg += "；已停用：" + strings.Join(off, "、")
	}
	return msg + "。"
}

func mainActiveGemLevel(snap Snapshot) int {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return 0
	}
	for _, g := range snap.Skills[idx].Gems {
		if g.Disabled || isSupportGem(g) {
			continue
		}
		if g.Level <= 0 {
			return 1
		}
		return g.Level
	}
	return 0
}

func mainSkillIsWeakAmmunition(snap Snapshot) (bool, string) {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return false, ""
	}
	var g Gem
	for _, gem := range snap.Skills[idx].Gems {
		if gem.Disabled || isSupportGem(gem) {
			continue
		}
		g = gem
		break
	}
	if g.SkillID == "" && g.NameSpec == "" {
		return false, ""
	}
	info := LookupGem(g.SkillID)
	if info == nil {
		info = LookupGem(g.NameSpec)
	}
	label := strings.TrimSpace(g.NameSpec)
	if info != nil {
		if tw := displayNameTW(info); tw != "" {
			label = tw
		} else if info.En != "" {
			label = info.En
		}
	}
	if label == "" {
		label = g.SkillID
	}
	blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
	if info != nil {
		blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw+" "+strings.Join(info.Tags, " "))
	}
	weak := strings.Contains(blob, "permafrost") || strings.Contains(blob, "永凍")
	ammo := hasTag(info, "ammunition") || strings.Contains(blob, "ammunition")
	if weak {
		return true, label
	}
	if ammo && strings.Contains(blob, "bolt") {
		return true, label
	}
	return false, ""
}

func (s *MCPSession) lastKnownCalc() LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	if s.hub != nil {
		if c := s.hub.liveCalc(); c.Available {
			return c
		}
	}
	s.mu.Lock()
	prev := s.lastCalc
	s.mu.Unlock()
	return prev
}

func (s *MCPSession) attachSpiritReservation(out map[string]any, snap Snapshot) {
	if s == nil || out == nil {
		return
	}
	calc := s.lastKnownCalc()
	if !spiritOverReserved(snap, calc) {
		if !calc.Available || calc.Spirit <= 0 {
			return
		}
		addedSpirit := false
		for _, grp := range snap.Skills {
			if grp.Disabled {
				continue
			}
			for _, g := range grp.Gems {
				if g.Disabled {
					continue
				}
				info := LookupGem(g.SkillID)
				if info == nil {
					info = LookupGem(g.NameSpec)
				}
				if gemIsSpiritSkill(g, info) {
					addedSpirit = true
					break
				}
			}
			if addedSpirit {
				break
			}
		}
		if addedSpirit && calc.UnreservedSpirit < 50 {
			out["spiritReservationRisk"] = true
			out["spirit"] = calc.Spirit
			out["spiritUnreserved"] = calc.UnreservedSpirit
			hint := fmt.Sprintf("目前精魂剩餘 %.0f/%.0f。剛加上之捷／光環會再吃精魂，apply 後若超過上限（剩餘變負）請立刻關掉多餘技能。", calc.UnreservedSpirit, calc.Spirit)
			if prev := asString(out["hint"]); prev != "" {
				out["hint"] = prev + " " + hint
			} else {
				out["hint"] = hint
			}
		}
		return
	}
	reserved := spiritReservedAmount(calc)
	out["spiritOverReserved"] = true
	out["spirit"] = calc.Spirit
	out["spiritReserved"] = reserved
	out["spiritUnreserved"] = calc.UnreservedSpirit
	if on := enabledSpiritSkillNames(snap); len(on) > 0 {
		out["enabledSpiritSkills"] = on
	}
	if off := disabledSpiritSkillNames(snap); len(off) > 0 {
		out["disabledSpiritSkills"] = off
	}
	hint := spiritOverReservedDetail(snap, calc)
	if prev := asString(out["hint"]); prev != "" {
		out["hint"] = prev + " " + hint
	} else {
		out["hint"] = hint
	}
}

func openJewelAffixesNote(snap Snapshot) string {
	if snap.Level < 90 {
		return ""
	}
	byID := map[int]Item{}
	for _, it := range snap.Items {
		if it.ID > 0 {
			byID[it.ID] = it
		}
	}
	nodeIDs := make([]int, 0, len(snap.Jewels))
	for nodeID := range snap.Jewels {
		nodeIDs = append(nodeIDs, nodeID)
	}
	sort.Ints(nodeIDs)
	var parts []string
	for _, nodeID := range nodeIDs {
		itemID := snap.Jewels[nodeID]
		if itemID <= 0 {
			continue
		}
		it, ok := byID[itemID]
		if !ok || itemRarityKind(it.Lines) != "rare" {
			continue
		}
		n := len(itemExplicitModLines(it.Lines))
		if n >= 4 {
			continue
		}
		label := jewelBaseTW(itemCatalogBase(it), itemBaseOf(it))
		if label == "" || label == itemCatalogBase(it) {
			if tw := jewelBaseTW("", itemBaseOf(it)); tw != "" {
				label = tw
			} else if name := firstNonEmptyLine(it.Lines); name != "" {
				label = name
			} else {
				label = "珠寶"
			}
		}
		parts = append(parts, fmt.Sprintf("nodeId %d %s 目前只有 %d/4 詞綴", nodeID, label, n))
	}
	if len(parts) == 0 {
		return ""
	}
	detail := fmt.Sprintf("Lv.%d 已鑲稀有珠寶少於 4 詞綴：", snap.Level) + strings.Join(parts, "；") + "。請 webpob_socket_jewel 補到 4/4 T1，不要停在 2 詞綴。"
	if ex := jewelT1ExampleHintFor(snap.Level, snap); ex != "" {
		detail += "T1 詞綴例如：" + ex + "。"
	}
	return detail
}

func emptyJewelSocketCount(snap Snapshot) int {
	n := 0
	for _, id := range allocatedJewelSocketIDs(snap) {
		if snap.Jewels[id] == 0 {
			n++
		}
	}
	return n
}

func equippedUniqueCount(snap Snapshot) int {
	n := 0
	for _, it := range snap.Items {
		if skipAffixSlot(it.Slot) || !itemSlotFilled(it) {
			continue
		}
		if itemRarityIsUnique(it.Lines) {
			n++
		}
	}
	return n
}

func uniqueExamplesForWeapon(snap Snapshot, limit int) string {
	if limit <= 0 {
		limit = 4
	}
	typ := ""
	if it := slotItem(snap, "Weapon 1"); itemSlotFilled(it) {
		if b := itemBaseOf(it); b != nil {
			typ = b.Type
		}
	}
	if typ == "" {
		typ = classWeaponType[snap.ClassName]
	}
	if typ == "" {
		return ""
	}
	var names []string
	seen := map[string]bool{}
	for _, u := range allUniques() {
		if u == nil {
			continue
		}
		b := LookupItemBase(u.Base)
		if b == nil || !strings.EqualFold(b.Type, typ) {
			continue
		}
		name := strings.TrimSpace(u.ZhTw)
		if name == "" {
			name = strings.TrimSpace(u.En)
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
		if len(names) >= limit {
			break
		}
	}
	return strings.Join(names, "／")
}

func equippedFlaskCount(snap Snapshot) int {
	n := 0
	for _, it := range snap.Items {
		if isFlaskOrCharmSlot(it.Slot) && itemSlotFilled(it) {
			n++
		}
	}
	return n
}

func equippedCharmCount(snap Snapshot) int {
	n := 0
	for _, it := range snap.Items {
		slot := strings.ToLower(normalizeEquipmentSlot(it.Slot))
		if strings.HasPrefix(slot, "charm") && itemSlotFilled(it) {
			n++
		}
	}
	return n
}

func missingEndgameLayerLine(snap Snapshot, calc LiveCalc) string {
	var layers []string
	if equippedJewelCount(snap) == 0 {
		layers = append(layers, "0 jewels socketed")
	}
	if equippedCharmCount(snap) == 0 {
		layers = append(layers, "0 charms equipped")
	}
	if calc.Available && calc.UnreservedSpirit >= 30 && !spiritOverReserved(snap, calc) {
		layers = append(layers, fmt.Sprintf("%.0f unused Spirit", calc.UnreservedSpirit))
	}
	if len(layers) == 0 {
		return ""
	}
	return strings.Join(layers, ", ") + "。這些是缺少的終局層。"
}

var resistPercentRe = regexp.MustCompile(`([+-]?\d+(?:\.\d+)?)\s*%`)

func signedPercentInLine(line string) float64 {
	m := resistPercentRe.FindStringSubmatch(line)
	if len(m) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	return v
}

func resistValuesFromLine(line string) (fire, cold, lightning, chaos float64) {
	n := signedPercentInLine(line)
	if n == 0 {
		return
	}
	low := strings.ToLower(line)
	allRes := strings.Contains(low, "all resistance") || strings.Contains(line, "全部抗") || strings.Contains(line, "所有抗")
	allEle := strings.Contains(low, "all elemental") || strings.Contains(line, "全部元素") || strings.Contains(line, "所有元素")
	if allRes {
		return n, n, n, n
	}
	if allEle {
		return n, n, n, 0
	}
	if strings.Contains(low, "fire") || strings.Contains(line, "火焰") || strings.Contains(line, "火抗") {
		fire = n
	}
	if strings.Contains(low, "cold") || strings.Contains(line, "冰冷") || strings.Contains(line, "冰抗") || strings.Contains(line, "寒霜") {
		cold = n
	}
	if strings.Contains(low, "lightning") || strings.Contains(line, "閃電") || strings.Contains(line, "電抗") || strings.Contains(line, "闪电") {
		lightning = n
	}
	if strings.Contains(low, "chaos") || strings.Contains(line, "混沌") {
		chaos = n
	}
	return
}

func itemResistTotals(snap Snapshot) (fire, cold, lightning, chaos float64) {
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		for _, line := range itemExplicitModLines(it.Lines) {
			f, c, l, h := resistValuesFromLine(line)
			fire += f
			cold += c
			lightning += l
			chaos += h
		}
	}
	return
}

func affixLooksAccuracy(line string) bool {
	low := strings.ToLower(line)
	if strings.Contains(low, "accuracy") {
		return true
	}
	return strings.Contains(line, "命中值") || strings.Contains(line, "準確度") || strings.Contains(line, "准确度")
}

func redundantAccuracyAffixSlots(snap Snapshot) []string {
	var out []string
	seen := map[string]bool{}
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if skipAffixSlot(slot) || !itemSlotFilled(it) {
			continue
		}
		if itemRarityKind(it.Lines) != "rare" {
			continue
		}
		hit := false
		for _, line := range itemExplicitModLines(it.Lines) {
			if affixLooksAccuracy(line) {
				hit = true
				break
			}
		}
		if !hit || seen[slot] {
			continue
		}
		seen[slot] = true
		label := equipmentSlotTW(slot)
		if label == "" {
			label = equipmentSlotEN(slot)
		}
		out = append(out, label)
	}
	return out
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func displayedUncappedRes(itemTotal, calcValue, overCap float64, overCapKnown bool, level int, calcLive bool) float64 {
	// WebPoB's sidebar uncapped number is FireResist + FireResistOverCap
	// from the Lua calc. Prefer those fields when the window reported them
	// so the warning matches the sidebar to 1%. Otherwise a live calc that
	// already exceeds the 75% cap, then item totals plus the chapter penalty.
	if calcLive && overCapKnown {
		uncapped := calcValue + overCap
		if uncapped < 0 {
			return 0
		}
		return uncapped
	}
	if calcLive && calcValue > elementalResCap {
		return calcValue
	}
	estimated := itemTotal + float64(campaignElementalResistPenalty(level))
	if calcLive && estimated < calcValue {
		return calcValue
	}
	if estimated < 0 {
		return 0
	}
	return estimated
}

func severelyOvercappedResLine(snap Snapshot, calc LiveCalc) string {
	itemF, itemC, itemL, _ := itemResistTotals(snap)
	live := calcLooksLive(calc)
	type row struct {
		en       string
		uncapped float64
	}
	rows := []row{
		{"Fire Res", displayedUncappedRes(itemF, calc.FireRes, calc.FireResOverCap, calc.ResOverCapKnown, snap.Level, live)},
		{"Cold Res", displayedUncappedRes(itemC, calc.ColdRes, calc.ColdResOverCap, calc.ResOverCapKnown, snap.Level, live)},
		{"Lightning Res", displayedUncappedRes(itemL, calc.LightningRes, calc.LightningResOverCap, calc.ResOverCapKnown, snap.Level, live)},
	}
	var parts []string
	var waste float64
	for _, r := range rows {
		w := r.uncapped - elementalResCap
		if w >= severeOvercapWaste {
			parts = append(parts, fmt.Sprintf("%s uncapped %.0f%%", r.en, r.uncapped))
			if w > waste {
				waste = w
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ") + fmt.Sprintf("，多餘約 %.0f%%，可換成生命／混沌抗／傷害。", waste)
}

func overcappedResistBudgetNote(snap Snapshot, calc LiveCalc) string {
	if snap.Level < 90 || !calcLooksLive(calc) || !calc.ResOverCapKnown {
		return ""
	}
	uncapped := []float64{
		calc.FireRes + calc.FireResOverCap,
		calc.ColdRes + calc.ColdResOverCap,
		calc.LightningRes + calc.LightningResOverCap,
	}
	heavy := false
	var named []string
	labels := []string{"火", "冰", "電"}
	for i, v := range uncapped {
		if v > 110 {
			heavy = true
			named = append(named, fmt.Sprintf("%s %.0f%%", labels[i], v))
		}
	}
	if !heavy {
		return ""
	}
	openRares := false
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if skipAffixSlot(slot) || !itemSlotFilled(it) {
			continue
		}
		if itemRarityKind(it.Lines) != "rare" {
			continue
		}
		nP, nS, total := itemPrefixSuffixCounts(it)
		filled := nP + nS
		if filled == 0 {
			filled = total
		}
		maxP, maxS := affixCountLimits(it, itemBaseOf(it))
		maxTotal := maxP + maxS
		if maxTotal <= 0 {
			maxTotal = 6
		}
		if filled < maxTotal {
			openRares = true
			break
		}
	}
	chaosLow := calc.ChaosRes < 75
	if !openRares && !chaosLow {
		return ""
	}
	return "元素抗已超額（" + strings.Join(named, "／") + "）同時稀有欄未滿 6 詞綴或混沌抗未到 75% 或護甲／閃避偏低。可把多餘元素抗換成混沌抗、護甲／閃避、攻速、暴擊或 +Projectile／Attack Skills，再用 calc 比較 T1 稀有主手與慢速傳奇。"
}

func equipmentSlotEN(slot string) string {
	switch normalizeEquipmentSlot(slot) {
	case "Weapon 1":
		return "Weapon"
	case "Weapon 2":
		return "Offhand"
	case "Body Armour":
		return "Body Armour"
	case "Helmet":
		return "Helmet"
	case "Gloves":
		return "Gloves"
	case "Boots":
		return "Boots"
	case "Belt":
		return "Belt"
	case "Amulet":
		return "Amulet"
	case "Ring 1":
		return "Ring 1"
	case "Ring 2":
		return "Ring 2"
	default:
		s := normalizeEquipmentSlot(slot)
		if s == "" {
			return "Slot"
		}
		return s
	}
}

func equipmentSlotTW(slot string) string {
	switch normalizeEquipmentSlot(slot) {
	case "Weapon 1", "Weapon 2":
		return "武器"
	case "Helmet":
		return "頭盔"
	case "Body Armour":
		return "胸甲"
	case "Gloves":
		return "手套"
	case "Boots":
		return "鞋子"
	case "Belt":
		return "腰帶"
	case "Amulet":
		return "護符"
	case "Ring 1", "Ring 2":
		return "戒指"
	case "Flask 1", "Flask 2":
		return "藥劑"
	case "Charm 1":
		return "符咒"
	default:
		s := strings.TrimSpace(slot)
		if s == "" {
			return "裝備"
		}
		return s
	}
}

func itemPrefixSuffixCounts(it Item) (nP, nS, total int) {
	explicits := itemExplicitModLines(it.Lines)
	total = len(explicits)
	var tags []string
	if b := itemBaseOf(it); b != nil {
		tags = b.Tags
	}
	for _, line := range explicits {
		switch affixKindOnBase(line, tags) {
		case "P":
			nP++
		case "S":
			nS++
		}
	}
	if nP+nS == 0 {
		return 0, 0, total
	}
	return nP, nS, total
}

func blobHasAny(blob string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(blob, k) {
			return true
		}
	}
	return false
}

func weaponMissingOffensiveTW(lines []string) []string {
	blob := strings.ToLower(strings.Join(lines, "\n"))
	var miss []string
	if !blobHasAny(blob, "attack speed", "attacks per second", "攻速") {
		miss = append(miss, "攻速")
	}
	if !blobHasAny(blob, "critical", "crit", "暴擊", "暴击") {
		miss = append(miss, "暴擊")
	}
	if !blobHasAny(blob, "level of", "projectile skill", "attack skill", "技能等級", "技能等级") {
		miss = append(miss, "技能等級")
	}
	return miss
}

func armourMissingDefenseTW(lines []string) []string {
	blob := strings.ToLower(strings.Join(lines, "\n"))
	var miss []string
	if !blobHasAny(blob, "to armour", "to armor", "increased armour", "increased armor", "護甲", "护甲") {
		miss = append(miss, "護甲")
	}
	if !blobHasAny(blob, "to evasion", "increased evasion", "閃避", "闪避") {
		miss = append(miss, "閃避")
	}
	if !blobHasAny(blob, "maximum life", "to life", "生命") {
		miss = append(miss, "生命")
	}
	return miss
}

func isArmourDefenseSlot(slot string) bool {
	switch normalizeEquipmentSlot(slot) {
	case "Helmet", "Body Armour", "Gloves", "Boots":
		return true
	}
	return false
}

func isWeaponSlot(slot string) bool {
	s := normalizeEquipmentSlot(slot)
	return s == "Weapon 1" || s == "Weapon 2"
}

func endgameHeadroomLines(snap Snapshot, calc LiveCalc) []map[string]any {
	if snap.Level < 90 {
		return nil
	}
	var out []map[string]any
	add := func(reason, detail string) {
		if strings.TrimSpace(detail) == "" {
			return
		}
		out = append(out, map[string]any{"reason": reason, "detailTw": detail})
	}
	var affixParts []string
	var affixCompact []string
	for _, it := range snap.Items {
		slot := normalizeEquipmentSlot(it.Slot)
		if skipAffixSlot(slot) || !itemSlotFilled(it) {
			continue
		}
		if itemRarityKind(it.Lines) != "rare" {
			continue
		}
		nP, nS, total := itemPrefixSuffixCounts(it)
		filled := nP + nS
		if filled == 0 {
			filled = total
		}
		maxP, maxS := affixCountLimits(it, itemBaseOf(it))
		maxTotal := maxP + maxS
		if maxTotal <= 0 {
			maxTotal = 6
		}
		slotTW := equipmentSlotTW(slot)
		open := filled < maxTotal || (nS < maxS && isWeaponSlot(slot))
		if open {
			affixCompact = append(affixCompact, fmt.Sprintf("%s %d/%d", equipmentSlotEN(slot), filled, maxTotal))
			msg := fmt.Sprintf("%s僅 %d/%d 詞綴", slotTW, filled, maxTotal)
			if isWeaponSlot(slot) {
				if miss := weaponMissingOffensiveTW(it.Lines); len(miss) > 0 {
					msg += "（缺少" + strings.Join(miss, "/") + "後綴）"
				} else if nS == 0 {
					msg += "（缺少攻速/暴擊/技能等級後綴）"
				}
				if nS < maxS {
					if sfx := legalRolledSuffixesOnBaseAtLevel(itemBaseOf(it), "", 4, snap.Level); len(sfx) > 0 {
						msg += "。可寫後綴例如：" + strings.Join(sfx, "；") + "（遠程本地攻速最高 19%，不要寫 20%+）"
					}
				}
			}
			affixParts = append(affixParts, msg)
		}
	}
	if len(affixParts) > 0 {
		detail := strings.Join(affixCompact, ", ") + "。" + strings.Join(affixParts, "，") + "。終局稀有請一次寫滿 5–6 詞綴（武器 3 前綴+3 後綴），不要停在骨架。詞綴還沒滿 6 的欄不要說全部滿詞綴。"
		add("openAffixSlots", detail)
	}
	if used, limit, skillTw := mainSkillSupportUsage(snap); used < 4 && limit >= 4 {
		label := strings.TrimSpace(skillTw)
		if label == "" {
			label = "主技能"
		}
		add("fewMainSupports", fmt.Sprintf("Lv.%d %s 目前只有 %d/%d 輔助（少於 4）。請用 compatibleSupports 補到接近上限，再 calc。不要停在 2 個輔助。", snap.Level, label, used, limit))
	}
	if lowSlots := midLowTierRareSlots(snap); len(lowSlots) > 0 {
		detail := strings.Join(lowSlots, " / ") + " 含中低階詞綴。"
		if ups := midLowTierRareUpgradeLines(snap); len(ups) > 0 {
			detail += strings.Join(ups, "；") + "。"
		}
		detail += "請平行 webpob_edit_equipment 一次改成這些 T1 成品，不要對玩家或 buildNotes 說「全 T1 詞綴」。"
		add("lowTierRares", detail)
	}
	if calcLooksLive(calc) {
		if over := severelyOvercappedResLine(snap, calc); over != "" {
			add("overcappedElementalRes", over)
		}
	}
	if note := overcappedResistBudgetNote(snap, calc); note != "" {
		add("overcappedResistBudget", note)
	}
	if calc.Available && calc.HitChance >= 99 {
		if slots := redundantAccuracyAffixSlots(snap); len(slots) > 0 {
			add("redundantAccuracyAffixes", fmt.Sprintf("主技能命中率已 %.0f%%，%s 仍有命中／Accuracy 詞綴，可換成傷害或防禦 T1。這是視窗現在的詞綴事實。", calc.HitChance, strings.Join(slots, "、")))
		}
	}
	if n := unspentPassiveCount(snap); n > 0 {
		used := displayedPassiveCount(snap)
		budget := displayedPassiveBudget(snap.Level)
		add("unspentPassives", fmt.Sprintf("已配置天賦 %d/%d，還剩 %d 點未花。這是視窗現在的天賦事實，請繼續 webpob_edit_passives 把剩餘點花掉。", used, budget, n))
	}
	emptyJewels := emptyJewelSocketCount(snap)
	jewelEx := jewelT1ExampleHintFor(snap.Level, snap)
	if emptyJewels > 0 {
		detail := fmt.Sprintf("珠寶插槽尚有 %d 個空位。請用 webpob_socket_jewel 鑲入真實珠寶（Ruby／Emerald／Sapphire／Diamond，紅玉／翡翠／藍玉）後再 calc。", emptyJewels)
		if jewelEx != "" {
			detail += "T1 詞綴例如：" + jewelEx + "。"
		}
		add("emptyJewelSockets", detail)
	} else if len(allocatedJewelSocketIDs(snap)) == 0 {
		detail := "還沒點珠寶孔、也沒鑲珠寶。請 webpob_edit_passives add 最近珠寶孔 path，再用 webpob_socket_jewel 鑲 Ruby／Emerald／Sapphire／Diamond（紅玉／翡翠／藍玉）。不要把「珠寶孔尚未點」寫進「尚未驗證的部分」。"
		if jewelEx != "" {
			detail += "T1 詞綴例如：" + jewelEx + "。"
		}
		rows := nearestReachableJewelSockets(snap, 2)
		if hint := formatNearestJewelSocketHint(rows); hint != "" {
			detail += hint
		}
		if strings.TrimSpace(detail) != "" {
			row := map[string]any{"reason": "emptyJewelSockets", "detailTw": detail}
			if len(rows) > 0 {
				row["nearestJewelSockets"] = rows
			}
			out = append(out, row)
		}
	}
	if note := openJewelAffixesNote(snap); note != "" {
		add("openJewelAffixes", note)
	}
	if equippedUniqueCount(snap) == 0 {
		detail := `還沒試過任何傳奇，也還沒用 calculate 驗證技能對技能、異常狀態或球的倍率。請呼叫 webpob_read_description({kind: "unique", slot: "Weapon 1" / "Amulet" / "Helmet" / "Body Armour" / "Gloves" / "Boots" / "Ring" / "Belt", query: "關鍵字"}) 瀏覽本機完整傳奇目錄，挑選 1–2 件可能放大這套機制的傳奇寫入後再 webpob_apply 實算比較（若稀有裝更強可再換回稀有裝，此提示會在實測過傳奇後自動消除）。`
		add("uniquesUnexplored", detail)
	}
	if equippedFlaskCount(snap) == 0 {
		add("flasksMissing", "還沒配藥劑。請 webpob_edit_equipment 寫入 slot=Flask 1 的 Ultimate Life Flask（戰役用 Lesser／Medium／Greater Life Flask）、slot=Flask 2 的 Ultimate Mana Flask、slot=Charm 1 的 Staunching Charm 或 Thawing Charm；泛稱 Life Flask 會回 suggestedBases。寫入後 webpob_toggle_flask。")
	}
	if layers := missingEndgameLayerLine(snap, calc); layers != "" {
		add("missingEndgameLayers", layers)
	}
	if calc.Available && calc.Speed > 0 && calc.Speed < 0.5 {
		add("endgameApsLow", fmt.Sprintf("主技能每秒攻擊／施放只有 %.2f（低於 0.5/s）。頻率偏低通常代表技能被冷卻或引爆條件限制。終局請用 webpob_read_description 查主技能與輔助的冷卻／引爆機制，並用 calculate 比較可連射、多重擊中或更高倍率的技能與輔助，不要停在低頻率的低輸出。", calc.Speed))
	}
	if it := slotItem(snap, "Weapon 1"); itemSlotFilled(it) && weaponWantsLocalPhysPercent(it) && !weaponHasLocalPhysPercent(it.Lines) {
		add("weaponMissingLocalPhys", "主手沒有本地 #% increased Physical Damage（物理／轉傷攻擊的第一傷害倍率）。請用 legalRolled 寫入該底材的本地增加物理傷害前綴，並把寶石升到 20／品質 20，再 calc。")
	}
	if wear := maxWearableGemLevel(snap.Level); highestGemLevel(snap) > 0 && (highestGemLevel(snap) < wear || highestGemQuality(snap) < 20) {
		add("gemLevelQualityHeadroom", fmt.Sprintf("主技能寶石等級 %d、品質 %d。終局請升到接近等級 %d／品質 20 再 calc。", highestGemLevel(snap), highestGemQuality(snap), wear))
	}
	if mainSkillLooksAttack(snap) {
		if slots := spellOnlyAffixSlotsOnAttack(snap); len(slots) > 0 {
			add("wastedSpellAffixOnAttack", "這是攻擊／擲彈／十字弓構築，但 "+strings.Join(slots, "、")+" 寫了法術專用進攻詞綴（例如 increased Critical Hit Chance for Spells）。請改成攻擊暴擊／攻速／投射物技能等級，再 calc。")
		}
	}
	return out
}

func mainSkillLooksAttack(snap Snapshot) bool {
	if mainSkillLooksGrenade(snap) {
		return true
	}
	info := LookupGem(mainSkillID(snap))
	if info == nil {
		return false
	}
	if gemHasType(info, "Attack") || hasTag(info, "attack") {
		return true
	}
	blob := strings.ToLower(info.En + " " + info.ZhTw + " " + info.Zh)
	return strings.Contains(blob, "crossbow") || strings.Contains(info.ZhTw, "十字弓")
}

func spellOnlyOffensiveAffix(line string) bool {
	s := strings.TrimSpace(line)
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "for spells") || strings.Contains(low, "to spells") {
		return true
	}
	if strings.Contains(low, "spell") && (strings.Contains(low, "critical") || strings.Contains(low, "damage") || strings.Contains(low, "skill")) {
		return true
	}
	if strings.Contains(s, "法術暴擊") || strings.Contains(s, "法术暴击") || strings.Contains(s, "法術傷害") || strings.Contains(s, "法术伤害") {
		return true
	}
	return false
}

func spellOnlyAffixSlotsOnAttack(snap Snapshot) []string {
	var out []string
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		hit := false
		for _, line := range it.Lines {
			if spellOnlyOffensiveAffix(line) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		slot := normalizeEquipmentSlot(it.Slot)
		label := itemWindowLabel(it)
		if label == "" {
			label = slot
		}
		out = append(out, label)
	}
	return out
}

func weaponLooksFullyAffixed(it Item) bool {
	if !itemSlotFilled(it) {
		return false
	}
	nP, nS, total := itemPrefixSuffixCounts(it)
	filled := nP + nS
	if filled == 0 {
		filled = total
	}
	return filled >= 5
}

func highestGemQuality(snap Snapshot) int {
	best := 0
	for _, grp := range snap.Skills {
		for _, g := range grp.Gems {
			if g.Disabled || isSupportGem(g) {
				continue
			}
			if g.Quality > best {
				best = g.Quality
			}
		}
	}
	return best
}

func weaponWantsLocalPhysPercent(it Item) bool {
	base := LookupItemBase(itemCatalogBase(it))
	if base == nil {
		return false
	}
	blob := strings.ToLower(strings.TrimSpace(base.Type) + " " + strings.Join(base.Tags, " "))
	if strings.Contains(blob, "wand") || strings.Contains(blob, "sceptre") || strings.Contains(blob, "focus") {
		return false
	}
	if strings.Contains(blob, "staff") && !strings.Contains(blob, "quarterstaff") {
		return false
	}
	for _, k := range []string{"crossbow", "bow", "sword", "axe", "mace", "claw", "spear", "quarterstaff", "dagger", "flail"} {
		if strings.Contains(blob, k) {
			return true
		}
	}
	return false
}

func weaponHasLocalPhysPercent(lines []string) bool {
	for _, line := range lines {
		low := strings.ToLower(strings.TrimSpace(line))
		if low == "" {
			continue
		}
		if strings.Contains(low, "increased physical damage") || strings.Contains(line, "增加物理傷害") || strings.Contains(line, "增加物理伤害") {
			if strings.Contains(low, "to attacks") || strings.Contains(low, "with ") || strings.Contains(line, "攻擊") || strings.Contains(line, "攻击") {
				continue
			}
			return true
		}
	}
	return false
}

func spiritSkillEquipped(snap Snapshot) bool {
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if isSupportGem(g) || g.Disabled {
				continue
			}
			info := LookupGem(g.SkillID)
			if info == nil {
				info = LookupGem(g.NameSpec)
			}
			blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
			if info != nil {
				blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw+" "+strings.Join(info.Tags, " "))
			}
			if strings.Contains(blob, "herald") || strings.Contains(blob, "之捷") ||
				strings.Contains(blob, "aura") || strings.Contains(blob, "光環") || strings.Contains(blob, "光环") ||
				strings.Contains(blob, "spirit") || strings.Contains(blob, "精魂") ||
				strings.Contains(blob, "persistent") || strings.Contains(blob, "banner") {
				return true
			}
			if info != nil {
				for _, t := range info.Tags {
					switch strings.ToLower(strings.TrimSpace(t)) {
					case "herald", "aura", "spirit", "persistent", "banner":
						return true
					}
				}
			}
		}
	}
	return false
}

func unfinishedWindowWorkHint(snap Snapshot, calc LiveCalc) string {
	var parts []string
	if unusedSpirit(snap, calc) {
		parts = append(parts, unusedSpiritDetailFor(snap, calc))
	} else if leftoverSpirit(snap, calc) {
		parts = append(parts, leftoverSpiritDetailFor(snap, calc))
	}
	for _, w := range supportAttributeLimitWarnings(snap, calc) {
		if d := strings.TrimSpace(asString(w["detailTw"])); d != "" {
			parts = append(parts, d)
		}
	}
	if hitChanceLow(calc) {
		parts = append(parts, fmt.Sprintf("命中率 %.0f%%。這是視窗現在的命中事實。", calc.HitChance))
	}
	if under := underlinkedSkillGroups(snap); len(under) > 0 {
		parts = append(parts, "副技能輔助不足："+strings.Join(under, "、")+"。請把副技能輔助補齊。")
	}
	if snap.Level >= 20 {
		if n := unspentPassiveCount(snap); n > 0 {
			parts = append(parts, fmt.Sprintf("已配置天賦 %d/%d，未花 %d 點。這是視窗現在的天賦事實。", displayedPassiveCount(snap), displayedPassiveBudget(snap.Level), n))
		}
		if n := unspentAscendancyCount(snap); n > 0 {
			parts = append(parts, fmt.Sprintf("昇華天賦還有 %d 點未分配。請 webpob_edit_passives 把昇華點完。", n))
		}
	}
	if snap.Level >= 90 && calc.Available && calc.Life+calc.EnergyShield < 1 {
		parts = append(parts, "視窗橫幅只陳述目前視窗事實。")
	}
	return strings.Join(parts, " ")
}

func (s *MCPSession) stageDPSWorkHint() string {
	if s == nil || !s.endgameWeakerThanMeasuredStage() {
		return ""
	}
	msg := s.endgameWeakerThanStageProblem()
	if !strings.Contains(msg, "endgameWeakerThanStage") {
		msg = "endgameWeakerThanStage=true：" + msg
	}
	if !strings.Contains(msg, "appliedWindow") {
		msg += "appliedWindow 含能量護盾、格擋、護甲、有效生命。"
	}
	return msg
}

func (s *MCPSession) endgameWeakerThanStageProblem() string {
	if s == nil {
		return ""
	}
	cmp := s.stageDPSComparison()
	msg := fmt.Sprintf("endgameWeakerThanStage：目前 %d 級 DPS %.2f 低於已量測的 %d 級 DPS %.2f。終局比更低等級的快照弱，把較強那一套帶回 Lv.99。", cmp.CurrentLevel, cmp.CurrentDPS, cmp.PeakLevel, cmp.PeakDPS)
	if extra := s.strongerStageDiffLine(cmp.PeakLevel); extra != "" {
		msg += extra
	}
	return msg
}

func (s *MCPSession) strongerStageDiff(peakLevel int) map[string]any {
	if s == nil || peakLevel <= 0 {
		return nil
	}
	live := s.live()
	s.mu.Lock()
	peak, ok := s.stageSnaps[peakLevel]
	s.mu.Unlock()
	diff := map[string]any{"level": peakLevel}
	if !ok {
		return diff
	}
	if extra := extraNotableNames(peak, live); len(extra) > 0 {
		diff["extraNotables"] = extra
	}
	if extra := extraActiveSkillNames(peak, live); len(extra) > 0 {
		diff["extraSkills"] = extra
	}
	if extra := extraSupportNames(peak, live); len(extra) > 0 {
		diff["extraSupports"] = extra
	}
	return diff
}

func (s *MCPSession) strongerStageDiffLine(peakLevel int) string {
	diff := s.strongerStageDiff(peakLevel)
	if len(diff) == 0 {
		return ""
	}
	var parts []string
	if names := asStrings(diff["extraNotables"]); len(names) > 0 {
		parts = append(parts, "天賦 "+strings.Join(names, "／"))
	}
	if names := asStrings(diff["extraSkills"]); len(names) > 0 {
		parts = append(parts, "技能 "+strings.Join(names, "／"))
	}
	if names := asStrings(diff["extraSupports"]); len(names) > 0 {
		parts = append(parts, "輔助 "+strings.Join(names, "／"))
	}
	if len(parts) == 0 {
		return ""
	}
	lv := asInt(diff["level"])
	if lv <= 0 {
		lv = peakLevel
	}
	return fmt.Sprintf("較強 Lv.%d 多了%s。", lv, strings.Join(parts, "、"))
}

func extraNotableNames(stronger, current Snapshot) []string {
	have := map[int]bool{}
	for _, id := range current.Nodes {
		have[id] = true
	}
	var extra []string
	seen := map[string]bool{}
	for _, id := range stronger.Nodes {
		if id == 0 || have[id] {
			continue
		}
		g := describedNode(id)
		if g == nil {
			continue
		}
		cat := strings.ToLower(g.Cat)
		if cat != "notable" && cat != "keystone" {
			continue
		}
		name := strings.TrimSpace(g.ZhTw)
		if name == "" {
			name = strings.TrimSpace(g.En)
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		extra = append(extra, name)
		if len(extra) >= 8 {
			break
		}
	}
	return extra
}

func extraActiveSkillNames(stronger, current Snapshot) []string {
	return extraSkillNames(stronger, current, false)
}

func extraSupportNames(stronger, current Snapshot) []string {
	return extraSkillNames(stronger, current, true)
}

func extraSkillNames(stronger, current Snapshot, supports bool) []string {
	have := map[string]bool{}
	for _, name := range snapshotSkillNames(current, supports) {
		have[strings.ToLower(name)] = true
	}
	var extra []string
	seen := map[string]bool{}
	for _, name := range snapshotSkillNames(stronger, supports) {
		key := strings.ToLower(name)
		if have[key] || seen[key] || name == "" {
			continue
		}
		seen[key] = true
		extra = append(extra, name)
		if len(extra) >= 8 {
			break
		}
	}
	return extra
}

func snapshotSkillNames(snap Snapshot, supports bool) []string {
	var out []string
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			isSup := isSupportGem(g)
			if isSup != supports {
				continue
			}
			name := gemNameTW(g)
			if name == "" {
				name = strings.TrimSpace(g.NameSpec)
			}
			if name == "" {
				name = strings.TrimSpace(g.SkillID)
			}
			if name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

func describedNode(id int) *GemInfo {
	if id == 0 {
		return nil
	}
	for _, g := range allPassives() {
		if g != nil && g.NodeID == id {
			return g
		}
	}
	for _, g := range allAscendancies() {
		if g != nil && g.NodeID == id {
			return g
		}
	}
	return nil
}

func (s *MCPSession) stageEHPWorkHint() string {
	if s == nil || !s.endgameEHPWeakerThanMeasuredStage() {
		return ""
	}
	cmp := s.stageEHPComparison()
	return fmt.Sprintf("目前 %d 級有效生命 %.0f 低於已量測的 %d 級有效生命 %.0f。終局有效生命比更低等級的快照弱。", cmp.CurrentLevel, cmp.CurrentEHP, cmp.PeakLevel, cmp.PeakEHP)
}

func joinInts(vals []int, sep string) string {
	if len(vals) == 0 {
		return ""
	}
	parts := make([]string, 0, len(vals))
	for _, n := range vals {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(parts, sep)
}

func (s *MCPSession) finalWindowSpeakFacts() map[string]any {
	if s == nil {
		return nil
	}
	live := s.live()
	calc := sessionCalc(s)
	str, dex, intel := characterAttributes(live, calc)
	items := make([]string, 0, len(live.Items))
	for _, it := range live.Items {
		items = append(items, itemWindowLabel(it))
	}
	out := map[string]any{
		"level":                     live.Level,
		"class":                     live.ClassName,
		"ascendancy":                live.Ascendancy,
		"dps":                       calc.DPS,
		"life":                      calc.Life,
		"energyShield":              calc.EnergyShield,
		"armour":                    calc.Armour,
		"evasion":                   calc.Evasion,
		"block":                     calc.Block,
		"effectiveHP":               calc.EffectiveHP,
		"fireRes":                   calc.FireRes,
		"coldRes":                   calc.ColdRes,
		"lightningRes":              calc.LightningRes,
		"chaosRes":                  calc.ChaosRes,
		"str":                       str,
		"dex":                       dex,
		"int":                       intel,
		"allocatedPassives":         displayedPassiveCount(live),
		"passiveBudget":             displayedPassiveBudget(live.Level),
		"ascendancyUsed":            displayedAscendancyCount(live),
		"ascendancyBudget":          maxAscendancyForLevel(live.Level),
		"skillGroups":               skillGroupsJSON(live),
		"items":                     items,
		"emptySlots":                emptyCoreSlots(live),
		"measuredLevels":            s.measuredLevelList(),
		"routeLevels":               s.routeLevelList(),
		"unmeasuredRouteStages":     s.unmeasuredRouteStages(),
		"appliedNoncompliantLevels": s.appliedNoncompliantList(),
		"quoteTheseNumbers":         calc.Available,
	}
	if _, tw := resolveClassName(live.ClassName); tw != "" {
		out["classTw"] = tw
	}
	if _, tw := resolveAscendancy(live.Ascendancy); tw != "" {
		out["ascendancyTw"] = tw
	}
	if s.calcNeedsRefresh() {
		out["calcStale"] = true
	}
	return out
}

func (s *MCPSession) closingWindowSpeakNote() string {
	if s == nil {
		return ""
	}
	live := s.live()
	calc := sessionCalc(s)
	str, dex, intel := characterAttributes(live, calc)
	classTw := live.ClassName
	if _, tw := resolveClassName(live.ClassName); tw != "" {
		classTw = tw
	}
	ascTw := live.Ascendancy
	if _, tw := resolveAscendancy(live.Ascendancy); tw != "" {
		ascTw = tw
	}
	var skills []string
	for _, grp := range live.Skills {
		label := strings.TrimSpace(grp.Label)
		var gems []string
		for _, g := range grp.Gems {
			name := strings.TrimSpace(g.NameSpec)
			if name == "" {
				name = g.SkillID
			}
			if info := LookupGem(g.SkillID); info != nil {
				if tw := displayNameTW(info); tw != "" {
					name = tw
				}
			} else if info := LookupGem(g.NameSpec); info != nil {
				if tw := displayNameTW(info); tw != "" {
					name = tw
				}
			}
			if g.Disabled {
				name += "（停用）"
			}
			gems = append(gems, name)
		}
		line := strings.Join(gems, "、")
		if grp.Disabled && line != "" && !strings.Contains(line, "停用") {
			line += "（停用）"
		}
		if label != "" {
			line = label + "：" + line
		}
		if line != "" {
			skills = append(skills, line)
		}
	}
	var items []string
	for _, it := range live.Items {
		if !itemCountsAsEquippedGear(live, it) {
			continue
		}
		if name := itemWindowLabel(it); name != "" {
			items = append(items, name)
		}
	}
	measured := s.measuredLevelList()
	missing := s.unmeasuredRouteStages()
	var b strings.Builder
	b.WriteString("目前視窗最終數字（請用這些白話數字對玩家說明，不要唸內部英文欄位名）：")
	fmt.Fprintf(&b, "等級 %d。職業 %s。昇華 %s。", live.Level, classTw, ascTw)
	if calcLooksLive(calc) {
		fmt.Fprintf(&b, "DPS %.0f。生命 %.0f。能量護盾 %.0f。護甲 %.0f。閃避 %.0f。格擋 %.0f。有效生命 %.0f。", calc.DPS, calc.Life, calc.EnergyShield, calc.Armour, calc.Evasion, calc.Block, calc.EffectiveHP)
		fmt.Fprintf(&b, "抗性 火 %.0f%%、冰 %.0f%%、電 %.0f%%、混沌 %.0f%%。", calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes)
		fmt.Fprintf(&b, "屬性 力量 %d、敏捷 %d、智慧 %d。", str, dex, intel)
		if calc.Spirit > 0 {
			reserved := calc.Spirit - calc.UnreservedSpirit
			fmt.Fprintf(&b, "精魂已保留 %.0f/%.0f。", reserved, calc.Spirit)
			if calc.UnreservedSpirit >= 5 {
				fmt.Fprintf(&b, "還剩 %.0f 點沒花，不要說精魂全部用掉。", calc.UnreservedSpirit)
			} else if calc.UnreservedSpirit > 0.5 {
				fmt.Fprintf(&b, "還剩 %.0f 點。", calc.UnreservedSpirit)
			}
		}
	} else {
		b.WriteString("這個等級還沒有對應的新 calc，不要引用其他等級的 DPS／生命／抗性。")
	}
	fmt.Fprintf(&b, "天賦 %d/%d。昇華點 %d/%d。", displayedPassiveCount(live), displayedPassiveBudget(live.Level), displayedAscendancyCount(live), maxAscendancyForLevel(live.Level))
	fmt.Fprintf(&b, "已鑲珠寶 %d 顆（只計已配置珠寶孔，不含倉庫未鑲）。", equippedJewelCount(live))
	if len(skills) > 0 {
		b.WriteString("技能組：" + strings.Join(skills, "；") + "。")
	}
	if len(items) > 0 {
		b.WriteString("裝備：" + strings.Join(items, "、") + "。")
	}
	if flasks := wrapUpFlaskLabels(live); flasks != "" {
		b.WriteString("藥劑：" + flasks + "。")
	}
	for _, w := range supportAttributeLimitWarnings(live, calc) {
		if d := strings.TrimSpace(asString(w["detailTw"])); d != "" {
			b.WriteString("還原後的 Lv.99 仍有" + d)
		}
	}
	if stages := s.wrapUpStageSnapshotsNote(); stages != "" {
		b.WriteString(stages)
	}
	if extra := s.measuredStageTruthNote(); extra != "" {
		b.WriteString(extra)
	}
	if extra := s.measuredCompletenessFacts(); extra != "" {
		b.WriteString(extra)
	}
	if extra := s.stageEHPWorkHint(); extra != "" {
		b.WriteString(extra)
	}
	if extra := s.missingLevel1RouteNote(); extra != "" {
		b.WriteString(extra)
	}
	if len(measured) > 0 {
		b.WriteString("已抽查戰役階段：" + joinInts(measured, "、") + "。")
	} else {
		b.WriteString("已抽查戰役階段：無。")
	}
	if extra := s.appliedNoncompliantWorkNote(); extra != "" {
		b.WriteString(extra)
	}
	if !s.hasLevelingRoute() {
		b.WriteString("1–99 路線尚未寫入，也尚未抽查。")
	} else if len(missing) > 0 {
		b.WriteString("尚未抽查：" + joinInts(missing, "、") + "。")
	} else {
		b.WriteString("尚未抽查：無。")
	}
	b.WriteString("對玩家說明時，Lv.99 只能用上面等級 99 的那一行數字與裝備名，不要把 Lv.12 的 DPS／生命／藥劑講成 99，也不要把 鍛造十字弓 講成 圍城十字弓、把 中魔力藥劑 講成 終極魔力藥劑。不要引用對話裡更早一次 apply 的防禦或抗性。")
	b.WriteString("裝備名稱必須逐字抄自上面視窗標籤（例如 烏鋼鎧靴、重革腰帶），不要自己翻譯或寫英文 hammer。禁止簡體（寶石不要寫成宝石、珠寶不要寫成珠宝、等於不要寫成等于）。數值比較請用「等於」，不要寫簡體「等于」。結尾禁止問「要我繼續」或請玩家再說一次。")
	return b.String()
}

func equippedJewelCount(snap Snapshot) int {
	seen := map[int]bool{}
	n := 0
	for _, id := range snap.Jewels {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		n++
	}
	return n
}

func looksLikeJewelItem(it Item) bool {
	if b := itemBaseOf(it); isJewelItemBase(b) {
		return true
	}
	blob := strings.ToLower(strings.Join(it.Lines, "\n"))
	for _, k := range []string{"jewel", "珠寶", "ruby", "emerald", "sapphire", "diamond", "timelost", "time-lost"} {
		if strings.Contains(blob, k) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(it.Slot), "jewel")
}

func itemCountsAsEquippedGear(snap Snapshot, it Item) bool {
	slot := strings.TrimSpace(it.Slot)
	if isFlaskOrCharmSlot(slot) {
		return false
	}
	if looksLikeJewelItem(it) || slot == "" && skipAffixSlot(slot) {
		if it.ID <= 0 {
			return false
		}
		for _, id := range snap.Jewels {
			if id == it.ID {
				return true
			}
		}
		return false
	}
	return itemSlotFilled(it)
}

func wrapUpFlaskLabels(snap Snapshot) string {
	var out []string
	for _, slot := range []string{"Flask 1", "Flask 2", "Charm 1"} {
		it := slotItem(snap, slot)
		if !itemSlotFilled(it) {
			continue
		}
		if name := itemWindowLabel(it); name != "" {
			out = append(out, name)
		}
	}
	return strings.Join(out, "、")
}

func (s *MCPSession) wrapUpStageSnapshotsNote() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	levels := make([]int, 0, len(s.stageSnaps))
	for lv := range s.stageSnaps {
		levels = append(levels, lv)
	}
	s.mu.Unlock()
	if len(levels) == 0 {
		return ""
	}
	sort.Ints(levels)
	measured := map[int]bool{}
	for _, lv := range s.measuredLevelList() {
		measured[lv] = true
	}
	noncomp := map[int]bool{}
	for _, lv := range s.appliedNoncompliantList() {
		noncomp[lv] = true
	}
	var parts []string
	for _, lv := range levels {
		snap, ok := s.loadStageSnap(lv)
		if !ok {
			continue
		}
		calc, _ := s.loadStageCalc(lv)
		line := formatStageSpeakLine(lv, snap, calc)
		if measured[lv] {
			line += "（已列入抽查）"
		} else if noncomp[lv] {
			line += "（已套用但不合規，未列入抽查）"
		}
		parts = append(parts, line)
	}
	if len(parts) == 0 {
		return ""
	}
	return "各階段已存快照（Lv.99 只能引用 Lv.99 那一行）：" + strings.Join(parts, "；") + "。"
}

func skillGroupsSpeakLabels(snap Snapshot) []string {
	var out []string
	for _, grp := range snap.Skills {
		active := ""
		off := grp.Disabled
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				continue
			}
			name := gemNameTW(g)
			if name == "" {
				name = strings.TrimSpace(g.NameSpec)
			}
			if name == "" {
				name = g.SkillID
			}
			if name == "" {
				continue
			}
			if g.Disabled {
				off = true
			}
			if active == "" {
				active = name
			}
		}
		if active == "" {
			continue
		}
		if off {
			active += "（停用）"
		}
		out = append(out, active)
	}
	return out
}

func formatStageSpeakLine(lv int, snap Snapshot, calc LiveCalc) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Lv.%d：", lv)
	if calcLooksLive(calc) {
		fmt.Fprintf(&b, "DPS %.0f、生命 %.0f、有效生命 %.0f、護甲 %.0f、抗性 火%.0f%%/冰%.0f%%/電%.0f%%/混沌%.0f%%", calc.DPS, calc.Life, calc.EffectiveHP, calc.Armour, calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes)
		if calc.Str != 0 || calc.Dex != 0 || calc.Int != 0 {
			fmt.Fprintf(&b, "、屬性 力%d/敏%d/智%d", calc.Str, calc.Dex, calc.Int)
		}
	} else {
		b.WriteString("尚未有對應 calc")
	}
	fmt.Fprintf(&b, "、天賦 %d/%d、昇華 %d/%d", displayedPassiveCount(snap), displayedPassiveBudget(lv), displayedAscendancyCount(snap), maxAscendancyForLevel(lv))
	if skills := skillGroupsSpeakLabels(snap); len(skills) > 0 {
		b.WriteString("、技能：")
		b.WriteString(strings.Join(skills, "、"))
	}
	if slots := stageEquippedSlotSummary(snap); slots != "" {
		b.WriteString("、可穿且已裝備欄位：")
		b.WriteString(slots)
	}
	if flasks := wrapUpFlaskLabels(snap); flasks != "" {
		b.WriteString("、藥劑：")
		b.WriteString(flasks)
	}
	if empty := emptyCoreSlots(snap); len(empty) > 0 {
		b.WriteString("、未裝備欄位：")
		b.WriteString(strings.Join(empty, "、"))
	}
	if lv < 90 {
		b.WriteString("（可穿欄位以這行已裝備為準，不要說只有武器和藥劑能穿，除非未裝備欄位列出的就是沒裝的護甲／飾品）")
	}
	return b.String()
}

func (s *MCPSession) attachMeasuredWorkNotes(out map[string]any, includeTruth bool) {
	if s == nil || out == nil {
		return
	}
	if rows := s.measuredStageTruthRows(); len(rows) > 0 {
		out["measuredStageFacts"] = rows
	}
	if non := s.appliedNoncompliantList(); len(non) > 0 {
		out["appliedNoncompliantLevels"] = non
	}
	appendWorkHint(out, s.appliedNoncompliantWorkNote())
	if includeTruth {
		appendWorkHint(out, s.measuredStageTruthNote())
		appendWorkHint(out, s.measuredCompletenessFacts())
	}
}

func (s *MCPSession) appliedNoncompliantWorkNote() string {
	non := s.appliedNoncompliantList()
	if len(non) == 0 {
		return ""
	}
	var parts []string
	for _, lv := range non {
		reason := s.noncompliantReasonFor(lv)
		if reason != "" {
			parts = append(parts, fmt.Sprintf("Lv.%d 仍是 compliant=false（%s）", lv, reason))
		} else {
			parts = append(parts, fmt.Sprintf("Lv.%d 仍是 compliant=false", lv))
		}
	}
	return "已套用但不合規、未列入抽查：" + strings.Join(parts, "；") + "。已量測等級不能把這些等級講成抽查通過。"
}

func (s *MCPSession) noncompliantReasonFor(lv int) string {
	if s == nil || lv <= 0 {
		return ""
	}
	snap, ok := s.loadStageSnap(lv)
	if !ok {
		return ""
	}
	probs := stageSetupProblems(snap)
	if len(probs) == 0 {
		return ""
	}
	if len(probs) > 2 {
		probs = probs[:2]
	}
	return strings.Join(probs, "；")
}

func (s *MCPSession) measuredStageTruthRows() []map[string]any {
	if s == nil {
		return nil
	}
	non := map[int]bool{}
	for _, lv := range s.appliedNoncompliantList() {
		non[lv] = true
	}
	seen := map[int]bool{}
	var levels []int
	for _, lv := range s.measuredLevelList() {
		if lv > 0 && !seen[lv] {
			seen[lv] = true
			levels = append(levels, lv)
		}
	}
	for _, lv := range s.appliedNoncompliantList() {
		if lv > 0 && !seen[lv] {
			seen[lv] = true
			levels = append(levels, lv)
		}
	}
	if len(levels) == 0 {
		return nil
	}
	sort.Ints(levels)
	var rows []map[string]any
	for _, lv := range levels {
		snap, ok := s.loadStageSnap(lv)
		calc, _ := s.loadStageCalc(lv)
		if !ok {
			snap = Snapshot{Level: lv}
		}
		row := map[string]any{
			"level":          lv,
			"compliant":      !non[lv],
			"passivesUsed":   displayedPassiveCount(snap),
			"passivesBudget": displayedPassiveBudget(lv),
			"skills":         skillGroupsSpeakLabels(snap),
		}
		if calcLooksLive(calc) {
			row["dps"] = calc.DPS
			row["ehp"] = calc.EffectiveHP
			row["fireRes"] = calc.FireRes
			row["coldRes"] = calc.ColdRes
			row["lightningRes"] = calc.LightningRes
			row["chaosRes"] = calc.ChaosRes
		}
		rows = append(rows, row)
	}
	return rows
}

func (s *MCPSession) measuredStageTruthNote() string {
	rows := s.measuredStageTruthRows()
	if len(rows) == 0 {
		return ""
	}
	var parts []string
	for _, row := range rows {
		lv := asInt(row["level"])
		flag := "compliant=true"
		if !asBool(row["compliant"]) {
			flag = "compliant=false"
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Lv.%d %s", lv, flag)
		skills := asStrings(row["skills"])
		if len(skills) > 0 {
			b.WriteString(" 技能：")
			b.WriteString(strings.Join(skills, "、"))
		} else {
			b.WriteString(" 技能：無")
		}
		fmt.Fprintf(&b, " 天賦 %d/%d", asInt(row["passivesUsed"]), asInt(row["passivesBudget"]))
		if _, ok := row["dps"]; ok {
			fmt.Fprintf(&b, " 抗性 火%.0f%%/冰%.0f%%/電%.0f%%/混沌%.0f%% DPS %.0f eHP %.0f",
				asFloat(row["fireRes"]), asFloat(row["coldRes"]), asFloat(row["lightningRes"]), asFloat(row["chaosRes"]),
				asFloat(row["dps"]), asFloat(row["ehp"]))
		}
		parts = append(parts, b.String())
	}
	return "已量測階段核對（請用這些實際技能／抗性／DPS 寫升級路線，不要抄更早的計劃）：" + strings.Join(parts, "；") + "。"
}

func (s *MCPSession) missingMilestone90() bool {
	for _, lv := range s.missingRouteMilestones() {
		if lv == 90 {
			return true
		}
	}
	return false
}

func (s *MCPSession) measuredCompletenessFacts() string {
	if s == nil {
		return ""
	}
	var parts []string
	for _, row := range s.measuredStageTruthRows() {
		lv := asInt(row["level"])
		if lv < 12 || lv >= 90 {
			continue
		}
		used := asInt(row["passivesUsed"])
		budget := asInt(row["passivesBudget"])
		if budget >= 5 && used*3 < budget {
			parts = append(parts, fmt.Sprintf("Lv.%d 天賦 %d/%d，大多數點還沒花。", lv, used, budget))
		}
	}
	if extra := s.missingRouteMilestoneNote(); extra != "" {
		parts = append(parts, extra)
	}
	live := s.live()
	calc := sessionCalc(s)
	if live.Level >= 90 && calcLooksLive(calc) && calc.Spirit > 0 && calc.UnreservedSpirit >= 30 {
		parts = append(parts, fmt.Sprintf("Lv.%d 精魂還剩 %.0f/%.0f，可以再掛一層持續精魂技能（風魔舞者／Herald 等）。", live.Level, calc.UnreservedSpirit, calc.Spirit))
	}
	return strings.Join(parts, " ")
}

func stageEquippedSlotSummary(snap Snapshot) string {
	order := []string{"Weapon 1", "Weapon 2", "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1", "Ring 2"}
	if weaponBlocksOffhand(snap) {
		filtered := order[:0]
		for _, slot := range order {
			if slot == "Weapon 2" {
				continue
			}
			filtered = append(filtered, slot)
		}
		order = filtered
	}
	var parts []string
	for _, slot := range order {
		it := slotItem(snap, slot)
		if !itemSlotFilled(it) {
			continue
		}
		name := itemWindowLabel(it)
		if name == "" {
			name = slot
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, "、")
}

func (s *MCPSession) routeLevelList() []int {
	if s == nil || !s.hasLevelingRoute() {
		return nil
	}
	s.mu.Lock()
	route := s.route
	s.mu.Unlock()
	var out []int
	for _, st := range routeStages(route) {
		if lv := asInt(st["level"]); lv > 0 {
			out = append(out, lv)
		}
	}
	return out
}

func (s *MCPSession) routeHasLevel(lv int) bool {
	if s == nil || lv <= 0 {
		return false
	}
	for _, have := range s.routeLevelList() {
		if have == lv {
			return true
		}
	}
	return false
}

func (s *MCPSession) unmeasuredRouteStages() []int {
	if s == nil || !s.hasLevelingRoute() {
		return nil
	}
	s.mu.Lock()
	measured := append([]int(nil), s.measuredLevels...)
	route := s.route
	s.mu.Unlock()
	var out []int
	for _, st := range routeStages(route) {
		lv := asInt(st["level"])
		if lv <= 0 {
			continue
		}
		found := false
		for _, m := range measured {
			if m == lv {
				found = true
				break
			}
		}
		if !found {
			out = append(out, lv)
		}
	}
	return out
}

func (s *MCPSession) parkedOffEndgame() (parked bool, liveLv, endLv int) {
	if s == nil {
		return false, 0, 0
	}
	liveLv = s.live().Level
	if liveLv >= 90 {
		return false, liveLv, 0
	}
	s.mu.Lock()
	for lv := range s.stageSnaps {
		if lv >= 90 && lv > endLv {
			endLv = lv
		}
	}
	if s.hasAppliedWindow && s.appliedSnap.Level >= 90 && s.appliedSnap.Level > endLv {
		endLv = s.appliedSnap.Level
	}
	route := s.route
	s.mu.Unlock()
	if endLv == 0 {
		for _, st := range routeStages(route) {
			if lv := asInt(st["level"]); lv >= 90 && lv > endLv {
				endLv = lv
			}
		}
	}
	if endLv == 0 {
		return false, liveLv, 0
	}
	return true, liveLv, endLv
}

func (s *MCPSession) restoreParkedEndgame() bool {
	if s == nil {
		return false
	}
	parked, liveLv, endLv := s.parkedOffEndgame()
	if !parked || endLv < 90 || liveLv >= 90 {
		return false
	}
	saved, ok := s.loadStageSnap(endLv)
	if !ok {
		return false
	}
	s.saveStageSnap(liveLv, s.live())
	if !s.calcNeedsRefresh() {
		if calc := sessionCalc(s); calcLooksLive(calc) {
			s.saveStageCalc(liveLv, calc)
		}
	}
	saved.Level = endLv
	savedCalc, _ := s.loadStageCalc(endLv)
	s.applyRestoredSnapshot(saved, savedCalc)
	return true
}

func (h *Hub) hasSimWindow() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.windowApply != nil
}

func stageSavedItemLabels(snap Snapshot) []string {
	var out []string
	for _, it := range snap.Items {
		if !itemSlotFilled(it) {
			continue
		}
		lab := itemWindowLabel(it)
		if lab != "" {
			out = append(out, lab)
		}
	}
	return out
}

func (s *MCPSession) flushStageBeingLeft(from int) map[string]any {
	extra := map[string]any{}
	if s == nil || from <= 0 {
		return extra
	}
	extra["leftStage"] = from
	live := s.live()
	s.saveStageSnap(from, live)
	extra["savedLive"] = true
	if labels := stageSavedItemLabels(live); len(labels) > 0 {
		extra["savedItems"] = labels
	}
	leave := fmt.Sprintf("離開 Lv.%d 時已把目前這套存成該階段快照（含尚未 apply 的改動）。下次 webpob_edit_level %d 會還原這套，不會用更早一次套用／計算覆蓋你剛寫入的裝備。", from, from)
	if labels := stageSavedItemLabels(live); len(labels) > 0 {
		if len(labels) > 6 {
			labels = labels[:6]
		}
		leave += " 已存：" + strings.Join(labels, "、") + "。"
	}
	dirty := s.calcNeedsRefresh() || s.liveDiffersFromLastApplied()
	if !dirty {
		if c := sessionCalc(s); calcLooksLive(c) {
			s.saveStageCalc(from, c)
			if !s.stageBlocksMeasurementCalc(live, c) {
				s.noteMeasuredStage(from, c.DPS)
			}
			extra["leftStageCalculated"] = true
			extra["stageLeaveHint"] = leave
			return extra
		}
	}
	extra["leftStageCalculated"] = false
	extra["unmeasuredLeaving"] = from
	extra["stageLeaveHint"] = leave + fmt.Sprintf(" 這個階段還沒有對目前這套 webpob_calc，measuredLevels 不會包含 %d。請先 webpob_apply 再 webpob_calc 測完再切等級。", from)
	return extra
}

func liveWindowNotes(snap Snapshot, calc LiveCalc) string {
	classTw := snap.ClassName
	if _, tw := resolveClassName(snap.ClassName); tw != "" {
		classTw = tw
	}
	ascTw := snap.Ascendancy
	if _, tw := resolveAscendancy(snap.Ascendancy); tw != "" {
		ascTw = tw
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Lv.%d %s %s。", snap.Level, classTw, ascTw)
	if calcLooksLive(calc) {
		fmt.Fprintf(&b, "DPS %.0f。生命 %.0f。護甲 %.0f。閃避 %.0f。有效生命 %.0f。", calc.DPS, calc.Life, calc.Armour, calc.Evasion, calc.EffectiveHP)
		fmt.Fprintf(&b, "抗性 火 %.0f%%、冰 %.0f%%、電 %.0f%%、混沌 %.0f%%。", calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes)
		if calc.Spirit > 0 {
			fmt.Fprintf(&b, "精魂 %.0f/%.0f。", calc.Spirit-calc.UnreservedSpirit, calc.Spirit)
		}
	} else {
		b.WriteString("這個等級還沒有對應的新 calc。")
	}
	fmt.Fprintf(&b, "天賦 %d/%d。昇華 %d/%d。", displayedPassiveCount(snap), displayedPassiveBudget(snap.Level), displayedAscendancyCount(snap), maxAscendancyForLevel(snap.Level))
	fmt.Fprintf(&b, "已鑲珠寶 %d 顆。", equippedJewelCount(snap))
	if id := mainSkillID(snap); id != "" {
		label := id
		if info := LookupGem(id); info != nil {
			if tw := displayNameTW(info); tw != "" {
				label = tw
			} else if info.En != "" {
				label = info.En
			}
		}
		b.WriteString("主技能 " + label + "。")
	}
	return strings.TrimSpace(b.String())
}

func looksLikePureAutoWindowNotes(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	if strings.Contains(s, "\n") {
		return false
	}
	if strings.HasPrefix(s, "Lv.") && strings.Contains(s, "天賦") {
		return true
	}
	runes := []rune(s)
	return len(runes) < 80 && strings.Contains(s, "DPS") && (strings.Contains(s, "Spirit") || strings.Contains(s, "精魂"))
}

func splitAutoWindowNotes(s string) (auto, rest string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	if i := strings.Index(s, "\n"); i >= 0 {
		head, tail := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
		if strings.HasPrefix(head, "Lv.") && strings.Contains(head, "天賦") {
			return head, tail
		}
	}
	if looksLikePureAutoWindowNotes(s) {
		return s, ""
	}
	return "", s
}

func (s *MCPSession) refreshWrapUpNotes() {
	s.refreshWrapUpNotesWith(LiveCalc{})
}

func (s *MCPSession) refreshWrapUpNotesWith(calc LiveCalc) {
	if s == nil {
		return
	}
	live := s.live()
	if !calcLooksLive(calc) {
		calc = sessionCalc(s)
	}
	if !calcLooksLive(calc) {
		if known := s.lastKnownCalc(); calcLooksLive(known) {
			calc = known
		}
	}
	snapshot := liveWindowNotes(live, calc)
	if strings.TrimSpace(snapshot) == "" {
		return
	}
	snapshot = stripInternalNoteFlags(snapshot)
	_, rest := splitAutoWindowNotes(live.Notes)
	rest = stripStaleNoteStats(rest)
	next := cloneSnap(live)
	if rest == "" {
		next.Notes = snapshot
	} else {
		next.Notes = snapshot + "\n" + rest
	}
	s.setSnap(next)
}

func stripStaleNoteStats(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return ""
	}
	var kept []string
	for _, para := range strings.Split(rest, "\n") {
		cleaned := stripStaleNoteSentences(para)
		if cleaned == "" {
			continue
		}
		kept = append(kept, cleaned)
	}
	return strings.Join(kept, "\n")
}

func stripStaleNoteSentences(para string) string {
	para = strings.TrimSpace(para)
	if para == "" {
		return ""
	}
	if looksLikeStaleWindowStats(para) {
		return ""
	}
	var kept []string
	start := 0
	runes := []rune(para)
	for i, r := range runes {
		if r != '。' && r != '.' && r != '；' && r != ';' {
			continue
		}
		chunk := strings.TrimSpace(string(runes[start : i+1]))
		start = i + 1
		if chunk == "" || looksLikeStaleWindowStats(strings.TrimRight(chunk, "。.;；")) {
			continue
		}
		kept = append(kept, strings.TrimRight(chunk, "。.;；"))
	}
	if start < len(runes) {
		tail := strings.TrimSpace(string(runes[start:]))
		if tail != "" && !looksLikeStaleWindowStats(tail) {
			kept = append(kept, tail)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	out := strings.Join(kept, "。")
	if !strings.HasSuffix(out, "。") && !strings.HasSuffix(out, ".") {
		out += "。"
	}
	return out
}

func looksLikeStaleWindowStats(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, tok := range []string{"护符", "珠宝", "宝石", "等于", "机制", "头盔", "锻造", "项链", "药剂", "投射物加速"} {
		if strings.Contains(s, tok) {
			return true
		}
	}
	low := strings.ToLower(s)
	for _, tok := range []string{"projectile", "acceleration", "support", "herald", "amulet", "jewel", "flask", "crafted", "crossbow", "chaos"} {
		if strings.Contains(low, tok) {
			return true
		}
	}
	hasDPS := strings.Contains(s, "DPS") || strings.Contains(low, "dps")
	hasRes := strings.Contains(s, "混沌") || strings.Contains(low, "chaos") || strings.Contains(s, "抗性")
	hasLife := strings.Contains(s, "生命") || strings.Contains(s, "有效生命")
	hasSpirit := strings.Contains(s, "精魂") || strings.Contains(low, "spirit")
	if hasDPS && (hasRes || hasLife || hasSpirit) {
		return true
	}
	if hasDPS && (strings.ContainsAny(s, "0123456789") || strings.Contains(s, "鍛造") || strings.Contains(s, "十字弓")) {
		return true
	}
	if strings.Contains(s, "鍛造") && strings.ContainsAny(s, "0123456789") {
		return true
	}
	return false
}

func (s *MCPSession) applyRestoredSnapshot(snap Snapshot, saved LiveCalc) LiveCalc {
	if s == nil {
		return saved
	}
	snap = cloneSnap(snap)
	s.setSnap(snap)
	if s.hub == nil {
		if calcLooksLive(saved) {
			s.noteAppliedWindow(snap, saved)
			s.saveStageCalc(snap.Level, saved)
			s.markCalcFresh()
			s.markWrotePage()
		}
		return saved
	}
	xml := RenderXML(snap)
	s.mu.Lock()
	goal := s.goal
	s.mu.Unlock()
	goal = fillDisplayNames(goal, snap)
	reply := ChatReply(goal, snap, s.Titles(), false, ChangeNewAttempt, partNone, "", s.Calls())
	c := chatFinishedCommand(snap, goal, reply)
	c.Source = "mcp"
	c.XML = xml
	bannerCalc := saved
	if !calcLooksLive(bannerCalc) {
		bannerCalc = sessionCalc(s)
	}
	c.TitleTW = applyBannerTitle(s, snap, bannerCalc, reply)
	c.DetailTW = applyBannerDetail(c.TitleTW, goal, snap, bannerCalc)
	if push := s.hub.beginRun("mcp", ChatNote, []Command{c}); push != nil {
		push()
	}
	// Do not seed the hub with the saved apply-cache calc. The window
	// recalculates after XML restore; wait for those live numbers so
	// notes / wrap-up never quote stale DPS/eHP (420 vs 526.61).
	calc := s.hub.waitFreshCalc(0)
	if !calcLooksLive(calc) && calcLooksLive(saved) {
		calc = saved
	}
	if !calcLooksLive(calc) {
		s.markBuildDirty()
		return LiveCalc{}
	}
	c.TitleTW = applyBannerTitle(s, snap, calc, reply)
	c.DetailTW = applyBannerDetail(c.TitleTW, goal, snap, calc)
	s.hub.updateCommandBanner(c.Seq, c.TitleTW, c.DetailTW)
	if !s.stageBlocksMeasurementCalc(snap, calc) {
		s.noteMeasuredStage(snap.Level, calc.DPS)
	}
	s.saveStageSnap(snap.Level, snap)
	s.saveStageCalc(snap.Level, calc)
	s.noteAppliedWindow(snap, calc)
	s.markCalcFresh()
	s.markWrotePage()
	return calc
}

func (s *MCPSession) ensureEndgameWrapUp() bool {
	if s == nil {
		return false
	}
	restored := false
	live := s.live()
	if live.Level < 90 {
		return restored
	}
	if saved, ok := s.loadStageSnap(live.Level); ok {
		if looksLikeSequentialDummyNodes(live.Nodes) && !looksLikeSequentialDummyNodes(saved.Nodes) {
			savedCalc, _ := s.loadStageCalc(live.Level)
			s.applyRestoredSnapshot(saved, savedCalc)
			return true
		}
	}
	if restored {
		return true
	}
	stale := s.calcNeedsRefresh()
	mismatch := false
	if win := s.appliedWindowJSON(); len(win) > 0 && asBool(win["appliedWindowNotCurrentLevel"]) {
		mismatch = true
	}
	savedCalc, hasSaved := s.loadStageCalc(live.Level)
	if mismatch && hasSaved && !stale {
		s.applyRestoredSnapshot(live, savedCalc)
		return true
	}
	return false
}

func (s *MCPSession) refreshWrapUpCalc() LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	live := s.live()
	if live.Level < 90 {
		return sessionCalc(s)
	}
	seed := LiveCalc{}
	if !s.calcNeedsRefresh() {
		if c := sessionCalc(s); calcLooksLive(c) {
			seed = c
		} else if saved, ok := s.loadStageCalc(live.Level); ok {
			seed = saved
		}
	}
	return s.applyRestoredSnapshot(live, seed)
}

func (s *MCPSession) prepareEndgameWrapUp() bool {
	if s == nil {
		return false
	}
	restored := s.ensureEndgameWrapUp()
	live := s.live()
	var calc LiveCalc
	if live.Level >= 90 {
		calc = s.refreshWrapUpCalc()
	} else if restored {
		calc = sessionCalc(s)
	}
	s.refreshWrapUpNotesWith(calc)
	return restored || calcLooksLive(calc)
}

func (s *MCPSession) parkedOffEndgameNote() string {
	parked, liveLv, endLv := s.parkedOffEndgame()
	if !parked {
		return ""
	}
	if unmeasured := s.unmeasuredRouteStages(); len(unmeasured) > 0 {
		return fmt.Sprintf("目前視窗停在 lv%d，不是終局 lv%d。尚未重建抽查：%s。每個戰役階段除了武器外，也要配齊該等級合適的輔助寶石與稀有／魔法防具飾品（盡量拉高生命與抗性，不必追求固定 75%% 門檻，但不要裸裝或只換武器）再 apply，全部抽查完後 webpob_edit_level %d 還原終局套並 apply，然後才對玩家說明。不要引用對話裡更早一次 %d apply 的 DPS／抗性／裝備；目前視窗是 lv%d 的 items／emptySlots／天賦。", liveLv, endLv, joinInts(unmeasured, "／"), endLv, endLv, liveLv)
	}
	return fmt.Sprintf("目前視窗停在 lv%d，不是終局 lv%d。對玩家說明用目前 lv%d 視窗。不要引用對話裡更早一次 %d apply 的 DPS／抗性／裝備。全部戰役階段做完後再 webpob_edit_level %d 還原終局套並 apply。", liveLv, endLv, liveLv, endLv, endLv)
}

func (s *MCPSession) attachParkedOffEndgame(out map[string]any) {
	if s == nil || out == nil {
		return
	}
	parked, liveLv, endLv := s.parkedOffEndgame()
	if !parked {
		return
	}
	out["parkedOffEndgame"] = true
	out["liveLevel"] = liveLv
	out["returnToLevel"] = endLv
	note := s.parkedOffEndgameNote()
	if note == "" {
		return
	}
	prev := strings.TrimSpace(asString(out["hint"]))
	if prev == "" {
		out["hint"] = note
	} else if !strings.Contains(prev, "不是終局") {
		out["hint"] = prev + " " + note
	}
}

func (s *MCPSession) attachSessionProgress(out map[string]any) {
	if s == nil || out == nil {
		return
	}
	if s.windowHoldsDraft() {
		out["windowExists"] = true
	}
	out["hasLevelingRoute"] = s.hasLevelingRoute()
	if s.missingRouteWorkNote() != "" {
		out["needRoute"] = true
	}
	if s.missingLevel1Route() {
		out["missingLevel1Route"] = true
	}
	if missing := s.missingRouteMilestones(); len(missing) > 0 {
		out["missingRouteMilestones"] = missing
	}
	if levels := s.routeLevelList(); len(levels) > 0 {
		out["routeLevels"] = levels
	}
	if _, ok := out["measuredLevels"]; !ok {
		out["measuredLevels"] = s.measuredLevelList()
	}
	if unmeasured := s.unmeasuredRouteStages(); len(unmeasured) > 0 {
		out["unmeasuredRouteStages"] = unmeasured
	}
	if non := s.appliedNoncompliantList(); len(non) > 0 {
		out["appliedNoncompliantLevels"] = non
	}
	if rows := s.measuredStageTruthRows(); len(rows) > 0 {
		out["measuredStageFacts"] = rows
	}
	s.attachParkedOffEndgame(out)
	s.attachStageDPSFacts(out)
	if work := s.inspectWorkHint(); work != "" {
		prev := strings.TrimSpace(asString(out["hint"]))
		if prev == "" {
			out["hint"] = work
		} else if !strings.Contains(prev, work) {
			out["hint"] = prev + " " + work
		}
	}
	if h := asString(out["hint"]); h != "" {
		out["hint"] = dedupeHintText(h)
	}
}

func (s *MCPSession) afterCapWorkNote() string {
	if s == nil {
		return afterCapUnfinishedNudge
	}
	live := s.live()
	parts := []string{"工具仍然可用。由你自己判斷這套是否已經做到這次請求的天花板。"}
	if extra := s.missingRouteWorkNote(); extra != "" {
		parts = append(parts, extra)
	}
	if s.calcNeedsRefresh() {
		parts = append(parts, "calcStale=true。請立刻 webpob_apply 再 webpob_calc 讀目前視窗 DPS／抗性／防禦，再改詞綴把抗性與輸出拉上去。")
	}
	parts = append(parts, "不要再寫同一件已裝備物品（progress=false／noop 不是進度；currentItem 是這格目前的裝備，格子沒有變）。")
	compact := compactBuild(live)
	parts = append(parts, "目前角色等級 "+strconv.Itoa(live.Level)+"。最後一次寫入後目前視窗 items："+fmt.Sprint(compact["items"])+"。emptySlots："+strings.Join(emptyCoreSlots(live), "、")+"。天賦 "+strconv.Itoa(displayedPassiveCount(live))+"/"+strconv.Itoa(displayedPassiveBudget(live.Level))+"，昇華 "+strconv.Itoa(displayedAscendancyCount(live))+"/"+strconv.Itoa(maxAscendancyForLevel(live.Level))+"。")
	parked, _, _ := s.parkedOffEndgame()
	if extra := s.parkedOffEndgameNote(); extra != "" {
		parts = append(parts, extra)
	}
	if s.calcNeedsRefresh() || parked {
		parts = append(parts, "calcStale 或目前等級不是終局時，appliedWindow 是更早一次 apply，不是目前視窗。不要報 appliedWindow 或對話裡更早一次終局 apply 的 DPS／抗性／裝備。對玩家說明用目前 items／emptySlots／天賦／昇華；數字要先 webpob_apply 再 webpob_calc。")
	} else if win := s.appliedWindowJSON(); len(win) > 0 && !asBool(win["appliedWindowNotCurrentLevel"]) {
		parts = append(parts, "對玩家說明用目前視窗數字：DPS "+strconv.FormatFloat(asFloat(win["dps"]), 'f', 2, 64)+"，生命 "+strconv.FormatFloat(asFloat(win["life"]), 'f', 0, 64)+"，能量護盾 "+strconv.FormatFloat(asFloat(win["energyShield"]), 'f', 0, 64)+"，護甲 "+strconv.FormatFloat(asFloat(win["armour"]), 'f', 0, 64)+"，閃避 "+strconv.FormatFloat(asFloat(win["evasion"]), 'f', 0, 64)+"，格擋 "+strconv.FormatFloat(asFloat(win["block"]), 'f', 0, 64)+"%，有效生命 "+strconv.FormatFloat(asFloat(win["effectiveHP"]), 'f', 0, 64)+"，抗性 "+strconv.Itoa(asInt(win["fireRes"]))+"/"+strconv.Itoa(asInt(win["coldRes"]))+"/"+strconv.Itoa(asInt(win["lightningRes"]))+"/"+strconv.Itoa(asInt(win["chaosRes"]))+"，天賦 "+strconv.Itoa(asInt(win["allocatedPassives"]))+"/"+strconv.Itoa(asInt(win["passiveBudget"]))+"，昇華 "+strconv.Itoa(asInt(win["ascendancyUsed"]))+"/"+strconv.Itoa(maxAscendancyForLevel(live.Level))+"。")
	} else {
		parts = append(parts, "請 webpob_apply 再 webpob_calc 讀目前視窗 DPS／生命／能量護盾／護甲／閃避／格擋／有效生命／抗性。")
	}
	if extra := s.stageDPSWorkHint(); extra != "" {
		parts = append(parts, extra)
	}
	if extra := s.stageEHPWorkHint(); extra != "" {
		parts = append(parts, extra)
	}
	if extra := s.missingLevel1RouteNote(); extra != "" {
		parts = append(parts, extra)
	}
	if extra := endgameWindowWorkHint(live, sessionCalc(s)); extra != "" {
		parts = append(parts, extra)
	}
	if empty := emptyCoreSlots(live); len(empty) > 0 {
		parts = append(parts, "emptySlots 仍空："+strings.Join(empty, "、")+"。請 webpob_edit_equipment 填滿。")
	}
	if maxAscendancyForLevel(live.Level) > 0 && displayedAscendancyCount(live) == 0 {
		parts = append(parts, fmt.Sprintf("昇華還是 0/%d。這是視窗現在的昇華事實。", maxAscendancyForLevel(live.Level)))
	}
	if s.hasLevelingRoute() {
		parts = append(parts, "1–99 路線已寫入（階段 "+joinInts(s.routeLevelList(), "／")+"）。已量測等級："+joinInts(s.measuredLevelList(), "／")+"。")
		if unmeasured := s.unmeasuredRouteStages(); len(unmeasured) > 0 {
			parts = append(parts, "尚未列入 measuredLevels："+joinInts(unmeasured, "／")+"。")
		}
		if extra := s.appliedNoncompliantWorkNote(); extra != "" {
			parts = append(parts, extra)
		}
		if live.Level >= 90 {
			if extra := s.measuredStageTruthNote(); extra != "" {
				parts = append(parts, extra)
			}
			if extra := s.measuredCompletenessFacts(); extra != "" {
				parts = append(parts, extra)
			}
		}
		if extra := s.missingLevel1RouteNote(); extra != "" {
			parts = append(parts, extra)
		}
	} else {
		parts = append(parts, "1–99 路線尚未寫入。")
		if extra := s.appliedNoncompliantWorkNote(); extra != "" {
			parts = append(parts, extra)
		}
	}
	if hint := campaignGearHint(live); hint != "" {
		parts = append(parts, hint)
	}
	parts = append(parts, "對玩家說明時用最後一次寫入後的 items 視窗標籤（含稀有名，例如 寒霜雙子，不要只說底材 雙子十字弓）與 skillGroups 的官方繁中。數字用最新一次 apply＋calc，不要用更早一次 apply 的生命／抗性／空欄。")
	return strings.Join(parts, " ")
}

func appendChatHistory(msgs []ai.TurnMessage, history []ChatMessage) []ai.TurnMessage {
	if len(history) == 0 {
		return msgs
	}
	msgs = append(msgs, ai.TurnMessage{Role: "system", Content: followUpHistoryPreamble})
	if len(history) > maxChatHistoryMsgs {
		history = history[len(history)-maxChatHistoryMsgs:]
	}
	for _, m := range history {
		role := "assistant"
		if m.Role == "user" {
			role = "user"
		}
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		msgs = append(msgs, ai.TurnMessage{Role: role, Content: text})
	}
	return msgs
}

func shouldDecorateLiveFeedback(name string) bool {
	switch name {
	case ToolReadBuild, ToolRefreshBuild, ToolApply, ToolEditSkill, ToolEditSupport,
		ToolEditActive, ToolNewBuild, ToolEditEquipment, ToolCalc, ToolEditGem, ToolAuditBuild,
		ToolEditLevel, ToolEditPassives:
		return true
	default:
		return false
	}
}

// markStaleSpiritFeedback runs after a write that has not been recalculated.
// Spirit totals from the previous calculation are kept only as explicitly stale
// pre-edit values, never as a current over-reservation alarm. It does not block writes.
func markStaleSpiritFeedback(out map[string]any) {
	if out == nil {
		return
	}
	stale := map[string]any{}
	for _, k := range []string{"spiritReserved", "spiritUnreserved", "spiritRemaining"} {
		if v, ok := out[k]; ok {
			stale[k] = v
			delete(out, k)
		}
	}
	if v, ok := out["spiritOverReserved"]; ok {
		stale["spiritOverReserved"] = v
		delete(out, "spiritOverReserved")
	}
	if v, ok := out["spiritReservationRisk"]; ok {
		stale["spiritReservationRisk"] = v
		delete(out, "spiritReservationRisk")
	}
	if v, ok := out["spiritSummary"]; ok {
		stale["spiritSummary"] = v
		delete(out, "spiritSummary")
	}
	hint := asString(out["hint"])
	if strings.Contains(hint, "精魂超額保留：") {
		hint = strings.ReplaceAll(hint, "精魂超額保留：", "修改前計算的精魂（stale，非目前值）：")
		out["hint"] = hint
	}
	if len(stale) == 0 && !strings.Contains(asString(out["hint"]), "修改前計算的精魂") {
		return
	}
	if len(stale) > 0 {
		stale["stale"] = true
		stale["noteTw"] = "這些精魂數字是最後一次計算（修改前）的值，不是這次寫入後的目前視窗。請 webpob_apply 再看 spiritSummary，不要據此停用或移除精魂技能。"
		out["staleSpirit"] = stale
	}
	out["spiritStale"] = true
}

// lowLevelGemProgressionWarnings emits read-only progression realism feedback
// for early campaign stages (e.g. Lv.1 socketing 4-5 supports or Q20 gems).
func lowLevelGemProgressionWarnings(snap Snapshot) []map[string]any {
	lv := snap.Level
	if lv <= 0 || lv >= 90 {
		return nil
	}
	var notes []string
	maxRealisticSupports := 5
	if lv <= 15 {
		maxRealisticSupports = 2
	} else if lv <= 30 {
		maxRealisticSupports = 3
	} else if lv <= 50 {
		maxRealisticSupports = 4
	}
	var overSocketed []string
	var highQuality []string
	for _, grp := range snap.Skills {
		if grp.Disabled {
			continue
		}
		activeName := ""
		supCount := 0
		for _, g := range grp.Gems {
			if g.Disabled {
				continue
			}
			if isSupportGem(g) {
				supCount++
			} else if activeName == "" {
				activeName = gemDisplayTW(g)
			}
			if lv <= 60 && g.Quality > 0 {
				name := gemDisplayTW(g)
				if name == "" {
					name = g.NameSpec
				}
				highQuality = append(highQuality, fmt.Sprintf("%s(Q%d)", name, g.Quality))
			}
		}
		if supCount > maxRealisticSupports {
			if activeName == "" {
				activeName = "技能組"
			}
			overSocketed = append(overSocketed, fmt.Sprintf("%s(%d 顆輔助)", activeName, supCount))
		}
	}
	if len(overSocketed) > 0 {
		notes = append(notes, fmt.Sprintf("Lv.%d 戰役初期每顆技能建議最多 %d 顆輔助（目前：%s）", lv, maxRealisticSupports, strings.Join(overSocketed, "、")))
	}
	if len(highQuality) > 0 {
		if len(highQuality) > 4 {
			highQuality = append(highQuality[:4], fmt.Sprintf("等共 %d 顆", len(highQuality)))
		}
		stageLabel := "戰役階段（Lv.60 以下）"
		if lv <= 15 {
			stageLabel = "戰役初期"
		}
		notes = append(notes, fmt.Sprintf("Lv.%d %s寶石通常為 Q0（目前帶品質：%s），可用 webpob_edit_gem 設為 quality=0 讓開荒數字更貼近實戰", lv, stageLabel, strings.Join(highQuality, "、")))
	}
	if len(notes) == 0 {
		return nil
	}
	return []map[string]any{{
		"reason":   "lowLevelProgression",
		"detailTw": strings.Join(notes, "；") + "。",
	}}
}

// attackMultiplierAtLevel returns the catalog attack damage multiplier (%) for a
// gem level. poe2-gems.json stores the Lv.20 value as the default and lists the
// other levels in ls[level].am. Levels outside the catalog range use the nearest
// defined level.
func attackMultiplierAtLevel(def float64, levels map[int]float64, level int) float64 {
	if len(levels) == 0 {
		return def
	}
	used := clampCatalogLevel(levels, level)
	if v, ok := levels[used]; ok && v > 0 {
		return v
	}
	return def
}

func clampCatalogLevel(levels map[int]float64, level int) int {
	if level <= 0 {
		level = 1
	}
	if len(levels) == 0 {
		return level
	}
	minL, maxL := 0, 0
	for lv := range levels {
		if minL == 0 || lv < minL {
			minL = lv
		}
		if lv > maxL {
			maxL = lv
		}
	}
	// Level 20 is the implicit default between listed levels.
	if minL > 20 {
		minL = 20
	}
	if maxL < 20 {
		maxL = 20
	}
	if level < minL {
		return minL
	}
	if level > maxL {
		return maxL
	}
	return level
}

func gemPartByIndex(info *GemInfo, idx int) *GemPartInfo {
	if info == nil {
		return nil
	}
	for i := range info.Parts {
		if info.Parts[i].Index == idx {
			return &info.Parts[i]
		}
	}
	if idx >= 1 && idx <= len(info.Parts) {
		return &info.Parts[idx-1]
	}
	return nil
}

var rePlusLevelOfSkills = regexp.MustCompile(`(?i)\+\s*(\d+)\s+to Level of (?:all\s+)?(.+?)\s*$`)

// plusSkillLevelScopeMatches reports whether a "+N to Level of ..." scope applies
// to the given skill, using only the skill's own catalog tags / types / attribute
// requirements / name.
func plusSkillLevelScopeMatches(scope string, info *GemInfo) bool {
	if info == nil {
		return false
	}
	scope = strings.ToLower(strings.TrimSpace(scope))
	scope = strings.TrimSuffix(scope, ".")
	scope = strings.TrimSpace(scope)
	for _, suf := range []string{" skill gems", " skills", " skill", " gems"} {
		if strings.HasSuffix(scope, suf) {
			scope = strings.TrimSpace(strings.TrimSuffix(scope, suf))
			break
		}
	}
	has := func(words ...string) bool {
		for _, w := range words {
			w = strings.ToLower(w)
			for _, t := range info.Tags {
				if strings.ToLower(strings.TrimSpace(t)) == w {
					return true
				}
			}
			for _, t := range info.Stypes {
				lt := strings.ToLower(strings.TrimSpace(t))
				if lt == w || strings.HasPrefix(lt, w) {
					return true
				}
			}
		}
		return false
	}
	switch scope {
	case "", "skill", "skills":
		return true
	case "corrupted", "corrupted spell":
		return false
	case "projectile":
		return has("projectile")
	case "attack":
		return has("attack")
	case "spell":
		return has("spell")
	case "melee":
		return has("melee")
	case "minion":
		return has("minion")
	case "trap":
		return has("trap")
	case "elemental":
		return has("fire", "cold", "lightning")
	case "skills with a strength requirement", "with a strength requirement":
		return info.AttrStr > 0
	case "skills with a dexterity requirement", "with a dexterity requirement":
		return info.AttrDex > 0
	case "skills with an intelligence requirement", "with an intelligence requirement":
		return info.AttrInt > 0
	}
	for _, elem := range []string{"fire", "cold", "lightning", "chaos", "physical"} {
		if scope == elem {
			return has(elem)
		}
		if scope == elem+" spell" {
			return has("spell") && has(elem)
		}
	}
	// Tag-named scopes such as grenade / herald / warcry / curse / mark / wind.
	if !strings.Contains(scope, " ") {
		return has(scope)
	}
	// Named-skill scopes ("temporal chains").
	return strings.EqualFold(strings.TrimSpace(info.En), scope)
}

// skillLevelBonusForGem sums "+N to Level of ... Skills" bonuses that apply to the
// skill from equipped items (including socketed jewels) and allocated passive /
// ascendancy nodes. It is an objective catalog/window fact, not an estimate of DPS.
func skillLevelBonusForGem(snap Snapshot, info *GemInfo) (int, []string) {
	if info == nil {
		return 0, nil
	}
	total := 0
	var sources []string
	consider := func(line, source string) {
		m := rePlusLevelOfSkills.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			return
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			return
		}
		if !plusSkillLevelScopeMatches(m[2], info) {
			return
		}
		total += n
		sources = append(sources, source+": "+strings.TrimSpace(line))
	}
	for _, it := range snap.Items {
		if strings.TrimSpace(it.Slot) == "" || !itemSlotFilled(it) {
			continue
		}
		for _, line := range it.Lines {
			consider(line, normalizeEquipmentSlot(it.Slot))
		}
	}
	seen := map[int]bool{}
	nodes := append([]int(nil), snap.Nodes...)
	for _, id := range nodes {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		n, ok := treeNode(id)
		if !ok {
			continue
		}
		for _, st := range n.st {
			consider(st, "passive "+strings.TrimSpace(n.en))
		}
	}
	return total, sources
}
