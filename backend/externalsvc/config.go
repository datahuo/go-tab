package externalsvc

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

const (
	configDirName  = "external_services.d"
	configFileName = "external_services.yaml"
	envConfigKey   = "EXTERNAL_SERVICES_CONFIG"
)

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// LoadEnabled 从配置目录或文件加载已启用的外部服务。
//
// 查找顺序：
//  1. 环境变量 EXTERNAL_SERVICES_CONFIG（单文件或目录）
//  2. 工作目录 config/external_services.d/ + config/external_services.yaml
//  3. 可执行文件同级 config/（同上）
//
// 配置都不存在时返回空清单，不报错。多文件按文件名顺序合并；name 重复报错。
func LoadEnabled() (map[string]ExternalService, error) {
	result := make(map[string]ExternalService)
	for _, src := range findConfigSources() {
		data, err := os.ReadFile(src.path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("读取外部服务配置 %s 失败: %w", src.tag, err)
		}
		var cfg Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("解析外部服务配置 %s 失败: %w", src.tag, err)
		}
		for index, svc := range cfg.Services {
			if !svc.Enabled {
				continue
			}
			name := strings.TrimSpace(svc.Name)
			baseURL := strings.TrimSpace(svc.BaseURL)
			if name == "" || baseURL == "" {
				return nil, fmt.Errorf("%s: services[%d]: name 与 base_url 均为必填", src.tag, index)
			}
			if !validName.MatchString(name) {
				return nil, fmt.Errorf("%s: services[%d]: name %q 非法（需小写字母开头，仅含小写字母、数字、连字符，1-64 字符）", src.tag, index, name)
			}
			parsed, err := url.Parse(baseURL)
			if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return nil, fmt.Errorf("%s: services[%d]: base_url %q 非法（需为 http(s) 绝对地址）", src.tag, index, baseURL)
			}
			if existing, duplicated := result[name]; duplicated {
				return nil, fmt.Errorf("%s: services[%d]: name 重复 %q（已在 base_url=%q 中定义）", src.tag, index, name, existing.BaseURL)
			}
			svc.Name = name
			svc.BaseURL = baseURL
			if svc.DisplayName == "" {
				svc.DisplayName = name
			}
			result[name] = svc
		}
	}
	return result, nil
}

type configSource struct {
	path string
	tag  string
}

func findConfigSources() []configSource {
	if fromEnv := strings.TrimSpace(os.Getenv(envConfigKey)); fromEnv != "" {
		return sourcesAt(fromEnv)
	}
	if cwd, err := os.Getwd(); err == nil {
		if sources := sourcesInConfigDir(filepath.Join(cwd, "config")); len(sources) > 0 {
			return sources
		}
	}
	if exePath, err := os.Executable(); err == nil {
		if sources := sourcesInConfigDir(filepath.Join(filepath.Dir(exePath), "config")); len(sources) > 0 {
			return sources
		}
	}
	return nil
}

func sourcesInConfigDir(configDir string) []configSource {
	var out []configSource
	dir := filepath.Join(configDir, configDirName)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		out = append(out, sourcesAt(dir)...)
	}
	file := filepath.Join(configDir, configFileName)
	if info, err := os.Stat(file); err == nil && !info.IsDir() {
		out = append(out, configSource{path: file, tag: configFileName})
	}
	return out
}

func sourcesAt(path string) []configSource {
	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		var files []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.Contains(name, ".example.") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".yaml" && ext != ".yml" {
				continue
			}
			files = append(files, name)
		}
		sort.Strings(files)
		out := make([]configSource, 0, len(files))
		for _, name := range files {
			out = append(out, configSource{path: filepath.Join(path, name), tag: name})
		}
		return out
	}
	return []configSource{{path: path, tag: filepath.Base(path)}}
}
