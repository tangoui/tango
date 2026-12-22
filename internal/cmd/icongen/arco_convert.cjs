const fs = require('node:fs');
const path = require('node:path');
const { DOMParser } = require('@xmldom/xmldom');
const initPathKit = require('pathkit-wasm');

const parser = new DOMParser({ onError(level, message) { throw new Error(message); } });
const wasmFile = path.join(path.dirname(require.resolve('pathkit-wasm')), 'pathkit.wasm');

function geometry(kit, element) {
  const value = (key) => Number(element.getAttribute(key) || 0);
  switch (element.localName) {
    case 'path':
      return kit.FromSVGString(element.getAttribute('d'));
    case 'circle': {
      const result = kit.NewPath();
      result.arc(value('cx'), value('cy'), value('r'), 0, 2 * Math.PI, false).close();
      return result;
    }
    case 'rect': {
      const x = value('x'), y = value('y'), w = value('width'), h = value('height');
      const rx = Math.min(value('rx') || value('ry'), w / 2);
      const ry = Math.min(value('ry') || value('rx'), h / 2);
      if (!rx || !ry) return kit.NewPath().rect(x, y, w, h);
      return kit.FromSVGString(`M${x + rx} ${y}H${x + w - rx}A${rx} ${ry} 0 0 1 ${x + w} ${y + ry}V${y + h - ry}A${rx} ${ry} 0 0 1 ${x + w - rx} ${y + h}H${x + rx}A${rx} ${ry} 0 0 1 ${x} ${y + h - ry}V${y + ry}A${rx} ${ry} 0 0 1 ${x + rx} ${y}Z`);
    }
    default:
      throw new Error(`unsupported SVG element ${element.localName}`);
  }
}

function transform(path, value) {
  if (!value) return;
  const match = /^(matrix|rotate)\(([^)]*)\)$/.exec(value);
  if (!match) throw new Error(`unsupported SVG transform ${value}`);
  const args = match[2].trim().split(/[\s,]+/).map(Number);
  if (args.some(a => !Number.isFinite(a))) throw new Error(`invalid SVG transform ${value}`);
  if (match[1] === 'matrix' && args.length === 6) {
    const [a, b, c, d, e, f] = args;
    path.transform([a, c, e, b, d, f, 0, 0, 1]);
  } else if (match[1] === 'rotate' && (args.length === 1 || args.length === 3)) {
    const [angle, x = 0, y = 0] = args;
    const a = angle * Math.PI / 180, c = Math.cos(a), s = Math.sin(a);
    path.transform([c, -s, x - c * x + s * y, s, c, y - s * x - c * y, 0, 0, 1]);
  } else {
    throw new Error(`invalid SVG transform ${value}`);
  }
}

function convert(kit, { name, svg }) {
  const root = parser.parseFromString(svg, 'image/svg+xml').documentElement;
  if (root.localName !== 'svg') throw new Error(`${name}: missing svg`);
  const viewBox = root.getAttribute('viewBox').trim().split(/[\s,]+/).map(Number);
  if (viewBox.length !== 4 || viewBox.some(x => !Number.isFinite(x))) {
    throw new Error(`${name}: invalid viewBox`);
  }
  const parts = [];
  for (let element = root.firstChild; element; element = element.nextSibling) {
    if (element.nodeType !== 1) continue;
    const attribute = (key, fallback) =>
      element.getAttribute(key) || root.getAttribute(key) || fallback;
    const original = geometry(kit, element);
    if (!original) throw new Error(`${name}: invalid path`);
    try {
      if (attribute('fill', 'black') !== 'none') {
        const filled = original.copy();
        try {
          const evenOdd = attribute('fill-rule', 'nonzero') === 'evenodd';
          transform(filled, element.getAttribute('transform'));
          parts.push({ d: filled.toSVGString(), evenOdd });
        } finally { filled.delete(); }
      }
      if (attribute('stroke', 'none') !== 'none') {
        const cap = kit.StrokeCap[attribute('stroke-linecap', 'butt').toUpperCase()];
        const join = kit.StrokeJoin[attribute('stroke-linejoin', 'miter').toUpperCase()];
        if (!cap || !join) throw new Error(`${name}: unknown stroke cap or join`);
        if (!original.stroke({ width: Number(attribute('stroke-width', '1')), cap, join,
                               miter_limit: Number(attribute('stroke-miterlimit', '4')) })) {
          throw new Error(`${name}: failed to outline path`);
        }
        transform(original, element.getAttribute('transform'));
        parts.push({ d: original.toSVGString(), evenOdd: original.getFillTypeString() === 'evenodd' });
      }
    } finally { original.delete(); }
  }
  if (!parts.length || parts.some(part => !part.d)) throw new Error(`${name}: empty geometry`);
  const slug = name.slice(4).replace(/([A-Z]+)([A-Z][a-z])/g, '$1-$2')
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase();
  if (!/^Icon[A-Z][A-Za-z0-9]+$/.test(name)) throw new Error(`invalid Arco icon name ${name}`);
  return { name, slug, box: viewBox, parts };
}

async function main() {
  const inputFile = require.main === module ? process.argv[2] : process.argv[1];
  const input = fs.readFileSync(inputFile || 0, 'utf8');
  const kit = await initPathKit({ wasmBinary: fs.readFileSync(wasmFile) });
  process.stdout.write(JSON.stringify(JSON.parse(input).map(icon => convert(kit, icon))));
}

main().catch(error => { console.error(error); process.exitCode = 1; });
