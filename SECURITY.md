# Security Policy

## Supported versions

| Version | Supported |
|---|---|
| 1.0.2 | Yes |
| 1.0.1 and older | No |

Only the latest Linux release receives security fixes.

## Reporting a vulnerability

Do **not** open a public issue for a security problem.

Use GitHub's private vulnerability reporting:

1. Open the repository on GitHub.
2. Open the **Security** tab.
3. Click **Report a vulnerability**.
4. Describe the problem, the affected version, the steps to reproduce it and the impact you expect.

Include the affected file or component when you know it (for example `Linux/appimage/AppRun`, `Linux/appimage/install-udev.sh`, `install_linux.sh`, `Source/hub/main.go`, `Source/control_server.go`).

Remove passwords, tokens, private keys and personal paths from logs before you attach them.

## What is in scope

- The AppImage launcher (`Linux/appimage/AppRun`) and the bundled files.
- The udev installation helper (`Linux/appimage/install-udev.sh`) and the `pkexec` / `sudo` calls.
- The source installer and uninstaller (`install_linux.sh`, `uninstall_linux.sh`).
- The local Unix control socket protocol in `Source/hub/` and `Source/control_server.go`.
- Permission handling, socket file modes and temporary files created by the project.

## What is out of scope

- Vulnerabilities in BeamNG.drive, the BeamNG Lua mod, the Linux kernel or the `hid-playstation` driver.
- Vulnerabilities in third-party libraries that are not modified by this project (Qt, ICU, libopus, Go standard library). Report those to the upstream project.
- Problems that need local root access or a modified system policy.
- Physical controller firmware behaviour.

## Response

Reports are handled on a best-effort basis. You will get an answer when the report is reviewed. If a fix is released, the advisory and the release notes will credit you unless you prefer to stay anonymous.
