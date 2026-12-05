# Resultados del banco del protocolo

Una medición por archivo: `<fecha>-<sitio>-<plan>.md` (p. ej. `2026-12-08-chatgpt-gratis.md`). Cómo se corre: [../banco-protocolo.md](../banco-protocolo.md).

Nunca pegues aquí transcripciones de las conversaciones, contenido de archivos de tu equipo ni rutas: el repositorio es público.

## Plantilla

```markdown
# Banco: <sitio> <gratis|pago>, protocolo v<N>

- Fecha: AAAA-MM-DD
- Extensión / motor: (Ayuda → Versiones)
- Modelo que mostraba el sitio: (p. ej. GPT-5 mini, Gemini 3 Flash)
- Envío: manual | aprobar y enviar | automático (<n> s)
- Permisos: Sin preguntar

## Verificador

(salida de `node scripts/bench.mjs verificar <carpeta>`)

## Métricas

(Panel → Ayuda → Copiar métricas)

## Notas

Por tarea, lo que no dicen los números: dónde se atascó la IA, si ignoró el protocolo, si el sitio llegó a su límite de uso (a qué hora y tras cuántos mensajes), qué tuviste que hacer a mano.
```
