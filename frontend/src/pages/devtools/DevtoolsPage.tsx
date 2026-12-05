import { useCallback, useEffect, useState } from 'react';
import { Card, Col, Descriptions, Row, Space, Table, Tag, Typography, message } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { api } from '../../api/client';
import type { AuthIdentity, DevtoolsColumnInfo, DevtoolsRuntimeInfo, DevtoolsTableInfo } from '../../api/types';

interface Props {
  identity: AuthIdentity;
}

export function DevtoolsPage({ identity }: Props) {
  const [runtime, setRuntime] = useState<DevtoolsRuntimeInfo>();
  const [tables, setTables] = useState<DevtoolsTableInfo[]>([]);
  const [columns, setColumns] = useState<DevtoolsColumnInfo[]>([]);
  const [selectedTable, setSelectedTable] = useState<string>();
  const [loading, setLoading] = useState(true);
  const [columnsLoading, setColumnsLoading] = useState(false);

  const loadRuntime = useCallback(async () => {
    try {
      const info = await api.devtoolsRuntime();
      setRuntime(info);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载运行时信息失败');
    }
  }, []);

  const loadTables = useCallback(async () => {
    setLoading(true);
    try {
      const result = await api.devtoolsTables();
      setTables(result.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载表清单失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadColumns = useCallback(async (table: string) => {
    setColumnsLoading(true);
    setSelectedTable(table);
    try {
      const result = await api.devtoolsColumns(table);
      setColumns(result.items);
    } catch (error) {
      message.error(error instanceof Error ? error.message : '加载列清单失败');
      setColumns([]);
    } finally {
      setColumnsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadRuntime();
    void loadTables();
  }, [loadRuntime, loadTables]);

  const formatUptime = (seconds: number) => {
    const days = Math.floor(seconds / 86400);
    const hours = Math.floor((seconds % 86400) / 3600);
    const minutes = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;
    const parts: string[] = [];
    if (days > 0) parts.push(`${days}天`);
    if (hours > 0 || days > 0) parts.push(`${hours}时`);
    if (minutes > 0 || hours > 0 || days > 0) parts.push(`${minutes}分`);
    parts.push(`${secs}秒`);
    return parts.join(' ');
  };

  const tableColumns: ColumnsType<DevtoolsTableInfo> = [
    { title: '名称', dataIndex: 'name', key: 'name' },
    {
      title: '类型',
      dataIndex: 'type',
      key: 'type',
      width: 100,
      render: (type: string) => <Tag color={type === 'view' ? 'blue' : 'green'}>{type === 'view' ? '视图' : '表'}</Tag>,
    },
    { title: '估算行数', dataIndex: 'rows', key: 'rows', width: 120, render: (rows: number) => rows.toLocaleString() },
  ];

  const columnColumns: ColumnsType<DevtoolsColumnInfo> = [
    { title: '列名', dataIndex: 'name', key: 'name' },
    { title: '类型', dataIndex: 'type', key: 'type', width: 140 },
    {
      title: '可空',
      dataIndex: 'nullable',
      key: 'nullable',
      width: 80,
      render: (nullable: boolean) => (nullable ? <Tag>是</Tag> : <Tag color="orange">否</Tag>),
    },
    { title: '默认值', dataIndex: 'default_value', key: 'default_value', width: 140, render: (value: string) => value || '—' },
    {
      title: '主键',
      dataIndex: 'primary_key',
      key: 'primary_key',
      width: 80,
      render: (pk: number) => (pk > 0 ? <Tag color="gold">PK#{pk}</Tag> : '—'),
    },
    { title: '注释', dataIndex: 'comment', key: 'comment', render: (comment: string) => comment || '—' },
  ];

  return (
    <main className="datasource-page">
      <div className="datasource-page-inner">
        <div className="form-heading">
          <div>
            <Typography.Title level={2} className="form-title">开发者工具</Typography.Title>
            <Typography.Text type="secondary">只读诊断：运行时环境与元数据库 Schema。所有写操作仍需通过命令行显式执行。</Typography.Text>
          </div>
          <Tag>{identity.display_name}</Tag>
        </div>

        <Row gutter={[20, 20]}>
          <Col xs={24}>
            <Card className="form-card" title="运行时信息" loading={!runtime}>
              {runtime && (
                <Descriptions column={{ xs: 1, sm: 2, lg: 3 }} bordered size="small">
                  <Descriptions.Item label="版本">{runtime.version}</Descriptions.Item>
                  <Descriptions.Item label="Go 版本">{runtime.go_version}</Descriptions.Item>
                  <Descriptions.Item label="Schema 版本">{runtime.schema_version}</Descriptions.Item>
                  <Descriptions.Item label="操作系统">{runtime.os}</Descriptions.Item>
                  <Descriptions.Item label="架构">{runtime.arch}</Descriptions.Item>
                  <Descriptions.Item label="进程 ID">{runtime.pid}</Descriptions.Item>
                  <Descriptions.Item label="启动时间">{runtime.started_at}</Descriptions.Item>
                  <Descriptions.Item label="运行时长">{formatUptime(runtime.uptime_seconds)}</Descriptions.Item>
                  <Descriptions.Item label="数据库驱动">{runtime.database_driver}</Descriptions.Item>
                  <Descriptions.Item label="数据库目标" span={2}>{runtime.database_target}</Descriptions.Item>
                </Descriptions>
              )}
            </Card>
          </Col>

          <Col xs={24} lg={10}>
            <Card className="form-card" title="元数据库表与视图" loading={loading}>
              <Table<DevtoolsTableInfo>
                rowKey="name"
                dataSource={tables}
                size="small"
                pagination={{ pageSize: 12 }}
                columns={tableColumns}
                onRow={(record) => ({
                  onClick: () => loadColumns(record.name),
                  style: { cursor: 'pointer' },
                })}
              />
            </Card>
          </Col>

          <Col xs={24} lg={14}>
            <Card
              className="form-card"
              title={selectedTable ? `列清单：${selectedTable}` : '列清单'}
              loading={columnsLoading}
            >
              {selectedTable ? (
                <Table<DevtoolsColumnInfo>
                  rowKey="name"
                  dataSource={columns}
                  size="small"
                  pagination={false}
                  columns={columnColumns}
                />
              ) : (
                <Typography.Text type="secondary">点击左侧表或视图查看列定义。</Typography.Text>
              )}
            </Card>
          </Col>
        </Row>

        <Space style={{ marginTop: 16 }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            开发者工具仅提供只读诊断视图，不执行任何写操作。敏感凭据（DSN、密码、Token）不会出现在响应或日志中。
          </Typography.Text>
        </Space>
      </div>
    </main>
  );
}
