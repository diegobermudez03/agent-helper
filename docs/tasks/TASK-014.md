# TASK-014: Sitio de pruebas que imita un chat

- Estado: Pendiente
- Fase: F2
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Un sitio local controlado que imita la interfaz de un chat de IA (cuadro de texto, botón de enviar, respuestas que llegan por partes) para desarrollar y probar la extensión sin tocar ChatGPT. Respuestas guionadas, como el modelo simulado del motor.

## Alcance

- Dos variantes de interfaz válidas (distintos selectores y estructura) y una desconocida, para probar `ui_unrecognized`.
- Estados: sin sesión, sin chat, límite alcanzado, respuesta en curso (streaming), error.
- E2E con Playwright cargando la extensión.

## Criterios de aceptación

- [ ] El sitio corre en local con un comando y sirve las tres variantes.
- [ ] Respuestas guionadas que incluyen llamadas a herramientas en el formato del contrato.

## Evidencia

## Notas
