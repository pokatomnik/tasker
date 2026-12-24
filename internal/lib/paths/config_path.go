package paths

import (
	"os"
	"path/filepath"
)

const taskerFname = ".tasker"

func configFileExists(p string) (string, bool) {
	filePath := filepath.Join(p, taskerFname)
	fi, err := os.Stat(filePath)

	if err == nil && !fi.IsDir() {
		return filePath, true
	}

	return "", false
}

func recursiveConfigPath(startAbsoluteDir string) (string, bool) {
	dir := filepath.Clean(startAbsoluteDir)
	for {
		if p, exists := configFileExists(dir); exists {
			return p, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func defaultConfigPath() (string, error) {
	homePath, err := os.UserHomeDir()
	if err != nil {
		return "", nil
	}

	return filepath.Join(homePath, ".config", "tasker", "config.yaml"), nil
}

func CurrentConfigPath() (string, error) {
	currentDir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	if recursivePath, exists := recursiveConfigPath(currentDir); exists {
		return recursivePath, nil
	}

	return defaultConfigPath()
}
