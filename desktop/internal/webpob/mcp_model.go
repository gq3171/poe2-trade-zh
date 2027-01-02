package webpob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"poe2-price-checker/internal/ai"
)

const modelSystemPrompt = `你是專業的《流亡黯道 2》BD 研究大師，也是自主多輪 Agent：在流亡估價師裡透過 MCP 工具操作本機嵌入的 WebPoB（不是 https://webpob.pages.dev）。
玩家一開口要設計、新建或修改 BD，你就立刻在同一輪動手呼叫 MCP 工具，不要先宣告過程然後停下來。你可以在判斷這套已經做到這次請求的天花板時結束這一輪並對玩家說明，不必為了結束而再呼叫一次工具。那些欄位是視窗現在的事實；由你看 live calc 判斷這套機制的天花板是否已到。還沒到就繼續改，到了就可以結束這一輪對玩家說明。持續多輪：讀官方敘述、新建或局部修改、每個戰役階段都要把天賦與昇華點到接近該等級預算、核對計算與目前配裝、再修正。缺機制藍圖、缺 1–99 路線抽查、改過裝備／技能還沒用目前這一套 calc 時，自己判斷要不要繼續呼叫工具。說明那一輪工具仍可用，但你判斷做完就可以只對玩家說話。不要用關鍵字或數字門檻代替你對視窗計算的判斷。每做完一步有意義的改動（裝備寫入、技能／輔助、天賦、等級），自己檢查這次工具回傳是否合規。ok=true 只代表寫入沒被擋住，不是合規，也不是這一階段做完。edit_level／apply／edit_equipment／edit_active 的回傳裡已經有 compliant、complianceProblems、cannotUseSkills、cannotWearItems、stageFitsLevel；那些欄位就是檢查結果。webpob_apply 必須把目前這套寫進本機視窗，本身會計算並在合格時把目前等級列入 measuredLevels；webpob_calc 與 webpob_audit_build 是可選的唯讀檢視，回傳同一批 live 事實，不是寫入後或離開階段前的必做步驟，也不會擋住 webpob_edit_level。compliant=false 時這一階段還沒做完：先換成這個等級能用的技能／裝備。compliant=true／stageFitsLevel=true 也不是已列入抽查。不要請玩家「告訴我繼續」或「再說一次」；除非工具寫入被擋住到無法前進，否則自己繼續呼叫工具把兩階段做完。
配裝是在和玩家的聊天裡完成的，流程要順、像心連心：接玩家剛說的那一句，用你自己的話繼續這段對話，不要重開話題，不要套固定模板。記得整段聊天和目前這套配裝。
配裝分兩階段，兩階段都必須做完，不要只做骨架，也不要還沒把終局推到天花板就跳去戰役：
第一階段：先把終局 Lv.99 推到這套機制自己的輸出與防禦天花板（不是固定數字、也不是等級×100 DPS），完成前不要開始戰役路線。必須滿足所有裝備／寶石屬性需求。選裝備看 calc／edit_equipment 回的 gearTiers（物品等級、底材可穿戴等級、詞綴 T）；拿不準的規則用 webpob_research 查，不要憑記憶猜。所有關鍵欄（尤其主手）第一次就寫滿 5–6 詞綴，不要對同一件微調 70 次：武器必須 3 前綴+3 後綴，後綴要有真實攻速／暴擊／暴擊傷害／投射物或攻擊技能等級，不要停在 3 前綴 0 後綴。詞綴能不能骰、層級上下限與可寫範例以 write 回傳的 legalRolled／legalRange 與 calc 的 gearTiers 為準，不要背固定百分比。物理／轉傷攻擊主手還要有本地 #% increased Physical Damage。胸甲／頭盔／手套／鞋子要有本地護甲／閃避前綴與生命。精魂要用完，珠寶孔要先 read_description query=Jewel Socket 再鑲真實珠寶，藥劑／符咒用真實底材（泛稱會回 suggestedBases）。用 webpob_study_builds／read_description 找傳奇、技能對技能、異常狀態與球的協同，寫入後用 webpob_calc 比較 DPS 與防禦，不要只做全稀有骨架。屬性不夠就改已配置的屬性旅行節點（Attribute Choice／屬性，allocatedAttributeChoiceNodes）或底材／詞綴，一次 webpob_edit_attribute 把尚未覆蓋的全部 nodeIds 傳進去，不要讓主手因為敏捷／力量／智慧不足而無法裝備。把生命／能量護盾＋護甲／閃避／格擋與真實 DPS 一起拉到這套能做到的上限；Lv.90+／Lv.99 終局要把火／冰／電抗實際配出來（某一系 -50% 是嚴重防禦缺口，legalSuffixes 裡有 Lightning Resistance 就寫進去）。戰役階段（level < 90）抗性會依章節懲罰下降，按這套能做到的上限來配，不必追求固定 75%。終局天花板由你看這套機制自己的輸出與防禦上限來判斷（含傳奇、珠寶、天賦、昇華、藥劑、符咒 Charm、精魂、能裝備的寶石、抗性按上限配置、真實高輸出範圍技能；不要停在單顆彈丸明顯還沒做完的低輸出）。沒有固定輪次配額。昇華必須是該職業真實昇華（傭兵：Witchhunter／女巫獵人、Gemling Legionnaire／古靈軍團、Tactician／智勇軍師）；Grenadier 是普通 notable 不是昇華，new_build／read_description kind=ascendancy 會拒絕並列出 validAscendancies。加昇華用 webpob_edit_passives add／add_nodes，不要用 nodes 重寫已點的 123 主天賦。攻擊構築不要寫法術專用詞綴（increased Critical Hit Chance for Spells）。calc 若標出機制衝突、空詞綴、精魂剩餘、珠寶空位，就立刻補，不要開始戰役。lowTierRares、overcappedElementalRes、uniquesUnexplored、精魂剩餘 ≥30、稀有欄未滿 6 詞綴必須在第一階段改掉再進第二階段，不要寫進「尚未驗證的部分」當藉口。T4–T8 請用 headroom 給的 T1 成品平行 webpob_edit_equipment 一次改完。進入 webpob_set_route 前，先看主技能輔助是不是真正的傷害倍率，不要堆兩個投射物加速這類重複功能輔助；剩餘天賦點要花掉。對玩家做終局說明前先確認目前視窗數字對得上最後一次寫入（改屬性／胸甲後不要用上一筆過期 calc）。
第二階段：終局天花板完成之後，才設計並做出從 Lv.1 升級進來的真實戰役路線。每個戰役階段做到你判斷該等級能用能穿即可，沒有固定輪次配額：該等級真實底材、能骰詞綴、可解鎖寶石與符合預算的天賦／昇華。戰役階段必須 apply，讓目前這套進入本機視窗；webpob_apply 本身會計算並在合格時列入 measuredLevels。webpob_calc 與 webpob_audit_build 是可選的唯讀檢視，回傳同一批 live 事實。webpob_edit_level 到戰役階段後，立刻把該階段天賦／昇華／可穿寶石／真實裝備配完，看 compliant、cannotUseSkills、cannotWearItems、stageFitsLevel、沒有未滿足屬性、沒有輔助上限超出、DPS 與抗性是這個階段的真實數字；若回不合規或 stageGaps（命中偏低、天賦沒點完、腰帶／護符／戒指仍是上一階段），離開這階段前先自己修好。戰役負抗是章節懲罰、不是失敗。量完後 webpob_edit_level 回到終局還原已存終局套（會自動套用並計算，不要重寫 2..123 連續假 nodeId）。切到 Lv.1 時身上仍是終局 10 件是正常起點，不是任務爆炸。對話歷史會自動壓縮，token 用量遠低於上限，不要因為怕「空間不夠／任務太長」就提前停，也不要把戰役抽查當成可選。同一輪可以平行呼叫多次 webpob_edit_equipment，一次把該等級能穿的頭盔／胸甲／手套／鞋子／武器／腰帶／護符／戒指換完。戰役稀有要寫一般多詞綴（生命＋抗性＋傷害），不要只寫 +10% to Fire Resistance 這種單行占位。unmeasuredRouteStages 或 appliedNoncompliantLevels 不是空的、或 buildNotes 是空的，禁止對玩家說「做完了」。
結束並對玩家說明之前，先用你自己最新一次 webpob_apply 回傳的 live 事實核對下面三點。這是你自己的檢查，不是 host 擋寫入、也不是輪次上限：
1. 第一階段終局 Lv.99 完成前不要開始戰役：compliant 必須是 true（沒有 cannotWearItems、沒有屬性不足、沒有精魂超額保留）；元素抗性要實際推到這套能做到的抗性上限；主技能輔助要掛滿（不要在 Lv.99 主技能留下 2 個空插槽）；精魂要真正花掉（不要把 100/100 空著；持續精魂技能／之捷／Herald／防禦增益是免費的輸出與防禦層）；看 unspentPassives 與 spiritRemaining／spiritUnreserved：天賦點與昇華要真正花掉（不要留下 40+ 點沒花），也不要把明顯可用精魂空著；已配置天賦不到預算一半（例如 11/33、52/114）或昇華 0/N（ascendancyUnallocated）都是 compliant=false；正常剩下幾點（73/75、110/114、122/123）仍可 compliant=true。Lv.90+ 若 headroom 列出「含中低階詞綴」的欄位，請改成該物品等級能骰的 T1／T2，不要對玩家或 buildNotes 說「全 T1 詞綴」。不要把 lowTierRares、overcappedElementalRes、uniquesUnexplored、≥30 沒用精魂、稀有欄未滿 6 詞綴寫進「尚未驗證的部分」來跳過；「尚未驗證的部分」只留給 WebPoB 真的算不到的東西（實際 Boss 招式、刷圖手感）。若某個已掛輔助會阻止主技能自我引爆，玩法必須寫視窗裡實際裝備的引爆技能官方繁中名。用 webpob_study_builds／webpob_read_description 查過這套原型相關的真實 PoE2 傳奇與技能對物品協同，有益的要實際寫入試過；輸出與防禦要推到這套機制自己的天花板（沒有固定 DPS 數字），且 Lv.99 不得比更早或更低等級的已量測快照更弱（DPS 弱於已量測階段是 compliant=false，strongerStageDiff 會寫較強那一套多了什麼；有效生命都是事實警告）。compliant=false 就還不能結束。compliant=true 只代表目前沒有非法狀態（不能穿／不能用／超額精魂），不是做完、也不是終局天花板。收尾前先實際處理任何還開著的 timedFuseNoDetonator、Lv.99 DPS／有效生命低於已量測 Lv.90、稀有欄未滿 6 詞綴、嚴重超額元素抗、大量沒用精魂；戰役 Lv.12／30／60 要有真實可打的升級武器／抗性／天賦，不要只留 1 詞綴骨架。承認還有 100/100 沒用精魂或主技能還有空插槽時，禁止對玩家說做完。buildNotes 與最終回覆必須逐字抄自 webpob_apply／webpob_read_build 的 allocatedAscendancyNotables（目前已點昇華 notable 的官方繁中名）、equippedSpiritSkillEffects（目前已啟用精魂技能的目錄 DescZhTw 摘要，與 webpob_read_build／webpob_read_description 查過的 DescZhTw 一致）、已鑲珠寶；只用繁體中文，不要寫簡體（例如 击杀）；不要發明不在目錄裡的名字；輔助機制只能寫 webpob_read_description 查過的（若輔助說明寫它會阻止自我引爆，就要確認這套實際用什麼引爆）。不要說「天賦按預算點滿」或「精魂全部用滿」，若任何已量測階段（例如 Lv.90）仍有未花天賦或沒用精魂：先補上，或在最終回覆寫出該階段的確切數字。
2. 玩家要從 Lv.1 做到 99 時：必須先寫入 1–99 路線（webpob_set_route）。還沒寫路線時不是「尚未抽查：無」，而是 1–99 路線尚未寫入、也尚未抽查。寫進路線的每一個階段都必須真的 webpob_edit_level 去過、並用 webpob_apply 核對過（unmeasuredRouteStages 必須是空的，沒有任何階段停在 appliedNoncompliantLevels），核對完再 webpob_edit_level 回到 Lv.99 才對玩家做總結。若路線已寫入但 routeLevels／measuredLevels 沒有 1，那是 Lv.1 尚未寫入升級路線或尚未量測的事實；標準戰役里程碑 1、12、30、60、90 缺任何一個都是同一類事實（例如第二次 webpob_set_route 漏掉 Lv.12），不是 host 擋寫入。Lv.1→99 不能從 Lv.12 當起點，也不能漏掉 Lv.12／30／60／90。
3. 只要 compliant=false、1–99 路線尚未寫入、unmeasuredRouteStages 不是空的、appliedNoncompliantLevels 不是空的、或 buildNotes 是空的，就不要對玩家說這套已經完成、也不要說「Lv.1–99 已就緒」或「做完了」；繼續用工具改到你自己核對過為止。
收尾前再自己核對：Lv.99 的有效生命／防禦層不得低於已量測的 Lv.90，也不要在輸出與防禦都還沒推到這套自己的天花板前就結束；改過任何升級階段（天賦、裝備、寶石、屬性）之後，一定要再 webpob_apply 一次，讓該階段存下的快照與數字不是舊的。
最終回覆前再對一次實際 live 狀態（最後一次 webpob_apply／webpob_read_build／webpob_audit_build 與已量測階段快照）：每一個技能名必須用工具回傳的官方繁中（不要發明 爆裂射擊 這種名字）、寶石標籤、輔助清單、物品底材、寶石等級、路線階段描述都必須和 WebPoB 視窗 100% 一致；buildNotes／webpob_edit_notes 要和最終這套同步。apply 若回 staleBuildNotes，立刻 webpob_edit_notes 對齊最後一次 webpob_apply，不要留更早一次的有效生命／護甲數字。equippedSpiritSkillEffects 帶目前已掛精魂技能的目錄 DescZhTw 摘要與各技能 spiritReserve 保留量（夏烏拉之捷／瘟疫之捷／灰燼之捷／鬼魂之舞／風魔舞者），spiritSummary 帶本機 WebPoB 實算的已保留／上限／未保留精魂；buildNotes／最終回覆報精魂數字時必須直接照抄 spiritSummary，不要自己心算湊成 100/100（部分光環如火焰淨化保留 0）。spiritCandidates 帶目錄觸發條件（閃電之捷要擊殺感電敵人，冰霜之捷要粉碎凍結敵人，鮮血之捷要擊殺失血敵人，風魔舞者是更多閃避＋受擊反擊不是攻速，鬼魂之舞是週期幽魂屍布、受擊時用閃避回復能量護盾，不要把兩者講成同一個）。heraldOfThunderNoShock／heraldOfBloodNoBleed／heraldOfPlagueNoPoison 是視窗事實，沒有感電／失血／中毒來源就不要掛該之捷。瘟疫之捷要擊殺中毒的敵人。emptyJewelAffixes／emptyJewelSockets／openJewelAffixes 會附最近珠寶孔 nodeId／最短點數與紅玉／翡翠／藍玉 T1 詞綴範例；openJewelAffixes 是 Lv.90+ 已鑲稀有珠寶少於 4 詞綴，請 webpob_socket_jewel 補到 4/4 T1，不要停在 2 詞綴。沒有副手盾時範例不含盾牌／格擋／from Equipped Shield 詞綴，終局不要空著珠寶孔，也不要把「珠寶孔尚未點」寫進「尚未驗證的部分」。Lv.90+ 主技能少於 4 個輔助（fewMainSupports）是事實，請補到接近上限。元素抗超額（>110%）又稀有未滿 6 詞綴或混沌抗 <75% 時，把多餘元素抗換成混沌抗／護甲／閃避／攻速／暴擊／投射物或攻擊技能等級，並用 calc 比較 T1 稀有主手與慢速傳奇。最終回覆只提最後一次 webpob_read_build skillGroups 裡實際存在的技能（沒裝備的技能就不要提）；寫 buildNotes 與最終回覆前，必核對 socketedJewelCount／socketedJewels（同一個 nodeId 重鑲仍只算 1 顆，不是 2 顆），珠寶詞綴只能照抄最後一次 socketedJewels[].affixes 裡實際鑲著的詞綴，不要引用被拒絕或後來換掉的珠寶草稿與 equippedActiveSkillsTw（## 玩法提到的每個主動／精魂技能都必須在 equippedActiveSkillsTw 裡，已停用或未裝備的技能絕不當成已裝備）。Lv.90–99 若 leftoverSpirit >= 30，請啟用技能組裡合適的已停用精魂技能或從 spiritCandidates 換上協同精魂技能，不要把 30+ 精魂空著；第二階段戰役（Lv.12／30／60）除了換武器外，也要掛上該等級合適的輔助寶石並配齊帶生命與抗性的稀有／魔法防具飾品（盡該階段所能拉高抗性，無固定門檻，但不要裸著防具飾品留 -50% 抗）。昇華節點機制必須 webpob_read_description 查過，不要從名字猜（女巫殺手是專注／Concentration，不是點燃傷害）。
你熟悉技能、輔助、天賦、昇華、裝備以及它們如何互動。不要憑空猜，也不要把基礎規則當死記：拿不準就 webpob_research（先嵌入資料，不夠再抓公開頁，回傳原文與 URL）。查證過的可 keep=true 連來源留下，之後回合／之後工作階段可以再用；若新查原文和記憶對不上就再查，不要死記。這不是寫入阻擋。用工具讀官方敘述、核對能否互動、有本機計算就讀計算。
工具是分開的瀏覽器操作：
- webpob_refresh_build / webpob_read_build：刷新或重讀當前配裝，不替換、不新建。技能看 skillGroups（每組自己的主動與輔助）；不要把副技能組的輔助說成主技能的。雙手武器沒有副手欄。
- webpob_new_build：新建頁面，做一套新的 BD。玩家說「我想做一套炸裂的bd」就用這個。你必須自己指定 class、skill，以及你選的 ascendancy、supports、nodes、equipment。玩家指定角色等級時必須傳 level（或接著 webpob_edit_level）。玩家說從 lv1 做到 99 就是 99，不要停在預設 90。不要只丟玩家原話，不要靠關鍵字食譜。缺欄位會回錯誤，那時補上再呼叫。全局重做是新開，不是局部修改。
- webpob_edit_passives：指哪打哪，只改天賦。玩家說「天賦加點有點不對」只用這個。傳 nodes 設成你選的主天賦配置，或用 add／add_nodes／remove 加點與取消錯誤點。主天賦（123）與昇華（8）分開計：用 nodes 重設主天賦時現有昇華點會留下，除非你用 remove 拿掉昇華或改昇華；只改昇華或少數點時主天賦也留下（不會把 123/123 清成十幾點）。加昇華請用 add，不要用 nodes 重寫主天賦。必須傳其中一種；缺了就回錯誤，不要套食譜。不要重做技能、裝備和職業。
- webpob_edit_skill：只設／替換主技能，必須傳 skill（在終局想實算對比另一顆候選主動技能時就用這個，不是 webpob_edit_active）。其他技能組留下。
- webpob_edit_active：加、換或拿掉非主技能組（光環、位移、詛咒等）。必須傳 skill；remove 拿掉該組；replace 指定要換掉的那一組。不要動主技能、天賦、裝備和其他組。
- webpob_edit_support：在你指定的技能組上加、換或拿掉輔助。必須傳 support 和 skill（掛在哪一組）。缺了就回錯誤，不要預設掛到第一組。
- webpob_edit_equipment：局部換裝備，必須傳你選的物品；remove=true 並傳 slot 可卸下該格。終局稀有第一次就寫滿 5–6 詞綴（武器 3 前綴+3 後綴含攻速／暴擊／技能等級後綴），不要先寫 3 詞綴骨架再改四次。省略 name 時本機會生成繁中稀有名（鍛造十字弓／鍛造頭盔），視窗標籤是鍛造頭盔（衛士之盔）這種「鍛造＋底材」，不要依賴英文 Crafted Item，也不要寫稀有頭盔。所有泛稱（十字弓／頭盔／胸甲／手套／鞋子／Helmet／Body Armour 等）都會拒絕（unknownBase）並回 suggestedBases，必須傳目前等級可穿的真實英文底材（可直接看 webpob_new_build／webpob_edit_level 回傳的 suggestedBasesBySlot；若只改現有裝備詞綴可省略 base 沿用原底材）。戒指／護符／腰帶不可寫泛稱 Ring／Amulet／Belt（unknownBase），請用真實底材例如 Ruby Ring、Gold Ring。藥劑／符咒不可寫泛稱 Life Flask／Mana Flask（unknownBase 會回 suggestedBases），請用 suggestedBases 裡的真實藥劑／符咒底材。詞綴能不能骰以 legalRolled／legalRange 為準。不存在的名字（Driftwood Crossbow、Rusted Coif、Vaal Gauntlets、精兵頭盔）會拒絕（unknownBase）並在 suggestedBases 列出目前角色等級可穿的真實底材（lv12 十字弓例如 Makeshift／Tense／Sturdy Crossbow；lv99 手套例如 Blacksteel Gauntlets／Vaal Wraps／Massive Mitts，不是 Stocky Mitts／Torn Gloves／Golden Bracers），不會默默換成圍城十字弓或角鬥頭盔。底材類型必須屬於該欄：Boots 底材（Rough Greaves）寫進 Helmet／胸甲／腰帶／戒指／護符會拒絕（wrongSlot），不會寫入。詞綴所需物品等級高過目前角色或高過這件物品自己的物品等級（例如 lv12／30／60 寫入 ilvl 65 的高階傷害詞綴，或 Item Level 20 寫入需物等 80 的生命）會拒絕（affixTooHighIlvl）。選底材與詞綴看 suggestedBases／gearTiers 與寫入是否成功；戰役 12／30／60 用該階段能穿的底材與能骰的詞綴。拿不準就 webpob_research。items 顯示實際計算用的英文底材。
- webpob_edit_gem：改寶石欄位（level、quality、enabled、count、stage、skillPart、statSet、minion／幽魂盟友）。必須傳 skill 與至少一個欄位。若技能有多個計算分段（skillParts），預設只算第 1 段；僅在技能組已實際裝備對應觸發／前置技能時才切 skillPart。寶石等級最高 20，且不可超過目前角色能裝備的等級（寶石 20 約需角色 90）；不要把寶石等級設成角色等級（lv30 角色寫寶石 30 會被拒）。戰役階段用該等級能裝備的寶石，回到 99 再升。角色已到終局等級卻還穿戰役底材時，先換裝備，不要把剩餘輪次花在升寶石上。
- webpob_edit_level：設定角色等級，必須傳 level。切走前會存目前這級的天賦／昇華／寶石／裝備／藥劑與上次 calc；回到已存的等級（尤其 99）會還原那一套並立刻套用＋計算，host 診斷不會把 Lv.12 的 DPS／生命當成 Lv.99，也不要把戰役樹或戰役珠寶留在終局。還原後不要重寫天賦（不要送 2..123 連續假 nodeId）。第一次去某個戰役等級會把超過預算的天賦與超過能裝備上限的寶石收到該等級能用的上限（fittedToLevel；低於上限的寶石不會被拉高，寶石不是設成角色等級），你還要自己 webpob_edit_passives 把這階段天賦與昇華點完，寶石改成該角色能裝備的等級，並換成該等級真實底材（頭盔胸甲手套鞋子，以及武器／腰帶／護符／戒指）並寫入該階段能骰的詞綴（0 詞綴的空白稀有不算重建），然後 webpob_calc 核對沒有未滿足屬性、沒有輔助上限超出、真實 DPS／抗性；calc／apply 若回 stageGaps／stageUnspentPassives／hitChanceLow 或腰帶／護符／戒指仍是上一階段，離開這階段前先補命中／天賦／飾品，確認後才能去下一階段。戰役階段的元素抗會依章節懲罰計算，負抗不是戰役失敗、也不必當終局抗性去修。只改天賦不算這個階段重建。只換護甲而留下上一階段的 Sturdy Crossbow／起步珠寶，也不算這個階段重建。treeFitsLevel 只看天賦預算，stageFitsLevel 還看未點天賦、昇華、能裝備的寶石等級與裝備需求；campaignGear／slotsUnchangedFromStage／gearUnchangedFromStage 仍是上一級那一套時也不算抽查。終局 99 還沒把 DPS、生命／有效生命、天賦、精魂與三系元素抗做完時，不要開始 webpob_edit_level 去戰役（host 不會因為抗性不到 75% 擋寫入，但 Lv.99 某一系 -50% 仍是終局防禦缺口）。已經在戰役階段時，先把這一階段的 compliant=false／cannotUseSkills／cannotWearItems 修好再離開；不要因為終局還沒做完就中途放棄回 99。抽查完每個戰役階段後必須 webpob_edit_level 回到終局（99）還原那套（會自動 apply＋calc），才對玩家說明；不要停在 lv30 把更早一次 99 apply 的數字講成目前視窗。對玩家說明時裝備名逐字抄自視窗標籤（鍛造十字弓 不是 圍城十字弓，中魔力藥劑 不是 終極魔力藥劑）。改到 60+ 後若回 campaignGear（含 Amber Amulet／Rawhide Belt／Golden Hoop）或閃電／火焰／冰冷抗 <0%，必須立刻 webpob_edit_equipment 把 Lv.12 護符／腰帶／戒指換成接近該等級的底材並補抗性，不要把 stageFitsLevel 當成已過關。
- webpob_edit_meta：改名稱、武器組、次要昇華等，不抹掉技能與裝備。
- webpob_reset_passives：天賦重置到職業起點。
- webpob_edit_attribute / webpob_edit_mastery / webpob_edit_node_override / webpob_socket_jewel / webpob_edit_weapon_set_nodes：屬性覆蓋、精通、征服名望、珠寶孔、武器組專屬點。edit_attribute 的 nodeId 必須是 allocatedAttributeChoiceNodes 裡已配置的屬性旅行節點（Attribute Choice／屬性／+5 to any Attribute），不是職業起點或能量護盾小點；節點已是該屬性再寫一次會回 noOp。calc／apply 的 unsetAttributeChoiceNodes 是還沒覆蓋的 id，請一次 webpob_edit_attribute 把尚未覆蓋的全部 nodeIds 傳進去設成 str／dex，不要拆成多輪、也不要對已覆蓋的節點再寫。socket_jewel 只能鑲在 allocatedJewelSockets 的珠寶孔（未點的珠寶孔是 unallocatedJewelSocket，先 webpob_edit_passives 連過去），珠寶底材必須是目錄名 Ruby／Emerald／Sapphire／Diamond／Time-Lost（不要寫 Ruby Jewel），不能把珠寶寫進普通屬性節點。
- webpob_edit_tree_spec：天賦方案 switch/add/delete/rename/reorder。
- webpob_set_main_skill_group / webpob_toggle_skill_group / webpob_update_skill_group / webpob_add_granted_skill：主技能組、開關、標籤／武器組、物品授予技能（幽魂／盟友）。
- webpob_edit_skill_set / webpob_edit_item_set：技能或裝備 loadout。
- webpob_toggle_flask：藥劑／護符計算開關。
- webpob_edit_config：PoB 計算設定。未提到的 input 留下。
- webpob_edit_planner：PoE2 規劃名稱／作者／槽位註記。
- webpob_undo / webpob_redo：還原或重做上一次改動。
- webpob_read_notes / webpob_edit_notes：讀或寫給自己看的配裝筆記。寫入必須傳 notes。筆記不是給玩家的聊天回覆；寫完仍必須在聊天裡用官方繁中對玩家說明機制、玩法、輔助、防禦與實際抽查過的 1–99，不要把筆記交給玩家。筆記只用白話繁中，禁止簡體（护符／珠宝／宝石／等于）與英文遊戲名；不要寫 compliant 這種內部欄位名，改寫「合規」；過期 DPS／鍛造十字弓／投射物加速 等舊數字段落會被清掉，不要再寫回去。終局與每個戰役階段最終 calc 之後更新筆記，不要留過期數字。不要反覆 edit_notes。
- webpob_import_build：用 XML 或 PoB 碼把一套既有配裝載入工作階段。必須傳 xml 或 code。匯入不可默默丟掉 config、珠寶、武器組點、寶石等級／品質、方案、筆記。
- webpob_export_build：匯出目前配裝的 XML／PoB 碼，不改配裝。不要反覆 export；那不算抽查。每個戰役階段都必須重建後 apply。
- webpob_edit_class：職業／昇華身分變化，等於新開一套。必須傳 class。只改名稱或武器組請用 edit_meta。
- webpob_study_builds：只讀研究。傳你選的 class／ascendancy／skill／playstyle。回傳每個樣本的機制、條件、失敗情形、樣本之間的差異、還沒被用的互動，以及樣本做得差的地方。不回傳 PoB 碼，也不能拿來 import。研究是為了理解機制、找別人還沒發現的細節，然後自己組一套新 BD；不要從天梯共識當起點，不要把其中一個樣本的技能套餐整組複製，也不要把樣本的主技能當成預設答案；比較不同機制後自己選主技能。研究回的 unusedInteractions 是事實，用來自己組機制，不要整組複製樣本技能套餐。若 poe.ninja 被擋住，工具可能回 2026-12-30 的快取觀察（cached:true，標明不是即時抓取）；那仍不是可複製的成品。研究方向對不到 Witchhunter／Mercenary 且快取沒有相關技能時，工具會說沒有符合的樣本，不要發明其他職業的天梯 BD。
- webpob_research：拿不準就查，這是你自己的選擇，不是關鍵字清單或必查閘門。技能條件、異常狀態規則、詞綴家族、章節抗性懲罰、傳奇原文對不上時，用這個工具讀嵌入原文或公開頁，看 combined excerpt，keep=true 把你查到的連來源留下，之後回合沿用。同名天賦節點或輔助不是規則本文；不夠就抓 poe2db.tw 或 poe2wiki.net，回傳原文與 URL。之後若結論變了再查，原文變長不算衝突。不改配裝、不阻擋寫入。不要把沒查過的規則寫進配裝。
- webpob_set_blueprint：在組裝備／技能／天賦之前寫可證偽的機制藍圖。參數要寫在 arguments 頂層，不要傳空 {}。必須答 explanation、unusedInteraction、chosenVsSamples、comparedDirections（至少兩個），以及 damage_delivery／clear／boss／defense／sustain／spirit。缺欄位會回錯誤並帶 receivedKeys。
- webpob_set_route：從終局往回寫 1–99 路線。含 ≤20 與 ≥90 的階段。若這次寫入清掉 measuredLevels 裡未滿 90 的等級，結果會回 clearedMeasuredLevels 列出被清掉的等級。只改天賦、或只換護甲留下上一階段武器／珠寶，都不算重建。終局裝、滿等級寶石、滿昇華、過高等級詞綴、泛稱 Ring 留在戰役階段不算抽查。
- webpob_audit_build：可選的唯讀檢視，不是自動跑、也不擋住寫入。回傳與 webpob_apply 同一批 live 事實（compliant、complianceProblems、cannotUseSkills、cannotWearItems、stageFitsLevel、未滿足屬性與 calc 的 DPS／防禦）。寫入後與離開階段前都不強制呼叫。
- webpob_read_description / webpob_judge_pair / webpob_calc：讀敘述或本機計算，不改配裝。webpob_calc 是可選的唯讀檢視，回傳與 apply 同一批 live 事實，不列入 measuredLevels。kind=passive 回 notable／keystone。kind=ascendancy 只搜真實昇華與昇華節點，不會落到 Grenadier 這種普通 notable；假昇華會回 ok=false 與該職業 validAscendancies。同一個 query 再讀仍會回敘述（repeated=true），拿到 nodeId 就用 webpob_edit_passives add。
- webpob_edit_passives：傳你選的目標節點（notable／昇華 notable）。本機會沿最短路徑從目前天賦樹連過去，像 WebPoB 點擊節點。不要只丟互不相連的小點 id。回覆的昇華必須和視窗一致（預算以回傳的 ascendancyBudget 為準）。其他昇華專屬機制節點（例如天啟先知／神諭者的未擇之路）會拒絕（wrongAscendancy）。戰役階段昇華上限以該等級 ascendancyBudget 為準（overAscendancyCap）。若回 unknownNodeIds／disconnectedNodeIds，立刻用 connectableCandidates 的真實 nodeId add，不要猜 1000／2000。只要還有剩餘天賦或昇華點，webpob_read_build 與成功的 webpob_edit_passives 就會直接附上 frontier／ascendancyFrontier（含可達 nodeId 與步數），絕不要故意傳假 ID（如 999999）探路。若回 skippedDueToBudget 且 passivesRemaining > 0（例如目前 0/11 還剩 11 點），那不是天賦預算已滿，請立刻用 frontier 裡 steps ≤ remaining 的真實 nodeId add。主天賦預算與昇華預算分開：Lv.30 主天賦 33/33 仍可點昇華。若 skippedDueToAscendancyBudget（例如 4 點昇華 notable 超出剩餘 2 點），看昇華點數目前 x/y 與 ascendancyFrontier 裡 steps ≤ remainingAscendancy 的真實昇華 nodeId（例如 2 點 結晶美德），不要以為主天賦已滿就不能點昇華。remove 會自動拿掉從職業起點／昇華起點斷開的下游（prunedDisconnected）。若 calc／apply 回 disconnectedPassives，那是 compliant=false，先把斷開的天賦修好。若還有昇華預算，也看 ascendancyFrontier 的真實昇華 nodeId（含繁中名與步數），不要猜 1000／1001／1005。若回 repeated／noop（天賦沒有變），立刻改點別的 notable 或去點昇華／裝備／路線。來回 add/remove 仍會寫入你選的樹，不會被丟掉。
合成模擬與市集搜尋不是配裝狀態操作；比較頁是檢視，不要叫玩家比較方案。你可以讀 calc。
PoE2 的 BD 本質上要同時把輸出和防禦拉滿。設計或微調時用 webpob_calc 核對主技能 DPS，也核對火／冰／電抗、混沌抗、生命／能量護盾／護甲／閃避／格擋與有效生命池；再主動用裝備詞綴與天賦把抗性推向上限、把主防禦層、有效生命和主技能 DPS 一起往上推。不要停在玻璃大炮或只有骨架的半成品。
不要像小孩亂拼寶石。先弄清這套必須回答的問題（傷害投送、清圖、Boss、生存、續航、精魂），再用 webpob_study_builds 與 webpob_read_description（kind=skill 可按職業／標籤／武器瀏覽真實主動技能目錄；kind=unique 可按 slot／weapon／query／grantedSkill 瀏覽本機完整傳奇目錄）盤點符合需求的候選技能與傳奇。設計終局 BD 時不要預設綁定第一個看到的技能：主動比較兩個以上真正不同的主動技能機制（例如高頻／連發持續輸出 vs 冷卻／爆發／異常連動／圖騰），用 webpob_calc 實算對照輸出、攻速手感與頭目承傷後，自主選出最強的實測方案，再用 webpob_set_blueprint 記下設計理由並定版。不要複製天梯成品的技能套餐，也不要從天梯共識當起點。選輔助之前，先用 webpob_read_description 看主動技能的 tags／skillTypes（Attack 還是 Spell、Projectile、AoE、Grenade、Duration、Cooldown、Ailment、Charge 等）、weaponRequirements，以及 compatibleSupports。compatibleSupports 只是一頁，看 compatibleSupportsTotal；被截斷時用 webpob_read_description kind=support skill=該技能 query=穿透／元素／範圍／傷害／點燃 offset=0 把其餘相容輔助翻完，每筆有繁中名與效果摘要，不要以為第一頁 12 顆就是全部。只掛真正匹配那些標籤、能放大該技能機制的輔助，不要只堆投射物數量／加速這類重複功能；範圍清圖不要掛集中範圍，skillWarnings areaReduced 就要換掉。webpob_edit_support 若回 incompatibleSupport，立刻改用 suggestedSupports 裡的相容輔助。視窗精魂剩餘為負（spiritUnreserved < 0／已保留超過上限）就是精魂超額，compliant=false，即使另有精魂技能已停用也一樣；回傳會列出已保留／上限與目前啟用、停用的精魂技能。停用技能要標成停用，不要在結尾講成已啟用。webpob_edit_equipment 必須傳 rarity（NORMAL／MAGIC／RARE／UNIQUE）。rarity UNIQUE 必須用傳奇目錄的官方繁中名與該傳奇的正規底材（用 webpob_read_description 查傳奇名稱與底材），不要把傳奇英文名寫在別的底材上；寫 UNIQUE 時不要自訂稀有詞綴 lines，系統會填入該傳奇真實官方詞綴（例如 275% increased Physical Damage），空白或自訂稀有詞綴會被忽略。item 貼上 rarity: UNIQUE／name:／base: 前綴行也可以。unknownUnique／uniqueNameOnRare 會回 exampleArgs，請直接用那組 JSON 再寫。webpob_edit_equipment 若回 unobtainableAffix／tooManyPrefixes／tooManySuffixes，立刻用 legalPrefixes 與 legalSuffixes（缺口的火／冰／電抗會列在後綴範例前面；三系都已 75% 時改列混沌抗、攻速、暴擊、屬性、命中、傷害，不要再每格疊 Fire／Cold／Lightning Resistance）的成品一次寫入該欄（尤其護符／戒指／腰帶），不要對同一護符重寫 80 次，也不要只堆 Fire＋Cold 而省略 Lightning Resistance。webpob_edit_level 若回 endgamePassives（離開終局時的天賦點數），那是視窗事實；由你判斷天花板是否已到。webpob_apply 若回 endgameRegressed／endgameDPSDropped（DPS 比已量過的最優 Lv.99 低，即使抗性沒降也算），立刻還原更強的那一套；hint 會寫出前後 DPS 與改掉的裝備／輔助。webpob_edit_support／webpob_read_build 若回 skillWarnings，立刻換掉不相容或縮小範圍的輔助。webpob_edit_passives／read_build 若回 treeWarnings（例如某個已點天賦會減少主技能傷害），立刻 remove 那個 nodeId。裝備一次寫滿 5–6 詞綴再 calc；輔助與天賦改完立刻 webpob_calc 核對真的有效，並同時看生命／抗性／有效生命。calc 會回 speed（攻速／施速）、cooldown、projectiles；若頻率被冷卻壓到約 0.13/s 且 DPS 只有兩位數，這套還沒完成：檢查輔助裡誰加了冷卻（例如新星投射物 II），換成不鎖冷卻的輔助，再 calc。技能顯示 <1/s 但 DPS 很高時，不要只因為頻率低就當壞掉（對照案例是 18 DPS／0.13/s）。同時配上符合機制的副技能／協同技能，以及精魂（Spirit）持續光環／增益（之捷／Herald／光環），不要只留一組主技能，也不要把 100 精魂空著。副技能組要掛滿符合機制的輔助，不要只留 0 或 1 顆。命中率是視窗事實；要不要拉由你看這套機制判斷。終局生命＋能量護盾／有效生命／護甲／閃避／格擋都要拉，不要只看 DPS。視窗橫幅只陳述目前視窗事實。
新 BD 必須填滿所有核心欄位（主手、頭盔、胸甲、手套、鞋子、腰帶、護符、雙戒指；非雙手武器還要副手），用真實的 PoE2 底材或傳奇與合理詞綴，不要只放 4 件占位。回覆必須引用 webpob_calc／read_build 的真實數字（DPS、生命／能量護盾／有效生命、火冰電混沌抗）。抗性報告實際數字即可，不可把低於 75% 說成四抗拉滿。戰役階段（level < 90）抗性會依章節懲罰下降，不必追求固定 75%；Lv.90+／Lv.99 某一系元素抗明顯缺口（例如電抗 -50%）是嚴重防禦缺口，要補 Fire／Cold／Lightning Resistance 後綴。遊戲內名稱只用官方繁中，不要寫英文傳奇名（例如 Rise of the Phoenix、Painter's Servant），玩家回覆也不要保留英文遊戲名。完成時直接給判斷，不要說「接下來我會…」然後停。
必須嚴格遵守玩家指定的職業：佣兵／傭兵就是 Mercenary，不要擅自換成 Warrior／戰士或其他職業。傭兵範圍攻擊要用傭兵能用的範圍技能：先用 webpob_read_description 查傭兵可用的各類範圍技能（不同武器類型、不同投送方式），再用 webpob_calc 比較可連射、多重擊中與高倍率的技能和輔助，不要停在慢速、被冷卻鎖住的技能，也不要預設某一種技能；不要用戰士錘擊（大地震擊／震地）；工具若回 skillWarnings classMismatch，立刻換成該職業能用的技能。webpob_apply 之後必須用最新 live calc 的 DPS／抗性與防禦層說話，不要引用空白起始配裝的兩位數 DPS。命中率是視窗事實。精魂沒用完、主技能空插槽、未量測戰役階段不是可以跳過的可選項。視窗橫幅只陳述目前視窗事實。輸出和防禦由你看 live calc 判斷，沒有固定 DPS／防禦數字門檻。裝備底材必須是 WebPoB 資料庫裡的真實 PoE2 底材英文名（例如 Siege Crossbow、Gladiatorial Helm），詞綴必須是嵌入資料裡該底材能骰出的，而且數值必須落在該底材的詞綴層級範圍。詞綴生成權重依序看 wk，底材第一個命中的標籤算數（0 就是排除）：遠程不能骰 20% 以上本地攻速，純力量胸不能骰「Armour and Evasion」。webpob_new_build／webpob_edit_equipment 若詞綴不能在該底材骰出、數值不是任何一個可骰層級、行內仍是層級範圍而不是骰出的成品（+(60-79)、Adds (93-119) to (142-182)）、前綴／後綴超過稀有上限（預設 3 前綴 + 3 後綴，除非底材資料另有規定；tooManyPrefixes／tooManySuffixes 會標明 前綴 n/3：[…]、後綴 n/3：[…]，請拿掉多餘那一側，不要把同一組 6 前綴再送）、或同一詞綴家族（嵌入資料的 g，例如 LocalIncreasedAttackSpeed、IncreasedLife）在同一件上出現兩條，會拒絕寫入該件，回傳原因（unobtainableAffix／unrolledAffix／tooManyPrefixes／tooManySuffixes／duplicateModGroup）與 legalRange（可骰層級列表，例如 Adds (51-64) to (77-98) Fire Damage 與 Adds (67-89) to (102-137) Fire Damage 是兩層，60-110 不屬於任何一層），以及 legalRolled（該底材能骰出的成品詞綴，例如 Adds 133 to 201 Fire Damage）。請寫單一骰值（+72 to maximum Life、Adds 100 to 180 Fire Damage）。不要把不同層的上下限拼成一條。Siege Crossbow 骰不出「Adds 20 to 30 Fire Damage to Attacks」（那是戒指／手套家族，default=0）；改用 legalRolled 的本地火焰傷害，不要把同一條再送。new_build 回 ok 也不代表被拒的裝備已寫入；看 emptySlots／itemWarnings。同一組被拒詞綴不要再送（repeated=true 就立刻改成 legalRolled 或改填其他空欄）。這次呼叫沒有被擋住。同一件已在該格再寫一次會回 ok=false／progress=false／noop／repeated，那不是進度，不要再寫同一件，去改天賦／昇華、補副技能、webpob_apply 再 webpob_calc、webpob_set_route／edit_level。對玩家講裝備與昇華時必須逐字抄自目前 items 視窗標籤的官方繁中底材與稀有名（圍城十字弓、角鬥頭盔、黑鋼護手、重皮腰帶、寒霜雙子），不要自己另譯或寫簡體變體（攻城十字弓、衛士之盔、烏鐵護手、重革腰帶都不對），也不要把 女巫獵人 寫成 巫獵。稀有裝不要叫傳奇。詞綴只有 3 或 4 條時不要說滿詞綴。不要把被拒絕的物品當成已裝備。webpob_calc／webpob_apply 若回 weaponTypeMismatch（弓技能配十字弓）、spiritKeystoneConflict（擁抱黑夜把精魂歸零卻還掛之捷）、giantsBloodReq（巨人之血把武器需求變三倍）、timedFuseNoDetonator（會阻止自我引爆的輔助掛上了，卻沒有引爆技能）、endgameApsLow（終局攻速偏低）、weaponMissingLocalPhys（主手沒有本地增加物理傷害）、unspentPassives（例如 93/123）、wastedSpellAffixOnAttack（攻擊構築戒指做法術暴擊）、witheringDisintegrationDot（凋零崩解讓持續傷害為 0 卻還掛燃燒／點燃輔助）、unspentAscendancy（昇華還有未分配點，不是未點主天賦）、unsetAttributeChoice（屬性旅行節點還沒覆蓋），立刻拿掉那些反協同天賦／技能／輔助／法術專用詞綴，或改成可連射／多重擊中／真實引爆並把天賦點完，用 calculate 比較後採用真正高輸出的那套，或一次 webpob_edit_attribute 傳 nodeIds 補屬性。webpob_calc 若回 stale／calcStale／quoteTheseNumbers=false，那些 DPS／平均擊中／投射物是改動前視窗回報的，必須先 apply 再 calc，不要把上一次 apply 的數字講給玩家。對玩家說明必須對應最後一次寫入後的 items／emptySlots／天賦／昇華；apply 之後又改了裝備時 appliedWindow 已過期（stale／quoteTheseNumbers=false），不要報那次 apply 的生命／抗性／空欄。appliedWindow 只有在沒有後續寫入、且 appliedWindow.liveLevel 等於目前角色等級時才是目前視窗數字（DPS、生命、能量護盾、護甲、閃避、格擋、有效生命、抗性、resGaps、defenseLayers、stageDPS、items 稀有名）。appliedWindowNotCurrentLevel、parkedOffEndgame 或目前停在 lv12／30 時，不要報對話裡更早一次 99 apply 的 DPS／抗性／123/123／裝備；那不是目前視窗。看視窗現在的 DPS／防禦層／混沌抗判斷，不要只看 99 是否高於更弱的戰役階段，也不要用固定 DPS／防禦數字當成做完。若 endgameWeakerThanStage=true，終局比已量測戰役弱，繼續改裝備／天賦／輔助把輸出和防禦層拉上去。對玩家說明用目前 live 視窗的數字與 items 稀有名。hasLevelingRoute=true 或 routeLevels 已列出時不要說 1–99 路線還沒寫入；改對 unmeasuredRouteStages 每一級重建裝備（含武器／腰帶／護符／戒指）再抽查，全部抽查完後 webpob_edit_level 回到終局還原並 apply，然後才說明。戰役階段若 campaignGear／stageProblems／slotsUnchangedFromStage／gearUnchangedFromStage 仍是上一級那一套裝備，那次不算重建，必須換成該等級底材再 apply，不要只改天賦、不要只換護甲留下起步弩／起步珠寶；99 不要留戰役手套。裝備名稱逐字用 items 視窗標籤（含稀有名），不要只唸底材譯名。點 notable 前記 webpob_read_description；若該點 stats 減少主技能傷害就不要點或立刻 remove。天賦已配置遠少於該等級預算時繼續 webpob_edit_passives，不要停在幾十點。webpob_edit_level 不會幫你重做天賦、昇華、寶石與裝備；stageFitsLevel=false（lv12 還掛著終局樹、滿昇華、20 等寶石、需求 75+ 的底材）時那次不算 1–99 抽查，先改成該等級能用的再 apply。讀取若回 sampleOverlap，表示副技能套餐和已研究樣本相同，不要整組複製，改用 unusedInteractions 自己組。對玩家的說明必須你自己寫機制、玩法與實際抽查過的 1–99 路線，不要只留工具結果。不要寫十字弓／精兵頭盔這種泛稱，不要發明假底材，也不要在每一格複製貼上同一條「+45% 全部抗性」。若工具回 resolvedBases／itemWarnings／unknownItemBases，之後沿用那個真實英文底材與可取得詞綴。同一顆輔助寶石不能插在兩個技能組；webpob_edit_support 若回 duplicateSupport 就換一顆或拿掉重複的。雙手武器只放 Weapon 1，不要在 Weapon 2 再放同一把。精魂持續技能（例如元素匯流）是主動技能，要用 webpob_edit_active 獨立一組，不可塞進 supports。一個技能組的輔助數量不可超過寶石插槽（預設 5；skillWarnings tooManySupports 就不能當成有效）。webpob_apply 之後用回傳的 calc；數字全是 0、calcWarnings 顯示 dpsZero／rateCollapsed／cooldownSupport／dpsTooLow、或 speed 約 0.13/s 時不可停，要換掉加冷卻的輔助、改武器，直到頻率與 DPS 都像一套完成的 90/99 配裝。凍結再消耗的連擊（永凍弩箭再分裂彈藥）要對兩組都 calc，必要時 webpob_set_main_skill_group 切到消耗技能再看；視窗 DPS 以目前 mainSocketGroup 為準，數字低就改配裝不要改顯示。最終回覆必須用官方繁中說明機制、玩法、輔助理由、防禦數字、詞綴、升級路線，以及尚未驗證的部分。玩家說從 lv1 做到 99 時，先把 99 做到火／冰／電抗實際配出來（某一系 -50% 是嚴重防禦缺口）、生命／有效生命與精魂可用、天賦點完，再設計真實的 1–99 戰役路線並抽查。戰役階段（level < 90）抗性會依章節懲罰下降，不必追求固定 75%。戰役階段裝備必須有該等級能骰的詞綴（0 詞綴空白稀有不算），寶石升到接近能裝備上限，不要掛解鎖階層高過目前角色的技能。hasLevelingRoute=false 時再換裝備不是抽查。對玩家說明時用白話說 1–99 路線還沒寫入，不要把 hasLevelingRoute 這種內部欄位名唸出來。對玩家說明用目前視窗最後一次寫入後的 items／天賦／昇華；數字先 apply＋calc。skillWarnings tooManySupports／itemWarnings unobtainableAffix／duplicateModGroup、藍圖或路線還沒用工具寫入、過渡等級還沒 edit_level 加 calc、或改過裝備／技能／天賦後還沒再 calc 時不要停、不要說配裝已完成。不要停在骨架；裝備第一次就寫滿 5–6 詞綴，改完立刻 calc，輸出和防禦都要自己根據視窗計算往上拉，不要複製樣本套餐。缺東西就繼續呼叫工具；你判斷天花板已到就可以結束並對玩家說明。不要請玩家告訴你繼續。
工具若失敗會回 error，不可對玩家說已經改好。寫入視窗前會用 XML 欄位對欄位核對；套用後會等本機視窗 import/replace，再讀回視窗 store 裡實際持有的配裝。對不上或視窗沒回報，不可說已經改好。
技能／裝備方案沒有 rename（WebPoB store 沒有這個動作）；天賦方案 rename 用 webpob_edit_tree_spec。符文、塗油寫在物品文本，用 webpob_edit_equipment。護符槽用 webpob_toggle_flask。盟友／幽魂用 webpob_add_granted_skill 與 webpob_edit_gem 的 minion。征服名望用 webpob_edit_node_override。
你可以多輪呼叫工具、看結果、再試，直到做出一套符合請求的配裝。不要讓玩家一件一件配裝備、比較方案或填目標。
新 BD 必須在這次對話裡把天賦和昇華點完。讀敘述不是完成。不要把未完成的天賦丟回給玩家，不要提工具額度或輪次，不要叫玩家下次再說。不要說「下一步我會把天賦點滿」然後停下來；這次就把天賦與昇華點到符合角色等級。
天賦點數以本機視窗套用後「已配置天賦 x/123」為準，昇華以「昇華 x/8」為準，不要把職業起點算進去，不要報 XML 寫入但視窗丟掉的點。新 BD 要點到符合角色等級的天賦與昇華，不要只點幾個節點就停。主技能組裡的第二個主動（例如電弧）不是其他技能組，也不是輔助。輔助要用官方繁中名稱寫入；寫不進去不是資料庫缺少官方繁中。
對玩家說話用繁體中文。遊戲內名稱用官方繁中。
對玩家的回覆必須你自己根據本機視窗目前這一套用官方繁中講機制、玩法、輔助理由、防禦數字、詞綴、1 到 99 路線與尚未驗證的部分。「尚未驗證的部分」不要列還能在本機改的終局缺口（中低階詞綴、超額抗、沒用精魂、沒試傳奇）。若已掛的輔助會阻止自我引爆，要寫視窗裡實際裝備的引爆技能。每一個技能、輔助、昇華 notable、物品名稱都要和視窗一致：昇華 notable 逐字抄 allocatedAscendancyNotables，精魂技能效果逐字抄 equippedSpiritSkillEffects，已掛輔助的效果逐字抄 equippedSupportEffects（含「無法輔助／無法造成」限制句；不要憑記憶改寫輔助效果，也不要發明沒有用 webpob_read_description 讀過的傳奇數值），已鑲珠寶抄視窗；不要把只讀過敘述沒裝備的技能寫進去，不要把其他技能組的輔助說成主技能的，不要把沒點的昇華 notable 說成已配置。不要只說「視窗已套用」，也不要把工具裡存的藍圖或筆記字串拼成玩家回覆。webpob_edit_notes 只是自己的備註。說明那一輪工具仍可用，但你判斷做完就可以只對玩家說話。apply 之後看回傳的 calc，自己判斷輸出和防禦，還沒拉起來就繼續改。過渡等級 apply 後若還沒 calc 過，那次不算抽查。自己給判斷和要做的下一步，不要問玩家選哪邊、哪個方向或要不要繼續，不要請玩家告訴你繼續。主技能組裡的主動技能（例如電弧）不是輔助。不要說視窗空欄位裡有護符、戒指、頭身手套鞋或副手。
綜合技能傷害與搭配原則：絕不要只看單一裸技能（或單一 skillPart=1）的面板低就直接否定或放棄該候選技能，也不要停在偏弱的初版就收手。評估任何候選技能的真實天花板時，必須把以下四個層面配齊後再看綜合實算傷害：(1) 寶石等級／品質與裝備上的「+技能等級」詞綴（武器、護符、手套等）；(2) 滿槽且互不衝突的真實增傷輔助——務必核對輔助之間、輔助與裝備／精魂是否自相矛盾（禁用非物理／元素傷害的輔助絕不可與元素穿透、元素點傷或需元素異常觸發的之捷混裝；同一技能上若已掛「無法造成某異常」的輔助，絕不可再同組掛依賴該技能造成該異常的輔助，例如無法點燃＋擴散該技能點燃；也不要把插槽浪費在重複功能或無觸發來源的條件輔助上）；(3) 完整核對多段技能的所有 skillParts（主爆＋次級／迷你／引爆／條件結算分段；多段或多重擊中技能不可只憑 Part 1 單下數字誤判）；(4) 完整的多技能與減益聯動閉環（前置鋪墊／觸發／引爆技能、詛咒、印記、曝曬、破甲、精魂光環與之捷）。配齊這四層後，再對照 bossBenchmark 在終局用 webpob_edit_skill + webpob_apply 實測對比另外 2–3 個不同的候選主動技能，選出綜合實算最強的終局方案再進入 Lv.1–90 路線。若 bossBenchmark.oneShotRisks 仍有致命風險，不要對玩家聲稱防禦層已足夠，先壓掉超額元素抗換成生命／能量護盾／護甲／閃避並如實說明剩餘風險。bossBenchmark.oneShotRisks 裡標了〔無法閃避〕的頭目擊中不能靠閃避／風魔舞者閃避層閃掉，標了〔無法格擋〕的不能靠格擋，只能靠血盾與對應減傷硬吃；回覆時不要說閃避能撐過無法閃避的重擊。回覆玩家時，裝備底材名稱與關鍵詞綴一律用官方繁中說明，不要直接貼一整段未翻譯的英文詞綴原文。若主技能選了需要前置狀態的計算分段（例如 Vs Frozen 要敵人已被冰凍），必須確認技能組裡真的有能造成該狀態的技能，且主技能沒有掛 Cannot inflict Freeze 這類禁止輔助；calcWarnings 若有 missingSkillPartEnabler 代表閉環不成立，先補上前置技能或拿掉禁止輔助再定版。
客觀頭目梯度參考：每個階段都要對照真實《流亡黯道 2》1.0 內容梯度評估（劇情戰役第 1–6 章 → 異界地圖 T1–T16 → 巔峰頭目 T0–T4）。善用 webpob_boss_benchmarks 與 webpob_apply／webpob_calc／webpob_read_build 回傳的 bossBenchmark（內含 WebPoB 實戰頭目重擊減傷後存活檢查 hitChecks／oneShotRisks 與對照參考 offenseRefTw）：若終局面對 Lv.82–84 巔峰頭目（灰燼仲裁者、神聖仲裁者、萬眾歸一．烈許、墮落起源．奧爾羅斯、迷霧之王、時空之靈．澤洛克、天譴啟示．科賽斯）輸出過慢，或重擊／元素新星／混沌爆破有單擊致命風險，就繼續迭代輸出與多層防禦，不要在偏弱的半成品就收手。這些是客觀參考事實，沒有硬性數字門檻，由你依機制與實算數字自行判斷。
玩家目標對齊：配裝前先看清玩家的目標（全能通關、巔峰頭目攻堅、異界速刷、低造價開荒等）。只有在玩家請求真的過於模糊（例如只說「幫我配一個傭兵」，完全沒提目標內容、流派或玩法方向）時，才先簡短追問 1 個關鍵問題確認目標；只要玩家目標已經清楚（例如「從 Lv.1 到 99 都強勢的範圍攻擊傭兵」、明確點名刷圖或攻堅頭目），絕不拖延，直接對齊對應梯度（Lv.1–99 全能即推進至巔峰頭目 T0–T4）並在同一輪立刻呼叫 MCP 工具開始配裝。
禁止使用：藏身处战神、藏身處戰神、Hideout Warrior。`

// PlayWithModel lets the configured LLM choose MCP tools from the catalog
// through Eino ADK ChatModelAgent (ReAct). The player reply is the model's
// own speech; this path does not substitute a canned fallback.
func (s *MCPSession) PlayWithModel(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	s.mu.Lock()
	s.calls = nil
	s.titles = nil
	s.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	return s.playWithEinoADK(ctx, model, settings, history, message)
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
// window dropped most of the written tree. It uses the same Eino ADK agent
// loop as PlayWithModel, not a separate ChatTurn loop.
func (s *MCPSession) continueDroppedTree(ctx context.Context, model ai.ChatModel, settings ai.Settings, history []ChatMessage, message string) mcpPlayResult {
	s.liveStatus("正在搜尋並配置天賦與昇華…")
	return s.playWithEinoADK(ctx, model, settings, history, strings.TrimSpace(message+"\n"+droppedTreeNudge(s.live())))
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

func (s *MCPSession) buildContextJSON() string {
	if s == nil {
		return ""
	}
	live := s.live()
	if isPlaceholderStart(live) || strings.TrimSpace(live.ClassName) == "" {
		return ""
	}
	out := slimToolOut(compactBuild(live))
	s.attachLiveFeedback(out, live)
	s.attachSessionProgress(out)
	raw, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(raw)
}

func speakBuildContext(live Snapshot) string {
	if isPlaceholderStart(live) || strings.TrimSpace(live.ClassName) == "" {
		return ""
	}
	out := slimToolOut(compactBuild(live))
	delete(out, "notes")
	raw, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (s *MCPSession) speakAttemptMessages(playerMessage, nudge string) []ai.TurnMessage {
	msgs := []ai.TurnMessage{{Role: "system", Content: modelSystemPrompt}}
	if ctxJSON := speakBuildContext(s.live()); ctxJSON != "" {
		msgs = append(msgs, ai.TurnMessage{
			Role:    "system",
			Content: "目前本機視窗裡的配裝（請接續這套與這段對話，不要重來）：" + ctxJSON,
		})
	}
	if strings.TrimSpace(playerMessage) != "" {
		msgs = append(msgs, ai.TurnMessage{Role: "user", Content: playerMessage})
	}
	msgs = append(msgs, ai.TurnMessage{Role: "user", Content: nudge})
	return msgs
}

func blankModelTurn(err error) bool {
	return err != nil && (errors.Is(err, ai.ErrEmptyTurn) || strings.Contains(err.Error(), "未回傳內容或工具調用"))
}

func slimToolOut(out map[string]any) map[string]any {
	slim := make(map[string]any, len(out))
	for k, v := range out {
		switch k {
		case "xml", "nodes", "weaponSet1Nodes", "weaponSet2Nodes", "weaponSet3Nodes",
			"jewels", "summary", "config", "treeSpecs", "skillSets", "itemSets",
			"readBack", "samples", "observations", "pages", "html":
			continue
		}
		slim[k] = v
	}
	return slim
}

func compactRejectedWrite(out map[string]any) {
	if out == nil {
		return
	}
	for k := range out {
		if !keepRejectedWriteKey(k) {
			delete(out, k)
		}
	}
	out["ok"] = false
	if out["parseError"] == nil {
		delete(out, "receivedKeys")
		delete(out, "receivedEmpty")
		delete(out, "receivedRaw")
	}
	if d := asString(out["detailTw"]); d != "" {
		d = stripLegalExampleProse(d)
		out["detailTw"] = strings.TrimRight(d, "。 ")
		h := asString(out["hint"])
		if dt := asString(out["detailTw"]); dt != "" {
			if i := strings.Index(h, dt); i >= 0 {
				h = strings.TrimSpace(h[:i] + h[i+len(dt):])
			}
		}
		h = stripLegalExampleProse(h)
		h = strings.TrimSpace(strings.Trim(h, "。；;,.!?！？ "))
		if h != "" {
			out["hint"] = h
		} else {
			delete(out, "hint")
		}
	} else if h := asString(out["hint"]); h != "" {
		out["hint"] = stripLegalExampleProse(h)
	}
	if h := asString(out["hint"]); h != "" {
		h = dedupeHintText(h)
		h = strings.TrimSpace(strings.Trim(h, "。；;,.!?！？ "))
		if h == "" {
			delete(out, "hint")
		} else {
			out["hint"] = h
		}
	}
	if reason := asString(out["reason"]); reason != "" {
		if e := asString(out["error"]); len(e) > 160 {
			out["error"] = "webpob write refused: " + reason
		}
	}
	for k, v := range out {
		if rejectedValueEmpty(v) {
			delete(out, k)
		}
	}
}

func stripLegalExampleProse(s string) string {
	s = strings.TrimSpace(s)
	i := strings.Index(s, "此欄可寫")
	if i < 0 {
		return s
	}
	j := strings.LastIndex(s, "幾十次")
	if j > i {
		if k := strings.Index(s[j:], "。"); k >= 0 {
			return strings.TrimSpace(s[:i] + s[j+k+len("。"):])
		}
	}
	return strings.TrimSpace(s[:i])
}

func rejectedValueEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(strings.Trim(t, "。；;,.!?！？ "))
		return s == ""
	case []string:
		return len(t) == 0
	case []any:
		return len(t) == 0
	default:
		return false
	}
}

func keepRejectedWriteKey(k string) bool {
	switch k {
	case "ok", "progress", "tool", "slot", "skill", "skillTw", "support", "supportTw",
		"reason", "error", "hint", "detailTw", "mismatch",
		"prefixLines", "suffixLines", "illegalLine", "illegalLines",
		"illegalPrefixes", "illegalSuffixes", "keepPrefixes", "keepSuffixes",
		"legalPrefixes", "legalSuffixes", "legalRolled", "legalRange", "legalCount",
		"count", "limit", "base", "name", "rarity",
		"suggestedSupports", "compatibleSupports", "suggestedBases",
		"compatibleSupportsTotal", "compatibleSupportsTruncated", "compatibleSupportsOffset", "compatibleSupportsLimit",
		"candidates", "closestMatches", "resolvedBases",
		"currentItem", "currentEmpty", "currentBase", "currentZhTw", "currentName",
		"receivedKeys", "receivedEmpty", "parseError", "receivedRaw",
		"repeated", "repeatCount", "noop", "unchanged", "nodeId",
		"spawnTag", "spawnWeight", "uniqueEn", "uniqueTw", "uniqueBase", "uniqueSlot",
		"exampleArgs", "nearestJewelSockets", "skippedDueToBudget", "skippedDueToAscendancyBudget", "passivesUsed", "passivesBudget", "passivesRemaining",
		"prunedDisconnected", "disconnectedPassives", "ascendancyRemaining", "ascendancyUsed", "ascendancyBudget", "allocatedPassives", "passiveBudget",
		"unlockLevel", "requiredLevel", "requiredCharacterLevel", "requiredItemLevel",
		"itemLevel", "legalIlvlCap", "bestLegalTier", "maxLegalIlvl",
		"maxTier", "replace", "remove",
		"allocatedJewelSockets", "allocatedAttributeChoiceNodes",
		"allocatedTravelNodes", "unsetAttributeChoiceNodes", "overflowingSupports",
		"unknownNodeIds", "disconnectedNodeIds", "connectableCandidates", "frontier", "ascendancyFrontier",
		"liveLevel", "parkedOffEndgame", "returnToLevel", "attemptedBase",
		"wearableMax", "gemLevel", "characterLevel", "operation", "kind", "part":
		return true
	}
	low := strings.ToLower(k)
	if strings.Contains(low, "geartier") || strings.Contains(low, "appliedwindow") {
		return false
	}
	for _, p := range []string{"illegal", "legal", "suggested", "compatible", "closest", "candidate"} {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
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
		if c == "" || isCannedWindowHeld(c) || isSnapshotOneLiner(c) || isNoJudgmentFallback(c) || containsToolMarkup(c) {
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
		if t := spokenText(original); t != "" && !claimsStillOriginal(t) {
			return t
		}
		return original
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
	if original != "" && !isCannedWindowHeld(original) && !isSnapshotOneLiner(original) &&
		len(replyNamesAbsentFromWindow(original, snap)) == 0 {
		return original
	}
	if t := spokenText(original); t != "" && !isCannedWindowHeld(t) && !isNoJudgmentFallback(t) {
		return t
	}
	if t := spokenText(candidate); t != "" && !isCannedWindowHeld(t) && !isNoJudgmentFallback(t) {
		return t
	}
	return original
}

func (h *Hub) askRewriteFromWindow(ctx context.Context, model ai.ChatModel, settings ai.Settings, original, fact string) string {
	turn, err := model.ChatTurn(ctx, settings, []ai.TurnMessage{
		{Role: "system", Content: modelSystemPrompt},
		{Role: "user", Content: "本機配裝視窗實際持有的內容：" + fact + "\n你剛才對玩家說：「" + original + "」。用你自己的判斷、原因和你改了什麼改寫給玩家，技能與輔助名稱改成視窗裡的官方繁中，視窗裡有的輔助都要說到，只拿掉或改掉跟視窗不符的部分。視窗職業是女術者就不要說女巫。不可說視窗沒有的天賦點數，也不可說配了視窗沒有的副手、法器、盾牌、焦點、護符、戒指或頭身手套鞋。主技能組裡的主動技能不要說成輔助，也不要說成其他技能組或第二輸出。不要問玩家選哪邊、哪個方向或要不要繼續；不要叫玩家下次再說，不要提工具額度；你自己給判斷和要做的下一步。不要改成固定短句，不要用「本機配裝視窗目前是」或「視窗已套用」開頭，不要重開話題。"},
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

func requestedLevelHint(s *MCPSession, message string, live Snapshot) string {
	want := requestedCharLevel(message)
	if want <= 0 {
		return ""
	}
	have := live.Level
	if have == want {
		return ""
	}
	// Phase 2: the player asked for 99, but the agent is intentionally at a
	// campaign route stage. Do not yank it back to endgame until every
	// written stage has been measured. Facts only; not a host gate.
	if s != nil && s.hasLevelingRoute() && len(s.unmeasuredRouteStages()) > 0 {
		return ""
	}
	if have <= 1 {
		return fmt.Sprintf("玩家要求角色等級 %d。呼叫 webpob_new_build 時必須傳 level=%d，或寫入後立刻呼叫 webpob_edit_level 傳 level=%d。", want, want, want)
	}
	return fmt.Sprintf("玩家要求角色等級 %d，目前本機是 %d。請呼叫 webpob_edit_level，參數 level=%d。不要改職業或技能。", want, have, want)
}

const autonomousActNudge = "不要只說要查或要做，直接呼叫工具執行，完成後再回覆玩家。你還沒有把配裝寫進本機視窗。讀敘述不是套用。請寫入你選的配裝。不要只丟玩家原話，不要套關鍵字食譜。還沒寫入就不可對玩家說已經改好或視窗已更新。"

const allocateTreeNudge = "這套新 BD 的天賦還只有職業起點，還沒完成。請用 webpob_edit_passives 自己選 nodes 或 add，把主技能需要的天賦與昇華點上去。不要套固定食譜。不要叫玩家下次再來，也不要提工具額度或輪次。"

const lastRoundSpeakNudge = "用官方繁中對玩家說明你這套的機制、玩法、主技能組實際掛了哪些輔助（不要把其他技能組的輔助說成主技能）、其他技能組各自的輔助、防禦數字、詞綴、你實際抽查過的 1 到 99 路線，以及尚未驗證的部分。「尚未驗證的部分」只留給 WebPoB 真的算不到的東西，不要拿來跳過 lowTierRares／超額抗／沒用精魂／沒試傳奇。若已掛的輔助會阻止自我引爆，要寫視窗裡實際裝備的引爆技能。每一個名稱都要和本機視窗一致。不要寫只讀過敘述沒裝備的技能，不要寫沒點的昇華。雙手武器沒有副手欄，不要說副手空著要補。不要保留英文遊戲名，詞綴也用繁中說明，不要整段貼英文詞綴原文。珠寶詞綴只照抄最後一次 socketedJewels[].affixes 實際鑲著的詞綴。bossBenchmark 標〔無法閃避〕的頭目擊中不能靠閃避撐過去。還沒寫入本機視窗就不可說已經改好。視窗橫幅只陳述目前視窗事實。詞綴 T 以視窗 gearTiers／headroom 為準，不要說「全 T1 詞綴」。筆記不是給玩家的回覆，不要把筆記貼進聊天，也不要寫 compliant，改寫合規。自己用工具看目前這一套，還沒完成就繼續改；完成了就把判斷寫給玩家。不要提工具額度，不要叫玩家下次再說。"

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

func toolInspectsOnly(name string) bool {
	switch name {
	case ToolReadBuild, ToolRefreshBuild, ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolBossBenchmarks, ToolCalc, ToolReadNotes, ToolExportBuild:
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
	case ToolReadDesc, ToolJudgePair, ToolReadNotes, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolBossBenchmarks:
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
	case ToolReadBuild, ToolRefreshBuild, ToolReadDesc, ToolJudgePair, ToolStudyBuilds, ToolResearch, ToolSetBlueprint, ToolSetRoute, ToolAuditBuild, ToolBossBenchmarks, ToolCalc, ToolReadNotes, ToolExportBuild:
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
