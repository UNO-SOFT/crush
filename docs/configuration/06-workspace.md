---
title: Confining Crush with --workspace
summary: Run Crush inside a directory that is the only place it, its tools, and its shells may write.
description: Use the --workspace flag to confine Crush, with the Linux Landlock LSM or with bubblewrap, learn what stays writable, and understand what the sandbox cannot do.
tags: configuration, permissions, security, landlock, bubblewrap, sandbox
---

## Why

Permission prompts decide what Crush may *ask* to do. `--workspace` decides
what it *can* do: the kernel refuses every write outside the directory you
name, for Crush itself and for everything it starts — shells, hooks, MCP
servers, and the file tools. It needs no prompt to hold, and it does not
depend on the agent behaving.

```bash
crush -w ~/src/myproject
```

`-w` also sets the working directory: Crush changes into it at startup, so the
project it works in and the only place it can write are the same directory.
That makes `--workspace` and `--cwd` mutually exclusive.

<callout type="note">
This is a Linux feature. Crush prefers [Landlock](https://landlock.io), which
needs kernel 6.2 or later (Landlock ABI 3), and uses
[bubblewrap](https://github.com/containers/bubblewrap) where Landlock is
missing, as on a 5.15 kernel; see [Kernels without
Landlock](#kernels-without-landlock). Asking for `--workspace` on a system
that can provide neither is an error rather than a silent downgrade.
</callout>

## What stays writable

- The workspace directory, and everything beneath it (project files, `.crush`
  session data, logs)
- The temporary directory and the user cache directory, so commands and build
  toolchains keep working
- The Go module cache, for `go mod download`
- Crush's own config, data, and cache directories, and the directory a shared
  server keeps its Unix socket in
- Two files: `/dev/null`, and `/dev/tty` for the terminal handover that
  pinentry and SSH askpass dialogs use
- Any directory you name with `option rwdir` in your *global* `crushrc`; see
  [Widening the write surface](#widening-the-write-surface)

Everything else is readable and executable, but not writable. In particular
your home directory is read-only: an agent cannot rewrite `~/.bashrc`, an SSH
key, or a file in another project, even in `--yolo` mode.

## Widening the write surface

Some tools keep state of their own outside the workspace: an MCP server with a
database in `~/.lemma`, a package manager with a cache in `~/.npm`. They fail
under `--workspace` because the kernel refuses the write, so ask for those
directories back, one line each:

```bash title="~/.config/crush/crushrc"
option rwdir ~/.npm
option rwdir ~/.lemma
```

Relative paths resolve against the workspace. In `crush.json` the same list is
`options.rw_dirs`.

Only the global config is honored. A project's `crushrc` or `crush.json` ships
with the project, and letting it widen the sandbox would mean a cloned
repository decides where the agent may write outside itself, which is the one
decision `--workspace` takes out of its hands.

## Kernels without Landlock

A 5.15 kernel has no Landlock ABI 3, but it can still hold the same boundary
with [bubblewrap](https://github.com/containers/bubblewrap), if it is
installed: `--workspace` then runs Crush again inside bubblewrap, in a mount
namespace where the directories above are writable and the rest of the
filesystem is read-only. Pass `--bwrap` to ask for it by name, which is also
how to get the same mechanism on a new kernel, in a test, or across a fleet.

```bash
crush -w ~/src/myproject --bwrap
```

The sandbox is entered once, by re-exec: the Crush that bubblewrap starts is
marked in its environment, so it confines nothing again and simply goes on.
Bubblewrap needs unprivileged user namespaces, or its setuid helper; where
neither is available, `--workspace` fails and says so rather than running
unconfined.

One difference from Landlock: the writable set is a list of directories
mounted read-write over an otherwise read-only root, and symlinks are
resolved, so a symlinked workspace is bound where it leads.

## What it changes about Crush

- **Nothing is asked, and nothing dangerous is refused by name.** With the
  kernel holding the boundary, a prompt could only offer to lift something it
  would refuse anyway, so every tool call is granted without one, and a
  command the block list names runs instead of being turned away. The block
  list still describes what Crush should avoid; it stops being a gate.
- **The permission mode is fixed.** Neither a Landlock domain nor a bubblewrap
  mount namespace can be relaxed once applied, so switching to `sysadmin` would
  promise writes the kernel refuses and switching to `normal` would promise
  prompts that no longer exist. Crush keeps the mode it started with, and says
  so when you try to switch.
- **Tools that write outside the workspace fail.** `edit` and `write` outside
  it, `crush plugin install`, and a data directory configured outside it all
  fail with a permission error. Keep `options.data_directory` inside the
  workspace.
- **A shared server started elsewhere is not covered.** When Crush spawns its
  own workspace server, that server inherits the confinement. A server you
  started earlier, without `--workspace`, keeps its own (unconfined)
  authority.

## Checking it

Ask Crush to write outside the workspace and watch it fail:

```text
> run: touch ~/.bashrc
touch: cannot touch '/home/you/.bashrc': Permission denied
```

`crush -w . dirs` shows the directories in play, and `crush logs` the log of a
run that could not start.
