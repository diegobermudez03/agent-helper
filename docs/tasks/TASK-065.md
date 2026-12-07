# TASK-065: Distribución: Chrome Web Store e instalador firmado

- Estado: Sustituida (2026-12-07) por TASK-079 (instalador de macOS), TASK-080 (releases), TASK-081 (asistente de instalación) y TASK-084 (ficha de la tienda), según ADR-0047. Se conserva como historia.
- Fase: F4
- Depende de: D9 (cuenta de la Chrome Web Store), D6 (Apple Developer), D11 (nombre)
- Modelo sugerido: Opus, esfuerzo medio

> **Sustituida (ADR-0047):** ya no hay instalador firmado ni notarizado (D6: sin Apple Developer Program al inicio). La ficha no listada de la tienda sigue en TASK-084; el instalador de macOS con firma ad hoc y la prueba de viabilidad, en TASK-079; el aviso "falta el programa", en TASK-081.

## Objetivo

Que una persona no técnica instale el producto sin Terminal ni modo de desarrollador, y que la extensión se actualice sola. Hoy instalar es `bash instalar.sh` más "Cargar descomprimida". La tienda no estaba en ninguna fase del plan.

## Alcance

- **Primero, la pregunta de riesgo**: publicar la extensión como no listada en la Chrome Web Store y ver qué dice la revisión sobre una extensión que escribe y lee en páginas de chats de terceros. Preparar la justificación de permisos (hosts, `nativeMessaging`, `sidePanel`), la política de privacidad y la descripción con lo que hace de verdad.
- Si la revisión la acepta:
  - Identificador publicado en el manifiesto del host (`allowed_origins`) y en el instalador.
  - Instalador de macOS firmado y notarizado (`.pkg` o `.dmg`) que deja el motor, el host y su manifiesto, sin `xattr` ni Terminal. Desinstalador equivalente.
  - El panel detecta "extensión instalada, falta el programa" y enlaza la descarga.
  - Versiones: la extensión se actualiza por la tienda y el motor por el instalador; el aviso de versiones distintas (ADR-0030) ya existe.
- Si la revisión la rechaza: documentar el motivo en un ADR y decidir con Juan Diego entre cambiar lo que pida la tienda, o quedarse en instalación manual para un público técnico (afecta a D8).
- Windows: mismo esquema en TASK-046.

## Criterios de aceptación

- [ ] Resultado de la revisión de la tienda documentado.
- [ ] Instalación limpia en un Mac sin herramientas de desarrollo: doble clic, extensión desde la tienda, primera tarea (Juan Diego, equipo real).
- [ ] `node scripts/kit-e2e.mjs` adaptado al instalador nuevo.

## Evidencia

## Notas

- Claude no crea cuentas ni paga: Juan Diego abre la cuenta de la tienda (USD 5, pago único) y la de Apple (USD 99 al año) y configura las credenciales fuera del chat y del repositorio.
