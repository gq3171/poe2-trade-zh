package webpob

import (
	"fmt"
	"math"
	"strings"
)

// PoE2 1.0 Boss & Content Tier Reference Benchmarks.
//
// Every numeric value in this file comes from verified primary sources:
//  1. Embedded WebPoB PoE2 calc engine (desktop/web/webpob/app/assets/calc.worker-BpdNiCSu.js,
//     index-CEAQjb0w.js, BuildCompare-DaFUOvWu.js, poe2-constants.json — PoE2 1.0.1.1.2 / ggg-cdn:1.0.1.1.2):
//     - 14 PoE2 boss skill hit presets (LD array)
//     - PoE2 ruleset constants: armourFormulaFactor=10, defaultMaxResist=75, maxBlockChance=50,
//       defaultEnemyEleResist=50, Chaos deals 2x damage to Energy Shield
//     - Default Pinnacle Boss enemy stats: enemyLevel=84, enemyEleResist=50%, enemyChaosResist=0%,
//       enemyArmour=8063, enemyEvasion=1175, CurseEffectOnSelf=-50% MORE, ExposureEffectOnSelf=-50% MORE,
//       Unique Boss PoiseThreshold=+500% MORE, Pinnacle Boss PoiseThreshold=+838% MORE,
//       Uber Pinnacle Boss DamageTaken=-70% MORE
//     - 100-level monster poise/ailment threshold baseline table (j3[0..99])
//  2. Official Traditional Chinese PoE2 database (poe2db.tw/tw/):
//     - 灰燼仲裁者 (The Arbiter of Ash): https://poe2db.tw/tw/The_Arbiter_of_Ash
//     - 神聖仲裁者 (Arbiter of Divinity): https://poe2db.tw/tw/Arbiter_of_Divinity
//     - 萬眾歸一．烈許 (Xesht, We That Are One): https://poe2db.tw/tw/Xesht%2C_We_That_Are_One
//     - 墮落起源．奧爾羅斯 (Olroth, Origin of the Fall): https://poe2db.tw/tw/Olroth%2C_Origin_of_the_Fall
//     - 迷霧之王 (The King in the Mists): https://poe2db.tw/tw/The_King_in_the_Mists
//     - 時空之靈．澤洛克 (Zarokh, the Temporal): https://poe2db.tw/tw/Zarokh%2C_the_Temporal
//     - 天譴啟示．科賽斯 (Kosis, The Revelation): https://poe2db.tw/tw/Kosis%2C_The_Revelation
//  3. PoE2 Wiki & PoE2 1.0 progression tables:
//     - Monster level & Waystone tiers (T1=Lv.65 .. T15=Lv.79, T16=Lv.80, +2 via Irradiated/Corruption):
//       https://www.poe2wiki.net/wiki/Monster_level
//     - Campaign Acts 1-6 area levels, elemental resistance penalties (0% to -50%, Maps -60%), and
//       monster damage scaling (Act 2 = 1x .. T16 = 11.1x):
//       https://allthings.how/path-of-exile-2-resistance-penalty/
//       https://allthings.how/path-of-exile-2-difficulty-levels/
//     - Pinnacle Boss difficulty scaling 0-4 (T0=5 respawns .. T4=1 respawn, cap at 4):
//       https://www.poe2wiki.net/wiki/The_Arbiter_of_Ash
//       https://www.poe2wiki.net/wiki/Xesht,_We_That_Are_One
//       https://pathofexile2guide.com/pinnacle-bosses/
//
// Design rule: Read-only objective reference data and factual build comparison ONLY.
// Never use these benchmarks as host hard-gating, fixed numeric rejection floors, or keyword rules.

const (
	poe2ArmourFormulaFactor     = 10.0 // WebPoB calc.worker KD.armourFormulaFactor (PoE2)
	poe2MaxPhysReduction        = 0.90 // PoE2 physical damage reduction cap
	poe2DefaultPinnacleLevel    = 84   // WebPoB index.js default enemyLevel for PoE2 Pinnacle
	poe2DefaultPinnacleEleRes   = 50   // WebPoB calc.worker KD.defaultEnemyEleResist
	poe2DefaultPinnacleChaosRes = 0    // WebPoB index.js default enemyChaosResist for PoE2
	poe2DefaultPinnacleArmour   = 8063 // WebPoB index.js default enemyArmour for PoE2
	poe2DefaultPinnacleEvasion  = 1175 // WebPoB index.js default enemyEvasion for PoE2
	poe2UberDamageTakenMult     = 0.30 // WebPoB BuildCompare.js Uber Pinnacle Boss: -70% MORE DamageTaken
)

// poe2MonsterPoiseBaseline is WebPoB calc.worker's exact 100-level PoE2 monster
// base poise/ailment threshold table (j3[0..99], 1-indexed by monster level).
// Source: desktop/web/webpob/app/assets/calc.worker-BpdNiCSu.js (j3).
var poe2MonsterPoiseBaseline = [100]int{
	30, 40, 48, 57, 67, 79, 93, 106, 122, 142,
	165, 192, 220, 254, 290, 344, 390, 437, 488, 542,
	599, 659, 724, 791, 862, 937, 1015, 1097, 1183, 1273,
	1367, 1464, 1567, 1660, 1758, 1864, 1976, 2093, 2219, 2352,
	2494, 2644, 2804, 2971, 3150, 3369, 3598, 3846, 4109, 4387,
	4685, 5002, 5338, 5697, 6078, 6485, 6915, 7377, 7866, 8386,
	8940, 9528, 10153, 10819, 26703, 28651, 30662, 32890, 35192, 53405,
	57263, 61392, 65810, 70537, 106973, 114630, 122820, 131580, 140949, 213635,
	225270, 236905, 248540, 260175, 271810, 283445, 295080, 306715, 318350, 329985,
	341620, 353255, 364890, 376525, 388160, 399795, 411430, 423065, 434700, 446335,
}

// BossHitPreset is a verified PoE2 boss skill hit profile from WebPoB's embedded
// calc.worker, normalized to official Traditional Chinese names from poe2db.tw/tw/.
type BossHitPreset struct {
	ID              string  `json:"id"`
	BossNameTw      string  `json:"bossNameTw"`
	BossNameEn      string  `json:"bossNameEn"`
	SkillNameTw     string  `json:"skillNameTw"`
	EnemyLevel      int     `json:"enemyLevel"`
	EnemyIsBoss     string  `json:"enemyIsBoss"`
	IsUber          bool    `json:"isUber,omitempty"`
	DamageType      string  `json:"damageType"`
	Physical        float64 `json:"physical,omitempty"`
	Fire            float64 `json:"fire,omitempty"`
	Cold            float64 `json:"cold,omitempty"`
	Lightning       float64 `json:"lightning,omitempty"`
	Chaos           float64 `json:"chaos,omitempty"`
	CannotBeEvaded  bool    `json:"cannotBeEvaded,omitempty"`
	CannotBeBlocked bool    `json:"cannotBeBlocked,omitempty"`
	SummaryTw       string  `json:"summaryTw"`
	Source          string  `json:"source"`
}

// PinnacleBossProfile holds verified PoE2 1.0 Pinnacle Boss metadata from poe2db.tw/tw/
// and poe2wiki.net. BaseLife is explicitly the unbuffed datamined base life at BaseLevel
// before map/difficulty multipliers (T0-T4 / Uber).
type PinnacleBossProfile struct {
	NameTw        string   `json:"nameTw"`
	NameEn        string   `json:"nameEn"`
	AreaTw        string   `json:"areaTw"`
	ContentTw     string   `json:"contentTw"`
	RegularLevel  int      `json:"regularLevel"`
	UberLevel     int      `json:"uberLevel,omitempty"`
	BaseLevel     int      `json:"baseLevel,omitempty"`
	BaseLife      int      `json:"baseLife,omitempty"`
	BaseES        int      `json:"baseES,omitempty"`
	BaseLifeNote  string   `json:"baseLifeNote,omitempty"`
	LifeMultPct   int      `json:"lifeMultPct,omitempty"`
	DamageMultPct int      `json:"damageMultPct,omitempty"`
	KeyDamageTw   string   `json:"keyDamageTw"`
	PresetIDs     []string `json:"presetIds,omitempty"`
	Source        string   `json:"source"`
}

// BossTier represents one objective PoE2 1.0 progression tier from Campaign Acts 1-6
// through Atlas Waystones T1-T16 and Pinnacle Bosses T0-T4.
type BossTier struct {
	ID                string   `json:"id"`
	Category          string   `json:"category"` // "campaign" | "atlas" | "pinnacle"
	NameTw            string   `json:"nameTw"`
	CharLevelMin      int      `json:"charLevelMin"`
	CharLevelMax      int      `json:"charLevelMax"`
	AreaLevelMin      int      `json:"areaLevelMin"`
	AreaLevelMax      int      `json:"areaLevelMax"`
	ResistPenalty     int      `json:"resistPenalty"`
	MonsterDamageNote string   `json:"monsterDamageNote"`
	PoiseBaselineMin  int      `json:"poiseBaselineMin"`
	PoiseBaselineMax  int      `json:"poiseBaselineMax"`
	Respawns          string   `json:"respawns,omitempty"`
	DamageTakenNote   string   `json:"damageTakenNote,omitempty"`
	PresetIDs         []string `json:"presetIds,omitempty"`
	SummaryTw         string   `json:"summaryTw"`
	Source            string   `json:"source"`
}

// BossHitCheck is the objective post-mitigation survival evaluation of one build
// against a single verified BossHitPreset using PoE2's exact mitigation math.
type BossHitCheck struct {
	PresetID        string  `json:"presetId"`
	BossNameTw      string  `json:"bossNameTw"`
	SkillNameTw     string  `json:"skillNameTw"`
	EnemyLevel      int     `json:"enemyLevel"`
	IsUber          bool    `json:"isUber,omitempty"`
	RawTotalDamage  float64 `json:"rawTotalDamage"`
	DamageTaken     float64 `json:"damageTaken"`
	EffectivePool   float64 `json:"effectivePool"`
	PoolPct         float64 `json:"poolPct"`
	CanSurvive      bool    `json:"canSurvive"`
	CannotBeEvaded  bool    `json:"cannotBeEvaded,omitempty"`
	CannotBeBlocked bool    `json:"cannotBeBlocked,omitempty"`
	NoteTw          string  `json:"noteTw,omitempty"`
}

// BossTierEvaluation is the objective factual comparison attached to webpob_apply,
// webpob_calc, webpob_audit_build, webpob_read_build, and webpob_boss_benchmarks.
type BossTierEvaluation struct {
	CharacterLevel  int            `json:"characterLevel"`
	TierID          string         `json:"tierId"`
	TierNameTw      string         `json:"tierNameTw"`
	Category        string         `json:"category"`
	AreaLevelRange  string         `json:"areaLevelRange"`
	ResistPenalty   int            `json:"resistPenalty"`
	WebPoBEnemyNote string         `json:"webpobEnemyNote"`
	CalcAvailable   bool           `json:"calcAvailable"`
	HitChecks       []BossHitCheck `json:"hitChecks,omitempty"`
	OneShotRisks    []string       `json:"oneShotRisks,omitempty"`
	OffenseRefTw    string         `json:"offenseRefTw,omitempty"`
	SurvivalSummary string         `json:"survivalSummary,omitempty"`
	SurvivalGaps    []string       `json:"survivalGaps,omitempty"`
	Sources         []string       `json:"sources"`
}

const webpobCalcSource = "WebPoB embedded calc.worker (PoE2 1.0.1.1.2 / ggg-cdn:1.0.1.1.2)"

// poe2BossHitPresets holds all 14 verified PoE2 boss skill presets from WebPoB's
// embedded calc.worker, using official Traditional Chinese boss names from poe2db.tw/tw/.
var poe2BossHitPresets = []BossHitPreset{
	{
		ID: "poe2_t15_rare_slam", BossNameTw: "T15 異界稀有／地圖頭目", BossNameEn: "T15 Rare / Map Boss",
		SkillNameTw: "T15 地圖重擊", EnemyLevel: 79, EnemyIsBoss: "Guardian", DamageType: "Melee",
		Physical: 3200, SummaryTw: "T15 異界地圖稀有怪與地圖頭目近戰物理重擊（平均 3,200 物理）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_pinnacle_slam", BossNameTw: "巔峰頭目（通用基準）", BossNameEn: "Pinnacle Boss",
		SkillNameTw: "巔峰頭目物理重擊", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Melee",
		Physical: 6500, CannotBeEvaded: true, SummaryTw: "巔峰物理重擊（6,500 物理，必中無法閃避）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_pinnacle_ele_nova", BossNameTw: "巔峰頭目（通用基準）", BossNameEn: "Pinnacle Boss",
		SkillNameTw: "巔峰頭目三元素新星", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Spell",
		Fire: 4500, Cold: 4500, Lightning: 4500, SummaryTw: "三元素範圍新星法術（火／冰／電各 4,500）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_pinnacle_chaos_blast", BossNameTw: "巔峰頭目（通用基準）", BossNameEn: "Pinnacle Boss",
		SkillNameTw: "巔峰頭目混沌爆破", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Spell",
		Chaos: 3800, SummaryTw: "純混沌法術擊中（3,800 混沌，PoE2 中對能量護盾造成雙倍傷害）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_arbiter_flame_corridor", BossNameTw: "灰燼仲裁者", BossNameEn: "The Arbiter of Ash",
		SkillNameTw: "烈焰迴廊轟擊", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Spell",
		Fire: 8200, CannotBeBlocked: true, SummaryTw: "無法格擋迴廊火焰轟擊（8,200 火焰）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_uber_arbiter_flame_corridor", BossNameTw: "灰燼仲裁者（終極 T4）", BossNameEn: "Uber Arbiter of Ash",
		SkillNameTw: "終極烈焰迴廊轟擊", EnemyLevel: 84, EnemyIsBoss: "Pinnacle", IsUber: true, DamageType: "Spell",
		Fire: 13200, CannotBeBlocked: true, SummaryTw: "最高難度無法格擋迴廊火焰轟擊（13,200 火焰）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_arbiter_falling_sword", BossNameTw: "灰燼仲裁者", BossNameEn: "The Arbiter of Ash",
		SkillNameTw: "天墜巨劍", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Melee",
		Physical: 4800, Fire: 4800, CannotBeEvaded: true, SummaryTw: "物理與火焰對半天墜重擊（4,800 物理 + 4,800 火焰，無法閃避）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_arbiter_orb_barrage", BossNameTw: "灰燼仲裁者", BossNameEn: "The Arbiter of Ash",
		SkillNameTw: "熾焰彈幕", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "SpellProjectile",
		Fire: 3100, SummaryTw: "法術投射物火焰彈幕（單發 3,100 火焰）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_xesht_hand_slam", BossNameTw: "萬眾歸一．烈許", BossNameEn: "Xesht, We That Are One",
		SkillNameTw: "巨掌拍擊", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Melee",
		Physical: 5600, Chaos: 1800, CannotBeEvaded: true, SummaryTw: "物理與混沌混合重擊（5,600 物理 + 1,800 混沌，無法閃避）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_uber_xesht_hand_slam", BossNameTw: "萬眾歸一．烈許（終極 T4）", BossNameEn: "Uber Xesht, We That Are One",
		SkillNameTw: "終極巨掌拍擊", EnemyLevel: 84, EnemyIsBoss: "Pinnacle", IsUber: true, DamageType: "Melee",
		Physical: 8800, Chaos: 2900, CannotBeEvaded: true, SummaryTw: "最高難度物理與混沌重擊（8,800 物理 + 2,900 混沌，無法閃避）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_xesht_breach_bolts", BossNameTw: "萬眾歸一．烈許", BossNameEn: "Xesht, We That Are One",
		SkillNameTw: "裂痕飛彈連射", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Projectile",
		Physical: 1600, Lightning: 1600, SummaryTw: "物理與閃電投射物連射（1,600 物理 + 1,600 閃電）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_zarokh_temporal_burst", BossNameTw: "時空之靈．澤洛克", BossNameEn: "Zarokh, the Temporal",
		SkillNameTw: "時空震爆", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Spell",
		Cold: 3200, Lightning: 5400, SummaryTw: "冰冷與閃電法術震爆（3,200 冰冷 + 5,400 閃電）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_olroth_runic_cleave", BossNameTw: "墮落起源．奧爾羅斯", BossNameEn: "Olroth, Origin of the Fall",
		SkillNameTw: "符文順劈", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Melee",
		Physical: 4400, Cold: 4400, SummaryTw: "物理與冰冷近戰順劈（4,400 物理 + 4,400 冰冷）", Source: webpobCalcSource,
	},
	{
		ID: "poe2_king_mist_ritual_curse", BossNameTw: "迷霧之王", BossNameEn: "The King in the Mists",
		SkillNameTw: "祭壇暗影脈衝", EnemyLevel: 82, EnemyIsBoss: "Pinnacle", DamageType: "Spell",
		Physical: 1400, Chaos: 3400, SummaryTw: "物理與混沌法術脈衝（1,400 物理 + 3,400 混沌）", Source: webpobCalcSource,
	},
}

// poe2PinnacleBosses lists verified PoE2 1.0 Pinnacle Bosses with official Traditional Chinese
// names from poe2db.tw/tw/ and unbuffed datamined base stats where published.
var poe2PinnacleBosses = []PinnacleBossProfile{
	{
		NameTw: "灰燼仲裁者", NameEn: "The Arbiter of Ash", AreaTw: "燃燒豐碑", ContentTw: "先驅要塞／危機碎片",
		RegularLevel: 82, UberLevel: 84, BaseLevel: 74, BaseLife: 147381,
		BaseLifeNote: "poe2db.tw 任務版 Lv.74 未含地圖／難度加成的基礎生命；一般版 Lv.82 與難度 T0–T4 會大幅倍率放大",
		LifeMultPct:  990, DamageMultPct: 450, KeyDamageTw: "物理、高額火焰（含無法格擋／無法閃避重擊）",
		PresetIDs: []string{"poe2_arbiter_flame_corridor", "poe2_arbiter_falling_sword", "poe2_arbiter_orb_barrage", "poe2_uber_arbiter_flame_corridor"},
		Source:    "https://poe2db.tw/tw/The_Arbiter_of_Ash & https://www.poe2wiki.net/wiki/The_Arbiter_of_Ash",
	},
	{
		NameTw: "神聖仲裁者", NameEn: "Arbiter of Divinity", AreaTw: "起源之塔", ContentTw: "PoE2 1.0 先驅要塞頂點頭目",
		RegularLevel: 82, UberLevel: 84, KeyDamageTw: "高額元素／閃電與全抗壓力",
		Source: "https://poe2db.tw/tw/Arbiter_of_Divinity & https://pathofexile2guide.com/pinnacle-bosses/",
	},
	{
		NameTw: "萬眾歸一．烈許", NameEn: "Xesht, We That Are One", AreaTw: "扭曲領域", ContentTw: "裂痕",
		RegularLevel: 82, UberLevel: 84, BaseLevel: 79, BaseLife: 357869, BaseES: 17893,
		BaseLifeNote: "poe2db.tw 任務版 Lv.79 未含難度加成的基礎生命與護盾；Lv.82 與難度 T0–T4 會再倍率放大",
		LifeMultPct:  1440, DamageMultPct: 300, KeyDamageTw: "物理、混沌、閃電",
		PresetIDs: []string{"poe2_xesht_hand_slam", "poe2_xesht_breach_bolts", "poe2_uber_xesht_hand_slam"},
		Source:    "https://poe2db.tw/tw/Xesht%2C_We_That_Are_One & https://www.poe2wiki.net/wiki/Xesht,_We_That_Are_One",
	},
	{
		NameTw: "墮落起源．奧爾羅斯", NameEn: "Olroth, Origin of the Fall", AreaTw: "幽隱島嶼／卡爾葛陵墓", ContentTw: "探險日誌",
		RegularLevel: 82, BaseLevel: 80, BaseLife: 109349,
		BaseLifeNote: "poe2db.tw Lv.80 未含難度與遺跡詞綴加成的基礎生命（基礎護甲 8,645、冰冷抗性 45%）",
		LifeMultPct:  352, DamageMultPct: 300, KeyDamageTw: "物理、高額冰冷",
		PresetIDs: []string{"poe2_olroth_runic_cleave"},
		Source:    "https://poe2db.tw/tw/Olroth%2C_Origin_of_the_Fall",
	},
	{
		NameTw: "迷霧之王", NameEn: "The King in the Mists", AreaTw: "虛無交匯點", ContentTw: "祭祀",
		RegularLevel: 82, KeyDamageTw: "物理、高額混沌與詛咒",
		PresetIDs: []string{"poe2_king_mist_ritual_curse"},
		Source:    "https://poe2db.tw/tw/The_King_in_the_Mists & https://pathofexile2guide.com/pinnacle-bosses/",
	},
	{
		NameTw: "時空之靈．澤洛克", NameEn: "Zarokh, the Temporal", AreaTw: "絲克瑪試煉（第 4 層）", ContentTw: "絲克瑪試煉（Lv.75+）",
		RegularLevel: 82, KeyDamageTw: "冰冷、高額閃電與時間機制",
		PresetIDs: []string{"poe2_zarokh_temporal_burst"},
		Source:    "https://poe2db.tw/tw/Zarokh%2C_the_Temporal & https://pathofexile2guide.com/pinnacle-bosses/",
	},
	{
		NameTw: "天譴啟示．科賽斯", NameEn: "Kosis, The Revelation", AreaTw: "幻象異界", ContentTw: "譫妄／幻象異界",
		RegularLevel: 82, BaseLevel: 68, BaseLife: 10321, BaseES: 1032,
		BaseLifeNote: "poe2db.tw Lv.68 野外基準值（+15% 生命轉總能量護盾、傷害倍率 375%）；幻象異界高波次隨區域等級與譫妄層數放大",
		LifeMultPct:  125, DamageMultPct: 375, KeyDamageTw: "物理、元素、高頻爆發與無法被連續暈眩",
		Source: "https://poe2db.tw/tw/Kosis%2C_The_Revelation",
	},
}

// poe2BossTiers is the complete verified PoE2 1.0 progression ladder:
// Campaign Acts 1-6 -> Atlas Waystones T1-T16 -> Pinnacle Bosses T0-T4.
var poe2BossTiers = []BossTier{
	{
		ID: "campaign_act1", Category: "campaign", NameTw: "劇情戰役 第 1 章",
		CharLevelMin: 1, CharLevelMax: 15, AreaLevelMin: 1, AreaLevelMax: 15, ResistPenalty: 0,
		MonsterDamageNote: "低於第 2 章基準（<1×）",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[0], PoiseBaselineMax: poe2MonsterPoiseBaseline[14],
		SummaryTw: "開荒起步階段：無章節抗性懲罰，重點是即時升級武器底材與連好基礎主動＋輔助寶石。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "campaign_act2", Category: "campaign", NameTw: "劇情戰役 第 2 章",
		CharLevelMin: 16, CharLevelMax: 31, AreaLevelMin: 16, AreaLevelMax: 31, ResistPenalty: -10,
		MonsterDamageNote: "第 2 章基準（1×）",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[15], PoiseBaselineMax: poe2MonsterPoiseBaseline[30],
		SummaryTw: "元素抗性懲罰 -10%，解鎖第 1 次昇華（2/8 點）；開始透過戒指、符文與裝備補元素抗性。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "campaign_act3", Category: "campaign", NameTw: "劇情戰役 第 3 章",
		CharLevelMin: 32, CharLevelMax: 45, AreaLevelMin: 33, AreaLevelMax: 45, ResistPenalty: -20,
		MonsterDamageNote: "約第 2 章基準 2.3×",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[32], PoiseBaselineMax: poe2MonsterPoiseBaseline[44],
		SummaryTw: "元素抗性懲罰 -20%，解鎖第 2 次昇華（4/8 點）；怪物傷害顯著上升，需保持武器與生命／防禦同步換裝。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "campaign_act4", Category: "campaign", NameTw: "劇情戰役 第 4 章",
		CharLevelMin: 46, CharLevelMax: 53, AreaLevelMin: 46, AreaLevelMax: 53, ResistPenalty: -30,
		MonsterDamageNote: "約第 2 章基準 3.8×",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[45], PoiseBaselineMax: poe2MonsterPoiseBaseline[52],
		SummaryTw: "元素抗性懲罰 -30%，核心技能與精魂光環／之捷應已成形，避免仍穿低等骨架裝。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "campaign_act5", Category: "campaign", NameTw: "劇情戰役 第 5 章",
		CharLevelMin: 54, CharLevelMax: 60, AreaLevelMin: 54, AreaLevelMax: 60, ResistPenalty: -40,
		MonsterDamageNote: "約第 2 章基準 5×（區域 Lv.60 抗性懲罰升至 -50%）",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[53], PoiseBaselineMax: poe2MonsterPoiseBaseline[59],
		SummaryTw: "元素抗性懲罰 -40%（Lv.60 區 -50%），解鎖第 3 次昇華（6/8 點）；戰役後段需穩住三元素抗與足夠生命池。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "campaign_act6", Category: "campaign", NameTw: "劇情戰役 第 6 章",
		CharLevelMin: 61, CharLevelMax: 64, AreaLevelMin: 61, AreaLevelMax: 64, ResistPenalty: -50,
		MonsterDamageNote: "約第 2 章基準 6.3×",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[60], PoiseBaselineMax: poe2MonsterPoiseBaseline[63],
		SummaryTw: "元素抗性懲罰 -50%，進入異界地圖前的最後戰役檢定；建議為異界 -60% 抗性懲罰提前留抗性空間。",
		Source:    "https://allthings.how/path-of-exile-2-difficulty-levels/ & WebPoB calc.worker j3",
	},
	{
		ID: "atlas_t1_t5", Category: "atlas", NameTw: "異界地圖 T1–T5",
		CharLevelMin: 65, CharLevelMax: 69, AreaLevelMin: 65, AreaLevelMax: 69, ResistPenalty: -60,
		MonsterDamageNote: "T1 約第 2 章基準 7.1×；怪物生命與異常門檻在 Lv.65 階梯跳升",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[64], PoiseBaselineMax: poe2MonsterPoiseBaseline[68],
		SummaryTw: "異界開圖期：元素抗性懲罰固定為 -60%（需累計 135% 達 75% 上限），解鎖第 4 次昇華（8/8 點）。",
		Source:    "https://www.poe2wiki.net/wiki/Monster_level & https://allthings.how/path-of-exile-2-difficulty-levels/",
	},
	{
		ID: "atlas_t6_t10", Category: "atlas", NameTw: "異界地圖 T6–T10",
		CharLevelMin: 70, CharLevelMax: 74, AreaLevelMin: 70, AreaLevelMax: 74, ResistPenalty: -60,
		MonsterDamageNote: "中階異界；Lv.70 起怪物異常／生命基準再翻倍跳升",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[69], PoiseBaselineMax: poe2MonsterPoiseBaseline[73],
		SummaryTw: "中階異界：需要穩定的清圖範圍、續航與三元素滿抗，並開始補混沌抗性與主技能 5 連。",
		Source:    "https://www.poe2wiki.net/wiki/Monster_level & WebPoB calc.worker j3",
	},
	{
		ID: "atlas_t11_t14", Category: "atlas", NameTw: "異界地圖 T11–T14",
		CharLevelMin: 75, CharLevelMax: 78, AreaLevelMin: 75, AreaLevelMax: 78, ResistPenalty: -60,
		MonsterDamageNote: "高階異界；Lv.75 起怪物異常／生命基準再度跳升",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[74], PoiseBaselineMax: poe2MonsterPoiseBaseline[77],
		SummaryTw: "高階異界：地圖詞綴與稀有怪爆發威脅加大，單純堆面板輸出而缺物理減傷／閃避／格擋／混抗容易暴斃。",
		Source:    "https://www.poe2wiki.net/wiki/Monster_level & WebPoB calc.worker j3",
	},
	{
		ID: "atlas_t15_t16", Category: "atlas", NameTw: "異界地圖 T15–T16（含輻射／腐化 +2）",
		CharLevelMin: 79, CharLevelMax: 89, AreaLevelMin: 79, AreaLevelMax: 82, ResistPenalty: -60,
		MonsterDamageNote: "T16 約第 2 章基準 11.1×，普通怪物生命近 T1 的 5 倍；T15 地圖重擊基準 3,200 物理",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[78], PoiseBaselineMax: poe2MonsterPoiseBaseline[81],
		PresetIDs: []string{"poe2_t15_rare_slam"},
		SummaryTw: "終局刷圖核心層（T15 Lv.79、瓦爾 T16 Lv.80，輻射+1 與腐化/淨化+1 可疊至 Lv.82）；需能穩吃 T15 重擊並快速處理地圖頭目。",
		Source:    "https://www.poe2wiki.net/wiki/Monster_level & " + webpobCalcSource,
	},
	{
		ID: "pinnacle_t0_t1", Category: "pinnacle", NameTw: "巔峰頭目 T0–T1（難度 0–1）",
		CharLevelMin: 90, CharLevelMax: 94, AreaLevelMin: 79, AreaLevelMax: 82, ResistPenalty: -60,
		MonsterDamageNote: "Lv.82 巔峰頭目基準：物理重擊 6,500（無法閃避）、元素新星 4,500×3、混沌爆破 3,800、灰燼仲裁者烈焰迴廊 8,200（無法格擋）",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[78], PoiseBaselineMax: poe2MonsterPoiseBaseline[81],
		Respawns:        "T0 5 次復活／T1 4 次復活",
		DamageTakenNote: "WebPoB 巔峰頭目預設：50% 元素抗、0% 混沌抗、8,063 護甲、1,175 閃避、詛咒與曝曬效果 -50% MORE",
		PresetIDs: []string{
			"poe2_pinnacle_slam",
			"poe2_pinnacle_ele_nova",
			"poe2_pinnacle_chaos_blast",
			"poe2_arbiter_flame_corridor",
			"poe2_arbiter_falling_sword",
			"poe2_xesht_hand_slam",
			"poe2_olroth_runic_cleave",
			"poe2_zarokh_temporal_burst",
			"poe2_king_mist_ritual_curse",
		},
		SummaryTw: "終局巔峰入門與常規攻堅（灰燼仲裁者、萬眾歸一．烈許、墮落起源．奧爾羅斯、迷霧之王、時空之靈．澤洛克等）。",
		Source:    "https://www.poe2wiki.net/wiki/The_Arbiter_of_Ash & " + webpobCalcSource,
	},
	{
		ID: "pinnacle_t2_t3", Category: "pinnacle", NameTw: "巔峰頭目 T2–T3（難度 2–3）",
		CharLevelMin: 95, CharLevelMax: 96, AreaLevelMin: 82, AreaLevelMax: 83, ResistPenalty: -60,
		MonsterDamageNote: "隨難度節點提升頭目生命與傷害倍率，容錯進一步收緊",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[81], PoiseBaselineMax: poe2MonsterPoiseBaseline[82],
		Respawns:        "T2 3 次復活／T3 2 次復活",
		DamageTakenNote: "頭目生命與傷害隨難度持續拉升，對單體持續輸出、防禦層厚度與回復手段要求更高",
		PresetIDs:       []string{"poe2_pinnacle_slam", "poe2_arbiter_flame_corridor", "poe2_xesht_hand_slam", "poe2_pinnacle_chaos_blast"},
		SummaryTw:       "中高難度巔峰頭目攻堅：需要高階詞綴裝備、完整珠寶與精魂防禦／增傷層。",
		Source:          "https://allthings.how/path-of-exile-2-difficulty-levels/ & " + webpobCalcSource,
	},
	{
		ID: "pinnacle_t4_uber", Category: "pinnacle", NameTw: "巔峰頭目 T4（終極難度 4）",
		CharLevelMin: 97, CharLevelMax: 100, AreaLevelMin: 84, AreaLevelMax: 84, ResistPenalty: -60,
		MonsterDamageNote: "Lv.84 終極巔峰基準：終極灰燼仲裁者烈焰迴廊 13,200 火焰（無法格擋）、終極烈許巨掌拍擊 8,800 物理 + 2,900 混沌（無法閃避）",
		PoiseBaselineMin:  poe2MonsterPoiseBaseline[83], PoiseBaselineMax: poe2MonsterPoiseBaseline[83],
		Respawns:        "僅 1 次復活（難度 4 為上限）",
		DamageTakenNote: "WebPoB 終極巔峰頭目修正：-70% MORE DamageTaken（相當於普通巔峰 3.33× 耐久度）",
		PresetIDs:       []string{"poe2_uber_arbiter_flame_corridor", "poe2_uber_xesht_hand_slam", "poe2_pinnacle_slam", "poe2_pinnacle_ele_nova", "poe2_pinnacle_chaos_blast"},
		SummaryTw:       "PoE2 1.0 最高難度終局考驗（T4 終極灰燼仲裁者、終極烈許、神聖仲裁者等）：輸出與多層防禦都要推到該機制天花板。",
		Source:          "https://allthings.how/path-of-exile-2-difficulty-levels/ & " + webpobCalcSource,
	},
}

func presetByID(id string) (BossHitPreset, bool) {
	for _, p := range poe2BossHitPresets {
		if p.ID == id {
			return p, true
		}
	}
	return BossHitPreset{}, false
}

// bossTierForLevel returns the PoE2 1.0 content tier corresponding to a character level.
func bossTierForLevel(level int) BossTier {
	if level <= 0 {
		level = 1
	}
	for _, t := range poe2BossTiers {
		if level >= t.CharLevelMin && level <= t.CharLevelMax {
			return t
		}
	}
	return poe2BossTiers[len(poe2BossTiers)-1]
}

// poe2ArmourMitigation computes PoE2 physical hit mitigation: Armour / (Armour + 10 * PhysHit),
// capped at 90%. Source: WebPoB calc.worker (armourFormulaFactor = 10).
func poe2ArmourMitigation(armour, physHit float64) float64 {
	if armour <= 0 || physHit <= 0 {
		return 0
	}
	dr := armour / (armour + poe2ArmourFormulaFactor*physHit)
	if dr > poe2MaxPhysReduction {
		return poe2MaxPhysReduction
	}
	return dr
}

// evaluatePresetHit computes objective post-mitigation damage taken and survival ratio
// against one verified WebPoB PoE2 boss skill hit preset.
// In PoE2, Chaos hit damage deals 2x damage to Energy Shield (WebPoB calc.worker).
func evaluatePresetHit(p BossHitPreset, calc LiveCalc) BossHitCheck {
	rawTotal := p.Physical + p.Fire + p.Cold + p.Lightning + p.Chaos
	physTaken := p.Physical * (1.0 - poe2ArmourMitigation(calc.Armour, p.Physical))
	fireTaken := p.Fire * math.Max(0, 1.0-calc.FireRes/100.0)
	coldTaken := p.Cold * math.Max(0, 1.0-calc.ColdRes/100.0)
	lightTaken := p.Lightning * math.Max(0, 1.0-calc.LightningRes/100.0)
	chaosTaken := p.Chaos * math.Max(0, 1.0-calc.ChaosRes/100.0)

	nonChaosTaken := physTaken + fireTaken + coldTaken + lightTaken
	life := math.Max(0, calc.Life)
	es := math.Max(0, calc.EnergyShield)
	totalPool := life + es

	// PoE2 Energy Shield absorbs non-chaos 1:1 and chaos at 2x ES cost before remaining damage hits Life.
	esAfterNonChaos := es - nonChaosTaken
	damageToLife := 0.0
	if esAfterNonChaos < 0 {
		damageToLife += -esAfterNonChaos
		esAfterNonChaos = 0
	}
	if chaosTaken > 0 {
		esNeededForChaos := chaosTaken * 2.0
		if esAfterNonChaos >= esNeededForChaos {
			esAfterNonChaos -= esNeededForChaos
		} else {
			chaosAbsorbedByES := esAfterNonChaos / 2.0
			damageToLife += chaosTaken - chaosAbsorbedByES
			esAfterNonChaos = 0
		}
	}

	damageTaken := nonChaosTaken + chaosTaken
	// Effective pool reported as Life+ES (or adjusted when pure chaos hits ES at 2x).
	effectivePool := totalPool
	if p.Chaos > 0 && nonChaosTaken == 0 && es > 0 {
		effectivePool = life + es/2.0
	}
	canSurvive := totalPool > 0 && damageToLife < life
	poolPct := 0.0
	if effectivePool > 0 {
		poolPct = math.Round((damageTaken/effectivePool)*1000) / 10.0
	}

	var notes []string
	if p.CannotBeEvaded {
		notes = append(notes, "無法閃避")
	}
	if p.CannotBeBlocked {
		notes = append(notes, "無法格擋")
	}
	if p.Chaos > 0 && es > 0 {
		notes = append(notes, "混沌對護盾雙倍")
	}
	if !canSurvive && totalPool > 0 {
		notes = append(notes, "單擊致命風險")
	}

	return BossHitCheck{
		PresetID:        p.ID,
		BossNameTw:      p.BossNameTw,
		SkillNameTw:     p.SkillNameTw,
		EnemyLevel:      p.EnemyLevel,
		IsUber:          p.IsUber,
		RawTotalDamage:  math.Round(rawTotal),
		DamageTaken:     math.Round(damageTaken),
		EffectivePool:   math.Round(effectivePool),
		PoolPct:         poolPct,
		CanSurvive:      canSurvive,
		CannotBeEvaded:  p.CannotBeEvaded,
		CannotBeBlocked: p.CannotBeBlocked,
		NoteTw:          strings.Join(notes, "；"),
	}
}

// evaluateBuildAgainstBossTier produces an objective factual comparison for the build's
// current level and live WebPoB calc. Never blocks or fails compliance.
func evaluateBuildAgainstBossTier(snap Snapshot, calc LiveCalc) BossTierEvaluation {
	level := snap.Level
	if level <= 0 {
		level = 1
	}
	tier := bossTierForLevel(level)
	eval := BossTierEvaluation{
		CharacterLevel: level,
		TierID:         tier.ID,
		TierNameTw:     tier.NameTw,
		Category:       tier.Category,
		AreaLevelRange: fmt.Sprintf("Lv.%d–%d", tier.AreaLevelMin, tier.AreaLevelMax),
		ResistPenalty:  tier.ResistPenalty,
		WebPoBEnemyNote: fmt.Sprintf(
			"WebPoB PoE2 預設目標為 Lv.%d 巔峰頭目（元素抗 %d%%、混沌抗 %d%%、護甲 %d、閃避 %d、詛咒／曝曬 -50%% MORE）；若需模擬終極 T4 請注意另有 -70%% MORE 承受傷害修正。",
			poe2DefaultPinnacleLevel, poe2DefaultPinnacleEleRes, poe2DefaultPinnacleChaosRes,
			poe2DefaultPinnacleArmour, poe2DefaultPinnacleEvasion,
		),
		CalcAvailable: calcLooksLive(calc),
		Sources: []string{
			webpobCalcSource,
			"https://poe2db.tw/tw/",
			"https://www.poe2wiki.net/wiki/Monster_level",
			"https://allthings.how/path-of-exile-2-difficulty-levels/",
		},
	}
	if !eval.CalcAvailable {
		return eval
	}

	// Pick representative presets for the current tier (at Lv.90+ include key T0-T4 presets so
	// the Agent sees both regular Pinnacle and Uber T4 survival objectively).
	presetIDs := append([]string(nil), tier.PresetIDs...)
	if level >= 90 && tier.ID == "pinnacle_t4_uber" {
		// Ensure regular Arbiter Flame Corridor (8,200) is also shown beside Uber (13,200).
		presetIDs = []string{
			"poe2_pinnacle_slam",
			"poe2_arbiter_flame_corridor",
			"poe2_pinnacle_chaos_blast",
			"poe2_uber_arbiter_flame_corridor",
			"poe2_uber_xesht_hand_slam",
		}
	} else if len(presetIDs) > 5 {
		presetIDs = presetIDs[:5]
	}

	surviveCount := 0
	for _, pid := range presetIDs {
		p, ok := presetByID(pid)
		if !ok {
			continue
		}
		chk := evaluatePresetHit(p, calc)
		eval.HitChecks = append(eval.HitChecks, chk)
		if chk.CanSurvive {
			surviveCount++
		} else {
			risk := fmt.Sprintf("%s「%s」減傷後約 %.0f（佔血盾 %.1f%%）", chk.BossNameTw, chk.SkillNameTw, chk.DamageTaken, chk.PoolPct)
			var flags []string
			if chk.CannotBeEvaded {
				flags = append(flags, "無法閃避")
			}
			if chk.CannotBeBlocked {
				flags = append(flags, "無法格擋")
			}
			if len(flags) > 0 {
				risk += "〔" + strings.Join(flags, "、") + "〕"
			}
			eval.OneShotRisks = append(eval.OneShotRisks, risk)
		}
	}

	for _, pid := range presetIDs {
		p, ok := presetByID(pid)
		if !ok {
			continue
		}
		chk := evaluatePresetHit(p, calc)
		if chk.CanSurvive {
			continue
		}
		if gap := lethalHitGapTw(p, chk, calc); gap != "" {
			eval.SurvivalGaps = append(eval.SurvivalGaps, gap)
		}
	}

	if len(eval.HitChecks) > 0 {
		eval.SurvivalSummary = fmt.Sprintf("目前血盾 %.0f（護甲 %.0f、火／冰／電／混抗 %.0f/%.0f/%.0f/%.0f%%）：%d/%d 組該梯度實戰頭目擊中可硬吃存活。",
			calc.Life+calc.EnergyShield, calc.Armour, calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes,
			surviveCount, len(eval.HitChecks))
	}

	if calc.DPS > 0 && level >= 90 {
		// Objective implied time against verified poe2db.tw unbuffed base life (explicitly labeled as unbuffed base!).
		arbiterBaseSec := 147381.0 / calc.DPS
		xeshtBaseSec := 357869.0 / calc.DPS
		uberEffDPS := calc.DPS * poe2UberDamageTakenMult
		eval.OffenseRefTw = fmt.Sprintf(
			"目前視窗 DPS %.0f（對終極 T4 -70%% 承受傷害修正後等效約 %.0f DPS）：僅對 poe2db.tw 未加成任務版基礎生命（灰燼仲裁者 Lv.74 147,381 需 %.1fs、萬眾歸一．烈許 Lv.79 357,869 需 %.1fs）；實戰 Lv.82 與 T0–T4 難度倍率會大幅高於此基礎值，請據此自行判斷輸出是否足夠。",
			calc.DPS, uberEffDPS, arbiterBaseSec, xeshtBaseSec,
		)
	} else if calc.DPS > 0 && level >= 79 {
		eval.OffenseRefTw = fmt.Sprintf(
			"目前視窗 DPS %.0f（已按 WebPoB 預設 Lv.84 巔峰頭目 50%% 元素抗計算）：T15–T16 怪物生命近 T1 的 5 倍、異常門檻基準 %d–%d，請結合自身清圖與單體手感判斷。",
			calc.DPS, tier.PoiseBaselineMin, tier.PoiseBaselineMax,
		)
	}
	return eval
}

// attachBossBenchmark adds a compact objective bossBenchmark block to live calc responses
// (webpob_apply, webpob_calc, webpob_audit_build, webpob_read_build) without any host gating.
func attachBossBenchmark(out map[string]any, snap Snapshot, calc LiveCalc) {
	if out == nil {
		return
	}
	eval := evaluateBuildAgainstBossTier(snap, calc)
	block := map[string]any{
		"tierId":         eval.TierID,
		"tierNameTw":     eval.TierNameTw,
		"category":       eval.Category,
		"areaLevelRange": eval.AreaLevelRange,
		"resistPenalty":  eval.ResistPenalty,
	}
	if eval.CalcAvailable {
		if len(eval.HitChecks) > 0 {
			block["hitChecks"] = eval.HitChecks
		}
		if len(eval.OneShotRisks) > 0 {
			block["oneShotRisks"] = eval.OneShotRisks
		}
		if eval.SurvivalSummary != "" {
			block["survivalSummary"] = eval.SurvivalSummary
		}
		if eval.OffenseRefTw != "" {
			block["offenseRefTw"] = eval.OffenseRefTw
		}
		if len(eval.SurvivalGaps) > 0 {
			block["survivalGaps"] = eval.SurvivalGaps
		}
		if gap := offenseGapTw(snap, calc); gap != "" {
			block["offenseGapTw"] = gap
		}
	}
	out["bossBenchmark"] = block
	if eval.CalcAvailable && snap.Level >= 85 && len(eval.OneShotRisks) > 0 {
		if hint, ok := out["hint"].(string); ok && strings.TrimSpace(hint) != "" && !strings.Contains(hint, "頭目單擊致命風險") {
			out["hint"] = hint + fmt.Sprintf(" 頭目存活檢查（%s）：%s 仍有 %d 組頭目單擊致命風險，請看 bossBenchmark.oneShotRisks 與 survivalGaps。", eval.TierNameTw, eval.SurvivalSummary, len(eval.OneShotRisks))
		}
	}
}

// toolBossBenchmarks implements the read-only webpob_boss_benchmarks MCP tool.
func (s *MCPSession) toolBossBenchmarks(args map[string]any) map[string]any {
	tierFilter := strings.ToLower(strings.TrimSpace(asString(args["tier"])))
	bossFilter := strings.ToLower(strings.TrimSpace(asString(args["boss"])))
	level := asInt(args["level"])

	live := Snapshot{}
	calc := LiveCalc{}
	if s != nil {
		live = s.live()
		calc = sessionCalc(s)
	}
	if level <= 0 {
		level = live.Level
		if level <= 0 {
			level = 99
		}
	}

	var tiers []BossTier
	for _, t := range poe2BossTiers {
		if tierFilter == "" || tierFilter == "all" ||
			strings.ToLower(t.ID) == tierFilter ||
			strings.ToLower(t.Category) == tierFilter ||
			strings.Contains(strings.ToLower(t.NameTw), tierFilter) {
			tiers = append(tiers, t)
		}
	}

	var bosses []PinnacleBossProfile
	for _, b := range poe2PinnacleBosses {
		if bossFilter == "" ||
			strings.Contains(strings.ToLower(b.NameTw), bossFilter) ||
			strings.Contains(strings.ToLower(b.NameEn), bossFilter) ||
			strings.Contains(strings.ToLower(b.ContentTw), bossFilter) {
			bosses = append(bosses, b)
		}
	}

	var presets []BossHitPreset
	for _, p := range poe2BossHitPresets {
		matchBoss := bossFilter == "" ||
			strings.Contains(strings.ToLower(p.BossNameTw), bossFilter) ||
			strings.Contains(strings.ToLower(p.BossNameEn), bossFilter) ||
			strings.Contains(strings.ToLower(p.SkillNameTw), bossFilter)
		matchTier := tierFilter == "" || tierFilter == "all" ||
			(tierFilter == "atlas" && p.EnemyLevel < 82) ||
			(tierFilter == "pinnacle" && p.EnemyLevel >= 82) ||
			strings.Contains(strings.ToLower(p.ID), tierFilter)
		if matchBoss && matchTier {
			presets = append(presets, p)
		}
	}

	evalSnap := live
	evalSnap.Level = level
	eval := evaluateBuildAgainstBossTier(evalSnap, calc)

	return map[string]any{
		"ok":        true,
		"operation": OpInspect,
		"tool":      ToolBossBenchmarks,
		"webpobEnemyDefaults": map[string]any{
			"enemyLevel":         poe2DefaultPinnacleLevel,
			"enemyIsBoss":        "Pinnacle",
			"enemyEleResistPct":  poe2DefaultPinnacleEleRes,
			"enemyChaosResist":   poe2DefaultPinnacleChaosRes,
			"enemyArmour":        poe2DefaultPinnacleArmour,
			"enemyEvasion":       poe2DefaultPinnacleEvasion,
			"curseEffectMore":    -50,
			"exposureEffectMore": -50,
			"uberDamageTaken":    -70,
			"armourFormulaNote":  "PoE2 護甲物理減傷 = Armour / (Armour + 10 * PhysHit)，上限 90%；混沌對能量護盾造成雙倍傷害",
		},
		"currentEvaluation": eval,
		"tiers":             tiers,
		"pinnacleBosses":    bosses,
		"hitPresets":        presets,
		"hint":              "這是唯讀的 PoE2 1.0 真實怪物／頭目梯度參考表（戰役第 1–6 章 → 異界 T1–T16 → 巔峰頭目 T0–T4），無任何硬性門檻。請依玩家目標與 currentEvaluation 自行判斷目前輸出與防禦是否足以應對目標內容。",
	}
}

// lethalHitGapTw states the concrete defensive shortfall for one lethal preset hit.
// Pure physical hits also get the armour that would bring the mitigated hit down to
// the current life+ES pool, using the same PoE2 armour formula. Diagnostic only.
func lethalHitGapTw(p BossHitPreset, chk BossHitCheck, calc LiveCalc) string {
	pool := math.Max(0, calc.Life) + math.Max(0, calc.EnergyShield)
	if p.Chaos > 0 && p.Physical == 0 && p.Fire == 0 && p.Cold == 0 && p.Lightning == 0 && calc.EnergyShield > 0 {
		pool = math.Max(0, calc.Life) + calc.EnergyShield/2
	}
	if pool <= 0 || chk.DamageTaken <= pool {
		return ""
	}
	msg := fmt.Sprintf("%s「%s」減傷後約 %.0f，目前生命+能量護盾 %.0f，還差約 %.0f 才能硬吃這一擊。",
		p.BossNameTw, p.SkillNameTw, chk.DamageTaken, pool, chk.DamageTaken-pool)
	physOnly := p.Physical > 0 && p.Fire == 0 && p.Cold == 0 && p.Lightning == 0 && p.Chaos == 0
	if !physOnly {
		return msg
	}
	needDR := 1 - pool/p.Physical
	curDR := poe2ArmourMitigation(calc.Armour, p.Physical)
	if needDR >= poe2MaxPhysReduction {
		return msg + fmt.Sprintf(" 這一擊需要 %.1f%% 物理減傷才不會超過血盾，已達或超過護甲 %.0f%% 上限，單靠護甲不夠，需要更多生命／能量護盾或其他物理減傷。",
			needDR*100, poe2MaxPhysReduction*100)
	}
	if needDR <= 0 {
		return msg
	}
	needArmour := needDR / (1 - needDR) * poe2ArmourFormulaFactor * p.Physical
	return msg + fmt.Sprintf(" 以目前護甲 %.0f（物理減傷 %.1f%%）計，若血盾不變，護甲要約 %.0f（物理減傷 %.1f%%）才能把這一擊壓到血盾以內；或在護甲不變時把生命+能量護盾提高到約 %.0f。",
		calc.Armour, curDR*100, needArmour, needDR*100, chk.DamageTaken)
}

// offenseGapTw compares measured window DPS with the unbuffed pinnacle base life
// already used by offenseRefTw, and states the measured attack/cast rate. It is a
// comparison, not a pass/fail threshold.
func offenseGapTw(snap Snapshot, calc LiveCalc) string {
	if snap.Level < 90 || !calcLooksLive(calc) || calc.DPS <= 0 {
		return ""
	}
	arbiter := 147381.0 / calc.DPS
	xesht := 357869.0 / calc.DPS
	msg := fmt.Sprintf("目前視窗 DPS %.0f", calc.DPS)
	if calc.Speed > 0 {
		msg += fmt.Sprintf("，攻擊／施放速率 %.2f/s", calc.Speed)
	}
	if calc.AverageHit > 0 {
		msg += fmt.Sprintf("，平均單次擊中 %.0f", calc.AverageHit)
	}
	msg += fmt.Sprintf("。以此 DPS 對未加成基礎生命：灰燼仲裁者 Lv.74 147,381 要約 %.1f 秒，萬眾歸一．烈許 Lv.79 357,869 要約 %.1f 秒；實戰生命更高。若速率明顯偏低，DPS 會被每次擊中的間隔限制，請用 calc 比較能提高擊中頻率或單次擊中的改動。",
		arbiter, xesht)
	return msg
}
