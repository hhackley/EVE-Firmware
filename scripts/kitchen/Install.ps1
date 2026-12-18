param([Parameter(Mandatory=$true)][ValidateSet('install','start','status','restore','resume')][string]$Action)
$ErrorActionPreference='Stop'
$adb="$env:USERPROFILE\EVE-Flashing\tools\platform-tools\adb.exe"
$serial='@serial@'
foreach ($line in Get-Content "$PSScriptRoot\SHA256SUMS") {
    $hash,$name=$line -split '  ',2
    if ((Get-FileHash "$PSScriptRoot\$name" -Algorithm SHA256).Hash -ne $hash) {throw "Bad checksum $name"}
}
$body=[IO.File]::ReadAllText("$PSScriptRoot\device.sh").Replace("`r",'')
function Invoke-KitchenStep([string]$Step) {
    $body | & $adb -s $serial shell -T "sed 's/\r`$//' | /system/bin/sh -s -- $Step"
    if ($LASTEXITCODE) {throw "Stopped during $Step. No automatic restart."}
}
if ($Action -eq 'install') {
    Invoke-KitchenStep inspect
    & $adb -s $serial push "$PSScriptRoot\application" /data/misc/eve/panel.next
    if ($LASTEXITCODE) {throw 'Panel transfer failed'}
    & $adb -s $serial push "$PSScriptRoot\lanovod" /data/misc/eve/service.next
    if ($LASTEXITCODE) {throw 'Service transfer failed'}
}
Invoke-KitchenStep $Action
