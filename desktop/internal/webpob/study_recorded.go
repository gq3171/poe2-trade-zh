package webpob

import "strings"

// Recorded public-page observations from 2026-12-30. Used only after a live
// poe.ninja fetch is blocked. Not a PoB code, not importable, not a live fetch.
const recordedStudyCaptured = "2026-12-30"

func recordedStudyForDirection(class, ascend, skill, playstyle, direction string) []map[string]any {
	if !recordedStudyRelevant(class, ascend, skill, playstyle, direction) {
		return nil
	}
	return recordedWitchhunterObservations()
}

func recordedStudyRelevant(class, ascend, skill, playstyle, direction string) bool {
	blob := strings.ToLower(strings.Join([]string{class, ascend, skill, playstyle, direction}, "\n"))
	for _, k := range []string{
		"witchhunter", "witch hunter", "女巫獵人", "女巫猎人",
		"mercenary", "佣兵", "傭兵",
	} {
		if k != "" && strings.Contains(blob, k) {
			return true
		}
	}
	for _, name := range recordedStudySkillNames() {
		if skill != "" && studyNameMatch(skill, name) {
			return true
		}
		low := strings.ToLower(name)
		if playstyle != "" && strings.Contains(strings.ToLower(playstyle), low) {
			return true
		}
		if direction != "" && strings.Contains(blob, low) {
			return true
		}
		if g := LookupGem(skill); g != nil && studyNameMatch(g.En, name) {
			return true
		}
	}
	return false
}

func recordedStudySkillNames() []string {
	return []string{
		"Explosive Grenade", "Rapid Shot", "Crossbow Shot", "Oil Grenade",
		"Incendiary Shot", "Tornado", "Fragmentation Rounds", "Permafrost Bolts",
		"Cyclone", "Sword Slash", "Sandblast", "Gladiator's Prowess",
		"Blade Conduit", "Parry", "Herald of Ice",
		"爆炸擲彈", "燃油擲彈", "碎裂彈", "永凍彈", "旋風斬",
	}
}

func recordedWitchhunterObservations() []map[string]any {
	return []map[string]any{
		{
			"character":  "Zensaki_CoW",
			"account":    "overkiller14792#6885",
			"level":      99,
			"class":      "Mercenary",
			"ascendancy": "Witchhunter",
			"league":     "Conquerors of Wraeclast",
			"url":        "https://poe.ninja/poe2/builds/conquerorsofwraeclast/character/overkiller14792-6885/Zensaki_CoW",
			"captured":   recordedStudyCaptured,
			"source":     "cached poe.ninja observation from " + recordedStudyCaptured,
			"coreSkill":  "Explosive Grenade",
			"supportLinks": []string{
				"Elemental Armament II", "Fire Attunement", "Rageforged II", "Enraged I", "Efficiency II",
			},
			"otherSkills": []string{"Rapid Shot", "Crossbow Shot", "Oil Grenade", "Incendiary Shot", "Tornado"},
			"mainSkills": []map[string]any{
				{"skill": "Explosive Grenade", "panelDps": 417000.0, "speed": 0.2, "radiusM": 2.7},
				{"skill": "Rapid Shot", "panelDps": 360000.0, "speed": 12.0},
				{"skill": "Crossbow Shot", "panelDps": 199000.0},
				{"skill": "Oil Grenade", "panelDps": 32000.0},
				{"skill": "Incendiary Shot", "panelDps": 27000.0},
				{"skill": "Tornado"},
			},
			"oilGrenadeSupports": []string{"Nova Projectiles I", "Enraged II", "Multiple Projectiles II"},
			"panelLife":          1759.0,
			"panelEvasion":       48356.0,
			"deflect":            95.0,
			"resists":            "77/75/75/13",
			"panelEHP":           298000.0,
			"ascendancyNodes": []string{
				"Ceremonial Ablution", "Obsessive Rituals (Sorcery Ward)", "Pitiless Killer", "Zealous Inquisition",
			},
			"why":       "Explosive Grenade 是範圍爆發；Oil Grenade 與 Incendiary Shot 協助點燃／清圖；Zealous Inquisition 在擊殺時追加爆炸。擲彈顯示 0.2/s 且 DPS 417k，低頻率本身不是壞掉的配裝。",
			"amplifies": []string{"Elemental Armament II", "Fire Attunement", "Rageforged II", "Enraged I", "Efficiency II"},
			"hurts":     []string{"Nova Projectiles I（掛在 Oil Grenade：可能加冷卻／少傷害，不要當成主技能必掛）"},
			"notes":     "擲彈低顯示頻率加上數十萬 DPS 是正常的。真正壞掉的案例是 18 DPS 配 0.13/s。不要複製這個角色，理解機制後自己組新 BD。",
		},
		{
			"character":  "Botiaraaaa",
			"account":    "Botiaraaaa#0415",
			"level":      99,
			"class":      "Mercenary",
			"ascendancy": "Witchhunter",
			"league":     "Conquerors of Wraeclast",
			"url":        "https://poe.ninja/poe2/builds/conquerorsofwraeclast/character/Botiaraaaa-0415/Botiaraaaa",
			"captured":   recordedStudyCaptured,
			"source":     "cached poe.ninja observation from " + recordedStudyCaptured,
			"coreSkill":  "Permafrost Bolts",
			"supportLinks": []string{
				"Ice Bite II", "Elemental Armament II", "Cold Attunement", "Freeze", "Ricochet II",
			},
			"otherSkills": []string{"Fragmentation Rounds", "Herald of Ice", "Ice Fragments"},
			"mainSkills": []map[string]any{
				{"skill": "Fragmentation Rounds", "panelDps": 12000.0},
				{"skill": "Permafrost Bolts", "panelDps": 6600.0},
			},
			"fragmentationSupports": []string{
				"Elemental Armament II", "Concentrated Area", "Elemental Focus", "Deliberation", "Rageforged II",
			},
			"panelDpsNote": "頁面上的 DPS 是快照，可能偏低。",
			"why":          "先用 Permafrost Bolts 凍結，再用 Fragmentation Rounds 消耗凍結打爆炸。這是連擊，不是把傷害堆在單一技能上。",
			"amplifies":    []string{"Ice Bite II", "Cold Attunement", "Freeze", "Ricochet II", "Elemental Armament II"},
			"hurts":        []string{"Concentrated Area（縮小範圍，掛在 Fragmentation Rounds；清圖時要想清楚）"},
			"notes":        "凍結→碎裂是兩段機制。不要只抄一個技能的輔助連繫。不要複製這個角色。",
		},
		{
			"character":    "GuoBaoQing",
			"account":      "AEgliid#0254",
			"level":        100,
			"class":        "Mercenary",
			"ascendancy":   "Witchhunter",
			"league":       "Conquerors of Wraeclast",
			"url":          "https://poe.ninja/poe2/builds/conquerorsofwraeclast/character/AEgliid-0254/GuoBaoQing",
			"captured":     recordedStudyCaptured,
			"source":       "cached poe.ninja observation from " + recordedStudyCaptured,
			"coreSkill":    "Cyclone",
			"supportLinks": []string{},
			"otherSkills": []string{
				"Sword Slash", "Sandblast", "Gladiator's Prowess", "Blade Conduit", "Parry",
			},
			"mainSkills": []map[string]any{
				{"skill": "Cyclone", "panelDps": 301000.0, "speed": 5.2},
			},
			"keystones":   []string{"Iron Reflexes"},
			"panelArmour": 13731.0,
			"chaosRes":    60.0,
			"panelEHP":    32000.0,
			"why":         "這不是弩。Witchhunter 可以近戰雙持＋招架；Iron Reflexes 把閃避轉成護甲。Cyclone 301k／5.2/s。",
			"amplifies":   []string{"Parry", "Iron Reflexes", "Gladiator's Prowess"},
			"hurts":       []string{},
			"notes":       "同一個昇華可以完全不是十字弓。不要假設佣兵／女巫獵人只能做擲彈弩。不要複製這個角色。",
		},
	}
}

func recordedStudyAnalysis() map[string]any {
	return map[string]any{
		"captured": recordedStudyCaptured,
		"source":   "cached poe.ninja observations from " + recordedStudyCaptured,
		"why":      "三個公開頁觀察說明同一昇華可以走完全不同的機制：擲彈範圍爆發、凍結後碎裂連擊、近戰旋風斬＋招架。研究是為了理解這些互動，不是為了複製其中一套。",
		"supportsHelp": []string{
			"Elemental Armament II、Fire Attunement、Rageforged II、Enraged I、Efficiency II 放大 Explosive Grenade 的元素／怒氣／消耗。",
			"Ice Bite II、Cold Attunement、Freeze、Ricochet II 服務 Permafrost Bolts 的凍結。",
			"Parry 與 Iron Reflexes 服務 GuoBaoQing 的近戰層。",
		},
		"supportsHurt": []string{
			"Nova Projectiles 會加冷卻／少傷害，不要當成主技能必掛。",
			"Concentrated Area 縮小範圍，清圖時通常傷害機制。",
			"真正壞掉的頻率是 0.13/s 配兩位數 DPS，不是擲彈 0.2/s 配數十萬 DPS。",
		},
		"differences": "Zensaki_CoW：Explosive Grenade 範圍爆發（417k／0.2/s）＋ Oil Grenade／Incendiary Shot 點燃清圖＋ Zealous Inquisition 擊殺爆炸。Botiaraaaa：Permafrost Bolts 凍結，Fragmentation Rounds 消耗凍結，是連擊不是單技能疊傷；頁面 DPS 可能偏低。GuoBaoQing：Cyclone 301k／5.2/s，近戰雙持＋招架＋鋼鐵反射，不是十字弓。",
		"instruction": "這些是 " + recordedStudyCaptured + " 的公開頁觀察，不是即時抓取，沒有 PoB 碼或 XML。不要 import、不要複製這些角色。理解機制後請自己組一套新 BD，用 webpob_read_description 與 webpob_calc 核對攻速／冷卻／DPS。",
	}
}
