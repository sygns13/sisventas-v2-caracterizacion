// Corre un flujo de escenarios/frontend en Chromium y escribe su registro (JSON) en stdout.
// Uso (lo llama `arnes`): node correr.mjs <nombre>   con {"usuario","clave"} por stdin.
// Deja en /salida/<nombre>: capturas (*.png) y traza.zip. La traza lleva la clave y los tokens: nunca va a git.
import { mkdir, rm } from 'node:fs/promises';
import { text } from 'node:stream/consumers';
import { createRequire } from 'node:module';
import { Flujo } from './flujo.mjs';

const { chromium } = createRequire('/arnes/')('playwright');
const nombre = process.argv[2];
if (!/^[a-z0-9][a-z0-9-]*$/.test(nombre ?? '')) throw new Error('uso: correr.mjs <nombre>');
const credenciales = JSON.parse(await text(process.stdin));
const { default: flujo } = await import(`../${nombre}.mjs`);

const salida = `/salida/${nombre}`;
await rm(salida, { recursive: true, force: true });
await mkdir(salida, { recursive: true });

const navegador = await chromium.launch({
  args: [
    // El frontend legado llama fijo a http://localhost:8020 (environment.ts). Aquí localhost es otro contenedor.
    '--host-resolver-rules=MAP localhost:4200 legado-frontend:4200,MAP localhost:8020 gateway:8020',
  ],
});
let error;
let f;
try {
  const contexto = await navegador.newContext({
    baseURL: 'http://localhost:4200',
    viewport: { width: 1366, height: 768 },
    locale: 'es-PE',
    timezoneId: 'America/Lima',
    acceptDownloads: true,
  });
  contexto.setDefaultTimeout(8_000);
  contexto.setDefaultNavigationTimeout(20_000);
  await contexto.tracing.start({ screenshots: true, snapshots: true, sources: false });
  f = new Flujo(await contexto.newPage(), credenciales, salida);
  await f.iniciar();
  try {
    await flujo(f);
  } catch (e) {
    error = e;
    await f.captura('error').catch(() => {});
  }
  await contexto.tracing.stop({ path: `${salida}/traza.zip` });
} finally {
  await navegador.close();
}
if (error) {
  console.error(`paso ${f.actual ?? '-'}: ${error.message}`);
  process.exit(1);
}
// Las fechas del día cambian entre ejecuciones; las demás son datos y se quedan.
const hoy = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Lima' }).format(new Date());
const [a, m, d] = hoy.split('-');
process.stdout.write(JSON.stringify(f.pasos).replaceAll(hoy, '<HOY>').replaceAll(`${d}/${m}/${a}`, '<HOY>'));
