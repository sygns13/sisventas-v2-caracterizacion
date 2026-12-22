# CLAUDE.md — sisventas-v2/caracterizacion

Guía para Claude Code en este repo. Spec: [`../../.specs/01-plataforma/`](../../.specs/01-plataforma/) (requirements, design, tasks). Estructura de repos: ADR-018 (`../../.specs/adr/`).

## Qué es

Arnés de caracterización (ADR-016): levanta el legado en un compose aislado (`legado-ref`) y graba respuestas doradas normalizadas.

## Comandos

- `task legado:snapshot [SRC=dump|local]` — snapshot en el volumen `sv-legado-snapshot` (`local` = `mysqldump` de solo lectura, R12).
- `task legado:up` / `legado:down` / `legado:down:volumes` / `legado:logs -- gateway` — ciclo de vida de `legado-ref`.
- `task legado:test [ESC=<componente>/<nombre>] [ACTUALIZAR=1]` — escenarios contra `golden/` (ACTUALIZAR reescribe).
- `task legado:ui:up` (tras `legado:up`), `legado:ui [ESC=frontend/<nombre>] [ACTUALIZAR=1]`, `legado:ui:verificar` — flujos de navegador (Playwright).
- `task legado:verificar` — pruebas de T9: humo ×2 = mismo dorado, `git status` del legado limpio, `MySQL80` sin escrituras.
- `task test` (unitarias; una sola: `task test -- -run TestCorrer ./internal/ejecutor`), `task lint` (golangci-lint en contenedor), `task secretos` (gitleaks).

## Arquitectura

- `compose.legado-ref.yaml`: MySQL 8.0.28 + security/backend/gateway construidos con los `Dockerfile` del legado. Red `sv-legado-ref` interna; solo el gateway se publica en `127.0.0.1:${SV_LEGADO_PORT}`. `backend-descomprimido` (misma imagen, JAR descomprimido, ruta `/api/descomprimido/**`) solo para reportes y tickets: 24 de 28 plantillas dan 500 dentro del JAR. `pdf`: `pdftotext` fijado en `versions.env`. El servicio `cli` (perfil `herramientas`) crea el snapshot y lee contadores del `MySQL80`.
- `cmd/arnes` (Go): `snapshot`, `restaurar`, `probar`, `verificar`. `internal/`: `config` (entorno), `legado` (lee `application.properties` en runtime), `legadoref` (docker compose exec/run), `escenario` (YAML), `ejecutor` (HTTP con deadline), `documento` (XLSX → CSV, texto de PDF), `normalizar`, `dorado`.
- `escenarios/<componente>/<nombre>.yaml` → `golden/<componente>/<nombre>.json`. Formato en `README.md`.
- UI (`escenarios/frontend/`): `ui: true` + `<nombre>.mjs` (ayudas en `lib/`). Servicios `legado-frontend` y `playwright`, perfil `ui`. En git van el dorado y las capturas; nunca las trazas (`tmp/frontend`, llevan tokens y la clave). No correr flujos en paralelo. Lista preservar/corregir: `escenarios/frontend/COMPORTAMIENTOS.md`.
- Solo lectura sobre `../../Java-Backend`, `../../Angular-Frontend` y `../../bd`. No escribir en el MySQL local del host (MySQL80:3306).
- Los dorados no llevan secretos: los tokens se reemplazan por `<TOKEN>` y el arnés falla si aparece un valor sensible conocido. Las peticiones no se graban.
- Cuando un escenario registra un bug conocido del legado, anotar `decision_v2` (corregir o preservar) con la referencia.
- Datos que el legado no deja crear por API: sección `preparacion:` (SQL de escritura solo en la copia `legado-ref`, R117). Usuarios extra por API con `{{clave_prueba}}`; nombres `sv-*` y emails `@ejemplo.test`.
- Reportes: `preparacion` con `archivo: reportes/datos-sinteticos.sql` (reemplaza datos personales en la copia; en un PDF no se puede normalizar por columna). Solo se normaliza la fecha de impresión, no las de los datos.
- Claims y datos personales del dump se normalizan en los dorados (R118); también `fecha`/`timestamp` de los errores y `password` (hash) de las altas.

## Reglas de oro

- No modificar nada fuera de `sisventas-v2/`. El legado (`Angular-Frontend`, `Java-Backend`, `bd`) es solo lectura.
- Sin secretos en git: `.env`, certificados y llaves están en `.gitignore`; `gitleaks detect` debe salir limpio. No copiar secretos del legado.
- E/S no bloqueante, deadlines y cancelación (ADR-007). Multiempresa: tenant del token + RLS (ADR-005).
- Si una decisión no está en la spec o en una ADR aceptada: detenerse y preguntar.
- Rama principal `master`. Una tarea de `tasks.md` = una rama `tarea/<spec>-<Tn>` = un PR. Commits convencionales. Sin merge sin revisión del usuario.
- Al terminar una tarea: marcar la casilla en `.specs/<spec>/tasks.md`, actualizar `trazabilidad.md`/`preguntas.md` si corresponde y este archivo si cambian comandos o convenciones.
