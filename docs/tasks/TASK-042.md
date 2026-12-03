# TASK-042: Describir el equipo a la IA en el protocolo

- Estado: Pendiente
- Fase: F3
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

ADR-0027: que la IA sepa qué tiene el equipo antes de elegir un comando, para no gastar mensajes probando a ciegas (en TASK-029 Gemini intentó `pypdf` y luego `pdftotext`).

## Alcance

- El motor detecta una vez por arranque (y al cambiar el entorno incluido): sistema y versión (macOS/Windows), shell de `run_command`, Python incluido (TASK-031) y sus bibliotecas, y utilidades conocidas presentes (lista corta y fija: `git`, `node`, `python3` del usuario, `pdftotext`, `libreoffice`/`soffice`, `textutil`, `sips`, `pandoc`…). Sin rutas personales.
- Va en las instrucciones del primer mensaje de cada conversación (protocolo v2), en pocas líneas. Cambia el prompt: llega a un chat abierto solo con `fresh_conversation` (ADR-0018).
- En macOS, no ejecutar `/usr/bin/python3` para detectarlo (abre el diálogo de herramientas de desarrollo sin ellas): comprobar `xcode-select -p` o equivalente.

## Criterios de aceptación

- [ ] Pruebas: la descripción se arma con un entorno simulado (presentes/ausentes) en macOS y Windows; no lleva rutas de la carpeta personal; no lanza diálogos.
- [ ] E2E: el primer mensaje al chat incluye la descripción.

## Evidencia

## Notas
