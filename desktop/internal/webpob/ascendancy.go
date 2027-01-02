package webpob

import (
	"fmt"
	"strings"
)

type ascendancySpec struct {
	En      string
	ZhTw    string
	Class   string
	ClassTW string
	Aliases []string
}

// Official Traditional Chinese names follow poe2-i18n-zh-TW.json.
// Aliases include player/class-json variants so lookups still resolve.
var poe2Ascendancies = []ascendancySpec{
	{En: "Stormweaver", ZhTw: "風暴編織者", Class: "Sorceress", ClassTW: "女術者", Aliases: []string{"风暴编织者"}},
	{En: "Chronomancer", ZhTw: "時空幻術師", Class: "Sorceress", ClassTW: "女術者", Aliases: []string{"時空之術士", "塑时术师", "塑時術師"}},
	{En: "Disciple of Varashta", ZhTw: "瓦拉什塔門徒", Class: "Sorceress", ClassTW: "女術者", Aliases: []string{"瓦拉煞的门徒", "瓦拉煞的門徒"}},
	{En: "Invoker", ZhTw: "祈靈者", Class: "Monk", ClassTW: "僧侶", Aliases: []string{"祈求者"}},
	{En: "Acolyte of Chayula", ZhTw: "夏烏拉侍僧", Class: "Monk", ClassTW: "僧侶", Aliases: []string{"夏乌拉追随者", "夏烏拉追隨者"}},
	{En: "Martial Artist", ZhTw: "武聖", Class: "Monk", ClassTW: "僧侶", Aliases: []string{"武圣"}},
	{En: "Deadeye", ZhTw: "銳眼", Class: "Ranger", ClassTW: "遊俠", Aliases: []string{"锐眼"}},
	{En: "Pathfinder", ZhTw: "追獵者", Class: "Ranger", ClassTW: "遊俠", Aliases: []string{"追猎者"}},
	{En: "Titan", ZhTw: "泰坦", Class: "Warrior", ClassTW: "戰士", Aliases: []string{}},
	{En: "Warbringer", ZhTw: "戰爭使者", Class: "Warrior", ClassTW: "戰士", Aliases: []string{"战争使者"}},
	{En: "Smith of Kitava", ZhTw: "奇塔弗工匠", Class: "Warrior", ClassTW: "戰士", Aliases: []string{"奇塔弗匠师", "奇塔弗匠師"}},
	{En: "Witchhunter", ZhTw: "女巫獵人", Class: "Mercenary", ClassTW: "傭兵", Aliases: []string{"猎巫人", "獵巫人"}},
	{En: "Gemling Legionnaire", ZhTw: "古靈軍團", Class: "Mercenary", ClassTW: "傭兵", Aliases: []string{"寶石軍團兵", "宝石军团兵", "古灵军团", "古靈使徒鬥士", "古灵使徒斗士"}},
	{En: "Tactician", ZhTw: "智勇軍師", Class: "Mercenary", ClassTW: "傭兵", Aliases: []string{"戰術家", "战术家", "戰略家", "战略家"}},
	{En: "Infernalist", ZhTw: "獄火師", Class: "Witch", ClassTW: "女巫", Aliases: []string{"驱炎使", "驅炎使"}},
	{En: "Blood Mage", ZhTw: "血法師", Class: "Witch", ClassTW: "女巫", Aliases: []string{"命源法师", "命源法師"}},
	{En: "Lich", ZhTw: "巫妖", Class: "Witch", ClassTW: "女巫", Aliases: []string{}},
	{En: "Abyssal Lich", ZhTw: "深淵妖巫", Class: "Witch", ClassTW: "女巫", Aliases: []string{"深渊巫妖", "深淵巫妖"}},
	{En: "Amazon", ZhTw: "亞馬遜", Class: "Huntress", ClassTW: "女獵人", Aliases: []string{"亚马逊"}},
	{En: "Ritualist", ZhTw: "儀式行者", Class: "Huntress", ClassTW: "女獵人", Aliases: []string{"祭祀者", "仪祭师", "儀祭師"}},
	{En: "Spirit Walker", ZhTw: "魂靈行者", Class: "Huntress", ClassTW: "女獵人", Aliases: []string{"灵魂行者", "靈魂行者"}},
	{En: "Oracle", ZhTw: "天啟先知", Class: "Druid", ClassTW: "德魯伊", Aliases: []string{"神谕者", "神諭者"}},
	{En: "Shaman", ZhTw: "狂徒薩滿", Class: "Druid", ClassTW: "德魯伊", Aliases: []string{"萨满", "薩滿"}},
	{En: "Knight", ZhTw: "騎士", Class: "Duelist", ClassTW: "決鬥者", Aliases: []string{"骑士"}},
	{En: "Master at Arms", ZhTw: "武器大師", Class: "Duelist", ClassTW: "決鬥者", Aliases: []string{"武器大师"}},
	{En: "Assassin", ZhTw: "刺客", Class: "Shadow", ClassTW: "暗影刺客", Aliases: []string{}},
	{En: "Infiltrator", ZhTw: "潛入者", Class: "Shadow", ClassTW: "暗影刺客", Aliases: []string{"潜行者", "潛行者"}},
}

func lookupAscendancySpec(name string) (ascendancySpec, bool) {
	orig := strings.TrimSpace(tradify(name))
	if orig == "" {
		return ascendancySpec{}, false
	}
	raw := strings.ToLower(orig)
	// Some aliases are stored in simplified forms that tradify does not
	// convert (e.g. 宝石军团兵), so also match the unconverted name.
	trimmed := strings.TrimSpace(name)
	for _, spec := range poe2Ascendancies {
		if strings.EqualFold(orig, spec.En) || orig == spec.ZhTw || strings.EqualFold(raw, strings.ToLower(spec.En)) {
			return spec, true
		}
		for _, a := range spec.Aliases {
			if a == "" {
				continue
			}
			if orig == a || trimmed == a || strings.EqualFold(raw, strings.ToLower(a)) {
				return spec, true
			}
		}
	}
	return ascendancySpec{}, false
}

func classOwningAscendancy(ascend string) (string, string) {
	spec, ok := lookupAscendancySpec(ascend)
	if !ok {
		return "", ""
	}
	return spec.Class, spec.ClassTW
}

func ascendancyBelongsToClass(ascend, class string) bool {
	owner, _ := classOwningAscendancy(ascend)
	if owner == "" || strings.TrimSpace(class) == "" {
		return false
	}
	return strings.EqualFold(owner, strings.TrimSpace(class))
}

func ascendanciesForClass(class string) []ascendancySpec {
	class = strings.TrimSpace(class)
	if class == "" {
		return nil
	}
	var out []ascendancySpec
	for _, spec := range poe2Ascendancies {
		if strings.EqualFold(spec.Class, class) {
			out = append(out, spec)
		}
	}
	return out
}

func validAscendancyRows(class string) []map[string]any {
	specs := ascendanciesForClass(class)
	out := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		out = append(out, map[string]any{"en": spec.En, "zhTw": spec.ZhTw})
	}
	return out
}

func formatValidAscendanciesHint(class string) string {
	specs := ascendanciesForClass(class)
	if len(specs) == 0 {
		return "請改用該職業的真實昇華名稱。"
	}
	parts := make([]string, 0, len(specs))
	for _, spec := range specs {
		label := spec.En + "（" + spec.ZhTw
		extra := extraAliasHint(spec)
		if extra != "" {
			label += "／" + extra
		}
		label += "）"
		parts = append(parts, label)
	}
	classTW := specs[0].ClassTW
	if classTW == "" {
		classTW = class
	}
	return classTW + "的真實昇華：" + strings.Join(parts, "、") + "。"
}

func extraAliasHint(spec ascendancySpec) string {
	switch spec.En {
	case "Gemling Legionnaire":
		return "寶石軍團兵"
	case "Tactician":
		return "戰術家"
	default:
		return ""
	}
}

func unknownAscendancyFail(class, query string) map[string]any {
	out := map[string]any{
		"ok":     false,
		"error":  "unknown ascendancy",
		"reason": "unknownAscendancy",
		"query":  query,
		"kind":   "ascendancy",
		"hint":   fmt.Sprintf("%q 不是這個職業的真實昇華。%sGrenadier 這類名字是普通天賦 notable，不是昇華。請改用 validAscendancies，不要再查同一個假昇華。", query, formatValidAscendanciesHint(class)),
	}
	if rows := validAscendancyRows(class); len(rows) > 0 {
		out["validAscendancies"] = rows
		out["class"] = class
	}
	return out
}

func isAscendancyDescKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "ascendancy", "ascend":
		return true
	default:
		return false
	}
}
