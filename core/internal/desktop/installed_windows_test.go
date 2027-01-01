//go:build windows

package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

// The applications installed come from the Start menu, the installed-apps
// registry and App Paths; each executable once (the first source's name
// wins), and none that no one picks to skip the VPN: an installer, an
// uninstaller, a system tool or this app, or something that is no
// executable.
func TestTheInstalledProgramListIsUsableChoices(t *testing.T) {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	system := filepath.Join(root, "System32", "cmd.exe")
	got := installedProgramsFrom([]installedEntry{
		{Name: "7-Zip File Manager", Exe: "7zFM.exe", Path: `C:\Program Files\7-Zip\7zFM.exe`},
		{Name: "Google Chrome", Exe: "chrome.exe", Path: `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{Name: "Chrome again", Exe: "chrome.exe", Path: `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{Name: "Zoom", Exe: "Zoom.exe", Path: `C:\Users\someone\AppData\Roaming\Zoom\bin\Zoom.exe`},
		{Name: "Notepad", Exe: "Notepad.exe", Path: `C:\Program Files\WindowsApps\Microsoft.WindowsNotepad_11.2609.11.0_x64__8wekyb3d8bbwe\Notepad\Notepad.exe`},
		{Name: "卸载迅雷", Exe: "ThunderUninstall.exe", Path: `C:\Program Files\Thunder\ThunderUninstall.exe`},
		{Name: "Microsoft Visual C++ Redistributable", Exe: "VC_redist.x64.exe", Path: `C:\ProgramData\Package Cache\{0e3bb569}\VC_redist.x64.exe`},
		{Name: "Microsoft .NET SDK", Exe: "dotnet-sdk-8.0.425-win-x64.exe", Path: `C:\ProgramData\Package Cache\{ab39b1d0}\dotnet-sdk-8.0.425-win-x64.exe`},
		{Name: "Python 3.13.15", Exe: "python-3.13.15-amd64.exe", Path: `C:\Users\someone\Downloads\python-3.13.15-amd64.exe`},
		{Name: "WinGet", Exe: "winget.exe", Path: `C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_1.30\winget.exe`},
		{Name: "Internet Explorer", Exe: "iexplore.exe", Path: `C:\Program Files\Internet Explorer\iexplore.exe`},
		{Name: "Arman VPN", Exe: "arman-vpn.exe", Path: `C:\Program Files\Arman VPN\arman-vpn.exe`},
		{Name: "Command Prompt", Exe: "cmd.exe", Path: system},
		{Name: "Readme", Exe: "readme.txt", Path: `C:\Program Files\App\readme.txt`},
	})
	want := []service.InstalledProgram{
		{Name: "7-Zip File Manager", Exe: "7zFM.exe", Path: `C:\Program Files\7-Zip\7zFM.exe`},
		{Name: "Google Chrome", Exe: "chrome.exe", Path: `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{Name: "Notepad", Exe: "Notepad.exe", Path: `C:\Program Files\WindowsApps\Microsoft.WindowsNotepad_11.2609.11.0_x64__8wekyb3d8bbwe\Notepad\Notepad.exe`},
		{Name: "Zoom", Exe: "Zoom.exe", Path: `C:\Users\someone\AppData\Roaming\Zoom\bin\Zoom.exe`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("installed programs:\n%v\nwant:\n%v", got, want)
	}
}
