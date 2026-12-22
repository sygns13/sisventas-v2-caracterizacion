// Registro de un flujo de UI: por cada paso guarda lo que el usuario ve y lo que la pantalla pide al backend.
import { open } from 'node:fs/promises';

const API = 'http://localhost:8020';
const QUIETO_MS = 400; // sin peticiones durante este tiempo = la pantalla terminó de reaccionar

export class Flujo {
  constructor(page, { usuario, clave }, salida) {
    this.page = page;
    this.usuario = usuario;
    this.clave = clave;
    this.salida = salida;
    this.pasos = [];
    this.pendientes = new Set();
    this.ultimo = Date.now();
    this.#vaciar();
  }

  #vaciar() {
    this.reg = { peticiones: [], mensajes: [], descargas: [], dialogos: [], errores: [], tokensEnConsola: 0 };
  }

  async iniciar() {
    const { page } = this;
    // Los p-toast desaparecen solos a los 3 s: se registran al aparecer.
    await page.exposeBinding('__mensaje', (_, m) => this.reg.mensajes.push(m));
    await page.addInitScript(() => {
      const vistos = new WeakSet();
      new MutationObserver(() => {
        for (const n of document.querySelectorAll('.p-toast-message')) {
          const resumen = n.querySelector('.p-toast-summary')?.textContent?.trim();
          if (!resumen || vistos.has(n)) continue;
          vistos.add(n);
          const tipo = [...n.classList].find((c) => /^p-toast-message-(success|info|warn|error)$/.test(c)) ?? '';
          const detalle = n.querySelector('.p-toast-detail')?.textContent?.trim();
          window.__mensaje(`${tipo.replace('p-toast-message-', '')}: ${resumen}: ${detalle}`);
        }
      }).observe(document, { childList: true, subtree: true, characterData: true });
    });
    const esApi = (r) => r.url().startsWith(API) && r.method() !== 'OPTIONS';
    page.on('request', (r) => {
      if (!esApi(r)) return;
      this.pendientes.add(r);
      this.ultimo = Date.now();
    });
    const fin = async (r, estado) => {
      if (!this.pendientes.has(r)) return;
      // `estado` se resuelve antes de soltar la petición, para que el paso no cierre sin ella.
      const e = await estado();
      const reg = { metodo: r.method(), ruta: decodeURIComponent(r.url().slice(API.length)), estado: e };
      this.reg.peticiones.push(reg);
      this.pendientes.delete(r);
      this.ultimo = Date.now();
    };
    page.on('requestfinished', (r) => fin(r, async () => (await r.response())?.status() ?? 0));
    page.on('requestfailed', (r) => fin(r, async () => 0));
    page.on('console', (m) => {
      if (m.text().includes('access_token')) this.reg.tokensEnConsola += 1; // solo la cuenta: nunca el valor
      else if (m.type() === 'error' && /^ERROR\b/.test(m.text())) this.reg.errores.push(m.text().split('\n')[0].slice(0, 200));
    });
    page.on('pageerror', (e) => this.reg.errores.push(String(e.message).split('\n')[0].slice(0, 200)));
    page.on('dialog', async (d) => {
      this.reg.dialogos.push(`${d.type()}: ${d.message()}`);
      await d.accept();
    });
    page.on('download', async (d) => {
      this.pendientes.add(d);
      const a = await open(await d.path());
      const { buffer } = await a.read(Buffer.alloc(4), 0, 4, 0);
      await a.close();
      const formato = { '%PDF': 'pdf', 'PK\x03\x04': 'xlsx' }[buffer.toString('latin1')] ?? 'otro';
      this.reg.descargas.push({ archivo: d.suggestedFilename(), formato });
      this.pendientes.delete(d);
      this.ultimo = Date.now();
    });
  }

  /** Espera a que no haya peticiones al backend en curso ni recientes. */
  async quieto() {
    const limite = Date.now() + 30_000;
    this.ultimo = Date.now();
    while (this.pendientes.size > 0 || Date.now() - this.ultimo < QUIETO_MS) {
      if (Date.now() > limite) throw new Error(`${this.pendientes.size} peticiones sin terminar`);
      await this.page.waitForTimeout(50);
    }
  }

  /**
   * Ejecuta una acción del usuario, espera a que la pantalla reaccione y registra lo que pasó. `ver` devuelve los
   * valores de la pantalla que interesan (`observado`).
   */
  async paso(nombre, accion, ver) {
    this.actual = nombre;
    this.#vaciar();
    await accion();
    await this.quieto();
    const observado = ver ? await ver() : undefined;
    const r = this.reg;
    this.#vaciar(); // lo que ocurra entre pasos no se atribuye a este
    // Varias peticiones salen en paralelo y terminan en cualquier orden.
    const orden = (p) => `${p.ruta} ${p.metodo} ${p.estado}`;
    r.peticiones.sort((a, b) => (orden(a) < orden(b) ? -1 : 1));
    const reg = { paso: nombre, ruta: new URL(this.page.url()).pathname };
    for (const [k, v] of Object.entries(r)) {
      if (Array.isArray(v) ? v.length : v) reg[k] = v;
    }
    if (observado !== undefined) reg.observado = observado;
    this.pasos.push(reg);
    await this.captura(`${String(this.pasos.length).padStart(2, '0')}-${nombre}`);
  }

  async captura(nombre) {
    await this.page.screenshot({ path: `${this.salida}/${nombre}.png`, animations: 'disabled', caret: 'hide' });
  }

  // --- Ayudas de pantalla ---

  /** Qué control tiene el foco: su id o, si no tiene, su texto de ayuda o su etiqueta. */
  foco() {
    return this.page.evaluate(() => {
      const a = document.activeElement;
      if (!a || a === document.body) return null;
      return a.id || a.getAttribute('placeholder') || a.closest('.p-float-label')?.querySelector('label')?.textContent?.trim()
        || a.textContent?.trim() || a.tagName.toLowerCase();
    });
  }

  /** Valores visibles de varios campos: {nombre: selector}. null si el campo no está en pantalla. */
  async valores(campos) {
    const out = {};
    for (const [k, sel] of Object.entries(campos)) {
      const l = this.page.locator(sel).filter({ visible: true }).first();
      out[k] = (await l.count()) ? await l.inputValue() : null;
    }
    return out;
  }

  /** Filas visibles de una tabla como listas de texto. */
  filas(tabla) {
    return tabla.locator('tbody tr').filter({ visible: true }).evaluateAll((trs) =>
      trs.map((tr) => [...tr.querySelectorAll('td')].map((td) => {
        const c = td.cloneNode(true);
        c.querySelectorAll('.p-column-title, button').forEach((n) => n.remove());
        return c.textContent.replace(/\s+/g, ' ').trim();
      })));
  }

  dialogo(titulo) {
    return this.page.getByRole('dialog').filter({ hasText: titulo }).filter({ visible: true }).last();
  }

  boton(nombre, en = this.page) {
    return en.getByRole('button', { name: nombre, exact: true }).filter({ visible: true }).first();
  }

  /** Elige una opción de un p-dropdown por su inputId. */
  async elegir(inputId, opcion) {
    await this.page.locator(`p-dropdown[inputid="${inputId}"]`).filter({ visible: true }).first().click();
    await this.page.locator('.p-dropdown-panel').getByRole('option', { name: opcion, exact: true }).click();
  }

  /** Texto elegido en un p-dropdown. */
  async elegido(inputId) {
    const l = this.page.locator(`p-dropdown[inputid="${inputId}"]`).filter({ visible: true }).first();
    return (await l.count()) ? (await l.locator('.p-dropdown-label').innerText()).trim() : null;
  }

  /** Reemplaza el valor de un campo tecla por tecla, como el usuario, y sale con Tab. */
  async teclear(selector, texto, { salir = true } = {}) {
    const c = typeof selector === 'string' ? this.page.locator(selector).filter({ visible: true }).first() : selector;
    await c.click();
    await c.press('ControlOrMeta+a');
    await c.press('Delete');
    await c.pressSequentially(texto);
    if (salir) await c.press('Tab');
    return c;
  }

  /** Login por la pantalla, para los flujos que empiezan con sesión iniciada. */
  async login() {
    await this.page.goto('/login');
    await this.page.locator('#user').fill(this.usuario);
    await this.page.locator('#password').fill(this.clave);
    await this.page.locator('#password').press('Enter');
    await this.page.waitForURL('**/principal');
    await this.quieto();
  }

  /** Abre una pantalla por URL: recarga la SPA y la sesión sigue en sessionStorage. */
  async abrir(ruta) {
    await this.page.goto(ruta);
    await this.page.waitForLoadState('load');
  }
}
