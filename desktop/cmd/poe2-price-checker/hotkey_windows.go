//go:build windows

package main

import "unsafe"

type hotkeyPreset struct {
	Name string
	Mods uint32
	VK   uint16
	Scan uint16
}

var hotkeyPresets = []hotkeyPreset{
	{Name: "Ctrl+3", Mods: modControl | modNoRepeat, VK: 0x33, Scan: 0x04},
	{Name: "F2", Mods: modNoRepeat, VK: 0x71, Scan: 0x3C},
	{Name: "F3", Mods: modNoRepeat, VK: 0x72, Scan: 0x3D},
	{Name: "F4", Mods: modNoRepeat, VK: 0x73, Scan: 0x3E},
	{Name: "3", Mods: modNoRepeat, VK: 0x33, Scan: 0x04},
	{Name: "Ctrl+D", Mods: modControl | modNoRepeat, VK: 0x44, Scan: 0x20},
}

func lookupHotkey(name string) hotkeyPreset {
	for _, p := range hotkeyPresets {
		if p.Name == name {
			return p
		}
	}
	return hotkeyPresets[0]
}

func (a *desktopApp) applyHotkey(name string) {
	p := lookupHotkey(name)
	if a.hotkeyActive {
		procUnregisterHotKey.Call(a.overlayHwnd, hotkeyCtrlD)
		a.hotkeyActive = false
	}
	a.hotkeyName = p.Name
	a.hotkeyMods = p.Mods
	a.hotkeyVK = p.VK
	a.hotkeyScan = p.Scan
	debugLog("hotkey set to %s vk=%#x mods=%#x", p.Name, p.VK, p.Mods)
	a.updateTrayTip()
	a.pollPoE2Foreground()
	if a.overlayWV != nil {
		a.overlayWV.Eval("window.__poe2DesktopSetHotkey && window.__poe2DesktopSetHotkey(" + jsonString(p.Name) + ");")
	}
}

func jsonString(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\\' {
			b = append(b, '\\')
		}
		b = append(b, c)
	}
	b = append(b, '"')
	return string(b)
}

func (a *desktopApp) updateTrayTip() {
	if a.overlayHwnd == 0 {
		return
	}
	name := a.hotkeyName
	if name == "" {
		name = "Ctrl+3"
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.overlayHwnd
	nid.UID = trayIconID
	nid.UFlags = nifTip
	copyUTF16(nid.SzTip[:], "PoE2 繁中裝備查價助手（遊戲內按 "+name+"）")
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}
