package datasource

import (
	"fmt"
	"strings"
)

type ValidationError struct {
	message string
}

func (e *ValidationError) Error() string { return e.message }

func invalid(format string, args ...any) error {
	return &ValidationError{message: fmt.Sprintf(format, args...)}
}

// InvalidRequest 供同进程模块构造可映射为 HTTP 400 的安全校验错误。
func InvalidRequest(format string, args ...any) error {
	return invalid(format, args...)
}

type normalizedWrite struct {
	Name        string
	Description string
	Driver      string
	DSN         string
	Enabled     bool
}

func normalizeWrite(request WriteRequest, registry *DriverRegistry, previous *DataSource) (normalizedWrite, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" || len(name) > 120 {
		return normalizedWrite{}, invalid("数据源名称必须为 1–120 个字符")
	}
	description := strings.TrimSpace(request.Description)
	if len(description) > 2000 {
		return normalizedWrite{}, invalid("数据源说明不能超过 2000 个字符")
	}
	driver := strings.TrimSpace(request.Driver)
	if !registry.Has(driver) {
		return normalizedWrite{}, invalid("不支持的数据源驱动：%s", driver)
	}
	var previousDSN string
	if previous != nil {
		previousDSN = previous.DSN
	}
	dsn := strings.TrimSpace(request.DSN)
	if request.Connection != nil {
		if dsn != "" {
			return normalizedWrite{}, invalid("连接配置不能同时使用 dsn 和 connection")
		}
		built, err := registry.BuildDSN(driver, *request.Connection, previousDSN)
		if err != nil {
			return normalizedWrite{}, err
		}
		dsn = built
	} else if dsn != "" {
		if err := registry.ValidateDSN(driver, dsn); err != nil {
			return normalizedWrite{}, err
		}
	}
	if dsn == "" {
		if previous == nil || previous.Driver != driver {
			return normalizedWrite{}, invalid("请填写数据源连接配置")
		}
		dsn = previous.DSN
	}
	enabled := true
	if request.Enabled != nil {
		enabled = *request.Enabled
	}
	return normalizedWrite{Name: name, Description: description, Driver: driver, DSN: dsn, Enabled: enabled}, nil
}
