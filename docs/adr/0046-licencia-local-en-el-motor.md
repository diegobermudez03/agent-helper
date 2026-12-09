# ADR-0046: Licencia local en el motor: prueba de 14 días y activación única con Polar

- Fecha: 2026-12-07
- Estado: Aceptada (decisión de Juan Diego del 2026-12-07; diseño de Claude). Redefine D2 ("licencia verificada offline"): ya no hay licencia firmada por un backend propio ni verificación en cada sesión. Depende de ADR-0045 (modelo comercial). Actualizada el 2026-12-09 con TASK-074 ([docs/research/polar.md](../research/polar.md)): la API de Polar se comprobó en su documentación (no con llamadas reales; el sandbox es TASK-075). Cambia el punto 3: no se activa, solo se valida.

## Contexto

ADR-0045 deja el licenciamiento sin servidores propios: Polar cobra y emite claves; todo lo demás pasa en el equipo. Hay que decidir quién aplica la licencia, dónde se guarda, cuándo empieza la prueba, qué se restringe al vencer y qué se comprueba con Polar.

## Decisión

### 1. El motor es la fuente de verdad

- El motor guarda y aplica el estado de la licencia. La extensión lo muestra y deja introducir una clave, pero **no aplica restricciones comerciales**: si el motor dice que no, el panel explica por qué.
- Operaciones nuevas en la API del motor (ADR-0008), por el canal existente (Native Messaging → host → motor):
  - `license.status` → estado (`trial`, `trial_expired`, `active`), días que quedan, fecha de inicio de la prueba, fecha de activación, los últimos caracteres de la clave, y las direcciones públicas del checkout y de la recuperación de licencias.
  - `license.activate {key}` → valida con Polar y, si vale, activa.
  - Las dos solo desde el panel: el service worker las rechaza desde cualquier otro contexto, como `runs.approve_connector`.
- La clave nunca llega a la IA, al chat, al registro del motor, al informe para soporte (ADR-0030) ni a un chat exportado (ADR-0038).

### 2. Prueba gratuita de 14 días

- Sin cuenta, sin tarjeta, sin red. Se registra en el motor.
- **Empieza cuando el producto se puede usar**: la primera vez que la extensión se conecta al motor (el primer `hello` que llega por el host con el origen de la extensión). No al instalar la extensión (sin motor no se puede usar), ni con las comprobaciones del instalador, ni en los motores de prueba.
- Se guarda en la base del motor (`settings`, junto a los demás ajustes globales). Sobrevive a reinicios y a actualizaciones normales porque los instaladores conservan la carpeta de datos (ADR-0047). Desinstalar borrando los datos la reinicia: se acepta (ADR-0045, punto 6).
- Los días se cuentan con el reloj del equipo. No hay defensa contra cambios de reloj ni contra borrar la base.

### 3. Adquisición y activación

Flujo:

1. La persona instala la extensión y el motor.
2. Empieza la prueba.
3. En cualquier momento puede comprar: el panel ofrece "Apoyar y desbloquear".
4. El panel abre el checkout alojado de Polar en una pestaña nueva.
5. La persona elige cuánto paga (mínimo USD 3,99) y paga.
6. Polar genera la clave y se la entrega.
7. La persona la pega en "Ya tengo una licencia".
8. El motor la valida con la API pública de Polar.
9. Si es válida **y es del beneficio de Agent Helper**, el motor registra la activación en el equipo (un estado local; no hay una "activación" en Polar).
10. La instalación queda desbloqueada, sin vencimiento.

Detalle:

- **Validación** (confirmado en la documentación el 2026-12-09): una llamada HTTPS `POST /v1/customer-portal/license-keys/validate` a la API pública de Polar, sin autenticación ("can be safely used on a public client") y sin token del vendedor, con `key`, `organization_id` y `benefit_id`. Devuelve 200 con `status: granted` y, para cualquier otro caso (no existe, revocada, desactivada, vencida o de otro beneficio), 404. El motor exige 200 y que `benefit_id` y `organization_id` de la respuesta sean los de Agent Helper. Una clave de otro beneficio de la misma organización da 404: por eso Agent Helper tiene su propio beneficio de claves. Límite de Polar: 3 solicitudes por segundo en ese endpoint; una activación puntual no se acerca.
- **Lo que va dentro del motor**: el id de la organización, el id del beneficio, la URL del checkout, la URL para recuperar licencias y la URL base de la API (producción en las versiones publicadas, sandbox en las de desarrollo). Son identificadores públicos. **Nunca** un token de acceso, una clave de API administrativa ni otro secreto del vendedor, ni en el motor ni en la extensión.
- **Qué se envía**: solo la clave y los identificadores públicos. Nada del equipo (ni huella, ni nombre, ni sistema). **No se crea una activación en Polar**: el beneficio no tiene límite de activaciones y Polar responde 403 si se activa una clave sin ese límite. Así que tampoco se manda ninguna etiqueta ni se guarda un `activation_id`.
- **Dónde se guarda**: la clave en el llavero del sistema (`internal/keyring`: Llavero de macOS, Administrador de credenciales de Windows), y en la base el estado `active`, la fecha, los últimos caracteres y el id público de la clave. Si el llavero no está disponible, la clave va a la base (archivo 0600). Nada más elaborado.
- **Errores**: "clave no válida" (404: no existe, de otro beneficio, revocada, desactivada o vencida; Polar no las distingue), sin red, Polar caído (5xx), demasiadas solicitudes (429, con `Retry-After`) y respuesta inesperada se distinguen y se dicen en el idioma del panel. Un fallo de activación no toca la prueba: si quedan días, se sigue usando.

### 4. Después de activar

- Sin verificaciones periódicas, sin conexión con Polar, sin autenticación, sin cuenta.
- Sin límite comercial de sesiones, tareas, operaciones ni herramientas. Siguen valiendo los límites de los sitios de IA, de las herramientas y del sistema (y los de seguridad del motor, que no son comerciales).
- Que Polar esté caído o desaparezca no afecta a una instalación activada.
- Un reembolso no desactiva una instalación ya activada (riesgo aceptado, ADR-0045).

### 5. Otro equipo o instalación perdida

- Se vuelve a introducir la clave mientras Polar siga validando. Como no hay límite de activaciones, no hace falta desactivar el equipo anterior.
- La persona recupera su clave en el portal del cliente de Polar (`https://polar.sh/<organización>/portal`): escribe el correo de la compra, recibe un código de 6 dígitos válido 30 minutos y ve su clave (confirmado en la documentación el 2026-12-09; un flujo de soporte para quien perdió el correo no está documentado). El panel y la documentación enlazan a él.
- **Conservar una activación y recuperarla son cosas distintas**: la primera no depende de nadie; la segunda depende de que Polar siga operando. No se promete que la recuperación vaya a existir siempre.

### 6. Prueba vencida sin licencia

- **Se restringe**: empezar tareas nuevas. `runs.start` responde `license_required` y el panel muestra el estado con "Apoyar y desbloquear" y "Ya tengo una licencia".
- **Sigue disponible**:
  - Una tarea que empezó durante la prueba sigue hasta terminar (respuestas, aprobaciones, traspasos, seguir en otro chat): cortarla a la mitad dejaría acciones a medias.
  - Consultar el estado de la licencia, comprar, introducir y recuperar una licencia.
  - Ayuda y documentación.
  - Los datos propios: ver chats e historial, memoria, deshacer cambios, exportar chats, quitar adjuntos, reglas y conectores (con sus secretos), ajustes, el informe para soporte.
  - Desinstalar.
- Escribir a mano en el chat del sitio no es parte del producto y no se toca (ADR-0044).

### 7. Versiones de desarrollo y pruebas

- La aplicación de la licencia se decide al compilar: las versiones publicadas (TASK-080) la aplican; las de desarrollo (`register-host.sh`) y los motores de prueba no, salvo que se pida (`agentd serve --license enforce|off`, `AGENTD_LICENSE`), para probar el vencimiento con un reloj falso y la activación contra un Polar simulado (servidor de prueba en el propio repositorio, como `mcptest`). Que alguien compile su versión sin licencia es un riesgo aceptado.

### 8. Portabilidad

Todo es portable desde el principio (ADR-0049): base del motor, llavero con sus dos implementaciones, HTTPS de Go. Nada de esto depende del sistema salvo el llavero, que ya está abstraído.

## Alternativas descartadas

- **Aplicar la licencia en la extensión**: el motor es quien ejecuta; cualquier otro cliente del motor (la consola de desarrollo, un script por el socket) se la saltaría, y el estado viviría en `chrome.storage`, que se borra con la extensión.
- **Verificación periódica con Polar**: añade una dependencia continua y la posibilidad de bloquear a quien pagó si Polar cae; ADR-0045 la descarta.
- **Licencias firmadas offline (Ed25519)**: necesitan un servicio propio que firme cada compra.
- **Límite de activaciones o huella del equipo**: complejidad y fricción para una protección que se acepta débil.
- **Empezar la prueba al instalar la extensión**: quien tarda en instalar el motor perdería días sin poder usar nada.
- **Empezar la prueba en la primera tarea**: algo más generoso, pero la decisión de Juan Diego dice "cuando el usuario pueda comenzar a utilizar el producto"; la diferencia suele ser de minutos y cambiarlo es trivial si se quiere.
- **Bloquear también la lectura del historial o la exportación al vencer**: retendría los datos de la persona como presión de compra; contradice ADR-0045.

## Consecuencias

- Fichas: TASK-076 (prueba y estado en el motor), TASK-077 (activación con Polar), TASK-078 (panel), y los escenarios de punta a punta con instaladores reales en TASK-085.
- Migración nueva del store para los campos de licencia; `projfile` y `support` deben excluir la clave (aprendizajes de ADR-0038 y ADR-0030).
- La documentación de privacidad (TASK-082) nombra la única llamada a Polar: al activar, con la clave.
- Las pruebas E2E existentes corren con la licencia apagada; un escenario nuevo prueba prueba vencida y activación.
