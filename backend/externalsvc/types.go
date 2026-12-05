// Package externalsvc 提供通用外部服务的配置加载、发现与健康检查。
//
// 它不认识任何具体业务产品：服务名称、地址、健康端点和入口全部来自独立配置。
// 是否启用、目标地址、共享密钥全部来自 external_services.d/*.yaml 配置目录。
//
// 配置都不存在时返回空清单，调用方不注册任何路由，主后端对外部服务零感知。
package externalsvc

// ExternalService 是一个已配置的外部服务。Token 字段仅服务端持有，永不序列化到 API 响应。
type ExternalService struct {
	Name         string       `yaml:"name" json:"name"`
	DisplayName  string       `yaml:"display_name" json:"display_name"`
	Description  string       `yaml:"description" json:"description"`
	BaseURL      string       `yaml:"base_url" json:"base_url"`
	Enabled      bool         `yaml:"enabled" json:"enabled"`
	HealthPath   string       `yaml:"health_path" json:"health_path"`
	Icon         string       `yaml:"icon" json:"icon"`
	Capabilities []string     `yaml:"capabilities" json:"capabilities"`
	EntryPoints  []EntryPoint `yaml:"entry_points" json:"entry_points"`
	Token        string       `yaml:"token" json:"-"`
}

// EntryPoint 是外部服务暴露给管理台的一个 UI 入口。
type EntryPoint struct {
	Label       string `yaml:"label" json:"label"`
	Path        string `yaml:"path" json:"path"`
	Description string `yaml:"description" json:"description"`
}

// Config 单个配置文件的顶层结构。
type Config struct {
	Services []ExternalService `yaml:"services"`
}

// HealthResult 是一次健康检查的结果。
type HealthResult struct {
	Name    string `json:"name"`
	Healthy bool   `json:"healthy"`
	Status  int    `json:"status"`
	Latency int64  `json:"latency_ms"`
	Message string `json:"message"`
}
