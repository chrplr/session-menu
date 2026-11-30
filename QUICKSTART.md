# session-menu: quick start

This page installs session-menu and runs it on an example project, in a few minutes. The
[README](README.md) explains everything else.

session-menu is a terminal program. Start it from a terminal (on Windows, PowerShell or the Command
Prompt), not by double-clicking it.

## 1. Install session-menu

### Ready-to-run program

Download the archive for your system from the
[releases](https://github.com/chrplr/session-menu/releases) (`<version>` is the release, e.g. `v0.6.0`):

| System | Archive |
|---|---|
| Linux (x86-64) | `session-menu_<version>_linux_amd64.tar.gz` |
| Windows (x86-64) | `session-menu_<version>_windows_amd64.zip` |
| macOS, Apple silicon (M1…) | `session-menu_<version>_macos_arm64.tar.gz` |
| macOS, Intel | `session-menu_<version>_macos_amd64.tar.gz` |

Then put the program in a folder of the PATH.

Linux and macOS:

```
tar xzf session-menu_<version>_linux_amd64.tar.gz      # or the macos archive
sudo install -m 755 session-menu_<version>_linux_amd64/session-menu /usr/local/bin/
```

(Without `sudo`, copy it into `~/.local/bin` or another folder of your PATH.)

On macOS, the program is not signed, and macOS refuses to run a program downloaded with a web browser
("cannot be verified"). Before the `install` line, remove the quarantine mark:

```
xattr -d com.apple.quarantine session-menu_<version>_macos_arm64/session-menu
```

Windows (PowerShell):

```
Expand-Archive session-menu_<version>_windows_amd64.zip -DestinationPath .
```

This gives `session-menu.exe`, in the folder `session-menu_<version>_windows_amd64`. Move it into a
folder of the PATH, or run it with its full path.

### With Go

If [Go](https://go.dev/dl/) is installed:

```
go install github.com/chrplr/session-menu@latest
```

This installs `session-menu` in `~/go/bin` (`%USERPROFILE%\go\bin` on Windows), which must be in the
PATH.

### Check

```
session-menu -version
```

prints the version, e.g. `session-menu v0.6.0`.

## 2. Get the example projects

The archives hold only the program. The example projects are in the source repository. Clone it:

```
git clone https://github.com/chrplr/session-menu
```

or, without git, download
[its ZIP](https://github.com/chrplr/session-menu/archive/refs/heads/main.zip) and unpack it (the
folder is then `session-menu-main`).

## 3. Run the demo

### Linux and macOS

The example project `project1` has dummy bash and Python scripts, and nothing to build. It needs
`bash` and `python3`, which these systems have.

```
cd session-menu/project1
session-menu
```

The menu lists the two sessions of `project1/sessions/`: `pilot` and `sub-001_sess-01`.

1. Select `sub-001_sess-01` with the arrow keys and press Enter. The *Subject ID* field is already
   `001`: it comes from the file name.
2. Press TAB to go to the list of runs, then Enter to start the first one. The menu leaves the
   screen, prints the command line, and runs the program, which prints its arguments and waits for
   Enter.
3. Press Enter. The menu comes back: the run is marked `✓`, and the cursor is on the next one. Run a
   second one the same way.
4. Press `q` to quit, and start `session-menu` again, then open `sub-001_sess-01`. The two runs are
   still marked `✓`, and the cursor is on the third: the menu read the marks back from its log,
   `session-menu-log.csv`, in the project folder (or in the folder passed as argument to `-logs-dir`).
5. Press Esc to go back to the sessions, and open `pilot`. Its third run, `task.py --run 1 --fail`,
   fails on purpose: the menu shows the exit code, waits for Enter, and marks the run `✗ exit 2`.
   The cursor stays on it, to run it again.

`q` quits, from any list. Ctrl-C stops the running program, not the menu.

### Windows

The scripts of `project1` are bash scripts, which do not run on Windows. Use `project2` instead: two
Python scripts and a Go program. It needs [Python](https://www.python.org/downloads/) 3.11 or later,
and [Go](https://go.dev/dl/) to build the Go program:

```
cd session-menu\project2
go build -C go-task -o ../bin/ .
session-menu
```

Then follow the steps above, with the session `sub-001_sess-01`. In `pilot`, the run that fails on
purpose is `task_b.py --fail`. Without `bin\go-task.exe`, the menu refuses to open the sessions, and
says which program is missing: it checks every program before the session starts.

## 4. See what a session runs, without running it

```
session-menu -print sessions/sub-001_sess-01.txt
```

prints the command lines, in order, e.g. for `project1`:

```
# subject: 001
.../project1/bin/check_setup.sh -s 001
.../project1/bin/task.py -s 001 --run 1
.../project1/bin/task.py -s 001 --run 2
.../project1/bin/questionnaire.sh 001
```

Compare with the session file, `sessions/sub-001_sess-01.txt`:

```
check_setup.sh
task.py --run 1
task.py --run 2
!questionnaire.sh {subject}
```

`-s 001` comes from `command_line_args.txt`, which gives arguments to every program, except on
the lines starting with `!`. `{subject}` is replaced by the Subject ID.

## Next steps

- Make your own project folder: a `sessions/` folder with your session files, and a `bin/` folder
  with your programs. See [The project folder](README.md#the-project-folder) and
  [Session files](README.md#session-files).
- If you already have shell scripts, they can be session files as they are: see
  [Session files that are shell scripts](README.md#session-files-that-are-shell-scripts).
- [Arguments common to every program](README.md#arguments-common-to-every-program),
  [the keys of the menu](README.md#use), [the log](README.md#log) and
  [the options](README.md#options).
- The example projects are described in
  [project1/README.md](https://github.com/chrplr/session-menu/blob/main/project1/README.md) and
  [project2/README.md](https://github.com/chrplr/session-menu/blob/main/project2/README.md).
