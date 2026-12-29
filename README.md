# PoE2 市集繁中漢化與查價工具（poe2-trade-zh）

《流亡黯道 2》（Path of Exile 2）國際服交易市集的繁體中文漢化擴充，以及 Windows 桌面裝備查價懸浮窗。兩者可搭配使用：擴充負責把市集頁面顯示成繁中，並替桌面查價器轉發市集查詢。

| 目錄 | 內容 | 版本 |
| --- | --- | --- |
| [`extension/`](extension/) | PoE2 國際服市集繁中漢化與橋接瀏覽器擴充（Chrome / Edge，Manifest V3） | v1.3.0 |
| [`desktop/`](desktop/) | 流亡估價師 — PoE2 智能查價、通貨套利與交易所級 K 線終端 Windows 桌面懸浮窗 | v3.4.6 |

## extension/ — 市集繁中漢化與橋接擴充 v1.3.0

- 將 <https://www.pathofexile.com/trade2/> 的介面、物品卡片、詞綴與篩選器顯示為台服官方繁體中文，支援「官方繁中／中英對照／原文」顯示模式。
- 搜尋框可輸入簡體，自動轉成繁體再篩選；物品的 `name` / `type` 送出時保持英文，翻譯只影響顯示。
- 市集頁右下角提供「📋 裝備查價 (Ctrl+V)」：在遊戲中複製裝備文字後貼上即可解析並查價。
- 橋接腳本（`content_bridge.js` / `background.js`）讓桌面查價器透過瀏覽器頁面查詢國際服市集，減少 Cloudflare 驗證造成的查詢失敗。
- 可從 `pathofexile.tw` 的 trade2 data API 線上更新台服詞庫。
- v1.3.0：搜尋預設可儲存、還原、匯入與匯出，並附 5 個內建範本；支援玩家俗稱與簡寫搜尋；結果頁零額外請求標出疑似 1E 釣魚單，並顯示總抗與滿品質潛力角標；附簡體中文語系（`_locales/zh_CN`）。

### 安裝（載入未封裝擴充）

1. 下載或 clone 本倉庫。
2. 在 Chrome 開啟 `chrome://extensions`，或在 Edge 開啟 `edge://extensions`。
3. 開啟「開發人員模式」。
4. 點「載入未封裝項目」，選擇本倉庫的 `extension/` 資料夾。
5. 打開國際服交易市集並重新整理頁面。

更多說明見 [`extension/README.txt`](extension/README.txt)。

## desktop/ — 流亡估價師 v3.4.6

純 Go（`CGO_ENABLED=0`）+ Windows 內建 WebView2 的單檔 Windows x64 程式。

- 配裝聊天：配裝是在和專業的流亡黯道 2 BD 研究大師聊天裡完成的。設定裡要有 AI，模型才會用 MCP 工具讀敘述與計算後用自己的判斷回你。沒有配置 AI 時會告訴你：這個功能需要 AI 支援。請先在設定中配置 AI。說「我想做一套炸裂的bd」就新開一套；說「天賦加點有點不對」就只改天賦（指哪打哪）。不用自己一件一件配裝備。
- v3.4.6：本機配裝視窗橫幅與 GET /api/webpob/pending 使用玩家在聊天裡看到的最終回覆，技能與輔助名稱改成官方繁中後才寫入橫幅。沒有配置 AI 時仍只回：這個功能需要 AI 支援。請先在設定中配置 AI。
- v3.4.5：配裝聊天回覆保留模型自己的判斷、原因和改了什麼；只有跟本機視窗不符時才改寫，不再用固定短句取代。視窗主技能上的輔助（含細思施法）都要說到。沒有配置 AI 時仍只回：這個功能需要 AI 支援。請先在設定中配置 AI。
- v3.4.4：本機配裝視窗成功套用後，聊天回覆與 API 欄位以視窗實際持有的配裝為準（含玩家指定的角色等級）；讀回不完全一樣時不再說「還是原本那一套」。寫入後沒有口頭判斷時會再請模型說一次。沒有配置 AI 時仍只回：這個功能需要 AI 支援。請先在設定中配置 AI。
- v3.4.3：配裝聊天把工具參數依 OpenAI 相容格式編碼成 JSON 字串（空參數為 "{}"），DeepSeek、OpenAI、Grok、Gemini、OpenRouter、本機 Ollama 與自訂中轉回傳工具結果時不再因 arguments 類型錯誤回 HTTP 422。
- v3.4.2：來信決策會自動尋找遊戲安裝目錄 logs\Client.txt，包括不在文件資料夾、也不在 C 槽的安裝位置。設定裡已填且仍存在的路徑優先。
- v3.4.1：浮窗標題「流亡估價師」在 640 像素寬度維持一行；本機配裝視窗不再停在開機轉圈，因為內嵌腳本不再重複宣告 CU。
- v3.4.0：可開啟獨立「本機配裝視窗」，在本機執行 WebPoB（不是 https://webpob.pages.dev）。Agent 依配裝目標逐步寫入職業、昇華、天賦、技能、輔助與裝備，並細讀技能／道具／天賦／昇華／符文等敘述推演是否互動（兩邊對不上時會找中間效果銜接）；另有固定示範腳本可驗證視窗更新路徑。本程式不是 WebPoB 官方產品。
- v3.3.1：碑牌「加入批次／清空批次」與求購盯價刪除補上 `Content-Type: application/json`，通過 CSRF 媒體類型檢查；伺服器若回傳非 JSON，介面改顯示繁中說明而非原始解析錯誤。
- 遊戲中滑鼠指向裝備按熱鍵（預設 `Ctrl+3`），自動複製裝備並在滑鼠旁彈出查價浮窗；支援繁中／簡中／英文裝備文字。
- 顯示最低價、中位數、去極值均價與價格分布，並偵測底部壓價釣魚單。
- v3.1.1：將「⚖️ 通貨套利」升級為交易所級 K 線終端（100% 純本地零 CDN 依賴）：內建高解析度 Canvas K 線圖（支援 24H 小時級成交區間與 7D 日線、MA 均線、底部成交量柱、現價虛線與右側最新價標籤）、互動式十字準星與即時 OHLCV HUD、滾輪縮放與拖曳平移、一鍵切換「對崇高／對混沌／對神聖」交易對與「綠漲紅跌／紅漲綠跌」配色；可在「🔥 套利榜」與「📈 24H 雷達」任一物品直接點「📊 K線」開啟分析。
- v3.0.0：全新加入「⚖️ 通貨套利（艾瓦即時價差與整數比助手）」獨立面板（純外部、零讀記憶體、零額外市集請求）：「🔥 套利榜」基於 GGG 官方交易所小時級歷史與 poe2scout 快照自動篩選崇高→混沌／崇高→神聖／混沌→神聖高流動性穩定路線，提供成交比率區間與每千金幣收益；「🧮 艾瓦計算器」自動求解最簡整數比與金幣消耗；「📈 24H 雷達」偵測 24 小時暴漲通貨／預兆／精髓並支援一鍵「查暴漲原因」連動異動溯源；「📒 倒貨帳本」純本地記錄成交與今日淨賺。
- v2.9.0：明確標出「已剔除 N 筆疑似釣魚低價單」，並在同款列表以淡黃標記；本地估算武器／防具打滿 20% 品質與符文後的潛力；依品質、空符文槽與詞綴空位給出做裝加工建議，並可由 AI Agent 綜合判斷是否值得繼續加工。全程不額外增加市集請求。
- ✨ AI 判定最佳掛價，支援 DeepSeek、OpenAI、Grok (xAI)、Gemini、通義千問、智譜 GLM、OpenRouter、本地 Ollama 與自訂 OpenAI 相容接口。
- 🤖 AI Agent 自主查價：可比掛單不足時自動放寬非核心詞綴、改查全線上或含離線，最多 4 輪，並列出查價軌跡；查不到可比樣本時不憑空報價。
- 🔥 流派異動溯源（`research_meta_spike`）：當裝備出現 24h 新單暴漲或異常高價時，按需併發查證 poe2scout／poe.ninja 7 日漲幅與 B 站／踩蘑菇／Bing RSS（外網 YouTube 自動讀取 Windows 系統代理並靜默降級），呈現漲價原因、趁熱快出／剛需可掛耐心價建議與來源連結。
- 🔍 實時高低價逆向歸因（`compare_tiers`）與週期性賽季市場經驗包、賣貨實戰回饋學習閉環。
- 🗑️ 垃圾裝判定：AI 判斷裝備為垃圾裝或底價不到 1 崇高石的過渡裝時，提示「建議直接丟商店／分解」。
- 查詢降級重試：市集回 `Invalid query` 時自動放寬條件重試，HTTP 400 的請求與回應會寫入 `debug.log`。

API Key 只保存在本機 `%LOCALAPPDATA%\PoE2PriceChecker\config.json`，不會寫入程式或日誌；請勿把該檔案提交到倉庫。

### 建置 Windows 程式

需要 Go（版本見 [`desktop/go.mod`](desktop/go.mod)）。在 `desktop/` 目錄下執行：

```bash
cd desktop
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o PoE2PriceChecker.exe ./cmd/poe2-price-checker
```

`cmd/poe2-price-checker/rsrc_windows_amd64.syso` 是內嵌的 Windows 資源（應用程式清單），建置時會自動連結，請勿刪除。

使用前請在遊戲設定中把顯示模式設為「無邊框視窗」。詳細操作見 [`desktop/使用說明.txt`](desktop/使用說明.txt)。

### 測試

```bash
cd desktop
go test -count=1 ./...
node tests/test_parser.mjs
```

`desktop/tests/` 內的 Python 腳本是以 Playwright 截圖檢查浮窗 UI 的輔助腳本，需要另外安裝 Playwright 與 Chrome。

## 目錄結構

```
extension/   瀏覽器擴充原始碼
desktop/     桌面查價器 Go 原始碼（cmd/、internal/、web/、tests/）
```

## 免責聲明

本專案為非官方的玩家自製工具，與 Grinding Gear Games 無關，亦未獲其認可或贊助。Path of Exile 為 Grinding Gear Games 的商標。使用第三方工具請自行承擔風險，並遵守遊戲與官方市集的使用條款。
