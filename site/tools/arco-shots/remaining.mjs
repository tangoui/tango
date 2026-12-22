import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const [reference, output] = process.argv.slice(2);
if (!reference || !output) {
  throw new Error('Usage: node remaining.mjs <reference package directory> <output directory>');
}
const root = path.resolve(reference);
const require = createRequire(path.join(root, 'package.json'));
const { chromium } = require('playwright');
const { build } = require('esbuild');
const css = require.resolve('@arco-design/web-react/dist/css/arco.css');
const bundle = await build({
  entryPoints: [fileURLToPath(new URL('./remaining-fixtures.mjs', import.meta.url))],
  platform: 'browser', bundle: true, write: false,
  nodePaths: [path.join(root, 'node_modules')],
  define: { 'process.env.NODE_ENV': JSON.stringify('production') },
});
const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 620, height: 520 } });
  const names = ['Affix', 'Anchor', 'AutoComplete', 'BackTop', 'Calendar', 'Carousel', 'Cascader', 'ColorPicker', 'Divider',
    'Grid', 'InputNumber', 'InputTag', 'Layout', 'Link', 'Mentions', 'PageHeader', 'Rate', 'ResizeBox', 'Result',
    'Slider', 'Space', 'Transfer', 'TreeSelect', 'Typography', 'VerificationCode', 'Watermark'];
  const visible = { BackTop: '.arco-backtop', ColorPicker: '.arco-color-picker-panel' };
  for (const name of names) {
    for (const mode of ['light','dark']) {
      await page.goto('about:blank');
      await page.setContent(`<body arco-theme="${mode}"><section><main></main></section></body>`);
      await page.addStyleTag({ path: css });
      await page.addStyleTag({ content: 'body{background:var(--color-bg-2);color:var(--color-text-1)}main{min-height:420px;padding:90px 30px 30px;position:relative}.input-fixture{width:180px;height:32px}.sample-block{background:var(--color-fill-2);padding:12px}' });
      await page.addScriptTag({ content: bundle.outputFiles[0].text });
      await page.evaluate((name) => globalThis.mountReference(name), name);
      await page.locator(visible[name] || 'main > *').first().waitFor({ timeout: 5000 });
      const dest = path.join(output, `${name}-${mode}.png`);
      await page.screenshot({ path: dest, animations: 'disabled' });
      console.log(name, mode, dest);
    }
  }
} finally {
  await browser.close();
}
