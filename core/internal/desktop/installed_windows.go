//go:build windows

package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/armanlife/arman-vpn-client/core/internal/service"
	"github.com/armanlife/arman-vpn-client/core/internal/tunapi"
)

func init() {
	installedPrograms = listInstalledPrograms
}

// installedProgramsScript writes the applications installed on this
// computer, as a JSON array of objects: the name people read, and the
// executable's file name and path. Three sources, in the order their names
// win: the Start menu's shortcuts for every user and the current one (the
// shell resolves one an installer advertised, an ID list only, as well);
// the installed-apps registry that Settings shows (Uninstall keys, with
// the exe in DisplayIcon); and App Paths, which registers programs that
// need no shortcut, including some packaged (Store) ones. The executable's
// file name is what a rule in tun.programs takes.
const installedProgramsScript = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$apps = New-Object System.Collections.Generic.List[object]
$roots = @(
    (Join-Path ([Environment]::GetFolderPath('CommonStartMenu')) 'Programs'),
    (Join-Path ([Environment]::GetFolderPath('StartMenu')) 'Programs')
)
Add-Type -AssemblyName System.Drawing
$iconCache = @{}
function Get-IconPng([string]$target) {
    $key = $target.ToLowerInvariant()
    if ($iconCache.ContainsKey($key)) { return $iconCache[$key] }
    $png = ''
    try {
        $icon = [System.Drawing.Icon]::ExtractAssociatedIcon($target)
        if ($icon) {
            $source = $icon.ToBitmap()
            $bitmap = New-Object System.Drawing.Bitmap 32, 32
            $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
            $graphics.InterpolationMode = [System.Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
            $graphics.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
            $graphics.DrawImage($source, 0, 0, 32, 32)
            $stream = New-Object System.IO.MemoryStream
            $bitmap.Save($stream, [System.Drawing.Imaging.ImageFormat]::Png)
            $png = [Convert]::ToBase64String($stream.ToArray())
            $stream.Dispose()
            $graphics.Dispose()
            $bitmap.Dispose()
            $source.Dispose()
            $icon.Dispose()
        }
    } catch {
        $png = ''
    }
    $iconCache[$key] = $png
    return $png
}
$shell = New-Object -ComObject WScript.Shell
foreach ($root in $roots) {
    if (-not (Test-Path -LiteralPath $root)) { continue }
    Get-ChildItem -LiteralPath $root -Filter *.lnk -Recurse -File -ErrorAction SilentlyContinue | ForEach-Object {
        try { $target = $shell.CreateShortcut($_.FullName).TargetPath } catch { return }
        if ([string]::IsNullOrWhiteSpace($target)) { return }
        if (-not $target.EndsWith('.exe', [StringComparison]::OrdinalIgnoreCase)) { return }
        $apps.Add([pscustomobject]@{
            name = $_.BaseName
            exe = [IO.Path]::GetFileName($target)
            path = $target
            icon = Get-IconPng $target
        })
    }
}
foreach ($root in @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKCU:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*')) {
    Get-ItemProperty -Path $root -ErrorAction SilentlyContinue | ForEach-Object {
        $name = [string]$_.DisplayName
        if ([string]::IsNullOrWhiteSpace($name)) { return }
        if ($_.SystemComponent -eq 1 -or $_.ParentKeyName -or ([string]$_.ReleaseType) -match 'Update|Hotfix') { return }
        $icon = [string]$_.DisplayIcon
        if ([string]::IsNullOrWhiteSpace($icon)) { return }
        $target = ($icon -replace ',\s*-?\d+\s*$', '').Trim().Trim('"')
        $target = [Environment]::ExpandEnvironmentVariables($target)
        if (-not $target.EndsWith('.exe', [StringComparison]::OrdinalIgnoreCase)) { return }
        $apps.Add([pscustomobject]@{
            name = $name
            exe = [IO.Path]::GetFileName($target)
            path = $target
            icon = Get-IconPng $target
        })
    }
}
foreach ($root in @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\*',
    'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\*',
    'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\*',
    'HKCU:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\*')) {
    Get-ItemProperty -Path $root -ErrorAction SilentlyContinue | ForEach-Object {
        $target = [string]$_.'(default)'
        if ([string]::IsNullOrWhiteSpace($target)) { return }
        $target = [Environment]::ExpandEnvironmentVariables($target.Trim().Trim('"'))
        if (-not $target.EndsWith('.exe', [StringComparison]::OrdinalIgnoreCase)) { return }
        $item = Get-Item -LiteralPath $target -ErrorAction SilentlyContinue
        if (-not $item) { return }
        $label = [string]$item.VersionInfo.FileDescription
        if ([string]::IsNullOrWhiteSpace($label)) { $label = [string]$item.VersionInfo.ProductName }
        if ([string]::IsNullOrWhiteSpace($label)) { $label = [IO.Path]::GetFileNameWithoutExtension($target) }
        if ($label -match '\.exe$') { $label = $label.Substring(0, $label.Length - 4) }
        $apps.Add([pscustomobject]@{
            name = $label
            exe = [IO.Path]::GetFileName($target)
            path = $target
            icon = Get-IconPng $target
        })
    }
}
ConvertTo-Json -InputObject ([object[]]$apps.ToArray()) -Compress
`

// installedEntry is one application installedProgramsScript found.
type installedEntry struct {
	Name string `json:"name"`
	Exe  string `json:"exe"`
	Path string `json:"path"`
	Icon string `json:"icon"`
}

// listInstalledPrograms asks the shell for the applications installed
// now, hidden so no console window shows, in UTF-8 however the system's
// language reads.
func listInstalledPrograms() ([]service.InstalledProgram, error) {
	cmd := exec.Command("powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", installedProgramsScript)
	// CREATE_NO_WINDOW: the app is a window of its own, and a console
	// window must not flash while it is listed.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list the programs installed: %w: %s",
			err, strings.TrimSpace(stderr.String()))
	}
	var entries []installedEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, fmt.Errorf("list the programs installed: %w", err)
	}
	// An entry whose executable has gone (an app uninstalled without its
	// registry entry, or a stale shortcut) is no choice to offer.
	alive := entries[:0]
	for _, e := range entries {
		if info, err := os.Stat(e.Path); err == nil && info.Mode().IsRegular() {
			alive = append(alive, e)
		}
	}
	return installedProgramsFrom(alive), nil
}

// installedProgramsFrom keeps the applications a rule can name: each
// executable once by its file name (a rule takes that, not the path), in
// its source's order so a Start menu name wins over a registry one,
// without the installers and uninstallers, the system's tools and this
// app's, in the order of the names people read.
func installedProgramsFrom(entries []installedEntry) []service.InstalledProgram {
	seen := map[string]bool{}
	out := make([]service.InstalledProgram, 0, len(entries))
	for _, e := range entries {
		name := strings.TrimSpace(e.Name)
		exe := strings.TrimSpace(e.Exe)
		path := strings.TrimSpace(e.Path)
		if name == "" || exe == "" || path == "" ||
			strings.ContainsAny(exe, `/\`) ||
			!strings.HasSuffix(strings.ToLower(path), ".exe") {
			continue
		}
		key := strings.ToLower(exe)
		if seen[key] || ownPrograms[key] ||
			installerProgram(exe) || utilityProgram(exe) ||
			tunapi.SystemProgram(path) {
			continue
		}
		seen[key] = true
		out = append(out, service.InstalledProgram{
			Name: name,
			Exe:  exe,
			Path: path,
			Icon: strings.TrimSpace(e.Icon),
		})
	}
	slices.SortFunc(out, func(a, b service.InstalledProgram) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.Exe), strings.ToLower(b.Exe))
	})
	return out
}

// installerProgram reports whether exe is an installer, a runtime's
// installer, or an uninstaller, which no one picks to skip the VPN: its
// only work is putting the app there or taking it away. The installed-apps
// registry lists runtimes and their installers as applications, with the
// installer as their DisplayIcon (the .NET SDK, the Visual C++
// redistributables, the desktop runtime, Python's setup).
func installerProgram(exe string) bool {
	name := strings.ToLower(strings.TrimSuffix(exe, ".exe"))
	if strings.Contains(name, "uninstall") || strings.Contains(name, "unins") {
		return true
	}
	switch {
	case strings.HasPrefix(name, "vc_redist"),
		strings.HasPrefix(name, "windowsdesktop-runtime"),
		strings.HasPrefix(name, "dotnet-sdk"),
		strings.HasPrefix(name, "dotnet-runtime"),
		strings.HasPrefix(name, "aspnetcore-runtime"):
		return true
	}
	if rest, ok := strings.CutPrefix(name, "python-"); ok &&
		rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		return true
	}
	return false
}

// utilityProgram are the system's own tools that App Paths registers:
// nobody chooses them to skip the VPN (a shell extension, the package
// manager, legacy Internet Explorer). This app's own programs are
// ownPrograms; ones under the Windows folder are tunapi.SystemProgram's.
var utilityPrograms = map[string]bool{
	"iediagcmd.exe":                   true,
	"iexplore.exe":                    true,
	"licensemanagershellext.exe":      true,
	"windowspackagemanagerserver.exe": true,
	"winget.exe":                      true,
}

// utilityProgram reports whether exe is one of utilityPrograms.
func utilityProgram(exe string) bool {
	return utilityPrograms[strings.ToLower(exe)]
}
