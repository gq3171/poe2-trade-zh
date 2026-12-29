Unicode True
SetCompressor /SOLID lzma

!include "MUI2.nsh"

Name "流亡估价师"
!ifdef INCLUDE_EXTENSION
  !ifndef EXTENSION_DIR
    !define EXTENSION_DIR "..\..\extension"
  !endif
  !if /FileExists "${EXTENSION_DIR}\manifest.json"
  !else
    !error "EXTENSION_DIR does not contain manifest.json: ${EXTENSION_DIR}"
  !endif
  OutFile "../ExileAppraiser-Setup-Full-v3.4.10.exe"
!else
  OutFile "../ExileAppraiser-Setup-v3.4.10.exe"
!endif
InstallDir "$PROGRAMFILES64\流亡估價師"
InstallDirRegKey HKLM "Software\ExileAppraiser" "InstallDir"
RequestExecutionLevel admin

!define MUI_ICON "..\cmd\poe2-price-checker\icon.ico"
!define MUI_UNICON "..\cmd\poe2-price-checker\icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\流亡估價師.exe"
!define MUI_FINISHPAGE_RUN_TEXT "立即启动 流亡估价师"
!define MUI_ABORTWARNING
!define MUI_WELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"

VIProductVersion "3.4.10.0"
VIAddVersionKey "ProductName" "流亡估价师"
VIAddVersionKey "CompanyName" "ORIZCC"
VIAddVersionKey "FileDescription" "流亡估价师 (PoE2 智能查价) 安装程序"
VIAddVersionKey "FileVersion" "3.4.10.0"
VIAddVersionKey "ProductVersion" "3.4.10.0"
VIAddVersionKey "LegalCopyright" "ORIZCC"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  nsExec::ExecToLog 'taskkill /F /IM "流亡估價師.exe"'
  Pop $0
  nsExec::ExecToLog 'taskkill /F /IM "流亡估价师.exe"'
  Pop $0
FunctionEnd

Function un.onInit
  nsExec::ExecToLog 'taskkill /F /IM "流亡估價師.exe"'
  Pop $0
  nsExec::ExecToLog 'taskkill /F /IM "流亡估价师.exe"'
  Pop $0
FunctionEnd

Section "Install"
  SetRegView 64
  SetOutPath "$INSTDIR"
  File "..\流亡估價師.exe"
  File "..\使用說明.txt"
  File "..\README.md"
  File "..\cmd\poe2-price-checker\icon.ico"
  File "..\third_party\webpob\LICENSE"
  File "..\third_party\webpob\NOTICE"
  File "..\third_party\webpob\MODIFICATIONS.md"

  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\流亡估價師"
  CreateShortcut "$DESKTOP\流亡估價師.lnk" "$INSTDIR\流亡估價師.exe" "" "$INSTDIR\icon.ico" 0
  CreateShortcut "$SMPROGRAMS\流亡估價師\流亡估價師.lnk" "$INSTDIR\流亡估價師.exe" "" "$INSTDIR\icon.ico" 0
  CreateShortcut "$SMPROGRAMS\流亡估價師\卸载 流亡估价师.lnk" "$INSTDIR\Uninstall.exe" "" "$INSTDIR\icon.ico" 0
!ifdef INCLUDE_EXTENSION
  SetOutPath "$INSTDIR\browser-extension"
  File /r /x .DS_Store /x .git /x "*.tmp" "${EXTENSION_DIR}\*.*"
  File "浏览器插件安装说明.txt"
  CreateShortcut "$SMPROGRAMS\流亡估價師\打开浏览器插件目录.lnk" "$WINDIR\explorer.exe" "$INSTDIR\browser-extension" "$INSTDIR\icon.ico" 0
  SetOutPath "$INSTDIR"
!endif

  WriteRegStr HKLM "Software\ExileAppraiser" "InstallDir" "$INSTDIR"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "DisplayName" "流亡估价师"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "DisplayVersion" "3.4.10"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "Publisher" "ORIZCC"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "UninstallString" "$INSTDIR\Uninstall.exe"
  WriteRegStr HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "InstallLocation" "$INSTDIR"
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "NoModify" 1
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "NoRepair" 1
  WriteRegDWORD HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser" "EstimatedSize" 11100
SectionEnd

Section "Uninstall"
  SetRegView 64
  nsExec::ExecToLog 'taskkill /F /IM "流亡估價師.exe"'
  Pop $0
  nsExec::ExecToLog 'taskkill /F /IM "流亡估价师.exe"'
  Pop $0

  Delete "$INSTDIR\流亡估價師.exe"
  Delete "$INSTDIR\使用說明.txt"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\NOTICE"
  Delete "$INSTDIR\MODIFICATIONS.md"
  Delete "$INSTDIR\Uninstall.exe"
!ifdef INCLUDE_EXTENSION
  RMDir /r "$INSTDIR\browser-extension"
  Delete "$SMPROGRAMS\流亡估價師\打开浏览器插件目录.lnk"
  Delete "$SMPROGRAMS\流亡估價師\開啟瀏覽器插件資料夾.lnk"
!endif

  Delete "$DESKTOP\流亡估價師.lnk"
  Delete "$SMPROGRAMS\流亡估價師\流亡估價師.lnk"
  Delete "$SMPROGRAMS\流亡估價師\卸载 流亡估价师.lnk"
  Delete "$SMPROGRAMS\流亡估價師\解除安裝 流亡估價師.lnk"
  RMDir "$SMPROGRAMS\流亡估價師"
  RMDir "$INSTDIR"

  DeleteRegKey HKLM "Software\Microsoft\Windows\CurrentVersion\Uninstall\ExileAppraiser"
  DeleteRegKey HKLM "Software\ExileAppraiser"
SectionEnd
