# internal/pdf

Copia de `github.com/ledongthuc/pdf` (versión `v0.0.0-20261125152515-e8918f005efa`, BSD-3-Clause, ver `LICENSE`), que a su vez deriva de `rsc.io/pdf`. Se trae al repositorio para poder corregirla (ADR-0025). Cambios propios, marcados con `agent-helper:` en el código:

- `page.go`, `getEncoder`: la tabla `ToUnicode` de una fuente manda sobre su `/Encoding` (PDF 32000-1, 9.10.2). Sin esto, los PDF con fuentes Type 3 (por ejemplo, los que imprime Firefox) salían con las letras desplazadas.

Las pruebas de este código están en `internal/doctext`.
- `page.go`, `Content`: las fuentes de la página se leen una vez (como en `GetPlainText`), no en cada operador `Tf`.
- `page.go`, `Font`: el nombre y los anchos de una fuente de `fontCache` se leen una vez (antes, por cada carácter).
