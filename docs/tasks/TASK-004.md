# TASK-004: apply_patch con versión base y escritura atómica

- Estado: Hecha
- Fase: F0
- Depende de: TASK-003
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Recibir un parche con contexto y una versión base (hash del contenido), producir el diff para aprobación y escribir de forma atómica solo si el archivo no cambió.

## Criterios de aceptación

- [x] Parche sobre versión vieja se bloquea con error explícito.
- [x] Escritura atómica (archivo temporal en la misma carpeta + rename) dentro de la raíz.
- [x] Diff unificado legible para la UI.
- [x] Separación propuesta → aprobación → aplicación; sin aprobación no se escribe.
- [x] Pruebas de contexto que no coincide, archivo nuevo, archivo borrado entre propuesta y aplicación.

## Evidencia

2026-11-29, desde `engine/`:

- `go test -race -count=1 -cover ./... && go vet ./... && gofmt -l .`: ok, sin archivos por formatear. Cobertura: diff 97,9 %, workspace 88,2 %, protocol 95,1 %, tools 80,4 %, agentd 81,8 %.
- `go test -count=1 -v ./internal/workspace/ ./internal/diff/`: 29 pruebas y 71 subpruebas en verde. Las nuevas:
  - `TestStaleBaseVersionIsBlocked`: versión vieja o inventada → error `stale` ("the file changed since you read it… read it again"); mayúsculas y espacios en la versión se toleran.
  - `TestEditMatching`: contexto que no coincide (indentación distinta, números de línea copiados) → `no_match`; `old_text` ambiguo → `no_match` con "matches 2 places", y con más contexto se resuelve; varios bloques; bloques solapados; parche sin cambios; adaptación a CRLF; borrado de texto.
  - `TestCreateFile`: archivo nuevo con carpetas intermedias, diff desde `/dev/null`, la propuesta no crea nada; crear sobre existente → `exists`; archivo vacío.
  - `TestChangesBetweenProposalAndApply`: archivo borrado → `conflict` y no se recrea; modificado por otro editor → `stale` y se conserva el cambio ajeno; creado por otro antes de aplicar → `conflict`; la ruta pasó a ser symlink a otro archivo → `conflict`; propuesta alterada → `invalid`; propuesta serializada a JSON y aplicada después → ok; contexto cancelado → no escribe.
  - `TestProposeThenApply`: proponer no escribe; aplicar conserva permisos (0755), no deja temporales, devuelve la versión nueva que `read_file` muestra; aplicar dos veces la misma propuesta → `stale`.
  - `TestAtomicWriteCheckFailure`: si la comprobación previa al rename falla, el destino queda intacto y el temporal se borra (modificar y crear).
  - `TestPatchSecurity`: escape relativo, absoluto, symlink a archivo y a carpeta de fuera, symlink colgante, secretos (`.env`, symlink a `.env`, crear `.env.local`, `server.key`, `.ssh/config`), carpeta, raíz, binario, ruta bajo un archivo, combinaciones de argumentos inválidas. Un symlink dentro de la raíz se respeta: se escribe el destino real y el symlink sigue intacto.
  - `TestApplyPatchToolNeedsApproval` y `TestApplyPatchToolWithoutApprover`: vía `tools.Registry.Execute`, el aprobador recibe la propuesta con el diff; rechazo → `rejected` (`IsDenied` true) sin escribir; error del canal → no escribe; sin aprobador configurado → nunca escribe; aprobado → escribe y responde `Patched main.go (+1 -1 lines). New version: …` con el diff.
  - `TestUnifiedGolden`, `TestRoundTripAndMinimal` (500 casos aleatorios: aplicar el diff reconstruye el texto nuevo y la cantidad de cambios es mínima frente a LCS), `TestMyersFallbackStillCorrect`.
- `go test -run XXX -bench . ./internal/diff/`: archivo de 200 000 líneas con un cambio, 5 ms por diff.

## Notas

- Formato para el modelo: bloques `edits[{old_text,new_text}]` en lugar de diff unificado. Los modelos locales copian texto exacto con más fiabilidad que números de línea o hunks; cada `old_text` debe aparecer una sola vez (eso es el "contexto"). Archivo nuevo: `base_version: "new"` y `content`.
- Versión: primeros 16 hex del SHA-256 del contenido. `read_file` la muestra en la cabecera (`main.go (lines 1-5 of 5, version …)`) y el resultado de `apply_patch` devuelve la nueva para encadenar parches sin releer.
- API en `engine/internal/workspace/patch.go`: `ProposePatch` (valida y calcula, no escribe) → `Proposal` serializable (para persistirla en TASK-005 mientras espera aprobación) → `ApplyPatch` (re-resuelve la ruta, exige la misma ruta real y la misma versión, escribe). `Options.ApprovePatch` es el canal de aprobación de la herramienta registrada; si es nil, `apply_patch` nunca escribe.
- Escritura: temporal `.agent-<nombre>.<aleatorio>.tmp` en la misma carpeta vía `os.Root` (`O_EXCL`), fsync, nueva comprobación de versión, `Rename` y fsync de la carpeta. Para archivos nuevos el paso final es `Link` (falla si alguien lo creó entretanto) con `Rename` como respaldo. Se conservan los permisos del archivo original.
- Diff: paquete `engine/internal/diff`, Myers con recorte de prefijo/sufijo y tope de 1000 diferencias (por encima, el tramo central se muestra como un reemplazo), 3 líneas de contexto, formato GNU (`\ No newline at end of file`). Al modelo se le devuelven hasta 16 KiB del diff.
- Límites: 20 bloques por llamada, 64 Ki caracteres por bloque o `content`, archivo resultante hasta 16 MiB, solo texto.
- Límite conocido: entre la última comprobación y el rename queda una ventana de microsegundos en la que otro proceso podría escribir; el rename nunca deja un archivo a medias. El rename rompe hard links del archivo editado (queda un archivo nuevo).
