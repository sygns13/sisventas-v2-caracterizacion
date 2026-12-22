// Flujo 5: exportar un reporte (Excel y PDF) y qué se ve cuando la exportación falla.
export default async (f) => {
  const { page } = f;
  const filtros = async () => f.valores({ desde: '#fechaInicio input', hasta: '#fechaFinal input' });
  const enlaces = () => page.locator('body > a[download]').count(); // <a> que cada descarga deja en la página (D18)
  await f.login();

  await f.paso('abrir', () => f.abrir('/reporte/ventas-detalladas'), async () => ({ ...(await filtros()) }));
  await f.paso('fecha-incompleta', async () => {
    await f.teclear('#fechaInicio input', '0112');
    await f.boton('Exportar a Excel').click();
  }, filtros);
  await f.paso('rango-con-ventas', async () => {
    await f.teclear('#fechaInicio input', '14122025'); // cada filtro busca al cambiar, sin botón
    await f.teclear('#fechaFinal input', '15122025');
  }, async () => ({ ...(await filtros()), filas: (await f.filas(page.locator('p-table').first())).length }));
  await f.paso('exportar-excel', () => f.boton('Exportar a Excel').click(), async () => ({ enlacesSinQuitar: await enlaces() }));
  await f.paso('exportar-pdf', () => f.boton('Exportar a PDF').click(), async () => ({ enlacesSinQuitar: await enlaces() }));

  await f.paso('abrir-marcas', () => f.abrir('/reporte/marcas'));
  await f.paso('exportar-pdf-que-falla', () => f.boton('Exportar a PDF').click(), async () => ({ enlacesSinQuitar: await enlaces() }));
};
