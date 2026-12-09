# ADR-0032: El motor corre como trabajo de launchd en macOS (sin la cuarentena de Chrome)

- Fecha: 2026-12-03
- Estado: Aceptada (TASK-031). Cambia cómo lanza el motor ADR-0013 (antes, proceso propio con `setsid`); el resto de ADR-0013 sigue igual. ADR-0047 (2026-12-07): el instalador público de macOS (TASK-079) decide si deja un LaunchAgent permanente y comprueba si la limpieza de cuarentena del entorno incluido sigue haciendo falta. ADR-0051 (2026-12-09): sin LaunchAgent permanente (el motor sigue cargándose a pedido) y la limpieza de cuarentena se queda.

## Contexto

En la primera prueba real del Python incluido (ADR-0031) en el equipo de Juan Diego, la preparación falló en el paso del entorno:

```
error: Querying Python at `…/agent-helper/pyenv/python/cpython-3.13.18-macos-aarch64-none/bin/python3.13` failed with exit status signal: 9 (SIGKILL)
```

Causa: Chrome tiene activada la cuarentena de archivos (`LSFileQuarantineEnabled`), y en macOS esa marca se hereda en todo el árbol de procesos. El host de Native Messaging, el motor que lanzaba con `setsid` (que cambia la sesión pero no al padre) y todo lo que corre el motor (`uv`, comandos, servidores MCP) escribían cada archivo con `com.apple.quarantine: 0081;…;Chrome;`: la base, el registro, el Python que descarga `uv` y sus bibliotecas. macOS mata con SIGKILL un binario firmado ad hoc que lleve la marca, y el Python de python-build-standalone lo está (`flags=adhoc,linker-signed`). El mismo problema rompería cualquier binario que compile la IA (Go firma ad hoc al enlazar), las bibliotecas nativas que instale con `pip` y los servidores `uvx`.

Comprobado en Chrome headless (`scripts/host-e2e.mjs`): un archivo que escribe el hijo directo del host lleva la marca; uno que escribe un proceso lanzado con `launchctl` desde ese mismo host no la lleva.

Las pruebas no lo veían porque usan un `uv` simulado que no descarga binarios.

## Decisión

1. **En macOS el cliente (host de Chrome o consola de escritorio) lanza el motor como trabajo de launchd** en el dominio gráfico del usuario (`launchctl bootstrap gui/<uid> <dir>/agentd.plist`), no como hijo suyo. El motor desciende de launchd, como una terminal, y escribe sin marca.
   - Una etiqueta por carpeta de datos: `dev.agenthelper.agentd.<resumen de la ruta>` (`enginelink.JobLabel`). El plist vive en la propia carpeta (`agentd.plist`, 0600).
   - `RunAtLoad` sí, `KeepAlive` no: si el motor sale (por un `pkill`, por actualizarse o porque ya había otro), no vuelve solo; el siguiente cliente lo carga otra vez. `AbandonProcessGroup` sí, como el `setsid` de antes: launchd no mata los procesos que deje el motor.
   - La salida va a `agentd.log` (`StandardOutPath`/`StandardErrorPath`), como antes.
   - El entorno del motor es el del cliente sin las variables con forma de secreto (`command.FilterEnv`, el mismo filtro de los comandos) y sin las propias de launchd o Chrome (`XPC_*`, `__CF*`). Así siguen llegando `HOME` y las `AGENTD_*` de las pruebas, y el plist no guarda secretos.
2. **Concurrencia**: launchd no carga dos trabajos con la misma etiqueta. Si el trabajo ya corre, el cliente espera a que responda; si quedó cargado tras salir, lo descarga y lo vuelve a cargar con el plist de ahora (binario y entorno nuevos tras una actualización). Si otro cliente lo carga a la vez, el `bootstrap` falla y se espera a ese. Mientras espera, el cliente vigila el trabajo: si sale con un error, lo informa con su código y el registro; si sale con 5 (ya había un motor fuera de launchd, p. ej. uno lanzado antes de este cambio) o 0, lo vuelve a cargar hasta el plazo.
3. **Respaldo**: si launchd no acepta el trabajo (sin sesión gráfica, p. ej. por ssh), se lanza como antes y `Status.Via` lo dice (`direct (launchd: …)`); el host lo anota en su registro (`launched via …`). `AGENTD_LAUNCHER=direct` (o `Config.Launcher`) fuerza el lanzamiento directo. Fuera de macOS no cambia nada: la marca de Windows (Mark of the Web) no se hereda entre procesos.
4. **Limpieza**: los trabajos de otras carpetas que ya salieron (pruebas, carpetas borradas) se descargan al cargar uno. `kit/desinstalar.sh` descarga el de la instalación.
5. **El Python incluido quita la marca** de su carpeta después de cada paso de `uv` (`pyenv.clearQuarantine`, sin seguir enlaces). Arregla un entorno preparado antes de este cambio (el Python ya descargado con marca) y cubre el lanzamiento directo.

## Alternativas descartadas

- **Quitar la marca después de cada comando**: no cubre lo que un comando ejecuta mientras corre (un `go build && ./app`, un `pip install` seguido de un `import`) y obliga a recorrer carpetas del usuario.
- **Que el motor se quite la marca a sí mismo**: solo con la API privada `libquarantine`, que exige cgo (el motor no lo usa) y no está documentada.
- **`launchctl submit`**: mantiene vivo el trabajo (lo relanza al salir), y un motor que sale con "ya corre" entraría en bucle.
- **Un LaunchAgent permanente en `~/Library/LaunchAgents`**: arrancaría el motor en cada inicio de sesión aunque no se use Chrome. Puede venir con el instalador definitivo (TASK-046 o la app firmada); hoy basta con cargarlo a pedido.

## Consecuencias

- Lo que crean la IA y el motor ya no lleva la marca de cuarentena, igual que en una terminal: el Python incluido, las bibliotecas de `pip`, los servidores `uvx` y los binarios que compile la IA funcionan.
- El motor deja de tener a Chrome como proceso responsable ante TCC: si un proyecto está en Escritorio, Documentos o Descargas, macOS pedirá permiso a nombre de `agentd`, no de Google Chrome. Con un `agentd` firmado ad hoc, el permiso se ata a ese binario: tras recompilarlo (`register-host.sh`) o actualizar el kit, macOS puede volver a pedirlo. Lo verá Juan Diego en la prueba real; la app firmada (fase de publicación) lo resuelve.
- `pkill -TERM -f "agentd serve …"` sigue cerrando el motor (sin `KeepAlive`, launchd no lo relanza). El trabajo queda cargado y parado hasta el siguiente cliente o el cierre de sesión.
- Los archivos ya escritos con la marca (base, registros) siguen teniéndola; no molesta porque no son ejecutables.
- Pruebas: `enginelink` corre sus pruebas con los dos lanzadores y comprueba que el motor de launchd tiene como padre a launchd; `host-e2e.mjs` y `kit-e2e.mjs` comprueban en Chrome real que el host lanzó por launchd y que la base del motor no tiene la marca; `pyenv` prueba que un Python con marca se limpia antes de usarlo.
