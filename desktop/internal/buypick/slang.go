package buypick

import "strings"

// Aliases are the player slang / abbreviation list from extension/features_v130.js.
// Do not add a second dictionary; keep this in lockstep with that file.
var slangAliases = []struct {
	Aliases []string
	EN      []string
}{
	{[]string{"火抗", "火焰抗", "火抗性", "fr", "fire res"}, []string{"#% to Fire Resistance"}},
	{[]string{"冰抗", "冰冷抗", "冰抗性", "cold res"}, []string{"#% to Cold Resistance"}},
	{[]string{"电抗", "電抗", "雷抗", "闪电抗", "閃電抗", "雷抗性", "light res"}, []string{"#% to Lightning Resistance"}},
	{[]string{"混抗", "混沌抗", "混抗性", "chaos res"}, []string{"#% to Chaos Resistance"}},
	{[]string{"三抗", "全抗", "元素抗", "元素抗性", "all res", "ele res"}, []string{"#% to all Elemental Resistances", "#% to Fire Resistance", "#% to Cold Resistance", "#% to Lightning Resistance"}},
	{[]string{"最大火抗", "火抗上限"}, []string{"#% to Maximum Fire Resistance"}},
	{[]string{"最大冰抗", "冰抗上限"}, []string{"#% to Maximum Cold Resistance"}},
	{[]string{"最大电抗", "最大電抗", "最大雷抗", "雷抗上限"}, []string{"#% to Maximum Lightning Resistance"}},
	{[]string{"暴伤", "暴傷", "爆伤", "爆傷", "暴击伤害", "暴擊傷害", "crit multi"}, []string{"#% increased Critical Damage Bonus", "#% to Critical Damage Bonus"}},
	{[]string{"暴率", "暴击率", "暴擊率", "crit chance"}, []string{"#% increased Critical Hit Chance"}},
	{[]string{"移速", "跑速", "移动速度", "移動速度"}, []string{"#% increased Movement Speed"}},
	{[]string{"精魂", "spirit"}, []string{"# to Spirit"}},
	{[]string{"攻速", "攻击速度", "攻擊速度"}, []string{"#% increased Attack Speed"}},
	{[]string{"施速", "施法速度", "施放速度", "cast speed"}, []string{"#% increased Cast Speed"}},
	{[]string{"血量", "生命", "最大生命", "life"}, []string{"# to maximum Life"}},
	{[]string{"百分比生命", "生命%"}, []string{"#% increased maximum Life"}},
	{[]string{"魔力", "最大魔力", "蓝量", "藍量", "mana"}, []string{"# to maximum Mana"}},
	{[]string{"护盾", "護盾", "es", "能量护盾", "能量護盾"}, []string{"# to maximum Energy Shield", "#% increased Energy Shield"}},
	{[]string{"护甲", "護甲"}, []string{"#% increased Armour"}},
	{[]string{"闪避", "閃避", "闪避值", "閃避值"}, []string{"#% increased Evasion Rating"}},
	{[]string{"点伤", "點傷", "附加伤害", "附加傷害", "added damage"}, []string{"Adds # to # Physical Damage", "Adds # to # Fire Damage", "Adds # to # Cold Damage", "Adds # to # Lightning Damage"}},
	{[]string{"物理点伤", "物理點傷", "物点", "物點"}, []string{"Adds # to # Physical Damage"}},
	{[]string{"火点", "火點", "火焰点伤", "火焰點傷"}, []string{"Adds # to # Fire Damage"}},
	{[]string{"冰点", "冰點", "冰冷点伤", "冰冷點傷"}, []string{"Adds # to # Cold Damage"}},
	{[]string{"电点", "電點", "雷点", "雷點", "闪电点伤", "閃電點傷"}, []string{"Adds # to # Lightning Damage"}},
	{[]string{"物理伤", "物理傷", "大伤", "大傷", "物理伤害", "物理傷害"}, []string{"#% increased Physical Damage"}},
	{[]string{"法伤", "法傷", "法术伤害", "法術傷害"}, []string{"#% increased Spell Damage"}},
	{[]string{"稀有度", "iir", "物品稀有度"}, []string{"#% increased Rarity of Items found"}},
	{[]string{"技能等级", "技能等級", "+技能", "全技能"}, []string{"# to Level of all Skills"}},
	{[]string{"法术等级", "法術等級", "法术技能等级", "法術技能等級"}, []string{"# to Level of all Spell Skills"}},
	{[]string{"召唤等级", "召喚等級", "召唤物等级", "召喚物技能等級"}, []string{"# to Level of all Minion Skills"}},
	{[]string{"近战等级", "近戰等級", "近战技能等级", "近戰技能等級"}, []string{"# to Level of all Melee Skills"}},
	{[]string{"投射物等级", "投射物等級", "投射物技能等級"}, []string{"# to Level of all Projectile Skills"}},
	{[]string{"力量", "str"}, []string{"# to Strength"}},
	{[]string{"敏捷", "dex"}, []string{"# to Dexterity"}},
	{[]string{"智慧", "智力"}, []string{"# to Intelligence"}},
	{[]string{"全属性", "全屬性", "全能力值", "all attr"}, []string{"# to all Attributes"}},
	{[]string{"命中", "命中值"}, []string{"# to Accuracy Rating", "#% increased Accuracy Rating"}},
	{[]string{"格挡", "格擋", "格挡率", "格擋率"}, []string{"#% to Block chance"}},
	{[]string{"范围效果", "範圍效果", "aoe"}, []string{"#% increased Area of Effect"}},
	{[]string{"冷却回复", "冷卻恢復", "冷却恢复", "cdr"}, []string{"#% increased Cooldown Recovery Rate"}},
	{[]string{"技能持续时间", "技能持續時間", "技能效果持续时间", "技能效果持續時間"}, []string{"#% increased Skill Effect Duration"}},
	{[]string{"生命回复", "生命回復", "回血"}, []string{"# Life Regeneration per second", "#% increased Life Regeneration rate"}},
	{[]string{"魔力回复", "魔力回復", "回魔"}, []string{"#% increased Mana Regeneration Rate"}},
	{[]string{"照亮范围", "照亮範圍"}, []string{"#% increased Light Radius"}},
}

func slangTargets(alias string) []string {
	k := foldAlias(alias)
	if k == "" {
		return nil
	}
	for _, row := range slangAliases {
		for _, a := range row.Aliases {
			if foldAlias(a) == k {
				return append([]string{}, row.EN...)
			}
		}
	}
	return nil
}

func foldAlias(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
