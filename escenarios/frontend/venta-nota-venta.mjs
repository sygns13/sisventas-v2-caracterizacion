// Flujo 2 (variante): nota de venta sin cliente, ticket que falla dentro del JAR y dos lecturas seguidas del lector.
import { COD_CON_LOTE, COD_SIN_LOTE, aceptar, leer, pago, seleccionarLocal, ticketsDescomprimidos, venta } from './lib/venta.mjs';

const cobrarNV = async (f, nombre) => {
  await f.boton('Cobrar Venta').click();
  await f.quieto();
  await f.elegir('clsTipoComprobante', 'Nota de Venta');
  await f.quieto();
  await f.boton('Confirmar Pago').click();
  await f.paso(nombre, () => aceptar(f), () => venta(f));
};

export default async (f) => {
  const { page } = f;
  await f.login();
  await f.abrir('/ventas/venta');
  await f.quieto();
  await seleccionarLocal(f);
  await f.paso('cobrar-sin-productos', () => f.boton('Cobrar Venta').click(), async () => ({ foco: await f.foco() }));
  await f.paso('lector', async () => {
    await page.locator('#codigoProducto').click();
    await leer(f, COD_SIN_LOTE);
  }, () => venta(f));
  // Tal como está en producción: el ticket da 500 y la venta ya quedó cobrada.
  await cobrarNV(f, 'cobrar-ticket-falla');

  await ticketsDescomprimidos(f);
  // La 2.ª lectura llega antes de la respuesta de la 1.ª (un lector lee dos productos en menos de 1 s).
  await page.route(/\/api\/backend\/ventas(\/|$)/, async (r) => {
    await new Promise((ok) => setTimeout(ok, 1500));
    await r.continue();
  });
  await f.paso('dos-lecturas-seguidas', async () => {
    await leer(f, COD_SIN_LOTE);
    await leer(f, COD_CON_LOTE);
  }, () => venta(f));
  await page.unroute(/\/api\/backend\/ventas(\/|$)/);
};
