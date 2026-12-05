package parity

import (
	"encoding/json"
	"fmt"
	"os"
)

// LoadSuite 读取并校验 JSON 契约夹具。
func LoadSuite(path string) (Suite, error) {
	var suite Suite
	raw, err := os.ReadFile(path)
	if err != nil {
		return Suite{}, fmt.Errorf("读取契约夹具失败: %w", err)
	}
	if err := json.Unmarshal(raw, &suite); err != nil {
		return Suite{}, fmt.Errorf("解析契约夹具失败: %w", err)
	}
	if err := ValidateSuite(suite); err != nil {
		return Suite{}, err
	}
	return suite, nil
}
