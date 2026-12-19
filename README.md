# Akasha Senses

Akasha Senses tells an agent what changed in one person's sources since it last
looked: new entries in Claude Code and Codex sessions, edited Markdown notes and
tasks that became due in Akasha Task. Adapters for Slack, calendars, mail and
GitHub are planned. The agent reads the changes, updates Akasha Cortex and
acknowledges them. Senses runs as a Rust CLI with no server and no model. One
command can stay up and signal at once that changes wait.

This is an experimental build. See the [concept](docs/concept.md) and the
[agent protocol](docs/spec/changes.md).

## Install the CLI

Release targets are macOS on Apple Silicon and Linux on x86_64 or ARM64. For a
published release, download the archive for your platform and the matching
`.sha256` file from
[GitHub Releases](https://github.com/akasha-app/akasha-senses/releases). In a
directory containing only that pair, run

```sh
shasum -a 256 -c ./*.sha256 # on Linux: sha256sum -c ./*.sha256
tar -xzf ./*.tar.gz
mkdir -p "$HOME/.local/bin"
install -m 755 akasha-senses-*/akasha-senses "$HOME/.local/bin/akasha-senses"
"$HOME/.local/bin/akasha-senses" --version
```

## Install the agent skill

```sh
akasha-senses install skills "$HOME/.claude/skills"
akasha-senses install skills "$HOME/.agents/skills"
```

The first is for Claude Code and the second for Codex. The
[akasha-senses](skills/akasha-senses/SKILL.md) skill covers reading changes,
recording them in Cortex and acknowledging them.

## Try it

Senses keeps its data in `$AKASHA_DATA/senses` (default
`~/.local/share/akasha/senses`), which only you may access. Create it, then
write `sources.json` there with absolute paths:

```sh
mkdir -p -m 700 "${AKASHA_DATA:-$HOME/.local/share/akasha}/senses"
```

```json
{
  "version": 1,
  "sources": [
    { "id": "studio", "kind": "markdown", "root": "/home/me/studio-notes" }
  ]
}
```

```sh
akasha-senses sync
echo "PX-17 pickup moves to Thursday." >> /home/me/studio-notes/px17.md
akasha-senses changes
akasha-senses ack 1
```

The first run records the existing notes quietly. The second reports the edit: a
diff, or the whole text if the note is new. See
[configure sources](docs/spec/changes.md#configure-sources) for sessions, tasks
and exclusions.

To learn of changes at once, keep `akasha-senses watch --consumer NAME` running.
It prints a line such as `{"signal":{"source":"studio","urgent":false}}` when a
source has changes waiting for that consumer, and ends when its stdin closes.
See
[react at once](docs/spec/changes.md#react-at-once-with-akasha-senses-watch).

When agents run unattended in a folder of their own, name it in `exclude.paths`.
Otherwise their own sessions come back to them as news.

## Development

Tools come from the locked Nix devShell. Copy `.envrc.sample` to `.envrc` and
run `direnv allow`, or enter the environment explicitly:

```sh
nix develop
just build
just ci
```

`just ci` is the local and CI quality gate. It checks formatting, static
analysis, tests, the Nix package and release packaging. SQLite is built into the
binary. See [CONTRIBUTING.md](CONTRIBUTING.md).
