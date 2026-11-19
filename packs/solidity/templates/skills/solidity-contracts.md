---
name: solidity-contracts
description: Design and write Solidity contracts{{if has "framework" "foundry"}} with Foundry{{else if has "framework" "hardhat"}} with Hardhat{{end}} - layout, access control, checks-effects-interactions, custom errors and events, gas-aware storage, and audited libraries. Use when adding or changing a contract, interface, or library, or reviewing one.
---

# Solidity contracts

A deployed contract cannot be patched, and it holds other people's money. Mirror the closest existing contract (naming, layout, error style, libraries) and keep changes small enough to review line by line.

## Layout

```solidity
// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Ownable2Step, Ownable} from "@openzeppelin/contracts/access/Ownable2Step.sol";
import {SafeERC20, IERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";
import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";

/// @title Vault
/// @notice Holds deposits of one token per user.
contract Vault is Ownable2Step, ReentrancyGuard {
    using SafeERC20 for IERC20;

    error ZeroAmount();
    error InsufficientBalance(uint256 requested, uint256 available);

    event Deposited(address indexed user, uint256 amount);
    event Withdrawn(address indexed user, uint256 amount);

    IERC20 public immutable token;
    mapping(address user => uint256) public balanceOf;

    constructor(IERC20 token_, address owner_) Ownable(owner_) {
        token = token_;
    }

    function withdraw(uint256 amount) external nonReentrant {
        uint256 balance = balanceOf[msg.sender];
        if (amount == 0) revert ZeroAmount();                                    // checks
        if (amount > balance) revert InsufficientBalance(amount, balance);
        balanceOf[msg.sender] = balance - amount;                                // effects
        emit Withdrawn(msg.sender, amount);
        token.safeTransfer(msg.sender, amount);                                  // interactions
    }
}
```

Order inside a contract: errors, events, constants and immutables, storage, constructor, external, public, internal, private functions.

## Rules

1. **Checks, effects, interactions**, in that order, in every function; `nonReentrant` on anything that sends value or calls an untrusted contract.
2. **Access control on every state-changing external function** (`onlyOwner`, `onlyRole(ROLE)`), or a comment saying why it is open. Two-step ownership transfer.
3. **Audited building blocks:** {{if has "sol_lib" "solady"}}Solady or {{end}}OpenZeppelin for ERC-20/721/1155, `SafeERC20`, `ECDSA`, `ReentrancyGuard`, `Pausable`. Never hand-roll them.
4. **Custom errors** with useful arguments instead of revert strings; **events** for every state change, with `indexed` on the fields people filter by.
5. **Pinned compiler** (`pragma solidity 0.8.28;`) in deployable contracts; `^0.8.x` only in libraries.
6. **Integers:** 0.8 checks overflow; use `unchecked` only with a comment proving it cannot overflow. Multiply before dividing; use `Math.mulDiv` for `a * b / c`.
7. **Gas, after safety:** `immutable`/`constant`, pack small storage fields together, cache storage reads in memory, `calldata` for external array arguments, no unbounded loops over user-growable arrays.
8. **External input:** validate addresses (`!= address(0)`), amounts, array lengths, and deadlines at the boundary.
9. **NatSpec** (`@notice`, `@param`, `@return`) on every external and public function.

## Before you finish

- [ ] {{if has "framework" "foundry"}}`forge build` and `forge test`{{else}}`npx hardhat compile` and `npx hardhat test`{{end}} pass; new code has tests for success and every revert.
- [ ] No new external call before a state update; value-sending functions are `nonReentrant`.
- [ ] Every new external function has access control or a reason it is open.
- [ ] Events emitted for every state change.
