// SPDX-License-Identifier: MIT
pragma solidity 0.7.6;

contract Lottery {
    function winner(uint256 players) external view returns (uint256) {
        return uint256(keccak256(abi.encodePacked(block.timestamp, msg.sender))) % players;
    }
}
