package hub

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unicode/utf16"
)

// Scan collects Start menu shortcuts and packaged apps on Windows.
func Scan(ctx context.Context) ([]Item, error) {
	var encoded []byte
	for _, unit := range utf16.Encode([]rune(scanScript)) {
		encoded = binary.LittleEndian.AppendUint16(encoded, unit)
	}
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(encoded))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("scan Start menu: %w", err)
	}
	shortcuts, apps, err := ParseScan(out)
	if err != nil {
		return nil, err
	}
	items := ShortcutItems(shortcuts, func(target string) bool {
		info, err := os.Stat(target)
		return err == nil && !info.IsDir()
	}, os.Getenv)
	return append(items, StoreItems(apps)...), nil
}

const scanScript = `
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
$ErrorActionPreference = 'Stop'
$WarningPreference = 'SilentlyContinue'

$shell = New-Object -ComObject WScript.Shell
$roots = @(
    [Environment]::GetFolderPath('StartMenu')
    [Environment]::GetFolderPath('CommonStartMenu')
)
$shortcuts = @(foreach ($root in $roots) {
    if (!$root) { continue }
    foreach ($file in (Get-ChildItem -LiteralPath $root -Filter '*.lnk' -File -Recurse -ErrorAction SilentlyContinue)) {
        try {
            # CreateShortcut opens the existing link. Only Save would write it.
            $link = $shell.CreateShortcut($file.FullName)
            $target = $link.TargetPath
            $arguments = $link.Arguments
        } catch { continue }

        $company = ''
        if ($target -like '*.exe') {
            try {
                $company = [Diagnostics.FileVersionInfo]::GetVersionInfo($target).CompanyName
            } catch {}
        }

        @{ Name = $file.BaseName; Path = $file.FullName; Target = $target; Args = $arguments; Company = $company }
    }
})
$apps = @(Get-StartApps | ForEach-Object {
    # Packaged AUMIDs contain a package family name and an app ID.
    if ($_.AppID -match '^[^!]+_[a-z0-9]{13}!') {
        @{ Name = $_.Name; AUMID = $_.AppID }
    }
})
[Console]::WriteLine((ConvertTo-Json -InputObject @{ Shortcuts = $shortcuts; Apps = $apps } -Depth 3 -Compress))
`
