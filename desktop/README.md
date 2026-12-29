# 流亡估價師 — PoE2 智能查價（Windows 獨立版）

純 Go（`CGO_ENABLED=0`）+ Windows 系統內建 WebView2 編譯的單檔 Windows x64 桌面查價工具，專為《流亡黯道 2》（Path of Exile 2 1.0 國際服）設計。

配裝是在和專業的流亡黯道 2 BD 研究大師聊天裡完成的：設定裡要有 AI，模型才會用 MCP 工具讀敘述與計算、像操作瀏覽器一樣操作本機嵌入的 WebPoB，並用自己的判斷回你。沒有配置 AI 時會告訴你：這個功能需要 AI 支援。請先在設定中配置 AI。不會用規則替代。刷新是重讀目前配裝，不是替換；新建頁面就是做一套新的 BD；點到哪一塊就只改那一塊。說要一套新的 BD 就新做。v3.4.6：本機配裝視窗橫幅與 pending 使用聊天最終回覆，技能與輔助名稱改成官方繁中後才寫入。v3.4.5：聊天保留模型自己的判斷；只有跟視窗不符才改寫，不會用固定短句取代，主技能輔助含細思施法。v3.4.4：視窗成功套用後聊天以視窗實際持有的配裝為準（含指定等級），不再把讀回差異說成「還是原本那一套」。v3.4.3：配裝聊天把工具參數依 OpenAI 相容格式編碼成 JSON 字串（空參數為 "{}"），各家大模型回傳工具結果時不再因 arguments 類型錯誤回 HTTP 422。v3.4.2：來信決策會自動尋找遊戲安裝目錄 logs\Client.txt，包括不在文件資料夾、也不在 C 槽的安裝位置。設定裡已填且仍存在的路徑優先。v3.4.1：浮窗標題「流亡估價師」在 640 像素寬度維持一行；本機配裝視窗不再停在開機轉圈，因為內嵌腳本不再重複宣告 CU。v3.4.0 起可開啟本機配裝視窗（內嵌 WebPoB，Apache-2.0；見 `third_party/webpob/`）。模型細讀技能、道具、天賦、昇華、符文等敘述推演是否互動；兩邊對不上時會找中間效果銜接。本程式不是 WebPoB 官方產品。

## 建置（Linux 跨平台編譯或 Windows 原生編譯）

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o PoE2PriceChecker.exe ./cmd/poe2-price-checker
```

## 測試

```bash
go test -v ./...
node tests/test_parser.mjs
```
