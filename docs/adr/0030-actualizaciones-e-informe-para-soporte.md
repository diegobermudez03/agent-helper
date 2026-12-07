# ADR-0030: Actualizaciones del motor y la extensión, e informe para soporte

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-041). Amplía ADR-0013 (host de Native Messaging) y ADR-0003 (beta sin telemetría). ADR-0047 (2026-12-07) añade la versión mínima y la recomendada del motor dentro de la extensión, y el asistente de instalación (TASK-081) reemplaza el aviso "vuelve a ejecutar el instalador" con un enlace a GitHub Releases.

## Contexto

1. **Motor viejo tras actualizar.** El 2026-12-02 el motor de Juan Diego arrancó 23 s antes de que `register-host.sh` copiara el binario nuevo. El host solo comparaba la versión de protocolo; como coincidía, siguió usando el motor viejo hasta que se cerró a mano. En la beta pasará igual con cada kit nuevo: el instalador cerraba el motor *antes* de copiar, y la extensión cargada en Chrome no se recarga sola.
2. **Soporte sin telemetría.** ADR-0003 deja el diagnóstico de la beta en reportes manuales. Hacía falta que una persona no técnica pudiera mandar un informe útil sin exponer sus conversaciones, archivos o claves.

## Decisión

### 1. El binario instalado manda

- Cada contacto del host con el motor (saludo de un puerto nuevo, reconexión, `host.info` y, con el puerto abierto, cada minuto) compara la versión del motor que corre con la del instalado: la que imprime `agentd --version` del binario que el host lanzaría. Se guarda por tamaño y fecha del archivo, así que solo se ejecuta cuando cambia.
- Si difieren (más nueva o más vieja: lo instalado es la verdad), el host llama `engine.shutdown {version}`:
  - **Sin tarea en marcha**, el motor responde `stopping`, se cierra 100 ms después (como con SIGTERM: las ejecuciones quedan en la base) y el host espera a que responda uno con otro PID, que es el instalado (15 s como mucho).
  - **Con tarea en marcha**, responde `pending` y se cierra solo cuando terminen (revisa cada 5 s). El host relanza el instalado en la siguiente petición; la que llegue justo al cierre recibe `engine_unavailable`, que la extensión ya reintenta en los métodos idempotentes.
- "Tarea en marcha": una ejecución que el motor está avanzando, una que se está deshaciendo, o una sin terminar (creada, trabajando, esperando al chat o una aprobación) que cambió en los últimos 30 min. Una que espera desde antes no frena la actualización: su estado está en la base y sigue igual tras el reinicio (ADR-0005).
- `engine.shutdown` no se atiende desde Chrome (`not_allowed`): solo lo llama el host. Un motor anterior a esto no lo conoce; el host lo registra y sigue (ese caso lo cubre que el instalador cierre el motor).
- `register-host.sh` compila cada vez una versión distinta (`0.1.0-dev+<commit>.<fecha UTC>`), compila aparte y mueve los binarios al final, y cierra el motor de esos binarios al terminar. El instalador del kit copia con otro nombre y mueve (un motor vivo conserva su archivo) y cierra el motor al final.

### 2. Versiones a la vista

- El motor y el host llevan, fijada al compilar, la versión de la extensión que trae su instalación (`version.Extension`, del `manifest.json`). El saludo del host y `host.info` devuelven `engine`, `installed`, `host`, `extension`, `update_pending` y `restarted`.
- El panel muestra en Ayuda → Versiones la de la extensión y la del motor, y arriba un aviso si no cuadran: extensión más vieja que la instalada ("recárgala en chrome://extensions"), más nueva ("vuelve a ejecutar el instalador") o protocolo incompatible. Sin servidor propio: "versión nueva del kit" es lo instalado en el equipo frente a lo cargado en Chrome.

### 3. Informe para soporte

- Ayuda → "Copiar informe para soporte" arma un texto con versiones, sistema y navegador, estado del motor (esquema, proyectos, chats, ejecuciones por estado, conectores, llavero, papelera, shell), el diagnóstico de la página que ya existía (forma, sin texto) y las últimas 20 líneas de error de `agentd.log` y `agentd-host.log`. Lo copia al portapapeles y lo deja visible para revisarlo antes de enviarlo.
- `support.report` (solo el panel) devuelve la parte del motor ya limpia. La limpieza (`internal/support`) es una lista de exclusión agresiva: secretos de los conectores, sus variables y nombres; la carpeta personal y el nombre de la cuenta; todo lo citado entre comillas; rutas absolutas (Unix, `~`, Windows y UNC); correos; asignaciones de credenciales (`token=…`, `Bearer …`); llaves con formato conocido y cadenas largas con aspecto aleatorio; URL reducidas a esquema y servidor; y los pedidos de las últimas 100 tareas si un error los copió. El panel quita además correos del texto completo.
- Nada se envía a ningún servidor: la persona pega el informe donde quiera.

## Alternativas descartadas

- **Comparar solo el protocolo** (lo de antes): no detecta un binario nuevo del mismo protocolo, que es el caso normal.
- **Huella del binario (hash) en vez de versión**: detecta todo, pero el host tendría que leer el binario en cada contacto y el informe no podría decir qué versión corre. Con `register-host.sh` sellando cada compilación, la versión basta.
- **Reiniciar siempre, aunque haya una tarea**: el estado sobrevive, pero cambiar de motor a mitad de una tarea cambia el código que la conduce sin que la persona lo note.
- **Matar el motor por PID desde el host**: no sabe si hay una tarea, y en Windows no hay señales.
- **Enviar el informe a un servidor**: contradice ADR-0003.

## Consecuencias

- Tras instalar un kit o ejecutar `register-host.sh`, el motor nuevo arranca en el siguiente contacto de la extensión, salvo que haya una tarea en marcha, que termina con el motor viejo.
- Toda línea de registro nueva que pueda llevar texto del usuario debe citarlo con `%q` (la limpieza borra lo citado). Un formato nuevo de credencial que no cubran las reglas puede pasar: el informe se muestra antes de copiarlo y la persona lo puede revisar.
- La versión de macOS sale de `sw_vers`; la de Windows queda para TASK-043 (el informe dice solo `windows`).
