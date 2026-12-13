# Agent Helper

Extensión de Chrome y motor local que extienden el chat de IA que ya usas (ChatGPT, Gemini, DeepSeek): un botón junto al cuadro de texto hace que el siguiente mensaje trabaje sobre una carpeta de tu equipo. Herramienta personal, solo para Windows; no se distribuye.

- Instalar y usar: [docs/USO.md](docs/USO.md)
- Qué es y por qué: [docs/PROJECT.md](docs/PROJECT.md)
- Estado y plan: [docs/STATUS.md](docs/STATUS.md), [docs/ROADMAP.md](docs/ROADMAP.md)

Instalación en una línea (desde la raíz): `powershell -ExecutionPolicy Bypass -File scripts\register-host.ps1`, y cargar `extension\agent-helper` en `chrome://extensions` (modo de desarrollador).

Pruebas del motor: `cd engine && go test ./... && go vet ./... && gofmt -l .`
