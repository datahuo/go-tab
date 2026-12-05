import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LockOutlined, UserOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Spin, Typography, message } from 'antd';
import { api, authToken } from './api/client';
import type { AuthIdentity } from './api/types';
import App from './App';

function resetToLogin() {
  window.history.replaceState({}, '', '/');
  document.title = 'go-tab';
}

export function AuthGate() {
  const navigate = useNavigate();
  const [identity, setIdentity] = useState<AuthIdentity>();
  const [checking, setChecking] = useState(Boolean(authToken.get()));
  
  useEffect(() => {
    if (!authToken.get()) return;
    let active = true;
    api.me().then((value) => { if (active) setIdentity(value); })
      .catch(() => { if (active) { setIdentity(undefined); resetToLogin(); } })
      .finally(() => { if (active) setChecking(false); });
    return () => { active = false; };
  }, []);
  
  useEffect(() => {
    const expired = () => { authToken.clear(); setIdentity(undefined); resetToLogin(); };
    window.addEventListener('go-tab:unauthorized', expired);
    return () => window.removeEventListener('go-tab:unauthorized', expired);
  }, []);

  const logout = async () => {
    try { await api.logout(); } catch { /* 本地会话仍必须清除。 */ }
    authToken.clear();
    setIdentity(undefined);
    navigate('/');
    resetToLogin();
  };

  if (checking) return <div className="app-loading"><Spin size="large" tip="正在恢复会话" /></div>;
  if (!identity) return <Login onLogin={setIdentity} />;
  return <App identity={identity} onLogout={() => void logout()} />;
}

function Login({ onLogin }: { onLogin: (identity: AuthIdentity) => void }) {
  const [submitting, setSubmitting] = useState(false);
  const login = async (values: { username: string; password: string }) => {
    setSubmitting(true);
    try { onLogin(await api.login(values.username, values.password)); }
    catch (error) { message.error(error instanceof Error ? error.message : '登录失败'); }
    finally { setSubmitting(false); }
  };
  return (
    <main className="login-page">
      <Card className="login-card">
        <div className="login-brand"><span className="brand-mark"><LockOutlined /></span><Typography.Title level={2}>登录 go-tab</Typography.Title></div>
        <Typography.Paragraph type="secondary">使用本地账号登录。会话由服务端校验，页面权限仅控制入口，最终以后端授权为准。</Typography.Paragraph>
        <Form layout="vertical" onFinish={(values) => void login(values)} requiredMark={false}>
          <Form.Item name="username" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}><Input prefix={<UserOutlined />} autoComplete="username" /></Form.Item>
          <Form.Item name="password" label="密码" rules={[{ required: true, message: '请输入密码' }]}><Input.Password prefix={<LockOutlined />} autoComplete="current-password" /></Form.Item>
          <Button type="primary" htmlType="submit" block loading={submitting}>登录</Button>
        </Form>
      </Card>
    </main>
  );
}
