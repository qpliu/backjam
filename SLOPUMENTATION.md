# Backjam configuration and operation

Backjam connects to a Jamulus server and streams MP3 audio in response to
chat commands. It also connects additional Jamulus clients when stems are
configured, allowing stems to be sent as separate Jamulus channels.

Only MP3 files are supported.

## Build and run

```bash
go build
./backjam                 # use all defaults
./backjam config.toml     # use a configuration file
```

The configuration file is optional. Pass it as the only command-line argument.

## Main configuration

Create a TOML file such as:

```toml
Server = "localhost:22124"
Dir = "./music"
Users = ["alice", "bob"]

[Defaults]
Bar = 4
Volume = 45
PitchShift = 0

[Defaults.Stems.vocals]
Volume = 70

[[ClientConfigs]]
ClientName = "backjam-bot"
InstrumentID = 0

[[ClientConfigs]]
ClientName = "backjam-bot:bass"
InstrumentID = 5
StemNames = ["bass"]

[[ClientConfigs]]
ClientName = "backjam-bot:drum"
InstrumentID = 1
StemNames = ["drums"]

[[ClientConfigs]]
ClientName = "backjam-bot:vox"
InstrumentID = 10
StemNames = ["vocals"]
```

### Main settings

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `Server` | string | `localhost:22124` | Jamulus server address in `host:port` form. |
| `Dir` | string | `./music` | Directory containing audio and track TOML files. Relative paths are resolved from the process working directory. |
| `Users` | array of strings | `[]` | Jamulus usernames allowed to control the bot. An empty or omitted list allows every user. |
| `Defaults` | table | shown below | Values used when a track does not specify them. |
| `ClientConfigs` | array of tables | shown below | Jamulus clients used for the main mix and stems. |

The default configuration provides one full-mix client and three stem
clients:

- `backjam-bot`, instrument 0
- `backjam-bot:bass`, instrument 5, stem `bass`
- `backjam-bot:drum`, instrument 1, stem `drums`
- `backjam-bot:vox`, instrument 10, stem `vocals`

The first `ClientConfigs` entry is the control and chat client. Its
`ClientName` is also excluded from the authorization check.

### Default track settings

These can be supplied under `[Defaults]`:

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `Bar` | integer | `4` | Beats in a bar for tracks that do not set `Bar`. |
| `Volume` | integer | `45` | Initial whole-track volume percentage. |
| `PitchShift` | integer | `0` | Initial pitch shift in cents. |
| `Stems` | table | vocals volume 70 | Default volume by stem tag. |

The default `[Defaults.Stems.vocals]` volume is 70. A stem volume of 0 means
100 in live stem-volume state; a negative volume means muted. If no default
exists for a stem, its initial volume is 100.

## Audio and track structure

Backjam scans `Dir` recursively and watches for changes when `.l` is used.
It recognizes:

- a bare `.mp3` file, such as `music/song.mp3`
- an `.mp3` file plus a same-named `.toml` file
- stem `.mp3` files in a same-named directory

The part of the path relative to `Dir`, without the `.mp3` or `.toml`
extension, is the track name. Use that name with `.f`, `.p`, and `.l`.
For example:

```text
music/
├── song.mp3
├── set/
│   ├── opening.toml
│   └── opening.mp3
└── album/
    ├── anthem.toml
    └── anthem/
        ├── bass.mp3
        ├── drums.mp3
        ├── other.mp3
        └── vocals.mp3
```

Track names in this layout are `song`, `set/opening`, and `album/anthem`.

### Bare MP3 track

A file named `music/song.mp3` needs no TOML configuration:

```text
.p song
```

Its whole-track volume and bar count come from `[Defaults]`.

### Track TOML file

Place configuration beside or alongside the track. For `music/song.toml`,
the default audio filename is `music/song.mp3`.

```toml
AudioFileName = "song.mp3"
Description = "Song - Artist"
Tempo = 120
Bar = 4
Bars = { "8" = 3, "16" = 6 }
StartOffsetMs = 250
Volume = 45
PitchShift = 0

CountIn = 4
CountInSilent = 1
CountInOffsetMs = 100

[[ChatMessages]]
Tag = "intro"
Text = "Intro"
Bar = 1

[[ChatMessages]]
Tag = "verse"
Text = "Verse"
Bar = 5

[[ChatMessages]]
Tag = "chorus"
Text = "Chorus"
Bar = 9
```

### Track settings

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `AudioFileName` | string | same path as the TOML with `.mp3` | MP3 path relative to `Dir`. |
| `Description` | string | empty | Text sent by `.f`, `.p`, and `.p [file]` when the track starts or is selected. |
| `Tempo` | integer | 0 | BPM used for bar offsets, chat timing, count-in timing, and `.bpm`. |
| `Bar` | integer | from `Defaults.Bar`, normally 4 | Default beats per bar. |
| `Bars` | table of floats | empty | Number of beats in a bar at a specific bar boundary. |
| `StartOffsetMs` | integer | 0 | Offset added to every marker, chat-message, and playback-marker calculation. |
| `Volume` | integer | from `Defaults.Volume`, normally 45 | Initial whole-track volume percentage. |
| `PitchShift` | integer | 0 | Initial pitch shift in cents. |
| `CountIn` | integer | 0 | Number of metronome clicks before playback. Positive values enable the count-in. |
| `CountInSilent` | integer | 0 | Number of initial count-in clicks to leave silent. |
| `CountInOffsetMs` | integer | 0 | Delay before the first count-in click. |
| `ChatMessages` | array of tables | empty | Bar-synchronized chat messages. |
| `Stems` | table | empty | Stem MP3 paths and volumes. |
| `Redirect` | string | empty | Load another track TOML instead of this file. |

### Bar and marker timing

`Bar` is the number of beats in an ordinary bar. A bar offset is calculated as:

```text
StartOffsetMs + sum(beats in the preceding bars) * 60000 / Tempo
```

Use `[Bars]` to change a bar's length. The key is a bar number and the value
is its number of beats:

```toml
[Bars]
"4" = 3
"8" = 6
```

This changes the duration used for the following bars. If it is clearer for
your file, inline-table syntax is equivalent:

```toml
Bars = { "4" = 3, "8" = 6 }
```

For each `ChatMessages` entry:

- `Tag` is the marker name.
- `Text` is the chat message sent while the track plays.
- `Bar` is the 1-based bar number.

For chat messages to be scheduled, `Tempo` must be positive. Messages at
bars earlier than a play marker are omitted.

Example:

```toml
[[ChatMessages]]
Tag = "solo"
Text = "Guitar solo"
Bar = 17
```

After selecting or playing the track, `.m solo` starts at bar 17. `.m 17`
does the same with a numeric bar.

### Count-in

Set `CountIn` to a positive number to enable the count-in for a track:

```toml
CountIn = 4
CountInSilent = 1
CountInOffsetMs = 100
Tempo = 120
```

The count-in is only used when the track is started at its beginning, the
selected count-in setting is on, and `Tempo` is positive. `.ci on` and
`.ci off` toggle it for the current session.

### Stem MP3 files

Backjam determines stems in two ways.

#### Same-named directory

For `music/album/anthem.toml`, place stem MP3 files in
`music/album/anthem/`. Each filename becomes a stem tag:

```text
music/album/anthem/drums.mp3
music/album/anthem/bass.mp3
music/album/anthem/vocals.mp3
```

The stem tag is the filename without `.mp3`.

#### Explicit table

Declare stems in the track TOML:

```toml
[Stems.drums]
AudioFileName = "mix/drums.mp3"
Volume = 100

[Stems.bass]
AudioFileName = "mix/bass.mp3"
Volume = 80

[Stems.vocals]
Volume = 70
```

`AudioFileName` is relative to `Dir`. If it is omitted, backjam looks for
`<track-directory>/<stem-tag>.mp3`.

`Volume` controls the stem's initial percentage. Use 0 or omit it to get the
configured default stem volume, or 100 when no default is configured.
Negative stem volumes mute that stem.

Assign stem tags to Jamulus clients with `StemNames` in `ClientConfigs`.
The first client receives any stems not assigned to a named stem client.
Unassigned stems are mixed into that client. Stems assigned to the same
channel are mixed together.

### Redirects

A TOML file can redirect to another track TOML:

```toml
Redirect = "another-track"
```

`Redirect` is resolved relative to `Dir`; `.toml` is appended by the loader.
Backjam follows at most ten TOML redirects and rejects cycles or chains that
end at a redirect.

## Jamulus chat control

Control backjam by sending a chat command to the Jamulus server. Commands are
case-sensitive and are read by the first (main) client.

An empty `Users` list allows all Jamulus users. If `Users` is non-empty, the
sender must exactly match one of the listed usernames.

Backjam ignores chat from the main client's own name. It does not treat the
stem client names as the sender filter.

### Commands

| Command | Meaning |
| --- | --- |
| `.bpm [bpm]` | Set playback speed in beats per minute. Requires a positive track `Tempo`. |
| `.ci on`, `.ci off`, `.countin on`, `.countin off` | Turn the count-in on or off for the current session. |
| `.f`, `.file` | Show the current track description. |
| `.f [file]`, `.file [file]` | Select a track without starting it. |
| `.l [prefix]`, `.ls [prefix]`, `.list [prefix]` | Rescan and list tracks/directories. Omit the prefix to list all immediate items. |
| `.m` | Show marker tags for the selected track and mark the currently selected one. |
| `.m [marker]`, `.marker [marker]` | Select a tag or 1-based bar number as the start marker. |
| `.p`, `.play` | Play the selected track from the beginning or selected marker. |
| `.p [file]`, `.play [file]` | Load and play a track. |
| `.p @[marker]`, `.play @[marker]` | Play the selected track starting at a marker tag or bar number. |
| `.ps [cents]`, `.pitch [cents]`, `.pitchshift [cents]` | Set pitch shift in cents. |
| `.s`, `.stop` | Stop playback. |
| `.sp [speed]`, `.speed [speed]` | Set playback speed directly as a percentage. |
| `.st`, `.stem`, `.stems` | List current stem volumes. |
| `.st [stem] [volume]` | Set a stem volume percentage. |
| `.v [volume]`, `.volume [volume]` | Set whole-track volume percentage. |
| `.x`, `.disconnect` | Disconnect backjam and stop the process. |
| `.?`, `.h`, `.help` | Print the command help in Jamulus chat. |

Arguments and track names are split at the first space. For `.l`, globs and
prefixes are supported. Examples:

```text
.ls
.ls set/
.l 202*
.f album/anthem
.p album/anthem
.m chorus
.p @chorus
.bpm 128
.sp 100
.ps 100
.v 60
.st vocals 70
.s
.x
```

For `.l [prefix]`, relative prefixes match tracks immediately below the
prefix. Prefixes beginning with `/` are interpreted as `*/` and multiple
`/` at the beginning are intepreted as multiple `*/`, so `//vocals`
would be interpreted as `*/*/vocals`, which, given the above example file
structure, would match `album/anthem/vocals.mp3`. Matching falls back
to a case-insensitive search and then a wildcard suffix if needed.

### Playback details

- `.p [file]` and `.f [file]` use file matching; an exact name or unique
  case-insensitive/prefix match is required.
- `.p` with no filename continues from the selected marker or selected bar.
- `.p @[marker]` does not change the selected marker, but does set the
  starting offset for that play.
- `.p` sends the description after playback successfully starts.
- `.ps 100` uses pitch-shift cents: 100 cents is one semitone.
- `.sp 50` plays at half speed; `.sp 200` plays at double speed.
- `.bpm [bpm]` is equivalent to
  `speed = round(100 * requested BPM / selected track Tempo)`.
- `.st [stem] [volume]` changes only a stem tag that is present in the
  selected track.
- `.v [volume]` changes the whole track immediately.
