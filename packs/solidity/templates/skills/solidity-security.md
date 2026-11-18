---
name: solidity-security
description: Review Solidity contracts for exploitable bugs - reentrancy, access control, unchecked calls and ERC-20 returns, oracle and price manipulation, signature replay, randomness, front-running, rounding, denial of service, and upgrade risks. Use when reviewing a contract change, before a deployment, or when asked for a security review.
---

# Solidity security review

Think like an attacker with a flash loan, a contract of their own, and the ability to order transactions. For each finding give: the function, the attack in steps, the funds at risk, and the fix.

## Checklist

**Reentrancy**
- Any external call (`call`, token `transfer`, ERC-721/1155 `safeTransfer` callbacks, ERC-777 hooks) before state is updated?
- Read-only reentrancy: a view function used by others while state is mid-update?
- Cross-function: two functions sharing state, only one guarded?

**Access control**
- Every state-changing external function: who can call it, and should they? Missing `onlyOwner`/`onlyRole` is the most common critical bug.
- `initialize()` protected by `initializer`, and the implementation's initializers disabled?
- `tx.origin` used for auth? `delegatecall` to a caller-supplied address?

**Calls and tokens**
- Every `call`/`send` result checked; ERC-20s through `SafeERC20` (USDT returns nothing).
- Fee-on-transfer and rebasing tokens: does accounting use the amount actually received (balance before/after)?
- `approve` race and infinite approvals; `permit` front-running handled with try/catch.

**Prices, math, and value**
- Spot prices from a DEX pool (manipulable with a flash loan)? Use Chainlink with staleness (`updatedAt`) and sequencer checks, or a TWAP.
- Rounding direction favors the protocol (round down what users get, up what they owe); first-depositor share inflation in vaults (ERC-4626: virtual shares/offset).
- Division before multiplication; precision loss on small amounts; decimals of each token.

**Signatures**
- EIP-712 with chain ID, contract address, nonce, and deadline; `ECDSA.recover`, not raw `ecrecover`; nonce consumed before use.

**Ordering and liveness**
- Front-running and sandwiching: slippage limits (`minAmountOut`) and deadlines on swaps and mints.
- Randomness from block values; commit-reveal or VRF instead.
- Unbounded loops, pushes to arrays users can grow, or a single failing transfer blocking everyone (use pull payments).

**Upgrades** (proxies)
- Storage layout preserved (append only, or ERC-7201 namespaces); `_authorizeUpgrade` restricted; no `selfdestruct` or `delegatecall` in the implementation.

## Tooling

- {{if has "lint" "slither"}}Run `slither .`{{else}}Run Slither (`slither .`){{end}}{{if has "lint" "aderyn"}} and `aderyn`{{end}}, triage every high and medium finding, and say why each ignored one is safe.
- Write a failing test (fork test if needed) that reproduces each real finding before fixing it.
- Severity: **critical** = funds stolen or locked by anyone; **high** = by a privileged or rare condition; **medium** = loss of yield, griefing, or broken invariants.
