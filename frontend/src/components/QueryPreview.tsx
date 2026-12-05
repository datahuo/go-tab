import { useEffect, useState } from 'react';
import { CaretRightOutlined, PlayCircleOutlined, ReloadOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Empty, Space, Statistic, Tag, message } from 'antd';
import type { EngineInfo, Mount, QueryResult } from '../api/types';
import { api } from '../api/client';
import type { EngineDefinition } from '../engines/types';

interface QueryPreviewProps {
  mount?: Mount;
  engine: EngineInfo;
  definition: EngineDefinition;
  disabled: boolean;
  canExecute: boolean;
}

export function QueryPreview({ mount, engine, definition, disabled, canExecute }: QueryPreviewProps) {
  const [result, setResult] = useState<QueryResult>();
  const [loading, setLoading] = useState(false);
  const Renderer = definition.Renderer;

  useEffect(() => setResult(undefined), [mount?.id, mount?.updated_at]);

  const run = async () => {
    if (!mount) {
      return;
    }
    setLoading(true);
    try {
      setResult(await api.query(mount.id));
    } catch (error) {
      setResult(undefined);
      message.error(error instanceof Error ? error.message : '查询失败');
    } finally {
      setLoading(false);
    }
  };

  return (
    <Card
      className="preview-card"
      title={
        <Space align="center" size={10}>
          <PlayCircleOutlined />
          <span>查询预览</span>
          <Tag color={definition.color}>{engine.name}</Tag>
        </Space>
      }
      extra={canExecute ? (
        <Button type="primary" icon={<CaretRightOutlined />} loading={loading} disabled={!mount || disabled} onClick={run}>
          运行查询
        </Button>
      ) : undefined}
    >
      {!mount ? (
        <Empty description="创建或选择一个数据挂载后即可预览" />
      ) : (
        <>
          <Alert
            className="preview-tip"
            type="info"
            showIcon
            message={!canExecute ? '当前账号没有执行数据挂载查询的权限。' : disabled ? '当前配置尚未保存，请先保存后再运行查询。' : `预览使用已保存的「${mount.name}」配置，只读执行 SQL。`}
          />
          {result ? (
            <div className="preview-result">
              <div className="preview-stats">
                <Space size={32}>
                  <Statistic title="返回行数" value={result.rows.length} />
                  <Statistic title="结果列数" value={result.columns.length} />
                  <Tag color={result.truncated ? 'warning' : 'success'}>{result.truncated ? '结果已截断' : '结果完整'}</Tag>
                </Space>
                {canExecute && <Button type="text" icon={<ReloadOutlined />} loading={loading} onClick={run}>重新查询</Button>}
              </div>
              <Renderer config={mount.config} result={result} />
            </div>
          ) : (
            <Empty className="preview-empty" description="点击“运行查询”查看当前挂载的数据" />
          )}
        </>
      )}
    </Card>
  );
}
