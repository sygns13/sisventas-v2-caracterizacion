// Flujo 2: venta completa con teclado y lector: agregar por código, cantidad, cliente, cobrar (boleta) e imprimir.
import { COD_CON_LOTE, COD_SIN_LOTE, aceptar, leer, pago, seleccionarLocal, ticketsDescomprimidos, venta } from './lib/venta.mjs';

export default async (f) => {
  const { page } = f;
  await ticketsDescomprimidos(f);
  await f.login();

  await f.paso('abrir', () => f.abrir('/ventas/venta'), async () => ({ local: await f.elegido('almacen'), foco: await f.foco() }));
  await seleccionarLocal(f);
  await f.paso('lector-codigo-inexistente', () => leer(f, 'sv-no-existe'), () => venta(f));
  await f.paso('lector-despues-del-error', async () => {
    await page.locator('#codigoProducto').press('ControlOrMeta+a');
    await leer(f, COD_SIN_LOTE);
  }, () => venta(f));
  await f.paso('lector-mismo-codigo', () => leer(f, COD_SIN_LOTE), () => venta(f));
  await f.paso('lector-producto-con-lotes', () => leer(f, COD_CON_LOTE), () => venta(f));

  await f.paso('editar-cantidad', async () => {
    await page.locator('tr', { hasText: COD_SIN_LOTE }).locator('button.p-button-success').click();
    await f.quieto();
    await f.teclear('#cant_producto_stock', '5');
  }, async () => ({
    ...(await f.valores({ cantidad: '#cant_producto_stock', disponible: '#cant_unit_stock', unitario: '#precioUnitario', total: '#precioTotal' })),
    boton: await f.dialogo('Editar Producto').locator('button.p-button-raised').first().innerText(), // dice "Agregar"
  }));
  await f.paso('guardar-cantidad', () => f.dialogo('Editar Producto').getByRole('button', { name: 'Agregar Producto' }).click(), () => venta(f));

  await f.paso('cliente-por-documento', async () => {
    const doc = page.locator('.p-float-label', { hasText: 'Documento de Identidad' }).locator('input').first();
    await doc.click();
    await leer(f, '90000010');
  }, () => venta(f));

  await f.paso('cobrar', () => f.boton('Cobrar Venta').click(), () => pago(f));
  await f.paso('elegir-boleta', () => f.elegir('clsTipoComprobante', 'Boleta'), () => pago(f));
  await f.paso('recibido-menor-que-el-total', () => f.teclear('#montoAbonado', '20'), () => pago(f));
  await f.paso('recibido-y-vuelto', () => f.teclear('#montoAbonado', '50'), () => pago(f));
  await f.paso('enter-no-confirma', () => page.locator('#montoAbonado').press('Enter'), () => pago(f));
  await f.paso('confirmar-pago', () => f.boton('Confirmar Pago').click(), async () => ({
    pregunta: (await page.locator('.p-confirm-dialog-message').innerText()).trim(), foco: await f.foco(),
  }));
  await f.paso('cobrar-e-imprimir', () => aceptar(f), () => venta(f));
};
