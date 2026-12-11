# TASK-093: Pruebas de punta a punta del flujo nuevo

- Estado: Pendiente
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

- [ ] `node scripts/extension-e2e.mjs` pasa entero en Chrome real headless.
- [ ] Cada escenario corre suelto con `E2E_ONLY=<nombre>`.
- [ ] Con `E2E_SHOTS=<carpeta>` quedan capturas del panel y del botón, revisadas una por una.
- [ ] Tras la batería no queda ningún motor de prueba vivo.

## Evidencia

## Notas

- `killStaleTestEngines()` al empezar: un motor de una prueba anterior le roba CPU a la siguiente y provoca fallos por plazos.
- El selector y el abridor simulados son `.cmd` (`e2e-platform.mjs`); nunca se abre un diálogo ni un archivo real desde la sesión.
