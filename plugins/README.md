# Vael community plugins

Plugins are grouped by contribution type. Each plugin lives in its own child
directory under `language-servers/`, `debuggers/`, `themes/`, `icon-themes/`,
`languages/` or `commands/`, and contains a `plugin.json`. The manifest `name`
is the globally unique plugin ID; it does not have to match the directory name.
Every plugin must have a `version`.

When files under `plugins/` change, GitHub Actions packages every plugin as a
ZIP, publishes each package to a versioned GitHub Release, and regenerates
`plugins.json` with the package URL and SHA-256 checksum. The index is attached
to the `plugins-index` release and can be used as Vael's plugin-store URL:

```text
https://github.com/OWNER/REPOSITORY/releases/download/plugins-index/plugins.json
```

The catalog includes Go LSP and debugging, TypeScript/Rust/Python/C/C++/Lua LSP,
Python/C++/.NET debugging, and additional LSP support
for Java, C#, PHP, Ruby, Kotlin, Bash, HTML/CSS/JSON/YAML, Dart, Swift, Elixir,
and Zig. It also includes installable color themes, file icon themes, and a
Dotenv syntax grammar. Language servers and debuggers are external tools: install the command
named in each plugin description on the project environment, then enable the
contribution in Vael's language-server settings or use its DAP configuration.
Where a manifest defines an installation step, Vael shows an **Install tool**
button and runs that command in the selected project environment. Download
entries can instead point to a checksummed archive and install it under Vael's
environment tools directory.

To publish a plugin update, change its files and increment its `version` in
`plugin.json`. The GitHub workflow can also be run manually to republish the
current plugin set.
