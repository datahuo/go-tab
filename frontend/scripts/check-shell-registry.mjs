import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { build } from 'vite';

const root = process.cwd();
const outDir = path.join(root, 'node_modules', '.cache', 'go-tab-shell-check');

async function bundle(entry, output) {
  await build({
    configFile: false,
    root,
    logLevel: 'error',
    resolve: { alias: { '@ant-design/icons': path.join(root, 'scripts', 'engine-icon-stub.tsx') } },
    plugins: [{
      name: 'shell-page-stub',
      enforce: 'pre',
      resolveId(source) {
        if (/(?:^|\/)(?:MountsPage|DataSourcesPage|QueriesPage|BoardsPage|AdminPage|WorkspacePage|QueryWorkbench|DevtoolsPage|ExternalServicesPage)(?:\.tsx)?$/.test(source)) return '\0shell-page-stub';
      },
      load(id) {
        if (id === '\0shell-page-stub') return 'export const MountsPage = () => null; export const DataSourcesPage = () => null; export const QueriesPage = () => null; export const BoardsPage = () => null; export const AdminPage = () => null; export const WorkspacePage = () => null; export const QueryWorkbench = () => null; export const DevtoolsPage = () => null; export const ExternalServicesPage = () => null;';
      },
    }],
    build: { ssr: entry, outDir: path.join(outDir, output), emptyOutDir: true },
  });
}

await bundle('src/shell/registry.ts', 'registry');
await bundle('src/shell/themes.ts', 'themes');
await bundle('src/shell/lifecycle.ts', 'lifecycle');
await bundle('src/shell/router.ts', 'router');

const { pageRegistry, createPageRegistry, accessiblePages } = await import(pathToFileURL(path.join(outDir, 'registry', 'registry.js')).href);
const { themeRegistry, createThemeRegistry } = await import(pathToFileURL(path.join(outDir, 'themes', 'themes.js')).href);
const { pageLifecycle } = await import(pathToFileURL(path.join(outDir, 'lifecycle', 'lifecycle.js')).href);
const { normalizePath, initialPagePath } = await import(pathToFileURL(path.join(outDir, 'router', 'router.js')).href);

assert.equal(normalizePath('/mounts/?x=1#top'), '/mounts');
assert.equal(normalizePath('/'), '/');
assert.equal(initialPagePath('/missing', pageRegistry.pages), pageRegistry.pages[0].path);
assert.equal(initialPagePath('/queries', pageRegistry.pages), '/queries');

const ids = pageRegistry.pages.map((page) => page.id);
const expectedIDs = process.env.GO_TAB_SHELL_PROBE === '1'
  ? ['discovery-probe', 'workspace', 'data-catalog', 'data-sources', 'mounts', 'query-workbench', 'queries', 'boards', 'admin', 'devtools', 'external-services']
  : ['workspace', 'data-catalog', 'data-sources', 'mounts', 'query-workbench', 'queries', 'boards', 'admin', 'devtools', 'external-services'];
assert.deepEqual(ids, expectedIDs);
if (process.env.GO_TAB_SHELL_PROBE === '1') {
  assert.equal(pageRegistry.byID['discovery-probe'].path, '/discovery-probe');
  assert.deepEqual(accessiblePages(['probe.read'], pageRegistry).map((page) => page.id), ['discovery-probe']);
}
assert.equal(pageRegistry.byID['data-catalog'].requiredPermission, 'catalog.read');
assert.equal(pageRegistry.byID['query-workbench'].path, '/query');
assert.deepEqual(accessiblePages(['query.execute']).map((page) => page.id), ['query-workbench']);
assert.deepEqual(accessiblePages(['catalog.read']).map((page) => page.id), ['data-catalog']);
assert.equal(pageRegistry.byID.workspace.path, '/workspace');
assert.equal(pageRegistry.byID.workspace.group, '工作台');
assert.equal(pageRegistry.byID.workspace.order, 0);
assert.deepEqual(accessiblePages(['workspace.read']).map((page) => page.id), ['workspace']);
assert.deepEqual(accessiblePages(['query.read']).map((page) => page.id), ['queries']);
assert.deepEqual(accessiblePages(['board.read']).map((page) => page.id), ['boards']);
assert.deepEqual(accessiblePages(['ops.manage']).map((page) => page.id), ['devtools', 'external-services']);
assert.deepEqual(accessiblePages([]), []);
for (const page of pageRegistry.pages) {
  assert.equal(pageRegistry.byPath[page.path], page);
  assert.equal(pageRegistry.byID[page.id], page);
  assert.ok(typeof page.component === 'function' || (typeof page.component === 'object' && page.component !== null && '$$typeof' in page.component));
  assert.ok(typeof page.Icon === 'function' || (typeof page.Icon === 'object' && page.Icon !== null && '$$typeof' in page.Icon));
  assert.equal(typeof page.lifecycle?.onActivate, 'function');
  assert.equal(typeof page.lifecycle?.onDeactivate, 'function');
}

const sample = pageRegistry.pages[0];
const component = () => null;
assert.throws(() => createPageRegistry([sample, sample]), /ID 重复/);
assert.throws(() => createPageRegistry([sample, { ...sample, id: 'other' }]), /路径重复/);
assert.throws(() => createPageRegistry([{ ...sample, path: '/invalid/' }]), /路径无效/);
assert.throws(() => createPageRegistry([{ ...sample, requiredPermission: '' }]), /权限码/);
assert.throws(() => createPageRegistry([{ ...sample, component: null }]), /组件/);
assert.throws(() => createPageRegistry([]), /至少/);
const custom = createPageRegistry([{ ...sample, id: 'probe', path: '/probe', order: 1, component }]);
assert.equal(custom.pages[0].id, 'probe');

const themeIDs = themeRegistry.themes.map((theme) => theme.id);
assert.deepEqual(themeIDs, ['azure', 'jade']);
assert.equal(themeRegistry.defaultTheme.id, 'azure');
assert.throws(() => createThemeRegistry([themeRegistry.defaultTheme, themeRegistry.defaultTheme]), /ID 重复/);
assert.throws(() => createThemeRegistry([{ ...themeRegistry.defaultTheme, tokens: { ...themeRegistry.defaultTheme.tokens, colorPrimary: 'red' } }]), /颜色/);
assert.throws(() => createThemeRegistry([]), /至少/);

const titles = [];
const lifecycle = pageLifecycle('测试页面');
const context = { setTitle: (title) => titles.push(title) };
lifecycle.onActivate(context);
lifecycle.onDeactivate(context);
assert.deepEqual(titles, ['测试页面 · go-tab', 'go-tab']);

const styles = await readFile(path.join(root, 'src', 'styles.css'), 'utf8');
assert.match(styles, /@media \(max-width: 900px\)[\s\S]*?\.shell-main,\s*\.shell-content\s*\{[^}]*width: 100% !important;[^}]*min-width: 100% !important;[^}]*max-width: 100% !important;/s, '窄屏 Shell 必须覆盖 Ant Design 的零宽度规则');

const app = await readFile(path.join(root, 'src', 'App.tsx'), 'utf8');
assert.doesNotMatch(app, /from ['"]\.\/pages\//, 'Shell 不得直接 import 业务页面');
assert.match(app, /<BrowserRouter|<Routes|<Route/, 'Shell 必须使用统一路由');
assert.match(app, /if \(!can\('workspace\.read'\) \|\| !currentPage/, '无工作台权限时不得写入最近访问');
for (const id of ids) assert.doesNotMatch(app, new RegExp(`['"]${id}['"]`), `Shell 不得静态枚举页面 ${id}`);
console.log(`前端 Shell 注册通过：页面 ${ids.join(', ')}；主题 ${themeIDs.join(', ')}`);
