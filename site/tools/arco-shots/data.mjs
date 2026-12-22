import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const [reference, gallery, output] = process.argv.slice(2);
if (!reference || !gallery || !output) {
  throw new Error('Usage: node data.mjs <reference package directory> <gallery components directory> <output directory>');
}
const root = path.resolve(reference);
const require = createRequire(path.join(root, 'package.json'));
const { chromium } = require('playwright');
const { build } = require('esbuild');
const css = require.resolve('@arco-design/web-react/dist/css/arco.css');
const bundle = await build({
  entryPoints: [fileURLToPath(new URL('./data-fixtures.mjs', import.meta.url))],
  platform: 'browser',
  bundle: true,
  write: false,
  nodePaths: [path.join(root, 'node_modules')],
  define: { 'process.env.NODE_ENV': JSON.stringify('production') },
});

const pages = ['Table', 'List', 'Tree', 'Descriptions', 'Card', 'Collapse', 'Tabs', 'Timeline', 'Statistic', 'Avatar', 'Image', 'Empty'];
const browser = await chromium.launch({ headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1590, height: 1100 } });
  for (const name of pages) {
    for (const dark of [false, true]) {
      const suffix = dark ? '-arco-dark' : '-arco';
      const pageName = name === 'Avatar' ? 'Badge' : name;
      const png = await readFile(path.join(gallery, pageName + suffix + '.png'));
      await page.goto('about:blank');
      await page.setContent(`<body arco-theme="${dark ? 'dark' : 'light'}">
        <section><h1>Arco React 2.66.20 · ${name}</h1><main></main></section>
        <section><h1>Tango gallery · ${name}</h1><img alt="Tango gallery" src="data:image/png;base64,${png.toString('base64')}"></section>
        </body>`);
      await page.addStyleTag({ path: css });
      await page.addStyleTag({ content: `
        body { display:grid; grid-template-columns:440px 1fr; gap:16px; padding:16px;
               background:var(--color-bg-1); color:var(--color-text-1); }
        section { padding:16px; background:var(--color-bg-2); }
        h1 { font-size:16px; margin:0 0 20px; }
        img[alt="Tango gallery"] { max-width:100%; display:block; height:auto; }
      ` });
      await page.addScriptTag({ content: bundle.outputFiles[0].text });
      await page.evaluate((name) => globalThis.mountReference(name), name);
      await page.locator('main > *').first().waitFor();
      if (name === 'Image') {
        await page.waitForFunction(() => document.querySelector('.arco-image-img')?.naturalWidth > 0);
      }
      if (name === 'Tabs') {
        await page.waitForFunction(() => document.querySelector('.arco-tabs-header-ink')?.getBoundingClientRect().width > 0);
      }
      const destination = path.join(output, name + suffix + '.png');
      await page.screenshot({ path: destination, fullPage: true, animations: 'disabled' });
      console.log(destination);
    }
  }
} finally {
  await browser.close();
}
