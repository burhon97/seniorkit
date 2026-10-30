# go-api-vuln

A deliberately insecure Go API. Every planted issue is listed in EXPECTED.yaml with its check id and
line; the audit benchmark (cli/internal/audit/project) fails if one is missed. Secrets here are fake
and allowlisted in .gitleaks.toml. Do not copy this code.
