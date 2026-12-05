import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';

const root = process.cwd();
const page = await readFile(path.join(root, 'src/pages/boards/BoardsPage.tsx'), 'utf8');
const definition = await readFile(path.join(root, 'src/pages/boards/definition.tsx'), 'utf8');
const app = await readFile(path.join(root, 'src/App.tsx'), 'utf8');
const client = await readFile(path.join(root, 'src/api/client.ts'), 'utf8');

assert.doesNotMatch(page, /demo-operations|monthly_trend|\bSELECT\b|backend\/board\/content/i, '通用看板页不得依赖演示内容或 SQL');
assert.doesNotMatch(app, /['"]boards['"]|from ['"].*boards/, 'Shell 不得静态枚举看板页面');
assert.match(page, /api\.boards\(/, '看板页必须通过 manifest API 加载');
assert.match(page, /api\.executeBoardWidget\(/, '看板页必须通过绑定执行 API 运行组件');
assert.match(client, /\/api\/boards\/\$\{encodeURIComponent/, '看板路由参数必须编码');
assert.match(definition, /path: '\/boards'/);
assert.match(definition, /requiredPermission: 'board\.read'/);
assert.match(definition, /import\('\.\/BoardsPage'\)/, '看板页必须保持目录自动发现');
console.log('看板内容边界检查通过：通用页面未引用演示看板、内容目录或业务 SQL。');
