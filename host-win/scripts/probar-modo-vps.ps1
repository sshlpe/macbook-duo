# Lo llama .github/workflows/modo-vps.yml. Cambia el equipo donde corre (instala un servicio y bloquea la sesión):
# solo para una máquina desechable.
if (-not $env:CI) { throw "solo para la máquina de pruebas de GitHub" }
$exe = (Resolve-Path dist/Tinybook.exe).Path
$dir = Join-Path $env:ProgramFiles "Tinybook"
$key = "HKLM:\Software\Tinybook\VPS"
$sas = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System"
$fallas = 0
$ErrorActionPreference = "Continue"   # GitHub lo pone en Stop: un diagnóstico que falla cortaba la prueba
function Paso($t) { Write-Host "`n=== $t ===" }
function Revisar($que, $ok) { if ($ok) { Write-Host "ok     $que" } else { Write-Host "FALLA  $que"; $script:fallas++ } }
function Registro { Get-Content "$dir\log\host.log" -Encoding utf8 -ErrorAction SilentlyContinue }
function Esperar($seg, $f) { $fin = (Get-Date).AddSeconds($seg); while ((Get-Date) -lt $fin) { if (& $f) { return $true }; Start-Sleep -Milliseconds 500 }; return $false }
function Correr($a) {
  $p = Start-Process $exe -ArgumentList $a -PassThru
  if (-not $p.WaitForExit(60000)) { $p.Kill(); return -1 }   # una ventana de error abierta
  return $p.ExitCode
}

Paso "Sesiones"; query session; Write-Host "este proceso: sesión $((Get-Process -Id $PID).SessionId)"

Paso "Un teléfono ya emparejado"
$datos = "$env:APPDATA\Tinybook"
$env:TINYBOOK_VPS = "1"; $env:TINYBOOK_VPS_OUT = (New-Item dist/salida -ItemType Directory -Force).FullName
./dist/vps.test.exe "-test.run" "^TestVPSPrepare$"
Revisar "almacén del usuario" (Test-Path "$datos\store.bin")
$antes = (Get-ItemProperty $sas).SoftwareSASGeneration

Paso "Activar"
New-Item $key -Force | Out-Null; Set-ItemProperty $key SelfTest "1"
Revisar "instalador" ((Correr "-vps-install", "-vps-lock=true") -eq 0)
Revisar "servicio corriendo" (Esperar 20 { (Get-Service TinybookVPS -ErrorAction SilentlyContinue).Status -eq "Running" })
Revisar "agente abierto" (Esperar 20 { Registro | Select-String "agente .* en la sesión" })
Revisar "autoprueba terminó" (Esperar 20 { Registro | Select-String "autoprueba en la sesión" })
Revisar "captura" (Registro | Select-String "autoprueba en la sesión \d+: true")
Revisar "permiso para Ctrl+Alt+Supr" ((Get-ItemProperty $sas).SoftwareSASGeneration -band 1)
icacls "$dir\datos"
Get-CimInstance Win32_Process -Filter "Name='Tinybook.exe'" | ForEach-Object { "$($_.ProcessId) sesión $($_.SessionId) $((Invoke-CimMethod -InputObject $_ -MethodName GetOwner).User): $($_.CommandLine)" }

Paso "El agente muere: el servicio lo abre de nuevo"
$n = @(Registro | Select-String "agente .* en la sesión").Count
Get-CimInstance Win32_Process -Filter "Name='Tinybook.exe'" | Where-Object CommandLine -Match "-agent" | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
Revisar "volvió" (Esperar 20 { @(Registro | Select-String "agente .* en la sesión").Count -gt $n })

function Servicio { Get-Content "$dir\log\servicio\host.log" -Encoding utf8 -ErrorAction SilentlyContinue }
Paso "Se desconecta la sesión (lo que pasa al cerrar Escritorio remoto)"
# La máquina de GitHub inicia sesión sola: volvería a la consola antes que el servicio. Una VPS no hace eso.
$wl = "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon"
"AutoAdminLogon=$((Get-ItemProperty $wl).AutoAdminLogon) ForceAutoLogon=$((Get-ItemProperty $wl).ForceAutoLogon) AutoLogonCount=$((Get-ItemProperty $wl).AutoLogonCount)"
Set-ItemProperty $wl AutoAdminLogon "0"; Remove-ItemProperty $wl ForceAutoLogon -ErrorAction SilentlyContinue
foreach ($h in "HKLM", "HKCU") {
  $pol = "${h}:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System"
  "$h DisableLockWorkstation=$((Get-ItemProperty $pol -ErrorAction SilentlyContinue).DisableLockWorkstation)"
  Remove-ItemProperty $pol DisableLockWorkstation -ErrorAction SilentlyContinue
}
Esperar 20 { Registro | Select-String "autoprueba en la sesión" | Select-Object -Skip 1 } | Out-Null
$mia = (Get-Process -Id $PID).SessionId

Paso "Teléfono simulado: bloquear, escribir la contraseña, desconectar"
$env:TINYBOOK_VPS_PASS = "Tb-" + [guid]::NewGuid().ToString("N").Substring(0, 12) + "-Aa1"   # solo vive en esta máquina
$env:TINYBOOK_VPS_PASS | ForEach-Object { Set-LocalUser $env:USERNAME -Password (ConvertTo-SecureString $_ -AsPlainText -Force) }
./dist/vps.test.exe "-test.run" "^TestVPSLive$" "-test.v" "-test.timeout" "240s"
Revisar "teléfono simulado" ($LASTEXITCODE -eq 0)
Revisar "abierta, la contraseña no se escribe" (@(Registro | Select-String "desbloquear: no está en la pantalla de contraseña").Count -eq 2)
Revisar "la contraseña no queda en el registro" (-not (Registro | Select-String -SimpleMatch $env:TINYBOOK_VPS_PASS, "no-es-esta", "no-debe-escribirse"))

function Bloqueada { [bool](Get-Process LogonUI -ErrorAction SilentlyContinue | Where-Object SessionId -eq $mia) }
Paso "Bloquear sin uso"
Set-ItemProperty $key IdleSeconds 6 -Type DWord
Revisar "apagar la opción" ((Correr "-vps-set", "LockOnIdle=0") -eq 0)
Start-Sleep 14
Revisar "apagada: sigue abierta" (-not (Bloqueada))
Revisar "encender la opción" ((Correr "-vps-set", "LockOnIdle=1") -eq 0)
Revisar "encendida: se bloquea" (Esperar 20 { Bloqueada })
Revisar "lo hizo el agente" (Registro | Select-String "bloqueada: nadie la usa")
Correr "-vps-set", "LockOnIdle=0" | Out-Null

Paso "Desconectar sin teléfono"
$movidas = @(Servicio | Select-String "sesión $mia llevada a la consola").Count
tsdiscon $mia
1..6 | ForEach-Object { Start-Sleep -Milliseconds 700; query session | Select-String "console|Disc" | Out-String -Stream | Where-Object { $_.Trim() }; "--" }
Revisar "sesión devuelta a la consola" (Esperar 20 { @(Servicio | Select-String "sesión $mia llevada a la consola").Count -gt $movidas })
Start-Sleep 4; query session; Get-Process LogonUI -ErrorAction SilentlyContinue | Select-Object Id, SessionId | Out-String
Revisar "la consola es la misma sesión" ((query session | Out-String) -match "console\s+\S+\s+$mia\s+Active")
Revisar "quedó bloqueada" (Get-Process LogonUI -ErrorAction SilentlyContinue | Where-Object SessionId -eq $mia)

Paso "Captura con la pantalla bloqueada"
$n = @(Registro | Select-String "autoprueba en la sesión").Count
Restart-Service TinybookVPS
Revisar "autoprueba terminó" (Esperar 30 { @(Registro | Select-String "autoprueba en la sesión").Count -gt $n })
Revisar "captura de la pantalla de contraseña" ((Registro | Select-String "autoprueba en la sesión" | Select-Object -Last 1) -match ": true")
Revisar "era el escritorio protegido" (Registro | Select-String "escritorio: Winlogon")
Registro | Select-String "autoprueba en la sesión|escritorio:" | Select-Object -Last 4 | ForEach-Object Line

Paso "Olvidar un teléfono"
Revisar "olvidado" ((Correr "-vps-forget", "11111111-2222-3333-4444-555555555555") -eq 0)
Revisar "el servicio sigue" (Esperar 20 { (Get-Service TinybookVPS).Status -eq "Running" })

Paso "Desactivar"
Revisar "desinstalador" ((Correr "-vps-uninstall") -eq 0)
Revisar "servicio quitado" (-not (Get-Service TinybookVPS -ErrorAction SilentlyContinue))
Revisar "sin procesos" (Esperar 10 { -not (Get-Process Tinybook -ErrorAction SilentlyContinue) })
Revisar "almacén devuelto" ((Test-Path "$datos\store.bin") -and -not (Test-Path "$dir\datos\store.bin"))
./dist/vps.test.exe "-test.run" "^TestVPSForgotten$"
Revisar "vuelve sin el teléfono olvidado" ($LASTEXITCODE -eq 0)
Revisar "política como estaba" ((Get-ItemProperty $sas).SoftwareSASGeneration -eq $antes)

Paso "Registros"
Registro
Get-Content "$dir\log\servicio\host.log" -Encoding utf8 -ErrorAction SilentlyContinue
Get-Content "$datos\vps\host.log" -Encoding utf8 -ErrorAction SilentlyContinue
Write-Host "`n$fallas fallas"; exit [int]($fallas -gt 0)
