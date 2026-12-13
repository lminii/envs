# envs

`envs` syncs development secrets across your devices through a private git repository.
It encrypts every value and injects the values into a child process at run time.
There is no server, no account, and no plaintext `.env` file on disk.
It is for one developer on several devices.
For production secrets, use the secret manager of your CI or host.

```sh
envs login git@github.com:you/envs-store.git   # once per device
envs init                                       # once per project
envs set API_KEY                                # hidden prompt
envs run -- bun run dev                         # every time
```

## Install

| Method | Command |
| --- | --- |
| Homebrew (macOS, Linux) | `brew install lminii/tap/envs` |
| Go | `go install github.com/lminii/envs@latest` |
| Binary | Download it from the [latest release](https://github.com/lminii/envs/releases/latest). |

envs needs git 2.30 or later on the `PATH`.
Upgrade a Homebrew install with `brew upgrade envs`.

### Release binaries

The binaries are named `envs-<os>-<arch>`.
`<os>` is `darwin`, `linux`, or `windows`.
`<arch>` is `amd64` or `arm64`.
The Windows binaries end in `.exe`.

Check the download against `SHA256SUMS`, then put it on your `PATH`:

```sh
grep envs-darwin-arm64 SHA256SUMS | shasum -a 256 -c -
chmod +x envs-darwin-arm64
mv envs-darwin-arm64 ~/.local/bin/envs
```

`SHA256SUMS` comes from the same release, so it finds only a damaged download.
On macOS, clear the quarantine of a browser download with `xattr -d com.apple.quarantine ~/.local/bin/envs`.

For releases after v0.2.0, a logged-in [GitHub CLI](https://cli.github.com/) checks more:

```sh
# The file is an asset of the latest release.
gh release verify-asset envs-darwin-arm64 --repo lminii/envs
# The release workflow of this repository built the file.
gh attestation verify envs-darwin-arm64 --repo lminii/envs --signer-workflow lminii/envs/.github/workflows/release.yml
# Prints the assets and digests of a release that has a valid attestation.
gh release verify v0.3.0 --repo lminii/envs
```

For another release, put its tag before the file name: `gh release verify-asset v0.3.0 envs-darwin-arm64 --repo lminii/envs`.

## Quick start

First device:

1. Create an empty private repository.
2. Run `envs login <repo-url>`.
3. Type a new passphrase of 16 characters or more.
   envs creates the store key and pushes it.

Each other device: run `envs login <repo-url>` and type the passphrase.

Each project, in the project folder:

```sh
envs init                # writes .envs.json
envs import .env         # stores all keys of the file
rm .env
envs run -- bun run dev
```

- Commit `.envs.json`.
  Then the other devices need no `envs init`.
- A `.env*` rule in `.gitignore` also ignores `.envs.json`.
  `envs init` warns about it.
  Add `!.envs.json` below that rule.
- On each device, the first command in a project folder asks you to confirm the folder, unless you ran `envs init` there.
  Type `yes`.
- To skip typing `envs run --`, put it in the dev script: `"dev": "envs run -- next dev"`.
  Keep it out of build scripts that run in CI, because CI has no store.
- When something does not work, run `envs status` first.

## Commands

| Command | What it does |
| --- | --- |
| `envs login <repo-url>` | Clone the store. Create the store key in an empty repository, or unlock the key that exists. |
| `envs init [name]` | Link the current folder to a project and write `.envs.json`. The default name is the folder name in lowercase. |
| `envs set <KEY>` | Store a value. It reads the value from a hidden prompt, or from stdin when stdin is not a terminal. |
| `envs list` | Print the key names. |
| `envs rm <KEY>` | Delete a key. |
| `envs run -- <command>` | Run a command with the stored values in its environment. |
| `envs status` | Show the store, remote, sync, key, project, folder trust, link file, and number of values. It never prompts. |
| `envs import <file>` | Store all keys of a dotenv file. It does not expand `$VAR`. |
| `envs log` | Show the change history of the project. |
| `envs passwd` | Change the passphrase. |
| `envs rotate` | Create a new store key and encrypt all files again. |
| `envs logout` | Remove the cached store key and the local store from this device. |
| `envs help` | Print the commands and flags. |

No command prints a value.

| Flag | Commands | What it does |
| --- | --- | --- |
| `--env <name>` | `set`, `list`, `rm`, `run`, `status`, `import`, `log` | Environment. The default is `dev`. `log` without `--env` shows all environments. |
| `--project <name>` | `set`, `list`, `rm`, `run`, `status`, `import`, `log` | Project. The default comes from `.envs.json`. It skips the folder confirmation. |
| `--offline` | `list`, `run`, `status`, `log` | Use the local store. Do not sync first. |

Flags can follow the arguments, as in `envs set API_KEY --env prod`.
For `envs run`, put the flags before the command: `envs run --env prod -- bun run dev`.

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/stack-dark.png">
  <img alt="Architecture of envs: on each device the envs CLI encrypts values with age, caches the store key in the OS keychain, syncs the encrypted store with a private repository through the system git, and injects the values into your command. GitHub Actions publishes attested release binaries and updates the Homebrew formula." src="docs/stack.png">
</picture>

```
~/.envs/store/            clone of your private repository
├── key.age               store key, encrypted with your passphrase
└── myapp/
    └── dev.age           values of myapp/dev, encrypted with the store key
```

- Encryption is [age](https://github.com/FiloSottile/age) in passphrase mode (scrypt).
  Only a holder of the store key can make a file that envs accepts.
- The store key is 32 random bytes.
  `envs passwd` rewrites only `key.age`.
- The OS keychain caches the store key after the first unlock: macOS Keychain, Windows Credential Manager, or Secret Service on Linux.
  With no keychain, envs asks for the passphrase on each command.
- You type the passphrase again only after `key.age` changes, for example after `envs passwd` or `envs rotate` on another device.
- envs runs the system `git`, so your SSH keys and credential helper work.
  It never starts git through a shell.
- A read first fetches (5 s timeout) and merges fast-forward only.
  When that fails, the command warns and uses the local copy.
- A write syncs, decrypts, changes, encrypts, commits, and pushes.
  After a rejected push, it drops the local commit and tries again, up to 3 attempts.
  envs never keeps an unpushed commit.
- `envs run` decrypts in memory and starts the command with no shell.
  A stored value replaces an environment variable of the same name.
  Signals and the exit code pass through.

## Security

Each threat has a test `TestThreat_<Test>` in [`internal/cli/threat_test.go`](internal/cli/threat_test.go).

| Threat | Control | Test |
| --- | --- | --- |
| Someone reads the store repository, for example after a git host breach. | All values are encrypted. scrypt and a passphrase of 16 characters or more protect the store key. | `StoreRead` |
| Someone with write access adds a file with values of their choice. | Authenticated encryption. Only the store key can make a file that envs accepts. | `ForgedFile` |
| Someone copies a file from one project to another. | After decryption, the project and environment in the file must match its path. | `MovedFile` |
| Someone deletes `key.age`, so that a new device creates a new key. | `envs login` refuses a store that has secret files and no `key.age`. | `DeletedKeyFile` |
| Someone sets a high scrypt work factor in a header, or adds a huge file. | A work factor cap and a 1 MiB size cap, checked before decryption. | `WorkFactorAndSize` |
| Someone corrupts a file, so that envs asks for the passphrase. | The cached hash of `key.age` tells a rotation from tampering. envs reports tampering and does not ask. | `CorruptedFile` |
| Someone with an old store key pushes a file encrypted with it, after `envs rotate`. | envs uses a cached key only with the `key.age` it came from. After `key.age` changes, envs asks for the passphrase first. | `StaleKey` |
| Someone rewrites the store history. | Fast-forward-only sync, with a warning that the history changed. | `RewrittenHistory` |
| A cloned project has a `.envs.json` that names one of your projects. | You must confirm a new folder before envs injects a value. | `UntrustedLinkFile` |
| A repository cloned inside a trusted project uses the link file of that project. | The link file search stops at the first `.git`. | `NestedRepository` |
| A project has a program with the same name as your dev command. | `envs run` never starts a program from the current folder without an explicit path. | `CurrentFolderProgram` |
| A name or URL changes a file path or a git command. | Strict name rules. Git starts without a shell, with `--` before each path and URL. | `HostileNames` |
| A value shows up in scrollback, logs, or shell history. | No command prints a value. The prompt is hidden. A value is never a command-line argument. | `ValueDisclosure` |
| A plaintext copy stays on disk. | envs writes no plaintext file. `envs import` warns about the source file. | `PlaintextOnDisk` |
| A symbolic link or a device is where envs expects a file. | The store must hold regular files and real folders. `.envs.json` must be a regular file of 4 KiB or less, or a link to one. `envs init` never writes through a link. | `SymbolicLink` |

### Limits

envs does not protect against:

- Offline passphrase guessing by anyone with a copy of the repository.
  Use a long random passphrase that you use nowhere else.
- Software that runs as your user.
  It can read the keychain and the environment of the child process.
- What the git host sees: project names, environment names, key names in commit messages, and commit times.
- A person with write access who restores an older file or deletes files in a new commit.
  The git history and your other clones keep the earlier versions.
- A folder without its own `.git` inside a trusted project folder, such as an extracted download.
  It uses the link file of the project with no prompt.
  Extract downloads outside your project folders.
- On Windows, `cmd.exe` runs `.cmd` and `.bat` programs and expands `%NAME%` in their arguments with the stored values.
  Do not pass untrusted text as arguments to such a program under `envs run`.
- Code that you run, such as a project script or a package install script, that calls `envs run --project <name>` for any project in your store.
  `--project` skips the folder confirmation.
  Read the scripts of a project before you run them.
- A person with an old store key and write access, after `envs rotate`.
  They can restore the old `key.age`, or force-push a history without the rotation.
  A device that has not synced since the rotation cannot detect this, because it has only the old key.

### If your passphrase leaks

Old `key.age` files stay in the git history, so `envs passwd` alone does not revoke the passphrase.

1. Change each secret at its provider.
2. Run `envs passwd`, then `envs rotate`.
3. Store the new values with `envs set`.
4. On each other device, run `envs logout`, then `envs login <repo-url>`.
   The new login needs the new passphrase, so it fails if someone restored the old `key.age`.

## Development

```sh
go vet ./...
go test -race ./...
```

The tests use local bare git repositories.
They need git and no network.
The release process is in [RELEASING.md](RELEASING.md).
