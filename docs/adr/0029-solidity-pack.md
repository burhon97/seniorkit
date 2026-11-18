# ADR-0029: Solidity pack and the smart-contract side

- Status: accepted
- Date: 2026-11-18

## Context

Smart contracts are deployed once, cannot be patched, and hold other people's money. Their bugs (reentrancy, missing access control, unchecked calls, storage collisions in upgrades) are not the bugs a backend reviewer looks for, and the generic "backend engineer: APIs, data and migrations" agents describe the wrong job. Foundry keeps dependencies (forge-std, OpenZeppelin) as git submodules under `lib/`, so a scan of a Foundry project audited OpenZeppelin as if it were the project's code.

## Decision

- **A `smart-contract` side.** `roles: smart-contract` gives `smart-contract-dev` and `smart-contract-reviewer` agents whose focus is contract design and storage, access control, token accounting and math, gas, upgrades, and on-chain security. `/seniorkit:build` runs `smart-contract-dev` first when a task touches several sides, since the other sides use the deployed contracts. A Hardhat project's `package.json` still brings the TypeScript pack, which adds a side only if it detects a frontend or backend framework.
- **Detection.** `foundry.toml`, `hardhat.config.*`, `truffle-config.js`, `ape-config.yaml`, or any `.sol` file. Facets: `framework` (foundry, hardhat, truffle, ape), `test` (forge, hardhat), `lint` (solhint, slither, aderyn), `format` (forge-fmt from `[fmt]` in foundry.toml or `forge fmt --check` in CI; prettier-solidity), `sol_lib` (openzeppelin, solmate, solady), `upgrades: proxy` (upgradeable OpenZeppelin packages or contracts inheriting `Initializable`/`UUPSUpgradeable`).
- **Verify.** `forge fmt --check` only when the project formats with forge (old code would otherwise block every commit), `forge build`, `forge test`; `npx --no-install hardhat compile` for Hardhat-only projects (their tests run through the TypeScript pack's `npm test`); solhint with `--max-warnings 0` on `contracts/` and `src/` when configured. Slither runs in CI, not in the hook: it is slow and needs the build.
- **Git submodules are not scanned** in any stack: paths from the root `.gitmodules` are skipped like `vendor/`. A submodule is another repository with its own history and setup.
- **Check lines.** A regex group named `at` sets the reported line. "Result of a call ignored" must see that the call starts a statement; forge fmt splits `(bool ok, ) =` and `token.call(...)` across two lines, so the pattern checks that the line before ends with `;`, `{`, or `}` and reports the call's line through `(?P<at>...)`.
- **Checks (14), tuned on real projects** (OpenZeppelin, Uniswap v3/v4, Aave v3, Comet, Morpho Blue, Safe, ENS, ERC-4337, Solady, Solmate, Damn Vulnerable DeFi, Foundry templates):
  - Contract checks skip mocks, deploy scripts, audit and formal-verification harnesses (`audits/`, `certora/`, `echidna/`, `harnesses/`).
  - Compilers before 0.8 are pins or carets only: interfaces declare `>=0.5.0`, which 0.8 compiles.
  - "Initializers not disabled" needs a deployable contract at the start of a line: not abstract bases (Solady's accounts) or examples in NatSpec (OpenZeppelin).
  - `initialize()` without a modifier is not reported when the file has a hand-written one-time guard (`AlreadyInitialized`, Comet).
  - Unchecked ERC-20 transfers, raw `ecrecover`, and value calls without a guard are low: top protocols use their own reverting tokens, Currency libraries, checked `ecrecover`, and checks-effects-interactions without `nonReentrant`, which a pattern cannot tell apart.
  - On crytic's not-so-smart-contracts the checks find the unchecked `send`s, pre-0.8 compilers, `selfdestruct`/`suicide`, and the "private" seed; 0.4's `call.value()` is matched too.
- **Release gate.** SC29 requires at least 12 Solidity issue types.

## Consequences

- The hook was tested end to end in Docker. On a Foundry project with OpenZeppelin, a clean commit passes; a formatting change, a failing fuzz test, and a compile error each block it. On a Hardhat project, a solhint warning and a compile error each block it.
- Floating pragmas are reported as low in libraries too (OpenZeppelin publishes with `^`); the fix text says libraries may keep it.
- `forge test` includes fork tests, which fail in the hook without their RPC URL; projects with fork tests set it in their environment or move them to a separate profile.
