[CmdletBinding()]
param(
    [string]$ApiBaseUrl = "http://127.0.0.1:8080",
    [string]$WebOrigin = "http://127.0.0.1:5173"
)

$ErrorActionPreference = "Stop"
$alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

function New-Ulid {
    $output = New-Object char[] 26
    $remaining = [uint64][DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
    for ($index = 9; $index -ge 0; $index--) {
        $output[$index] = $alphabet[[int]($remaining % 32)]
        $remaining = [math]::Floor($remaining / 32)
    }

    $bytes = New-Object byte[] 10
    [Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    $buffer = [System.Numerics.BigInteger]::Zero
    foreach ($byte in $bytes) {
        $buffer = ($buffer -shl 8) -bor $byte
    }
    for ($index = 25; $index -ge 10; $index--) {
        $output[$index] = $alphabet[[int]($buffer % 32)]
        $buffer = [System.Numerics.BigInteger]::Divide($buffer, 32)
    }
    return -join $output
}

function Invoke-MysteryVerseApi {
    param(
        [Parameter(Mandatory = $true)]
        [ValidateSet("GET", "POST")]
        [string]$Method,
        [Parameter(Mandatory = $true)]
        [string]$Path,
        [Parameter(Mandatory = $true)]
        [Microsoft.PowerShell.Commands.WebRequestSession]$Session,
        [string]$CSRFToken = "",
        [object]$Body = $null
    )

    $headers = @{
        Accept = "application/json"
        Origin = $WebOrigin
    }
    if ($Method -ne "GET") {
        $headers["Idempotency-Key"] = New-Ulid
        if ($CSRFToken) {
            $headers["X-CSRF-Token"] = $CSRFToken
        }
    }

    $request = @{
        Uri = "$ApiBaseUrl$Path"
        Method = $Method
        Headers = $headers
        WebSession = $Session
        TimeoutSec = 15
    }
    if ($null -ne $Body) {
        $request["ContentType"] = "application/json"
        $request["Body"] = ($Body | ConvertTo-Json -Depth 12 -Compress)
    }
    return Invoke-RestMethod @request
}

function Register-Player {
    param([string]$Nickname)

    $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $email = "playable-" + (New-Ulid).ToLowerInvariant() + "@example.com"
    $response = Invoke-MysteryVerseApi `
        -Method POST `
        -Path "/api/v1/auth/register" `
        -Session $session `
        -Body @{
            provider = "email"
            identifier = $email
            password = "correct-password"
            nickname = $Nickname
            terms_version = "2026-11"
            privacy_version = "2026-11"
        }
    return [pscustomobject]@{
        Session = $session
        CSRF = [string]$response.data.csrf_token
        UserID = [string]$response.data.user.id
    }
}

$hostPlayer = Register-Player -Nickname "SmokeHost"
$secondPlayer = Register-Player -Nickname "SmokePlayer"

$catalog = Invoke-MysteryVerseApi `
    -Method GET `
    -Path "/api/v1/scripts?game_type=script_murder&limit=20" `
    -Session $hostPlayer.Session
$demo = @($catalog.data.items) | Where-Object { $_.script_id -eq "01M8GQGJ9N7M5FJ5KDQEMEPBE8" } | Select-Object -First 1
if ($null -eq $demo) {
    throw "Demo script is missing from the public catalog."
}

$created = Invoke-MysteryVerseApi `
    -Method POST `
    -Path "/api/v1/rooms" `
    -Session $hostPlayer.Session `
    -CSRFToken $hostPlayer.CSRF `
    -Body @{
        script_version_id = $demo.script_version_id
        game_type = "script_murder"
        title = "Playable Smoke Room"
        visibility = "public"
        capacity = @{ min = 2; max = 2 }
        mode_config = @{}
        privacy_confirmed = $true
    }
$roomID = [string]$created.data.room.id

$joined = Invoke-MysteryVerseApi `
    -Method POST `
    -Path "/api/v1/rooms/$roomID/join" `
    -Session $secondPlayer.Session `
    -CSRFToken $secondPlayer.CSRF `
    -Body @{}

$hostReady = Invoke-MysteryVerseApi `
    -Method POST `
    -Path "/api/v1/rooms/$roomID/ready" `
    -Session $hostPlayer.Session `
    -CSRFToken $hostPlayer.CSRF `
    -Body @{
        ready = $true
        expected_room_event_seq = [uint64]$joined.data.room_event_seq
    }

$playerReady = Invoke-MysteryVerseApi `
    -Method POST `
    -Path "/api/v1/rooms/$roomID/ready" `
    -Session $secondPlayer.Session `
    -CSRFToken $secondPlayer.CSRF `
    -Body @{
        ready = $true
        expected_room_event_seq = [uint64]$hostReady.data.room_event_seq
    }
if (-not $playerReady.data.can_start) {
    throw "Demo room did not become startable."
}

$started = Invoke-MysteryVerseApi `
    -Method POST `
    -Path "/api/v1/rooms/$roomID/start" `
    -Session $hostPlayer.Session `
    -CSRFToken $hostPlayer.CSRF `
    -Body @{
        expected_room_event_seq = [uint64]$playerReady.data.room_event_seq
        content_version_id = $demo.script_version_id
        rules_ack = $true
    }

$projection = Invoke-MysteryVerseApi `
    -Method GET `
    -Path "/api/v1/games/$($started.data.game_id)/projection" `
    -Session $hostPlayer.Session

[pscustomobject]@{
    status = "playable-smoke-passed"
    script_id = $demo.script_id
    script_version_id = $demo.script_version_id
    room_id = $roomID
    game_id = $started.data.game_id
    phase_key = $projection.data.phase.key
    players = @($projection.data.players).Count
} | ConvertTo-Json -Depth 4
