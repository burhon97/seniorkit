---
name: shell-powershell
description: Write and review safe, robust PowerShell scripts and modules - strict mode, typed parameters, error handling, splatting instead of Invoke-Expression, secrets, and PSScriptAnalyzer and Pester. Use when adding or changing a .ps1 or .psm1 script, module, or build and deploy step, or reviewing one.
---

# PowerShell

Find the closest existing script or module and mirror its structure, logging, and naming. Target PowerShell 7 (`pwsh`) unless the project still supports Windows PowerShell 5.1.

## Start every script like this

```powershell
[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory)] [ValidateSet('staging', 'production')] [string] $Environment,
    [ValidateRange(1, 10)] [int] $Retries = 3
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
```

## Rules

1. **Typed, validated parameters** (`[ValidateNotNullOrEmpty()]`, `[ValidateSet()]`, `[ValidatePattern()]`), never reading `$args`.
2. **No Invoke-Expression.** Call commands directly with splatting (`$params = @{ Path = $p; Force = $true }; Remove-Item @params`) or the call operator (`& $exe @args`).
3. **Errors stop the script:** `$ErrorActionPreference = 'Stop'` and `try`/`catch` around steps that may fail, with a clear message; check `$LASTEXITCODE` after native commands.
4. **Destructive actions** support `-WhatIf`/`-Confirm` through `SupportsShouldProcess` and `$PSCmdlet.ShouldProcess(...)`.
5. **Secrets:** `Get-Credential`, `Read-Host -AsSecureString`, or the SecretManagement module; never plain-text passwords in scripts or `ConvertTo-SecureString -AsPlainText` of a literal.
6. **Downloads:** HTTPS with certificate validation on; verify a pinned hash (`Get-FileHash`) before running anything downloaded; never `iex (irm ...)`.
7. **Execution policy:** never weaken it machine-wide from a script; sign scripts, or use `-Scope Process` for one session.
8. **Output:** return objects, not formatted text; write diagnostics with `Write-Verbose`/`Write-Warning`/`Write-Error`, never `Write-Host` for data.
9. **Modules:** approved verbs (`Get-Verb`), `Export-ModuleMember` or a manifest listing the public functions, and comment-based help (`.SYNOPSIS`, `.EXAMPLE`).

## Check

```powershell
Invoke-ScriptAnalyzer -Path . -Recurse{{if has "lint" "psscriptanalyzer"}} -Settings PSScriptAnalyzerSettings.psd1{{end}}
{{- if has "test" "pester"}}
Invoke-Pester -CI
{{- end}}
```

Fix every PSScriptAnalyzer error and warning, or suppress one with `[Diagnostics.CodeAnalysis.SuppressMessageAttribute()]` and a justification. {{if has "test" "pester"}}Add Pester tests (`Describe`/`It`, `Mock` for external commands) for every behavior change.{{else}}Test non-trivial scripts with Pester, mocking external commands.{{end}}
