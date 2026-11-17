---
name: csharp-security
description: Secure this .NET code against injection, broken authentication and authorization, unsafe deserialization, XXE, weak crypto, disabled TLS checks, path traversal, leaked secrets and exception details, and vulnerable packages. Use when writing or reviewing code that handles input, auth, files, processes, HTTP, crypto, or configuration.
---

# Security

Every value from a request, a file, a message, or the environment is attacker-controlled until validated.

## Rules

1. **SQL:** {{if has "orm" "efcore"}}EF Core LINQ, or `FromSql($"... {value}")` and `SqlQuery`, which parameterize; never `FromSqlRaw` or `ExecuteSqlRaw` with input{{else if has "orm" "dapper"}}Dapper with `@name` placeholders and a parameter object; never interpolate into the SQL string{{else}}`SqlParameter` (or the provider's parameters); never build command text from input{{end}}. Dynamic sort columns come from an allowlist.
2. **Commands:** never `cmd /c`, `sh -c`, or PowerShell with input. `ProcessStartInfo` with a fixed `FileName`, `ArgumentList.Add(...)` per argument, `UseShellExecute = false`, and arguments checked against an allowlist.
3. **Deserialization:** `System.Text.Json` with concrete types; polymorphism only through `[JsonDerivedType]`. Never `BinaryFormatter`, `NetDataContractSerializer`, or Json.NET `TypeNameHandling` other than `None`. XML: keep `DtdProcessing.Prohibit` and `XmlResolver = null`.
4. **Authentication:**{{if has "auth" "jwt"}} JWT bearer with `ValidIssuer`, `ValidAudience`, and the signing key from configuration; never set a `Validate*` flag to false or replace `SignatureValidator`; short lifetimes and refresh tokens stored hashed.{{end}}{{if has "auth" "identity"}} ASP.NET Core Identity with lockout on, strong password options, and `PasswordHasher` for every password.{{end}} Passwords hashed with Identity's `PasswordHasher<T>` or `Rfc2898DeriveBytes.Pbkdf2` (SHA-256, 600,000 iterations), never a plain hash.
5. **Authorization:** deny by default (a fallback policy, or `RequireAuthorization()` on every group); named policies for roles and claims; resource ownership checked in the service for every read and write by id. 404 for other users' resources when existence is private.
6. **Web:** exception details only in Development; `UseHsts` and `UseHttpsRedirection` (or TLS at the proxy with forwarded headers configured); CORS with `WithOrigins` from configuration, never `AllowAnyOrigin`; antiforgery for cookie-authenticated forms; cookies `HttpOnly`, `Secure`, `SameSite=Lax` or `Strict`; Razor encodes output, so no `Html.Raw` or `MarkupString` on user content. Redirect only with `LocalRedirect` or after `Url.IsLocalUrl`.
7. **Files and paths:** `Path.GetFullPath(Path.Combine(baseDir, name))` must start with the full base directory; uploads stored under a generated name with a checked extension and size limit, never `IFormFile.FileName`; never serve user files from `wwwroot`.
8. **Crypto:** `RandomNumberGenerator` for tokens, keys, and codes (never `Random`); `AesGcm` with a fresh nonce for encryption; `SHA256`/`HMACSHA256` for integrity; `CryptographicOperations.FixedTimeEquals` to compare MACs and tokens. Never MD5, SHA-1, DES, TripleDES, or ECB for security. Use the Data Protection API for app-level secrets such as cookies and tokens.
9. **TLS:** never a certificate validation callback that returns `true` or `DangerousAcceptAnyServerCertificateValidator`; for a private CA, validate the chain against that CA. Timeouts on every `HttpClient`.
10. **Secrets:** never in code or `appsettings*.json`; `dotnet user-secrets` locally and environment variables or a vault (Key Vault, AWS Secrets Manager) in production. Connection strings with passwords come from the environment.
11. **Data exposure:** response DTOs list exactly the fields to return (no entities); EF Core `EnableSensitiveDataLogging` only in Development; never log tokens, passwords, or personal data.
12. **Limits:** request body size limits, rate limiting (`AddRateLimiter`) on login and expensive endpoints, pagination caps, and `Regex` with a timeout (or `RegexOptions.NonBacktracking`) on input.

## Dependencies

Keep NuGet audit on (`<NuGetAudit>true</NuGetAudit>`, `<NuGetAuditMode>all</NuGetAuditMode>`) and treat `NU1903`/`NU1904` as errors; run `dotnet list package --vulnerable --include-transitive` in CI and upgrade before adding workarounds.

## Review

For each input: where is it validated, who is allowed to send it, and what happens with an empty, huge, or hostile value? Run the analyzers (security rules `CA2100`, `CA3001`-`CA3012`, `CA5350`-`CA5405`) and treat each warning as a bug until shown otherwise; justify any suppression next to it.
