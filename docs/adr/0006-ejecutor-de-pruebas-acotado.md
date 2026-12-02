# ADR-0006: Ejecutor de pruebas acotado

- Fecha: 2026-11-29
- Estado: Reemplazada por [ADR-0021](0021-terminal-red-y-permisos.md) (2026-12-01): no habrá herramientas atadas a un lenguaje; `run_tests` se retira a favor de `run_command`. La gestión de procesos, timeout y salida de este ADR se reutiliza.

## Contexto

El brief pide ejecutar pruebas conocidas (`go test`) con argumentos estructurados, carpeta autorizada, timeout, salida acotada y cancelación. Correr pruebas ejecuta código del proyecto con los permisos del usuario, y su salida vuelve al modelo, que más adelante puede ser un chat web de terceros.

## Decisión

- Paquete `engine/internal/testrun` con dos herramientas: `run_tests` y `read_test_output`.
- **Lista permitida y sin shell.** `run_tests` recibe campos tipados (`runner` con enum `["go"]`, `dir`, `packages`, `run`, `verbose`, `timeout_seconds`) y el motor arma argv para `exec`. Los patrones de paquete deben empezar por `.` (`./...`, `./a/b`, `./a/b/...`), así que nunca son flags (`-exec`, `-toolexec`). `run` viaja como un solo argumento `-run=<valor>`. Sumar otro ejecutor es añadir un valor al enum y su constructor de argv.
- **Carpeta autorizada.** `dir` y cada paquete se resuelven con `Workspace.Dir`, con las mismas reglas que la lectura (sin `..`, sin symlinks hacia fuera, sin secretos). Errores de escape o secreto se reportan como `denied`.
- **Árbol de procesos.** El proceso arranca en un grupo propio (`Setpgid`). Al vencer el timeout o cancelarse, el motor envía SIGINT al grupo (go limpia sus temporales), espera 2 s y manda SIGKILL al grupo y al líder. Al terminar normalmente también mata lo que quede en el grupo, para que un proceso de fondo no retenga la tubería. La salida va por un `os.Pipe` propio y, si un nieto que escapó del grupo la retiene, se deja de leer tras la espera.
- **Timeout.** Por defecto 120 s, tope 600 s. Se pasa también como `-timeout` a `go test`, para que los binarios de prueba se detengan solos si el motor muere.
- **Salida.** La completa se guarda (hasta 16 MiB, archivo 0600) en una carpeta del motor por proyecto, fuera de sus raíces; en el CLI, `<carpeta de la base>/outputs/<id del proyecto>/`. Se conservan las 50 más recientes. El resultado para el modelo trae comando, resultado (PASSED / FAILED con código / TIMED OUT), conteo de paquetes, las líneas de fallo (`--- FAIL`, `FAIL`, `panic:`, `# paquete`, con número de línea, hasta 60 líneas / 6 KiB) y la cola (hasta 150 líneas / 12 KiB), con un `output_id`. `read_test_output` lee ventanas numeradas de hasta 400 líneas / 48 KiB solo de la carpeta del proyecto.
- **Entorno filtrado.** El proceso hereda solo una lista permitida de variables (PATH, HOME, locale, temporales, proxies, variables de Go nombradas una por una, `CGO_*`, `LC_*`). Tokens y claves de nube no llegan a las pruebas ni, por tanto, al modelo.
- **Sin aprobación por llamada y sin `SideEffects`.** El comando está fijado y el código que corre es el del usuario o parches que él aprobó. Repetir pruebas es seguro, así que tras un corte del proceso la acción se repite en lugar de quedar indeterminada. Ctrl-C mata el árbol y deja la ejecución reanudable.
- Una sola ejecución de pruebas a la vez por proyecto abierto.

## Alternativas

- Herramienta de terminal genérica con lista de comandos: demasiado amplia para F0; el brief pide empezar por pruebas conocidas.
- `go test -json` para resumir: más estructura, pero duplica la salida y el modelo lee mejor el formato normal. El resumen por prefijos de línea basta para `go test`.
- Guardar la salida en SQLite: complica migraciones y límites; un archivo por salida en la carpeta del motor es más simple y se poda fácil.
- Guardar la salida dentro del proyecto: ensucia el repositorio del usuario y podría acabar en un commit.
- SIGQUIT para obtener trazas al vencer el timeout: sin `-v`, `go test` descarta la salida que tenía en búfer al recibir la señal. Con `-v` las líneas `=== RUN` ya muestran qué prueba se colgó; el resultado lo sugiere.

## Consecuencias

- Límites conocidos: un proceso que se va a otra sesión (`setsid`) escapa del grupo; si el motor muere con `kill -9`, los procesos siguen hasta el `-timeout` de `go test` (los procesos de fondo que lancen las pruebas pueden seguir después). En Windows falta matar el árbol con un Job Object: se hará con el soporte de Windows.
- La carpeta autorizada fija el destino, no aísla: las pruebas pueden leer o escribir fuera de la raíz como cualquier programa del usuario. Un sandbox (por ejemplo `sandbox-exec` o contenedor) queda fuera de F0.
- La salida puede contener rutas absolutas (trazas de pánico) y el nombre del usuario. Antes de enviar resultados a un proveedor web hay que decidir si se redactan (TASK-010/011).
- `Workspace` expone `Dir` y guarda la ruta absoluta de cada raíz; `tools.Typed` reemplaza al adaptador de argumentos privado de `workspace`.
