# UI del legado: qué preservar y qué corregir en la v2

Resultado de `14-frontend` T1. La evidencia es el dorado de cada flujo (`golden/frontend/<flujo>.json`, paso entre
paréntesis) y sus capturas (`golden/frontend/capturas/<flujo>/`).

- **Referencia**: L1–L5 en `14-frontend/requirements.md` §3; D1–D20 en `00-evaluacion/frontend.md` §7.
- **Corregir: defectos nuevos**: fuera de D1–D20. El usuario decidió corregirlos todos en la v2 (P-FE-30, R310).

Flujos: `login`, `venta-boleta-teclado-lector` (boleta), `venta-nota-venta` (NV), `compra-con-lote` (compra),
`caja-apertura-cierre` (caja), `exportar-reporte` (reporte), `validaciones-numericas` (validaciones).

## Preservar

| # | Comportamiento | Evidencia | Referencia |
|---|---|---|---|
| P1 | El foco inicial de la venta está en el código, y vuelve ahí tras cada lectura y tras cobrar | boleta (`seleccionar-local`, `lector-mismo-codigo`, `cobrar-e-imprimir`) | L1 |
| P2 | El lector escribe y termina en Enter: agrega 1 unidad, limpia el campo y suma en la línea del mismo producto y unidad | boleta (`lector-mismo-codigo`) | L1 |
| P3 | El cliente se busca por documento con Enter, sin abrir un diálogo | boleta (`cliente-por-documento`) | L1 |
| P4 | Se puede vender sin elegir cliente: queda el genérico | NV (`lector`) | — |
| P5 | Al cobrar, el importe recibido trae el total y tiene el foco; el vuelto se calcula | boleta (`cobrar`, `recibido-y-vuelto`) | L1 |
| P6 | Al cobrar sale el ticket y queda una venta en blanco, sin más pasos | boleta (`cobrar-e-imprimir`) | L2 |
| P7 | Cobrar y cerrar caja piden confirmación | boleta (`confirmar-pago`), caja (`ejecutar-cierre-sin-sustento`) | — |
| P8 | La compra registra lote y vencimiento en la línea; el vencimiento es opcional y una fecha imposible no se acepta | compra (`vencimiento-invalido`, `agregar-producto`) | — |
| P9 | La apertura de caja propone el último cierre y exige sustento si el monto es distinto | caja (`elegir-caja`, `aperturar-sin-sustento`) | — |
| P10 | Con la caja abierta, la pantalla de venta entra directo a vender | caja (`volver-a-la-pantalla`) | — |
| P11 | PDF y Excel se descargan desde la misma pantalla, con los filtros aplicados | reporte (`exportar-excel`, `exportar-pdf`) | L5 |
| P12 | Los importes admiten 2 decimales y solo números | validaciones | L3 |
| P13 | Menú por áreas; las cajas aparecen solo si están habilitadas | login (`login-con-enter`) | L4 |

## Corregir: ya decidido en las specs

| # | Defecto | Evidencia | v2 |
|---|---|---|---|
| C1 | La respuesta del login, con los tokens, se imprime en la consola; los tokens quedan en `sessionStorage` | login (`login-con-enter`) | D10; H-FE-01 |
| C2 | Al salir, el token viaja en la ruta de un GET | login (`cerrar-sesion`) | D11; H-FE-01 |
| C3 | "¿Olvidaste tu contraseña?" lleva a la página 404 | login (`olvidaste-tu-contrasena`) | P-FE-20: Keycloak |
| C4 | Sin sesión se va a /login y se pierde la ruta pedida | login (`ruta-protegida-sin-sesion`) | H-FE-01 |
| C5 | Inicio muestra cifras fijas de la plantilla, en dólares y en inglés | login (`inicio`) | D16; H-GQL-06 |
| C6 | Cada descarga deja un enlace oculto en la página y no libera el archivo | reporte (`exportar-pdf`: 2 enlaces) | D18; H-FE-07 |
| C7 | 24 de 28 plantillas, incluidos los 4 tickets, dan 500 dentro del JAR: la venta queda cobrada sin ticket | NV (`cobrar-ticket-falla`), reporte (`exportar-pdf-que-falla`) | P-REP-03; H-FE-07 |
| C8 | Un producto con lotes sale del lote vencido sin avisar | boleta (`lector-producto-con-lotes`: lote de 2022) | `07-inventario` (candidato 12) |
| C9 | La diferencia de apertura se cuenta dos veces en el cierre (75.00 en vez de 57.00) | caja (`cerrar-caja`) | P-CAJ-06 (R287) |
| C10 | La letra de serie rechaza ñ y tildes, y no filtra lo que se envía | validaciones (`letra-de-serie`) | D20; H-FE-08 |

## Corregir: defectos nuevos (P-FE-30, R310)

| # | Defecto nuevo | Evidencia | v2 |
|---|---|---|---|
| N1 | **Dos lecturas seguidas del lector se pierden.** Si la segunda llega antes de la respuesta de la primera, los códigos se juntan en uno inexistente y se crean dos ventas vacías | NV (`dos-lecturas-seguidas`) | Limpiar el campo al leer, encolar las lecturas y crear un solo borrador |
| N2 | **La pantalla muestra un valor y envía otro.** `appSoloNumeros` corrige solo lo visible: "12.345" se ve "12.34" y se envía "12.345"; "12a" se ve "12" y se envía "12a" | validaciones (`precio-de-producto`, `numero-de-comprobante`) | El campo muestra siempre el valor del formulario |
| N3 | La coma decimal se descarta: "1,50" pasa a ser 150 | validaciones (`precio-de-producto`, `costo-de-compra`) | Aceptar o rechazar el texto; nunca multiplicar el importe |
| N4 | Al pegar no hay filtro en cantidad ni costo ("-5", "12a", "1e3"); el costo admite "1.2.3" y 3 decimales | validaciones (`cantidad-de-venta`, `costo-de-compra`) | Validación del formulario |
| N5 | Con una letra en el importe recibido, el vuelto muestra "NaN" | validaciones (`importe-recibido-con-letra`) | Error en el campo |
| N6 | Un código inexistente crea igual la venta vacía, y el texto queda en el campo: la lectura siguiente se le suma | boleta (`lector-codigo-inexistente`) | Crear el borrador con el primer producto válido; seleccionar el texto tras el error |
| N7 | Se puede recibir menos que el total: el vuelto queda en negativo, sin aviso de que será un cobro parcial | boleta (`recibido-menor-que-el-total`) | Pedir elegir crédito o completar el pago |
| N8 | Factura viene elegida aunque el cliente no tenga RUC | boleta (`cobrar`) | Sugerir el comprobante según el documento del cliente |
| N9 | Cobrar no se puede terminar solo con teclado de forma directa: Enter en el importe no hace nada | boleta (`enter-no-confirma`) | Atajos de design §5 (P-FE-29) |
| N10 | Tras un ticket fallido se ven a la vez "Cobrado Exitosamente" y "Error Interno", y no se ofrece reimprimir | NV (`cobrar-ticket-falla`) | Aviso propio y reintento |
| N11 | Clave incorrecta: "No se enviaron los datos correctamente", igual que con campos vacíos | login (`clave-incorrecta`, `campos-vacios`) | Lo cubre Keycloak |
| N12 | El cierre de caja con faltante no exige sustento y termina sin mensaje | caja (`ejecutar-cierre-sin-sustento`, `confirmar-cierre`) | P-CAJ-01, más un mensaje de resultado |
| N13 | El diálogo "Editar Producto" tiene un botón "Agregar Producto" | boleta (`editar-cantidad`) | "Guardar" |
| N14 | En la compra no hay entrada por código, y elegir al proveedor ya crea la compra | compra (`proveedor-por-documento`, `buscar-producto`) | Lector también en Compras; crear el borrador con la primera línea |
| N15 | "Actualizar Stocks: Si" y "Facturado: Si" vienen elegidos al registrar la compra | compra (`registrar`) | Recepción y comprobante explícitos (`08-compras`) |
| N16 | Los listados de reporte y de marcas se piden dos veces al abrir | reporte (`abrir`, `abrir-marcas`) | Una petición por pantalla (H-FE-04) |

## Observado fuera de los dorados

- **Dos logins simultáneos del mismo usuario lo dejan sin acceso.** Al correr flujos en paralelo, `oauth_access_token`
  quedó con dos filas para el mismo `authentication_id` y todo login posterior falló
  (`IncorrectResultSizeDataAccessException`) hasta restaurar la BD. No se graba porque depende del momento exacto. En la v2
  no aplica: las sesiones las gestiona Keycloak.
- Los enlaces rotos de Inicio que cita D16 están dentro de un comentario del HTML: no se muestran.
