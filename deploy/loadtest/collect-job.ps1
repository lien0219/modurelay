param(
    [Parameter(Mandatory = $true)][string]$JobName,
    [Parameter(Mandatory = $true)][string]$Namespace,
    [Parameter(Mandatory = $true)][string]$OutDir
)
$ErrorActionPreference = 'Stop'
if (Test-Path -LiteralPath $OutDir) { throw 'Output directory must not exist.' }
$jobText = & kubectl get job $JobName -n $Namespace -o json
if ($LASTEXITCODE -ne 0) { throw 'Cannot read Job.' }
$job = ($jobText -join "`n") | ConvertFrom-Json
$podText = & kubectl get pods -n $Namespace -l "job-name=$JobName" -o json
if ($LASTEXITCODE -ne 0) { throw 'Cannot read generator Pods.' }
$pods = (($podText -join "`n") | ConvertFrom-Json).items
$seen = New-Object 'System.Collections.Generic.HashSet[int]'
$null = New-Item -ItemType Directory -Path $OutDir
$utf8 = New-Object System.Text.UTF8Encoding($false)
foreach ($pod in $pods) {
    if ($pod.status.phase -ne 'Succeeded' -and $pod.status.phase -ne 'Failed') {
        throw 'All generator Pods must finish before collection.'
    }
    $index = [int]$pod.metadata.annotations.'batch.kubernetes.io/job-completion-index'
    if (-not $seen.Add($index)) { throw 'Duplicate shard index; inspect Pod replacement before merging.' }
    $logs = & kubectl logs $pod.metadata.name -n $Namespace -c loadtest --timestamps=false
    if ($LASTEXITCODE -ne 0) { throw 'Cannot read generator logs.' }
    $json = $logs -join "`n"
    $report = $json | ConvertFrom-Json
    if ($report.schema_version -ne 1 -or $report.config.shard_index -ne $index) {
        throw 'Missing or invalid shard report; inspect Pod termination.'
    }
    $path = Join-Path $OutDir "shard-$index.json"
    [System.IO.File]::WriteAllText([System.IO.Path]::GetFullPath($path), $json, $utf8)
}
if ($seen.Count -ne [int]$job.spec.completions) { throw 'Incomplete shard set; no capacity claim is possible.' }
Write-Output "Collected $($seen.Count) shard reports into $OutDir. Merge and inspect errors before comparison."
