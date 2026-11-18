// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

interface IERC20 { function transfer(address to, uint256 amount) external returns (bool); }

contract Bank {
    address public owner;
    string private adminPassword = "hunter2";
    mapping(address => uint256) public balances;

    function withdraw(uint256 amount) external {
        require(balances[msg.sender] >= amount);
        (bool ok, ) = msg.sender.call{value: amount}("");
        require(ok);
        balances[msg.sender] -= amount;
    }

    function sweep(IERC20 token, address to, uint256 amount) external {
        require(tx.origin == owner, "not owner");
        token.transfer(to, amount);
        payable(to).send(amount);
    }

    function claim(bytes32 hash, uint8 v, bytes32 r, bytes32 s) external view returns (address) {
        return ecrecover(hash, v, r, s);
    }

    function close() external {
        selfdestruct(payable(owner));
    }
}
