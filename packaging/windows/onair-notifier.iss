; OnAir Notifier for Windows: a per-user installer, built with Inno Setup 6.
;
; It installs to %LOCALAPPDATA%\Programs\OnAir Notifier without asking for an
; administrator, adds a Start menu entry and an entry in Settings > Apps to
; remove it, and starts the notifier when it's done. Running a newer setup over
; an older one replaces it in place: it stops the running notifier first.
;
; The notifier turns on start at login itself the first time it runs (and moves
; the login entry to wherever it now lives), so the installer leaves that alone;
; uninstalling removes it.
;
; Build: iscc /DAppVersion=1.2.3 /DSourceExe=path\to\onair-notifier.exe /O<out dir> onair-notifier.iss

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef SourceExe
  #define SourceExe "..\..\dist\onair-notifier.exe"
#endif
; Windows' file version must be numbers only: 1.2.3 from 1.2.3-dev.abc1234.
#define NumericVersion Copy(AppVersion, 1, Pos("-", AppVersion + "-") - 1)

[Setup]
; Keep this AppId forever: it is how Windows knows a newer setup is the same app.
AppId={{7B6F2C1E-4A55-4F7E-9D2B-0E8A3C5D6F41}
AppName=OnAir Notifier
AppVersion={#AppVersion}
AppVerName=OnAir Notifier {#AppVersion}
AppPublisher=BinaryOps Software Inc.
AppPublisherURL=https://on-air.binaryops.net/about
AppSupportURL=https://on-air.binaryops.net/about
VersionInfoVersion={#NumericVersion}
PrivilegesRequired=lowest
DefaultDirName={autopf}\OnAir Notifier
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
DisableWelcomePage=yes
UninstallDisplayName=OnAir Notifier
UninstallDisplayIcon={app}\onair-notifier.exe
; The notifier is stopped by the code below; Restart Manager would only ask about it.
CloseApplications=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
WizardStyle=modern
Compression=lzma2/max
SolidCompression=yes
OutputBaseFilename=OnAir-Notifier-{#AppVersion}-windows-setup

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "onair-notifier.exe"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\OnAir Notifier"; Filename: "{app}\onair-notifier.exe"

[Run]
; Also after a silent update (setup.exe /SILENT), so the notifier comes back.
Filename: "{app}\onair-notifier.exe"; Description: "Start OnAir Notifier"; Flags: nowait postinstall

[Code]
const
  RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
  RunValue = 'OnAir Notifier';

{ Stops every running copy, wherever it was started from: the downloads were
  named onair-notifier-<version>-windows-amd64.exe, the installed one
  onair-notifier.exe. Only this person's copies: taskkill can't stop others'. }
procedure StopNotifier();
var
  Code: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM onair-notifier*', '', SW_HIDE,
    ewWaitUntilTerminated, Code);
  Sleep(500); { let Windows let go of the file }
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopNotifier();
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    StopNotifier();
    { Start at login, which the notifier turned on itself. Its settings and
      pairing stay, so installing it again picks up where it left off. }
    RegDeleteValue(HKEY_CURRENT_USER, RunKey, RunValue);
  end;
end;
