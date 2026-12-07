# TASK-081: Extensión: asistente de instalación y versiones del motor

- Estado: Pendiente
- Fase: F4-D
- Depende de: TASK-072, TASK-062
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0047, puntos 2 a 4: que quien instala la extensión desde la tienda llegue al motor instalado sin saber qué es Native Messaging, y que la extensión diga cuándo hay que actualizar el motor. Reemplaza el "sin motor conectado" de TASK-061 y el aviso "vuelve a ejecutar el instalador" de ADR-0030.

## Alcance

- Detección de cada caso (confirmar los mensajes reales de Chrome):

  | Señal | Caso |
  |---|---|
  | `connectNative`: "Specified native messaging host not found" | Motor no instalado o host no registrado |
  | "Access to the specified native messaging host is forbidden" | Host registrado para otro id de extensión |
  | "Native host has exited" enseguida | El host no arranca (bloqueado por el sistema o dañado) |
  | El host responde y el motor no | Motor instalado pero no disponible (con el error del host) |
  | Versión del motor menor que la mínima / protocolo distinto | Actualización necesaria / incompatible |
  | `chrome.runtime.getPlatformInfo` sin artefacto para ese sistema o arquitectura | Sistema o arquitectura no soportados |

- Pantalla del asistente: qué falta en una frase, botón de descarga directo al artefacto de esa plataforma en GitHub Releases (URL fija de la versión recomendada), pasos cortos por sistema con el aviso de SmartScreen o Gatekeeper explicado sin pedir que se desactive nada, "Comprobar de nuevo" y comprobación automática cada pocos segundos mientras está abierta.
- Versión mínima y recomendada dentro de la extensión; si el motor es más viejo que la recomendada, una línea con el enlace. Sin consultar GitHub ni otro servidor.
- Ayuda → "Reportar un problema": abre GitHub Issues con la plantilla (TASK-082); el informe para soporte lo pega la persona si quiere.
- La extensión nunca descarga ni ejecuta nada por su cuenta.
- Textos en los cuatro idiomas.

## Criterios de aceptación

- [ ] E2E: sin host registrado → asistente con el enlace de la plataforma; host que sale enseguida → "no arranca"; motor de prueba sellado con una versión menor → "actualizar"; al registrar el host, el panel pasa solo a la experiencia normal.
- [ ] Capturas del asistente en los cuatro idiomas.
- [ ] Criterio de Windows (mensajes de Chrome en Windows) anotado en TASK-045.

## Evidencia

## Notas

- La prueba gratuita empieza cuando la extensión se conecta al motor por primera vez (ADR-0046), no al terminar el asistente.
