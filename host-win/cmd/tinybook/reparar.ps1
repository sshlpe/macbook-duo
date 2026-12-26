# Repone Tinybook (modo VPS) si el antivirus u otra cosa lo borró. Lo escribe Tinybook al activarse y al actualizarse, y
# se abre con el ícono "Reparar Tinybook" del escritorio. Solo corre cuando alguien lo abre.
#
# Baja la misma versión que estaba instalada y comprueba su SHA-256, anotado abajo por esa misma copia: un archivo
# distinto no se instala. Los teléfonos y las opciones no se tocan.
param(
  [string]$Origen = "https://github.com/sshlpe/macbook-duo/releases/download/win-v@VERSION@/Tinybook.exe",
  [switch]$Quitar,      # al desactivar el modo VPS: retira el permiso de Windows Defender que se dio aquí
  [switch]$Permitir,    # no preguntar por el permiso (pruebas)
  [switch]$Silencioso   # sin ventanas (pruebas)
)
$ErrorActionPreference = "Stop"
$version = "@VERSION@"
$huella = "@SHA256@"
$exe = Join-Path $PSScriptRoot "Tinybook.exe"
$clave = "HKLM:\Software\Tinybook\VPS"
Add-Type -AssemblyName System.Windows.Forms

function Avisar($texto, $icono) {
  if ($Silencioso) { Write-Host $texto } else { [void][Windows.Forms.MessageBox]::Show($texto, "Reparar Tinybook", "OK", $icono) }
}
function Preguntar($texto) {
  if ($Silencioso) { return $false }
  return [Windows.Forms.MessageBox]::Show($texto, "Reparar Tinybook", "YesNo", "Question", "Button2") -eq "Yes"
}

$yo = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $yo.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  try { Start-Process "$PSHOME\powershell.exe" -Verb RunAs -ArgumentList "-NoProfile -ExecutionPolicy RemoteSigned -File `"$PSCommandPath`"" }
  catch { Avisar "Para reparar Tinybook hay que aceptar el permiso de administrador." "Warning" }
  exit
}

if ($Quitar) {
  Remove-MpPreference -ExclusionPath $exe
  Remove-ItemProperty $clave Permitido -ErrorAction SilentlyContinue
  exit 0
}

function Sana {   # leerla entera hace que el antivirus la revise
  try { return (Get-FileHash $exe -Algorithm SHA256).Hash -eq $huella } catch { return $false }
}
function Instalar($datos) {
  # Con el servicio corriendo no se puede escribir encima.
  Stop-Service TinybookVPS -Force -ErrorAction SilentlyContinue
  Get-Process Tinybook -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe } | Stop-Process -Force -ErrorAction SilentlyContinue
  Start-Sleep 1
  try {
    [IO.File]::WriteAllBytes($exe, $datos)
    Start-Sleep 3
    if (-not (Sana)) { return "el archivo desapareció al instalarlo" }
    $p = Start-Process $exe -ArgumentList "-vps-repair" -PassThru
    if (-not $p.WaitForExit(90000)) { return "Tinybook no respondió" }
    if ($p.ExitCode -ne 0) { return "Tinybook no pudo encender el servicio" }
    Start-Sleep 5
    if (-not (Sana)) { return "el archivo desapareció después de abrirlo" }
    if ((Get-Service TinybookVPS).Status -ne "Running") { return "el servicio no quedó encendido" }
    return ""
  } catch { return $_.Exception.Message }
}
function Bloqueo($desde) {   # ¿fue Windows Defender, desde esa hora?
  if (-not (Get-Command Get-MpThreatDetection -ErrorAction SilentlyContinue)) { return $false }
  $d = Get-MpThreatDetection -ErrorAction SilentlyContinue | Where-Object {
    $_.LastThreatStatusChangeTime -ge $desde -and ($_.Resources -join "|") -like "*$exe*" }
  return [bool]$d
}
function DarPermiso {
  Add-MpPreference -ExclusionPath $exe
  if (-not (Test-Path $clave)) { New-Item $clave -Force | Out-Null }
  Set-ItemProperty $clave Permitido 1 -Type DWord
}

try {
  Write-Host "`n  Reparando Tinybook $version. Puede tardar un minuto...`n"
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  try { $datos = (New-Object Net.WebClient).DownloadData($Origen) }
  catch { throw "No se pudo descargar Tinybook. Revisa la conexión a internet y prueba de nuevo.`n`n$($_.Exception.Message)" }
  $sha = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash($datos)).Replace("-", "")
  if ($sha -ne $huella) { throw "La descarga no es la copia de Tinybook que estaba instalada, así que no la instalé." }

  if ($Permitir) { DarPermiso }
  $inicio = (Get-Date).AddSeconds(-5)
  $falla = Instalar $datos
  if ($falla -and (Bloqueo $inicio)) {
    $si = Preguntar ("Windows Defender volvió a bloquear Tinybook.`n`n" +
      "Comprobé que es la misma copia que tenías instalada. ¿Permitirla en este equipo?`n`n" +
      "Defender dejará de revisar solo este archivo:`n$exe`n`nEl permiso se retira al desactivar el modo VPS.")
    if (-not $si) { throw "Tinybook sigue bloqueado por Windows Defender." }
    try { DarPermiso } catch { throw "Windows no dejó dar el permiso. Puede que lo administre tu proveedor.`n`n$($_.Exception.Message)" }
    $falla = Instalar $datos
  }
  if ($falla) { throw "No se pudo reparar: $falla." }
  if (-not $Silencioso) { Start-Process explorer.exe "`"$exe`"" }   # el ícono de la bandeja, sin permisos de administrador
  Avisar "Listo: Tinybook $version funciona de nuevo. Tus teléfonos siguen emparejados." "Information"
  exit 0
} catch {
  Avisar $_.Exception.Message "Error"
  exit 1
}
