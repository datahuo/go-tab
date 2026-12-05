import assert from 'node:assert/strict';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { build } from 'vite';

const root = process.cwd();
const outDir = path.join(root, 'node_modules', '.cache', 'go-tab-engine-check');

await build({
  configFile: false,
  root,
  logLevel: 'error',
  resolve: {
    alias: {
      '@ant-design/icons': path.join(root, 'scripts', 'engine-icon-stub.tsx'),
    },
  },
  build: {
    ssr: 'src/engines/registry.tsx',
    outDir,
    emptyOutDir: true,
  },
});

const { engineRegistry } = await import(pathToFileURL(path.join(outDir, 'registry.js')).href);
const ids = Object.keys(engineRegistry).sort();
assert.ok(ids.includes('antd-table'), `Antd Table 未被自动发现：${ids.join(', ')}`);
assert.ok(ids.includes('vtable'), `VTable 未被自动发现：${ids.join(', ')}`);
for (const [id, definition] of Object.entries(engineRegistry)) {
  assert.equal(definition.id, id, `引擎注册键与 definition ID 不一致：${id}`);
  assert.equal(typeof definition.ConfigPanel, 'function', `引擎 ${id} 缺少配置面板`);
  assert.equal(typeof definition.Renderer, 'function', `引擎 ${id} 缺少渲染器`);
  assert.ok(
    typeof definition.Icon === 'function' || (typeof definition.Icon === 'object' && definition.Icon !== null && '$$typeof' in definition.Icon),
    `引擎 ${id} 缺少可渲染图标`,
  );
  assert.ok(Array.isArray(definition.defaultConfig().columns), `引擎 ${id} 默认配置缺少 columns`);
}
console.log(`前端引擎自动发现通过：${ids.join(', ')}`);
