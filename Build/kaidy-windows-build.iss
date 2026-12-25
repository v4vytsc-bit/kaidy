[Setup]
AppName=Kaidy
AppVersion=1.1.21
DefaultDirName={userappdata}\Kaidy
DefaultGroupName=Kaidy
PrivilegesRequired=lowest
AllowNoIcons=yes
SetupIconFile=kaidy.ico
OutputBaseFilename=kaidy-windows-installer
UsePreviousAppDir=yes
Compression=lzma2
SolidCompression=yes

[Tasks]
Name: "startmenuicon"; Description: "Create a &Start Menu icon"; GroupDescription: "Additional Options:"; Flags: unchecked
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Additional Options:"; Flags: unchecked

[Files]
Source: "..\releases\kaidy-{#SetupSetting("AppVersion")}\windows\kaidy-windows-x86_64.exe"; DestDir: "{app}"; DestName: "kaidy.exe"; Flags: ignoreversion
Source: "kaidy.ico"; DestDir: "{app}"; Flags: ignoreversion
Source: "mpv\mpv.exe"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist

[Icons]
Name: "{group}\Kaidy"; Filename: "{app}\kaidy.exe"; IconFilename: "{app}\kaidy.ico"; Tasks: startmenuicon
Name: "{userdesktop}\Kaidy"; Filename: "{app}\kaidy.exe"; IconFilename: "{app}\kaidy.ico"; Tasks: desktopicon
