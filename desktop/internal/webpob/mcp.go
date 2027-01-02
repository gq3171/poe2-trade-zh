package webpob

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"poe2-price-checker/internal/version"
)

// MCPProtocol is the JSON-RPC protocol version this WebPoB scaffold speaks.
const MCPProtocol = "2024-11-05"

// MCP operations are separate actions, like browser ops: refresh the current
// page, open a new page, or act on the page that is already open. They are
// not one bundled Agent procedure. A new build is not a modification.
const (
	OpRefresh = "refresh"  // reload / reread the current build; do not replace it
	OpNewPage = "new_page" // create a new build (「我想做一套炸裂的bd」)
	OpLocal   = "local"    // one change on the current build (指哪打哪)
	OpInspect = "inspect"  // read a description or local calc; no edit
)

const (
	ToolReadBuild          = "webpob_read_build"
	ToolRefreshBuild       = "webpob_refresh_build"
	ToolNewBuild           = "webpob_new_build"
	ToolEditPassives       = "webpob_edit_passives"
	ToolEditSkill          = "webpob_edit_skill"
	ToolEditActive         = "webpob_edit_active"
	ToolEditSupport        = "webpob_edit_support"
	ToolEditEquipment      = "webpob_edit_equipment"
	ToolEditGem            = "webpob_edit_gem"
	ToolEditLevel          = "webpob_edit_level"
	ToolEditNotes          = "webpob_edit_notes"
	ToolReadNotes          = "webpob_read_notes"
	ToolImportBuild        = "webpob_import_build"
	ToolExportBuild        = "webpob_export_build"
	ToolEditClass          = "webpob_edit_class"
	ToolReadDesc           = "webpob_read_description"
	ToolJudgePair          = "webpob_judge_pair"
	ToolCalc               = "webpob_calc"
	ToolApply              = "webpob_apply"
	ToolUndo               = "webpob_undo"
	ToolRedo               = "webpob_redo"
	ToolEditMeta           = "webpob_edit_meta"
	ToolResetPassives      = "webpob_reset_passives"
	ToolEditAttribute      = "webpob_edit_attribute"
	ToolEditMastery        = "webpob_edit_mastery"
	ToolEditNodeOverride   = "webpob_edit_node_override"
	ToolSocketJewel        = "webpob_socket_jewel"
	ToolEditTreeSpec       = "webpob_edit_tree_spec"
	ToolEditWeaponSetNodes = "webpob_edit_weapon_set_nodes"
	ToolSetMainSkillGroup  = "webpob_set_main_skill_group"
	ToolToggleSkillGroup   = "webpob_toggle_skill_group"
	ToolUpdateSkillGroup   = "webpob_update_skill_group"
	ToolAddGrantedSkill    = "webpob_add_granted_skill"
	ToolEditSkillSet       = "webpob_edit_skill_set"
	ToolToggleFlask        = "webpob_toggle_flask"
	ToolEditItemSet        = "webpob_edit_item_set"
	ToolEditConfig         = "webpob_edit_config"
	ToolEditPlanner        = "webpob_edit_planner"
	ToolStudyBuilds        = "webpob_study_builds"
	ToolResearch           = "webpob_research"
	ToolSetBlueprint       = "webpob_set_blueprint"
	ToolSetRoute           = "webpob_set_route"
	ToolAuditBuild         = "webpob_audit_build"
	ToolBossBenchmarks     = "webpob_boss_benchmarks"
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type mcpToolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// MCPSession is one model's working copy of the local WebPoB build.
type MCPSession struct {
	mu                        sync.Mutex
	hub                       *Hub
	snap                      Snapshot
	goal                      Goal
	users                     []string
	calls                     []string
	titles                    []string
	past                      []Snapshot
	future                    []Snapshot
	skipHistory               bool
	failedSupports            []string
	descQueries               map[string]int
	lastDescKey               string
	lastDescStreak            int
	blueprint                 map[string]any
	route                     map[string]any
	wantRoute                 bool
	wrotePage                 bool
	lastCalc                  LiveCalc
	callTrace                 []map[string]any
	measuredLevels            []int
	measuredStageDPS          map[int]float64
	calcStale                 bool
	refusedItems              map[string]int
	writtenItems              map[string]int
	slotWriteFPs              map[string][]string
	recentTrees               []string
	recentPassiveOps          []passiveOp
	stageSnaps                map[int]Snapshot
	stageCalcs                map[int]LiveCalc
	appliedSnap               Snapshot
	appliedCalc               LiveCalc
	hasAppliedWindow          bool
	appliedNoncompliantLevels []int
	identicalFailFP           string
	identicalFailCount        int
	failedToolCounts          map[string]int
	failedToolLast            map[string]string
	failedToolLastByName      map[string]string
	failedToolOrder           []string
	failedToolStreakName      string
	failedToolStreak          int
	failedToolLastReason      string
	supportToggleLast         map[string]string
	supportToggleCycles       map[string]int
	activeToggleLast          map[string]string
	activeToggleCycles        map[string]int
	bestEndgameCalc           LiveCalc
	bestEndgameSnap           Snapshot
	hasBestEndgameSnap        bool
	bestEndgameDefense        LiveCalc
	droppedOffhand            []string
	notesFingerprint          string
	hasNotesFingerprint       bool
	testedEndgameSkills       map[string]*testedEndgameSkill
	// testedUniqueItems records every Rarity: UNIQUE item that was actually
	// equipped in the window during this session (even if later swapped back
	// to a stronger rare), so uniquesUnexplored does not fire falsely.
	testedUniqueItems map[string]bool
}

type testedEndgameSkill struct {
	SkillID   string
	SkillTW   string
	SkillPart int
	PartName  string
	BestDPS   float64
	BestEHP   float64
	Level     int
	Count     int
}

// passiveOp is one webpob_edit_passives attempt. Add 11366 then remove 14934
// can yield a new node-set each time (shortest-path reconnect), so an exact
// tree fingerprint never repeats; the add/remove ids still oscillate.
type passiveOp struct {
	add    []int
	remove []int
	set    []int
}

func (h *Hub) ensureMCP() *MCPSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mcp == nil {
		h.mcp = &MCPSession{hub: h, snap: BlankStart()}
		if h.lastSnap.ClassName != "" {
			h.mcp.snap = cloneSnap(h.lastSnap)
		}
	}
	return h.mcp
}

func (h *Hub) resetMCP() {
	h.mcp = nil
}

// HandleMCP answers one MCP JSON-RPC body. Notifications (no id) yield nil.
func (h *Hub) HandleMCP(raw []byte) []byte {
	return h.ensureMCP().handleRPC(raw)
}

// MCPTools is the catalog a model can call against local WebPoB.
// Each entry is one operation (browser-like), not a bundled Agent walk.
func MCPTools() []map[string]any {
	objFull := func(name, kind, desc string, props map[string]any, required []string) map[string]any {
		if props == nil {
			props = map[string]any{}
		}
		schema := map[string]any{
			"type":       "object",
			"properties": props,
		}
		if len(required) > 0 {
			req := make([]any, len(required))
			for i, r := range required {
				req[i] = r
			}
			schema["required"] = req
		}
		return map[string]any{
			"name":        name,
			"kind":        kind,
			"description": desc,
			"inputSchema": schema,
		}
	}
	obj := func(name, kind, desc string, props map[string]any) map[string]any {
		return objFull(name, kind, desc, props, nil)
	}
	return []map[string]any{
		obj(ToolRefreshBuild, OpRefresh, "Refresh: reload the current local WebPoB build. Like refreshing a browser page. Does not create a new BD and does not replace the current one.", nil),
		obj(ToolReadBuild, OpRefresh, "Reread the current build (class, skillGroups with per-group supports, allocatedAscendancyNotables with exact zh-TW names of allocated ascendancy notables, equippedSpiritSkillEffects with catalog DescZhTw summaries and spiritReserve costs, spiritSummary with actual calculated reserved/total/unreserved Spirit and per-skill reservation, tree, equipment, emptySlots, skillWarnings, live calc/resGaps). Supports in skillGroups belong only to that active skill — do not list another group's supports on the main skill. Two-handed weapons have no offhand slot. Like looking at the open page. Does not replace it. Same family as refresh, not new-page.", nil),
		obj(ToolNewBuild, OpNewPage, "New page: create a new complete BD you chose. Call webpob_set_blueprint first with a mechanism that differs from studied samples. Use for 「我想做一套炸裂的bd」. You must pass class and skill (and optionally ascendancy, supports, nodes, equipment, level). If the player asked for level 99 (including 从lv1到99), pass level=99; do not stop at the default 90. The skill must be usable by that class: for Mercenary area damage, look up the area skills a Mercenary can use with webpob_read_description and compare them with webpob_calc instead of assuming one skill type; do not use Warrior slams such as Sunder/大地震擊. Equipment bases must be real WebPoB item types; affixes must exist in embedded PoE2 mod data for that base. Spawn checks walk ordered generation weights (wk), first matching tag wins, including weight 0 exclusions: 20%+ local attack speed cannot spawn on ranged (ranged=0 before weapon=1); hybrid Armour and Evasion cannot spawn on str_armour (str_armour=0 before body_armour=1). An affix that cannot exist on that base, a value outside the embedded tier range, prefix/suffix count over the rarity limit (rare: 3 prefixes and 3 suffixes unless the item data says otherwise), or two explicits from the same mod group (embedded json g, e.g. two LocalIncreasedAttackSpeed or two IncreasedLife) is refused: the item is not written, and the result includes the reason plus legalRange (and spawnTag when a zero weight excluded it). Generic type names (十字弓, Crossbow, 頭盔) map to a real base the character can wear at the current level, returned as resolvedBases — not the highest-requirement base in the catalog. Invented names (Driftwood Crossbow, Rusted Coif, Vaal Gauntlets, 精兵頭盔) are not silently replaced with an endgame base; the write is refused with unknownBase and suggestedBases (real bases wearable at this level, e.g. Makeshift/Tense/Sturdy Crossbow at lv12, Blacksteel Gauntlets/Vaal Wraps at lv99 — not Stocky Mitts/Torn Gloves). read_build items list the calculated English base, not the rare name. skillWarnings classMismatch means pick another skill. skillWarnings tooManySupports means the group has more supports than the gem's sockets. skillWarnings areaReduced means a support shrinks area on an area skill. The same support gem cannot be socketed in two skill groups unless gem data allows it (duplicateSupport). Change one thing, then webpob_calc, and raise offense and defense together. Do not send only player speech. Missing fields return an error so you can choose. This is a new build, not a local modification.", map[string]any{
			"class":      map[string]any{"type": "string", "description": "Class you chose, e.g. Monk or 僧侶."},
			"ascendancy": map[string]any{"type": "string", "description": "Real PoE2 ascendancy for the chosen class only. Mercenary: Witchhunter / 女巫獵人, Gemling Legionnaire / 古靈軍團, Tactician / 智勇軍師. Grenadier is an ordinary notable, not an ascendancy — fake names are refused with validAscendancies."},
			"skill":      map[string]any{"type": "string", "description": "Main skill id or official name you chose."},
			"supports":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"nodes":      map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Target node ids you chose. Each is allocated along the shortest path from the class start / current tree, like clicking a node in WebPoB."},
			"equipment": map[string]any{
				"type":        "array",
				"description": "Items you chose: {slot, base, name, lines}.",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"slot":  map[string]any{"type": "string"},
						"base":  map[string]any{"type": "string"},
						"name":  map[string]any{"type": "string"},
						"lines": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
				},
			},
			"level":   map[string]any{"type": "integer", "description": "Character level. If the player asked for 99 (including 从lv1到99 / 從 lv1 做到 99), pass 99; do not stop at the default 90."},
			"request": map[string]any{"type": "string", "description": "Optional player speech for notes. Not a recipe."},
		}),
		obj(ToolEditPassives, OpLocal, "Local operation: change only the passive tree. Use for 「天赋加点有点不对」 (指哪打哪). Pass target node ids (notables, keystones, ascendancy notables). Each target is allocated along the shortest path from the current tree — class start for regular passives, the current ascendancy start for ascendancy — like clicking a node in WebPoB. Nodes exclusive to another ascendancy are refused (wrongAscendancy); PoB ignores those ids, so do not spend points on them. Main-tree (123) and ascendancy (8) budgets are separate: nodes retargets the main tree from class start and keeps allocated ascendancy unless those ids are in remove or ascendancy changes; ascendancy-only nodes keep the main tree. A small nodes SET that would wipe more than half of an already-allocated main tree (including fake notable ids treated as ascendancy) is merged instead of replacing. Allocate ascendancy with add / add_nodes — never rewrite the 123-point tree to add 8 ascendancy points. Pass nodes and/or add and remove. Omitting the change returns an error. Skills, supports, equipment, and class stay.", map[string]any{
			"nodes":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Main-tree target node ids you chose. Connected from class start along shortest paths. Existing ascendancy stays unless listed in remove."},
			"add":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Allocate these target nodes along the shortest path from the current tree. Use this (or add_nodes) for ascendancy so the main tree is not replaced. Main-tree and ascendancy budgets are separate. Whenever points remain, successful webpob_edit_passives and webpob_read_build already return frontier / ascendancyFrontier directly (never probe with bogus node IDs). If a regular target's shortest path costs more than remaining main points, skippedDueToBudget lists those ids with passivesUsed/passivesBudget/passivesRemaining (never 天賦預算已滿 unless remaining is 0) and frontier lists notables with steps <= remaining. If an ascendancy target's path costs more than remaining ascendancy points (ascendancyBudget - ascendancyUsed), skippedDueToAscendancyBudget lists those ids and ascendancyFrontier lists reachable ascendancy notables with steps <= remainingAscendancy — a full main tree (33/33) does not mean ascendancy cannot be allocated."},
			"remove": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Unallocate these nodes. Downstream nodes that become disconnected from the class start (regular) or ascendancy start are pruned automatically (prunedDisconnected). Use when allocated passives are wrong."},
		}),
		obj(ToolEditSkill, OpLocal, "Local operation: set the main skill to the skill you pass. You must pass skill. Omitting it returns an error. Other skill groups stay.", map[string]any{
			"skill": map[string]any{"type": "string", "description": "Main skill id or official name you chose."},
		}),
		obj(ToolEditActive, OpLocal, "Local operation: add, replace, or remove a non-main active skill group (aura, movement, curse, etc.). You must pass skill. Newly added skills use the max gem level this character can equip (Lv.20 at 99, lower in campaign), quality 20. If live calc reports unreserved Spirit < 0 (reserved > total), spiritOverReserved is always set and compliant=false, even when another spirit skill is disabled. The result names reserved/total and which spirit skills are enabled vs disabled. After a write, inspect the live result (webpob_calc or webpob_audit_build): cannotUseSkills, unmet attributes, spiritOverReserved. remove=true drops that extra group. replace names the extra group to swap. Does not change the main skill, passives, equipment, or other groups. Omitting skill returns an error.", map[string]any{
			"skill":   map[string]any{"type": "string", "description": "Active skill id or official name you chose."},
			"remove":  map[string]any{"type": "boolean", "description": "Remove this extra skill group."},
			"replace": map[string]any{"type": "string", "description": "Existing extra skill to replace with skill."},
		}),
		obj(ToolEditSupport, OpLocal, "Local operation: add, replace, or remove a support on the skill group you name. You must pass support and skill (the group). Omitting either returns an error. Supports attach to that group, not Skills[0] by default. If the same support gem is already socketed in another skill group and PoE2 does not allow duplicates, the write is refused with reason duplicateSupport. If a support's requireSkillTypes or excludeSkillTypes do not match the active skill, the write is refused (ok=false, reason incompatibleSupport) BEFORE it is socketed, with suggestedSupports of 5–8 compatible gems for that exact skill — never written as ok=true with skillWarnings. Already-socketed mismatches still appear as skillWarnings on read_build so you can replace them. After a write, inspect the live result (webpob_calc or webpob_audit_build). If Str/Dex/Int support limits overflow (e.g. 智慧輔助 3/2 at Int 12), apply/calc name the exact overflowing supports and the exact N Attribute Choice nodes to convert (supportIntLimit / overflowingSupports / nodeIds attr=int); wrap-up re-checks the restored Lv.99. Convert those nodes or swap those named supports to Str/Dex — do not strip every support one by one.", map[string]any{
			"support": map[string]any{"type": "string", "description": "Support gem id or official name you chose."},
			"skill":   map[string]any{"type": "string", "description": "Active skill of the group this support attaches to, or main."},
			"remove":  map[string]any{"type": "boolean"},
			"replace": map[string]any{"type": "string", "description": "Existing support on that group to swap out."},
		}),
		obj(ToolEditEquipment, OpLocal, "Local operation: put the item you named into one slot, or remove the item in a slot. Put requires the item (slot plus base/name/lines). Generic type names (十字弓, Crossbow, 頭盔, Helmet, 胸甲, Body Armour, 手套, Gloves, 鞋子, Boots) are refused as unknownBase with suggestedBases — always pass a real catalog English base name wearable at this character level (see suggestedBasesBySlot from webpob_new_build / webpob_edit_level, or omit base when only editing affixes on an already-equipped item to keep its current base). Exact jewellery generics (Ring, 戒指, Amulet, Belt) are refused as unknownBase with suggestedBases — do not write the word Ring; use a real catalog base such as Ruby Ring / Gold Ring. Exact flask generics (Life Flask, Mana Flask, Flask) are refused as unknownBase with suggestedBases of Lesser/Medium/Greater/Ultimate Life Flask and Mana Flask — write slot=Flask 1 / Flask 2 / Charm 1 with those real bases. Ranged local attack speed suffixes cap at 19%; 20%+ is spawn weight 0. Invented names (Driftwood Crossbow, Rusted Coif, Vaal Gauntlets, 精兵頭盔) are refused (unknownBase) with suggestedBases of real bases wearable at this character level (lv12 crossbows e.g. Makeshift/Tense/Sturdy; lv99 gloves e.g. Blacksteel Gauntlets/Vaal Wraps/Massive Mitts, not Stocky Mitts/Torn Gloves) — they are not replaced with Siege Crossbow / Gladiatorial Helm. An affix whose required item level is above the current character level (affixTooHighIlvl), or Item Level above the current character, is refused — campaign weapons at lv12/30/60 cannot take an ilvl-65 high-tier damage affix. A real catalog base that does not belong to that slot (Rough Greaves / Boots written to Helmet, Body Armour, Belt, Ring, or Amulet) is refused as wrongSlot with suggestedBases for that slot and is not written. The items list shows the calculated English base. Unique-only lines (Grants Skill, Sacrifice 300 Life to not consume the last bolt, a unique catalog name) on Rarity: RARE are refused (uniqueOnlyMod / uniqueNameOnRare) — equip the real Unique with rarity UNIQUE and the unique catalog name/base, never paste unique mods onto a Rare. When rarity is UNIQUE, the write always uses the unique catalog's canonical base and official Traditional Chinese name from poe2-metadata-index.json (the unique catalog's own base — look the unique up with webpob_read_description; never put a unique on a different base) and automatically fills that unique's real rolled official mods (275% increased Physical Damage, attack speed, reduced reload, etc.); custom rare-style lines are ignored so a Unique can never be empty or fake-rare. Affixes must be obtainable on that base in the embedded PoE2 mod data. Spawn checks use ordered wk (first matching tag wins, including 0): ranged weapons cannot roll 20%+ local attack speed; str_armour cannot roll Armour and Evasion %. Write rolled values (Adds 100 to 180 Fire Damage, +72 to maximum Life), not catalog ranges such as +(60-79) or Adds (93-119) to (142-182). If an affix cannot exist on that base, a value is outside the embedded tier range, the line is still a catalog (lo-hi) range (unrolledAffix), prefix/suffix count exceeds the rarity limit (rare: 3 prefixes and 3 suffixes unless the item data says otherwise), or two explicits share the same mod group (json g), the item is not written; the result returns the reason (unobtainableAffix / unrolledAffix / tooManyPrefixes / tooManySuffixes / duplicateModGroup), illegalLine, legalRange, legalRolled (rolled lines that can spawn on that base), currentItem / currentEmpty for the slot, and spawnTag when a zero weight excluded it. Repeated unobtainableAffix still Call; change the line to a legalRolled example, do not resend the excluded family. Writing the same item already in that slot returns ok=false, progress=false, noop=true, repeated=true — that write is not progress; do not rewrite it; change the tree, other slots, calc, or the 1–99 route. A Quiver or any off-hand in Weapon 2 is refused (crossbowNoQuiver / twoHandedOffhand) when Weapon 1 is a Crossbow or other two-handed weapon — Crossbows are two-handed in PoE2 and cannot equip a Quiver. tooManySuffixes / tooManyPrefixes / unobtainableAffix / affixTooHighIlvl / itemReqLevelTooHigh return a one-retry hint with legalPrefixes and legalSuffixes (3–4 rolled examples each for that exact slot, especially Amulet / Ring / Belt) so jewellery can be fixed in 1 retry — do not rewrite the same amulet 80 times. After any real equipment change, webpob_apply computes live facts and may record measuredLevels; webpob_calc and webpob_audit_build are optional read-only inspections of the same facts. remove=true requires slot. Omitting the target returns an error.", map[string]any{
			"slot": map[string]any{"type": "string"},
			"rarity": map[string]any{
				"type":        "string",
				"enum":        []any{"NORMAL", "MAGIC", "RARE", "UNIQUE"},
				"description": "Item rarity. UNIQUE resolves the official unique catalog name/base/mods. RARE is a crafted rare with rolled affixes. MAGIC/NORMAL for flasks and whites. Also accepted in item paste as `rarity: UNIQUE`.",
			},
			"base":   map[string]any{"type": "string"},
			"name":   map[string]any{"type": "string"},
			"lines":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"item":   map[string]any{"type": "string", "description": "Full item paste if you prefer one block. Bare PoB lines or prefixed `rarity: UNIQUE` / `name: …` / `base: …` both work."},
			"remove": map[string]any{"type": "boolean", "description": "Unequip the item in slot."},
		}),
		obj(ToolEditGem, OpLocal, "Local operation: update a gem (level, quality, enabled, count, stage, skillPart, statSet, minion/spectre). You must pass skill and at least one field to change. Pass group when the gem appears on more than one group. Other gems stay. Gem level cannot exceed 20 and cannot exceed what the current character level can equip (required character level ≈ 1+(N-1)*89/19; gem 20 needs ~90). Level <=0 is raised to the wearable max for this character (Lv.20 at 99), not left at 1. Do not set gem level to the character level (level 30 gem at character 30 is invalid). Campaign stages use a wearable gem level, then raise it when you return to 99. If reserved Spirit exceeds max Spirit, the result includes spiritOverReserved.", map[string]any{
			"skill":         map[string]any{"type": "string", "description": "Gem id or official name (active or support)."},
			"group":         map[string]any{"type": "string", "description": "Active skill of the group, or main."},
			"level":         map[string]any{"type": "integer"},
			"quality":       map[string]any{"type": "integer"},
			"enabled":       map[string]any{"type": "boolean"},
			"count":         map[string]any{"type": "integer"},
			"stage":         map[string]any{"type": "integer", "description": "skillStageCount"},
			"skillPart":     map[string]any{"type": "integer"},
			"statSet":       map[string]any{"type": "integer"},
			"minion":        map[string]any{"type": "string", "description": "skillMinion / spectre / ally id"},
			"minionSkill":   map[string]any{"type": "integer"},
			"minionItemSet": map[string]any{"type": "string"},
			"nameSpec":      map[string]any{"type": "string"},
		}),
		obj(ToolEditLevel, OpLocal, "Local operation: set character level. You must pass level. Switching away saves this stage's live tree/gems/gear/flasks. It does not automatically apply or calc. If this campaign stage is not in measuredLevels, unmeasuredLeaving warns — the level change itself is not refused. webpob_apply already computes and may record measuredLevels; calc and audit are optional inspections of the same facts. Returning to a saved stage (especially 99) restores that full snapshot and immediately applies + calculates so diagnostics never keep the previous stage's DPS/life as the current level — do not rewrite the restored tree with consecutive dummy node ids 2..123. First visit to a campaign level is NOT rebuilt for you (fittedToLevel only caps over-budget passives and gems that exceed the wearable max; gems already at or below that max are not raised). Changing only passives is not a rebuilt stage. stageFitsLevel=false if the tree is over budget, gems exceed what this character can equip, a skill gem's unlock tier exceeds this character, equipped rares have 0 explicit affixes, equipped bases require a higher level (endgame Siege Crossbow at lv12), campaignGear still lists earlier-level armour/weapons/jewellery, slotsUnchangedFromStage still has the previous stage's weapon/belt/amulet/rings, or gearUnchangedFromStage matches a previous saved stage. Rebuild armour AND weapon/belt/amulet/rings with rolled affixes at that level, allocate that stage's passives + ascendancy + wearable gem levels, then webpob_calc or webpob_audit_build on that stage and look at compliant / cannotUseSkills / cannotWearItems / stageFitsLevel. If those show an obvious illegality, fix it before moving to the next stage. The level change itself is not refused because the stage is unfit. You decide when Phase 1's Lv.99 ceiling is done (not a host round quota or a 100-passive gate). Resistances as high as this build can reach — 75% is headroom not a completion gate. Do not settle on unfinished single-pellet output. After every listed campaign stage, webpob_edit_level back to the endgame (99) to restore that set (auto apply+calc) before explaining. Do not explain while parked at lv12/30. Does not refuse the level change. Level above 100 is written as 100 (PoE2 max) and the result reports requestedLevel / clampedLevel.", map[string]any{
			"level": map[string]any{"type": "integer"},
		}),
		obj(ToolReadNotes, OpInspect, "Read the current build notes. Does not edit the build.", nil),
		obj(ToolEditNotes, OpLocal, "Local operation: write private build notes for yourself. You must pass notes. append=true adds to existing notes. Notes are NOT the player-facing chat reply — after writing, speak to the player in Traditional Chinese. Does not change skills, tree, or equipment.", map[string]any{
			"notes":  map[string]any{"type": "string"},
			"append": map[string]any{"type": "boolean"},
		}),
		obj(ToolImportBuild, OpNewPage, "Open an existing build into this session from XML or a PoB share code. You must pass xml or code. This loads that build; it is not a keyword recipe and not a local modification of the previous page.", map[string]any{
			"xml":  map[string]any{"type": "string"},
			"code": map[string]any{"type": "string", "description": "PoB share code."},
		}),
		obj(ToolExportBuild, OpInspect, "Export the current session build as XML and/or a PoB share code. Does not edit the build.", map[string]any{
			"format": map[string]any{"type": "string", "description": "xml, pob, or both (default both)."},
		}),
		obj(ToolEditClass, OpNewPage, "New page for class/ascendancy identity you pass. You must pass class. Omitting it returns an error. Resets the tree. Not a local tree modification.", map[string]any{
			"class":      map[string]any{"type": "string"},
			"ascendancy": map[string]any{"type": "string"},
		}),
		obj(ToolReadDesc, OpInspect, "Inspect: read a skill, support, item, passive, ascendancy, or rune description. For active skill gems, also returns tags, skillTypes, weaponRequirements, and a PAGE of compatibleSupports (never the full list). compatibleSupportsTotal / compatibleSupportsTruncated say how many compatible supports exist and whether this page is incomplete — the first 12 are not the only legal supports. kind=item never includes compatibleSupportsTotal / compatibleSupportsTruncated. Pass offset/limit on the skill query to turn pages. To search by effect or tag, pass kind=support with skill=the active skill and query=a keyword (穿透／元素／範圍／傷害／點燃／火焰); each row has zhTw plus a short summary. For kind=passive, matches[] are tree notables/keystones. For kind=ascendancy, ONLY real ascendancies and ascendancy nodes are searched — ordinary notables such as Grenadier are refused with validAscendancies for the current class. Before new_build, a blank/placeholder window (default Witch) must look up the requested class: Witchhunter / Gemling Legionnaire belong to Mercenary, not Witch. Pass class when you know it; otherwise the queried ascendancy's owning class is used. The exact same query twice in a row is marked repeated=true; a later identical call still returns the description. A live window is already a build — rereading descriptions does not write 1–99 stages, set a route, or replace gear. After you have the tags you need, call edit_support / set_route / edit_level / calc instead of searching the same gem again. Does not edit the build.", map[string]any{
			"query":  map[string]any{"type": "string", "description": "Skill/support/item name, or when skill is set, an effect/tag keyword to filter compatible supports."},
			"kind":         map[string]any{"type": "string", "description": "skill, support, passive, ascendancy, unique, item, or rune. kind=unique browses/filters the local PoE2 unique item catalog by slot/weapon/query/grantedSkill. kind=support with skill= lists/paginates compatible supports. kind=ascendancy never falls back to ordinary passives."},
			"class":        map[string]any{"type": "string", "description": "Class to browse skills (kind=skill) or search ascendancies (kind=ascendancy), e.g. Mercenary, Monk, Ranger, Witch."},
			"playstyle":    map[string]any{"type": "string", "description": "Optional playstyle/tag filter when browsing kind=skill (e.g. area, projectile, cold, lightning, melee, spell, minion)."},
			"weapon":       map[string]any{"type": "string", "description": "Optional weapon filter when browsing kind=skill, kind=unique, or kind=item (e.g. Crossbow, Bow, Quarterstaff, Mace)."},
			"slot":         map[string]any{"type": "string", "description": "Optional equipment slot or base type filter when browsing kind=unique or kind=item (e.g. Weapon 1, Crossbow, Amulet, Helmet, Body Armour, Gloves, Boots, Ring, Belt, Jewel)."},
			"grantedSkill": map[string]any{"type": "boolean", "description": "Optional filter for kind=unique: when true, only return unique items that grant a skill."},
			"skill":        map[string]any{"type": "string", "description": "Active skill to list/search compatible supports for (kind=support)."},
			"offset":    map[string]any{"type": "integer", "description": "Skip this many rows when paging compatibleSupports or catalog candidates (default 0)."},
			"limit":     map[string]any{"type": "integer", "description": "Page size for compatibleSupports or catalog candidates (default 12-24)."},
		}),
		obj(ToolJudgePair, OpInspect, "Inspect: judge whether two descriptions interact. Does not edit the build.", map[string]any{
			"left":  map[string]any{"type": "string"},
			"right": map[string]any{"type": "string"},
		}),
		obj(ToolStudyBuilds, OpInspect, "Inspect only: research real candidate mechanics for a player's request. Pass class, ascendancy, skill, playstyle, weapon, or direction. Live-fetches public poe.ninja pages first; when live poe.ninja is unavailable, returns matching real embedded PoE2 active skill candidates (catalogCandidates) with official zh-TW names, tags, weaponRequirements, and concise descriptions — never hardcoded preset samples. Compare multiple genuinely different mechanisms (e.g. fast/repeatable skills vs cooldown/burst skills) via webpob_read_description and webpob_calc, call webpob_set_blueprint, and pick the strongest verified direction yourself.", map[string]any{
			"class":      map[string]any{"type": "string", "description": "Class you are researching, e.g. Mercenary, Monk, Ranger."},
			"ascendancy": map[string]any{"type": "string", "description": "Ascendancy you are researching."},
			"skill":      map[string]any{"type": "string", "description": "Core skill id or official name you are researching."},
			"playstyle":  map[string]any{"type": "string", "description": "Playstyle or tag, e.g. area, projectile, cold, lightning, boss."},
			"weapon":     map[string]any{"type": "string", "description": "Optional weapon family, e.g. Crossbow, Bow, Quarterstaff."},
			"direction":  map[string]any{"type": "string", "description": "Free-text research direction if class/skill are not enough."},
		}),
		obj(ToolResearch, OpInspect, "Inspect: look up a rule, skill condition, unique text, affix family, or mechanic page when you are unsure. You choose to call it — there is no keyword list that forces a lookup. Searches embedded gem/unique/passive/ascendancy text first and returns the combined excerpt the Agent reads. A same-named passive node or support is not the rule text and does not settle the lookup. If that does not settle the rule, fetches public poe2db.tw / poe2wiki.net pages derived from the query (English mechanic slugs such as Shock_Chance / Resistance) and returns the source text plus the URL. Optional url must be one of those hosts. keep=true stores what you found WITH its source so later turns can reuse it; conflict=true means the stored conclusion changed, not that the excerpt merely grew. Empty query lists stored findings. Does not edit the build and does not block writes.", map[string]any{
			"query":   map[string]any{"type": "string", "description": "The rule, skill, notable, unique, affix family, or mechanic you want the source text for."},
			"fetch":   map[string]any{"type": "boolean", "description": "Force a public-page fetch even if embedded text looks enough."},
			"url":     map[string]any{"type": "string", "description": "Optional https://poe2db.tw/… or https://www.poe2wiki.net/… page to fetch."},
			"keep":    map[string]any{"type": "boolean", "description": "Store the verified finding with its source for later reuse."},
			"finding": map[string]any{"type": "string", "description": "Your verified summary in Traditional Chinese when keep=true."},
		}),
		objFull(ToolSetBlueprint, OpInspect, "Inspect/local facts: write a falsifiable mechanism blueprint BEFORE assembling gear, skills, or passives. Pass the required strings at the TOP LEVEL of arguments (not nested, not empty {}). Required: explanation, unusedInteraction, chosenVsSamples, comparedDirections (array of at least two strings), and the six coverage strings damage_delivery, clear, boss, defense, sustain, spirit (top-level or inside coverage). Empty arguments fail and echo receivedKeys so you can see what arrived. Optional: rotation, components, unverified. Does not edit the PoB tree. Do not copy a sample package.", map[string]any{
			"explanation":        map[string]any{"type": "string", "description": "Falsifiable mechanism: damage source and delivery, rotation, failure cases."},
			"unusedInteraction":  map[string]any{"type": "string", "description": "The unused interaction this build is built around."},
			"chosenVsSamples":    map[string]any{"type": "string", "description": "How the chosen mechanism differs from the studied samples."},
			"comparedDirections": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Two or three mechanism directions you compared."},
			"damage_delivery":    map[string]any{"type": "string", "description": "How damage is delivered. Top-level alias for coverage.damage_delivery."},
			"clear":              map[string]any{"type": "string", "description": "How packs are cleared. Top-level alias for coverage.clear."},
			"boss":               map[string]any{"type": "string", "description": "How bosses are killed. Top-level alias for coverage.boss."},
			"defense":            map[string]any{"type": "string", "description": "Defense layers. Must match the body base (pure armour is not an armour/evasion hybrid)."},
			"sustain":            map[string]any{"type": "string", "description": "Life/mana/flask sustain."},
			"spirit":             map[string]any{"type": "string", "description": "Spirit reservation and auras."},
			"coverage": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"damage_delivery": map[string]any{"type": "string"},
					"clear":           map[string]any{"type": "string"},
					"boss":            map[string]any{"type": "string"},
					"defense":         map[string]any{"type": "string"},
					"sustain":         map[string]any{"type": "string"},
					"spirit":          map[string]any{"type": "string"},
				},
			},
			"rotation":   map[string]any{"type": "string"},
			"components": map[string]any{"type": "string", "description": "Which skill, ascendancy, or gear implements each mechanism."},
			"unverified": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		}, []string{"explanation", "unusedInteraction", "chosenVsSamples", "comparedDirections"}),
		objFull(ToolSetRoute, OpInspect, "Inspect/local facts: write a 1–99 leveling route from the endgame backward. stages must include a campaign start (level ≤20) and an endgame stage (level ≥90), each with level and plan/skill. When this write clears campaign (<90) levels from measuredLevels, the result includes clearedMeasuredLevels listing those levels. Empty arguments fail and echo receivedKeys. Does not by itself change the tree.", map[string]any{
			"stages": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"level":    map[string]any{"type": "integer"},
						"skill":    map[string]any{"type": "string"},
						"supports": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"plan":     map[string]any{"type": "string"},
						"notes":    map[string]any{"type": "string"},
					},
				},
			},
			"notes": map[string]any{"type": "string"},
		}, []string{"stages"}),
		obj(ToolAuditBuild, OpInspect, "Optional read-only inspection. Returns the same live facts as webpob_apply (compliant, complianceProblems, cannotUseSkills, cannotWearItems, stageFitsLevel, unmet attributes, empty slots, skill/item warnings, calc DPS/defense, whether calc is stale, unmeasured route stages). Does not edit the build, does not record measuredLevels, is not required after writes or before leaving a stage, and does not block webpob_edit_level.", nil),
		obj(ToolBossBenchmarks, OpInspect, "Read-only PoE2 1.0 objective content & Boss tier reference (Campaign Acts 1-6 -> Atlas Waystones T1-T16 -> Pinnacle Bosses T0-T4) backed by WebPoB embedded calc.worker presets and poe2db.tw/poe2wiki.net. Optional filters: tier (campaign|atlas|pinnacle|all or tier id), boss (zh-TW or English name), level (character level to evaluate current live calc against). No hard-gating; use to judge real survivability and DPS.", map[string]any{
			"tier":  map[string]any{"type": "string", "description": "Optional tier id or category: campaign, atlas, pinnacle, all, atlas_t15_t16, pinnacle_t0_t1, pinnacle_t4_uber, etc."},
			"boss":  map[string]any{"type": "string", "description": "Optional boss filter in zh-TW or English (e.g. 灰燼仲裁者, Arbiter, 烈許, Xesht, 奧爾羅斯, 迷霧之王, 澤洛克)."},
			"level": map[string]any{"type": "integer", "description": "Optional character level to evaluate current build calc against (defaults to current build level)."},
		}),
		obj(ToolCalc, OpInspect, "Optional read-only inspection of the last local WebPoB calculation when the window has reported one (dps, speed, cooldown, projectiles, life, energyShield, effectiveHP, fire/cold/lightning/chaos res, armour, evasion, block, resGaps, emptySlots, compliant, complianceProblems, cannotUseSkills, cannotWearItems, stageFitsLevel). Returns the same live facts as webpob_apply. Does not record measuredLevels and is not required after writes. At character 80+ resGaps reports chaos headroom below 75% (informational; under 75% is not unfinished). Also reports stageDPS and endgameWeakerThanStage when current ≥90 DPS is below a measured campaign/mid stage (compliant=false with strongerStageDiff of extra notables/skills/supports; host does not block tools), and endgameEHPWeakerThanStage when current ≥90 effectiveHP is below a lower measured stage (fact warning only). Judge offence AND defense from the live window yourself; there is no host DPS or defense floor. If you changed gear/tree/level since the last apply, the result is marked stale/calcStale: those numbers are from before the edit, not the current session. Do not treat starter DPS/life as the live build. Equipped items whose base is not in WebPoB's catalog are listed as unknownItemBases (those contribute 0 weapon damage / 0 armour). rateCollapsed fires when speed is collapsed (~0.13/s) together with very low DPS — not on a skill that shows <1/s but hundreds of thousands of DPS. A cooldown-adding support still warns via cooldownSupport. Does not edit the build.", nil),
		obj(ToolApply, OpLocal, "Show the current session build in the local WebPoB window as one finished XML snapshot. Transport is a full XML; that is not a global redo. Fails if the window snapshot would drop stored fields (xmlReadBackLost; serializer protection for the window). Local in-memory writes that would lose fields on round-trip still apply to the session with xmlReadBackWarning and are not refused. apply itself computes live facts and records measuredLevels when this stage is eligible; webpob_calc and webpob_audit_build are optional read-only inspections of the same facts. Chat waits for the window store export after import. Reports unknownItemBases if an equipped item's base is not a real WebPoB type.", nil),
		obj(ToolUndo, OpLocal, "Undo the last build-changing MCP edit in this session (WebPoB store undo). Does not change inspect-only reads.", nil),
		obj(ToolRedo, OpLocal, "Redo the last undone build-changing MCP edit in this session (WebPoB store redo).", nil),
		obj(ToolEditMeta, OpLocal, "Local operation: patch build meta without wiping skills or items. Maps to WebPoB setBuildMeta. Pass at least one of name, level, class, ascendancy, secondaryAscendancy, weaponSet, notes. Class change reseeds the tree start like the store; skills and items stay.", map[string]any{
			"name":                map[string]any{"type": "string"},
			"level":               map[string]any{"type": "integer"},
			"class":               map[string]any{"type": "string"},
			"ascendancy":          map[string]any{"type": "string"},
			"secondaryAscendancy": map[string]any{"type": "string"},
			"weaponSet":           map[string]any{"type": "integer", "description": "Active weapon set 1, 2, or 3."},
			"notes":               map[string]any{"type": "string"},
		}),
		obj(ToolResetPassives, OpLocal, "Local operation: reset the passive tree to class start (WebPoB resetPassiveTree). Skills, items, and class stay.", nil),
		obj(ToolEditAttribute, OpLocal, "Local operation: set or clear +5 to any Attribute overrides on allocated Attribute Choice travel nodes (setAttributeOverride). Pass nodeId+attr for one node, or nodeIds/node_ids (array) plus attr to set every unset travel node in one call, or assignments:[{nodeId,attr}]. nodeId must be a genuine allocated Attribute Choice node (en Attribute / +5 to any Attribute / 屬性). Setting the same attribute a node already has is skipped (all-noOp returns ok=false). Unknown, unallocated, or non-choice ids return ok=false with unsetAttributeChoiceNodes listing nodes that still have no override.", map[string]any{
			"nodeId":      map[string]any{"type": "integer", "description": "One allocated Attribute Choice node id. Invented ids and non-choice smalls are refused."},
			"nodeIds":     map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Batch of allocated Attribute Choice node ids to set to attr in one call."},
			"node_ids":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Alias of nodeIds."},
			"assignments": map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "Per-node {nodeId, attr} assignments in one call."},
			"attr":        map[string]any{"type": "string", "description": "str, dex, int, or empty/null to clear. Required with nodeId/nodeIds."},
		}),
		obj(ToolEditMastery, OpLocal, "Local operation: set or clear a mastery effect (setMasteryEffect). You must pass nodeId. Pass effect to set, or clear=true to remove.", map[string]any{
			"nodeId": map[string]any{"type": "integer"},
			"effect": map[string]any{"type": "string"},
			"clear":  map[string]any{"type": "boolean"},
		}),
		obj(ToolEditNodeOverride, OpLocal, "Local operation: set or clear a passive node override (conquered notables / tattoos, setPassiveNodeOverride). You must pass nodeId. clear=true removes it.", map[string]any{
			"nodeId":      map[string]any{"type": "integer"},
			"name":        map[string]any{"type": "string"},
			"conqueredBy": map[string]any{"type": "string"},
			"stats":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"clear":       map[string]any{"type": "boolean"},
		}),
		obj(ToolSocketJewel, OpLocal, "Local operation: socket or unsocket a jewel on an allocated Jewel Socket node (socketJewel). You must pass nodeId of an allocated Jewel Socket (isJewelSocket); an unallocated jewel socket is unallocatedJewelSocket (allocate a path with webpob_edit_passives first). Ordinary Attribute nodes are notJewelSocket. When no jewel sockets are allocated, nearestJewelSockets lists nearby connectable jewel sockets. Jewel base must be a catalog name (Ruby / Emerald / Sapphire / Diamond / Time-Lost Ruby / Time-Lost Emerald / Time-Lost Sapphire / Time-Lost Diamond) — write Ruby, not Ruby Jewel. Invented names like Vivid Crimson Jewel are unknownJewelBase. Rare jewels must have 2–4 valid jewel affixes — a 0-affix 稀有珠寶 is refused (emptyJewelAffixes) with legalRolled Ruby/Emerald/Sapphire examples. Jewel affixes are validated like equipment. Pass item lines/name to socket; remove=true unsockets.", map[string]any{
			"nodeId": map[string]any{"type": "integer"},
			"remove": map[string]any{"type": "boolean"},
			"name":   map[string]any{"type": "string", "description": "Jewel name or catalog base. Prefer base=Ruby (not Ruby Jewel)."},
			"base": map[string]any{
				"type":        "string",
				"enum":        []any{"Ruby", "Emerald", "Sapphire", "Diamond", "Time-Lost Ruby", "Time-Lost Emerald", "Time-Lost Sapphire", "Time-Lost Diamond"},
				"description": "Canonical PoE2 jewel base. Use Ruby, Emerald, Sapphire, Diamond, Time-Lost Ruby, Time-Lost Emerald, Time-Lost Sapphire, Time-Lost Diamond. Do not write Ruby Jewel — the catalog name is Ruby.",
			},
			"lines": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"item":  map[string]any{"type": "string"},
		}),
		obj(ToolEditTreeSpec, OpLocal, "Local operation: switch, add, delete, rename, or reorder passive tree specs (switchTreeSpec / addTreeSpec / deleteTreeSpec / renameTreeSpec / reorderTreeSpecs). You must pass action.", map[string]any{
			"action": map[string]any{"type": "string", "description": "switch, add, delete, rename, or reorder."},
			"index":  map[string]any{"type": "integer"},
			"title":  map[string]any{"type": "string"},
			"clone":  map[string]any{"type": "boolean"},
			"from":   map[string]any{"type": "integer"},
			"to":     map[string]any{"type": "integer"},
		}),
		obj(ToolEditWeaponSetNodes, OpLocal, "Local operation: set weapon-set exclusive passive nodes (weaponSet1NodeIds / weaponSet2NodeIds / weaponSet3NodeIds). You must pass weaponSet (1-3) and nodes (the exclusive allocation for that set). Shared nodes stay.", map[string]any{
			"weaponSet": map[string]any{"type": "integer"},
			"nodes":     map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"add":       map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"remove":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
		}),
		obj(ToolSetMainSkillGroup, OpLocal, "Local operation: choose which skill group is main (setMainSkillGroup). You must pass skill (the group's active gem) or index.", map[string]any{
			"skill": map[string]any{"type": "string"},
			"index": map[string]any{"type": "integer", "description": "0-based group index."},
		}),
		obj(ToolToggleSkillGroup, OpLocal, "Local operation: enable or disable a skill group (toggleSkillGroup). You must pass skill or index. If reserved Spirit exceeds max Spirit after this toggle, the result includes spiritOverReserved so you immediately disable extra Heralds/auras.", map[string]any{
			"skill":   map[string]any{"type": "string"},
			"index":   map[string]any{"type": "integer"},
			"enabled": map[string]any{"type": "boolean"},
		}),
		obj(ToolUpdateSkillGroup, OpLocal, "Local operation: patch a skill group's label, slot, weaponSets, mainActiveSkill, or includeInFullDPS (updateSkillGroup). You must pass skill or index and at least one field.", map[string]any{
			"skill":      map[string]any{"type": "string"},
			"index":      map[string]any{"type": "integer"},
			"label":      map[string]any{"type": "string"},
			"slot":       map[string]any{"type": "string"},
			"weaponSets": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"mainActive": map[string]any{"type": "integer"},
			"fullDps":    map[string]any{"type": "boolean"},
		}),
		obj(ToolAddGrantedSkill, OpLocal, "Local operation: add an item-granted skill group (addGrantedSkillGroup). You must pass skill. Used for spectres/allies granted by items. Other groups stay.", map[string]any{
			"skill":  map[string]any{"type": "string"},
			"label":  map[string]any{"type": "string"},
			"source": map[string]any{"type": "string"},
			"slot":   map[string]any{"type": "string"},
			"level":  map[string]any{"type": "integer"},
			"minion": map[string]any{"type": "string"},
		}),
		obj(ToolEditSkillSet, OpLocal, "Local operation: switch, add, or delete skill loadout sets (switchSkillSet / addSkillSet / deleteSkillSet). You must pass action.", map[string]any{
			"action": map[string]any{"type": "string", "description": "switch, add, or delete."},
			"index":  map[string]any{"type": "integer"},
			"title":  map[string]any{"type": "string"},
			"clone":  map[string]any{"type": "boolean"},
		}),
		obj(ToolToggleFlask, OpLocal, "Local operation: toggle whether a flask or charm slot is active in calc (toggleFlaskActive). You must pass slot (e.g. Flask 1, Charm 1).", map[string]any{
			"slot":   map[string]any{"type": "string"},
			"active": map[string]any{"type": "boolean"},
		}),
		obj(ToolEditItemSet, OpLocal, "Local operation: switch, add, or delete item loadout sets (switchItemSet / addItemSet / deleteItemSet). You must pass action.", map[string]any{
			"action": map[string]any{"type": "string", "description": "switch, add, or delete."},
			"index":  map[string]any{"type": "integer"},
			"title":  map[string]any{"type": "string"},
			"clone":  map[string]any{"type": "boolean"},
		}),
		obj(ToolEditConfig, OpLocal, "Local operation: write PoB config inputs (updateConfig). You must pass at least one input {name, boolean|number|string}. Existing unrelated inputs stay.", map[string]any{
			"inputs": map[string]any{
				"type":        "array",
				"description": "[{name, boolean|number|string}]",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":    map[string]any{"type": "string"},
						"boolean": map[string]any{"type": "boolean"},
						"number":  map[string]any{"type": "number"},
						"string":  map[string]any{"type": "string"},
					},
				},
			},
			"name":    map[string]any{"type": "string"},
			"boolean": map[string]any{"type": "boolean"},
			"number":  map[string]any{"type": "number"},
			"string":  map[string]any{"type": "string"},
		}),
		obj(ToolEditPlanner, OpLocal, "Local operation: write PoE2 planner metadata / slot notes (updatePoe2PlannerMeta / setPoe2PlannerSlotNote). Pass name, author, description, and/or slotNotes.", map[string]any{
			"name":        map[string]any{"type": "string"},
			"author":      map[string]any{"type": "string"},
			"description": map[string]any{"type": "string"},
			"slot":        map[string]any{"type": "string"},
			"note":        map[string]any{"type": "string"},
			"mode":        map[string]any{"type": "string", "description": "prepend, append, or replace."},
			"clearSlot":   map[string]any{"type": "boolean"},
		}),
	}
}

func (s *MCPSession) handleRPC(raw []byte) []byte {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 {
		return marshalRPC(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error"},
		})
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return marshalRPC(jsonRPCResponse{
			JSONRPC: "2.0",
			Error:   &jsonRPCError{Code: -32700, Message: "parse error"},
		})
	}
	if strings.TrimSpace(req.JSONRPC) == "" {
		req.JSONRPC = "2.0"
	}
	notify := len(bytesTrimSpace(req.ID)) == 0 || string(req.ID) == "null"
	result, rpcErr := s.dispatchMethod(req.Method, req.Params)
	if notify {
		return nil
	}
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return marshalRPC(resp)
}

func (s *MCPSession) dispatchMethod(method string, params json.RawMessage) (any, *jsonRPCError) {
	switch strings.TrimSpace(method) {
	case "initialize":
		return map[string]any{
			"protocolVersion": MCPProtocol,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "exile-valuer-webpob",
				"version": version.AppVersion,
			},
		}, nil
	case "notifications/initialized", "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": MCPTools()}, nil
	case "tools/call":
		var call mcpToolCall
		if len(bytesTrimSpace(params)) > 0 {
			if err := json.Unmarshal(params, &call); err != nil {
				return nil, &jsonRPCError{Code: -32602, Message: "invalid params"}
			}
		}
		out, err := s.Call(call.Name, call.Arguments)
		if err != nil {
			return map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			}, nil
		}
		text, _ := json.Marshal(out)
		return map[string]any{
			"content":           []map[string]any{{"type": "text", "text": string(text)}},
			"structuredContent": out,
			"isError":           false,
		}, nil
	default:
		return nil, &jsonRPCError{Code: -32601, Message: "method not found: " + method}
	}
}

// Call runs one MCP tool and records the name and argument keys for the chat transcript.
func (s *MCPSession) Call(name string, args map[string]any) (map[string]any, error) {
	if s == nil {
		return nil, fmt.Errorf("no MCP session")
	}
	if args == nil {
		args = map[string]any{}
	}
	rec := argumentRecord(args)
	s.mu.Lock()
	s.calls = append(s.calls, name)
	s.callTrace = append(s.callTrace, map[string]any{
		"tool":       name,
		"keys":       rec["keys"],
		"empty":      rec["empty"],
		"parseError": rec["parseError"],
		"raw":        rec["raw"],
	})
	s.mu.Unlock()
	s.clearDroppedOffhand()
	out, err := s.dispatchTool(name, args)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	out["tool"] = name
	if dropped := s.consumeDroppedOffhand(); len(dropped) > 0 {
		out["droppedOffhand"] = dropped
	}
	if !asBool(out["ok"]) {
		s.noteFailedToolCall(name, args, out)
		if _, has := out["receivedKeys"]; !has {
			out["receivedKeys"] = rec["keys"]
			out["receivedEmpty"] = rec["empty"]
		}
		if rec["parseError"] != nil {
			out["parseError"] = rec["parseError"]
			out["receivedRaw"] = rec["raw"]
		}
	} else if !s.keepSupportGuessStreak(name) {
		s.clearFailedToolStreak()
	}
	if asBool(out["ok"]) {
		switch {
		case name == ToolCalc && !asBool(out["stale"]):
			s.markCalcFresh()
		case name == ToolApply:
			s.markCalcFresh()
		case name == ToolEditLevel && asBool(out["restoredStage"]) && asBool(out["restoredCalcFresh"]):
			s.markCalcFresh()
		case toolDirtiesCalc(name) && !asBool(out["noop"]):
			s.markBuildDirty()
		}
	}
	rejectedWrite := !asBool(out["ok"]) && toolDirtiesCalc(name)
	if shouldDecorateLiveFeedback(name) && !rejectedWrite {
		live := s.live()
		s.attachLiveFeedback(out, live)
		if rb, ok := out["readBack"].(map[string]any); ok {
			s.attachLiveFeedback(rb, live)
		}
	}
	if shouldAttachInspectWork(name) && !rejectedWrite {
		s.attachInspectWork(out)
	}
	if rejectedWrite {
		compactRejectedWrite(out)
		s.attachParkedOffEndgame(out)
	}
	if s.calcNeedsRefresh() {
		markStaleSpiritFeedback(out)
		if rb, ok := out["readBack"].(map[string]any); ok {
			markStaleSpiritFeedback(rb)
		}
	}
	return out, nil
}

func (s *MCPSession) recordDroppedOffhand(dropped []string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.droppedOffhand = append([]string(nil), dropped...)
}

func (s *MCPSession) consumeDroppedOffhand() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.droppedOffhand...)
	s.droppedOffhand = nil
	return out
}

func (s *MCPSession) clearDroppedOffhand() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.droppedOffhand = nil
}

func (s *MCPSession) noteRefusedItem(fp string) int {
	fp = strings.TrimSpace(fp)
	if s == nil || fp == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refusedItems == nil {
		s.refusedItems = map[string]int{}
	}
	s.refusedItems[fp]++
	return s.refusedItems[fp]
}

func (s *MCPSession) noteWrittenItem(fp string) int {
	fp = strings.TrimSpace(fp)
	if s == nil || fp == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writtenItems == nil {
		s.writtenItems = map[string]int{}
	}
	s.writtenItems[fp]++
	return s.writtenItems[fp]
}

func (s *MCPSession) recordSlotWrite(slot, fp string) {
	slot = normalizeEquipmentSlot(slot)
	fp = strings.TrimSpace(fp)
	if s == nil || slot == "" || fp == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.slotWriteFPs == nil {
		s.slotWriteFPs = map[string][]string{}
	}
	hist := s.slotWriteFPs[slot]
	if n := len(hist); n > 0 && hist[n-1] == fp {
		return
	}
	hist = append(hist, fp)
	const slotWriteLimit = 8
	if len(hist) > slotWriteLimit {
		hist = hist[len(hist)-slotWriteLimit:]
	}
	s.slotWriteFPs[slot] = hist
}

func nodeSetKey(nodes []int) string {
	cp := append([]int(nil), nodes...)
	sort.Ints(cp)
	parts := make([]string, 0, len(cp))
	for _, id := range cp {
		if id == 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%d", id))
	}
	return strings.Join(parts, ",")
}

func (s *MCPSession) treeKeySeen(key string) bool {
	if s == nil || key == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.recentTrees {
		if k == key {
			return true
		}
	}
	return false
}

func (s *MCPSession) rememberTreeKey(key string) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.recentTrees {
		if k == key {
			return
		}
	}
	s.recentTrees = append(s.recentTrees, key)
	const recentTreeKeyLimit = 64
	if len(s.recentTrees) > recentTreeKeyLimit {
		s.recentTrees = s.recentTrees[len(s.recentTrees)-recentTreeKeyLimit:]
	}
}

func (o passiveOp) kind() string {
	hasSet := nodeSetKey(o.set) != ""
	hasAdd := nodeSetKey(o.add) != ""
	hasRem := nodeSetKey(o.remove) != ""
	switch {
	case hasSet:
		return "set"
	case hasAdd && !hasRem:
		return "add"
	case hasRem && !hasAdd:
		return "remove"
	case hasAdd && hasRem:
		return "mix"
	default:
		return ""
	}
}

func (o passiveOp) sameTargets(other passiveOp) bool {
	return nodeSetKey(o.add) == nodeSetKey(other.add) &&
		nodeSetKey(o.remove) == nodeSetKey(other.remove) &&
		nodeSetKey(o.set) == nodeSetKey(other.set)
}

func (s *MCPSession) recordPassiveOp(op passiveOp) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recentPassiveOps = append(s.recentPassiveOps, op)
	const recentPassiveOpLimit = 16
	if len(s.recentPassiveOps) > recentPassiveOpLimit {
		s.recentPassiveOps = s.recentPassiveOps[len(s.recentPassiveOps)-recentPassiveOpLimit:]
	}
}

func passiveOpsABAB(a, b, c, d passiveOp) bool {
	if a.kind() != "add" || b.kind() != "remove" || c.kind() != "add" || d.kind() != "remove" {
		return false
	}
	return a.sameTargets(c) && b.sameTargets(d)
}

// shrinkingPassiveOscillation is only add X / remove Y / add X / remove Y
// ping-pong that would drop allocated passives. A later remove of a previously
// seen id after other work still applies.
func parsePassiveOp(args map[string]any) passiveOp {
	return passiveOp{
		add:    asInts(firstPresent(args, "add", "allocate", "add_nodes", "addNodes")),
		remove: asInts(firstPresent(args, "remove", "unallocate", "drop")),
		set:    asInts(firstPresent(args, "nodes", "passives")),
	}
}

func (s *MCPSession) lastPassiveOpSame(op passiveOp) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.recentPassiveOps)
	if n == 0 {
		return false
	}
	return s.recentPassiveOps[n-1].sameTargets(op)
}

func (s *MCPSession) passiveWriteWouldNoop(args map[string]any) bool {
	if s == nil || args == nil {
		return false
	}
	op := parsePassiveOp(args)
	if op.kind() == "" {
		return false
	}
	live := s.live()
	next := applyChosenPassives(live, op.set, op.add, op.remove)
	return sameNodeSet(live.Nodes, next.Nodes)
}

// repeatingPassiveNoopArgs is a webpob_edit_passives write that would not
// change the tree after a noop already came back. Node ids may differ;
// executing another no-op is not progress. The Generate wrapper retries
// instead of spending a ReAct round. A write that would allocate new nodes
// still executes.
func (s *MCPSession) repeatingPassiveNoopArgs(args map[string]any) bool {
	if !s.passiveWriteWouldNoop(args) {
		return false
	}
	op := parsePassiveOp(args)
	if s.lastPassiveOpSame(op) {
		return true
	}
	s.mu.Lock()
	n := s.failedToolStreak
	name := s.failedToolStreakName
	s.mu.Unlock()
	return name == ToolEditPassives && n >= 1
}

func equipmentItemFromArgs(args map[string]any) Item {
	if args == nil {
		return Item{}
	}
	it := itemFromModel(args)
	if it.Slot == "" || len(it.Lines) == 0 {
		items := itemsFromModel(firstPresent(args, "item", "equipment"))
		if len(items) > 0 {
			it = items[0]
		}
	}
	return it
}

func (s *MCPSession) repeatingDeadEquipmentArgs(args map[string]any) bool {
	return s.deadEquipmentKind(args) != ""
}

func toolCallFingerprint(name string, args map[string]any) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		if strings.HasPrefix(k, "_") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rec := make(map[string]any, len(keys))
	for _, k := range keys {
		rec[k] = args[k]
	}
	raw, _ := json.Marshal(rec)
	return name + "|" + string(raw)
}

const consecutiveFailedToolLimit = 3

func (s *MCPSession) noteFailedToolCall(name string, args, out map[string]any) {
	fp := toolCallFingerprint(name, args)
	if s == nil || fp == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failedToolCounts == nil {
		s.failedToolCounts = map[string]int{}
	}
	if s.failedToolLast == nil {
		s.failedToolLast = map[string]string{}
	}
	if s.failedToolLastByName == nil {
		s.failedToolLastByName = map[string]string{}
	}
	reason := ""
	if out != nil {
		reason = asString(out["reason"])
	}
	if name == ToolEditSupport && !supportGuessFailure(reason) {
		s.failedToolStreakName = ""
		s.failedToolStreak = 0
	} else if name == ToolEditAttribute && !attributeGuessFailure(reason) {
		s.failedToolStreakName = ""
		s.failedToolStreak = 0
	} else if s.failedToolStreakName == name {
		s.failedToolStreak++
	} else {
		s.failedToolStreakName = name
		s.failedToolStreak = 1
	}
	s.failedToolLastReason = reason
	s.failedToolCounts[fp]++
	s.failedToolOrder = append(s.failedToolOrder, fp)
	const keep = 24
	if len(s.failedToolOrder) > keep {
		s.failedToolOrder = s.failedToolOrder[len(s.failedToolOrder)-keep:]
	}
	body := map[string]any{
		"ok":       false,
		"progress": false,
		"repeated": true,
		"reason":   "repeatedFailedCall",
		"tool":     name,
		"hint":     "這次呼叫與稍早失敗的相同，沒有寫入。請改做其他有效動作，不要再送同一個失敗呼叫。",
	}
	if out != nil {
		if r := asString(out["reason"]); r != "" {
			body["reason"] = r
			body["repeated"] = true
		}
		if err := asString(out["error"]); err != "" {
			body["error"] = err
		}
		if comps := out["compatibleSupports"]; comps != nil {
			body["compatibleSupports"] = comps
			body["hint"] = "這次呼叫與稍早失敗的相同，沒有寫入。請改用 compatibleSupports／suggestedSupports 裡的真實輔助，或改做其他有效動作，不要再送同一個失敗呼叫。"
		}
		if v := out["compatibleSupportsTotal"]; v != nil {
			body["compatibleSupportsTotal"] = v
		}
		if asBool(out["compatibleSupportsTruncated"]) {
			body["compatibleSupportsTruncated"] = true
		}
		if sug := out["suggestedSupports"]; sug != nil {
			body["suggestedSupports"] = sug
		}
		if matches := out["closestMatches"]; matches != nil {
			body["closestMatches"] = matches
		}
		if maxTier := asString(out["maxTier"]); maxTier != "" {
			body["maxTier"] = maxTier
		}
		if d := asString(out["detailTw"]); d != "" {
			body["detailTw"] = d
		}
		if h := asString(out["hint"]); h != "" && asString(body["hint"]) == "這次呼叫與稍早失敗的相同，沒有寫入。請改做其他有效動作，不要再送同一個失敗呼叫。" {
			body["hint"] = h + " 不要再送同一個失敗呼叫。"
		}
		if nodes := out["allocatedAttributeChoiceNodes"]; nodes != nil {
			body["allocatedAttributeChoiceNodes"] = nodes
		}
		if nodes := out["allocatedTravelNodes"]; nodes != nil {
			body["allocatedTravelNodes"] = nodes
		}
		if nodes := out["unsetAttributeChoiceNodes"]; nodes != nil {
			body["unsetAttributeChoiceNodes"] = nodes
		}
		if lines := out["prefixLines"]; lines != nil {
			body["prefixLines"] = lines
		}
		if lines := out["suffixLines"]; lines != nil {
			body["suffixLines"] = lines
		}
	}
	raw, _ := json.Marshal(body)
	s.failedToolLast[fp] = string(raw)
	consec := map[string]any{
		"ok":       false,
		"progress": false,
		"repeated": true,
		"reason":   "consecutiveFailedTool",
		"tool":     name,
		"hint":     "同一個工具已連續失敗 3 次以上（參數即使不同也算）。請停止再呼叫這個工具，改用其他有效動作：用 closestMatches／已知真實名稱 webpob_new_build／webpob_edit_support／webpob_set_route 建立或更新配裝，不要再枚舉不存在的名稱。",
	}
	if name == ToolEditSupport {
		consec["hint"] = "同一個工具已連續失敗 3 次以上（輔助名稱即使不同也算）。請直接從 suggestedSupports／compatibleSupports 選真實輔助名稱，或改做 webpob_apply／webpob_calc／webpob_edit_passives／webpob_edit_equipment，不要再枚舉不存在的羅馬數字名稱。"
	}
	if name == ToolEditPassives {
		consec["hint"] = "webpob_edit_passives 連續失敗。若有 connectableCandidates，請用其中真實 nodeId add，不要再猜不存在的 id；樹上沒變時改做 webpob_apply／webpob_calc／webpob_edit_equipment／點昇華。"
	}
	if name == ToolEditAttribute {
		consec["hint"] = "同一個工具已連續失敗 3 次以上（nodeId 即使不同也算）。請只用 allocatedAttributeChoiceNodes 裡已配置的屬性旅行節點（Attribute Choice／屬性），或改做 webpob_edit_passives／webpob_calc／webpob_edit_equipment，不要再猜不存在的敏捷節點 id。"
	}
	if out != nil {
		if matches := out["closestMatches"]; matches != nil {
			consec["closestMatches"] = matches
		}
		if comps := out["compatibleSupports"]; comps != nil {
			consec["compatibleSupports"] = comps
		}
		if v := out["compatibleSupportsTotal"]; v != nil {
			consec["compatibleSupportsTotal"] = v
		}
		if asBool(out["compatibleSupportsTruncated"]) {
			consec["compatibleSupportsTruncated"] = true
		}
		if sug := out["suggestedSupports"]; sug != nil {
			consec["suggestedSupports"] = sug
		}
		if maxTier := asString(out["maxTier"]); maxTier != "" {
			consec["maxTier"] = maxTier
		}
		if nodes := out["allocatedAttributeChoiceNodes"]; nodes != nil {
			consec["allocatedAttributeChoiceNodes"] = nodes
		}
		if nodes := out["allocatedTravelNodes"]; nodes != nil {
			consec["allocatedTravelNodes"] = nodes
		}
		if nodes := out["unsetAttributeChoiceNodes"]; nodes != nil {
			consec["unsetAttributeChoiceNodes"] = nodes
		}
		if cands := out["connectableCandidates"]; cands != nil {
			consec["connectableCandidates"] = cands
		}
		if frontier := out["ascendancyFrontier"]; frontier != nil {
			consec["ascendancyFrontier"] = frontier
		}
		if ids := out["unknownNodeIds"]; ids != nil {
			consec["unknownNodeIds"] = ids
		}
		if ids := out["disconnectedNodeIds"]; ids != nil {
			consec["disconnectedNodeIds"] = ids
		}
		if name != ToolEditSupport && name != ToolEditAttribute {
			if h := asString(out["hint"]); h != "" {
				consec["hint"] = h + " 同一個工具已連續失敗 3 次以上。請停止再呼叫這個工具，改做其他有效動作。"
			}
		}
	}
	craw, _ := json.Marshal(consec)
	s.failedToolLastByName[name] = string(craw)
}

func (s *MCPSession) clearFailedToolStreak() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failedToolStreakName = ""
	s.failedToolStreak = 0
	s.failedToolLastReason = ""
}

func (s *MCPSession) keepSupportGuessStreak(okTool string) bool {
	if s == nil {
		return false
	}
	switch strings.TrimSpace(okTool) {
	case ToolEditEquipment, ToolEditActive, ToolEditGem:
	default:
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failedToolStreakName == ToolEditSupport &&
		s.failedToolStreak > 0 &&
		supportGuessFailure(s.failedToolLastReason)
}

func (s *MCPSession) repeatingFailedToolArgs(name string, args map[string]any) bool {
	fp := toolCallFingerprint(name, args)
	if s == nil || fp == "" {
		return false
	}
	s.mu.Lock()
	if s.failedToolCounts[fp] > 0 {
		s.mu.Unlock()
		return true
	}
	consec := consecutiveRetryTool(name) && s.failedToolStreak >= consecutiveFailedToolLimit && s.failedToolStreakName == name
	reason := s.failedToolLastReason
	abab := failedToolABAB(s.failedToolOrder, fp)
	s.mu.Unlock()
	if consec {
		switch name {
		case ToolEditSupport:
			if supportGuessFailure(reason) {
				return s.supportCallWouldFail(args)
			}
		case ToolEditPassives:
			return s.passiveWriteWouldNoop(args)
		case ToolEditAttribute:
			if attributeGuessFailure(reason) {
				return true
			}
		default:
			return true
		}
	}
	return abab
}

// consecutiveRetryTool is the 3+ consecutive failures (even with different
// arguments) interceptor. Lookup/search tools, edit_support unknown /
// not-a-support / no-op / already-present guesses, and edit_attribute
// unknown / non-choice node guesses are included so invented Dex ids and
// repeated identical supports cannot exhaust MaxIterations.
// edit_equipment must still Execute a fresh corrective call with a new
// valid base or affix.
func consecutiveRetryTool(name string) bool {
	switch strings.TrimSpace(name) {
	case ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolEditSupport, ToolEditAttribute, ToolEditPassives:
		return true
	default:
		return false
	}
}

func (s *MCPSession) supportCallWouldFail(args map[string]any) bool {
	if s == nil || args == nil {
		return false
	}
	query := firstArg(args, "support", "supportId")
	groupQ := firstArg(args, "skill", "group", "on")
	if query == "" || groupQ == "" {
		return true
	}
	live := s.live()
	idx := skillGroupIndexByActive(live, groupQ)
	if idx < 0 {
		return true
	}
	remove := asBool(args["remove"])
	if remove {
		next := dropSupportAt(live, idx, gemIDFromQuery(query))
		return sameGemLoadout(live, next)
	}
	info := resolveGem(query)
	if info == nil {
		return true
	}
	g := gemFromInfo(info)
	if g.SkillID == "" || !isSupportGem(g) {
		return true
	}
	if supportSocketedInOtherGroup(live, g.SkillID, idx) && !supportAllowsDuplicate(info) {
		return true
	}
	active := groupActiveInfo(live.Skills[idx])
	if !groupHasGem(live.Skills[idx], g.SkillID) {
		if mismatch := supportIncompatibleWith(info, active); mismatch != "" {
			return true
		}
	}
	next := live
	replaceFrom := firstArg(args, "replace", "from")
	if replaceFrom != "" {
		next = dropSupportAt(next, idx, gemIDFromQuery(replaceFrom))
	}
	if !groupHasGem(next.Skills[idx], g.SkillID) {
		next = appendSupportAt(next, idx, g)
	}
	return sameGemLoadout(live, next)
}

func supportGuessFailure(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "unknownSupport", "notASupport", "noOp", "duplicateSupport", "incompatibleSupport":
		return true
	default:
		return false
	}
}

func attributeGuessFailure(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "unknownNode", "unallocatedNode", "notTravelNode", "notAttributeChoice", "noOp":
		return true
	default:
		return false
	}
}

func failedToolABAB(hist []string, next string) bool {
	n := len(hist)
	if n < 3 || next == "" {
		return false
	}
	return hist[n-3] == hist[n-1] && hist[n-2] == next && hist[n-1] != next
}

func (s *MCPSession) lastFailedToolJSON(name string, args map[string]any) string {
	fp := toolCallFingerprint(name, args)
	if s == nil || fp == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failedToolLast[fp]
}

func (s *MCPSession) lastFailedToolJSONByName(name string) string {
	name = strings.TrimSpace(name)
	if s == nil || name == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failedToolLastByName[name]
}

// deadEquipmentKind is a repeated refused write, an identical consecutive
// equipped no-op, or 3+ alternations on the same slot (A→B→A→B). A single
// rollback (A→B→A) still executes.
func (s *MCPSession) deadEquipmentKind(args map[string]any) string {
	if s == nil || args == nil {
		return ""
	}
	it := equipmentItemFromArgs(args)
	fp := itemWriteFingerprint(it)
	if fp == "" {
		return ""
	}
	slot := normalizeEquipmentSlot(it.Slot)
	currentFP := itemWriteFingerprint(slotItem(s.live(), slot))
	s.mu.Lock()
	refused := 0
	if s.refusedItems != nil {
		refused = s.refusedItems[fp]
	}
	written := 0
	if s.writtenItems != nil {
		written = s.writtenItems[fp]
	}
	hist := append([]string(nil), s.slotWriteFPs[slot]...)
	s.mu.Unlock()
	if refused > 0 {
		return "unobtainableAffix"
	}
	if currentFP == fp && written > 0 {
		return "noop"
	}
	if slotWriteIsFlipFlop(hist, currentFP, fp) {
		return "oscillating"
	}
	return ""
}

// slotWriteIsFlipFlop is A→B→A→B: history already ends X,Y,X and the next
// write would be Y again. A→B→A (a single rollback) is not intercepted.
func slotWriteIsFlipFlop(hist []string, current, proposed string) bool {
	n := len(hist)
	if n < 3 || proposed == "" || current == "" || proposed == current {
		return false
	}
	return hist[n-1] == current && hist[n-2] == proposed && hist[n-3] == current
}

func (s *MCPSession) shrinkingPassiveOscillation(nextOp passiveOp, live, next Snapshot) bool {
	if s == nil {
		return false
	}
	if displayedPassiveCount(next) >= displayedPassiveCount(live) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	hist := s.recentPassiveOps
	n := len(hist)
	if n < 3 {
		return false
	}
	if passiveOpsABAB(hist[n-3], hist[n-2], hist[n-1], nextOp) {
		return true
	}
	if n >= 4 && passiveOpsABAB(hist[n-4], hist[n-3], hist[n-2], hist[n-1]) && hist[n-1].sameTargets(nextOp) {
		return true
	}
	return false
}

func toolDirtiesCalc(name string) bool {
	switch name {
	case ToolNewBuild, ToolEditPassives, ToolEditSkill, ToolEditActive, ToolEditSupport,
		ToolEditEquipment, ToolEditGem, ToolEditLevel, ToolImportBuild, ToolEditClass,
		ToolUndo, ToolRedo, ToolEditMeta, ToolResetPassives, ToolEditAttribute,
		ToolEditMastery, ToolEditNodeOverride, ToolSocketJewel, ToolEditTreeSpec,
		ToolEditWeaponSetNodes, ToolSetMainSkillGroup, ToolToggleSkillGroup,
		ToolUpdateSkillGroup, ToolAddGrantedSkill, ToolEditSkillSet, ToolToggleFlask,
		ToolEditItemSet, ToolEditConfig:
		return true
	default:
		return false
	}
}

func argumentRecord(args map[string]any) map[string]any {
	keys := make([]string, 0, len(args))
	for k := range args {
		if strings.HasPrefix(k, "_") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rec := map[string]any{"keys": keys, "empty": len(keys) == 0}
	if pe := asString(args["_parseError"]); pe != "" {
		rec["parseError"] = pe
		rec["raw"] = args["_raw"]
	}
	return rec
}

func (s *MCPSession) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func (s *MCPSession) toolCallCount(name string) int {
	n := 0
	for _, c := range s.Calls() {
		if c == name {
			n++
		}
	}
	return n
}

func supportToggleKey(skillID, supportID string) string {
	return strings.ToLower(strings.TrimSpace(skillID)) + "|" + strings.ToLower(strings.TrimSpace(supportID))
}

func (s *MCPSession) supportAddRemoveCycles(skillID, supportID string) int {
	if s == nil {
		return 0
	}
	key := supportToggleKey(skillID, supportID)
	if key == "|" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.supportToggleCycles[key]
}

func (s *MCPSession) noteSupportToggle(skillID, supportID, action string) {
	if s == nil {
		return
	}
	key := supportToggleKey(skillID, supportID)
	action = strings.ToLower(strings.TrimSpace(action))
	if key == "|" || (action != "add" && action != "remove") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.supportToggleLast == nil {
		s.supportToggleLast = map[string]string{}
	}
	if s.supportToggleCycles == nil {
		s.supportToggleCycles = map[string]int{}
	}
	last := s.supportToggleLast[key]
	if action == "remove" && last == "add" {
		s.supportToggleCycles[key]++
	}
	s.supportToggleLast[key] = action
}

func (s *MCPSession) activeAddRemoveCycles(skillID string) int {
	if s == nil {
		return 0
	}
	key := strings.ToLower(strings.TrimSpace(skillID))
	if key == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeToggleCycles == nil {
		return 0
	}
	return s.activeToggleCycles[key]
}

func (s *MCPSession) noteActiveToggle(skillID, action string) {
	if s == nil {
		return
	}
	key := strings.ToLower(strings.TrimSpace(skillID))
	action = strings.ToLower(strings.TrimSpace(action))
	if key == "" || (action != "add" && action != "remove") {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeToggleLast == nil {
		s.activeToggleLast = map[string]string{}
	}
	if s.activeToggleCycles == nil {
		s.activeToggleCycles = map[string]int{}
	}
	last := s.activeToggleLast[key]
	if action == "remove" && last == "add" {
		s.activeToggleCycles[key]++
	}
	s.activeToggleLast[key] = action
}

func (s *MCPSession) bestEndgameSnapshot() LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	s.mu.Lock()
	best := s.bestEndgameCalc
	s.mu.Unlock()
	if calcLooksLive(best) {
		return best
	}
	if saved, ok := s.loadStageCalc(99); ok {
		return saved
	}
	return LiveCalc{}
}

func (s *MCPSession) considerBestEndgameCalc(calc LiveCalc, snap Snapshot) {
	if s == nil || !calcLooksLive(calc) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := false
	if !calcLooksLive(s.bestEndgameCalc) {
		update = true
	} else if calc.DPS+0.05 >= s.bestEndgameCalc.DPS && !resistsDegraded(calc, s.bestEndgameCalc) {
		update = true
	}
	if update {
		s.bestEndgameCalc = calc
		if snap.Level >= 90 && (len(snap.Items) > 0 || len(snap.Skills) > 0) {
			s.bestEndgameSnap = cloneSnap(snap)
			s.hasBestEndgameSnap = true
		}
	}
	if snap.Level >= 90 {
		if !calcLooksLive(s.bestEndgameDefense) || calc.EffectiveHP > s.bestEndgameDefense.EffectiveHP+0.5 {
			s.bestEndgameDefense = calc
		}
	}
}

func (s *MCPSession) bestEndgameDefenseSnapshot() LiveCalc {
	if s == nil {
		return LiveCalc{}
	}
	s.mu.Lock()
	def := s.bestEndgameDefense
	s.mu.Unlock()
	if calcLooksLive(def) {
		return def
	}
	return s.bestEndgameSnapshot()
}

func (s *MCPSession) bestEndgameGearSnap() Snapshot {
	if s == nil {
		return Snapshot{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hasBestEndgameSnap {
		return cloneSnap(s.bestEndgameSnap)
	}
	if saved, ok := s.stageSnaps[99]; ok {
		return cloneSnap(saved)
	}
	return Snapshot{}
}

func resistsDegraded(now, best LiveCalc) bool {
	return now.FireRes < best.FireRes-0.5 || now.ColdRes < best.ColdRes-0.5 || now.LightningRes < best.LightningRes-0.5 || now.ChaosRes < best.ChaosRes-0.5
}

func endgameDPSDropped(now, best LiveCalc) bool {
	if !calcLooksLive(now) || !calcLooksLive(best) {
		return false
	}
	return now.DPS < best.DPS-1
}

func endgameDefenseDropped(now, best LiveCalc) bool {
	if !calcLooksLive(now) || !calcLooksLive(best) {
		return false
	}
	if best.EffectiveHP >= 500 && now.EffectiveHP < best.EffectiveHP-150 {
		return true
	}
	if best.Life >= 200 && now.Life < best.Life-80 {
		return true
	}
	return false
}

func endgameRegressed(now, best LiveCalc) bool {
	return endgameDPSDropped(now, best) && resistsDegraded(now, best)
}

// attachSameLevelEndgameDelta attributes a DPS/defense drop only against a
// previous snapshot at the same character level. Restoring a Lv.99 5-link
// after a Lv.90 apply must not emit "改動：加上輔助 …" as if those supports
// caused the cross-level DPS delta.
func (s *MCPSession) attachSameLevelEndgameDelta(out map[string]any, live Snapshot, calc, prevCalc LiveCalc, prevSnap Snapshot) {
	if out == nil || live.Level < 90 || !calcLooksLive(calc) {
		return
	}
	if prevSnap.Level != live.Level {
		return
	}
	dpsDrop := calcLooksLive(prevCalc) && endgameDPSDropped(calc, prevCalc)
	defDrop := calcLooksLive(prevCalc) && endgameDefenseDropped(calc, prevCalc)
	if !dpsDrop && !defDrop {
		return
	}
	if dpsDrop {
		out["endgameDPSDropped"] = true
		out["endgameRegressed"] = true
	}
	if defDrop {
		out["endgameDefenseDropped"] = true
	}
	detail := ""
	if dpsDrop {
		detail = fmt.Sprintf("這次改動讓終局變弱：DPS %.1f → %.1f。", prevCalc.DPS, calc.DPS)
	}
	if defDrop {
		if detail != "" {
			detail += " "
		}
		detail += fmt.Sprintf("防禦也下降：有效生命 %.0f → %.0f、生命 %.0f → %.0f。", prevCalc.EffectiveHP, calc.EffectiveHP, prevCalc.Life, calc.Life)
	}
	if change := endgameChangeSummary(prevSnap, live); change != "" {
		detail += "改動：" + change + "。"
	}
	if dpsDrop && resistsDegraded(calc, prevCalc) {
		detail += fmt.Sprintf("抗性也下降（火/冰/電/混沌）%.0f/%.0f/%.0f/%.0f%% → %.0f/%.0f/%.0f/%.0f%%。",
			prevCalc.FireRes, prevCalc.ColdRes, prevCalc.LightningRes, prevCalc.ChaosRes,
			calc.FireRes, calc.ColdRes, calc.LightningRes, calc.ChaosRes)
	} else if dpsDrop {
		detail += "抗性沒有一起下降，仍請還原更高 DPS 的那一套。"
	} else {
		detail += "請還原有效生命更高的已量過 Lv.99，不要留下較弱的防禦。"
	}
	detail += "這是診斷，寫入已生效；請還原更強的已量過 Lv.99，不要留下較弱的配裝。"
	out["detailTw"] = detail
	if prev := asString(out["hint"]); prev != "" {
		out["hint"] = prev + " " + detail
	} else {
		out["hint"] = detail
	}
}

func gemLabelTW(g Gem) string {
	if name := gemNameTW(g); name != "" {
		return name
	}
	if name := strings.TrimSpace(g.NameSpec); name != "" {
		return name
	}
	return strings.TrimSpace(g.SkillID)
}

func mainSkillSupportNamesTW(snap Snapshot) []string {
	idx := mainSkillGroupIndex(snap)
	if idx < 0 || idx >= len(snap.Skills) {
		return nil
	}
	var names []string
	seen := map[string]bool{}
	for _, g := range snap.Skills[idx].Gems {
		if g.Disabled || !isSupportGem(g) {
			continue
		}
		name := gemLabelTW(g)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

func stringListDiff(prev, now []string) (added, removed []string) {
	havePrev := map[string]bool{}
	haveNow := map[string]bool{}
	for _, s := range prev {
		havePrev[s] = true
	}
	for _, s := range now {
		haveNow[s] = true
		if !havePrev[s] {
			added = append(added, s)
		}
	}
	for _, s := range prev {
		if !haveNow[s] {
			removed = append(removed, s)
		}
	}
	return added, removed
}

func endgameChangeSummary(prev, now Snapshot) string {
	if prev.Level > 0 && now.Level > 0 && prev.Level != now.Level {
		return ""
	}
	if len(prev.Items) == 0 && len(prev.Skills) == 0 {
		return ""
	}
	var parts []string
	slots := []string{"Weapon 1", "Helmet", "Body Armour", "Gloves", "Boots", "Belt", "Amulet", "Ring 1", "Ring 2"}
	for _, slot := range slots {
		a := itemWindowDisplayName(slotItem(prev, slot))
		b := itemWindowDisplayName(slotItem(now, slot))
		if a == b {
			continue
		}
		if a == "" {
			parts = append(parts, slot+" 新裝 "+b)
			continue
		}
		if b == "" {
			parts = append(parts, slot+" 卸下 "+a)
			continue
		}
		parts = append(parts, slot+" "+a+" → "+b)
	}
	added, removed := stringListDiff(mainSkillSupportNamesTW(prev), mainSkillSupportNamesTW(now))
	if len(removed) > 0 {
		parts = append(parts, "拿掉輔助 "+strings.Join(removed, "、"))
	}
	if len(added) > 0 {
		parts = append(parts, "加上輔助 "+strings.Join(added, "、"))
	}
	return strings.Join(parts, "；")
}

func (s *MCPSession) noteFailedSupport(query string) {
	query = strings.TrimSpace(query)
	if s == nil || query == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range s.failedSupports {
		if strings.EqualFold(q, query) {
			return
		}
	}
	s.failedSupports = append(s.failedSupports, query)
}

func (s *MCPSession) clearFailedSupport(query string) {
	query = strings.TrimSpace(query)
	if s == nil || query == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.failedSupports[:0]
	for _, q := range s.failedSupports {
		if !strings.EqualFold(q, query) {
			out = append(out, q)
		}
	}
	s.failedSupports = out
}

func (s *MCPSession) supportWritePending() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.failedSupports) > 0
}

func (s *MCPSession) noteDescQuery(kind, query string) (total, streak int) {
	if s == nil {
		return 1, 1
	}
	key := strings.ToLower(strings.TrimSpace(kind)) + "\x00" + strings.ToLower(strings.TrimSpace(query))
	if strings.TrimSpace(query) == "" {
		return 1, 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.descQueries == nil {
		s.descQueries = map[string]int{}
	}
	s.descQueries[key]++
	total = s.descQueries[key]
	if key == s.lastDescKey {
		s.lastDescStreak++
	} else {
		s.lastDescKey = key
		s.lastDescStreak = 1
	}
	streak = s.lastDescStreak
	return total, streak
}

func marshalRPC(resp jsonRPCResponse) []byte {
	b, err := json.Marshal(resp)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","error":{"code":-32603,"message":"internal error"}}`)
	}
	return b
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	case fmt.Stringer:
		return t.String()
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	default:
		return false
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n := 0
		for _, c := range t {
			if c < '0' || c > '9' {
				return 0
			}
			n = n*10 + int(c-'0')
		}
		return n
	default:
		return 0
	}
}

func subtractInts(ids, drop []int) []int {
	if len(ids) == 0 || len(drop) == 0 {
		return ids
	}
	skip := map[int]bool{}
	for _, id := range drop {
		skip[id] = true
	}
	var out []int
	for _, id := range ids {
		if skip[id] {
			continue
		}
		out = append(out, id)
	}
	return out
}

func asInts(v any) []int {
	switch t := v.(type) {
	case []int:
		return append([]int(nil), t...)
	case []any:
		out := make([]int, 0, len(t))
		for _, x := range t {
			if n := asInt(x); n != 0 || fmt.Sprint(x) == "0" {
				out = append(out, n)
			}
		}
		return out
	case []float64:
		out := make([]int, 0, len(t))
		for _, x := range t {
			out = append(out, int(x))
		}
		return out
	default:
		return nil
	}
}

func asStrings(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		return []string{s}
	case []string:
		out := make([]string, 0, len(t))
		for _, s := range t {
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s := strings.TrimSpace(asString(x))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		s := strings.TrimSpace(asString(t))
		if s == "" {
			return nil
		}
		return []string{s}
	}
}

func skillGroupsJSON(s Snapshot) []map[string]any {
	out := make([]map[string]any, 0, len(s.Skills))
	for _, grp := range s.Skills {
		active := ""
		activeTw := ""
		activeOff := false
		sup := make([]string, 0)
		supTw := make([]string, 0)
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				sup = append(sup, g.SkillID)
				if n := gemNameTW(g); n != "" {
					supTw = append(supTw, n)
				}
				continue
			}
			if active == "" {
				active = g.SkillID
				activeTw = gemNameTW(g)
				activeOff = g.Disabled
			}
		}
		if active == "" && len(sup) == 0 {
			continue
		}
		enabled := !grp.Disabled && !activeOff
		if !enabled && activeTw != "" && !strings.Contains(activeTw, "停用") {
			activeTw += "（停用）"
		}
		row := map[string]any{
			"active":    active,
			"activeTw":  activeTw,
			"supports":  sup,
			"supportTw": supTw,
			"enabled":   enabled,
		}
		if !enabled {
			row["disabled"] = true
		}
		out = append(out, row)
	}
	return out
}

func itemSlotLabel(it Item) string {
	slot := strings.TrimSpace(it.Slot)
	en := itemCatalogBase(it)
	tw := ""
	if b := itemBaseOf(it); b != nil {
		en = b.Name
		tw = strings.TrimSpace(b.ZhTw)
	}
	if en == "" {
		if len(it.Lines) >= 2 && strings.TrimSpace(it.Lines[1]) != "" {
			en = strings.TrimSpace(it.Lines[1])
		} else if len(it.Lines) >= 3 {
			en = strings.TrimSpace(it.Lines[2])
		}
	}
	if slot == "" {
		return en
	}
	if en == "" {
		return slot
	}
	if tw != "" && tw != en {
		return slot + ":" + en + "（" + tw + "）"
	}
	return slot + ":" + en
}

func itemWindowDisplayName(it Item) string {
	if itemRarityIsUnique(it.Lines) {
		if g := uniqueFromItem(it); g != nil {
			tw := strings.TrimSpace(g.ZhTw)
			if tw == "" {
				tw = strings.TrimSpace(g.En)
			}
			baseTw := ""
			if b := LookupItemBase(strings.TrimSpace(g.Base)); b != nil {
				baseTw = strings.TrimSpace(b.ZhTw)
			}
			if baseTw != "" && baseTw != tw {
				return tw + "（" + baseTw + "）"
			}
			return tw
		}
	}
	name := strings.TrimSpace(itemRareName(it.Lines))
	if isFlaskOrCharmSlot(it.Slot) || looksLikeGenericRareFlaskName(name) {
		base := itemSlotLabel(it)
		slot := strings.TrimSpace(it.Slot)
		if slot != "" && strings.HasPrefix(base, slot+":") {
			return strings.TrimPrefix(base, slot+":")
		}
		return base
	}
	var en, tw string
	if b := itemBaseOf(it); b != nil {
		en = strings.TrimSpace(b.Name)
		tw = strings.TrimSpace(b.ZhTw)
	}
	if en == "" {
		en = strings.TrimSpace(itemDeclaredBase(it.Lines))
	}
	if en == "" {
		en = strings.TrimSpace(itemCatalogBase(it))
	}
	if name == "" || strings.EqualFold(name, en) || (tw != "" && strings.EqualFold(name, tw)) {
		if tw != "" {
			return tw
		}
		return en
	}
	if tw != "" && !strings.Contains(name, tw) {
		return name + "（" + tw + "）"
	}
	return name
}

func itemWindowLabel(it Item) string {
	body := itemWindowDisplayName(it)
	slot := strings.TrimSpace(it.Slot)
	if slot == "" {
		return body
	}
	if body == "" {
		return slot
	}
	return slot + ":" + body
}

func itemAgentLabel(it Item) string {
	if itemRarityIsUnique(it.Lines) {
		return itemWindowLabel(it)
	}
	base := itemSlotLabel(it)
	name := itemRareName(it.Lines)
	if isFlaskOrCharmSlot(it.Slot) || looksLikeGenericRareFlaskName(name) {
		return base
	}
	if name == "" || strings.Contains(base, name) {
		return base
	}
	slot := strings.TrimSpace(it.Slot)
	if slot != "" && strings.HasPrefix(base, slot+":") {
		return slot + ":" + name + " " + strings.TrimPrefix(base, slot+":")
	}
	return name + " " + base
}

func compactBuild(s Snapshot) map[string]any {
	skills := make([]string, 0)
	supports := make([]string, 0)
	for _, grp := range s.Skills {
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				supports = append(supports, g.SkillID)
			} else {
				skills = append(skills, g.SkillID)
			}
		}
	}
	items := make([]string, 0, len(s.Items))
	for _, it := range s.Items {
		items = append(items, itemAgentLabel(it))
	}
	gems := make([]map[string]any, 0)
	for _, grp := range s.Skills {
		for _, g := range grp.Gems {
			gems = append(gems, map[string]any{
				"id":        g.SkillID,
				"level":     g.Level,
				"quality":   g.Quality,
				"enabled":   !g.Disabled,
				"minion":    g.SkillMinion,
				"count":     g.Count,
				"skillPart": g.SkillPart,
				"statSet":   g.StatSet,
			})
		}
	}
	cfg := make([]string, 0, len(s.Config))
	for _, in := range s.Config {
		cfg = append(cfg, in.Name)
	}
	out := map[string]any{
		"name":              s.Name,
		"class":             s.ClassName,
		"ascendancy":        s.Ascendancy,
		"level":             s.Level,
		"weaponSet":         s.ActiveWeaponSet,
		"skills":            skills,
		"skillGroups":       skillGroupsJSON(s),
		"supports":          supports,
		"gems":              gems,
		"nodes":             append([]int(nil), s.Nodes...),
		"weaponSet1Nodes":   append([]int(nil), s.WeaponSet1...),
		"weaponSet2Nodes":   append([]int(nil), s.WeaponSet2...),
		"weaponSet3Nodes":   append([]int(nil), s.WeaponSet3...),
		"jewels":            cloneIntIntMap(s.Jewels),
		"items":             items,
		"notes":             s.Notes,
		"config":            cfg,
		"treeSpecs":         len(s.TreeSpecs),
		"skillSets":         len(s.SkillSets),
		"itemSets":          len(s.ItemSets),
		"allocatedPassives": displayedPassiveCount(s),
		"passiveBudget":     displayedPassiveBudget(s.Level),
		"unspentPassives":   unspentPassiveCount(s),
		"ascendancyUsed":    displayedAscendancyCount(s),
		"ascendancyBudget":  maxAscendancyForLevel(s.Level),
		"unspentAscendancy": unspentAscendancyCount(s),
		"treeFitsLevel":     treeFitsLevel(s),
		"stageFitsLevel":    stageFitsLevel(s),
		"emptySlots":        emptyCoreSlots(s),
		"xml":               RenderXML(s),
	}
	if _, tw := resolveClassName(s.ClassName); tw != "" {
		out["classTw"] = tw
	}
	if _, tw := resolveAscendancy(s.Ascendancy); tw != "" {
		out["ascendancyTw"] = tw
	}
	if w := skillWarnings(s); len(w) > 0 {
		out["skillWarnings"] = w
	}
	if o := samplePackageOverlap(s); o != "" {
		out["sampleOverlap"] = o
	}
	if w := treeHarmWarnings(s); len(w) > 0 {
		out["treeWarnings"] = w
	}
	if probs := stageSetupProblems(s); len(probs) > 0 {
		out["stageProblems"] = probs
	}
	if left := campaignGearLeft(s); len(left) > 0 {
		out["campaignGear"] = left
	}
	if bare := bareSkillGroups(s); len(bare) > 0 {
		out["bareSkillGroups"] = bare
	}
	if under := underlinkedSkillGroups(s); len(under) > 0 {
		out["underlinkedSkillGroups"] = under
	}
	if unusedSpirit(s, LiveCalc{}) {
		out["unusedSpirit"] = true
	}
	if unset := unsetAttributeChoiceNodeIDs(s); len(unset) > 0 {
		out["unsetAttributeChoiceNodes"] = unset
	}
	attachAllocatedAscendancyNotables(out, s)
	attachEquippedSpiritSkillEffects(out, s)
	attachEquippedSupportEffects(out, s)
	attachEquippedUniqueEffects(out, s)
	attachMainSkillBaseFacts(out, s)
	attachGearTiers(out, s)
	return out
}

func bareSkillGroups(s Snapshot) []string {
	var out []string
	for i, grp := range s.Skills {
		var active Gem
		sup := 0
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				sup++
				continue
			}
			if active.SkillID == "" && active.NameSpec == "" {
				active = g
			}
		}
		if active.SkillID == "" && active.NameSpec == "" {
			continue
		}
		if i == 0 {
			continue
		}
		if sup > 0 {
			continue
		}
		info := LookupGem(active.SkillID)
		if info == nil {
			info = LookupGem(active.NameSpec)
		}
		if !skillNeedsLinkedSupports(info, active) {
			continue
		}
		label := gemNameTW(active)
		if label == "" {
			label = strings.TrimSpace(active.NameSpec)
		}
		if label == "" {
			label = active.SkillID
		}
		out = append(out, label)
	}
	return out
}

func underlinkedSkillGroups(s Snapshot) []string {
	var out []string
	for i, grp := range s.Skills {
		if i == 0 {
			continue
		}
		var active Gem
		sup := 0
		for _, g := range grp.Gems {
			if isSupportGem(g) {
				sup++
				continue
			}
			if active.SkillID == "" && active.NameSpec == "" {
				active = g
			}
		}
		if active.SkillID == "" && active.NameSpec == "" {
			continue
		}
		if sup >= 3 {
			continue
		}
		info := LookupGem(active.SkillID)
		if info == nil {
			info = LookupGem(active.NameSpec)
		}
		if !skillNeedsLinkedSupports(info, active) {
			continue
		}
		label := gemNameTW(active)
		if label == "" {
			label = strings.TrimSpace(active.NameSpec)
		}
		if label == "" {
			label = active.SkillID
		}
		out = append(out, fmt.Sprintf("%s（%d 輔助）", label, sup))
	}
	return out
}

func skillNeedsLinkedSupports(info *GemInfo, g Gem) bool {
	blob := strings.ToLower(g.SkillID + " " + g.NameSpec)
	if info != nil {
		blob += " " + strings.ToLower(info.ID+" "+info.En+" "+info.ZhTw+" "+strings.Join(info.Tags, " "))
	}
	if strings.Contains(blob, "herald") || strings.Contains(blob, "aura") || strings.Contains(blob, "banner") ||
		strings.Contains(blob, "之捷") || strings.Contains(blob, "光環") {
		return false
	}
	if info != nil {
		for _, t := range info.Tags {
			switch strings.ToLower(strings.TrimSpace(t)) {
			case "attack", "spell", "grenade", "projectile":
				return true
			}
		}
	}
	return strings.Contains(blob, "grenade") || strings.Contains(blob, "擲彈") || strings.Contains(blob, "手雷")
}

func forbiddenName(s string) bool {
	return strings.Contains(s, "藏身处战神") || strings.Contains(s, "藏身處戰神") || strings.Contains(s, "Hideout Warrior")
}

func scrubForbidden(s string) string {
	if !forbiddenName(s) {
		return s
	}
	s = strings.ReplaceAll(s, "藏身处战神", "")
	s = strings.ReplaceAll(s, "藏身處戰神", "")
	s = strings.ReplaceAll(s, "Hideout Warrior", "")
	return s
}
