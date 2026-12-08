[Setup]
AppName=Kaidy Installer
AppVersion=2.0.5
DefaultDirName={userappdata}\Kaidy
PrivilegesRequired=lowest
AllowNoIcons=yes
OutputBaseFilename=kaidy-windows-installer
UsePreviousAppDir=yes
Compression=lzma2
SolidCompression=yes

[Tasks]
; Define a task for creating a desktop shortcut
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Additional Options";

[Files]
; Copy the Kaidy executable to the install directory
Source: "..\releases\kaidy-{#SetupSetting("AppVersion")}\windows\kaidy-windows-x86_64.exe"; DestDir: "{app}"; DestName: "kaidy.exe"; Flags: ignoreversion
Source: "mpv\mpv.exe"; DestDir: "{app}\bin"; Flags: ignoreversion

[Icons]
; Create the application icon in the Start Menu
Name: "{group}\Kaidy"; Filename: "{app}\kaidy.exe"
; Create a desktop shortcut if the user checked the option
Name: "{userdesktop}\Kaidy"; Filename: "{app}\kaidy.exe"; Tasks: desktopicon
