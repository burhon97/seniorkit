---
name: solidity-deploy
description: Deploy and verify Solidity contracts safely{{if has "framework" "foundry"}} with Foundry scripts{{else}} with Hardhat (Ignition or scripts){{end}} - keystores instead of plain private keys, dry runs on forks, verification, deterministic addresses, and handing ownership to a multisig. Use when writing or changing a deploy script or deploying.
---

# Deploying contracts

## Keys

- Never put a private key or mnemonic in code, config, a committed `.env`, or a command line (shell history).
{{- if has "framework" "foundry"}}
- Import the key once into an encrypted keystore: `cast wallet import deployer --interactive`, then `forge script ... --account deployer --sender <address>`; or use `--ledger`.
{{- else}}
- Use Hardhat configuration variables (`npx hardhat vars set DEPLOYER_KEY`) or a hardware wallet plugin, and keep `.env` out of git.
{{- end}}
- Deployer keys hold only gas money; ownership goes to a multisig (Safe) right after deployment.

## Steps
{{if has "framework" "foundry"}}
1. Script in `script/Deploy.s.sol` (`contract Deploy is Script`, `vm.startBroadcast()`), with constructor arguments from `vm.env*` or a config file per chain.
2. Dry run on a fork: `forge script script/Deploy.s.sol --fork-url $RPC_URL`.
3. Broadcast and verify: `forge script ... --rpc-url $RPC_URL --account deployer --broadcast --verify`.
4. Commit `broadcast/<chain>/run-latest.json` (without `cache/`) so addresses and transactions are recorded.
{{- else}}
1. Describe the deployment with Hardhat Ignition (`ignition/modules/`), or a script, with parameters per network.
2. Dry run against a forked network or a testnet first.
3. Deploy and verify: `npx hardhat ignition deploy ignition/modules/Vault.ts --network <name> --verify`.
4. Commit the deployment records (`ignition/deployments/`) so addresses are recorded.
{{- end}}
5. After deployment: verify the source on the explorer, check every constructor/initializer value on-chain, transfer ownership and roles to the multisig, and renounce the deployer's roles.

## Rules

- Same compiler version and optimizer settings as the audited build; record them.
- Use `CREATE2` (deterministic addresses) only with a salt the attacker cannot front-run.
- Proxies: deploy and initialize in the same transaction, or anyone can call `initialize` first.
