# CutSidecar

Unofficial PaperCut Client.

Experimental Go/Fyne desktop client for PaperCut MF. The current prototype supports a tray menu, HTTPS connection, polling, username/password authentication, personal-account print confirmation and cancellation, and message, text and choice dialogs. It is not yet a replacement for the official client.

**Do not use it for production printing yet.** Shared-account, advanced, manager, charge-rate and HTML-form dialogs are not implemented. Polling may consume events intended for another client with the same identity; do not run it alongside the official client or while print jobs are pending.

## Run on Linux

Install Go, GCC and Fyne's Linux development libraries, then:

```sh
go run .
```

Enter the server HTTPS origin (for example `https://print.example.com`) and client identity from the existing PaperCut configuration, then select Connect. On later launches the client connects automatically. It opens the sign-in form when requested by the server or required by its startup configuration; use the Sign in button to authenticate manually. Closing the window hides it in the tray; use Quit in the tray menu to exit. On Linux, CutSidecar supports both StatusNotifier and X11 XEmbed trays such as IceWM. Click the X11 tray icon to show the window; use the Quit button to exit. If neither tray is available, closing the window exits the app.

Existing settings from `paperwing/config.json` are read if the new configuration does not exist; they are saved under the new name when updated.

On first launch, enter the HTTPS server and client identity and select Connect. CutSidecar saves these settings on Connect and fills them in on subsequent launches. Disconnect to edit them. The file is `cutsidecar/config.json` under the operating system's user configuration directory: `$XDG_CONFIG_HOME` (normally `~/.config`) on Linux, `~/Library/Application Support` on macOS, and `%AppData%` on Windows.

Options: `-server https://print.example.com -user Guest-User`. Supplied options override saved values; selecting Connect saves the displayed values.

Basic connection, authentication-policy and server-event logs go to stderr by default. Use `./cutsidecar -v` or `CUTSIDECAR_LOG=debug ./cutsidecar` for XML-RPC method names and timings. Logs do not include request parameters, passwords or document names. `Connected` means the server is reachable; it does not establish that the user is authenticated.


The client checks TLS certificates and refuses HTTP or redirects. Passwords are sent only to the configured HTTPS server and are not saved. The last successful login name is saved for convenience; the password must still be entered when the server requests it. CutSidecar does not start automatically with the operating system.

## Terminal client

Build the standalone terminal client with `CGO_ENABLED=0 go build -tags cli -o cutsidecar-cli .`, then run:

```sh
./cutsidecar-cli
```

The CLI shares server, client identity and remembered login with the GUI. On first use it asks for missing settings. It connects automatically and handles server authentication requests, supported print confirmations and dialogs in the terminal. The sign-in prompt defaults to the last successful LDAP login, or the configured client identity if no login has been saved. The password is read without echo and requires an interactive terminal. Press Ctrl-C to exit.

Use `./cutsidecar-cli -login` to request sign-in immediately, including when the server does not request it on startup. Options `-server`, `-user`, `-v` and `CUTSIDECAR_LOG=debug` work as in the GUI. Do not run both clients at once with the same identity: they can consume each other's events. Unsupported print and dialog types stop the CLI with an error.

## Research

The installed PaperCut MF 22.1.3 build 66961 uses XML-RPC at `/rpc/clients/xmlrpc`. Client identity parameters are the configured username, machine name, and comma-separated local IP addresses. `client.getPendingActions` long-polls with timeout and action-info level; the server can request authentication, messages, print jobs, balance updates or dialogs. `client.authenticateUser` adds the login, password and preferred lifetime in seconds and returns a structure containing `success`, `error-msg` and `realname`.

Simple confirmation jobs with only personal-account charging can be approved or cancelled. Message, text and choice dialogs return their selected button and input. Unsupported modes and processing errors stop polling and show an error; they are not silently approved. Shared-account selection, advanced and manager popups, charge rates and HTML-form dialogs need implementation. No real-server interoperability, macOS or Windows testing has been done yet.

## CI builds

GitHub Actions builds the GUI and terminal clients for Linux amd64, Windows amd64, and macOS arm64 on pushes and pull requests. Download the corresponding artifact from a successful run under the repository's Actions tab. Version tags starting with `v` also publish the binaries as ZIP files on the GitHub Releases page. These are standalone binaries; macOS builds are not packaged as an app bundle or signed.
