import { useCallback, useEffect, useState } from 'react';
import { Button, Card, Col, Empty, Row, Space, Tag, Typography, message } from 'antd';
import { api } from '../../api/client';
import type { AuthIdentity, ExternalService, ExternalServiceHealth } from '../../api/types';

interface Props {
  identity: AuthIdentity;
}

export function ExternalServicesPage({ identity }: Props) {
  const [services, setServices] = useState<ExternalService[]>([]);
  const [health, setHealth] = useState<Record<string, ExternalServiceHealth>>({});
  const [loading, setLoading] = useState(true);
  const [checking, setChecking] = useState(false);

  const loadServices = useCallback(async () => {
    setLoading(true);
    try {
      const result = await api.externalServices();
      setServices(result.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载外部服务失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const checkAllHealth = useCallback(async () => {
    setChecking(true);
    const results: Record<string, ExternalServiceHealth> = {};
    for (const svc of services) {
      try {
        const result = await api.externalServiceHealth(svc.name);
        results[svc.name] = result;
      } catch (error) {
        results[svc.name] = {
          name: svc.name,
          healthy: false,
          status: 0,
          latency_ms: 0,
          message: error instanceof Error ? error.message : '健康检查失败',
        };
      }
    }
    setHealth(results);
    setChecking(false);
  }, [services]);

  const checkHealth = useCallback(async (name: string) => {
    try {
      const result = await api.externalServiceHealth(name);
      setHealth((prev) => ({ ...prev, [name]: result }));
    } catch (error) {
      setHealth((prev) => ({
        ...prev,
        [name]: {
          name,
          healthy: false,
          status: 0,
          latency_ms: 0,
          message: error instanceof Error ? error.message : '健康检查失败',
        },
      }));
    }
  }, []);

  useEffect(() => {
    void loadServices();
  }, [loadServices]);

  const buildEntryUrl = (svc: ExternalService, path: string) => {
    const base = svc.base_url.endsWith('/') ? svc.base_url.slice(0, -1) : svc.base_url;
    const p = path.startsWith('/') ? path : `/${path}`;
    return base + p;
  };

  return (
    <main className="datasource-page">
      <div className="datasource-page-inner">
        <div className="form-heading">
          <div>
            <Typography.Title level={2} className="form-title">外部服务</Typography.Title>
            <Typography.Text type="secondary">
              通用外部服务接线：配置驱动的服务发现、健康检查与入口。未配置任何服务时此处为空，不影响其他功能。
            </Typography.Text>
          </div>
          <Tag>{identity.display_name}</Tag>
        </div>

        <Row gutter={[16, 16]}>
          <Col span={24}>
            <Space>
              <Button onClick={() => void loadServices()} loading={loading}>刷新</Button>
              <Button onClick={() => void checkAllHealth()} loading={checking} disabled={services.length === 0}>
                全部健康检查
              </Button>
            </Space>
          </Col>
        </Row>

        {services.length === 0 && !loading ? (
          <Card className="form-card">
            <Empty
              description="未配置外部服务"
              image={Empty.PRESENTED_IMAGE_SIMPLE}
            >
              <Typography.Text type="secondary">
                在 <code>config/external_services.d/*.yaml</code> 中添加服务配置后刷新即可。
              </Typography.Text>
            </Empty>
          </Card>
        ) : (
          <Row gutter={[16, 16]}>
            {services.map((svc) => {
              const h = health[svc.name];
              return (
                <Col xs={24} md={12} lg={8} key={svc.name}>
                  <Card
                    className="form-card"
                    title={
                      <Space>
                        <Typography.Text strong>{svc.display_name}</Typography.Text>
                        <Tag>{svc.name}</Tag>
                      </Space>
                    }
                    extra={
                      h ? (
                        <Tag color={h.healthy ? 'green' : 'red'}>
                          {h.healthy ? '健康' : '异常'} {h.status > 0 ? `(${h.status})` : ''} {h.latency_ms > 0 ? `${h.latency_ms}ms` : ''}
                        </Tag>
                      ) : null
                    }
                  >
                    <div style={{ marginBottom: 12 }}>
                      <Typography.Text type="secondary">{svc.description || '—'}</Typography.Text>
                    </div>
                    <div style={{ marginBottom: 12 }}>
                      <Typography.Text type="secondary">地址：</Typography.Text>
                      <Typography.Text copyable={{ text: svc.base_url }}>{svc.base_url}</Typography.Text>
                    </div>
                    {svc.capabilities.length > 0 && (
                      <div style={{ marginBottom: 12 }}>
                        <Space wrap>
                          {svc.capabilities.map((cap) => (
                            <Tag key={cap}>{cap}</Tag>
                          ))}
                        </Space>
                      </div>
                    )}
                    {svc.entry_points.length > 0 && (
                      <div style={{ marginBottom: 12 }}>
                        <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 8 }}>入口：</Typography.Text>
                        <Space wrap>
                          {svc.entry_points.map((ep) => (
                            <Button
                              key={ep.label}
                              type="link"
                              href={buildEntryUrl(svc, ep.path)}
                              target="_blank"
                              rel="noopener noreferrer"
                              size="small"
                            >
                              {ep.label}
                            </Button>
                          ))}
                        </Space>
                      </div>
                    )}
                    <Space>
                      <Button size="small" onClick={() => void checkHealth(svc.name)}>健康检查</Button>
                    </Space>
                    {h && !h.healthy && h.message && (
                      <div style={{ marginTop: 8 }}>
                        <Typography.Text type="danger" style={{ fontSize: 12 }}>{h.message}</Typography.Text>
                      </div>
                    )}
                  </Card>
                </Col>
              );
            })}
          </Row>
        )}

        <Space style={{ marginTop: 16 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            外部服务配置仅在服务端加载；共享密钥（token）不会出现在 API 响应、日志或审计中。核心不代理外部服务请求，反向代理能力由独立模块提供。
          </Typography.Text>
        </Space>
      </div>
    </main>
  );
}
