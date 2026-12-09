//go:build windows

package command

import (
	"fmt"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// defaultShell: en Windows las pruebas usan la misma shell que el motor,
// PowerShell (no hay una shell "mínima" equivalente a /bin/sh).
var defaultShell = pickShell(nil)

// psSelf deja en $sh la ruta de la propia PowerShell, para lanzar un hijo
// con la misma versión (powershell.exe o pwsh.exe).
const psSelf = `$sh = (Get-Process -Id $PID).Path` + "\n"

// psSpawn lanza un hijo que vive 300 s y guarda su pid en el archivo dado.
func psSpawn(pidFile string) string {
	return psSelf +
		`$c = Start-Process -FilePath $sh -ArgumentList '-NoProfile','-Command','Start-Sleep -Seconds 300' -PassThru -WindowStyle Hidden` + "\n" +
		`[IO.File]::WriteAllText(` + psQuote(pidFile) + `, "$($c.Id)")` + "\n"
}

// snips son los trozos de guion que cada shell escribe distinto (TASK-043).
var snips = shellSnips{
	True: "exit 0",
	Pwd:  `(Get-Location).Path`,
	CdPwd: func(dir string) string {
		return `Set-Location ` + psQuote(dir) + "\n" + `(Get-Location).Path`
	},
	Env:       `Get-ChildItem Env: | ForEach-Object { "$($_.Name)=$($_.Value)" }`,
	ReadStdin: `$x = [Console]::In.ReadLine(); Write-Output "got=[$x] status=0"`,
	TopWords: func(data, out string) string {
		return `Get-Content ` + psQuote(data) + ` | Group-Object | Sort-Object Count -Descending |` +
			` Select-Object -First 1 | ForEach-Object { "$($_.Count) $($_.Name)" } |` +
			` Out-File -Encoding utf8 ` + psQuote(out) + "\n" +
			`Get-Content ` + psQuote(out) + "\n" +
			`[Console]::Error.WriteLine('to-stderr')` + "\n" +
			`exit 3`
	},
	Lines: func(n int) string {
		return fmt.Sprintf(`1..%d | ForEach-Object { "line $_" }`, n)
	},
	LinesThenFail: func(n int) string {
		return fmt.Sprintf(`1..%d | ForEach-Object { "line $_" }`, n) + "\n" +
			`[Console]::Error.WriteLine('boom')` + "\n" + `exit 1`
	},
	TwoLines: `Write-Output 'a'; Write-Output 'b'`,
	LongLine: `[Console]::Out.WriteLine('é' * 3000); [Console]::Out.Write('no newline at end')`,
	Echo:     func(s string) string { return `Write-Output ` + psQuote(s) },
	SpawnThenWait: func(pidFile string) string {
		return psSpawn(pidFile) + `Write-Output 'started'` + "\n" + `Start-Sleep -Seconds 300`
	},
	EchoSpawnWait: func(pidFile string) string {
		return `Write-Output 'partial'` + "\n" + psSpawn(pidFile) + `Start-Sleep -Seconds 300`
	},
	SpawnThenExit: func(pidFile string) string {
		return psSpawn(pidFile) + `Write-Output 'done'`
	},
}

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for range 150 {
		if !alive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive", pid)
}
