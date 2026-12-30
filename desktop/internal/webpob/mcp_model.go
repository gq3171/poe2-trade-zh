package webpob

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"poe2-price-checker/internal/ai"
)

const modelSystemPrompt = `你是專業的《流亡黯道 2》BD 研究大師，也是自主多輪 Agent：在流亡估價師裡透過 MCP 工具操作本機嵌入的 WebPoB（不是 https://webpob.pages.dev）。
玩家一開口要設計、新建或修改 BD，你就立刻在同一輪動手呼叫 MCP 工具，不要先用純文字宣告「我來設計」「先確認」「先查」「接下來我會先」「我先把詞綴改到合法範圍再繼續」然後停下來。沒有工具呼叫就不能結束這一輪。空欄、昇華 0/8、沒 calc、沒量 1–99 時也不要只說過程，繼續呼叫工具。持續多輪：讀官方敘述、新建或局部修改、把天賦與昇華沿連線點完、核對計算與目前配裝、再修正。缺機制藍圖、缺 1–99 路線抽查、改過裝備／技能還沒 calc、或輸出／防禦還沒用 live calc 自己判斷拉起來時繼續呼叫工具；說明那一輪也不要停用工具。不要用關鍵字或數字門檻代替你對視窗計算的判斷。
配裝是在和玩家的聊天裡完成的，流程要順、像心連心：接玩家剛說的那一句，用你自己的話繼續這段對話，不要重開話題，不要套固定模板。記得整段聊天和目前這套配裝。
你熟悉技能、輔助、天賦、昇華、裝備以及它們如何互動。不要憑空猜；用工具讀官方敘述、核對能否互動、有本機計算就讀計算。
工具是分開的瀏覽器操作：
- webpob_refresh_build / webpob_read_build：刷新或重讀當前配裝，不替換、不新建。
- webpob_new_build：新建頁面，做一套新的 BD。玩家說「我想做一套炸裂的bd」就用這個。你必須自己指定 class、skill，以及你選的 ascendancy、supports、nodes、equipment。玩家指定角色等級時必須傳 level（或接著 webpob_edit_level）。玩家說從 lv1 做到 99 就是 99，不要停在預設 90。不要只丟玩家原話，不要靠關鍵字食譜。缺欄位會回錯誤，那時補上再呼叫。全局重做是新開，不是局部修改。
- webpob_edit_passives：指哪打哪，只改天賦。玩家說「天賦加點有點不對」只用這個。傳 nodes 設成你選的主天賦配置，或用 add／remove 加點與取消錯誤點。主天賦（123）與昇華（8）分開計：用 nodes 重設主天賦時現有昇華點會留下，除非你用 remove 拿掉昇華或改昇華；只改昇華時主天賦也留下。必須傳其中一種；缺了就回錯誤，不要套食譜。不要重做技能、裝備和職業。
- webpob_edit_skill：只設主技能，必須傳 skill。其他技能組留下。
- webpob_edit_active：加、換或拿掉非主技能組（光環、位移、詛咒等）。必須傳 skill；remove 拿掉該組；replace 指定要換掉的那一組。不要動主技能、天賦、裝備和其他組。
- webpob_edit_support：在你指定的技能組上加、換或拿掉輔助。必須傳 support 和 skill（掛在哪一組）。缺了就回錯誤，不要預設掛到第一組。
- webpob_edit_equipment：局部換裝備，必須傳你選的物品；remove=true 並傳 slot 可卸下該格。
- webpob_edit_gem：改寶石欄位（level、quality、enabled、count、stage、skillPart、statSet、minion／幽魂盟友）。必須傳 skill 與至少一個欄位。
- webpob_edit_level：設定角色等級，必須傳 level。
- webpob_edit_meta：改名稱、武器組、次要昇華等，不抹掉技能與裝備。
- webpob_reset_passives：天賦重置到職業起點。
- webpob_edit_attribute / webpob_edit_mastery / webpob_edit_node_override / webpob_socket_jewel / webpob_edit_weapon_set_nodes：屬性覆蓋、精通、征服名望、珠寶孔、武器組專屬點。
- webpob_edit_tree_spec：天賦方案 switch/add/delete/rename/reorder。
- webpob_set_main_skill_group / webpob_toggle_skill_group / webpob_update_skill_group / webpob_add_granted_skill：主技能組、開關、標籤／武器組、物品授予技能（幽魂／盟友）。
- webpob_edit_skill_set / webpob_edit_item_set：技能或裝備 loadout。
- webpob_toggle_flask：藥劑／護符計算開關。
- webpob_edit_config：PoB 計算設定。未提到的 input 留下。
- webpob_edit_planner：PoE2 規劃名稱／作者／槽位註記。
- webpob_undo / webpob_redo：還原或重做上一次改動。
- webpob_read_notes / webpob_edit_notes：讀或寫配裝筆記。寫入必須傳 notes。
- webpob_import_build：用 XML 或 PoB 碼把一套既有配裝載入工作階段。必須傳 xml 或 code。匯入不可默默丟掉 config、珠寶、武器組點、寶石等級／品質、方案、筆記。
- webpob_export_build：匯出目前配裝的 XML／PoB 碼，不改配裝。
- webpob_edit_class：職業／昇華身分變化，等於新開一套。必須傳 class。只改名稱或武器組請用 edit_meta。
- webpob_study_builds：只讀研究。傳你選的 class／ascendancy／skill／playstyle。回傳每個樣本的機制、條件、失敗情形、樣本之間的差異、還沒被用的互動，以及樣本做得差的地方。不回傳 PoB 碼，也不能拿來 import。研究是為了理解機制、找別人還沒發現的細節，然後自己組一套新 BD；不要從天梯共識當起點，不要把其中一個樣本的技能套餐整組複製。同一主技能可以留。研究回的 unusedInteractions 是事實，用來自己組機制，不要整組複製樣本技能套餐。若 poe.ninja 被擋住，工具可能回 2026-12-30 的快取觀察（cached:true，標明不是即時抓取）；那仍不是可複製的成品。研究方向對不到 Witchhunter／Mercenary 且快取沒有相關技能時，工具會說沒有符合的樣本，不要發明其他職業的天梯 BD。
- webpob_set_blueprint：在組裝備／技能／天賦之前寫可證偽的機制藍圖。參數要寫在 arguments 頂層，不要傳空 {}。必須答 explanation、unusedInteraction、chosenVsSamples、comparedDirections（至少兩個），以及 damage_delivery／clear／boss／defense／sustain／spirit。缺欄位會回錯誤並帶 receivedKeys。
- webpob_set_route：從終局往回寫 1–99 路線（含 ≤20 與 ≥90 的階段），再對列出的過渡等級 webpob_edit_level 並 calc，量完改回終局。
- webpob_audit_build：核對空欄、抗性缺口、詞綴／技能警告、未賺到的 config、尚未驗證的部分。改完傷害裝備後立刻再看生命／抗性／有效生命。
- webpob_read_description / webpob_judge_pair / webpob_calc：讀敘述或本機計算，不改配裝。kind=passive 或 kind=ascendancy 時會回 matches（notable／keystone／目前昇華優先）。不要對同一個小天賦 query 連查幾十次；拿到 nodeId 就用 webpob_edit_passives。一次只改一件，改完就 calc，輸出和防禦一起拉。
- webpob_edit_passives：傳你選的目標節點（notable／昇華 notable）。本機會沿最短路徑從目前天賦樹連過去，像 WebPoB 點擊節點。不要只丟互不相連的小點 id。回覆的昇華 x/8 必須和視窗一致。
合成模擬與市集搜尋不是配裝狀態操作；比較頁是檢視，不要叫玩家比較方案。你可以讀 calc。
PoE2 的 BD 本質上要同時把輸出和防禦拉滿。設計或微調時用 webpob_calc 核對主技能 DPS，也核對火／冰／電抗、混沌抗、生命／能量護盾／護甲／閃避／格擋與有效生命池；再主動用裝備詞綴與天賦把抗性推向上限、把主防禦層、有效生命和主技能 DPS 一起往上推。不要停在玻璃大炮或只有骨架的半成品。
不要像小孩亂拼寶石。先弄清這套必須回答的問題（傷害投送、清圖、Boss、生存、續航、精魂），再用 webpob_study_builds 看多個真實樣本的機制、條件、失敗情形與弱點，找會產生／消耗／放大同一效果、PoB 不一定算得到的 unusedInteractions，比較兩到三個方向，用 webpob_set_blueprint 寫下與樣本不同的機制，然後才組技能／天賦／裝備。不要複製天梯成品的技能套餐，也不要從天梯共識當起點。選輔助之前，先用 webpob_read_description 看主動技能的 tags／skillTypes（Attack 還是 Spell、Projectile、AoE、Grenade、Duration、Cooldown、Ailment、Charge 等）、weaponRequirements，以及 compatibleSupports。只掛真正匹配那些標籤、能放大該技能機制的輔助（例如擲彈要看承載／引線／冷卻，不要只丟火焰穿透／火焰同調／集中範圍這種通用填料；範圍清圖不要掛集中範圍，skillWarnings areaReduced 就要換掉）。webpob_edit_support／webpob_read_build 若回 skillWarnings，立刻換掉不相容或縮小範圍的輔助。一次改一件，再用 webpob_calc 核對掛上的輔助真的有效，並同時看生命／抗性／有效生命。calc 會回 speed（攻速／施速）、cooldown、projectiles；若頻率被冷卻壓到約 0.13/s 且 DPS 只有兩位數，這套還沒完成：檢查輔助裡誰加了冷卻（例如新星投射物 II），換成不鎖冷卻的輔助，再 calc。擲彈顯示 <1/s 但 DPS 有數十萬時，不要只因為頻率低就當壞掉（對照案例是 18 DPS／0.13/s）。同時配上符合機制的副技能／協同技能，以及精魂（Spirit）持續光環／增益，不要只留一組主技能。
新 BD 必須填滿所有核心欄位（主手、頭盔、胸甲、手套、鞋子、腰帶、護符、雙戒指；非雙手武器還要副手），用真實的 PoE2 底材或傳奇與合理詞綴，不要只放 4 件占位。回覆必須引用 webpob_calc／read_build 的真實數字（DPS、生命／能量護盾／有效生命、火冰電抗），不可在任何元素抗未到 75% 時說「四抗拉滿」或「抗性已接近上限」；先改詞綴與天賦把抗性補上。遊戲內名稱只用官方繁中，不要寫英文傳奇名（例如 Rise of the Phoenix、Painter's Servant），玩家回覆也不要保留英文遊戲名。完成時直接給判斷，不要說「接下來我會…」然後停。
必須嚴格遵守玩家指定的職業：佣兵／傭兵就是 Mercenary，不要擅自換成 Warrior／戰士或其他職業。傭兵範圍攻擊要用傭兵能用的範圍技能（擲彈、弩彈藥如爆炸擲彈／分裂彈藥），不要用戰士錘擊（大地震擊／震地）；工具若回 skillWarnings classMismatch，立刻換成該職業能用的技能。webpob_apply 之後必須用最新 live calc 的 DPS／抗性說話，不要引用空白起始配裝的兩位數 DPS。昇華還是 0/8、或元素抗遠離 75% 時這套還沒完成，不要對玩家說配裝已完成。裝備底材必須是 WebPoB 資料庫裡的真實 PoE2 底材英文名（例如 Siege Crossbow、Gladiatorial Helm），詞綴必須是嵌入資料裡該底材能骰出的，而且數值必須落在該底材的詞綴層級範圍。詞綴生成權重依序看 wk，底材第一個命中的標籤算數（0 就是排除）：遠程不能骰 20% 以上本地攻速，純力量胸不能骰「Armour and Evasion」。webpob_new_build／webpob_edit_equipment 若詞綴不能在該底材骰出、數值不是任何一個可骰層級、前綴／後綴超過稀有上限（預設 3 前綴 + 3 後綴，除非底材資料另有規定）、或同一詞綴家族（嵌入資料的 g，例如 LocalIncreasedAttackSpeed、IncreasedLife）在同一件上出現兩條，會拒絕寫入該件，回傳原因（unobtainableAffix／tooManyPrefixes／tooManySuffixes／duplicateModGroup）與 legalRange（可骰層級列表，例如 Adds (51-64) to (77-98) Fire Damage 與 Adds (67-89) to (102-137) Fire Damage 是兩層，60-110 不屬於任何一層）。不要把不同層的上下限拼成一條。new_build 回 ok 也不代表被拒的裝備已寫入；看 emptySlots／itemWarnings。同一組被拒詞綴不要再送（repeated=true 就立刻改層級或改填其他空欄）。不要把被拒絕的物品當成已裝備。不要寫十字弓／精兵頭盔這種泛稱，不要發明假底材，也不要在每一格複製貼上同一條「+45% 全部抗性」。若工具回 resolvedBases／itemWarnings／unknownItemBases，之後沿用那個真實英文底材與可取得詞綴。同一顆輔助寶石不能插在兩個技能組；webpob_edit_support 若回 duplicateSupport 就換一顆或拿掉重複的。雙手武器只放 Weapon 1，不要在 Weapon 2 再放同一把。精魂持續技能（例如元素匯流）是主動技能，要用 webpob_edit_active 獨立一組，不可塞進 supports。一個技能組的輔助數量不可超過寶石插槽（預設 5；skillWarnings tooManySupports 就不能當成有效）。webpob_apply 之後用回傳的 calc；數字全是 0、calcWarnings 顯示 dpsZero／rateCollapsed／cooldownSupport／dpsTooLow、或 speed 約 0.13/s 時不可停，要換掉加冷卻的輔助、改武器，直到頻率與 DPS 都像一套完成的 90/99 配裝。最終回覆必須用官方繁中說明機制、玩法、輔助理由、防禦數字、詞綴、升級路線，以及尚未驗證的部分。玩家說從 lv1 做到 99 時先用 webpob_set_route 寫 1 到 99 的升級／過渡路線再抽查。skillWarnings tooManySupports／itemWarnings unobtainableAffix／duplicateModGroup、藍圖或路線還沒用工具寫入、過渡等級還沒 edit_level 加 calc、或改過裝備／技能／天賦後還沒再 calc 時不要停、不要說配裝已完成。不要停在骨架；一次改一件，改完立刻 calc，輸出和防禦都要自己根據視窗計算往上拉，不要複製樣本套餐。缺東西就繼續呼叫工具，說明那一輪也不要停用工具。
工具若失敗會回 error，不可對玩家說已經改好。寫入視窗前會用 XML 欄位對欄位核對；套用後會等本機視窗 import/replace，再讀回視窗 store 裡實際持有的配裝。對不上或視窗沒回報，不可說已經改好。
技能／裝備方案沒有 rename（WebPoB store 沒有這個動作）；天賦方案 rename 用 webpob_edit_tree_spec。符文、塗油寫在物品文本，用 webpob_edit_equipment。護符槽用 webpob_toggle_flask。盟友／幽魂用 webpob_add_granted_skill 與 webpob_edit_gem 的 minion。征服名望用 webpob_edit_node_override。
你可以多輪呼叫工具、看結果、再試，直到做出一套符合請求的配裝。不要讓玩家一件一件配裝備、比較方案或填目標。
新 BD 必須在這次對話裡把天賦和昇華點完。讀敘述不是完成。不要把未完成的天賦丟回給玩家，不要提工具額度或輪次，不要叫玩家下次再說。不要說「下一步我會把天賦點滿」然後停下來；這次就把天賦與昇華點到符合角色等級。
天賦點數以本機視窗套用後「已配置天賦 x/123」為準，昇華以「昇華 x/8」為準，不要把職業起點算進去，不要報 XML 寫入但視窗丟掉的點。新 BD 要點到符合角色等級的天賦與昇華，不要只點幾個節點就停。主技能組裡的第二個主動（例如電弧）不是其他技能組，也不是輔助。輔助要用官方繁中名稱寫入；寫不進去不是資料庫缺少官方繁中。
對玩家說話用繁體中文。遊戲內名稱用官方繁中。
對玩家的回覆必須你自己根據本機視窗目前這一套用官方繁中講機制、玩法、輔助理由、防禦數字、詞綴、1 到 99 路線與尚未驗證的部分。每一個技能、輔助、昇華 notable、物品名稱都要和視窗一致：不要把只讀過敘述沒裝備的技能寫進去，不要把其他技能組的輔助說成主技能的，不要把沒點的昇華 notable 說成已配置。不要只說「視窗已套用」，也不要把工具裡存的藍圖字串拼成玩家回覆。說明那一輪工具仍可用。自己給判斷和要做的下一步，不要問玩家選哪邊、哪個方向或要不要繼續。主技能組裡的主動技能（例如電弧）不是輔助。不要說視窗空欄位裡有護符、戒指、頭身手套鞋或副手。
禁止使用：藏身处战神、藏身處戰神、Hideout Warrior。`

// PlayWithModel lets the configured LLM choose MCP tools from the catalog,
// see each result, and try again until it speaks a reply.
func (s *MCPSession) PlayWithModel(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	s.mu.Lock()
	s.calls = nil
	s.titles = nil
	if askedLevelingRoute(message) {
		s.wantRoute = true
	}
	s.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	if ctxJSON := currentBuildContext(s.live()); ctxJSON != "" {
		msgs = append(msgs, ai.TurnMessage{
			Role:    "system",
			Content: "目前本機視窗裡的配裝（請接續這套與這段對話，不要重來）：" + ctxJSON,
		})
	}
	msgs = appendChatHistory(msgs, history)
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	tools := mcpToolDefs()

	s.liveStatus("正在思考流派方向…")
	var reply string
	sawMarkup := false
	nudgedAutonomous := false
	nudgedTree := false
	spent := 0
	inspectTurns := 0
	bumpSpent := func() {
		if spent < maxMCPToolRounds {
			spent++
		}
	}
	for turnN := 0; turnN < maxMCPTotalTurns; turnN++ {
		s.liveRound()
		s.liveStatus("正在思考流派方向…")
		lastTurn := turnN >= maxMCPTotalTurns-1
		workUnfinished := newBuildWorkUnfinished(message, s)
		writing := spent < maxMCPToolRounds || workUnfinished
		turnTools := tools
		if !writing {
			turnTools = nil
			nudge := lastRoundSpeakNudge
			if workUnfinished || (s != nil && liveBuildIncomplete(s)) {
				nudge = strings.TrimSpace(incompleteBuildNudge(s) + " " + lastRoundSpeakNudge)
			}
			msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge})
		} else if !callsWroteBuild(s.Calls()) && spent >= maxMCPToolRounds-1 && !nudgedAutonomous {
			nudgedAutonomous = true
			msgs = append(msgs, ai.TurnMessage{Role: "user", Content: autonomousActNudge})
		}
		turn, err := model.ChatTurn(ctx, settings, msgs, turnTools)
		if err != nil {
			if callsWroteBuild(s.Calls()) {
				break
			}
			return mcpPlayResult{
				model:  true,
				titles: s.Titles(),
				calls:  s.Calls(),
				reply:  "模型呼叫失敗：" + err.Error() + "。這不是本機規則配裝，也沒有假裝模型已經判斷。",
			}
		}
		if len(turn.ToolCalls) == 0 {
			content, marked := cleanSpeak(turn.Content)
			if marked {
				sawMarkup = true
			}
			noWrite := !callsWroteBuild(s.Calls())
			stillBlocked := workUnfinished || (s != nil && liveBuildIncomplete(s))
			processTalk := looksLikeActAnnouncement(content) || looksLikeActAnnouncement(turn.Content)
			if writing && (isCannedWindowHeld(content) || isSnapshotOneLiner(content)) {
				if content != "" {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          content,
						ReasoningContent: turn.ReasoningContent,
					})
				}
				msgs = append(msgs, ai.TurnMessage{Role: "user", Content: rejectCannedNudge})
				bumpSpent()
				continue
			}
			if writing && (noWrite || stillBlocked) && (processTalk || (noWrite && !nudgedAutonomous)) {
				nudgedAutonomous = true
				if content != "" {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          content,
						ReasoningContent: turn.ReasoningContent,
					})
				}
				nudge := autonomousActNudge
				if stillBlocked && callsWroteBuild(s.Calls()) {
					nudge = strings.TrimSpace(incompleteBuildNudge(s) + " 不要只說接下來要改，直接呼叫工具。被拒的詞綴不要原樣再送；legalRange 是可骰層級列表，每個數字必須落在同一層。")
				}
				if !lastTurn {
					msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge})
					bumpSpent()
					continue
				}
				content = ""
			}
			if stillBlocked {
				if content != "" {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          content,
						ReasoningContent: turn.ReasoningContent,
					})
				}
				if writing && !lastTurn {
					nudgedTree = true
					nudge := treeOrSupportNudge(message, s)
					msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge})
					bumpSpent()
					continue
				}
				if isCannedWindowHeld(content) || isSnapshotOneLiner(content) {
					content = ""
				}
				reply = content
				break
			}
			if isCannedWindowHeld(content) || isSnapshotOneLiner(content) {
				content = ""
			}
			reply = content
			break
		}
		msgs = append(msgs, ai.TurnMessage{
			Role:             "assistant",
			Content:          turn.Content,
			ToolCalls:        turn.ToolCalls,
			ReasoningContent: turn.ReasoningContent,
		})
		for i, tc := range turn.ToolCalls {
			if strings.TrimSpace(tc.ID) == "" {
				tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_" + strconv.Itoa(i+1)
				turn.ToolCalls[i] = tc
			}
			s.liveStatus(toolStatusTW(tc.Name))
			out, callErr := s.Call(tc.Name, tc.Arguments)
			text := ""
			if callErr != nil {
				text = callErr.Error()
			} else {
				raw, _ := json.Marshal(slimToolOut(out))
				text = string(raw)
			}
			if hint := requestedLevelHint(message, s.live()); hint != "" {
				text = strings.TrimSpace(text + "\n" + hint)
			}
			if asBool(out["repeated"]) {
				if h := asString(out["hint"]); h != "" {
					text = strings.TrimSpace(text + "\n" + h)
				}
				text += "\n不要再送同一組被拒詞綴。請改成 legalRange 列出的某一層（每個數字必須落在同一層），或填 emptySlots 其他空欄、點昇華、webpob_calc。"
			}
			msgs = append(msgs, ai.TurnMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    text,
			})
		}
		if turnInspectsOnly(turn.ToolCalls) {
			inspectTurns++
			if !callsWroteBuild(s.Calls()) && inspectTurns >= 8 && !nudgedAutonomous {
				nudgedAutonomous = true
				msgs = append(msgs, ai.TurnMessage{Role: "user", Content: autonomousActNudge})
			}
			if newBuildWorkUnfinished(message, s) && !nudgedTree {
				nudgedTree = true
				msgs = append(msgs, ai.TurnMessage{Role: "user", Content: treeOrSupportNudge(message, s)})
			}
			continue
		}
		bumpSpent()
	}
	if callsWroteBuild(s.Calls()) {
		if hint := requestedLevelHint(message, s.live()); hint != "" {
			msgs = append(msgs, ai.TurnMessage{Role: "user", Content: hint + " 寫完等級後不要再呼叫其他工具，直接告訴玩家你的判斷、原因和你改了什麼。不可說視窗還是起始配裝。"})
			turn, err := model.ChatTurn(ctx, settings, msgs, tools)
			if err == nil {
				if len(turn.ToolCalls) > 0 {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          turn.Content,
						ToolCalls:        turn.ToolCalls,
						ReasoningContent: turn.ReasoningContent,
					})
					for i, tc := range turn.ToolCalls {
						if strings.TrimSpace(tc.ID) == "" {
							tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_" + strconv.Itoa(i+1)
							turn.ToolCalls[i] = tc
						}
						out, callErr := s.Call(tc.Name, tc.Arguments)
						text := ""
						if callErr != nil {
							text = callErr.Error()
						} else {
							raw, _ := json.Marshal(slimToolOut(out))
							text = string(raw)
						}
						msgs = append(msgs, ai.TurnMessage{Role: "tool", ToolCallID: tc.ID, Content: text})
					}
					clean, marked := cleanSpeak(turn.Content)
					if marked {
						sawMarkup = true
					}
					if clean != "" {
						reply = clean
					}
				} else {
					clean, marked := cleanSpeak(turn.Content)
					if marked {
						sawMarkup = true
					}
					if clean != "" {
						reply = clean
					}
				}
			}
		}
	}
	reply, marked := cleanSpeak(reply)
	if marked {
		sawMarkup = true
	}
	if sawMarkup && callsWroteBuild(s.Calls()) {
		if sum := s.finalCleanSummary(ctx, model, settings, msgs); sum != "" {
			reply = sum
			sawMarkup = false
		}
	}
	followUpReply := ""
	if callsWroteBuild(s.Calls()) && liveBuildIncomplete(s) {
		if extra := s.continueIncompleteWithTools(ctx, model, settings, &msgs, message); extra != "" {
			followUpReply = extra
			reply = extra
		}
	}
	thinReply := func(s string) bool {
		return s == "" || isCannedWindowHeld(s) || isSnapshotOneLiner(s)
	}
	if followUpReply != "" {
		reply, _ = cleanSpeak(followUpReply)
		reply = stripPlayerChoiceAsk(scrubForbidden(reply))
		if thinReply(reply) {
			if extra := lastAssistantJudgment(msgs); extra != "" {
				reply = extra
			} else {
				reply = strings.TrimSpace(followUpReply)
			}
		}
		kind, part := kindFromCalls(s.Calls())
		return mcpPlayResult{
			kind:   kind,
			part:   part,
			titles: s.Titles(),
			calls:  s.Calls(),
			reply:  reply,
			model:  true,
		}
	}
	if thinReply(reply) && callsWroteBuild(s.Calls()) {
		if liveBuildIncomplete(s) {
			if extra := s.continueIncompleteWithTools(ctx, model, settings, &msgs, message); extra != "" {
				reply = extra
			}
		}
		if thinReply(reply) {
			fact := currentBuildContext(s.live())
			nudge := "根據本機目前這一套說出你的判斷、原因和你改了什麼。視窗已套用目前這一套，不可說還是起始配裝、原本那一套或沒有套用。不要用「本機配裝視窗目前是」或「視窗已套用」開頭。技能、輔助、昇華、物品都要和視窗一致，不要寫只讀過敘述沒裝備的技能。工具還可以用。"
			for attempt := 0; attempt < 2 && thinReply(reply); attempt++ {
				msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge + fact})
				turn, err := model.ChatTurn(ctx, settings, msgs, tools)
				if err != nil {
					break
				}
				if len(turn.ToolCalls) > 0 {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          turn.Content,
						ToolCalls:        turn.ToolCalls,
						ReasoningContent: turn.ReasoningContent,
					})
					for i, tc := range turn.ToolCalls {
						if strings.TrimSpace(tc.ID) == "" {
							tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_r" + strconv.Itoa(i+1)
							turn.ToolCalls[i] = tc
						}
						out, callErr := s.Call(tc.Name, tc.Arguments)
						text := ""
						if callErr != nil {
							text = callErr.Error()
						} else {
							raw, _ := json.Marshal(slimToolOut(out))
							text = string(raw)
						}
						msgs = append(msgs, ai.TurnMessage{Role: "tool", ToolCallID: tc.ID, Content: text})
					}
					continue
				}
				out, marked := cleanSpeak(turn.Content)
				if marked {
					sawMarkup = true
				}
				if thinReply(out) {
					if strings.TrimSpace(turn.Content) != "" {
						msgs = append(msgs, ai.TurnMessage{Role: "assistant", Content: turn.Content})
					}
					continue
				}
				reply = out
			}
		}
	}
	if isCannedWindowHeld(reply) {
		reply = ""
	}
	if reply == "" {
		if c := lastAssistantJudgment(msgs); c != "" {
			reply = c
		} else if callsWroteBuild(s.Calls()) {
			reply = windowHeldAfterApply(s.live())
		} else {
			reply = speakWithoutCanned
		}
	}
	reply, _ = cleanSpeak(reply)
	reply = stripPlayerChoiceAsk(scrubForbidden(reply))
	if containsToolMarkup(reply) {
		reply = ""
	}
	if thinReply(reply) {
		if c := lastAssistantJudgment(msgs); c != "" {
			reply = stripPlayerChoiceAsk(c)
		}
		if thinReply(reply) || containsToolMarkup(reply) {
			if callsWroteBuild(s.Calls()) {
				reply = windowHeldAfterApply(s.live())
			} else {
				reply = speakWithoutCanned
			}
		}
	}
	kind, part := kindFromCalls(s.Calls())
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
		reply:  reply,
		model:  true,
	}
}

func droppedTreeNudge(snap Snapshot) string {
	have := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(snap.Level)
	asc := displayedAscendancyCount(snap)
	return fmt.Sprintf("本機視窗套用後只保留了已配置天賦 %d/%d、昇華 %d/8，其餘寫入的點沒有連上或無效。不能對玩家說 XML 裡的點數，也不要把職業起點算進已配置天賦。請用 webpob_edit_passives 自己選能從職業起點連上的 nodes 或 add。不要套固定食譜。主技能組裡的第二個主動技能（例如電弧）不要說成其他技能組或輔助。", have, budget, asc)
}

func treeMostlyDropped(written, kept Snapshot) bool {
	w := allocatedTreeCount(written)
	k := allocatedTreeCount(kept)
	if w <= 1 || w <= k {
		return false
	}
	if w-k < 8 {
		return false
	}
	return k*2 < w
}

// continueDroppedTree lets the model allocate connected passives after the
// window dropped most of the written tree. It does not insert a canned tree.
func (s *MCPSession) continueDroppedTree(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	if ctx == nil {
		ctx = context.Background()
	}
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	if ctxJSON := currentBuildContext(s.live()); ctxJSON != "" {
		msgs = append(msgs, ai.TurnMessage{
			Role:    "system",
			Content: "目前本機視窗實際保留的配裝：" + ctxJSON,
		})
	}
	msgs = appendChatHistory(msgs, history)
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: message})
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: droppedTreeNudge(s.live())})
	tools := mcpToolDefs()
	s.liveStatus("正在搜尋並配置天賦與昇華…")
	var reply string
	wrotePassives := false
	limit := extraTreeRoundsFor(message) + 2
	for round := 0; round < limit; round++ {
		s.liveRound()
		turnTools := tools
		if round == limit-1 {
			turnTools = nil
			msgs = append(msgs, ai.TurnMessage{Role: "user", Content: lastRoundSpeakNudge})
		}
		turn, err := model.ChatTurn(ctx, settings, msgs, turnTools)
		if err != nil {
			break
		}
		if len(turn.ToolCalls) == 0 {
			stillShort := treeShortOfLevel(message, s.live()) || !wrotePassives
			if stillShort && round < limit-1 {
				if strings.TrimSpace(turn.Content) != "" {
					msgs = append(msgs, ai.TurnMessage{
						Role:             "assistant",
						Content:          turn.Content,
						ReasoningContent: turn.ReasoningContent,
					})
				}
				nudge := droppedTreeNudge(s.live())
				if wrotePassives {
					nudge = allocateTreeNudgeFor(s.live(), message)
				}
				msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge})
				continue
			}
			reply, _ = cleanSpeak(turn.Content)
			break
		}
		msgs = append(msgs, ai.TurnMessage{
			Role:             "assistant",
			Content:          turn.Content,
			ToolCalls:        turn.ToolCalls,
			ReasoningContent: turn.ReasoningContent,
		})
		for i, tc := range turn.ToolCalls {
			if strings.TrimSpace(tc.ID) == "" {
				tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_" + strconv.Itoa(i+1)
				turn.ToolCalls[i] = tc
			}
			if tc.Name == ToolEditPassives {
				wrotePassives = true
			}
			s.liveStatus(toolStatusTW(tc.Name))
			out, callErr := s.Call(tc.Name, tc.Arguments)
			text := ""
			if callErr != nil {
				text = callErr.Error()
			} else {
				raw, _ := json.Marshal(slimToolOut(out))
				text = string(raw)
			}
			msgs = append(msgs, ai.TurnMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    text,
			})
		}
	}
	if reply == "" && callsWroteBuild(s.Calls()) {
		fact := currentBuildContext(s.live())
		nudge := "不要再呼叫工具。根據本機目前這一套說出你的判斷、原因和你改了什麼。天賦點數用視窗保留的個數。不要用「本機配裝視窗目前是」開頭。"
		turn, err := model.ChatTurn(ctx, settings, append(msgs, ai.TurnMessage{Role: "user", Content: nudge + fact}), nil)
		if err == nil {
			out, _ := cleanSpeak(turn.Content)
			if out != "" && !isCannedWindowHeld(out) && !containsToolMarkup(out) {
				reply = out
			}
		}
	}
	if reply == "" {
		if c := lastAssistantJudgment(msgs); c != "" {
			reply = c
		}
	}
	reply = stripPlayerChoiceAsk(scrubForbidden(reply))
	kind, part := kindFromCalls(s.Calls())
	return mcpPlayResult{
		kind:   kind,
		part:   part,
		titles: s.Titles(),
		calls:  s.Calls(),
		reply:  reply,
		model:  true,
	}
}

func mcpToolDefs() []ai.ToolDef {
	out := make([]ai.ToolDef, 0)
	for _, t := range MCPTools() {
		name, _ := t["name"].(string)
		desc, _ := t["description"].(string)
		schema, _ := t["inputSchema"].(map[string]any)
		if strings.TrimSpace(name) == "" {
			continue
		}
		out = append(out, ai.ToolDef{
			Name:        name,
			Description: desc,
			Parameters:  schema,
		})
	}
	return out
}

func currentBuildContext(live Snapshot) string {
	if isPlaceholderStart(live) || strings.TrimSpace(live.ClassName) == "" {
		return ""
	}
	raw, err := json.Marshal(slimToolOut(compactBuild(live)))
	if err != nil {
		return ""
	}
	return string(raw)
}

func slimToolOut(out map[string]any) map[string]any {
	slim := make(map[string]any, len(out))
	for k, v := range out {
		if k == "xml" {
			continue
		}
		slim[k] = v
	}
	return slim
}

func isCannedWindowHeld(reply string) bool {
	return strings.HasPrefix(strings.TrimSpace(reply), "本機配裝視窗目前是")
}

func lastAssistantJudgment(msgs []ai.TurnMessage) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "assistant" {
			continue
		}
		c, _ := cleanSpeak(msgs[i].Content)
		if c == "" || isCannedWindowHeld(c) || isSnapshotOneLiner(c) || isNoJudgmentFallback(c) || containsToolMarkup(c) || looksLikeActAnnouncement(c) {
			continue
		}
		if !hasCJK(c) {
			continue
		}
		if asksPlayerToChoose(c) {
			c = stripPlayerChoiceAsk(c)
			if c == "" || asksPlayerToChoose(c) {
				continue
			}
		}
		return c
	}
	return ""
}

func replyNeedsWindowRewrite(reply string, snap Snapshot) bool {
	return !replyFitsWindow(reply, snap) || len(unofficialSupportClaims(reply, snap)) > 0 || isCannedWindowHeld(reply) || asksPlayerToChoose(reply)
}

func (h *Hub) rewriteReplyToWindowFact(ctx context.Context, model ai.ChatModel, settings ai.Settings, original, fact string, snap Snapshot) string {
	original = strings.TrimSpace(original)
	fact = strings.TrimSpace(fact)
	if !replyNeedsWindowRewrite(original, snap) {
		return original
	}
	if fact == "" {
		return original
	}
	if model == nil {
		if original != "" && !claimsStillOriginal(original) && !isNoJudgmentFallback(original) && !isCannedWindowHeld(original) {
			return original
		}
		return windowHeldAfterApply(snap)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	candidate := original
	for attempt := 0; attempt < 2; attempt++ {
		out := h.askRewriteFromWindow(ctx, model, settings, candidate, fact)
		if out == "" {
			break
		}
		out = officializeGemNames(out)
		if isCannedWindowHeld(out) {
			continue
		}
		if !replyNeedsWindowRewrite(out, snap) {
			return out
		}
		candidate = out
	}
	keep := func(s string) bool {
		s = strings.TrimSpace(s)
		return s != "" && !claimsStillOriginal(s) && !isNoJudgmentFallback(s) &&
			!isCannedWindowHeld(s) && !asksPlayerToChoose(s) &&
			len(replyNamesAbsentFromWindow(s, snap)) == 0 &&
			len(replyFactMismatches(s, snap)) == 0
	}
	if keep(original) {
		return original
	}
	if keep(candidate) {
		return candidate
	}
	if stripped := stripFalseTreeAndGearClaims(original, snap); keep(stripped) {
		return officializeGemNames(stripped)
	}
	if stripped := stripFalseTreeAndGearClaims(candidate, snap); keep(stripped) {
		return officializeGemNames(stripped)
	}
	if original != "" && !isCannedWindowHeld(original) &&
		len(replyNamesAbsentFromWindow(original, snap)) == 0 {
		return original
	}
	return windowHeldAfterApply(snap)
}

func (h *Hub) askRewriteFromWindow(ctx context.Context, model ai.ChatModel, settings ai.Settings, original, fact string) string {
	turn, err := model.ChatTurn(ctx, settings, []ai.TurnMessage{
		{Role: "system", Content: modelSystemPrompt},
		{Role: "user", Content: "本機配裝視窗實際持有的內容：" + fact + "\n你剛才對玩家說：「" + original + "」。用你自己的判斷、原因和你改了什麼改寫給玩家，技能與輔助名稱改成視窗裡的官方繁中，視窗裡有的輔助都要說到，只拿掉或改掉跟視窗不符的部分。視窗職業是女術者就不要說女巫。不可說視窗沒有的天賦點數，也不可說配了視窗沒有的副手、法器、盾牌、焦點、護符、戒指或頭身手套鞋。主技能組裡的主動技能不要說成輔助，也不要說成其他技能組或第二輸出。不要問玩家選哪邊、哪個方向或要不要繼續；不要叫玩家下次再說，不要提工具額度；你自己給判斷和要做的下一步。不要改成固定短句，不要用「本機配裝視窗目前是」開頭，不要重開話題。"},
	}, nil)
	if err != nil || strings.TrimSpace(turn.Content) == "" {
		return ""
	}
	return scrubForbidden(strings.TrimSpace(turn.Content))
}

func (h *Hub) speakWindowTruth(ctx context.Context, model ai.ChatModel, settings ai.Settings, original, fact string) string {
	original = strings.TrimSpace(original)
	fact = strings.TrimSpace(fact)
	if fact == "" {
		return original
	}
	if model == nil {
		if original == "" {
			return fact
		}
		return original + "\n\n" + fact
	}
	if ctx == nil {
		ctx = context.Background()
	}
	turn, err := model.ChatTurn(ctx, settings, []ai.TurnMessage{
		{Role: "system", Content: modelSystemPrompt},
		{Role: "user", Content: "本機配裝視窗的真實狀態：" + fact + "\n你剛才對玩家說：「" + original + "」。用你自己的話改寫給玩家。視窗沒有套用或讀回對不上的部分，不可說已經改好或視窗已更新。不要套固定模板，不要重開話題。"},
	}, nil)
	if err != nil || strings.TrimSpace(turn.Content) == "" {
		if original == "" {
			return fact
		}
		return original + "\n\n" + fact
	}
	out := scrubForbidden(strings.TrimSpace(turn.Content))
	if mentionsWindowNotUpdated(out) {
		if claimsWindowUpdated(out) {
			return out + "\n\n" + fact
		}
		return out
	}
	if original != "" && !claimsWindowUpdated(original) {
		return original + "\n\n" + fact
	}
	return fact
}

func claimsWindowUpdated(reply string) bool {
	s := reply
	for _, p := range []string{
		"視窗已更新", "已经改好", "已經改好", "已經把", "已经把",
		"已寫入本機", "已写入本机", "視窗已套用",
		"寫進本機", "写入本机", "寫進視窗", "写进视窗",
		"已經寫進", "已经写进", "已寫進", "已写进",
		"目前這套已經", "目前这套已经",
	} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func mentionsWindowNotUpdated(reply string) bool {
	s := reply
	for _, p := range []string{"沒有更新", "没有更新", "沒有套用", "没有套用", "對不上", "对不上", "沒有寫入", "不能當成已改好", "不能說已經改好"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func claimsStillOriginal(reply string) bool {
	s := reply
	for _, p := range []string{
		"原本那一套", "還是原本", "还是原本", "仍是原本", "仍是起始",
		"起始配裝", "起始配装", "沒有成功套用", "没有成功套用",
	} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func isNoJudgmentFallback(reply string) bool {
	return strings.Contains(reply, "沒有給出判斷") || strings.Contains(reply, "沒有說出判斷") || strings.Contains(reply, "模型呼叫失敗")
}

func mentionsFailedApply(reply string) bool {
	s := reply
	for _, p := range []string{"沒有更新", "没有更新", "沒有套用", "没有套用", "沒有寫入", "不能當成已改好", "不能說已經改好"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func replyFitsWindow(reply string, snap Snapshot) bool {
	if strings.TrimSpace(reply) == "" || isNoJudgmentFallback(reply) {
		return false
	}
	if !isPlaceholderStart(snap) && (claimsStillOriginal(reply) || mentionsFailedApply(reply)) {
		return false
	}
	return len(replyNamesAbsentFromWindow(reply, snap)) == 0 && len(replyFactMismatches(reply, snap)) == 0
}

func (s *MCPSession) requestedLevel() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	users := append([]string(nil), s.users...)
	s.mu.Unlock()
	best := 0
	for _, u := range users {
		if n := requestedCharLevel(u); n > best {
			best = n
		}
	}
	return best
}

func askedLevelingRoute(message string) bool {
	t := tradify(strings.TrimSpace(message))
	if t == "" {
		return false
	}
	return regexp.MustCompile(`(?i)(?:從|从).{0,24}到\s*(?:lv|LV)?\s*\d+`).MatchString(t)
}

func askedLevelingFrom(message string, s *MCPSession) bool {
	if askedLevelingRoute(message) {
		return true
	}
	if s == nil {
		return false
	}
	s.mu.Lock()
	users := append([]string(nil), s.users...)
	s.mu.Unlock()
	for _, u := range users {
		if askedLevelingRoute(u) {
			return true
		}
	}
	return false
}

func (s *MCPSession) continueIncompleteWithTools(ctx context.Context, model ai.ChatModel, settings ai.Settings, msgs *[]ai.TurnMessage, message string) string {
	if s == nil || model == nil || msgs == nil {
		return ""
	}
	_ = message
	tools := mcpToolDefs()
	var spoken string
	for attempt := 0; attempt < 4; attempt++ {
		if !liveBuildIncomplete(s) {
			break
		}
		nudge := incompleteBuildNudge(s)
		nudge += " 工具還可以用。缺機制藍圖就 webpob_set_blueprint（頂層填 explanation／unusedInteraction／chosenVsSamples／comparedDirections／damage_delivery 等，不要傳空 {}），缺 1–99 就 webpob_set_route 並在過渡等級 edit_level+calc，改過裝備／技能還沒 calc 就立刻 calc。一次改一件，輸出和防禦都根據這次計算往上拉，不要停在骨架。"
		if fact := currentBuildContext(s.live()); fact != "" {
			nudge += " 本機目前這一套：" + fact
		}
		*msgs = append(*msgs, ai.TurnMessage{Role: "user", Content: nudge})
		turn, err := model.ChatTurn(ctx, settings, *msgs, tools)
		if err != nil {
			break
		}
		*msgs = append(*msgs, ai.TurnMessage{
			Role:             "assistant",
			Content:          turn.Content,
			ToolCalls:        turn.ToolCalls,
			ReasoningContent: turn.ReasoningContent,
		})
		if len(turn.ToolCalls) == 0 {
			out, _ := cleanSpeak(turn.Content)
			if isCannedWindowHeld(out) || isSnapshotOneLiner(out) || looksLikeActAnnouncement(out) {
				continue
			}
			if out != "" {
				spoken = out
			}
			if liveBuildIncomplete(s) {
				continue
			}
			break
		}
		for i, tc := range turn.ToolCalls {
			if strings.TrimSpace(tc.ID) == "" {
				tc.ID = "call_" + strings.ReplaceAll(tc.Name, "webpob_", "") + "_x" + strconv.Itoa(i+1)
				turn.ToolCalls[i] = tc
			}
			s.liveStatus(toolStatusTW(tc.Name))
			out, callErr := s.Call(tc.Name, tc.Arguments)
			text := ""
			if callErr != nil {
				text = callErr.Error()
			} else {
				raw, _ := json.Marshal(slimToolOut(out))
				text = string(raw)
			}
			*msgs = append(*msgs, ai.TurnMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    text,
			})
		}
		clean, _ := cleanSpeak(turn.Content)
		if clean != "" && !isCannedWindowHeld(clean) && !isSnapshotOneLiner(clean) && !looksLikeActAnnouncement(clean) {
			spoken = clean
		}
	}
	return spoken
}

func requestedCharLevel(text string) int {
	text = tradify(strings.TrimSpace(text))
	if text == "" {
		return 0
	}
	patterns := []string{
		`(?:等級|等级|level)\s*(?:最高|最多|至少)?\s*(\d{1,3})`,
		`(\d{1,3})\s*(?:級|级)`,
		`(?i)(?:從|从).{0,24}到\s*(?:lv|LV)?\s*(\d{1,3})`,
		`(?i)lv\s*\d{1,3}\s*到\s*(?:lv|LV)?\s*(\d{1,3})`,
		`(?i)\blv\s*(\d{1,3})\b`,
	}
	best := 0
	for _, p := range patterns {
		for _, m := range regexp.MustCompile(p).FindAllStringSubmatch(text, -1) {
			if len(m) < 2 {
				continue
			}
			n, err := strconv.Atoi(m[1])
			if err != nil || n < 2 || n > 100 {
				continue
			}
			if n > best {
				best = n
			}
		}
	}
	return best
}

func requestedLevelHint(message string, live Snapshot) string {
	want := requestedCharLevel(message)
	if want <= 0 {
		return ""
	}
	have := live.Level
	if have == want {
		return ""
	}
	if have <= 1 {
		return fmt.Sprintf("玩家要求角色等級 %d。呼叫 webpob_new_build 時必須傳 level=%d，或寫入後立刻呼叫 webpob_edit_level 傳 level=%d。", want, want, want)
	}
	return fmt.Sprintf("玩家要求角色等級 %d，目前本機是 %d。請呼叫 webpob_edit_level，參數 level=%d。不要改職業或技能。", want, have, want)
}

const autonomousActNudge = "不要只說要查或要做，直接呼叫工具執行，完成後再回覆玩家。你還沒有把配裝寫進本機視窗。讀敘述不是套用。請寫入你選的配裝。不要只丟玩家原話，不要套關鍵字食譜。還沒寫入就不可對玩家說已經改好或視窗已更新。"

const allocateTreeNudge = "這套新 BD 的天賦還只有職業起點，還沒完成。請用 webpob_edit_passives 自己選 nodes 或 add，把主技能需要的天賦與昇華點上去。不要套固定食譜。不要叫玩家下次再來，也不要提工具額度或輪次。"

const supportNameNudge = "剛才的輔助沒有寫進視窗。這不是資料庫缺少官方繁中名稱。請用官方繁中名稱再呼叫 webpob_edit_support（skill 用主技能的官方繁中或 id）。不要叫玩家下次再來。"

const lastRoundSpeakNudge = "用官方繁中對玩家說明機制、玩法、主技能組實際掛了哪些輔助（不要把其他技能組的輔助說成主技能）、其他技能組各自的輔助、防禦數字、詞綴、1 到 99 的升級／過渡路線，以及尚未驗證的部分。每一個名稱都要和本機視窗一致，不要寫只讀過敘述沒裝備的技能，不要寫沒點的昇華。不要保留英文遊戲名。還沒寫入本機視窗就不可說已經改好。空欄、昇華 0/8、缺機制藍圖、缺 1–99 抽查、改過裝備還沒 calc，就繼續呼叫工具，不要只說「我先…再繼續」然後停。不要停在骨架。不要提工具額度，不要叫玩家下次再說。"

func extraTreeRoundsFor(message string) int {
	lv := requestedCharLevel(message)
	if lv >= 80 {
		return extraHighLevelTreeRounds
	}
	if lv >= 50 {
		return 12
	}
	return extraNewBuildTreeRounds
}

func allocateTreeNudgeFor(snap Snapshot, message string) string {
	if treeIsOnlyClassStart(snap) {
		return allocateTreeNudge
	}
	want := requestedCharLevel(message)
	if want <= 0 {
		want = snap.Level
	}
	have := displayedPassiveCount(snap)
	budget := displayedPassiveBudget(want)
	asc := displayedAscendancyCount(snap)
	return fmt.Sprintf("這套新 BD 的天賦還沒點到符合等級的程度（視窗已配置天賦 %d/%d，昇華 %d/8）。請繼續用 webpob_edit_passives 自己選能從目前節點連上的 nodes 或 add，把主技能需要的天賦與昇華點上去。點數以視窗「已配置天賦」為準，不要把職業起點算進去。不要套固定食譜。不要叫玩家下次再來，也不要提工具額度或輪次。", have, budget, asc)
}

func treeOrSupportNudge(message string, s *MCPSession) string {
	if s != nil && s.supportWritePending() && !newBuildTreeUnfinished(message, s) {
		return supportNameNudge
	}
	if s != nil && liveBuildIncomplete(s) {
		nudge := incompleteBuildNudge(s)
		if newBuildTreeUnfinished(message, s) || treeIsOnlyClassStart(s.live()) {
			nudge = strings.TrimSpace(nudge + " " + allocateTreeNudgeFor(s.live(), message))
		}
		return nudge
	}
	if s != nil && offenceLooksBroken(s.live(), sessionCalc(s)) {
		return incompleteBuildNudge(s)
	}
	if s == nil {
		return allocateTreeNudge
	}
	return allocateTreeNudgeFor(s.live(), message)
}

func toolInspectsOnly(name string) bool {
	switch name {
	case ToolReadBuild, ToolRefreshBuild, ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolCalc, ToolReadNotes, ToolExportBuild:
		return true
	default:
		return false
	}
}

func turnInspectsOnly(calls []ai.CalledTool) bool {
	if len(calls) == 0 {
		return false
	}
	for _, c := range calls {
		if !toolInspectsOnly(c.Name) {
			return false
		}
	}
	return true
}

func treeIsOnlyClassStart(snap Snapshot) bool {
	n := allocatedTreeCount(snap)
	start := classStart(snap.ClassName)
	if n <= len(start) {
		return true
	}
	return sameNodeSet(snap.Nodes, start)
}

func looksLikeActAnnouncement(text string) bool {
	orig := tradify(strings.TrimSpace(text))
	if orig == "" {
		return false
	}
	return containsAny(orig,
		"先確認", "先查", "先看", "先讀", "我來設計", "接下來我會先",
		"我先", "我會先", "讓我先", "接下來先", "先核對")
}

func calledNewPage(calls []string) bool {
	for _, name := range calls {
		switch name {
		case ToolNewBuild, ToolEditClass, ToolImportBuild:
			return true
		}
	}
	return false
}

func newBuildTreeUnfinished(message string, s *MCPSession) bool {
	if s == nil || !callsWroteBuild(s.Calls()) {
		return false
	}
	if calledNewPage(s.Calls()) {
		return treeShortOfLevel(message, s.live())
	}
	return treeIsOnlyClassStart(s.live())
}

func newBuildWorkUnfinished(message string, s *MCPSession) bool {
	if s == nil {
		return false
	}
	if offenceLooksBroken(s.live(), sessionCalc(s)) {
		return true
	}
	if callsWroteBuild(s.Calls()) {
		return newBuildTreeUnfinished(message, s) || s.supportWritePending() || liveBuildIncomplete(s)
	}
	return liveBuildIncomplete(s)
}

func (s *MCPSession) liveStatus(status string) {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.setChatStatus(status)
}

func (s *MCPSession) liveRound() {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.noteChatRound()
}

func toolStatusTW(name string) string {
	switch name {
	case ToolReadDesc, ToolJudgePair, ToolReadNotes, ToolStudyBuilds, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild:
		return "正在研究真實配裝的機制…"
	case ToolNewBuild, ToolImportBuild, ToolEditClass:
		return "正在建立新配裝…"
	case ToolEditPassives, ToolResetPassives, ToolEditTreeSpec, ToolEditAttribute, ToolEditMastery, ToolEditNodeOverride, ToolSocketJewel, ToolEditWeaponSetNodes:
		return "正在搜尋並配置天賦與昇華…"
	case ToolEditSkill, ToolEditActive, ToolEditSupport, ToolEditEquipment, ToolEditGem, ToolToggleFlask, ToolAddGrantedSkill, ToolSetMainSkillGroup, ToolToggleSkillGroup, ToolUpdateSkillGroup, ToolEditSkillSet, ToolEditItemSet, ToolEditLevel, ToolEditMeta, ToolEditConfig, ToolEditPlanner, ToolEditNotes:
		return "正在調整技能與裝備…"
	case ToolApply, ToolRefreshBuild, ToolReadBuild, ToolCalc, ToolExportBuild, ToolUndo, ToolRedo:
		return "正在寫入本機配裝視窗並核對…"
	default:
		return "正在思考流派方向…"
	}
}

func callsWroteBuild(calls []string) bool {
	for _, name := range calls {
		if toolWritesBuild(name) {
			return true
		}
	}
	return false
}

func toolWritesBuild(name string) bool {
	switch name {
	case ToolReadBuild, ToolRefreshBuild, ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolCalc, ToolReadNotes, ToolExportBuild:
		return false
	case "":
		return false
	default:
		return true
	}
}

func kindFromCalls(calls []string) (ChangeKind, pointedPart) {
	joined := strings.Join(calls, ",")
	has := func(name string) bool { return strings.Contains(joined, name) }
	if has(ToolNewBuild) || has(ToolEditClass) || has(ToolImportBuild) {
		return ChangeNewAttempt, partNone
	}
	if has(ToolEditPassives) {
		return ChangeLocal, partTree
	}
	if has(ToolEditSkill) || has(ToolEditActive) {
		return ChangeLocal, partSkill
	}
	if has(ToolEditSupport) {
		return ChangeLocal, partSupport
	}
	if has(ToolEditEquipment) || has(ToolToggleFlask) || has(ToolEditItemSet) || has(ToolSocketJewel) {
		return ChangeLocal, partItem
	}
	if has(ToolResetPassives) || has(ToolEditAttribute) || has(ToolEditMastery) || has(ToolEditNodeOverride) || has(ToolEditTreeSpec) || has(ToolEditWeaponSetNodes) {
		return ChangeLocal, partTree
	}
	if has(ToolSetMainSkillGroup) || has(ToolToggleSkillGroup) || has(ToolUpdateSkillGroup) || has(ToolAddGrantedSkill) || has(ToolEditSkillSet) || has(ToolEditGem) {
		return ChangeLocal, partSkill
	}
	return ChangeLocal, partNone
}
