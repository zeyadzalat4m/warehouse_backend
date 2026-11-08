[CmdletBinding()]
param(
    [ValidateSet("Docker", "Local")]
    [string]$MongoMode = "Docker",
    [string]$LocalMongoUri = "mongodb://127.0.0.1:27017/erp_integration?replicaSet=rs0"
)

$ErrorActionPreference = "Stop"

$backendRoot = Split-Path -Parent $PSScriptRoot
$containerName = "erp-mongo-qa-$([guid]::NewGuid().ToString('N'))"
$localIntegrationUri = $LocalMongoUri
$previousIntegrationUri = $env:MONGO_INTEGRATION_URI
$containerStarted = $false

try {
    if ($MongoMode -eq "Docker") {
        try {
            & docker info *> $null
        }
        catch {
            throw "Docker daemon is unavailable. Start Docker Desktop and rerun this script. $($_.Exception.Message)"
        }
        if ($LASTEXITCODE -ne 0) {
            throw "Docker daemon is unavailable. Start Docker Desktop and rerun this script."
        }

        & docker run --rm --detach --name $containerName --publish "127.0.0.1::27017" mongo:7 mongod --replSet rs0 --bind_ip_all
        if ($LASTEXITCODE -ne 0) {
            throw "Could not start the disposable MongoDB container."
        }
        $containerStarted = $true

        $portOutput = & docker port $containerName "27017/tcp"
        if ($LASTEXITCODE -ne 0) {
            throw "Could not determine the disposable MongoDB host port."
        }
        $portMatch = [regex]::Match(($portOutput -join "`n"), '127\.0\.0\.1:(\d+)')
        if (-not $portMatch.Success) {
            throw "MongoDB did not bind to an ephemeral loopback port."
        }
        $mongoPort = $portMatch.Groups[1].Value

        & docker exec $containerName mongosh --quiet --eval 'rs.initiate({_id:"rs0",members:[{_id:0,host:"localhost:27017"}]})'
        if ($LASTEXITCODE -ne 0) {
            throw "Could not initialize the disposable MongoDB replica set."
        }

        $deadline = (Get-Date).AddSeconds(60)
        $primaryReady = $false
        while ((Get-Date) -lt $deadline) {
            $primaryOutput = & docker exec $containerName mongosh --quiet --eval 'db.hello().isWritablePrimary' 2>$null
            if ($LASTEXITCODE -eq 0 -and ($primaryOutput -join "").Trim() -eq "true") {
                $primaryReady = $true
                break
            }
            Start-Sleep -Seconds 1
        }
        if (-not $primaryReady) {
            throw "The disposable MongoDB replica set did not elect a primary within 60 seconds."
        }

        $integrationUri = "mongodb://127.0.0.1:$mongoPort/?directConnection=true"
    }
    else {
        if ($localIntegrationUri -cnotmatch '^mongodb://127\.0\.0\.1:27017/erp_integration\?replicaSet=rs0$') {
            throw "Local MongoDB test URI must target 127.0.0.1:27017/erp_integration with replicaSet=rs0 and no credentials."
        }

        $mongoService = Get-CimInstance Win32_Service -Filter "Name='MongoDB'"
        if ($null -eq $mongoService -or $mongoService.State -ne "Running" -or $mongoService.ProcessId -eq 0) {
            throw "The MongoDB Windows service must be running before local integration tests can start."
        }
        if ($mongoService.PathName -notmatch '(?i)mongod\.exe' -or $mongoService.PathName -notmatch '(?i)--config\s+') {
            throw "The MongoDB service command line is not the expected mongod --config invocation."
        }

        $configMatch = [regex]::Match($mongoService.PathName, '(?i)--config\s+(?:"([^"]+)"|(\S+))')
        $configPath = if ($configMatch.Groups[1].Success) { $configMatch.Groups[1].Value } else { $configMatch.Groups[2].Value }
        if (-not (Test-Path $configPath -PathType Leaf)) {
            throw "The MongoDB service configuration file could not be verified."
        }
        $mongoConfig = Get-Content $configPath -Raw
        if ($mongoConfig -notmatch '(?m)^\s*port:\s*27017\s*(?:#.*)?$' -or
            $mongoConfig -notmatch '(?m)^\s*bindIp:\s*127\.0\.0\.1\s*(?:#.*)?$') {
            throw "Local test mode requires MongoDB port 27017 bound only to 127.0.0.1."
        }

        $listeners = @(Get-NetTCPConnection -State Listen -LocalPort 27017 -ErrorAction Stop)
        if ($listeners.Count -eq 0 -or
            @($listeners | Where-Object { $_.LocalAddress -ne "127.0.0.1" }).Count -gt 0 -or
            @($listeners | Where-Object { $_.OwningProcess -ne $mongoService.ProcessId }).Count -gt 0) {
            throw "Port 27017 is not exclusively owned by the loopback-bound MongoDB Windows service."
        }
        $listenerProcess = Get-Process -Id $mongoService.ProcessId -ErrorAction Stop
        if ($listenerProcess.ProcessName -ne "mongod") {
            throw "Port 27017 is not owned by the expected mongod process."
        }

        $integrationUri = $localIntegrationUri
    }

    $env:MONGO_INTEGRATION_URI = $integrationUri
    Push-Location $backendRoot
    try {
        if ($MongoMode -eq "Local") {
            & go run .\scripts\init-local-mongo-rs.go -check
            if ($LASTEXITCODE -ne 0) {
                throw "The local MongoDB replica set is not healthy."
            }
        }

        & go test ./internal/integration -run Integration -count=1 -v
        if ($LASTEXITCODE -ne 0) {
            throw "Authenticated and transaction integration tests failed."
        }

        Remove-Item Env:MONGO_INTEGRATION_URI -ErrorAction SilentlyContinue
        & go test ./...
        if ($LASTEXITCODE -ne 0) {
            throw "The complete backend Go test suite failed."
        }
    }
    finally {
        Pop-Location
    }
}
finally {
    if ($null -eq $previousIntegrationUri) {
        Remove-Item Env:MONGO_INTEGRATION_URI -ErrorAction SilentlyContinue
    }
    else {
        $env:MONGO_INTEGRATION_URI = $previousIntegrationUri
    }

    if ($containerStarted) {
        & docker stop $containerName
        if ($LASTEXITCODE -ne 0) {
            Write-Error "Failed to stop disposable container $containerName; remove that exact container after verifying its identity."
        }
    }
}
