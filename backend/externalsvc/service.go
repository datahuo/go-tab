package externalsvc

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Service 提供外部服务的发现与健康检查。
type Service struct {
	services map[string]ExternalService
	client   *http.Client
}

// Options 是 NewService 的配置。
type Options struct {
	// Services 是已加载的服务清单；为空时从配置目录加载。
	Services map[string]ExternalService
	// HTTPClient 是健康检查使用的 HTTP 客户端；为空时使用默认客户端。
	HTTPClient *http.Client
	// HealthTimeout 是单次健康检查的超时时间；为空时使用 3 秒。
	HealthTimeout time.Duration
}

// NewService 创建外部服务。services 为空时从配置目录加载。
func NewService(options Options) (*Service, error) {
	services := options.Services
	if services == nil {
		loaded, err := LoadEnabled()
		if err != nil {
			return nil, err
		}
		services = loaded
	}
	client := options.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	if options.HealthTimeout > 0 {
		client.Timeout = options.HealthTimeout
	}
	return &Service{services: services, client: client}, nil
}

// Services 返回所有已启用的外部服务列表（按名称排序），不包含 token。
func (s *Service) Services() []ExternalService {
	names := make([]string, 0, len(s.services))
	for name := range s.services {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]ExternalService, 0, len(names))
	for _, name := range names {
		svc := s.services[name]
		svc.Token = ""
		out = append(out, svc)
	}
	return out
}

// Get 返回指定名称的服务（不包含 token）。
func (s *Service) Get(name string) (ExternalService, bool) {
	svc, ok := s.services[name]
	if !ok {
		return ExternalService{}, false
	}
	svc.Token = ""
	return svc, true
}

// Health 检查指定服务的健康状态。
func (s *Service) Health(name string) (HealthResult, error) {
	svc, ok := s.services[name]
	if !ok {
		return HealthResult{}, ErrServiceNotFound
	}
	healthPath := svc.HealthPath
	if healthPath == "" {
		healthPath = "/health"
	}
	target := svc.BaseURL
	// 拼接 base_url 与 health_path，避免双斜杠。
	if strings.HasSuffix(target, "/") && strings.HasPrefix(healthPath, "/") {
		target = strings.TrimSuffix(target, "/") + healthPath
	} else if !strings.HasSuffix(target, "/") && !strings.HasPrefix(healthPath, "/") {
		target = target + "/" + healthPath
	} else {
		target = target + healthPath
	}

	result := HealthResult{Name: name}
	ctx, cancel := context.WithTimeout(context.Background(), s.client.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		result.Message = err.Error()
		return result, nil
	}
	if svc.Token != "" {
		req.Header.Set("X-External-Token", svc.Token)
	}
	start := time.Now()
	resp, err := s.client.Do(req)
	latency := time.Since(start).Milliseconds()
	result.Latency = latency
	if err != nil {
		result.Message = err.Error()
		return result, nil
	}
	defer func() { _ = resp.Body.Close() }()
	result.Status = resp.StatusCode
	result.Healthy = resp.StatusCode >= 200 && resp.StatusCode < 300
	if !result.Healthy {
		result.Message = http.StatusText(resp.StatusCode)
	}
	return result, nil
}

// ErrServiceNotFound 表示请求的外部服务不存在。
var ErrServiceNotFound = errors.New("外部服务不存在")
