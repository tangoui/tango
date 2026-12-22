const path = require('node:path');
const React = require('react');
const { renderToStaticMarkup } = require('react-dom/server');

const iconDir = path.resolve(process.argv.at(-1), 'icon');
const { icons: catalog } = require(path.join(iconDir, 'icons.json'));
const components = require(path.join(iconDir, 'index.js'));
const icons = [];
const seen = new Set();

for (const variants of Object.values(catalog)) {
  for (const category of ['outline', 'fill']) {
    for (const { componentName: name } of variants[category] ?? []) {
      if (seen.has(name) || !components[name]) {
        throw new Error(`invalid Arco icon entry ${name}`);
      }
      seen.add(name);
      icons.push({ name, svg: renderToStaticMarkup(React.createElement(components[name])) });
    }
  }
}

icons.sort((a, b) => a.name.localeCompare(b.name, 'en'));
process.stdout.write(JSON.stringify(icons));
