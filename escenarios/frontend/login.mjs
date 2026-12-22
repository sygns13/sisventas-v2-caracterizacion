// Flujo 1: login, sesión, menú, ruta protegida y cierre de sesión.
export default async (f) => {
  const { page } = f;
  const sesion = () => page.evaluate(() => Object.keys(sessionStorage).sort());

  await f.paso('ruta-protegida-sin-sesion', async () => {
    await f.abrir('/ventas/venta');
    await page.waitForURL('**/login');
  }, async () => ({ sesion: await sesion(), foco: await f.foco() }));

  await f.paso('clave-incorrecta', async () => {
    await page.locator('#user').fill(f.usuario);
    await page.locator('#password').fill('sv-clave-incorrecta');
    await f.boton('ACCEDER').click();
  }, async () => ({
    sesion: await sesion(),
    tarjetaDeError: await page.locator('p-card').count(),
    claveSeConserva: (await page.locator('#password').inputValue()) !== '',
  }));

  await f.paso('campos-vacios', async () => {
    await f.abrir('/login');
    await f.boton('ACCEDER').click();
  }, async () => ({ sesion: await sesion() }));

  await f.paso('olvidaste-tu-contrasena', async () => {
    await page.getByText('¿Olvidaste tu contraseña?').click();
    await page.waitForTimeout(500);
  });

  await f.paso('login-con-enter', async () => {
    await f.abrir('/login');
    await page.locator('#user').fill(f.usuario);
    await page.locator('#password').fill(f.clave);
    await page.locator('#password').press('Enter');
    await page.waitForURL('**/principal');
  }, async () => ({
    sesion: await sesion(),
    menu: await page.locator('app-menu, .layout-menu').first().evaluate((m) =>
      [...m.querySelectorAll('a')].map((a) => a.textContent.trim()).filter(Boolean)),
  }));

  await f.paso('recargar-conserva-la-sesion', async () => {
    await page.reload();
  }, async () => ({ sesion: await sesion() }));

  // Datos fijos de la plantilla (D16). Los enlaces rotos que cita D16 están dentro de un comentario del HTML.
  await f.paso('inicio', async () => {}, async () => ({
    tarjetas: (await page.locator('app-principal .p-grid').first().innerText()).replace(/\s+/g, ' ').trim(),
    enlaces: await page.locator('app-principal a[href]').count(),
  }));

  await f.paso('cerrar-sesion', async () => {
    await f.abrir('/principal');
    await f.quieto();
    await page.locator('.layout-topbar-item').filter({ has: page.locator('img') }).last().locator('a').first().click();
    await page.locator('app-topbar').getByText('Cerrar Sesión').click();
    await page.waitForURL('**/login');
  }, async () => ({ sesion: await sesion() }));
};
