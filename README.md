# herrscher-claude-backend

**The model edge for Claude.** It turns one neutral `contracts.Prompt` into a
reply, streaming intermediate progress events (text, thinking, tool calls, token
usage, cost) as they arrive.

It drives the local `claude` CLI and maps its stream-json output onto backend
events. It is a library rather than a binary, and it is the only module in the
platform that knows Claude exists.

Category: backend, the model edge. Ports: `Backend`, `ResumeAware`,
`SkillNative`. Status: live.

## Install

```bash
herrscher plugin add github.com/Herrscherd/herrscher-claude-backend
```

## Configuration

| Setting | Default | What it is |
|---|---|---|
| `CLAUDE_CMD` | `claude` | the binary to run |
| `CLAUDE_MODEL` | | the model a session gets when it names none |
| `CLAUDE_STREAM` | `true` | `false` selects the oneshot strategy |
| `CLAUDE_DIR` | | the working directory the CLI runs in |
| `CLAUDE_KIND` | | `stream` or `oneshot`, explicit form of `CLAUDE_STREAM` |

There is one more setting, `env`, and it has no environment binding on purpose.
The host injects it per session, `K=V` per line, merged onto every spawned
child. It is never read from the daemon's own environment.

`skill-root` has no environment binding either. The host sets it to the
directory that holds the skills a session learned, and the stream strategy
passes it to every spawn as `--add-dir <root>`. The CLI then loads the skills
under `<root>/.claude/skills` as native skills, beside the repository's own.
The CLI treats the root as one more working directory: it may also read
`<root>/.claude/agents`, `<root>/.claude/commands` and the settings files
there. The host writes only skills under it, and the root lies inside the
session's working directory, so it grants no file access the CLI did not
already have. The oneshot strategy ignores the setting, since it runs `CLAUDE_CMD`
exactly as configured and adds no flag to it.

`library-root` has no environment binding either, and it is the same kind of
setting: the host sets it to the directory where it projects the skills of its
library for one session, and the stream strategy passes it to every spawn as
`--add-dir <root>`, after `skill-root` when both are set. The CLI loads the
skills under `<root>/.claude/skills` as native skills. Unlike `skill-root`, this
root does not lie inside the working directory: the host keeps it beside its
state, so the CLI gains read and write access to that folder for the session.
The host alone writes into it, one folder per active skill.

## Two strategies

`stream`, the default, keeps one persistent `claude` process alive per session
and speaks stream-json over stdin and stdout, so context, tools and cost
accumulate across turns. A turn counts as taken by the CLI once the stream has
carried an `assistant` or `user` line whose header decodes, whatever its
content, or a `system` line of subtype `init` or `api_retry`. That list is
closed: every other `system` line, such as the `hook_started` lines of hooks,
and every line of an unknown type or that does not decode, leaves the turn not
taken. Measured on the CLI 2.1.322: a fresh start, with stdin open and no prompt
written, was killed after 10 seconds, and it wrote its SessionStart hook lines
at startup and no `init` line, so the hook lines do not count. A fresh start of
the same CLI that was given a prompt wrote its `init` line 67 ms after the
prompt was written to stdin, so a line of that subtype takes the turn on a fresh
start; that it is never written before the prompt is read is deduced. The
`api_retry` subtype is deduced, not measured: it follows an API request, and
that request carries the prompt. If the process dies before the turn is taken,
the responder relaunches it, and the deaths are counted per death, not per turn.
A silent death of a resumed session whose id this process has seen accepted
emits `{Kind:"reset"}` and keeps the id, relaunching with
`--resume <session id>`. A second silent death on that same id forgets the id
and emits `{Kind:"notice"}` carrying `CodeResumeLost`, then `{Kind:"reset"}`:
the sequence is reset, notice, reset, and a fresh session answers the same turn.
A resumed id that this process has never seen accepted is forgotten at its first
silent death, with the same notice, `reset` and fresh fallback. A fresh session
that dies before any line is relaunched once, without `--resume`, with the
`reset` event and no notice, since no resume was lost. A `result` error, while
the turn is not yet taken, on the first turn that a process started with
`--resume` answers, is a refusal: the id is forgotten, and a fresh session
answers the same turn with the notice and the `reset` event. A refusal gives
that same notice and `reset`. When the refused turn had already relaunched after
a silent death, that death's `reset` comes first, so the sequence is reset,
notice, reset. An accepted resume that dies once is relaunched with a reset
event, no notice. A turn that ends in `result` error ends its session: once the
turn is over, the responder stops the process, even one that is still alive,
and keeps the session id that was published. The next turn relaunches with
`--resume <session id>` when an id was published, and as a fresh launch when
none was. That relaunch emits no `reset` event and counts no death. The cost is
assumed: after each application error, even when the CLI was healthy, the next
turn pays one extra launch. A turn makes at most three launches, so the prompt
is written at most three times. If the last launch also ends the stream before
the turn is taken,
the turn ends with an error that wraps `io.EOF` and whose text, in the prompt's
language, says that the stream ended before the turn finished, and the text
already rendered stays rendered. The next turn restarts from the last session id
that was published, with `--resume <session id>`. An id is published when a line
that takes the turn carries it, when a turn succeeds, when a turn ends in error
(the session is then dropped, and its id is published with it), when a session
is dropped after a counted silent death, or when a history prune drops the
session. The id of a lost resume is never published: the responder forgets it.
The id of any other line is not recorded, a hook line included: the CLI 2.1.322
writes a `session_id` on its `hook_started` lines, measured by a run killed
before any prompt was written, and whether that session is already persisted
when the hook runs is deduced, not measured, so resuming it could fail. The id
of an `init` line is recorded, since that line is written once the prompt has
been given (deduced, not measured); that the session is already persisted when
it is written is deduced, not measured, the same as for a hook line. The
difference is that `init` is written once the CLI has the prompt (deduced, not
measured), while a hook line is written before. How the CLI answers a `--resume`
on an id it has not persisted is not measured. A session that has recorded none
restarts with the id it was started with, if any. If the relaunches also end the
stream before the turn is taken, the error is the same. Two windows remain in
which a relaunch with `--resume` can put the prompt twice in the resumed
history: a death after the CLI has read the prompt but before any line of the
list above, and a death after a line outside that list that the CLI wrote once
it had read the prompt. No tool can run in these two windows, since a tool use
reaches the stream in an assistant line first and that line is taken; this is
deduced, not measured.

A third window would lose the prompt instead of doubling it. The order of the
lines on `--resume` is not measured: if the CLI wrote `init` before reading the
prompt, a death between the write of `init` and the read of the prompt would
count as a taken turn and drop the relaunch.

`Close` interrupts the turn in flight: it kills the `claude` process and, on
Unix, every process still in its process group, without waiting for the turn to
end. The `Respond` or `Compact` call then returns `ErrResponderClosed` with no
retry. A turn whose `result` line the reader has already received is rendered
whole, with no error, even when `Close` arrives first: nothing is lost and
nothing is replayed. Once the responder is closed, every `Respond` and `Compact`
returns `ErrResponderClosed` without starting a process. The text of that error,
like the stream-ended text, is in the prompt's language, English when it is
unknown. Every `Close` returns only once the process it stopped is killed and
reaped, unless it gives up on a spawn as described next, so a second concurrent
`Close` waits for the same teardown too. A spawn in flight when `Close` runs is
reaped as soon as it returns; if it has not returned after 5 seconds, `Close`
gives up and returns a teardown timeout error, and the spawn is still reaped
when it does return. That error is meant for logs only: the herrscher host never
shows it to a user. It is logged at WARN for a session backend, at ERROR for a
plugin-hosted backend, and at DEBUG for an approval check, which the default
Info level does not write. A session that `install` replaces is killed, never
left running. A stream line over 16 MiB (`ErrStreamLineTooLong`) or an event
that no longer decodes (`ErrStreamDrift`) ends the turn with an error and is
never retried: the CLI may already have acted on the turn, and resending the
prompt would duplicate it. Once a line is complete, the reader holds at most 16
MiB of it; while the next line is being read, it grows up to 16 MiB too, and the
4 KiB read buffer is held in addition. An over-bound line is reported at most 4
KiB past the bound: at the first line end after the bound, when the 4 KiB read
buffer fills with no line end, or at the end of the stream. If the context of
the turn is cancelled before that, the turn ends with the context error and no
over-bound finding is made. The `claude` process is always reaped once its
session or turn ends. On Unix it is started as the leader of its own process
group, and that group is killed on `Close`, when the context of a session or of
a oneshot turn is cancelled, and after a oneshot `claude` process exits. A tool,
MCP server or helper it spawned that is still in the group does not outlive the
session. A descendant that calls `setsid` leaves the group, is not reached, and
can outlive the session, while the `claude` process itself is killed even when it
left its own group. On Windows the process and its descendants are killed as a
tree with `taskkill /T /F` on `Close` and on cancellation. After a oneshot
`claude` process that ends normally nothing is killed there, so a background
process started by a tool keeps running. Process groups and kills are those of
`herrscher-backend-kit`.

The group is signalled by its id in two ways. `Close`, `killAndReap` and the
cancellation of the context (`cmd.Cancel`) signal it before the leader is
reaped: the `claude` process is then still a zombie, which keeps its pid, and so
the group id, from being reused. Only the commands that run to their end (the
oneshot turn, the health probe and the model listing) signal it after `Wait` has
reaped the leader. From that point Linux does not hand out an id while a live
process of the group still uses it, so the group is protected as long as one of
its members lives. The one remaining risk is that the group has already emptied
when the signal is sent and another process group takes the same id before it:
that group would then be signalled.

Output pipes are read until they close, and the wait for them is bounded by one
second after the `claude` process exits or is cancelled. A oneshot turn whose
process exits successfully while a descendant still holds its stdout open keeps
the output it has read and returns no error. Such a turn returns about one
second after the exit, then the group is killed. The health probe has the same
one-second bound. The worst case is 40 MiB of line buffers per session: while a
line grows to its bound, the reader keeps its previous 8 MiB buffer alive beside
the new 16 MiB one, on top of the consumer's full line.

`oneshot` runs `CLAUDE_CMD` fresh for every message, with the content piped on
stdin and never appended as an argument, so it is sent once and neither the
argument length limit nor `ps` sees it. The command must read the turn from
stdin: a command that reads only its arguments receives an empty turn, with no
error. It requires a non-empty command.

## Text events

A `text` event that follows another `text` event in the same attempt starts with
`"\n\n"`, and the first text of an attempt has no prefix. Consumers concatenate
the details as they arrive and add nothing between them. A `reset` is emitted
only before any text of the turn, so no text precedes it: without earlier text,
there is nothing to throw away. The text that follows a `reset`, from the
retried attempt, is the first text of that attempt and has no prefix. After an
over-bound line, the text already emitted stays with the consumer, with no
`reset`, and the error follows it.

## Tool call events

A `tool` event starts a tool call and carries its `ToolCall` in the started
state, with `ID` set to the `tool_use` id of the protocol. `Tool` and `Detail`
are set on the event too, so a consumer that only knows the `tool` kind still
shows the call. A `tool_done` event ends the call under the same `ID`, with
`Tool` in the call and `Tool` and `Detail` empty on the event. Its state is
`succeeded`, or `failed` when the `tool_result` has `is_error` set to true, and
only then does `Error` carry the text of the result, cut to at most 200 runes,
ellipsis included. A `tool_result` with `is_error` true and no text gives a
`tool_done` in the `failed` state whose `Error` is empty.

`is_error` of a `tool_result` has three readings. The JSON literal `true` marks
a failure. The literal `false`, the literal `null` and a missing field all mark
a success, so `null` reads as absent. Any other value, such as the string
`"true"` or the number `1`, does not tell the outcome. Such a result gets no
`tool_done`, its open slot is freed and its `ID` stays seen, and the turn logs
one `slog.Warn` the first time it happens, with neither the value nor the
content of the result. The `is_error` of `isApiErrorMessage` keeps its own rule:
only the JSON literal `true` marks an error line, and any other value reads as
not failed.

The content of a `user` line is decoded one element at a time: an element that
is not an object, or whose fields do not decode, is skipped on its own, and the
other tool results of the line still close their calls. A line whose `message`
or `content` is not of the expected shape is still skipped whole.

The rule above is local to the `tool_result` blocks. The `is_error` of the
closing `result` line is a strict JSON boolean: a string such as `"true"` there
fails the decoding of that line, and the turn reports it as `ErrStreamDrift`.

A subagent started by `Task` keeps the `subagent` events and gets no call. A
`Task` starts a subagent only when its `ID` is claimed, and the `subagent` event
starts in the `active` state. Its first `tool_result` emits the `subagent` event
in the `done` state, and a repeat emits nothing. A `Task` whose `ID` is not
claimed, because it is empty, longer than 256 bytes, or refused by a full table
of seen `ID`s, starts no subagent and emits nothing, and its `tool_result` emits
nothing either, since no call is open under an `ID` never seen. A repeated
`Task` follows the same path, as described below. A result that matches no call
started in the same turn emits nothing, so a call started before a `reset` is
never closed after it. A call still open at the end of a turn, after an error,
an interruption or a cancelled context, stays `started` with no `tool_done`.

A `TodoWrite` `tool_use` is not a tool call. When its input holds at least one
item, it emits one `todos` event whose `Todos` carry each item's `Text` and a
`State` of `done`, `active` or `pending`. When its input holds none, it emits
nothing. It gives no `tool` event, no `ToolCall` and no `tool_done`, and its
`ID` is never claimed. Its `tool_result` closes the open call of the same `ID`
if there is one, as any result does, and emits nothing otherwise.

Each turn, which is one `readTurn`, keeps two tables. The first holds the `ID`s
claimed in the turn (`toolcall.MaxSeen`, 4096). An `ID` is claimed when it is
not empty, is at most 256 bytes long (`toolcall.MaxIDBytes`), is not yet seen and
the table has room. Every `tool_use` except a `TodoWrite` claims its `ID` this
way, a `Task` included, whether or not its call opens: a name refused by the
length bound, or a start refused by the open bound, still claims it. An empty
or too long `ID`, the `ID` of a `TodoWrite` and an `ID` refused by a full first
table are not recorded. The second holds the open calls (`toolcall.MaxOpen`,
256) with their tool name.

A `tool_use` whose `ID` is already seen opens nothing and is recorded nowhere.
Its event is a plain `tool` event with no `ToolCall`, whatever the state of the
earlier call: an open call keeps its first tool name, and a finished call never
starts again. Two tools differ. A repeated `TodoWrite` still emits its `todos`
event. A repeated `Task` starts no subagent and emits nothing. It is one of the
causes of the unclaimed `Task` warning described below.

A `tool_result` emits a `tool_done` only when its `ID` is open. Closing a call
moves it out of the second table, which frees one open slot, and keeps its `ID`
seen. The first table never frees a place: a closed `ID` stays seen for the rest
of the turn.

A `tool_result` closes the open call under its `ID`, or the subagent of a
claimed `Task`. The first result of an open `ID` does so even when the start it
answers was a repeat, because the stream does not say which start a result
answers. Any later result of that `ID` emits nothing.

Once the open bound is reached, a start with a new `ID` emits a plain `tool`
event with no `ToolCall`, and its result emits nothing. A start refused by the
open bound keeps its `ID` seen, so it never starts later, even after a slot
frees. The seen bound refuses a new `ID` the same way. A `Task` refused by it
starts no subagent and emits nothing, as an empty or too long `ID` does. A
repeated `ID` never starts a call. Neither does an empty `ID`, nor an `ID`
longer than 256 bytes (`toolcall.MaxIDBytes`), nor a tool name that is empty or
longer than 256 bytes (`toolcall.MaxNameBytes`): such a start is a plain `tool` event
and its result emits nothing. The name is checked after the `ID` is claimed, so
the `ID` of a refused name is seen too. One test,
`TestEveryEmittedToolCallIsValid`, checks the events of a fixed stream with
`BackendEvent.ValidateToolCall`.

The first start refused by each bound in a turn logs one `slog.Warn`, and a turn
retried after a reset is a new turn. The message is
`tool calls reach a bound of the turn, later starts carry no lifecycle`, with
the attribute `bound`, which is `max_open` or `max_seen`, and the attribute
`limit`, which is 256 or 4096. A turn that reaches both bounds logs two
warnings. A `Task` refused by the seen bound logs this `max_seen` warning too,
when it is the first refusal of that bound in the turn.

A `Task` whose `ID` is not claimed logs one `slog.Warn` per turn. That single
warning covers every cause of an unclaimed `Task`, and its message does not say
which one applies: an empty `ID`, an `ID` longer than 256 bytes, an `ID` refused
by the seen bound, or an `ID` already seen. The message is
`a Task has an ID the turn cannot record or already holds, it starts no subagent`
with no attribute, so it never quotes the `ID`. Each of these warnings is logged
at most once per turn.

## Resume and memory

The current claude session id is exposed through `ResumeToken()`. The host
persists it and feeds it back at construction as the `resume` setting. That key
is read from `PluginConfig` but is deliberately not a user-facing manifest
setting, and not an environment variable.

`Prompt.Context`, which is the memory recall, is prepended inside a
`<memory data-only="true">` fence. Any `<memory>` tag the recalled text carries
is neutralized first, so it cannot forge or close the fence.

## Tool approvals

When a turn carries an approval asker in its context, the backend opens a
private Unix socket and exports its path as `HERRSCHER_APPROVAL_SOCKET` to the
claude process. A tool hook can then ask the host for a decision by sending the
request to that socket, and the answer comes from the asker of the running turn.

The socket lives in a directory created with mode 0700 and is served by
`approvalsock`, which accepts only the owner's connections. The socket is created
once per session and reused across the turns and relaunches of that session, for
as long as its listener runs.

A request is answered only while a turn that carries an asker is running. Outside
such a turn, or when the request does not carry the ID of the question being
asked, the socket answers with a denial that gives the reason. This path does
not send the session token.

A session launched by a turn without an asker starts without an approval socket,
so its environment does not carry `HERRSCHER_APPROVAL_SOCKET`. When a turn with
an asker arrives on such an idle session, the backend opens the socket first. If
that fails, the turn fails and the bare claude process keeps running, so later
turns without an asker reuse it. If the socket opens, the backend closes the bare
process and relaunches it with `--resume` on the session id, so the tool hook can
reach the daemon during that turn. A session whose id is missing or cannot be
passed to `--resume` is refused with `ErrApprovalUnreachable`, and its bare
process keeps running. A session id is passed to `--resume` only when it is
non-empty, does not start with `-`, and contains only ASCII letters, digits, `-`
and `_`. Start a new session to get a socket in that case. An id that fails this
rule is never passed to `--resume` on any launch: the backend drops it, emits the
same resume-lost notice as a refused resume, and starts the claude process without
`--resume`, so the history is lost and the notice says so.

A session that has a socket keeps it. A turn without an asker on such a session
runs with the socket still open. A request that reaches the socket while no
asker turn runs is denied, which fails closed. `Compact` calls sent without an
asker therefore succeed on a bound session, and any approval request they raise
is refused. If a turn without an asker finds the relay stopped and the
replacement cannot open a socket, the turn fails with `approval.open_failed` and
no process starts. A bound session does not launch without a channel, because a
bound session stays bound, and a visible failure is preferred to a silent
refusal.

The socket file must exist before the claude process starts with it. The socket
path must fit the socket limit of the system: 108 bytes on Linux, 104
on the other Unix systems. The path is the `herrscher-approval-` directory and
`approval.sock`, which add 44 bytes to `TMPDIR`. A relative `TMPDIR` is first made
absolute against the working directory of the backend, so the path that the claude
process receives in `HERRSCHER_APPROVAL_SOCKET` never depends on the directory the
claude process runs in. When the absolute `TMPDIR` is too long for
that limit, the socket directory is created under `/tmp` instead, with the same
mode 0700, and the socket lives there. The approval socket needs a Unix system: on
Windows a turn that carries an approval channel fails with `approval.open_failed`
before any claude process starts. A relative `TMPDIR` whose working directory has been deleted cannot be made absolute, so it gives the same `approval.dir_failed` error as an unusable directory. If even `/tmp` cannot hold the
path, the turn fails before any claude process is launched, with a
message in its language (`approval.path_too_long` in the catalog) that asks for a
shorter `TMPDIR`, and the sentinel `ErrApprovalSocketPathTooLong` stays wrapped
under it. A directory that cannot be created under `TMPDIR`, or under `/tmp` after the
fallback, gives `approval.dir_failed`, which names that directory between double
quotes, with control characters escaped so that the message stays on one line. Any other
failure to open the socket, such as a socket that does not appear in time, gives
`approval.open_failed`, with the original error wrapped under it.
In every case, and when the socket file does not appear within 5 seconds, the
turn fails before any claude process is launched with the variable, so no tool
runs without a channel. If the listener stops after the file exists, nothing listens
on the socket, the tool hook cannot connect, and the hook denies. That refusal
is guaranteed by the herrscher side, not by this repository, and the backend
does not probe connections. Before each turn with an asker, the backend checks
that the listener still runs. If it does not, the backend opens a new socket
and relaunches the bound process on it with `--resume`, as above. The same
check runs whenever a claude process is launched, including a turn without an
asker: the relay is checked at launch, and a stopped relay is replaced before
the process starts. If the relay stops afterwards, nothing listens, and the
next turn with an asker, or the next launch, replaces it. If that replacement
cannot open a socket, the launch fails with the same message and no process
starts.

If claude refuses `--resume` when the backend relaunches a session, the backend
starts again without `--resume`, emits a resume-lost notice, and the session
history is lost. The same fallback applies to every relaunch, not only to the
upgrade described above.

The one-shot backend follows the same rules for each run: the socket exists only
for a run that carries an asker, and it is removed when the run ends.

A `herrscher-approval-*` directory (mode 0700) left behind by a SIGKILL holds
only a dead socket and the lock file. No other process reuses it, it disappears
with `TMPDIR` (or with `/tmp` when the socket fell back there), and the backend
never removes directories it did not create.

## Model catalog

No model is written in this module: `Discover` asks what is served now, so a
model Anthropic releases appears without a release of the backend.

- With `ANTHROPIC_API_KEY`, the native models come from `/v1/models`.
- Without it, they come from the claude CLI. The backend asks `claude auth
  status` first: a CLI without an account prints a built-in list, so `Discover`
  answers `contracts.ErrSignedOut` instead. When a gateway already listed its
  models, those are returned alone and without an error. A status that cannot be
  read fails the discovery. The backend then starts the CLI in `stream-json`
  mode, sends one `initialize` control request and reads the models of the
  answer, which are the ones of the signed-in account. It starts no turn, no
  hook, no MCP server and keeps no session. The answer also names the account:
  it is never logged nor kept.
- With a gateway pair, the gateway models come from its `/v1/models`, with the
  `gw-` prefix on their `ID`. Every model the gateway serves is listed, whatever
  its vendor.

A model the CLI lists as overflow is `Hidden`: it still runs, the selector does
not offer it. The entry the CLI calls `default` only marks which model is
`Default`. The efforts are the ones the CLI gives for each model.

The CLI gives neither price nor context window. The host fills both from its
price list.

The host filters the catalog by route policy and builds its selector from it, so
the core stays model-agnostic.

## Compaction

The stream backend implements `contracts.Compactor`, and the manifest declares
`Capabilities.Compactor`. `Compact` sends `/compact`, or `/compact
<instruction>` when the operator gave one, as an ordinary turn on the persistent
session. It reports a note and no context size: the usage of the compaction turn
most likely describes the context before compaction, so the size after it is
measured on the next turn. Its note is English, as the host reads it today. Its
`Notice` is `compaction.done`, with no argument, and a failure is a
`compact.unavailable` notice whose `Reason` is the first non blank line of the
cause, cut to at most 200 runes, ellipsis included, when longer. `Error()` keeps
the full cause for the logs. A `Compact` interrupted by `Close`, or made after
it, fails with
`ErrResponderClosed` as its cause. The closed and stream-ended texts of a failed
compaction are in the language of `CompactRequest.Session`, English when that
language is unknown.

`oneshot` has no session to compact and does not implement the port. The
manifest flag covers the whole plugin, so for a `oneshot` instance the instance
does not implement `Compactor`. The contract asks the host to refuse a
compaction of a backend that lacks the port.

## History editing

The stream backend also implements `contracts.HistoryEditor`, declared by
`Capabilities.HistoryEditor`, so a compaction stage such as Jev can prune tool
calls without a summary. The claude CLI keeps each session in
`<config>/projects/<project>/<session>.jsonl`, where `<config>` is
`CLAUDE_CONFIG_DIR` from the injected env, then from the environment, then
`~/.claude`. The session id must look like one the CLI writes, so it never
widens the lookup.

`ReadHistory` reads the file as a stream, up to the size it had when it was
opened, and keeps the conversation after the last `compact_boundary`. It walks
`parentUuid` back from the last entry that is not a sidechain, so a branch left
behind by a rewind stays out; the result entries of parallel calls, which hang
off their own `tool_use` entry rather than off the chain, are taken in with it.
The per block assistant entries of one API message are joined back into one
message with its calls and their results, even when the CLI writes a result
between two of them; a user entry with real text ends the message.

An assistant entry the CLI flags with `isApiErrorMessage` is left out, as the
stream leaves its text out: a history has no role for an error, and the stream
reports that error as the failure of its turn, not as a reply. The omitted entry
leaves no placeholder, so when a user entry follows it, two user messages can
sit next to each other in the history.

`PruneHistory` checks every edit first, against the contract and against the
calls of that history, and changes nothing when one fails. It edits only
`message.content`, and only on the lines of that chain: `prune_result` keeps the
first `KeepChars` runes of a result, the last `KeepTail` runes, and a note of
how many runes were pruned between them, while `prune_call` replaces the result
by a note, cuts the long strings of the call input to 200 runes, and refuses a
`KeepTail`. A result that the head and the tail cover whole is left as it is.
Runes are counted, never bytes, and a rune is never split. A result made of
blocks keeps its images, tool references and every other non text block in place
and in order: only the text blocks are rewritten, the head budget runs across
the text blocks in order, the tail budget runs back from the last one, the note
sits in the first text block cut, and text blocks wholly inside the pruned span
are dropped. No entry is added or removed and no `uuid` or `parentUuid` moves,
so the chain stays intact. The new `message.content` is spliced into the raw
line, so the other fields keep their bytes and their key order; only a shortened
call input is encoded again, with its keys sorted. Every other line is copied
byte for byte. A cancelled context stops the read or the rewrite between two
lines and leaves the transcript as it was.

A prune never grows the history and running it twice changes nothing. A result
that already holds a herrscher note, with a head and a tail no longer than the
runes the edit keeps, is left alone by `prune_result`, and a result or an input
is rewritten only when the new one is shorter, so a short result keeps its text
rather than gain a longer note. A result that holds a note is pruned again
without any fragment of that note: the head stops before the first note, the
tail starts after the last one, and the count adds the runes cut now to the
counts of the notes it replaces, so it still gives what is missing from the
original result. A head that meets a note early stays shorter than asked. Every
call counted in `Edited` is shorter after the prune; when no call changes, the
transcript is not written and the live claude keeps running.

When something changes, the live claude process is closed first and the
transcript is read again, so nothing claude writes while it exits is lost. The
new file is staged next to the old one and synced, the old one is kept as a hard
link that costs no copy, the new one is renamed over it and the directory is
synced. Two backups at most stay next to a transcript:
`<session>.jsonl.herrscher-bak` holds the transcript before the first prune and
is never overwritten, and `<session>.jsonl.herrscher-bak.prev` holds it before
the latest prune, replaced by a rename at each later one. The size they keep is
logged at the info level. Removing both backups is safe once the pruned
conversation is trusted.

Backups are hard links, so the transcript must live on a file system that has
them: on exFAT, vfat or some FUSE and SMB mounts the prune stops with
`ErrTranscriptBackup` and leaves the transcript as it was. Staged files carry
their creation time and a random suffix, so two prunes of one session never
write the same file; one left behind by a crash is removed by the first prune
that finds it more than an hour old. A failed sync of the directory after the
rename is logged as a warning: the prune is done, only a crash right after it
could bring the old transcript back.

The next turn respawns claude with `--resume`, which reads the pruned history;
a prune that fails after closing claude keeps the session id, so that turn
still resumes the same session.

Another writer may still hold the session, such as a `claude --resume` run in a
terminal, which appends to the same file. The size, modification time and inode
read are compared again when the prune starts and right before the rename; on
any change the prune stops with `ErrTranscriptChanged`, removes its staged file
and leaves the transcript alone. A write landing between that last check and
the rename is the one case it cannot see: it lands in the backup, not in the
live file.

## Health and limits

`Probe` checks one account without a live instance. It runs `claude auth status`
with the account environment, the profile env merged over the host env. Logged
out is `off`, with the remedy `herrscher account add claude <name>` for a
profile or `claude auth login` for the native account. Logged in is `ok` with
the latency of the check. With `Deep` it also runs one turn of one token on the
model the host names as the cheapest it knows, or on the CLI's default model
when it names none, with no tool: a rate limit is `degraded`, refused
credentials are `down`, a server error is `degraded`, and a missing CLI is
`down`. The first 256 KiB of the output of each command are kept, the rest is
read and dropped, so a longer answer is unreadable and `down`.

`Limits` returns a `LimitReport`. Its `Plan` is the plan name the claude CLI
shows, read from `subscriptionType` and `rateLimitTier` of the same
`claudeAiOauth` entry as the token, in `<config>/.credentials.json`: `max` with
a tier ending in `20x` gives `Ultra`, any other `max`, a tier ending in `5x`
included, gives `Max`, `ultra` gives `Ultra` whatever the tier, `pro`, `team`,
`enterprise` and `free` give their capitalised name, another non-empty value
gets an upper initial, and an empty
value gives an empty plan. A token taken from `CLAUDE_CODE_OAUTH_TOKEN` carries
no plan, so its plan is empty.

The limits come from `GET https://api.anthropic.com/api/oauth/usage` with the
OAuth access token, where `<config>` is the same directory as in the history
section. The backend maps `five_hour`, `seven_day` and the weekly windows of each
model family, whether they come as `seven_day_<family>` or in the `limits`
array, to `contracts.Limit`. The `seven_day_<family>` keys are kept only for the
families of the models the host passes (`ProbeAccess.Models`); other keys such as
`seven_day_oauth_apps` are ignored. A response with no known window returns the
plan alone, with no limits and no error, when the plan is known. A missing,
expired or unusable token, an unreadable body, a 403, a 429 or a 5xx match
`ErrLimitsUnavailable` whatever the plan, and a token the vendor refuses with a
401 matches `contracts.ErrLimitsUnauthorized`. The token is never logged and never put in an error. The
HTTP client has no timeout of its own: its deadline is the context of the
caller.

The endpoint is not a documented API: its shape is the one the claude CLI reads,
and the CLI itself marks it experimental. `Models` on a result event comes from
the `modelUsage` of the result message, one entry per model of the turn.

## Security

Every process this backend starts is a `child.Command` of `herrscher-backend-kit`.
It runs only commands the operator configured: the program name and the
configured arguments of `CLAUDE_CMD`, of the stream command and of the health
probe. Turn content is never the program name. A oneshot turn passes its content
on stdin only, so no turn content reaches argv. The linter does not check this: a
caller that builds the program name from turn content must be refused in review.

## Build and test

```bash
go build ./...
go test ./...
```

Go 1.27.0, depending only on `herrscher-contracts` and
`herrscher-backend-kit`. `stream_live_test.go` is gated behind
`CLAUDE_BACKEND_LIVE=1` and shells out to a real `claude`.

The Windows job runs every test except the ones that need a Unix system: the
approval socket, the fake `claude` written as a shell script, and file modes or
names Windows does not have. A new test runs on Windows unless its name matches
one of the three lists in `.github/workflows/ci.yml`.

## Further reading

- [Herrscher docs](https://github.com/Herrscherd/herrscher-docs), page
  `plugins/backend`
- [contracts](https://github.com/Herrscherd/herrscher-contracts), for the port
  signatures
