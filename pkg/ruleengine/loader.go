package ruleengine

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// LoadRulesFromReader 支持 JSON 或 YAML 自动识别
func LoadRulesFromReader(r io.Reader, format string) ([]Rule, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var rules []Rule
	switch format {
	case "json":
		if err := json.Unmarshal(data, &rules); err != nil {
			return nil, err
		}
	case "yaml", "yml":
		if err := yaml.Unmarshal(data, &rules); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unsupported rules format")
	}
	return rules, nil
}

// LoadRulesFromFile 根据后缀自动识别
func LoadRulesFromFile(path string) ([]Rule, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	format := ""
	if len(path) >= 5 && (path[len(path)-5:] == ".yaml" || path[len(path)-4:] == ".yml") {
		format = "yaml"
	} else {
		format = "json"
	}
	return LoadRulesFromReader(file, format)
}
