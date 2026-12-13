# TASK-093: Pruebas de punta a punta del flujo nuevo

- Estado: Hecha
- Fase: F7
- Depende de: TASK-092
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Dejar una batería de punta a punta en Chrome real que cubra el flujo del reenfoque, sobre un sitio de pruebas reducido a lo que queda.

## Alcance

- `scripts/extension-e2e.mjs` se reescribe alrededor de los escenarios nuevos y pierde los de chats, traspasos, memoria, licencia, idiomas, primer uso, exportación, banco, conectores propuestos y Python/Node incluidos.
- Escenarios:
  - `basico`: botón apagado (sin motor), botón encendido, ciclo completo, cierre en prosa, botón apagado otra vez.
  - `permisos`: aprobar, rechazar con motivo, aprobar un paso entero, modo sin preguntar.
  - `comandos`: comandos de PowerShell, código de salida, tiempo agotado, proceso en segundo plano y su parada.
  - `codigo`: recorrer un repositorio de prueba, buscar, leer, parchear y comprobar el archivo byte a byte.
  - `interrupcion`: la persona escribe a mano a mitad del ciclo y lo detiene; el sitio no deja enviar y el ciclo se detiene con su aviso.
  - `ajustes`: los cuatro ajustes y la carpeta recordada por conversación.
  - `mcp`: un servidor MCP local configurado a mano, con su aprobación.
- `testsite/`: se quitan los parámetros que ya no existen (`convmax`, `shared_count`, `limit_after`, `count_key`, `prose_unmarked`) y los guiones de las funciones borradas. Los guiones que queden tienen su variante de PowerShell.
- `scripts/e2e-platform.mjs` se queda solo con Windows.
- Se borran `scripts/testsite-e2e.mjs` si ya no aporta, `scripts/host-e2e.mjs` se recorta a lo que queda.

## Criterios de aceptación

- [x] `node scripts/extension-e2e.mjs` pasa entero en Chrome real headless.
- [x] Cada escenario corre suelto con `E2E_ONLY=<nombre>`.
- [x] Con `E2E_SHOTS=<carpeta>` quedan capturas del panel y del botón, revisadas una por una.
- [x] Tras la batería no queda ningún motor de prueba vivo.

## Evidencia

Windows 11, 2026-12-12, Chrome real headless:

- `node scripts/extension-e2e.mjs`: **152 comprobaciones en verde**, siete escenarios (`basico`, `permisos`, `comandos`, `codigo`, `interrupcion`, `mcp`, `ajustes`). Cada uno corre suelto con `E2E_ONLY=<nombre>` (los siete se corrieron sueltos durante el desarrollo).
- Capturas con `E2E_SHOTS` (14, entre panel y botón), revisadas una por una.
- Sin motores de prueba vivos al terminar (`Get-CimInstance Win32_Process -Filter "Name='agentd.exe'"` da 0).
- `node scripts/host-e2e.mjs`, `node scripts/testsite-e2e.mjs` y `node scripts/css-check.mjs` en verde.

Qué cubre cada escenario:

- `permisos`: aprobar un comando, rechazar otro con motivo (el motivo llega a la IA en el mensaje siguiente), aprobar un paso de dos acciones juntas, y el modo "Sin preguntar" elegido en los ajustes con su confirmación (ninguna tarjeta, el comando corre).
- `comandos`: salida, código de salida 3, tiempo agotado, dos procesos en segundo plano en un paso; "Detener" mata solo uno y el otro muere al cerrar la tarea.
- `codigo`: árbol, búsqueda, lectura con versión y un parche con edición más archivo nuevo, comprobados byte a byte (acentos, tabulación, CRLF, sin salto final). Sin tarjetas en "Aceptar cambios de archivos".
- `interrupcion`: la persona escribe a mano durante la cuenta atrás (el ciclo se detiene con su aviso) y el sitio pasa a "límite de uso" a mitad (el panel avisa, no se envía nada y se puede cancelar).
- `mcp`: `mcp-testserver` compilado al vuelo y configurado con `mcp.save`; cada uso pide aprobación, la tarjeta nombra conector, función y argumentos, y el resultado llega a la IA.

Tres defectos reales que la batería nueva destapó y se arreglaron aquí:

1. **El ciclo terminado desaparecía del panel a los 0,6 s** (respuesta final, archivos de la tarea y "Deshacer"): el script de contenido ponía `detail = null` en cuanto la pestaña quedaba libre. Ahora conserva el último ciclo hasta que empiece otro o cambie la conversación. Lo mismo con un ciclo cancelado (por "Cancelar la tarea" o por escribir a mano): se vuelve a pedir al motor para mostrarlo con su aviso.
2. **Un "0" suelto en la tarjeta de un comando** (`outs.length && h(...)`).
3. `extension/host-test` hablaba el protocolo 4 y `host-e2e` fallaba con `protocol_mismatch`.

Coste en el sitio de pruebas: `testsite/scripts` pasó de 30 guiones (con variantes de Unix y de Windows) a siete en protocolo v4 con PowerShell; `shared.js` perdió `convmax`, `shared_count`, `limit_after`, `count_key`, `prose_unmarked` y el reemplazo `{{ACTION:…}}`, y ganó `window.fakeChatSetState(estado)` para cambiar el estado de la página a mitad de un ciclo. `server.mjs` ya no admite `--scripts`. `scripts/e2e-platform.mjs` pasó de 409 a unas 110 líneas, solo Windows.

## Notas

- `killStaleTestEngines()` al empezar: un motor de una prueba anterior le roba CPU a la siguiente y provoca fallos por plazos.
- El selector y el abridor simulados son `.cmd` (`e2e-platform.mjs`); nunca se abre un diálogo ni un archivo real desde la sesión.
