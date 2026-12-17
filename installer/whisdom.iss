; Whisdom Windows installer.
;
; Built with Inno Setup (https://jrsoftware.org/isinfo.php). Compile with:
;   ISCC installer\whisdom.iss
; from the repo root, after `make build` has produced server\bin\whisdom-server.exe
; with the client UI embedded. Output lands in installer\dist\WhisdomSetup.exe.
;
; This is the only thing a non-technical user needs: it installs the app,
; downloads + runs the official Ollama installer if Ollama isn't present,
; pulls the chat + embedding models, and creates a shortcut that starts
; everything and opens the browser.

#define AppVersion "0.1.0"

[Setup]
AppId={{9FC0E4B6-3F99-448E-BC00-A5E8087E02DA}}
AppName=Whisdom
AppVersion={#AppVersion}
AppPublisher=Whisdom
DefaultDirName={localappdata}\Whisdom
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=dist
OutputBaseFilename=WhisdomSetup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
UninstallDisplayIcon={app}\whisdom-server.exe

[Files]
Source: "..\server\bin\whisdom-server.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\server\config\default.json"; DestDir: "{app}\config"; Flags: ignoreversion
Source: "whisdom-launcher.bat"; DestDir: "{app}"; Flags: ignoreversion
Source: "generate-credentials.ps1"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Whisdom"; Filename: "{app}\whisdom-launcher.bat"; WorkingDir: "{app}"
Name: "{autodesktop}\Whisdom"; Filename: "{app}\whisdom-launcher.bat"; WorkingDir: "{app}"

[Run]
Filename: "{app}\README-first-run.txt"; Description: "View your Whisdom login details"; Flags: postinstall nowait skipifsilent shellexec unchecked
Filename: "{app}\whisdom-launcher.bat"; Description: "Launch Whisdom now"; Flags: postinstall nowait skipifsilent shellexec

[Code]
const
  OllamaDownloadURL = 'https://ollama.com/download/OllamaSetup.exe';
  ChatModel = 'gemma3:1b';
  EmbedModel = 'nomic-embed-text';

function OllamaExePath(): String;
var
  Candidate: String;
  ResultCode: Integer;
begin
  Result := '';
  Candidate := ExpandConstant('{localappdata}\Programs\Ollama\ollama.exe');
  if FileExists(Candidate) then
  begin
    Log('whisdom: found Ollama at ' + Candidate);
    Result := Candidate;
    Exit;
  end;
  // Already installed some other way (e.g. a package manager) and on PATH.
  if Exec(ExpandConstant('{cmd}'), '/C where ollama', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) then
  begin
    Log('whisdom: found Ollama on PATH');
    Result := 'ollama';
  end
  else
    Log('whisdom: Ollama not found (checked ' + Candidate + ' and PATH)');
end;

function WaitForOllamaReady(OllamaExe: String): Boolean;
var
  ResultCode: Integer;
  Attempt: Integer;
begin
  Result := False;
  for Attempt := 1 to 15 do
  begin
    if Exec(OllamaExe, 'list', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) then
    begin
      Log('whisdom: Ollama ready after ' + IntToStr(Attempt) + ' attempt(s)');
      Result := True;
      Exit;
    end;
    Sleep(2000);
  end;
  Log('whisdom: Ollama did not become ready in time');
end;

procedure PullModels(OllamaExe: String);
var
  ResultCode: Integer;
begin
  Log('whisdom: pulling chat model ' + ChatModel);
  WizardForm.StatusLabel.Caption := 'Downloading the Whisdom AI model (this can take a few minutes)...';
  Exec(OllamaExe, 'pull ' + ChatModel, '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Log('whisdom: chat model pull exit code ' + IntToStr(ResultCode));
  Log('whisdom: pulling embedding model ' + EmbedModel);
  WizardForm.StatusLabel.Caption := 'Downloading the Whisdom embedding model...';
  Exec(OllamaExe, 'pull ' + EmbedModel, '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Log('whisdom: embedding model pull exit code ' + IntToStr(ResultCode));
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  OllamaExe: String;
  InstallerPath: String;
  ResultCode: Integer;
begin
  if CurStep <> ssPostInstall then
    Exit;

  Log('whisdom: generating stable admin credentials');
  if not (Exec('powershell.exe', '-NoProfile -ExecutionPolicy Bypass -File "' +
     ExpandConstant('{app}\generate-credentials.ps1') + '" -AppDir "' + ExpandConstant('{app}') + '"',
     '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0)) then
    Log('whisdom: generate-credentials.ps1 failed, exit code ' + IntToStr(ResultCode));
  DeleteFile(ExpandConstant('{app}\generate-credentials.ps1'));

  Log('whisdom: ssPostInstall Ollama setup starting');
  OllamaExe := OllamaExePath();
  if OllamaExe = '' then
  begin
    WizardForm.StatusLabel.Caption := 'Downloading Ollama (needed for AI chat)...';
    InstallerPath := ExpandConstant('{tmp}\OllamaSetup.exe');
    if not (Exec(ExpandConstant('{cmd}'), '/C curl.exe -L -o "' + InstallerPath + '" ' + OllamaDownloadURL,
       '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0) and FileExists(InstallerPath)) then
    begin
      MsgBox('Could not download Ollama automatically (no internet access, or curl is unavailable). ' +
        'Install it yourself from https://ollama.com, then run "ollama pull ' + ChatModel + '" and ' +
        '"ollama pull ' + EmbedModel + '" from a terminal. Whisdom will work once that''s done.',
        mbInformation, MB_OK);
      Exit;
    end;

    MsgBox('Whisdom needs Ollama to run AI chat locally. Click through its installer now; ' +
      'Whisdom''s setup will continue automatically once it finishes.', mbInformation, MB_OK);
    if not (Exec(InstallerPath, '', '', SW_SHOWNORMAL, ewWaitUntilTerminated, ResultCode) and (ResultCode = 0)) then
    begin
      MsgBox('Ollama installation did not complete. You can install it later from https://ollama.com, ' +
        'then run "ollama pull ' + ChatModel + '" and "ollama pull ' + EmbedModel + '" yourself.',
        mbInformation, MB_OK);
      Exit;
    end;

    OllamaExe := OllamaExePath();
    if OllamaExe = '' then
      OllamaExe := ExpandConstant('{localappdata}\Programs\Ollama\ollama.exe');
  end;

  WizardForm.StatusLabel.Caption := 'Waiting for Ollama to start...';
  if WaitForOllamaReady(OllamaExe) then
    PullModels(OllamaExe)
  else
    MsgBox('Ollama did not start in time. Once it''s running, pull the required models yourself: ' +
      '"ollama pull ' + ChatModel + '" and "ollama pull ' + EmbedModel + '".', mbInformation, MB_OK);
end;
