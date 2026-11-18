// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {Script} from "forge-std/Script.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {Vault} from "../src/Vault.sol";

/// Run with an encrypted keystore: forge script script/Deploy.s.sol --account deployer --broadcast
contract Deploy is Script {
    function run() external returns (Vault vault) {
        IERC20 token = IERC20(vm.envAddress("TOKEN"));
        address owner = vm.envAddress("OWNER_MULTISIG");
        vm.startBroadcast();
        vault = new Vault(token, owner);
        vm.stopBroadcast();
    }
}
