# CLAUDE.md — sisventas-v2/caracterizacion

Guía para Claude Code en este repo. Spec: [`../../.specs/01-plataforma/`](../../.specs/01-plataforma/) (requirements, design, tasks). Estructura de repos: ADR-018 (`../../.specs/adr/`).

## Qué es

Arnés de caracterización (ADR-016): levanta el legado en un compose aislado (`legado-ref`) y graba respuestas doradas normalizadas.

## Comandos

- Pendiente (T9): `task legado:up`, `task legado:test`.
- `gitleaks detect` — escaneo de secretos.

## Arquitectura

- Pendiente (T9): compose `legado-ref`, escenarios, normalizadores, `task legado:up` / `legado:test`.
- Solo lectura sobre `../../Java-Backend`, `../../Angular-Frontend` y `../../bd`. No escribir en el MySQL local del host (MySQL80:3306).

## Reglas de oro

- No modificar nada fuera de `sisventas-v2/`. El legado (`Angular-Frontend`, `Java-Backend`, `bd`) es solo lectura.
- Sin secretos en git: `.env`, certificados y llaves están en `.gitignore`; `gitleaks detect` debe salir limpio. No copiar secretos del legado.
- E/S no bloqueante, deadlines y cancelación (ADR-007). Multiempresa: tenant del token + RLS (ADR-005).
- Si una decisión no está en la spec o en una ADR aceptada: detenerse y preguntar.
- Rama principal `master`. Una tarea de `tasks.md` = una rama `tarea/<spec>-<Tn>` = un PR. Commits convencionales. Sin merge sin revisión del usuario.
- Al terminar una tarea: marcar la casilla en `.specs/<spec>/tasks.md`, actualizar `trazabilidad.md`/`preguntas.md` si corresponde y este archivo si cambian comandos o convenciones.
