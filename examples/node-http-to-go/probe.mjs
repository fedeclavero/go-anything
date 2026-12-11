import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { text } from 'node:stream/consumers';

async function probe() {
  const [executable, ...args] = process.argv.slice(2);
  const { method, path, body } = JSON.parse(await text(process.stdin));
  const server = spawn(executable, args, { stdio: ['ignore', 'pipe', 'inherit'] });
  const lines = createInterface({ input: server.stdout });
  const ready = AbortSignal.timeout(2500);
  const closed = once(server, 'close');
  try {
    const [port] = await Promise.race([
      once(lines, 'line', { signal: ready }),
      closed.then(() => { throw new Error('server exited before reporting its port'); }),
    ]);
    if (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535) {
      throw new Error('server did not report a valid loopback port');
    }
    if (!path.startsWith('/') || path.startsWith('//')) {
      throw new Error('expected a relative HTTP request path');
    }

    const response = await fetch(`http://127.0.0.1:${port}${path}`, {
      method,
      body: body === undefined ? undefined : Buffer.from(body, 'base64'),
      redirect: 'manual',
      signal: AbortSignal.timeout(2500),
    });
    return {
      status: response.status,
      contentType: response.headers.get('content-type'),
      allow: response.headers.get('allow'),
      body: Buffer.from(await response.arrayBuffer()).toString('base64'),
    };
  } finally {
    lines.close();
    server.kill('SIGKILL');
    await closed;
  }
}

try {
  console.log(JSON.stringify(await probe()));
} catch (error) {
  console.error(`HTTP probe failed: ${error.message}`);
  process.exitCode = 1;
}
