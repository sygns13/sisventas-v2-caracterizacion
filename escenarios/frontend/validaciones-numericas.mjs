// Flujo 6: validaciones de los campos numéricos (L3). Por cada campo: qué queda en pantalla y qué queda en el modelo
// de Angular (lo que se envía al backend), al teclear y al pegar.
import { leer, COD_SIN_LOTE, pago } from './lib/venta.mjs';

const DECIMALES = ['12.34', '12.345', '1.2.3', '.5', '1,50', '-5', '12a', 'abc', '1e3', '007'];
const ENTEROS = ['12', '1.5', '-5', '12a', '007'];

export default async (f) => {
  const { page } = f;
  const modelo = (sel, prop) => page.locator(sel).filter({ visible: true }).first().evaluate((el, p) => {
    const v = window.ng.getOwningComponent(el)[p]; // modo desarrollo de Angular (ng serve)
    return v === undefined ? null : v;
  }, prop);
  const probar = async (sel, prop, textos) => {
    const out = {};
    for (const t of textos) {
      const campo = await f.teclear(sel, t, { salir: false });
      const tecleado = { pantalla: await campo.inputValue(), modelo: await modelo(sel, prop) };
      await campo.fill(t); // pegar: un solo evento input, sin keypress
      const pegado = { pantalla: await campo.inputValue(), modelo: await modelo(sel, prop) };
      out[t] = { tecleado, pegado };
    }
    return out;
  };
  await f.login();

  await f.abrir('/almacen/productos');
  await f.quieto();
  await f.boton('Agregar Nuevo Producto').click();
  await f.paso('precio-de-producto', async () => {}, () => probar('#precioUnidad', 'precioUnidad', DECIMALES));

  await f.abrir('/configs/init-comprobantes');
  await f.quieto();
  await page.locator('button.p-button-info').filter({ visible: true }).first().click();
  await f.paso('numero-de-comprobante', async () => {}, () => probar('#numero', 'numero', ENTEROS));
  await f.paso('letra-de-serie', async () => {}, () => probar('#letraSerie', 'letraSerie', ['b', 'ñ', 'á', '1']));

  await f.abrir('/ventas/venta');
  await f.quieto();
  await f.boton('Seleccionar Local e Iniciar Ventas').click();
  await f.quieto();
  await leer(f, COD_SIN_LOTE);
  await f.quieto();
  await page.locator('tr', { hasText: COD_SIN_LOTE }).locator('button.p-button-success').click();
  await f.quieto();
  await f.paso('cantidad-de-venta', async () => {}, () => probar('#cant_producto_stock', 'cantidadProductoStocks', ENTEROS));
  await f.paso('descuento-fuera-de-rango', () => f.teclear('#cant_descuento_stock', '150'), () =>
    f.valores({ descuento: '#cant_descuento_stock', total: '#precioTotal' }));
  await f.boton('Cerrar').click();
  await f.boton('Cobrar Venta').click();
  await f.quieto();
  await f.paso('importe-recibido-con-letra', () => f.teclear('#montoAbonado', '10a'), async () => ({
    ...(await pago(f)), modelo: await modelo('#montoAbonado', 'montoAbonado'),
  }));

  await f.abrir('/compras/compra');
  await f.quieto();
  await f.boton('Seleccionar').click();
  await f.quieto();
  await page.locator('.p-inputgroup', { hasText: 'Buscar Producto' }).locator('input').first().click();
  await leer(f, COD_SIN_LOTE);
  await f.quieto();
  await f.dialogo('Buscar Productos Para Compras').locator('tbody tr').first().dblclick();
  await f.quieto();
  await f.paso('costo-de-compra', async () => {}, () => probar('#precioUnitario', 'precioUnitario', DECIMALES));
};
