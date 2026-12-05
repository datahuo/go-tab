import { useEffect, useState } from 'react';
import { Form, Input, InputNumber, Modal, Select, Switch, message } from 'antd';
import { api } from '../api/client';
import type { DataSource, DataSourceConnection, DataSourceDriver, DataSourceWriteRequest } from '../api/types';

type FormValues = Omit<DataSourceWriteRequest, 'enabled' | 'connection'> & {
  enabled: boolean;
  connection: DataSourceConnection;
};

interface Props {
  open: boolean;
  source?: DataSource;
  drivers: DataSourceDriver[];
  onCancel: () => void;
  onSaved: (source: DataSource) => void;
}

export function DataSourceFormModal({ open, source, drivers, onCancel, onSaved }: Props) {
  const [form] = Form.useForm<FormValues>();
  const [saving, setSaving] = useState(false);
  const driverID = Form.useWatch('driver', form);
  const driver = drivers.find((item) => item.id === driverID);

  useEffect(() => {
    if (!open) return;
    form.resetFields();
    form.setFieldsValue(source
      ? { name: source.name, description: source.description, driver: source.driver, enabled: source.enabled, connection: {} }
      : { name: '', description: '', driver: drivers[0]?.id, enabled: true, connection: {} });
  }, [open, source, drivers, form]);

  const save = async () => {
    try {
      const values = await form.validateFields();
      setSaving(true);
      const body: DataSourceWriteRequest = {
        name: values.name.trim(), description: values.description?.trim() ?? '',
        driver: values.driver, enabled: values.enabled, connection: values.connection,
      };
      const saved = source ? await api.updateDataSource(source.id, body) : await api.createDataSource(body);
      message.success(source ? '数据源已更新' : '数据源已创建');
      onSaved(saved);
    } catch (error) {
      if (error instanceof Error) message.error(error.message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal title={source ? '编辑数据源' : '新建数据源'} open={open} onOk={() => void save()} onCancel={onCancel}
      confirmLoading={saving} okText="保存" cancelText="取消" destroyOnHidden>
      <Form form={form} layout="vertical" initialValues={{ enabled: true, connection: {} }}>
        <Form.Item name="name" label="名称" rules={[{ required: true, whitespace: true, max: 120, message: '请输入 1–120 个字符的名称' }]}>
          <Input placeholder="例如：本地分析库" maxLength={120} />
        </Form.Item>
        <Form.Item name="description" label="说明" rules={[{ max: 2000 }]}>
          <Input.TextArea rows={2} placeholder="用途或维护说明" maxLength={2000} />
        </Form.Item>
        <Form.Item name="driver" label="驱动" rules={[{ required: true }]}>
          <Select options={drivers.map((item) => ({ value: item.id, label: item.name }))} onChange={() => form.setFieldValue('connection', {})} />
        </Form.Item>
        {driver?.connection_fields.map((field) => (
          <Form.Item key={field.name} name={['connection', field.name]} label={field.label}
            extra={source ? '留空保留原值' : undefined}
            rules={[{ required: !source && field.required, message: `请输入${field.label}` }]}>
            {field.type === 'password'
              ? <Input.Password autoComplete="new-password" placeholder={source ? '留空保留原密码' : field.placeholder} />
              : field.type === 'number'
                ? <InputNumber min={1} max={65535} placeholder={field.placeholder} style={{ width: '100%' }} />
                : <Input autoComplete="off" placeholder={field.placeholder} />}
          </Form.Item>
        ))}
        <Form.Item name="enabled" label="启用" valuePropName="checked">
          <Switch checkedChildren="启用" unCheckedChildren="停用" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
