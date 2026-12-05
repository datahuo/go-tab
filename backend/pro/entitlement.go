package pro

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const EnvName = "GO_TAB_PRO_ENTITLEMENT"

// Entitlement 是部署侧显式授权开关；不包含密钥，也不伪装成密码学许可证。
type Entitlement struct {
	Product   string    `json:"product"`
	Features  []string  `json:"features"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Load 读取授权环境变量。未配置时返回零值，调用方保持开源行为。
func Load() (Entitlement, error) {
	return LoadAt(os.Getenv(EnvName), time.Now())
}

// LoadAt 校验产品、功能清单和有效期；任何已配置但非法的授权都 fail-closed。
func LoadAt(raw string, now time.Time) (Entitlement, error) {
	if strings.TrimSpace(raw) == "" {
		return Entitlement{}, nil
	}
	var entitlement Entitlement
	if err := json.Unmarshal([]byte(raw), &entitlement); err != nil {
		return Entitlement{}, fmt.Errorf("pro 授权配置损坏: %w", err)
	}
	if entitlement.Product != "go-tab-pro" {
		return Entitlement{}, errors.New("pro 授权产品无效")
	}
	if len(entitlement.Features) == 0 {
		return Entitlement{}, errors.New("pro 授权功能清单为空")
	}
	if entitlement.ExpiresAt.IsZero() || !entitlement.ExpiresAt.After(now) {
		return Entitlement{}, errors.New("pro 授权已过期")
	}
	return entitlement, nil
}

// Allows 判断授权是否显式包含功能。
func (e Entitlement) Allows(feature string) bool {
	for _, candidate := range e.Features {
		if candidate == feature {
			return true
		}
	}
	return false
}

// Enabled 报告是否已加载有效授权；零值表示开源模式。
func (e Entitlement) Enabled() bool { return e.Product != "" }

// Require 校验当前授权是否覆盖全部功能，缺失时拒绝装配。
func (e Entitlement) Require(features ...string) error {
	if !e.Enabled() {
		return errors.New("pro 未授权")
	}
	for _, feature := range features {
		if strings.TrimSpace(feature) == "" || !e.Allows(feature) {
			return fmt.Errorf("pro 授权缺少功能：%s", feature)
		}
	}
	return nil
}
