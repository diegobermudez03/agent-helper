# TASK-003: Herramientas de lectura con límites de raíz

- Estado: Hecha
- Fase: F0
- Depende de: TASK-002
- Modelo sugerido: Opus, esfuerzo medio (toca seguridad)

## Objetivo

`list_dir`, `search_files` y `read_file` restringidas a raíces autorizadas con `os.Root`, con salida acotada.

## Criterios de aceptación

- [x] Acceso solo vía `os.Root`; pruebas de escape con `..`, rutas absolutas, symlinks hacia fuera y symlinks encadenados.
- [x] `read_file` con intervalos numerados, indicador de truncado y forma de continuar (siguiente `start_line`).
- [x] `search_files` con límite de resultados y de tamaño por fragmento; ignora binarios.
- [x] Exclusión de secretos del contexto automático (`.env`, llaves, etc.) con lista configurable.
- [x] Límites de bytes y archivos por llamada definidos como constantes en el motor.

## Evidencia

2026-11-29, desde `engine/`:

- `go test -race -cover ./... && go vet ./... && gofmt -l .`: ok, sin archivos por formatear. Cobertura: workspace 89,9 %, tools 80,4 %, protocol 95,1 %, agentd 81,8 %.
- `go test -count=1 -v ./internal/workspace/`: 16 pruebas y 44 subpruebas en verde, entre ellas:
  - `TestEscapesAreRejected`: `../outside/...`, `src/../../outside/...`, `..`, ruta absoluta del equipo, `/etc/passwd`, symlink relativo hacia fuera, symlink absoluto, symlink a carpeta de fuera, cadena `chain1 → chain2 → src/../../outside/...`, symlink anidado `src/sneaky`, cadena `src/up/src/up/escape_dir/...`, bucle `loopA ↔ loopB`, NUL y ruta demasiado larga. Ningún mensaje expone la ruta absoluta.
  - `TestOSRootBlocksEscapes`: la segunda capa (`os.Root.Open` directo) también rechaza los escapes.
  - `TestSecretsAreExcluded`: `.env`, `.ENV` (mayúsculas), symlink a `.env`, `*.pem`, contenido de `.ssh/`, `.env` alcanzado vía symlink de carpeta; `.env.example` sí se lee.
  - `TestReadFileRanges` y `TestReadFileLimitsAndFormats`: intervalo 37-70, ventana por defecto de 400 líneas con `continue with start_line=401`, recorte por bytes, línea larga cortada sin partir runas, CRLF, sin salto final, vacío, binario, carpeta, inexistente.
  - `TestSearchModes`, `TestSearchSkipsSecretsBinariesAndSymlinks`, `TestSearchFileLimit`: literal, regex, mayúsculas, glob por nombre y por ruta, `max_results`, fragmento de 300 bytes, archivos grandes omitidos, binarios, secretos, `.git`, `node_modules` y symlinks no recorridos, tope de 5000 archivos, cancelación.
  - `TestReadFileRejectsFIFO` (unix): un FIFO se rechaza sin abrirlo (abrirlo bloquearía).
  - `TestRegisterAndExecute`: las tres herramientas se ejecutan vía `tools.Registry.Execute`; `start_line: 3.0` se acepta.

## Notas

- Paquete `engine/internal/workspace`. `tools.Definition` gana `Run tools.Handler` (no se serializa) y `Registry.Execute` valida y ejecuta.
- Dos capas: toda E/S va por `os.Root`, y antes el motor resuelve la ruta componente a componente (`Lstat` + `Readlink`, máximo 16 saltos). Esa resolución da errores claros (`outside_root`, `symlink_loop`) y permite aplicar la lista de secretos a la ruta real, así un symlink inocente hacia `.env` también se bloquea.
- La limpieza de la ruta pedida es léxica (`path.Clean`) y rechaza lo que empiece por `..`; los `..` que salen de expandir symlinks se aplican sobre la ruta real. Los symlinks absolutos se rechazan siempre, aunque apunten dentro de la raíz.
- Secretos: `DefaultSecretPatterns` con sintaxis tipo `.gitignore` (patrón sin `/` contra cada componente, con `/` contra la ruta, `!` para excepciones, gana la última), sin distinguir mayúsculas. `Options.SecretPatterns` la sustituye. `list_dir` muestra el nombre como `[excluded: secret]` sin leerlo; `search_files` los omite; `read_file` devuelve error `secret`. `workspace.IsDenied` permite reportar escapes y secretos como `denied`.
- Límites (constantes en `workspace.go`): 400 líneas y 64 KiB por `read_file`, 2000 bytes por línea, archivos hasta 16 MiB; 500 entradas en `list_dir`; `search_files` con 50 resultados por defecto y 100 máximo, 300 bytes por fragmento, 5000 archivos examinados, archivos de más de 1 MiB omitidos, 64 KiB de salida.
- Varias raíces: con más de una, el primer componente es el nombre de la raíz y `list_dir "."` lista las raíces.
- Límites conocidos y aceptados: los hard links hacia fuera no se detectan (tampoco `os.Root`); entre la resolución y la apertura un archivo podría cambiarse por otro de la raíz (no permite salir de ella, solo saltarse la lista de secretos en una carrera local).
