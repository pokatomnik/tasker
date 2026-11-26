package paths

import (
	"os"
	"path"
)

func DefaultConfigPath() (string, error) {
	homePath, err := os.UserHomeDir()
	if err != nil {
		return "", nil
	}

	return path.Join(homePath, ".config", "tasker", "config.yaml"), nil
}
