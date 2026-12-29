# 流亡估價師 — PoE2 智能查價（Windows 獨立版）

純 Go（`CGO_ENABLED=0`）+ Windows 系統內建 WebView2 編譯的單檔 Windows x64 桌面查價工具，專為《流亡黯道 2》（Path of Exile 2 1.0 國際服）設計。

用聊天告訴 Agent 你想玩的 BD，之後由 Agent 自己多輪摸索並核對互動，最後只給一套寫進本機配裝視窗。說要一套新的 BD 就新做；點到哪一塊就只改那一塊。v3.4.2：來信決策會自動尋找遊戲安裝目錄 logs\Client.txt，包括不在文件資料夾、也不在 C 槽的安裝位置。設定裡已填且仍存在的路徑優先。v3.4.1：浮窗標題「流亡估價師」在 640 像素寬度維持一行；本機配裝視窗不再停在開機轉圈，因為內嵌腳本不再重複宣告 CU。v3.4.0 起可開啟本機配裝視窗（內嵌 WebPoB，Apache-2.0；見 `third_party/webpob/`）。Agent 細讀技能、道具、天賦、昇華、符文等敘述推演是否互動；兩邊對不上時會找中間效果銜接。本程式不是 WebPoB 官方產品。

## 建置（Linux 跨平台編譯或 Windows 原生編譯）

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o PoE2PriceChecker.exe ./cmd/poe2-price-checker
```

## 測試

```bash
go test -v ./...
node tests/test_parser.mjs
```
