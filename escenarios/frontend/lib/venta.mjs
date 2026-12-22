// Pantalla "Venta de Productos" (/ventas/venta), compartida por los flujos de venta y de caja.
export const COD_SIN_LOTE = '543dsf43'; // producto 15: 7.00, sin lotes
export const COD_CON_LOTE = 'cod-prod1'; // producto 20: 10.00, con lotes (el de menor orden, vencido en 2022)
export const CODIGO = '#codigoProducto';

const TOTALES = {
  gravada: '#OpGravada', exonerada: '#OpExonerada', inafecta: '#OpInafecta', isc: '#TotalISC', igv: '#TotalIGV',
  icbper: '#TotalICBPER', total: '#ImporteTotal',
};

export const venta = async (f) => ({
  numero: (await f.page.locator('label[for="numVenta"]').innerText()).trim(),
  cliente: await f.valores({ nombre: '#nombreCliente', documento: '#documentoCliente' }),
  lineas: await f.filas(f.page.locator('p-table').filter({ hasText: 'Importe de Venta' })),
  totales: await f.valores(TOTALES),
  codigo: (await f.valores({ c: CODIGO })).c,
  foco: await f.foco(),
});

/** Lo que hace un lector de códigos de barras: escribe el código en el control con foco y envía Enter. */
export const leer = async (f, codigo) => {
  await f.page.keyboard.type(codigo);
  await f.page.keyboard.press('Enter');
};

export const pago = async (f) => ({
  comprobante: await f.elegido('clsTipoComprobante'),
  serie: await f.elegido('clsSerieComprobante'),
  metodo: await f.elegido('clsMetodoPago'),
  ...(await f.valores({ total: '#montoVenta', recibido: '#montoAbonado', vuelto: '#montoVuelto' })),
  foco: await f.foco(),
});

export const seleccionarLocal = (f) => f.paso('seleccionar-local', async () => {
  await f.boton('Seleccionar Local e Iniciar Ventas').click();
}, () => venta(f));

export const aceptar = async (f) => {
  await f.boton('Si, Aceptar').click();
};

/**
 * El backend del legado no puede leer 24 de sus 28 plantillas dentro del JAR (dorado
 * reportes/plantillas-dentro-del-jar), incluidos los 4 tickets. Aquí se pide solo el ticket a la misma imagen con el
 * JAR descomprimido, para ver qué hace la pantalla cuando el ticket sí llega.
 */
export const ticketsDescomprimidos = (f) =>
  f.page.route(/\/api\/backend\/(ventas|entrada-stock)\/comprobante\//, (r) =>
    r.continue({ url: r.request().url().replace('/api/backend/', '/api/descomprimido/') }));
