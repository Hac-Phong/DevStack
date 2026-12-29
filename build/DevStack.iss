[Setup]
AppId=DevStack.Hac-Phong.Windows.x64
AppName=DevStack
AppVersion={#AppVersion}
AppPublisher=Hac-Phong
DefaultDirName={localappdata}\Programs\DevStack
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
SetupIconFile=icon.ico
OutputDir=..\release\installer
OutputBaseFilename=DevStack-v{#AppVersion}-setup-x64
UninstallDisplayIcon={app}\DevStack.exe
WizardStyle=modern
Compression=lzma2
SolidCompression=yes
RestartApplications=no

[Files]
Source: "..\release\DevStack\DevStack.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\release\DevStack\ds.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\release\DevStack\catalog.json"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\release\DevStack\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\release\DevStack\THIRD_PARTY.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\release\DevStack\Test-*.ps1"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\DevStack"; Filename: "{app}\DevStack.exe"; WorkingDir: "{app}"

[Run]
Filename: "{app}\DevStack.exe"; WorkingDir: "{app}"; Description: "Launch DevStack"; Flags: nowait postinstall skipifsilent
