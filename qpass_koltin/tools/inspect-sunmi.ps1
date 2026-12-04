param(
    [string]$Adb = "adb",
    [string]$Serial
)

$ErrorActionPreference = "Stop"
$adbCommand = Get-Command $Adb -CommandType Application -ErrorAction SilentlyContinue
if (-not $adbCommand) {
    throw "ADB was not found. Install Android SDK Platform-Tools or supply -Adb with the path to adb.exe."
}
$adbPath = $adbCommand.Source
$deviceArgs = @()
if ($Serial) { $deviceArgs = @("-s", $Serial) }

function Invoke-DeviceAdb {
    $result = & $adbPath @deviceArgs @args
    if ($LASTEXITCODE -ne 0) { throw "ADB call failed. Check the device connection and USB debugging authorization." }
    $result
}

if ((Invoke-DeviceAdb get-state) -ne "device") {
    throw "Connect and authorize the kiosk. Use -Serial if more than one device is connected."
}

$properties = [ordered]@{
    Manufacturer = "ro.product.manufacturer"
    Model = "ro.product.model"
    AndroidVersion = "ro.build.version.release"
    ApiLevel = "ro.build.version.sdk"
    Firmware = "ro.build.display.id"
    CpuAbis = "ro.product.cpu.abilist"
}

$report = [ordered]@{}
foreach ($property in $properties.GetEnumerator()) {
    $report[$property.Key] = (Invoke-DeviceAdb shell getprop $property.Value | Out-String).Trim()
}
$report["PrinterPackageCandidates"] = @(Invoke-DeviceAdb shell pm list packages |
    Where-Object { $_ -match "sunmi|woyou|print" })
$report | ConvertTo-Json -Depth 3
