# sisventas-v2 — caracterizacion

Arnés de caracterización del legado + compose `legado-ref` (ADR-016). Genera archivos dorados (sin secretos ni tokens) que las tareas T1 de cada spec usan como referencia.

- Spec: `.specs/01-plataforma/` (design §8, H-PLT-09, T9) en el workspace `SistemaVentas2020`.
- Estructura de repos: ADR-018.
- Licencia: propietaria, todos los derechos reservados (ver `LICENSE`).

## Requisitos

Docker Desktop, Go (versión de `go.mod`), go-task, `gitleaks`. Repos hermanos: `../plataforma` (genera `.env`) y el workspace legado en `../..` (`Java-Backend`, `Angular-Frontend`, `bd`), que solo se lee.

## Uso

```sh
task legado:snapshot              # snapshot desde bd/dump_sysventas_16-12-2025.sql (volumen sv-legado-snapshot)
task legado:snapshot SRC=local    # alternativa: mysqldump de solo lectura del MySQL80 del host (R12)
task legado:up                    # MySQL 8.0.28 + security, backend y gateway del legado (build la 1.ª vez: ~3 min)
task legado:test                  # todos los escenarios contra sus dorados
task legado:test ESC=plataforma/humo-marcas ACTUALIZAR=1   # (re)grabar un dorado
task legado:verificar             # pruebas de T9 (ver abajo)
task legado:ui:up                 # UI del legado (ng serve) y Playwright, después de legado:up (1.ª vez: varios minutos)
task legado:ui                    # flujos de navegador contra golden/frontend [ESC=frontend/login] [ACTUALIZAR=1]
task legado:ui:verificar          # cada flujo 2 veces, git del legado limpio y MySQL80 sin escrituras
task legado:down                  # detener (conserva snapshot y datos); legado:down:volumes los borra
task test / task lint / task secretos
```

`task env` (lo llaman las tareas `legado:*`) crea `.env` desde `.env.example` con valores aleatorios.

## Cómo funciona

```
escenarios/<componente>/<nombre>.yaml ──► arnes probar ──► golden/<componente>/<nombre>.json
                                           │ 1. restaura el snapshot (y la clave del usuario de prueba)
                                           │    + `preparacion` del escenario, si tiene (SQL en la copia)
                                           │ 2. token: POST /api/security/oauth/token (cliente leído en runtime)
                                           │ 3. pasos HTTP contra el gateway (127.0.0.1:SV_LEGADO_PORT)
                                           │ 4. verificaciones SQL de solo lectura en el MySQL legado-ref
                                           └ 5. normaliza, revisa que no haya secretos y compara
```

- **Aislamiento.** Red `sv-legado-ref` interna (`internal: true`): el legado no tiene salida al host y no puede alcanzar el `MySQL80`. Solo el gateway se publica, y en `127.0.0.1`. El servicio `cli` (perfil `herramientas`) es el único que habla con el host, solo con `mysqldump --single-transaction` y `SHOW GLOBAL STATUS`.
- **Legado sin modificar.** Las imágenes se construyen con los `Dockerfile` del legado tal cual (contexto de solo lectura). La configuración se pasa por entorno (`SPRING_DATASOURCE_*`, `ZUUL_ROUTES_*`), como en su compose de producción.
- **Reportes (`12-reportes` T1).** 24 de las 28 plantillas Jasper no se pueden leer dentro del JAR (500, dorado `reportes/plantillas-dentro-del-jar`). El servicio `backend-descomprimido` corre la misma imagen con el JAR descomprimido y se pide por `/api/descomprimido/**` en vez de `/api/backend/**`. El `backend` normal no cambia.
- **PDF y XLSX.** El arnés los reconoce por su firma y guarda texto: del XLSX, un CSV por hoja (sin filas ni columnas vacías); del PDF, las líneas de `pdftotext -layout` (servicio `pdf`, poppler fijado en `versions.env`, sin red). Las imágenes (QR) no salen.
- **Secretos.** El client id y el secreto OAuth, y las credenciales del `MySQL80` (solo para la verificación), se leen en runtime de `Java-Backend/sisventas-security/src/main/resources/application.properties` y no se escriben en disco. El MySQL del contenedor usa una clave nueva de `.env`. El snapshot (hashes y tokens del legado, P-SEG-11) vive solo en el volumen `sv-legado-snapshot`.
- **Usuario de prueba.** En la copia restaurada, el hash de `SV_LEGADO_USUARIO_PRUEBA` (por defecto `admin2`, empresa 1) se reemplaza por `bcrypt(SV_LEGADO_CLAVE_PRUEBA)`. El dump original no cambia.
- **Dorados.** Guardan solo respuestas (estado y cuerpo) y filas de las verificaciones, en JSON con claves ordenadas. Los tokens (`access_token`, `refresh_token`, `jti` y cualquier JWT) se reemplazan siempre por `<TOKEN>`. Cada escenario agrega sus reglas en `normalizar`. Si el resultado contiene la clave de prueba, su hash de preparación, el secreto del cliente o un token, la ejecución falla.

## Flujos de UI (`14-frontend` T1)

Un escenario de `escenarios/frontend/` lleva `ui: true` y un flujo de Playwright con el mismo nombre (`<nombre>.mjs`). El arnés restaura y prepara la copia igual que en los demás, corre el flujo y añade las verificaciones SQL. `task legado:test` no los incluye.

- **Servicios** (perfil `ui`, sin puertos publicados). `legado-frontend`: `ng serve` con el código del legado montado en solo lectura; la imagen solo lleva `node_modules`, porque la red interna no tiene internet. `playwright`: Chromium con `--host-resolver-rules`, que lleva `localhost:4200` y `localhost:8020` (fijo en `environment.ts`) a los contenedores.
- **Dorado** (`golden/frontend/<nombre>.json`). Por paso: ruta, peticiones al backend (método, ruta, estado), avisos, descargas, errores de consola y los valores de pantalla que el flujo observa. La fecha de hoy queda como `<HOY>`.
- **Capturas** (`golden/frontend/capturas/<nombre>/`). Referencia visual: se reemplazan con `ACTUALIZAR=1` y no se comparan.
- **Trazas** (`tmp/frontend/<nombre>/traza.zip`, se abren con `npx playwright show-trace`). Llevan la clave de prueba, los tokens y el secreto del cliente OAuth: no van a git ni se comparten.
- **Un flujo a la vez.** Comparten BD y usuario, y dos logins simultáneos del mismo usuario lo dejan sin acceso en el legado.
- **Resultado:** [`escenarios/frontend/COMPORTAMIENTOS.md`](escenarios/frontend/COMPORTAMIENTOS.md), qué preservar y qué corregir en la v2.

## Formato de escenario

```yaml
nombre: humo-marcas                 # igual al nombre del archivo
descripcion: …
referencias: [01-plataforma/tasks.md T9]
decision_v2: …                      # si caracteriza un bug: corregir o preservar, con referencia
preparacion:                        # opcional (R117): datos que el legado no deja crear por API
  - nombre: empresa-2
    sql: |                          # escritura SOLO en la copia legado-ref, tras restaurar y antes del token
      INSERT INTO empresas (id, razonsocial, activo, borrado) VALUES (2, 'X', 1, 0);
      INSERT INTO users (name, password, …) VALUES ('sv-x', '{{hash_clave_prueba}}', …);
      # variables: usuario_prueba, hash_clave_prueba (bcrypt de la clave de prueba). Sin USE, GRANT, usuarios, bases ni archivos
  - nombre: datos-sinteticos        # o un archivo compartido, en vez de sql: escenarios/<componente>/<nombre>.sql
    archivo: reportes/datos-sinteticos.sql
pasos:
  - nombre: crear
    metodo: POST                    # GET POST PUT DELETE PATCH
    ruta: /api/backend/marcas
    auth: usuario                   # usuario (Bearer, por defecto) | cliente (Basic) | ninguna
    cuerpo: {nombre: "X"}           # JSON; o `formulario:` (x-www-form-urlencoded)
    estado: 200                     # obligatorio
    capturar: {id_marca: id}        # ruta con puntos en la respuesta (a.b.0.c)
  - nombre: leer
    metodo: GET
    ruta: /api/backend/marcas/{{id_marca}}   # variables: capturadas, usuario_prueba, clave_prueba
    estado: 200
  - nombre: login-otro-usuario      # login como otro usuario: capturar el token y mandarlo como cabecera
    metodo: POST
    ruta: /api/security/oauth/token
    auth: cliente
    formulario: {grant_type: password, username: sv-x, password: "{{clave_prueba}}"}
    estado: 200
    capturar: {access_x: access_token}   # se captura el valor real; en el dorado queda <TOKEN>
  - nombre: como-otro-usuario
    metodo: GET
    ruta: /api/backend/marcas
    auth: ninguna
    cabeceras: {Authorization: "Bearer {{access_x}}"}
    estado: 200
verificaciones:                     # una sentencia SELECT/SHOW/WITH
  - nombre: total
    sql: SELECT COUNT(*) AS total FROM marcas
normalizar:
  claves: {timestamp: <FECHA>}      # clave JSON (cualquier nivel) → reemplazo
  patrones: [{regex: '\d{4}-\d{2}-\d{2}', reemplazo: <DIA>}]   # admite grupos: '$1<HOY>'. En PDF y XLSX se aplica por línea
```

## Verificación (T9)

`task legado:verificar` comprueba:
- dos ejecuciones del humo producen el mismo dorado;
- `git status` de los 4 repos legado sigue limpio y sin cambios;
- los contadores de escritura del `MySQL80` del host (`Com_insert|update|delete…`, `Innodb_rows_*`) no cambian.
