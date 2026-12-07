# TASK-084: Ficha de la Chrome Web Store

- Estado: Pendiente (la cuenta la abre Juan Diego)
- Fase: F4-D
- Depende de: cuenta de desarrollador de la tienda (D9, Juan Diego), TASK-081, TASK-082 (privacidad), TASK-080 (paquete de la extensión), D11 (nombre)
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

ADR-0047: que la extensión se instale y se actualice desde la Chrome Web Store, y conocer cuanto antes qué dice la revisión de una extensión que escribe y lee en chats de terceros y necesita un programa nativo.

## Alcance

- Juan Diego abre la cuenta de desarrollador (confirmar la tarifa: USD 5 según ADR-0045) y completa lo que pida la tienda (verificación, correo de contacto) fuera del chat.
- Claude prepara:
  - Descripción en los cuatro idiomas que dice lo que hace de verdad y que hace falta instalar un componente local aparte (ADR-0047).
  - Justificación de cada permiso: `nativeMessaging`, `storage`, `sidePanel` y los hosts de ChatGPT, Gemini y DeepSeek.
  - Formulario de prácticas de datos coherente con la página de privacidad (TASK-082).
  - Capturas tomadas con `E2E_SHOTS` en el sitio de pruebas, sin datos reales; ícono.
- Primero una ficha **no listada** para conocer la revisión (recomendación de la auditoría, sigue vigente). Se puede adelantar en cuanto exista el asistente (TASK-081).
- Id de la tienda: en `allowed_origins` del manifiesto del host de los instaladores y de `register-host.sh`; el manifiesto publicado va sin `key` de desarrollo ni `matches` de pruebas.
- Si la revisión rechaza la extensión: motivo en un ADR y decisión con Juan Diego (cambiar lo que pida la tienda o no publicar ahí).

## Criterios de aceptación

- [ ] Resultado de la revisión documentado.
- [ ] La extensión instalada desde la tienda habla con el motor de los instaladores (id correcto).
- [ ] Ficha en los cuatro idiomas, sin expresiones prohibidas por ADR-0045.

## Evidencia

## Notas

- Aprobar la ficha en la tienda no significa que los sitios de IA lo autoricen (ADR-0010, TASK-086).
