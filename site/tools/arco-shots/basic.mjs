import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';

const [reference, gallery, output] = process.argv.slice(2);
if (!reference || !gallery || !output) {
  throw new Error('Usage: node basic.mjs <reference package directory> <gallery components directory> <output directory>');
}
const require = createRequire(path.resolve(reference, 'package.json'));
const { chromium } = require('playwright');
const { createElement: h } = require('react');
const { renderToStaticMarkup } = require('react-dom/server');
const { Badge, Button, Checkbox, Input, Radio, Select, Switch, Tag } = require('@arco-design/web-react');
const css = require.resolve('@arco-design/web-react/dist/css/arco.css');

const examples = {
  Button: [
    ...['primary', 'secondary', 'outline', 'text', 'dashed'].map((type) => h(Button, { type, key: type }, type)),
    h(Button, { disabled: true, key: 'disabled' }, 'Disabled'),
  ],
  Input: [
    h(Input, { placeholder: '请输入', key: 'empty' }),
    h(Input, { defaultValue: '禁用', disabled: true, key: 'disabled' }),
    h(Input, { defaultValue: '输入有误', error: true, key: 'error' }),
  ],
  Select: [
    h(Select, { options: ['北京', '上海'], placeholder: '请选择', style: { width: 160 }, key: 'default' }),
    h(Select, { options: ['北京', '上海'], defaultValue: '北京', disabled: true, style: { width: 160 }, key: 'disabled' }),
  ],
  Checkbox: [
    h(Checkbox, { key: 'off' }, '未选中'),
    h(Checkbox, { defaultChecked: true, key: 'on' }, '选中'),
    h(Checkbox, { disabled: true, defaultChecked: true, key: 'disabled' }, '禁用'),
  ],
  Radio: [
    h(Radio, { key: 'off' }, '未选中'),
    h(Radio, { checked: true, key: 'on' }, '选中'),
    h(Radio, { disabled: true, checked: true, key: 'disabled' }, '禁用'),
  ],
  Switch: [
    h(Switch, { key: 'off' }),
    h(Switch, { defaultChecked: true, key: 'on' }),
    h(Switch, { size: 'small', defaultChecked: true, disabled: true, key: 'disabled' }),
  ],
  Tag: [
    h(Tag, { key: 'neutral' }, '标签'),
    h(Tag, { color: 'arcoblue', key: 'color' }, '主色'),
    h(Tag, { closable: true, key: 'close' }, '可关闭'),
  ],
  Badge: [
    h(Badge, { count: 5, key: 'count' }, h('span', { className: 'target' })),
    h(Badge, { dot: true, key: 'dot' }, h('span', { className: 'target' })),
    h(Badge, { status: 'success', text: '成功', key: 'status' }),
  ],
};

const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1516, height: 1100 } });
  for (const [name, samples] of Object.entries(examples)) {
    for (const dark of [false, true]) {
      const suffix = dark ? '-arco-dark' : '-arco';
      const png = await readFile(path.join(gallery, name + suffix + '.png'));
      const content = renderToStaticMarkup(h('div', { className: 'samples' }, samples));
      await page.setContent(`<body arco-theme="${dark ? 'dark' : 'light'}">
        <main><section><h1>Arco React 2.66.20 · ${name}</h1>${content}</section>
        <section><h1>Tango gallery · ${name}</h1><img alt="Tango gallery" src="data:image/png;base64,${png.toString('base64')}"></section></main>
        </body>`);
      await page.addStyleTag({ path: css });
      await page.addStyleTag({ content: `
        body { background: var(--color-bg-1); color: var(--color-text-1); }
        main { display: grid; grid-template-columns: 360px 1fr; gap: 16px; padding: 16px; }
        section { padding: 16px; background: var(--color-bg-2); }
        h1 { font-size: 16px; margin: 0 0 20px; }
        .samples { display: flex; flex-wrap: wrap; align-items: center; gap: 16px; }
        .target { display: block; width: 32px; height: 32px; background: var(--color-fill-2); }
        img { max-width: 100%; display: block; height: auto; }
      ` });
      const destination = path.join(output, name + suffix + '.png');
      await page.screenshot({ path: destination, fullPage: true, animations: 'disabled' });
      process.stdout.write(destination + '\n');
    }
  }
} finally {
  await browser.close();
}
