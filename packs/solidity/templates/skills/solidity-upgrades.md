---
name: solidity-upgrades
description: Write and review upgradeable Solidity contracts (UUPS, transparent, and beacon proxies with OpenZeppelin) - initializers, storage layout, ERC-7201 namespaces, upgrade authorization, and safe upgrade steps. Use when changing an upgradeable contract or its storage, or planning an upgrade.
---

# Upgradeable contracts

The proxy keeps the storage; the implementation only brings code. A storage mistake corrupts every balance at once, so treat layout changes as the riskiest edit in the project.

## Rules

1. **No constructors for state.** Use `initialize(...) external initializer` and call every parent's `__X_init`. Later versions use `reinitializer(n)`.
2. **Disable the implementation's initializers:**
   ```solidity
   /// @custom:oz-upgrades-unsafe-allow constructor
   constructor() { _disableInitializers(); }
   ```
3. **Storage layout is append-only:** never reorder, remove, rename-with-retype, or insert variables, and never change inheritance order. Prefer ERC-7201 namespaced storage (`@custom:storage-location erc7201:project.main`) for new contracts; keep `__gap` arrays where the project uses them, shrinking them by what you add.
4. **UUPS:** `_authorizeUpgrade` is restricted (`onlyOwner`/`onlyRole(UPGRADER_ROLE)`) and kept in every new version, or the contract can never be upgraded again.
5. **No `selfdestruct` and no `delegatecall`** to arbitrary addresses in implementations; `immutable` values live in the code, not the proxy.
6. Use the `-upgradeable` OpenZeppelin packages (or v5 `Initializable` patterns) consistently; never mix in non-upgradeable parents that have constructors.

## Upgrading

- Validate with OpenZeppelin's tooling{{if has "framework" "foundry"}} (`openzeppelin-foundry-upgrades`: `Upgrades.validateUpgrade("VaultV2.sol", opts)` with `@custom:oz-upgrades-from VaultV1`){{else}} (`upgrades.validateUpgrade(proxy, VaultV2)` in `@openzeppelin/hardhat-upgrades`){{end}}; it compares storage layouts.
- Test the upgrade itself: deploy V1, write state, upgrade to V2 on a fork, and assert the old state reads back unchanged.
- Upgrades go through a timelock or multisig, never a single hot key.
