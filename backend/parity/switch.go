package parity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const switchStateVersion = 1

// SwitchEntry 保存单个切片的当前目标与上一目标，供观察期回滚。
type SwitchEntry struct {
	Target    string    `json:"target"`
	Previous  string    `json:"previous,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SwitchState 是部署侧的分切片切换真源。默认全部指向 go-table1。
type SwitchState struct {
	Version    int                    `json:"version"`
	Generation uint64                 `json:"generation"`
	Slices     map[string]SwitchEntry `json:"slices"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

// SwitchStore 以原子替换方式持久化切换状态。
type SwitchStore struct {
	Path string
	Now  func() time.Time
}

// Load 读取状态；文件不存在时返回默认 legacy 状态。损坏或未知配置 fail-closed。
func (s SwitchStore) Load() (*SwitchState, error) {
	raw, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return defaultSwitchState(s.now()), nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取切换状态失败: %w", err)
	}
	var state SwitchState
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("切换状态损坏，拒绝启动: %w", err)
	}
	if err := validateSwitchState(&state); err != nil {
		return nil, err
	}
	return &state, nil
}

// Switch 切换单个切片，并记录上一目标。
func (s SwitchStore) Switch(slice, target, reason string) (*SwitchState, error) {
	if !isValidSlice(slice) {
		return nil, fmt.Errorf("未知切片：%s", slice)
	}
	if !validTarget(target) {
		return nil, fmt.Errorf("未知目标：%s", target)
	}
	unlock, err := lockSwitch(s.Path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	state, err := s.Load()
	if err != nil {
		return nil, err
	}
	entry := state.Slices[slice]
	if entry.Target == target {
		return state, nil
	}
	entry.Previous = entry.Target
	entry.Target = target
	entry.Reason = strings.TrimSpace(reason)
	entry.UpdatedAt = s.now()
	state.Slices[slice] = entry
	state.Generation++
	state.UpdatedAt = s.now()
	if err := s.save(state); err != nil {
		return nil, err
	}
	return state, nil
}

// Rollback 将切片恢复到上一目标；没有可回滚目标时拒绝。
func (s SwitchStore) Rollback(slice, reason string) (*SwitchState, error) {
	if !isValidSlice(slice) {
		return nil, fmt.Errorf("未知切片：%s", slice)
	}
	unlock, err := lockSwitch(s.Path)
	if err != nil {
		return nil, err
	}
	defer unlock()
	state, err := s.Load()
	if err != nil {
		return nil, err
	}
	entry := state.Slices[slice]
	if entry.Previous == "" || entry.Previous == entry.Target {
		return nil, fmt.Errorf("切片 %s 没有可回滚目标", slice)
	}
	previous := entry.Previous
	entry.Previous = entry.Target
	entry.Target = previous
	entry.Reason = strings.TrimSpace(reason)
	entry.UpdatedAt = s.now()
	state.Slices[slice] = entry
	state.Generation++
	state.UpdatedAt = s.now()
	if err := s.save(state); err != nil {
		return nil, err
	}
	return state, nil
}

// Resolve 返回切片当前目标。
func (s SwitchStore) Resolve(slice string) (string, error) {
	if !isValidSlice(slice) {
		return "", fmt.Errorf("未知切片：%s", slice)
	}
	state, err := s.Load()
	if err != nil {
		return "", err
	}
	return state.Slices[slice].Target, nil
}

func (s SwitchStore) save(state *SwitchState) error {
	if err := validateSwitchState(state); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	directory := filepath.Dir(s.Path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("创建切换状态目录失败: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".parity-switch-*")
	if err != nil {
		return fmt.Errorf("创建切换状态临时文件失败: %w", err)
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, s.Path); err != nil {
		return fmt.Errorf("替换切换状态失败: %w", err)
	}
	return nil
}

func (s SwitchStore) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func defaultSwitchState(now time.Time) *SwitchState {
	state := &SwitchState{Version: switchStateVersion, Slices: make(map[string]SwitchEntry), UpdatedAt: now}
	for _, slice := range validSlices {
		state.Slices[slice] = SwitchEntry{Target: TargetLegacy, UpdatedAt: now}
	}
	return state
}

func validateSwitchState(state *SwitchState) error {
	if state == nil || state.Version != switchStateVersion {
		return fmt.Errorf("切换状态版本无效，拒绝启动")
	}
	for _, slice := range validSlices {
		entry, ok := state.Slices[slice]
		if !ok || !validTarget(entry.Target) {
			return fmt.Errorf("切换状态缺少切片 %s 或目标无效", slice)
		}
		if entry.Previous != "" && !validTarget(entry.Previous) {
			return fmt.Errorf("切换状态中切片 %s 的上一目标无效", slice)
		}
	}
	for slice := range state.Slices {
		if !isValidSlice(slice) {
			return fmt.Errorf("切换状态包含未知切片：%s", slice)
		}
	}
	return nil
}

func validTarget(target string) bool {
	return target == TargetGoTab || target == TargetLegacy
}

func lockSwitch(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("创建切换状态目录失败: %w", err)
	}
	lockPath := path + ".lock"
	for attempt := 0; attempt < 50; attempt++ {
		file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = os.Remove(lockPath) }, nil
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("创建切换锁失败: %w", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, fmt.Errorf("切换状态正被其他进程占用：%s", lockPath)
}
