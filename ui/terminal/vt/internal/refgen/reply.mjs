// Reply to live PTY output using the installed headless reference.
import { createRequire } from 'node:module';
import { createInterface } from 'node:readline';

const require = createRequire(import.meta.url);
const { Terminal } = require('@xterm/headless');
const term = new Terminal({cols: 80, rows: 24});
let reply = '';
term.onData((data) => { reply += data; });
for await (const line of createInterface({input: process.stdin})) {
  const op = JSON.parse(line);
  reply = '';
  if (op.resize) term.resize(...op.resize);
  else {
    const data = op.writeBase64 ? Buffer.from(op.writeBase64, 'base64') : Buffer.from(op.write);
    await new Promise((resolve) => term.write(data, resolve));
  }
  process.stdout.write(JSON.stringify(Buffer.from(reply).toString('base64')) + '\n');
}
