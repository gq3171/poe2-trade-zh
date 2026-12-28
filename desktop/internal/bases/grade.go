package bases

import "strings"

const (
	TierRunemastered = "runemastered"
	TierRuneforged   = "runeforged"
	TierEndgame      = "endgame"
	TierStarter      = "starter"
	TierNone         = "none"
)

// Grade is craft usefulness from parsed fields. It is not a price.
type Grade struct {
	Tier   string
	TierTW string
	Keep   bool
	Why    []string
}

func itemIlvl(it Item) int {
	if it.Ilvl != nil {
		return *it.Ilvl
	}
	return 0
}

func itemQuality(it Item) int {
	if it.Quality != nil {
		return *it.Quality
	}
	return 0
}

func combinedName(it Item) string {
	return strings.TrimSpace(it.EnBaseType + " " + it.BaseType + " " + it.Name + " " + it.EnName)
}

func detectTier(it Item) (tier, tierTW string) {
	s := combinedName(it)
	low := strings.ToLower(s)
	if strings.Contains(low, "runemastered") || strings.Contains(s, "符煉") {
		return TierRunemastered, "符煉底材"
	}
	if strings.Contains(low, "runeforged") || strings.Contains(s, "符鍛") {
		return TierRuneforged, "符鍛底材"
	}
	ilvl := itemIlvl(it)
	if isJewelleryItem(it) && ilvl >= 81 {
		return TierEndgame, "高物等飾品"
	}
	if ilvl >= 82 {
		return TierEndgame, "高物等底材"
	}
	return TierStarter, "低階底材"
}

func isJewelleryItem(it Item) bool {
	cls := strings.ToLower(it.ItemClass + " " + it.TradeCategory + " " + combinedName(it))
	for _, kw := range []string{"項鍊", "amulet", "戒指", "ring", "腰帶", "belt", "護身符"} {
		if strings.Contains(cls, kw) {
			return true
		}
	}
	return strings.HasPrefix(strings.ToLower(it.TradeCategory), "accessory")
}

func isWeaponOrArmour(it Item) bool {
	cat := strings.ToLower(it.TradeCategory)
	if strings.HasPrefix(cat, "weapon") || strings.HasPrefix(cat, "armour") {
		return true
	}
	cls := strings.ToLower(it.ItemClass)
	for _, kw := range []string{
		"武器", "弓", "杖", "劍", "斧", "錘", "矛", "爪", "匕首", "法杖", "權杖", "十字弓", "長杖",
		"護甲", "頭盔", "胸甲", "手套", "靴子", "盾", "箭袋", "法器",
		"weapon", "armour", "helmet", "chest", "glove", "boot", "shield", "quiver", "bow", "sword",
	} {
		if strings.Contains(cls, kw) {
			return true
		}
	}
	return false
}

func isNonEquipment(it Item) bool {
	rarity := strings.ToLower(strings.TrimSpace(it.Rarity))
	if rarity == "currency" || rarity == "gem" {
		return true
	}
	cls := strings.ToLower(it.ItemClass + " " + it.TradeCategory)
	for _, kw := range []string{
		"currency", "通貨", "gem", "寶石", "waystone", "換界石",
		"tablet", "碑牌", "relic", "聖物", "flask", "藥劑", "charm", "護符",
		"omen", "預兆", "rune", "符文", "soul core", "靈魂核心", "catalyst", "催化劑",
		"jewel", "珠寶",
	} {
		if strings.Contains(cls, kw) {
			return true
		}
	}
	if it.WaystoneTier != nil || it.TabletUses != nil || it.GemLevel != nil {
		return true
	}
	return false
}

func isUniqueLike(it Item) bool {
	return strings.EqualFold(strings.TrimSpace(it.Rarity), "Unique")
}

func isRareLike(it Item) bool {
	return strings.EqualFold(strings.TrimSpace(it.Rarity), "Rare")
}

func isCraftingRarity(it Item) bool {
	r := strings.ToLower(strings.TrimSpace(it.Rarity))
	return r == "normal" || r == "magic"
}

func isBaseCandidate(it Item) bool {
	if isNonEquipment(it) || isUniqueLike(it) || isRareLike(it) {
		return false
	}
	if strings.TrimSpace(it.BaseType) == "" && strings.TrimSpace(it.EnBaseType) == "" {
		return false
	}
	return true
}

// GradeItem judges whether a parsed item is worth keeping as a crafting base.
func GradeItem(it Item) Grade {
	if !isBaseCandidate(it) {
		return Grade{Tier: TierNone, TierTW: "非底材"}
	}
	tier, tierTW := detectTier(it)
	g := Grade{Tier: tier, TierTW: tierTW}
	ilvl := itemIlvl(it)
	q := itemQuality(it)

	switch {
	case tier == TierRunemastered && ilvl >= 70:
		g.Keep = true
		g.Why = append(g.Why, "符煉底材，終局做裝會用。")
	case tier == TierRuneforged && ilvl >= 70:
		g.Keep = true
		g.Why = append(g.Why, "符鍛底材，終局做裝會用。")
	case isJewelleryItem(it) && ilvl >= 81:
		g.Keep = true
		g.Why = append(g.Why, "飾品物品等級夠高，能出高階詞綴。")
	case isWeaponOrArmour(it) && ilvl >= 82:
		g.Keep = true
		g.Why = append(g.Why, "武器／護甲物品等級夠高，能出高階詞綴。")
	case ilvl >= 82:
		g.Keep = true
		g.Why = append(g.Why, "物品等級夠高，留作做裝胚。")
	}

	if ilvl > 0 && g.Keep {
		g.Why = append(g.Why, "物品等級 "+itoa(ilvl)+"。")
	}
	if q >= 20 && g.Keep && isWeaponOrArmour(it) {
		g.Why = append(g.Why, "品質已滿 20%。")
	} else if q > 0 && q < 20 && g.Keep && isWeaponOrArmour(it) {
		g.Why = append(g.Why, "品質尚未打滿（目前 +"+itoa(q)+"%）。")
	}
	if it.Sockets >= 2 && g.Keep {
		g.Why = append(g.Why, "已有 "+itoa(it.Sockets)+" 個符文插槽。")
	}
	if it.Corrupted {
		g.Why = append(g.Why, "已汙染，品質與插槽無法再加工。")
	}
	if !g.Keep {
		if ilvl > 0 {
			g.Why = append(g.Why, "物品等級 "+itoa(ilvl)+"，不夠當終局胚子。")
		} else {
			g.Why = append(g.Why, "不是符鍛／符煉，也沒有足夠物品等級。")
		}
	}
	return g
}

func displayBaseTW(it Item) string {
	return resolveBaseTW(it.EnBaseType, firstNonEmpty(strings.TrimSpace(it.BaseType), strings.TrimSpace(it.Name)))
}

func displayBaseEN(it Item) string {
	return strings.TrimSpace(it.EnBaseType)
}
