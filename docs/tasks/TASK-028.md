# TASK-028: Borrar y mover archivos, y peticiones HTTP

- Estado: Hecha
- Fase: F2
- Depende de: 027
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Completar las operaciones propias del producto (ADR-0021): borrar y mover/renombrar dentro del directorio, y una petición HTTP con resultado acotado. Son facilidades; la IA también puede usar la terminal.

## Alcance

- `delete_path` y `move_path` con límites de raíz, sin secretos ni zonas sensibles, efecto mostrado antes de aprobar; clase "cambio de archivos".
- `http_request {method, url, headers?, body?}` con timeout, tope de respuesta, salida larga por `read_output`; clase "red".

## Criterios de aceptación

- [x] Pruebas del motor de las tres herramientas (incluidos escapes por symlink y secretos).
- [x] E2E: borrar un archivo con aprobación desde el panel.

## Evidencia

2026-12-02:

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo en verde.
  - `internal/workspace/fileops_test.go`: borrar archivo, carpeta (pide `recursive`), carpeta vacía y enlace (se borra el enlace, no su destino); borrar una carpeta con enlaces a la raíz y fuera de ella no toca nada más; rechazos: raíz, rutas absolutas, `..`, rutas a través de un symlink que sale de la raíz, secretos (`.env`, `.ssh`), carpetas que contienen un secreto (`certs`), `.git`; conflictos (algo cambia entre propuesta y ejecución → no se hace nada); estado tras corte (no ocurrió / ocurrió / no se sabe). Mover: archivo (crea carpetas, contenido igual), carpeta, rechazos (destino existente, destino secreto o en `.git`, fuera de la raíz o a través de un symlink que sale, origen secreto, carpeta dentro de sí misma), conflictos, cambio solo de mayúsculas, y que ninguna corre por el registro sin propuesta. Dos mutaciones (quitar la comprobación de secretos dentro de la carpeta; resolver la carpeta contenedora mal) hacen fallar las pruebas.
  - `internal/httpreq/httpreq_test.go`: petición con método, cabeceras y cuerpo tal cual (sin cookies), respuesta con estado, cabeceras y cuerpo; rechazos (método, esquema, URL sin host, usuario en la URL, cuerpo en GET, timeout, cabeceras inválidas o con salto de línea, `Host`, cuerpo grande); redirección seguida en el mismo sitio y no seguida a otro; cuerpo largo recortado sin partir caracteres, binario descrito, sin tipo, vacío; timeout y puerto cerrado; estado tras corte por método; registro con clase red y esquema de mapa para `headers`.
  - `internal/run/effect_test.go`: en Preguntar borrar y mover esperan con su plan, aprobado ocurre y rechazado no (la IA recibe el rechazo); conflicto llega a la IA; propuestas inválidas se rechazan sin preguntar; Aceptar cambios aprueba borrar y no la red, Sin preguntar aprueba todo; cortes: antes de borrar → al reanudar se borra una vez; después de mover → se confirma sin repetir; POST → indeterminada; GET → se repite.
  - `internal/service/effect_test.go`: `runs.get` describe borrar (cuentas y rutas), mover (origen y destino) y HTTP (método, URL, cabeceras, cuerpo); `runs.decide` aprueba o rechaza.
- `agentd run --script … --approve yes "borra old"`: el CLI muestra la carpeta y su contenido y la borra.
- `E2E_ONLY=effects node scripts/extension-e2e.mjs`: en verde. El panel muestra "Borrar viejo.txt" con el aviso de que es para siempre; un clic de script no aprueba; aprobado, se borra solo ese archivo y el resultado llega al chat; "Mover notas.txt → docs/notas.txt" rechazado no se mueve y la IA recibe el rechazo; los pasos dicen "aprobado y hecho" y "rechazado". Capturas revisadas.
- `node scripts/extension-e2e.mjs` completo: 388 comprobaciones en verde, sin fallos (las secciones anteriores siguen pasando).
- Desde `desktop/`: `go test -race .` y `pnpm exec tsc --noEmit` en verde tras regenerar los bindings.
- Detalles en ADR-0021 ("Notas de implementación (TASK-028)"). Extensión 0.6.0.

## Notas

- De TASK-027: solo `apply_patch` y `run_command` pasan por propuesta (`propose`/`proposeCommand` → `awaitOrApprove` en `internal/run/runner.go`). Una herramienta del registro con efectos y sin camino propio corre **sin aprobación** en cualquier modo. Las tres nuevas necesitan su propuesta (efecto o destino guardado en `actions.proposal`) y pasar por `awaitOrApprove`, que ya decide con su `Class` (`tools.ClassFileChange`, `tools.ClassNetwork`). El panel muestra hoy tarjetas de aprobación solo para `proposal` (parche) y `command`.


