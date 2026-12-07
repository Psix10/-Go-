$ErrorActionPreference = "Stop"
$base = "http://localhost:8080"
$category = "smoke-" + (Get-Date -Format "HHmmss")

function Call($method, $path, $body) {
    $params = @{ Uri = "$base$path"; Method = $method; UseBasicParsing = $true }
    if ($null -ne $body) {
        $params.Body = [System.Text.Encoding]::UTF8.GetBytes(($body | ConvertTo-Json -Depth 5))
        $params.ContentType = "application/json"
    }
    try {
        $r = Invoke-WebRequest @params
        return @{ Status = [int]$r.StatusCode; Body = $r.Content }
    } catch {
        $resp = $_.Exception.Response
        if ($null -eq $resp) { throw }
        $reader = New-Object System.IO.StreamReader($resp.GetResponseStream())
        return @{ Status = [int]$resp.StatusCode; Body = $reader.ReadToEnd() }
    }
}

function Check($name, $ok, $result) {
    $mark = if ($ok) { "OK  " } else { "FAIL" }
    Write-Host ("{0} {1} -> {2} {3}" -f $mark, $name, $result.Status, $result.Body)
    if (-not $ok) { $script:failed = $true }
}

$failed = $false

$r = Call "GET" "/ping" $null
Check "GET /ping" ($r.Status -eq 200 -and $r.Body -eq "pong") $r

$r = Call "POST" "/api/budgets" @{ category = $category; limit = 5000 }
Check "POST /api/budgets" ($r.Status -ge 200 -and $r.Status -lt 300) $r

$r = Call "GET" "/api/budgets" $null
Check "GET /api/budgets" ($r.Status -eq 200 -and $r.Body -like "*$category*") $r

$r = Call "POST" "/api/transactions" @{ amount = 1000; category = $category; description = "docker smoke"; date = "2026-11-02" }
Check "POST /api/transactions" ($r.Status -ge 200 -and $r.Status -lt 300) $r

$r = Call "GET" "/api/transactions" $null
Check "GET /api/transactions" ($r.Status -eq 200 -and $r.Body -like "*$category*") $r

$r = Call "GET" "/api/reports/summary?from=2026-11-01&to=2026-11-30" $null
Check "GET /api/reports/summary" ($r.Status -eq 200) $r

$items = @(
    @{ amount = 100; category = $category; description = "bulk 1"; date = "2026-11-03" },
    @{ amount = 200; category = $category; description = "bulk 2"; date = "not-a-date" },
    @{ amount = 300; category = $category; description = "bulk 3"; date = "2026-11-04" }
)
$r = Call "POST" "/api/transactions/bulk?workers=2" $items
Check "POST /api/transactions/bulk" ($r.Status -ge 200 -and $r.Status -lt 300) $r

$r = Call "POST" "/api/transactions/bulk?workers=0" $items
Check "bulk workers=0 rejected" ($r.Status -eq 400) $r

if ($failed) { Write-Host "Smoke test FAILED"; exit 1 }
Write-Host "Smoke test passed"
