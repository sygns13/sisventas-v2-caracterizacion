// Flujo 4: apertura de caja con diferencia, venta en efectivo y cierre con faltante.
import { COD_SIN_LOTE, aceptar, leer, venta } from './lib/venta.mjs';

export default async (f) => {
  const { page } = f;
  const apertura = async () => ({
    ...(await f.valores({ ultimoCierre: '#txtMontoCajaPrevio', inicio: '#txtMontoCajaInicio', diferencia: '#txtMontoCajaDiferencia', sustento: '#txtSustentoCajaInicio' })),
    foco: await f.foco(),
  });
  const cierre = async () => ({
    ...(await f.valores({ inicio: '#txtMontoCajaInicioCierre', calculado: '#txtMontoCajaCalculadoCierre', real: '#txtMontoCajaRealCierre', diferencia: '#txtMontoCajaDiferenciaCierre', sustento: '#txtSustentoCajaSustentoCierre' })),
    foco: await f.foco(),
  });
  const abrir = f.boton('Seleccionar y Aperturar Caja');
  await f.login();

  await f.paso('abrir', () => f.abrir('/ventas/venta'), async () => ({
    cajas: await f.filas(page.locator('p-table')), ...(await apertura()),
  }));
  await f.paso('aperturar-sin-elegir-caja', () => abrir.click());
  await f.paso('elegir-caja', () => page.getByRole('row', { name: /caja 1/ }).locator('p-checkbox').click(), apertura);
  await f.paso('monto-distinto-del-cierre', () => f.teclear('#txtMontoCajaInicio', '50'), apertura);
  await f.paso('aperturar-sin-sustento', () => abrir.click(), apertura);
  await f.paso('aperturar', async () => {
    await f.teclear('#txtSustentoCajaInicio', 'sv-sencillo');
    await abrir.click();
  }, async () => ({ ...(await venta(f)), cajaEnPantalla: await page.getByText('caja 1', { exact: true }).count() }));

  await page.locator('#codigoProducto').click();
  await leer(f, COD_SIN_LOTE);
  await f.quieto();
  await f.boton('Cobrar Venta').click();
  await f.quieto();
  await f.elegir('clsTipoComprobante', 'Nota de Venta');
  await f.quieto();
  await f.boton('Confirmar Pago').click();
  await f.paso('venta-en-efectivo', () => aceptar(f), () => venta(f));

  await f.paso('volver-a-la-pantalla', () => f.abrir('/ventas/venta'), () => venta(f));
  await f.paso('cerrar-caja', () => f.boton('Cerrar Caja de Ventas').click(), cierre);
  await f.paso('monto-real-menor', () => f.teclear('#txtMontoCajaRealCierre', '55'), cierre);
  await f.paso('ejecutar-cierre-sin-sustento', () => f.boton('Ejecutar Cierre de Caja').click(), async () => ({
    pregunta: (await page.locator('.p-confirm-dialog-message').innerText()).trim(),
  }));
  await f.paso('confirmar-cierre', () => aceptar(f), async () => ({
    cajas: await f.filas(page.locator('p-table').first()), ...(await apertura()),
  }));
};
