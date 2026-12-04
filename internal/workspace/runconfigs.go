package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// RunConfiguration is a named project command kept independently for each
// workspace. Commands run in the project environment through the Core.
type RunConfiguration struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	Test    bool   `json:"test,omitempty"`
}

type RunConfigurationStore map[string][]RunConfiguration

func LoadRunConfigurations(path string) (RunConfigurationStore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var store RunConfigurationStore
	err = json.Unmarshal(data, &store)
	return store, err
}

func SaveRunConfigurations(path string, store RunConfigurationStore) error {
	return saveJSON(path, store)
}

func (s RunConfigurationStore) Put(root string, config RunConfiguration) error {
	config.Name = strings.TrimSpace(config.Name)
	config.Command = strings.TrimSpace(config.Command)
	if config.Name == "" || config.Command == "" {
		return fmt.Errorf("请输入配置名称和命令")
	}
	items := s[root]
	for i := range items {
		if strings.EqualFold(items[i].Name, config.Name) {
			items[i] = config
			s[root] = items
			return nil
		}
	}
	s[root] = append(items, config)
	return nil
}
