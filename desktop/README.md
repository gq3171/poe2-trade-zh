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
