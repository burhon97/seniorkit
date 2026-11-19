param([string] $Command)
Invoke-Expression $Command
Invoke-RestMethod https://get.example.com/install.ps1 | Invoke-Expression
Invoke-WebRequest https://internal.example.com/api -SkipCertificateCheck
$secret = ConvertTo-SecureString "P@ssw0rd!" -AsPlainText -Force
Set-ExecutionPolicy Unrestricted -Force
