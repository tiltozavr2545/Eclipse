#Requires -Version 5.1

[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidatePattern('\A(?:(?:0|[1-9][0-9]?|1[0-9]{2}|2[0-4][0-9]|25[0-5])\.){3}(?:0|[1-9][0-9]?|1[0-9]{2}|2[0-4][0-9]|25[0-5])\z')]
    [string]$PeerAddress,
    [ValidateRange(1, 65535)]
    [int]$SunshinePort = 47984
)
try {
    $result = Test-NetConnection -ComputerName $PeerAddress -Port $SunshinePort `
        -InformationLevel Detailed -WarningAction SilentlyContinue -ErrorAction Stop
} catch {
    Write-Error "Ошибка проверки TCP: $($_.Exception.Message)" -ErrorAction Continue
    exit 1
}
if ($result.TcpTestSucceeded) {
    Write-Output "TCP-тест успешен | Источник: $($result.SourceAddress) | Интерфейс: $($result.InterfaceAlias)"
    exit 0
} else {
    Write-Output "TCP-тест не удался | Источник: $($result.SourceAddress) | Интерфейс: $($result.InterfaceAlias)"
    exit 1
}
