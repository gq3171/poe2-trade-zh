# 流亡估價師 — PoE2 智能查價（Windows 獨立版）

純 Go（`CGO_ENABLED=0`）+ Windows 系統內建 WebView2 編譯的單檔 Windows x64 桌面查價工具，專為《流亡黯道 2》（Path of Exile 2 1.0 國際服）設計。

## 建置（Linux 跨平台編譯或 Windows 原生編譯）

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o PoE2PriceChecker.exe ./cmd/poe2-price-checker
```

## 測試

```bash
go test -v ./...
node tests/test_parser.mjs
```

## 安裝程式

在已安裝 NSIS 的環境中，先編譯流亡估價師.exe，再執行：

    cd installer
    makensis exile_appraiser.nsi

輸出為上一層目錄的ExileAppraiser-Setup-v2.5.1.exe。安裝程式會安裝到 Program Files 下的流亡估價師資料夾，建立桌面與開始功能表捷徑，並寫入解除安裝資訊。

完整安裝包（含瀏覽器插件 v1.2.1）在 desktop/installer 目錄執行：

    makensis -DINCLUDE_EXTENSION=1 exile_appraiser.nsi

輸出為上一層的ExileAppraiser-Setup-Full-v2.5.1.exe。插件會安裝到 browser-extension 資料夾。若插件來源不在倉庫的 extension/ 目錄，可加上 -DEXTENSION_DIR=路徑。

安装程序界面为简体中文，欢迎页与页首使用暗金侧栏图 welcome.bmp 与 header.bmp。
