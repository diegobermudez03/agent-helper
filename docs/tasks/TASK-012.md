# TASK-012: Motor de fondo y puente de Native Messaging

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-008
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que la extensión de Chrome hable con el motor: un host de Native Messaging pequeño que traduce los mensajes de Chrome (JSON con prefijo de longitud por stdin/stdout) al socket del motor (ADR-0007), y que lanza `agentd serve` si no corre. El motor queda sin ventana (ADR-0011).

## Alcance

- Binario del host (Go, en `engine/cmd/` o propio) que reutiliza `engine/ipc` y la lógica de lanzamiento de `desktop/internal/enginelink` (moverla a un paquete compartido si conviene).
- Manifiesto de Native Messaging con `allowed_origins` restringido al id de la extensión; script de desarrollo que lo registra en `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/`.
- Versión de protocolo y emparejamiento: solo la extensión registrada puede hablar con el host (el manifiesto lo impone); el motor sigue verificando UID.
- Límite de mensaje de Chrome (1 MB del host a Chrome) respetado.

## Criterios de aceptación

- [ ] Una extensión de prueba mínima envía `hello` y `ping` al motor a través del host y recibe respuesta.
- [ ] Si el motor no corre, el host lo lanza; si corre con otro protocolo, error claro.
- [ ] Pruebas del host con stdin/stdout simulados (prefijo de longitud, mensajes grandes, cierre de Chrome).

## Evidencia

## Notas
