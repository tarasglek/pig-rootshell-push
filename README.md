# pig-rootshell-push

Get a push notification on your iPhone or iPad when
[PiG](https://github.com/Pi-in-Go/PiG) finishes, fails, or waits for your answer.
It uses the [RootShell](https://github.com/kitknox/rootshell) app and its
`rootshell-notify` command.

RootShell's own Pi extension also works in PiG, but it is JavaScript, so PiG
starts a Node process for it in every chat. This one is Go and shares the
process that PiG already runs for other Go extensions.

| New idle chat, with the Go Claude bridge | Memory (PSS) |
|---|---|
| No notifications | ~35 MB |
| RootShell's JavaScript extension | ~112 MB |
| This extension | ~35 MB |

Single runs on one x86-64 Linux machine with PiG 0.9.6, and no other Node
extensions. If you already use a Node extension, expect to save less.

## Install

1. Install `rootshell-notify` without its agent hooks:

   ```sh
   curl -fsSL https://push.rootshell.com/install.sh | sh -s -- --hooks none
   ```

2. In RootShell open Settings > Notifications > Push Notifications > Pair a
   Computer, copy the pairing code, and run:

   ```sh
   rootshell-notify setup --pair 'rspair1...' --hooks none
   ```

   Use `--hooks auto` instead if you also want alerts from Pi, Claude Code or
   other agents.

3. Install the extension, then type `/reload` in chats that are already open:

   ```sh
   pig install git:github.com/tarasglek/pig-rootshell-push
   ```

Do not also install RootShell's own extension in `~/.pig/agent/extensions`, or
every alert arrives twice. PiG needs a Go toolchain to build Go extensions.

## What it sends

| Event | Alert |
|---|---|
| The run ends normally | done |
| The run ends with an error | failed |
| A question from an extension is unanswered for 2 seconds | waiting |
| You abort, or another message is queued | nothing |
| Runs without a UI, such as subagents and scripts | nothing |

The extension passes the session ID, folder and up to 4096 characters of the
last reply to `rootshell-notify` on the same machine. That command removes text
that looks like a password or key, shortens the reply to 200 characters,
encrypts it for your device and sends it. See
[RootShell's documentation](https://github.com/kitknox/rootshell/blob/main/push/README.md#what-is-sent).

## Test

```sh
cd extensions/pig-rootshell-push
go mod edit -replace github.com/Pi-in-Go/PiG/extensions/sdk="$(ls -td ~/.pig/state/pigsdk/sdk-[0-9a-f]*/ | head -1)"
go test ./...
go mod edit -dropreplace github.com/Pi-in-Go/PiG/extensions/sdk
```

## License

MIT. Based on the JavaScript extension in RootShell, which is also MIT. This is
an unofficial project, not part of RootShell or PiG.
