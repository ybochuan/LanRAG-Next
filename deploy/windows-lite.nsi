Unicode true
RequestExecutionLevel user
Name "LanRAG Lite"
OutFile "${INSTALLER_OUT}"
InstallDir "$LOCALAPPDATA\Programs\LanRAG Lite"
InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite" "InstallLocation"
ShowInstDetails show

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "nsDialogs.nsh"
!include "WinMessages.nsh"

; Optional user-data cleanup. The uninstaller runs this script only when the user ticks the
; opt-in checkbox and confirms; a default, silent or upgrade uninstall never calls it. The
; second checkbox keeps the model configuration by default.
; relative path resolves against the directory of this .nsi file.
!ifndef PURGE_SCRIPT
  !define PURGE_SCRIPT "windows-lite-purge-user-data.ps1"
!endif
!ifndef PURGE_SCRIPT_NAME
  !define PURGE_SCRIPT_NAME "windows-lite-purge-user-data.ps1"
!endif

; Keep the fence outside the profile: optional purge must be able to probe
; desktop.lock and remove the profile. CREATE_NEW + DELETE_ON_CLOSE never
; truncates an existing file and releases our marker even on abnormal exit.
Var MaintenanceHandle

!macro CheckIdle path access
  ${If} ${FileExists} "${path}"
    System::Call 'kernel32::CreateFileW(w "${path}", i ${access}, i 0, p 0, i 3, i 0, p 0) p.r0'
    IntCmp $0 -1 maintenance_busy
    System::Call 'kernel32::CloseHandle(p r0)'
  ${EndIf}
!macroend

!macro BeginMaintenance
  maintenance_retry:
    System::Call 'kernel32::CreateFileW(w "$LOCALAPPDATA\LanRAG-Lite-maintenance.lock", i 0x80010000, i 0, p 0, i 1, i 0x04000100, p 0) p.r9'
    IntCmp $9 -1 maintenance_blocked
    StrCpy $MaintenanceHandle $9
    !insertmacro CheckIdle "$LOCALAPPDATA\LanRAG Lite\desktop.lock" 0x80000000
    !insertmacro CheckIdle "$INSTDIR\LanRAG Lite.exe" 0x40000000
    !insertmacro CheckIdle "$INSTDIR\LanRAG Desktop.exe" 0x40000000
    !insertmacro CheckIdle "$INSTDIR\extension-host.exe" 0x40000000
    !insertmacro CheckIdle "$INSTDIR\model-supervisor.exe" 0x40000000
    !insertmacro CheckIdle "$INSTDIR\resources\llama-runtime\llama-server.exe" 0x40000000
    Goto maintenance_ready
  maintenance_busy:
    System::Call 'kernel32::CloseHandle(p $MaintenanceHandle)'
  maintenance_blocked:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "无法独占访问 LanRAG Lite。请从托盘选择“退出 LanRAG”，等待进程退出或其他安装完成后重试。$\n$\nQuit LanRAG from the system tray and wait for all helpers or other installers to finish, then retry." /SD IDCANCEL IDRETRY maintenance_retry
    SetErrorLevel 22
    Abort
  maintenance_ready:
!macroend

!macro EndMaintenance
  System::Call 'kernel32::CloseHandle(p $MaintenanceHandle)'
!macroend

Var PurgeUserData
Var PurgeReport
Var PurgeCheckBox
Var PurgeKeepCheckBox
Var PurgeKeepModelConfig
Var PurgeDialog
!define MUI_ICON "windows-lite-icon.ico"
!define MUI_UNICON "windows-lite-icon.ico"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
UninstPage custom un.PurgePageCreate un.PurgePageLeave
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "LanRAG Lite requires Windows x64."
    Abort
  ${EndIf}
FunctionEnd

Section
  SetShellVarContext current
  !insertmacro BeginMaintenance
  SetOutPath "$INSTDIR"
  File "${PAYLOAD_DIR}\LanRAG Lite.exe"
  File "${PAYLOAD_DIR}\LanRAG Desktop.exe"
  File "${PAYLOAD_DIR}\extension-host.exe"
  File "${PAYLOAD_DIR}\model-supervisor.exe"
  File "${PAYLOAD_DIR}\LICENSE"
  File "${PAYLOAD_DIR}\THIRD_PARTY_NOTICES.md"
  File /r "${PAYLOAD_DIR}\resources"
  File /r "${PAYLOAD_DIR}\licenses"
  File "${PURGE_SCRIPT}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite" "DisplayName" "LanRAG Lite"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite" "DisplayIcon" "$INSTDIR\LanRAG Lite.exe,0"
  CreateShortcut "$SMPROGRAMS\LanRAG Lite.lnk" "$INSTDIR\LanRAG Lite.exe"
  !insertmacro EndMaintenance
SectionEnd

Function un.onInit
  SetShellVarContext current
  StrCpy $PurgeUserData 0
  StrCpy $PurgeKeepModelConfig 1
  StrCpy $PurgeReport "$TEMP\LanRAG-Lite-purge-report.txt"
FunctionEnd

Function un.PurgePageCreate
  SetShellVarContext current
  nsDialogs::Create 1018
  Pop $PurgeDialog
  ${If} $PurgeDialog == error
    Abort
  ${EndIf}
  ${NSD_CreateLabel} 0 0 100% 30u "卸载 LanRAG Lite 时默认保留本机知识库、会话与应用设置。$\n$\n如需同时删除，请勾选下方选项；此操作不可撤销。$\n$\nUninstalling LanRAG Lite keeps your local knowledge bases, sessions and settings by default. Tick the option below only if you also want to delete them; this cannot be undone."
  Pop $0
  ${NSD_CreateCheckBox} 0 40u 100% 12u "同时删除本机知识库与应用设置 / Also delete local knowledge bases and app settings"
  Pop $PurgeCheckBox
  ${NSD_Uncheck} $PurgeCheckBox
  ${NSD_CreateCheckBox} 0 58u 100% 12u "保留模型配置数据（.env.lite、模型进程状态、偏好设置）/ Keep model configuration (.env.lite, model process state, preferences)"
  Pop $PurgeKeepCheckBox
  ${NSD_Check} $PurgeKeepCheckBox
  ${NSD_CreateLabel} 0 74u 100% 20u "取消勾选将一并删除这些配置，重新安装后需重新配置模型。$\nUnticking deletes them too; models must be reconfigured after reinstalling."
  Pop $0
  nsDialogs::Show
FunctionEnd

Function un.PurgePageLeave
  ${NSD_GetState} $PurgeCheckBox $0
  ${NSD_GetState} $PurgeKeepCheckBox $1
  ${If} $0 == ${BST_CHECKED}
    ${If} $1 == ${BST_CHECKED}
      StrCpy $PurgeKeepModelConfig 1
      StrCpy $2 "模型配置数据（.env.lite、模型进程状态、偏好设置）不会被删除。 / Model configuration (.env.lite, model process state, preferences) is not deleted."
    ${Else}
      StrCpy $PurgeKeepModelConfig 0
      StrCpy $2 "模型配置数据（.env.lite、模型进程状态、偏好设置）也将一并删除，重新安装后需重新配置模型。 / Model configuration (.env.lite, model process state, preferences) will be deleted too, so models must be reconfigured after reinstalling."
    ${EndIf}
    MessageBox MB_YESNO|MB_ICONEXCLAMATION|MB_DEFBUTTON2 "即将永久删除以下目录中的本机知识库、会话与应用设置：$\n$\n$LOCALAPPDATA\LanRAG Lite$\n$\n知识库、会话和设置将被删除，且不可撤销。程序文件与备份文件不会被删除。$\n$\n$2$\n确认继续？ / The following directory will be permanently deleted:$\n$\n$LOCALAPPDATA\LanRAG Lite$\n$\nKnowledge bases, sessions and settings will be deleted and cannot be restored. Program files and backup files are not deleted.$\n$\nContinue?" IDYES purge.confirmed IDNO purge.cancelled
    purge.confirmed:
      StrCpy $PurgeUserData 1
      Goto purge.done
    purge.cancelled:
      StrCpy $PurgeUserData 0
      MessageBox MB_ICONINFORMATION "已取消，本机数据保持不变。 / Cancelled. Your local data is unchanged."
    purge.done:
  ${Else}
    StrCpy $PurgeUserData 0
  ${EndIf}
FunctionEnd

Function un.PurgeUserData
  Delete "$PurgeReport"
  ${If} $PurgeKeepModelConfig == 1
    nsExec::ExecToLog '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\${PURGE_SCRIPT_NAME}" -InstallDir "$INSTDIR" -ReportPath "$PurgeReport" -KeepModelConfig'
  ${Else}
    nsExec::ExecToLog '"$SYSDIR\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$INSTDIR\${PURGE_SCRIPT_NAME}" -InstallDir "$INSTDIR" -ReportPath "$PurgeReport"'
  ${EndIf}
  Pop $0
  ${If} $0 == 0
  ${OrIf} $0 == 2
    ${If} ${FileExists} "$PurgeReport"
      ${If} $0 == 0
        MessageBox MB_ICONINFORMATION "已删除本机知识库、会话与应用设置。 / Local knowledge bases, sessions and settings were deleted."
      ${Else}
        MessageBox MB_ICONINFORMATION "已删除本机知识库、会话与应用设置；按设置保留的文件（备份或模型配置）未删除，详见：$PurgeReport / Local knowledge bases, sessions and settings were deleted; items kept as configured (backups or model configuration) were not deleted. See: $PurgeReport"
      ${EndIf}
    ${Else}
      MessageBox MB_ICONEXCLAMATION "清理脚本未生成报告，无法确认结果，数据可能未被删除。详见：$PurgeReport / The cleanup script produced no report, so the result cannot be confirmed and the data may still be present. See: $PurgeReport"
    ${EndIf}
  ${ElseIf} $0 == 10
    MessageBox MB_ICONINFORMATION "未找到本机数据目录，无需清理。 / No local data directory was found; nothing to clean."
  ${ElseIf} $0 == 20
    MessageBox MB_ICONEXCLAMATION "检测到自定义数据位置，未删除任何内容，请手动处理。详见：$PurgeReport / A custom data location is configured; nothing was deleted. Please handle it manually. See: $PurgeReport"
  ${ElseIf} $0 == 21
    MessageBox MB_ICONEXCLAMATION "数据目录路径异常（含目录联接或符号链接），已停止清理，未删除任何内容。详见：$PurgeReport / The data directory path is not safe (junction or symlink); cleanup stopped and nothing was deleted. See: $PurgeReport"
  ${ElseIf} $0 == 22
    MessageBox MB_ICONEXCLAMATION "LanRAG Lite 或其辅助进程仍在运行，未删除任何内容。请先退出程序后重试。详见：$PurgeReport / LanRAG Lite or one of its helper processes is still running; nothing was deleted. Close it and try again. See: $PurgeReport"
  ${ElseIf} $0 == 30
    MessageBox MB_ICONEXCLAMATION "部分文件无法删除（可能被占用），清理未完成。详见：$PurgeReport / Some files could not be deleted (they may be in use); the cleanup did not complete. See: $PurgeReport"
  ${Else}
    MessageBox MB_ICONEXCLAMATION "清理未完成（错误码 $0）。详见：$PurgeReport / The cleanup did not complete (code $0). See: $PurgeReport"
  ${EndIf}
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  !insertmacro BeginMaintenance
  ; Optional data cleanup runs before any program file is removed, and only for an
  ; interactive uninstall in which the user opted in.
  ${If} $PurgeUserData == 1
  ${AndIfNot} ${Silent}
    Call un.PurgeUserData
  ${EndIf}

  Delete "$SMPROGRAMS\LanRAG Lite.lnk"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\LanRAG Lite"
  Delete "$INSTDIR\LanRAG Lite.exe"
  Delete "$INSTDIR\LanRAG Desktop.exe"
  Delete "$INSTDIR\extension-host.exe"
  Delete "$INSTDIR\model-supervisor.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\THIRD_PARTY_NOTICES.md"
  Delete "$INSTDIR\${PURGE_SCRIPT_NAME}"
  RMDir /r "$INSTDIR\resources"
  RMDir /r "$INSTDIR\licenses"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  !insertmacro EndMaintenance
SectionEnd
