# Uso de Agent Helper

Agent Helper extiende el chat de IA que ya usas (ChatGPT, Gemini, DeepSeek) para que trabaje sobre una carpeta de tu equipo: lee archivos, propone cambios, corre comandos. Todo ocurre en la misma conversación. Es una herramienta personal, solo para Windows y Chrome.

## Instalar

Requisitos: Windows, Chrome, Go y Git.

1. Desde la raíz del repositorio:

   ```
   powershell -ExecutionPolicy Bypass -File scripts\register-host.ps1
   ```

   Compila `agentd.exe` y `agentd-host.exe`, los deja en `%LOCALAPPDATA%\agent-helper\bin`, escribe el manifiesto del host ahí y lo apunta desde `HKCU\Software\Google\Chrome\NativeMessagingHosts`. Para repetirlo tras actualizar el código, vuelve a correrlo: aparta los binarios viejos y cierra el motor anterior.
2. En Chrome abre `chrome://extensions`, activa **Modo de desarrollador**, pulsa **Cargar descomprimida** y elige la carpeta `extension\agent-helper`. El id es fijo (`hnpdfckddgpkleccllneojefccdpmefn`) y es el que el manifiesto del host autoriza.
3. Abre un chat en ChatGPT, Gemini o DeepSeek (recarga la pestaña si ya estaba abierta).

Para quitar el registro: `scripts\register-host.ps1 -Unregister`.

## Usar

1. En el chat verás el botón **Agent Helper** junto al cuadro de texto. Pulsarlo lo activa solo para el **siguiente** mensaje; se apaga solo tras cada envío.
2. Elige la carpeta de trabajo (panel lateral → **Ajustes** → **Elegir carpeta…**). La IA solo ve esa carpeta y lo que hay dentro.
3. Con el botón activo, escribe tu pedido y envía. El primer mensaje lleva las instrucciones del protocolo; la IA responde con llamadas a herramientas y Agent Helper las ejecuta en tu equipo y le devuelve los resultados, mensaje a mensaje.
4. Abre el panel lateral (icono de la extensión) para seguir el ciclo: pestaña **Ciclo** con cada paso, las aprobaciones pendientes, los archivos cambiados y **Deshacer**; pestaña **Ajustes** con lo demás.
5. El ciclo termina cuando la IA responde en prosa, sin llamadas. Si escribes tú mismo en el chat mientras espera la respuesta, el ciclo se detiene.

Cada mensaje del ciclo gasta uno de tu cupo del chat: el protocolo está pensado para gastar pocos.

## Los cuatro ajustes

Viven en el motor (no en la extensión) y duran entre sesiones.

| Ajuste | Qué hace |
|---|---|
| Carpeta por defecto | La carpeta que se usa en una conversación nueva. Cada conversación puede elegir la suya. |
| Envío automático | Agent Helper pulsa enviar en el chat. Apagado, apruebas cada mensaje en el panel. |
| Segundos entre mensajes | Espera antes de cada envío automático (3 a 120, por defecto 5); sirve para ver lo que pasa y detenerlo. |
| Modo de permisos | **Preguntar** (apruebas cada cambio, comando, petición a internet o conector), **Aceptar cambios de archivos** (los archivos de la carpeta no preguntan; lo demás sí) o **Sin preguntar** (todo corre solo, salvo tras leer contenido de fuera; pide confirmación al activarlo). |

## Continuidad con `AGENTS.md`

La IA no recuerda nada entre ciclos: cada pedido empieza de cero. Para que no tengas que repetir el contexto, deja en la raíz del repositorio un `AGENTS.md` (o `CLAUDE.md`, `README*`, `.cursorrules`) con lo que debe saber: cómo se compila, cómo se prueba, convenciones, cosas que no debe tocar. El primer mensaje le avisa de qué archivos de instrucciones hay y que los lea antes de cambiar nada. Al terminar un trabajo largo, pídele que actualice ese archivo con lo aprendido.

## Si algo falla

- **El botón no aparece**: recarga la pestaña del chat; comprueba que la extensión está activa en `chrome://extensions` y que el sitio es uno de los tres admitidos.
- **El panel dice que no encuentra el motor**: corre otra vez `scripts\register-host.ps1` y recarga la extensión. Si sigue, revisa que `HKCU\Software\Google\Chrome\NativeMessagingHosts\io.github.diegobermudez03.agent_helper` apunte a un manifiesto que exista.
- **El sitio rechazó el envío**: el panel lo avisa en Ajustes. Apaga el envío automático y envía tú el mensaje, o pulsa «Volver a probar el envío desde Agent Helper».
- **La IA dejó de seguir el protocolo**: Agent Helper reenvía las instrucciones completas una vez; si no basta, empieza otra conversación.
- **Un cambio salió mal**: pulsa **Deshacer** en la pestaña Ciclo (las copias están en `%LOCALAPPDATA%\agent-helper\undo`).
- **Quieres parar**: **Cancelar la tarea** en el panel, o escribe tú en el chat mientras espera.
- **Actualizaste el código**: vuelve a correr el script de instalación y recarga la extensión en `chrome://extensions`.
