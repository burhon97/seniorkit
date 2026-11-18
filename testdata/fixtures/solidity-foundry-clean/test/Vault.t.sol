// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Test} from "forge-std/Test.sol";
import {Vault} from "../src/Vault.sol";
import {MockERC20} from "./mocks/MockERC20.sol";

contract VaultTest is Test {
    Vault internal vault;
    MockERC20 internal token;
    address internal alice = makeAddr("alice");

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

    function test_Deposit_RevertsOnZero() public {
        vm.prank(alice);
        vm.expectRevert(Vault.ZeroAmount.selector);
        vault.deposit(0);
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
