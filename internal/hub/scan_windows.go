package hub

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

// Scan collects Start menu shortcuts and packaged apps on Windows.
func Scan(ctx context.Context) ([]Item, error) {
	items, _, err := scanStartMenu(ctx)
	return items, err
}

func scanInventory() ([]Item, []Folder, error) {
	menu, folders, scanErr := scanStartMenu(context.Background())
	items, errs := Collect(
		func() ([]Item, error) { return menu, scanErr },
		scanSteam,
		scanEpic,
	)
	if items == nil && scanErr == nil {
		items = []Item{}
	}
	return items, folders, errors.Join(errs...)
}

func scanStartMenu(ctx context.Context) ([]Item, []Folder, error) {
	var encoded []byte
	for _, unit := range utf16.Encode([]rune(scanScript)) {
		encoded = binary.LittleEndian.AppendUint16(encoded, unit)
	}
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(encoded))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("scan Start menu: %w", err)
	}
	shortcuts, apps, err := ParseScan(out)
	if err != nil {
		return nil, nil, err
	}
	checked := make(map[string]bool)
	exists := func(target string) bool {
		if found, ok := checked[target]; ok {
			return found
		}
		info, err := os.Stat(target)
		checked[target] = err == nil && !info.IsDir()
		return checked[target]
	}
	items := ShortcutItems(shortcuts, exists, os.Getenv)
	return append(items, StoreItems(apps)...), ShortcutFolders(shortcuts, exists, os.Getenv), nil
}

func scanSteam() ([]Item, error) {
	root := registryString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath", registry.QUERY_VALUE)
	if root == "" {
		root = registryString(registry.LOCAL_MACHINE, `Software\Valve\Steam`, "InstallPath", registry.QUERY_VALUE|registry.WOW64_32KEY)
	}
	if !filepath.IsAbs(root) {
		return nil, nil
	}
	paths := []string{root}
	data, readErr := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	if errors.Is(readErr, os.ErrNotExist) {
		readErr = nil
	}
	tokens := acfToken.FindAllString(string(data), -1)
	for i := 0; i+1 < len(tokens); i++ {
		key := acfString(tokens[i])
		if strings.EqualFold(key, "path") || steamAppID.MatchString(key) {
			if folder := acfString(tokens[i+1]); filepath.IsAbs(folder) {
				paths = append(paths, folder)
			}
		}
	}
	var libraries []fs.FS
	seen := make(map[string]bool)
	for _, path := range paths {
		key := strings.ToLower(filepath.Clean(path))
		if !seen[key] {
			libraries = append(libraries, os.DirFS(path))
			seen[key] = true
		}
	}
	items, err := SteamGames(libraries)
	return items, errors.Join(readErr, err)
}

func scanEpic() ([]Item, error) {
	root := registryString(registry.LOCAL_MACHINE, `Software\Epic Games\EpicGamesLauncher`, "AppDataPath", registry.QUERY_VALUE|registry.WOW64_32KEY)
	if !filepath.IsAbs(root) {
		base := os.Getenv("ProgramData")
		if base == "" {
			return nil, nil
		}
		root = filepath.Join(base, "Epic", "EpicGamesLauncher", "Data")
	}
	return EpicGames(os.DirFS(filepath.Join(root, "Manifests")), func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.IsDir()
	})
}

func registryString(root registry.Key, path, name string, access uint32) string {
	key, err := registry.OpenKey(root, path, access)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, _ := key.GetStringValue(name)
	return value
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
$apps = @(try {
    Get-StartApps | ForEach-Object {
        # Packaged AUMIDs contain a package family name and an app ID.
        if ($_.AppID -match '^[^!]+_[a-z0-9]{13}!') {
            @{ Name = $_.Name; AUMID = $_.AppID }
        }
    }
} catch {})
[Console]::WriteLine((ConvertTo-Json -InputObject @{ Shortcuts = $shortcuts; Apps = $apps } -Depth 3 -Compress))
`
