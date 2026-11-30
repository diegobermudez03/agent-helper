# ADR-0005: Persistencia y recuperación de ejecuciones

- Fecha: 2026-11-29
- Estado: Aceptada (TASK-005)

## Contexto

Una ejecución puede cortarse en cualquier punto: el usuario cancela, cierra la app, el proceso muere o se acaba el tiempo. El brief exige que al reanudar no se repitan acciones confirmadas y que una escritura con resultado desconocido quede **indeterminada** hasta que alguien la revise.

## Decisión

- SQLite (`modernc.org/sqlite`, ADR-0001) en modo WAL con `synchronous=FULL` y una sola conexión. Migraciones SQL embebidas, numeradas, versionadas con `PRAGMA user_version`; una base más nueva que el binario se rechaza.
- Tablas: `projects`, `chats`, `runs`, `run_events` (cada transición), `steps` (cada respuesta del modelo) y `actions` (cada llamada a herramienta).
- Una ejecución no terminada por chat: índice único parcial. La ejecución queda fijada a proyecto, chat, objetivo y límites con un trigger; al reanudar, la raíz se lee del proyecto guardado.
- Toda actualización de ejecución o acción es compare-and-swap sobre el estado leído. Una cancelación desde otro proceso gana y el driver lo detecta antes de cada acción.
- La respuesta del modelo se guarda con todas sus acciones (`pending`) en una transacción antes de ejecutar nada. Cada acción pasa a `started` antes de ejecutarse y a `done` con su resultado después (write-ahead).
- Al reanudar, una acción en `started` se resuelve según su tipo:
  - solo lectura: se repite;
  - `apply_patch`: se compara el disco con la propuesta guardada (contenido nuevo = aplicado; versión base = se aplica, porque `ApplyPatch` exige esa versión; otra cosa = indeterminada);
  - otra herramienta con efectos (`SideEffects`): indeterminada. El usuario confirma `applied` o `not_applied` y el modelo recibe esa confirmación; el motor nunca la repite solo.
- La propuesta de un parche y la decisión del usuario se guardan; tras un reinicio no se vuelve a preguntar.
- Ctrl-C o cierre del proceso dejan la ejecución en `running` (reanudable). `cancelled` es solo por decisión explícita.
- Límites por ejecución guardados con ella: pasos del modelo, tiempo activo (sin contar esperas de aprobación), tamaño por resultado, tamaño del historial, correcciones de contrato seguidas, parches aplicados. Topes absolutos en el motor.

## Alternativas

- Event sourcing puro (solo eventos, estado derivado): más flexible, pero más código y consultas más caras para la UI. Se guarda estado actual más `run_events` como bitácora.
- Volver a pedir el turno al modelo tras un corte: más simple, pero no determinista y gasta tokens; además podría proponer otras acciones distintas a las ya ejecutadas.
- Marcar como indeterminado todo `apply_patch` interrumpido: más conservador, pero la versión base hace que la reconciliación con el disco sea exacta en los casos comunes.

## Consecuencias

- Reanudar es seguro desde cualquier punto y no depende del modelo.
- El tiempo activo se contabiliza en cada transición guardada; un corte abrupto pierde como mucho el tiempo desde la última.
- No hay arrendamiento entre procesos: el diseño supone un solo motor abriendo la base (brief). Si dos procesos condujeran la misma ejecución, el compare-and-swap de las acciones evita duplicar efectos, pero uno de ellos termina con error.
- Las herramientas nuevas con efectos deben marcar `SideEffects` o aportar su propia reconciliación.
