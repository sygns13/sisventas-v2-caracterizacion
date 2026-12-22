// Flujo 3: compra de un producto con lote y vencimiento, pago al contado y comprobante de la compra.
import { aceptar, ticketsDescomprimidos } from './lib/venta.mjs';

export default async (f) => {
  const { page } = f;
  const compra = async () => ({
    proveedor: await f.valores({ nombre: '#nombreProveedor', documento: '#documentoProveedor' }),
    lineas: await f.filas(page.locator('p-table').filter({ hasText: 'Fecha de Vencimiento' })),
    total: (await f.valores({ t: '#ImporteTotal' })).t,
    foco: await f.foco(),
  });
  const linea = async () => ({
    ...(await f.valores({ lote: 'input#lote', vencimiento: '#fechaVencimiento input', cantidad: '#cant_producto', costo: '#precioUnitario', total: '#precioTotal' })),
    foco: await f.foco(),
  });
  await ticketsDescomprimidos(f);
  await f.login();

  await f.paso('abrir', () => f.abrir('/compras/compra'), async () => ({ local: await f.elegido('almacen') }));
  await f.paso('seleccionar-local', () => f.boton('Seleccionar').click(), compra);
  await f.paso('registrar-sin-productos', () => f.boton('Registrar Compra').click());
  await f.paso('proveedor-por-documento', async () => {
    const doc = page.locator('.p-inputgroup', { hasText: 'Buscar Proveedor' }).locator('input').first();
    await doc.click();
    await page.keyboard.type('80000010000');
    await page.keyboard.press('Enter');
  }, compra);
  await f.paso('buscar-producto', async () => {
    const txt = page.locator('.p-inputgroup', { hasText: 'Buscar Producto' }).locator('input').first();
    await txt.click();
    await page.keyboard.type('cod-prod1');
    await page.keyboard.press('Enter');
  }, async () => ({ filas: await f.filas(f.dialogo('Buscar Productos Para Compras').locator('p-table')), foco: await f.foco() }));
  await f.paso('elegir-producto', () =>
    f.dialogo('Buscar Productos Para Compras').locator('tbody tr').first().dblclick(), linea);
  await f.paso('vencimiento-invalido', async () => {
    await f.teclear('input#lote', 'sv-lote-ui');
    await f.teclear('#fechaVencimiento input', '31022030');
    await f.boton('Agregar Producto').click();
  }, linea);
  await f.paso('cantidad-y-costo', async () => {
    await f.teclear('#fechaVencimiento input', '31122030');
    await f.teclear('#cant_producto', '12');
    await f.teclear('#precioUnitario', '4.50');
  }, linea);
  await f.paso('agregar-producto', () => f.boton('Agregar Producto').click(), compra);
  await f.paso('registrar', () => f.boton('Registrar Compra').click(), async () => ({
    actualizarStock: await f.elegido('clsActualizado'), facturado: await f.elegido('clsFacturado'),
    comprobante: await f.elegido('clsTipoComprobante'), metodo: await f.elegido('clsMetodoPago'),
    ...(await f.valores({ total: '#montoCompra', pagado: '#montoAbonado', vuelto: '#montoVuelto' })), foco: await f.foco(),
  }));
  await f.paso('sin-factura', () => f.elegir('clsFacturado', 'No'), async () => ({ comprobante: await f.elegido('clsTipoComprobante') }));
  await f.paso('confirmar-pago', () => f.boton('Confirmar Pago').click(), async () => ({
    pregunta: (await page.locator('.p-confirm-dialog-message').innerText()).trim(),
  }));
  await f.paso('pagar-e-imprimir', () => aceptar(f), compra);
};
