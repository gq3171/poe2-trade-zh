//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

// ICoreWebView2 vtable is IUnknown (3) plus 58 methods. ICoreWebView2_2 then
// adds 6 methods; GetCookieManager is the last of those (COM slot 66).
// ICoreWebView2CookieManager: IUnknown plus CreateCookie, CopyCookie,
// GetCookies, AddOrUpdateCookie, DeleteCookie, DeleteCookies (slot 8).
const (
	webviewCookieManagerSlot = 66
	cookieDeleteCookiesSlot  = 8
)

type comVtbl struct {
	slots [67]uintptr
}

type comObj struct {
	vtbl *comVtbl
}

type cookieMgrVtbl struct {
	slots [9]uintptr
}

type cookieMgrObj struct {
	vtbl *cookieMgrVtbl
}

func deleteWebViewCookie(wv *edge.Chromium, name, uri string) error {
	if wv == nil {
		return fmt.Errorf("no webview")
	}
	wv3 := wv.GetICoreWebView2_3()
	if wv3 == nil {
		return fmt.Errorf("ICoreWebView2_3 unavailable")
	}
	obj := (*comObj)(unsafe.Pointer(wv3))
	if obj.vtbl == nil {
		return fmt.Errorf("nil webview vtbl")
	}
	var mgr *cookieMgrObj
	hr, _, _ := windows.SyscallN(obj.vtbl.slots[webviewCookieManagerSlot], uintptr(unsafe.Pointer(wv3)), uintptr(unsafe.Pointer(&mgr)))
	if hr != 0 || mgr == nil || mgr.vtbl == nil {
		return fmt.Errorf("GetCookieManager hr=%#x", hr)
	}
	nameW, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	uriW, err := windows.UTF16PtrFromString(uri)
	if err != nil {
		return err
	}
	hr, _, _ = windows.SyscallN(mgr.vtbl.slots[cookieDeleteCookiesSlot], uintptr(unsafe.Pointer(mgr)), uintptr(unsafe.Pointer(nameW)), uintptr(unsafe.Pointer(uriW)))
	if hr != 0 {
		return fmt.Errorf("DeleteCookies(%s) hr=%#x", name, hr)
	}
	return nil
}
