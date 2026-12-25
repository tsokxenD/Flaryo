# Read-only: run from ordinary PowerShell as the Flaryo user.
# No hidden trims, process kills, proxy writes or configuration changes.
param([string]$InstallRoot = "$env:LOCALAPPDATA\Programs\Flaryo")
$all = Get-CimInstance Win32_Process | Select-Object Name,ProcessId,ParentProcessId,ExecutablePath
$roots = @($all | Where-Object { $_.ExecutablePath -eq (Join-Path $InstallRoot "Emberlane.exe") } | ForEach-Object ProcessId)
$ids = [System.Collections.Generic.HashSet[uint32]]::new()
foreach($id in $roots){ [void]$ids.Add($id) }
do {
  $changed=$false
  foreach($p in $all){ if($ids.Contains([uint32]$p.ParentProcessId) -and $ids.Add([uint32]$p.ProcessId)){ $changed=$true } }
}while($changed)
$dataRoot=Join-Path $env:LOCALAPPDATA "Emberlane\Dashboard"
foreach($p in ($all|Where-Object {$_.Name -eq "msedgewebview2.exe"})){
  # Some browser processes are reparented by WebView2; only inspect WebView2's
  # own command line to match this app's dedicated data directory.
  $instance=Get-CimInstance Win32_Process -Filter "ProcessId=$($p.ProcessId)"
  if($instance.CommandLine -and $instance.CommandLine.IndexOf($dataRoot,[System.StringComparison]::OrdinalIgnoreCase) -ge 0){ [void]$ids.Add([uint32]$p.ProcessId) }
}
do {
  $changed=$false
  foreach($p in $all){ if($ids.Contains([uint32]$p.ParentProcessId) -and $ids.Add([uint32]$p.ProcessId)){ $changed=$true } }
}while($changed)
$rows = foreach($id in $ids){ $p = Get-Process -Id $id -ErrorAction SilentlyContinue;if($p){[pscustomobject]@{PID=$id;Name=$p.ProcessName;WorkingSetMiB=[math]::Round($p.WorkingSet64/1MB,2);PrivateMiB=[math]::Round($p.PrivateMemorySize64/1MB,2)}} }
$rows | Sort-Object Name,PID | Format-Table -AutoSize
"Summed working sets (can double-count shared memory): {0:N1} MiB" -f (($rows|Measure-Object WorkingSetMiB -Sum).Sum)
"Summed private committed memory (not resident-only): {0:N1} MiB" -f (($rows|Measure-Object PrivateMiB -Sum).Sum)
