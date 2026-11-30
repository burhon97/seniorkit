# SeniorKit private beta

Thanks for testing. SeniorKit sets up Claude Code and OpenAI Codex so they write safer, more senior code in your project: rules for your stack, a team of agents, and hooks that block leaked secrets and failing checks.

This is an unreleased build. Please don't share or post it.

**Time:** about 30 minutes for steps 1 to 4. **Needs:** git, and Claude Code or Codex.

**Nothing is sent anywhere.** SeniorKit has no telemetry (see `privacy.md`). Skip `login` and `audit --upload`: there is no public server yet. Your AI tool still sends what it normally sends to its own provider.

## 1. Install (3 minutes)

Use the zip for your computer: `darwin-arm64` is a Mac with Apple silicon, `darwin-amd64` an Intel Mac. Unzip it, then in a terminal, inside the unzipped folder:

**macOS or Linux**

```sh
mkdir -p ~/seniorkit-beta && cp -R . ~/seniorkit-beta/
xattr -dr com.apple.quarantine ~/seniorkit-beta 2>/dev/null
export PATH="$HOME/seniorkit-beta/bin:$PATH"
seniorkit version
```

The `xattr` line is for macOS only: the build is not notarized by Apple. Also add the `export PATH` line to `~/.zshrc` (or `~/.bashrc`), so new terminals find SeniorKit.

**Windows (PowerShell)**: less tested, so your reports help most here.

```powershell
New-Item -ItemType Directory -Force "$HOME\seniorkit-beta" | Out-Null
Copy-Item -Recurse -Force .\* "$HOME\seniorkit-beta"
[Environment]::SetEnvironmentVariable("Path", "$HOME\seniorkit-beta\bin;" + [Environment]::GetEnvironmentVariable("Path", "User"), "User")
$env:Path = "$HOME\seniorkit-beta\bin;$env:Path"
seniorkit version
```

## 2. Connect your AI tool (2 minutes)

Keep `seniorkit-beta` where it is: Claude Code reads the plugin from it.

**Claude Code**, in a terminal:

```sh
claude plugin marketplace add "$HOME/seniorkit-beta"
claude plugin install seniorkit@seniorkit
```

**Codex**, in a terminal:

```sh
seniorkit setup --agent codex
```

Restart the AI tool if it was open. Ignore any message that mentions `brew`, `go install`, or `/plugin marketplace add burhon97/senior-kit`: those work only after the release.

## 3. Try it on a copy of a real project (15 minutes)

Use a **copy**, so you can delete it afterwards. A real project teaches us more than a demo.

```sh
git clone /path/to/your-project "$HOME/sk-test"
cd "$HOME/sk-test"
```

A clone leaves out ignored files such as `.env`. Install the project's dependencies as usual, then start your AI tool there.

| Do this | Claude Code | Codex |
|---|---|---|
| Set the project up | `/seniorkit:init` | `$seniorkit-init` |
| Score it and fix a finding or two | `/seniorkit:audit` | `$seniorkit-audit` |

In Codex, also type `/hooks` and approve SeniorKit's hooks.

While you do it, notice: Was the stack detected correctly? Are the rules in `CLAUDE.md` or `AGENTS.md` right for your project? Are the audit findings real? Was anything slow, confusing, or too long?

## 4. Try the hooks (5 minutes)

1. If your project has tests: ask the AI to break one and commit. The commit should be blocked.
2. Ask the AI to add a made-up Stripe key (`sk_live_` and 24 random letters and digits) to a source file. The write should be blocked. Never use a real key.
3. Do a small piece of normal work. Did SeniorKit get in your way?

## 5. If you have more time

- `/seniorkit:plan`, then `/seniorkit:build`: plan a feature and let the agent team build one task.
- `/seniorkit:business`, then `/seniorkit:analyse`: record the business rules and look for gaps.
- `/seniorkit:init` in an empty folder: start a new project from an idea.

In Codex, use `$seniorkit-plan` and so on. `build` and `run` use more of your AI plan than normal chat. Skip `deploy` unless you want something really put online.

## 6. Send feedback

Fill in `FEEDBACK.md` and send it to the person who gave you this build. Half-finished notes are welcome, and "I gave up at step 2" is one of the most useful things you can tell us.

## Update or remove

**New build:** remove the old one first (below), then repeat steps 1 and 2. Reinstalling is needed because every beta build has the same plugin version.

**Remove:**

```sh
claude plugin uninstall seniorkit@seniorkit
claude plugin marketplace remove seniorkit
rm -rf "$HOME/seniorkit-beta"
```

In PowerShell, use `Remove-Item -Recurse "$HOME\seniorkit-beta"` for the last line.

Then take the `PATH` line out of your shell file and delete your test copy. For Codex, delete the `seniorkit-*` folders in `~/.agents/skills`.
