---
name: solidity-testing
description: Test Solidity contracts with {{if has "framework" "foundry"}}Foundry - unit tests, fuzz and invariant tests, cheatcodes, and mainnet fork tests{{else}}Hardhat - fixtures, custom-error and event assertions, time travel, and mainnet fork tests{{end}}. Use when adding or changing a contract, reproducing a bug, or reviewing tests.
---

# Testing contracts

Every behavior change gets tests for the success path, each revert, each event, and the access control. Contracts that hold value get fuzz and invariant tests too.
{{- if has "framework" "foundry"}}

## Foundry

```solidity
contract VaultTest is Test {
    Vault vault;
    MockERC20 token;
    address alice = makeAddr("alice");

    function setUp() public {
        token = new MockERC20();
        vault = new Vault(token, address(this));
        token.mint(alice, 100e18);
        vm.prank(alice);
        token.approve(address(vault), type(uint256).max);
    }

    function test_Withdraw_RevertsAboveBalance() public {
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Vault.InsufficientBalance.selector, 1, 0));
        vault.withdraw(1);
    }

    function testFuzz_DepositThenWithdraw(uint256 amount) public {
        amount = bound(amount, 1, 100e18);
        vm.startPrank(alice);
        vault.deposit(amount);
        vm.expectEmit(address(vault));
        emit Vault.Withdrawn(alice, amount);
        vault.withdraw(amount);
        vm.stopPrank();
        assertEq(token.balanceOf(alice), 100e18);
    }
}
```

- Names: `test_Function_Condition`, `testFuzz_...`, `invariant_...`; one behavior per test.
- Cheatcodes: `vm.prank`/`startPrank`, `vm.expectRevert(selector)`, `vm.expectEmit`, `vm.warp`/`vm.roll` for time, `deal` for balances, `bound` (not `vm.assume`) to shape fuzz inputs.
- **Invariant tests** for accounting: a handler contract that calls the system in random orders, and `invariant_` functions such as "sum of balances == token balance".
- **Fork tests** (`vm.createSelectFork(vm.envString("RPC_URL"))`) for integrations with deployed protocols; pin the block number.
- Run `forge test -vvv` to see traces of a failure, `forge coverage` for gaps, `forge snapshot` for gas changes.
{{- else}}

## Hardhat

- Deploy in a fixture and reuse it with `loadFixture(deployVaultFixture)`.
- Reverts: `await expect(vault.withdraw(1)).to.be.revertedWithCustomError(vault, "InsufficientBalance").withArgs(1, 0);`
- Events: `await expect(tx).to.emit(vault, "Withdrawn").withArgs(alice.address, amount);`
- Balances: `changeTokenBalances(token, [alice, vault], [amount, -amount])`.
- Time: `time.increase(3600)`, `mine()` from `@nomicfoundation/hardhat-network-helpers`.
- Fork tests with `forking: { url, blockNumber }` pinned; `impersonateAccount` for whales.
- `npx hardhat coverage` for gaps; `REPORT_GAS=true npx hardhat test` for gas.
{{- end}}

## Rules

- Never weaken a test to make it pass; a failing invariant is a bug until proven otherwise.
- Test with the attacker's view: a second user, a malicious token or receiver contract, and extreme values (0, 1, max).
- Mocks live in `test/` or `mocks/`, never in deployable sources.
