//go:build !windows

package appconfig

import (
	"os"
	"sync"
)

func readConfigFile(path string) ([]byte, error) { return os.ReadFile(path) }

var configMu sync.Mutex

func lockConfig(string) (func(), error) {
	configMu.Lock()
	return configMu.Unlock, nil
}
