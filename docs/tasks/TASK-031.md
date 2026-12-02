# TASK-031: Crear documentos Word y Excel

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-029
- Modelo sugerido: Opus, esfuerzo medio (formato de entrada para la IA y límites)

## Objetivo

Que la IA entregue su trabajo en los formatos que usa una persona no técnica: un Word (.docx) para una guía o un informe y un Excel (.xlsx) para una tabla. Es el segundo paso del hito de F3 (PDF → guía → otro chat → exportar). Hoy la IA solo puede crear texto con `apply_patch` (por ejemplo, `.md` o `.csv`), y ADR-0025 deja los documentos en solo lectura.

## Alcance

- Una herramienta con efectos (clase "cambio de archivos", con propuesta, modos de permisos y tarjeta en el panel, como `delete_path`) que crea un .docx desde un texto con marcas sencillas (títulos `#`, listas `-`, tablas `| a | b |`, negrita) y un .xlsx desde filas (una o varias hojas). El formato de entrada debe ser el mismo que devuelve `read_file` para estos documentos (ADR-0025), para que la IA lea y escriba igual.
- Sin dependencias externas para el usuario (Go puro, biblioteca estándar si alcanza). Crear archivos nuevos; reemplazar uno existente solo con aprobación explícita y mostrando que se reemplaza.
- Límites de tamaño (texto de entrada, filas, columnas) y errores claros para la IA.
- Nada específico de un lenguaje de programación (ADR-0021). Editar PDF queda fuera.

## Criterios de aceptación

- [ ] Pruebas del motor: el .docx y el .xlsx creados se leen con `read_file` y devuelven el mismo contenido (ida y vuelta con `internal/doctext`).
- [ ] Los archivos se abren en Word/Excel/Numbers/Pages (prueba manual de Juan Diego o con `textutil`/`qlmanage` desde la sesión si sirve).
- [ ] E2E en el sitio de pruebas: un guion que lee un PDF y crea una guía en .docx, aprobada en el panel.
- [ ] ADR con el formato de entrada y la decisión de herramienta; kit/LEEME.txt actualizado.

## Evidencia

## Notas
