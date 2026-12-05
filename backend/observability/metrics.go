// Package observability 提供 request id、访问日志、健康状态和轻量 Prometheus 指标。
package observability

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type metricKey struct {
	name   string
	method string
	route  string
	status string
}

// Metrics 保存进程内 HTTP 计数与数据库就绪状态，不存储请求参数或用户凭据。
type Metrics struct {
	mu      sync.Mutex
	counts  map[metricKey]uint64
	dbUp    float64
	started time.Time
}

func NewMetrics() *Metrics {
	return &Metrics{counts: make(map[metricKey]uint64), started: time.Now().UTC()}
}

func (m *Metrics) Observe(method, route string, status int) {
	if route == "" {
		route = "unmatched"
	}
	key := metricKey{name: "go_tab_http_requests_total", method: method, route: route, status: strconv.Itoa(status)}
	m.mu.Lock()
	m.counts[key]++
	m.mu.Unlock()
}

func (m *Metrics) SetDatabaseUp(up bool) {
	value := float64(0)
	if up {
		value = 1
	}
	m.mu.Lock()
	m.dbUp = value
	m.mu.Unlock()
}

func (m *Metrics) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		m.mu.Lock()
		dbUp := m.dbUp
		started := m.started
		counts := make(map[metricKey]uint64, len(m.counts))
		for key, value := range m.counts {
			counts[key] = value
		}
		m.mu.Unlock()

		keys := make([]metricKey, 0, len(counts))
		for key := range counts {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].name != keys[j].name {
				return keys[i].name < keys[j].name
			}
			if keys[i].method != keys[j].method {
				return keys[i].method < keys[j].method
			}
			if keys[i].route != keys[j].route {
				return keys[i].route < keys[j].route
			}
			return keys[i].status < keys[j].status
		})

		var body strings.Builder
		body.WriteString("# HELP go_tab_http_requests_total Total HTTP requests by route template and status.\n")
		body.WriteString("# TYPE go_tab_http_requests_total counter\n")
		for _, key := range keys {
			fmt.Fprintf(&body, "%s{method=%q,route=%q,status=%q} %d\n", key.name, key.method, key.route, key.status, counts[key])
		}
		body.WriteString("# HELP go_tab_database_up Database readiness state (1 ready, 0 not ready).\n")
		body.WriteString("# TYPE go_tab_database_up gauge\n")
		fmt.Fprintf(&body, "go_tab_database_up %d\n", int64(dbUp))
		body.WriteString("# HELP go_tab_uptime_seconds Process uptime in seconds.\n")
		body.WriteString("# TYPE go_tab_uptime_seconds gauge\n")
		fmt.Fprintf(&body, "go_tab_uptime_seconds %d\n", int64(time.Since(started).Seconds()))
		c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		c.String(http.StatusOK, body.String())
	}
}
