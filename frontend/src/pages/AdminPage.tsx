import { useCallback, useEffect, useState } from 'react';
import { PlusOutlined } from '@ant-design/icons';
import { Alert, Button, Card, Col, Form, Input, Modal, Row, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { api } from '../api/client';
import type { AuthIdentity, AuthPermission, AuthRole, AuthUser } from '../api/types';

interface Props { identity: AuthIdentity }
interface RoleGrant { permission_id: number; resource_type: string; resource_id: number }

export function AdminPage({ identity }: Props) {
  const [users, setUsers] = useState<AuthUser[]>([]);
  const [roles, setRoles] = useState<AuthRole[]>([]);
  const [permissions, setPermissions] = useState<AuthPermission[]>([]);
  const [loading, setLoading] = useState(true);
  const [userEditor, setUserEditor] = useState<AuthUser | 'new'>();
  const [roleEditor, setRoleEditor] = useState<AuthRole | 'new'>();
  const [userForm] = Form.useForm();
  const [roleForm] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [userResult, roleResult, permissionResult] = await Promise.all([api.users(), api.roles(), api.permissions()]);
      setUsers(userResult.items); setRoles(roleResult.items); setPermissions(permissionResult.items);
    } catch (error) { message.error(error instanceof Error ? error.message : '加载权限管理失败'); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);

  const editUser = (user?: AuthUser) => {
    setUserEditor(user ?? 'new');
    userForm.setFieldsValue(user ? { ...user, password: '' } : { username: '', display_name: '', password: '', enabled: true, role_ids: [] });
  };
  const editRole = (role?: AuthRole) => {
    setRoleEditor(role ?? 'new');
    roleForm.setFieldsValue(role ? { code: role.code, name: role.name, description: role.description, grants: JSON.stringify(role.permissions, null, 2) } : { code: '', name: '', description: '', grants: '[]' });
  };
  const saveUser = async () => {
    try {
      const values = await userForm.validateFields();
      setSaving(true);
      if (!userEditor) return;
      if (userEditor === 'new') await api.createUser(values); else await api.updateUser(userEditor.id, values);
      message.success('用户已保存'); setUserEditor(undefined); await load();
    } catch (error) { if (error instanceof Error) message.error(error.message); }
    finally { setSaving(false); }
  };
  const saveRole = async () => {
    try {
      const values = await roleForm.validateFields();
      const grants = JSON.parse(values.grants) as RoleGrant[];
      const body = { code: values.code, name: values.name, description: values.description ?? '', permissions: grants };
      setSaving(true);
      if (!roleEditor) return;
      if (roleEditor === 'new') await api.createRole(body); else await api.updateRole(roleEditor.id, body);
      message.success('角色已保存'); setRoleEditor(undefined); await load();
    } catch (error) { message.error(error instanceof Error ? error.message : '保存角色失败'); }
    finally { setSaving(false); }
  };
  const grantPreset = (type: 'viewer' | 'editor') => {
    const codes = type === 'viewer' ? ['datasource.read', 'query.read', 'query.execute', 'mount.read', 'mount.execute'] : [...['datasource.read', 'query.read', 'query.execute', 'mount.read', 'mount.execute'], 'datasource.write', 'query.write', 'mount.write'];
    roleForm.setFieldValue('grants', JSON.stringify(codes.map((code) => ({ permission_id: permissions.find((item) => item.code === code)?.id, resource_type: '', resource_id: 0 })), null, 2));
  };

  return <main className="datasource-page"><div className="datasource-page-inner">
    <div className="form-heading"><div><Typography.Title level={2} className="form-title">用户与权限</Typography.Title><Typography.Text type="secondary">角色是权限码的分组；资源级授权最终由后端逐请求校验。</Typography.Text></div>
      <Tag>{identity.display_name}</Tag></div>
    <Alert type="warning" showIcon message="最后一位管理员保护" description="不能停用自己或移除自己的管理权限来锁定系统。修改角色或用户后，相关用户重新登录以获得最新权限。" className="datasource-alert" />
    <Row gutter={[20, 20]}>
      <Col xs={24} xl={12}><Card className="form-card" title="用户" loading={loading} extra={<Button type="primary" icon={<PlusOutlined />} onClick={() => editUser()}>新建用户</Button>}>
        <Table<AuthUser> rowKey="id" dataSource={users} size="small" pagination={{ pageSize: 8 }} scroll={{ x: 560 }} columns={[
          { title: '用户名', dataIndex: 'username' }, { title: '显示名称', dataIndex: 'display_name' },
          { title: '角色 ID', dataIndex: 'role_ids', render: (ids: number[]) => ids.join(', ') || '—' },
          { title: '状态', dataIndex: 'enabled', render: (enabled: boolean) => <Tag color={enabled ? 'success' : 'default'}>{enabled ? '启用' : '停用'}</Tag> },
          { title: '操作', render: (_, user) => <Button size="small" onClick={() => editUser(user)}>编辑</Button> },
        ]} />
      </Card></Col>
      <Col xs={24} xl={12}><Card className="form-card" title="角色" loading={loading} extra={<Button type="primary" icon={<PlusOutlined />} onClick={() => editRole()}>新建角色</Button>}>
        <Table<AuthRole> rowKey="id" dataSource={roles} size="small" pagination={{ pageSize: 8 }} columns={[
          { title: '代码', dataIndex: 'code' }, { title: '名称', dataIndex: 'name' },
          { title: '操作', render: (_, role) => role.code === 'admin' ? <Tag>系统内置</Tag> : <Button size="small" onClick={() => editRole(role)}>编辑</Button> },
        ]} />
      </Card></Col>
    </Row>
    <Card className="form-card" title="权限码目录" style={{ marginTop: 20 }}><Space wrap>{permissions.map((permission) => <Tag key={permission.id} color="blue">{permission.code}</Tag>)}</Space></Card>

    <Modal title={userEditor === 'new' ? '新建用户' : '编辑用户'} open={Boolean(userEditor)} onOk={() => void saveUser()} confirmLoading={saving} onCancel={() => setUserEditor(undefined)} destroyOnHidden>
      <Form form={userForm} layout="vertical">
        <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input autoComplete="off" /></Form.Item>
        <Form.Item name="display_name" label="显示名称" rules={[{ required: true }]}><Input /></Form.Item>
        <Form.Item name="password" label={userEditor === 'new' ? '初始密码（至少 12 位）' : '重置密码（留空不修改）'} rules={userEditor === 'new' ? [{ required: true, min: 12, max: 128 }] : []}><Input.Password autoComplete="new-password" /></Form.Item>
        <Form.Item name="role_ids" label="角色"><Select mode="multiple" options={roles.map((role) => ({ value: role.id, label: `${role.name} (${role.code})` }))} /></Form.Item>
        <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
      </Form>
    </Modal>
    <Modal title={roleEditor === 'new' ? '新建角色' : '编辑角色'} open={Boolean(roleEditor)} onOk={() => void saveRole()} confirmLoading={saving} onCancel={() => setRoleEditor(undefined)} destroyOnHidden width={720}>
      <Form form={roleForm} layout="vertical">
        <Row gutter={16}><Col span={12}><Form.Item name="code" label="角色代码" rules={[{ required: true }]}><Input disabled={Boolean(roleEditor && roleEditor !== 'new')} /></Form.Item></Col><Col span={12}><Form.Item name="name" label="角色名称" rules={[{ required: true }]}><Input /></Form.Item></Col></Row>
        <Form.Item name="description" label="说明"><Input /></Form.Item>
        <Form.Item label="快捷权限模板"><Space><Button onClick={() => grantPreset('viewer')}>只读用户</Button><Button onClick={() => grantPreset('editor')}>编辑用户</Button></Space></Form.Item>
        <Form.Item name="grants" label="授权 JSON" rules={[{ required: true }]} extra={'示例：[{"permission_id":1,"resource_type":"","resource_id":0}]；resource_type 可填 datasource/query/mount 并指定 resource_id。'}><Input.TextArea autoSize={{ minRows: 10, maxRows: 18 }} spellCheck={false} /></Form.Item>
      </Form>
    </Modal>
  </div></main>;
}
