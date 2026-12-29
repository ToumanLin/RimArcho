English | [&#31616;&#20307;&#20013;&#25991;](command-line.zh-CN.md)

# Command line and AI agents

## First run from the command line

```
archo env detect                 # finds the game, the user data folder and the Workshop folder
archo env add main --detected    # registers them as Game Config "main"
archo scan                       # reads every Mod folder (incremental afterwards)
archo status                     # overview: Mods, the list, problem counts
archo problems                   # what is wrong, most severe first
archo log                        # attribute the newest Player.log
```

Then double-click `RimArcho.exe` for the window, or run `archo` for the terminal UI. `archo help`
lists every command; `archo <command> --help` shows its flags.


## Workshop from the terminal (Windows x64 preview)

Supported releases include the option to use [RimArcho Steam Connector (RSC)](../connector/README.md)
for anonymous public downloads. Windows x64 prefers RSC unless you chose SteamCMD.
To use RSC online, set the proxy to **System** and turn on **Improve network stability**.
The first command only selects RSC. The next two show history and check an installed Steam subscription.
Use your own Workshop ID. In the TUI press `:` and omit `archo`.

```text
archo config set workshop.engine connector
archo workshop history 2890901044
archo workshop verify 2890901044
```

For managed downloads use `archo subscribe workshop 2890901044 --verify` instead.
Repair overwrites local edits without upgrading. See [guide section 11](user-guide.md#11-updates-and-subscriptions)
for switching versions, backups and account actions.


## Connecting an agent (`archo mcp`)

`archo mcp` serves the RimArcho tools over stdio. With `--tools grouped`, which
the setup below uses, the agent starts with three small tools: `catalog` finds the others by group,
`run_read` runs one that only reads and `run_change` one that changes something. It reaches everything
at a fraction of the context. `archo mcp` alone lists the core tools for diagnosing and fixing a Mod
list, `--tools all` lists every tool; setups that use them keep working. Each tool returns exactly what the matching CLI command
prints. Read-only tools are annotated `readOnlyHint`; any other tool can write, even without
`destructiveHint`. With `--tools grouped`, have your agent ask before `run_change`.

**Claude Code**, from a terminal:

```
claude mcp add rimarcho -- C:\Tools\RimArcho\archo.exe mcp --tools grouped
```

Or in a project's `.mcp.json`:

```json
{
  "mcpServers": {
    "rimarcho": { "command": "C:\\Tools\\RimArcho\\archo.exe", "args": ["mcp", "--tools", "grouped"] }
  }
}
```

**Codex**, in `~/.codex/config.toml`:

```toml
[mcp_servers.rimarcho]
command = 'C:\Tools\RimArcho\archo.exe'
args = ["mcp", "--tools", "grouped"]
```

Then ask, for example: "My log
has `Patch operation … failed` errors, which Mod is wrong?" or paste a stack trace. A tool call can
pass `env` to use another Game Config and `game_version` to analyse as another game version. The
`guide` tool gives each tool's full reference, so the agent needs no extra skill.

## The troubleshooting test

**Archo MCP troubleshooting test.** An A/B test in Pi Agent with DeepSeek V4.1 Flash, on a real
RimWorld 1.6 with 35 real Mods and 5 kinds of common faults injected. The agent has to find the Mod
at fault and submit a fix; a run passes only when every new error is gone after the game restarts.
Each fault ran 3 times per group, 15 minutes per run.

| Fault | With Archo MCP | Without |
| --- | --- | --- |
| Misspelled XML class name | 3/3 · 1.3M tokens | 3/3 · 3.0M |
| Patch conflicts with load order | 3/3 · 2.9M | 2/3 · 1.6M |
| Harmony patch target method missing (DLL must be rebuilt) | 3/3 · 2.3M | 2/3 · 3.3M |
| Missing dependency | 3/3 · 2.4M | 1/3 · 4.4M |
| Error points at an innocent Mod | 3/3 · 2.3M | 2/3 · 2.6M |
| **Total** | **15/15** · average 2.3M | 10/15 · average 3.0M |

Archo MCP makes the agent better at finding and fixing errors, with fewer tokens: about $0.003 per fix.

<p align="center"><img src="../docs/assets/readme/en/14-mcp-ab.webp" width="720" alt="Archo MCP troubleshooting test results"></p>
