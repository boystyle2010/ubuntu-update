# Changelog

## [Unreleased]

## 0.8.26
_Released: 2026-12-26_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.25` ➡️ **`v0.8.26`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.26` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Security:** A damaged `data/auth.json` now blocks every request. It used to switch sign-in off or bring the public sample password back, so a visitor could set a new password and open the terminal. The sign-in page explains how to recover: restore the file, or start with `RESET_AUTH=1` and a new `UPDATE_GUI_PASSWORD`. A file without a password hash counts as damaged.
- **Security:** The first password comes from `UPDATE_GUI_PASSWORD` only. While no password is set, the web page can no longer choose one.
- **Security:** Sign-in, current-password and 2FA attempts are counted before they are checked. 24 attempts sent together used to be checked all at once; now at most 5 are, and the address is locked. The same code sent twice at once signs in once, and only a few password checks run at the same time.
- **Security:** Wrong API tokens are limited too, on their own counter. A dashboard with an old token no longer locks the sign-in page for its address.
- **Security:** Stored password hashes with an empty or short key, or an odd iteration count, are refused. An empty key used to match every password.
- **Fixed:** Files in `data/` are replaced in one step, so a power cut or a killed container leaves the old file or the new one, never half of one. A damaged file other than `auth.json` is kept as `<name>.corrupt`.
- **Fixed:** A refused or failed change of username, password or 2FA leaves the account as it was. The username used to change even when the new password was refused.
- **Fixed:** The update panel no longer restarts its spinner every second. The bar slides without stopping, also while the percent stands still, and keyboard focus stays where it is. Dashboard, reboot and cleanup animations keep running too.
- **Fixed:** Dialogs and Settings fade out when closed. Escape closes only the dialog on top, and also the update and reboot panels. Enter on Cancel cancels.
- **Fixed:** Terminal keys, command chips, code blocks, error boxes, notices, logos and the sign-in page follow the corner style from Settings.
- **Security:** More changes ask for the current password, so a stolen or Home OS session cannot make them: turning on 2FA; saving, deleting or testing a notification channel; Web Push on a device; deleting an API token; turning on the Home OS link or removing its code. In Settings only the schedule, the snapshot and the excluded packages ask. Appearance never does.
- **Security:** A session opened with a Home OS ticket needs the password for any Terminal shell, not only for root. Replacing, removing or turning off the link signs out the other sessions that came in with a ticket.
- **Security:** A Terminal shell belongs to the sign-in session that opened it. Another session cannot list, read, type into or close it, and it ends on sign-out, on expiry or when the password is changed elsewhere. The limit is now 3 shells per session (9 in all).
- **Security:** Terminal suggestions no longer remember passwords typed at a prompt (`sudo`, `ssh`, `passwd`): only a line the terminal shows is kept. The old suggestion history is deleted once, because it may contain such passwords.
- **Fixed:** A Web Push device that could not be registered is no longer shown as on, and a failed delete of a channel or token is reported.
- **Security:** Errors from notification channels no longer contain the address, which holds the Telegram token or the webhook key. They were written to the log, and a read-only API token can read it. Such lines are removed from the saved log; replace the token if other people could see the log.
- **Security:** Notifications follow a redirect only on the same server (or from http to https there) and only when it repeats the message. A redirect used to take the Gotify key to any address. A 301 or 302 is now an error, because it lost the message silently. Link-local addresses are also refused at the moment of connecting.
- **Fixed:** Every command on the host has a time limit: 1 minute for reading facts, 1 hour for snap, services and file clean-up, 4 hours for apt, dpkg and snapshots. A stopped update says so, and the next one repairs dpkg first.
- **Fixed:** A very long output line, or a service that keeps the output open, no longer blocks a command and everything after it.
- **Fixed:** The host cannot be rebooted from the button or the schedule while a clean-up runs. The scheduled reboot tries again every minute inside its window. Once a reboot is accepted, no update or clean-up starts.
- **Fixed:** An unreachable repository is no longer reported as "up to date". Updates found in the other repositories are still listed and announced, with a note that the list may be incomplete.
- **Fixed:** A host job with an unreadable exit code counts as failed, and a slow `systemd-run` no longer starts the same apt command twice.
- **Fixed:** Hold, unhold and preview answer "apt is busy" after 10 seconds instead of hanging during a check or clean-up.
- **Security:** `data/apt-job.json` and `data/side-job.json` are used only when they describe a job of this app. A changed file, for example from a foreign backup, could make the app read and delete any file on the host.
- **Security:** A new username, and turning on 2FA, sign out all other sessions, as a new password already did.
- **Security:** Failed sign-ins fill at most 150 of the 500 activity-log entries, so guessing cannot push the real history out. The log also shows which Home OS user signed in, and a Home OS ticket that ends before it starts is refused.
- **Security:** An API token name with quotes can no longer run script on the page when the token is deleted.
- **Fixed:** Packages installed only for a second architecture (`wine32:i386`) are updated. apt skipped them, because the app left the architecture out. Packages installed for two architectures (`libc6`) are listed and counted once, and no longer get a wrong "not installed by the host" mark.
- **Fixed:** After a failed check nothing is installed from old lists. The automatic check is repeated after an hour and the scheduled update after 30 minutes, instead of a whole interval or day later.
- **Fixed:** The clean-up removes only the unused packages and old snaps that the scan showed. If more packages became unused since, none are removed and the new list is shown. Old logs on other file systems mounted below `/var/log` are left alone.
- **Fixed:** A notification that could not be sent is tried again after 1, 5 and 30 minutes. Web Push sends to 10 devices at a time, and a refused registration no longer removes the device.
- **Fixed:** Saving a channel while another one is deleted no longer overwrites the wrong channel.
- **Fixed:** The "reboot still waiting" time ends with the reboot. The seven-day warning could come right after one.
- **Fixed:** Restarting services no longer ends with "Restart failed" above a full, green list. That restart often restarts Docker and with it this app; the app found the job again and saw it succeed, but never wrote down the result. The panel now shows the true result and the services, and the restart appears in the history.
- **Fixed:** A snap, Livepatch or clean-up job found again after a restart is shown and recorded as what it is, not as a service restart. If the app stopped while the snapshot before an update was being made, it says that the update did not start.
- **Fixed:** After a restart with both an update and a clean-up running on the host, both are followed to their end. The output of a noisy job no longer fills the host's memory.
- **Added:** Settings → Automation: how many btrfs / zfs snapshots made by Ubuntu Update to keep. By default all are kept, as before.
- **Fixed:** Two snapshots within one second no longer get the same name, which failed the second one and stopped its update.
- **Changed:** Tailwind is installed from a lock file, and build and release also check `scripts/`.
- **Changed:** Build and release run `go test -race`.

## 0.8.25
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.24` ➡️ **`v0.8.25`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.25` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** A reboot that comes back is counted as soon as the host answers after a dropped connection, however short the gap. If it still has not answered after 10 minutes, the panel says so.
- **Fixed:** "Tap to see details" on a failed update or repair opens the progress panel.
- **Fixed:** The manual reboot note no longer says the machine is powered off.
- **Fixed:** Uptime used to tell a reboot from a still-running host now comes from /proc/uptime, so a Vietnamese locale does not hide the reset. The pretty text is read in English as well.

## 0.8.24
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.23` ➡️ **`v0.8.24`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.24` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The light on the reboot bar travels at a steady pace and no longer hitches at the end of each pass. The filled part glides instead of stepping.

## 0.8.23
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.22` ➡️ **`v0.8.23`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.23` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The reboot panel fills in step with the percent, with a light sweep on the bar, a pulse on the power icon, and a breath on the step that is running. Connected pops the icon to green, then the panel closes.

## 0.8.22
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.21` ➡️ **`v0.8.22`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.22` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Added:** Kernel & release has a manual reboot. It asks for confirmation first, then uses the same reconnect panel as a required reboot.

## 0.8.21
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.20` ➡️ **`v0.8.21`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.21` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** Reboot opens a progress panel instead of a toast. It shows shutting down, then reconnecting, then "Connected again", and closes itself when the host answers.

## 0.8.20
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.19` ➡️ **`v0.8.20`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.20` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The reboot banner puts how long it has been waiting in parentheses, after the package name.

## 0.8.19
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.18` ➡️ **`v0.8.19`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.19` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The dpkg repair panel uses its own icon and steps (check, finish half-installed packages, fix dependencies). Finishing no longer says "Update complete".

## 0.8.18
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.17` ➡️ **`v0.8.18`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.18` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** A failed install shows the maintainer-script lines, not only "dpkg returned an error code (1)". A kernel or module failure points at the apt log and /boot, not the system journal.
- **Fixed:** The terminal scrolls with a finger on iPhone. A tap focuses it so the keyboard can open.

## 0.8.17
_Released: 2026-12-23_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.16` ➡️ **`v0.8.17`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.17` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** Terminal Paste on iPhone opens the box immediately. It no longer waits for the iPhone Paste button first.
- **Fixed:** That box is a normal field, and it sits just above the keyboard instead of a tall oval in the gap.

## 0.8.16
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.15` ➡️ **`v0.8.16`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.16` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** An empty allow list is no longer assumed when the host uses `Origins-Pattern`, or when the list could not be read. Packages are labeled only when the list is known.
- **Fixed:** A `/* */` comment in apt.conf.d is ignored, so a commented-out `Allowed-Origins` block is not treated as live.
- **Fixed:** The reboot wait is counted from the first time that reboot flag was seen. A later package touching the file no longer resets the clock. After a reboot the new file starts a new count.
- **Fixed:** A release note lists only that release. Later versions were repeating every 0.8 change.

## 0.8.15
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.14` ➡️ **`v0.8.15`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.15` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Changed:** On the update list the warning triangle has no outer frame. The frame stays in the popup.
- **Changed:** The host-skip warning sits on the package name, inside a small button with a crisp amber border. The explanation in the popup is in a frame, with each allowed pocket on its own line.
- **Changed:** "Host will not auto-install" is a yellow warning triangle on the package row. Tap it for the reason. The long label no longer crowds the name.
- **Added:** The host auto-update card shows whether the host reboots by itself. A yellow note names any allowed pocket that skips Ubuntu phasing, or that is not Ubuntu.
- **Added:** If a reboot has been waiting for 7 days, the existing reboot notification is sent once more. It is not repeated every check.
- **Added:** Updating Docker or containerd warns that this page will drop for about a minute. The install keeps running on the host. Automatic and scheduled updates leave those packages for a manual update.
- **Added:** Settings → System shows a read-only card of the host unattended-upgrades: on or off, allowed pockets, and the last run. The app does not change those files.
- **Added:** A package the host will not auto-install (Docker, the regular updates pocket) is marked on the list.
- **Added:** The reboot banner says how long the machine has been waiting.
- **Added:** The phased-updates switch says it only changes apt inside this app.
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.14
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.13` ➡️ **`v0.8.14`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.14` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Changed:** The host-skip warning sits on the package name, inside a small button with a crisp amber border. The explanation in the popup is in a frame, with each allowed pocket on its own line.
- **Changed:** "Host will not auto-install" is a yellow warning triangle on the package row. Tap it for the reason. The long label no longer crowds the name.
- **Added:** The host auto-update card shows whether the host reboots by itself. A yellow note names any allowed pocket that skips Ubuntu phasing, or that is not Ubuntu.
- **Added:** If a reboot has been waiting for 7 days, the existing reboot notification is sent once more. It is not repeated every check.
- **Added:** Updating Docker or containerd warns that this page will drop for about a minute. The install keeps running on the host. Automatic and scheduled updates leave those packages for a manual update.
- **Added:** Settings → System shows a read-only card of the host unattended-upgrades: on or off, allowed pockets, and the last run. The app does not change those files.
- **Added:** A package the host will not auto-install (Docker, the regular updates pocket) is marked on the list.
- **Added:** The reboot banner says how long the machine has been waiting.
- **Added:** The phased-updates switch says it only changes apt inside this app.
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.13
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.12` ➡️ **`v0.8.13`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.13` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Changed:** "Host will not auto-install" is a yellow warning triangle on the package row. Tap it for the reason. The long label no longer crowds the name.
- **Added:** The host auto-update card shows whether the host reboots by itself. A yellow note names any allowed pocket that skips Ubuntu phasing, or that is not Ubuntu.
- **Added:** If a reboot has been waiting for 7 days, the existing reboot notification is sent once more. It is not repeated every check.
- **Added:** Updating Docker or containerd warns that this page will drop for about a minute. The install keeps running on the host. Automatic and scheduled updates leave those packages for a manual update.
- **Added:** Settings → System shows a read-only card of the host unattended-upgrades: on or off, allowed pockets, and the last run. The app does not change those files.
- **Added:** A package the host will not auto-install (Docker, the regular updates pocket) is marked on the list.
- **Added:** The reboot banner says how long the machine has been waiting.
- **Added:** The phased-updates switch says it only changes apt inside this app.
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.12
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.11` ➡️ **`v0.8.12`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.12` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Added:** The host auto-update card shows whether the host reboots by itself. A yellow note names any allowed pocket that skips Ubuntu phasing, or that is not Ubuntu.
- **Added:** If a reboot has been waiting for 7 days, the existing reboot notification is sent once more. It is not repeated every check.
- **Added:** Updating Docker or containerd warns that this page will drop for about a minute. The install keeps running on the host. Automatic and scheduled updates leave those packages for a manual update.
- **Added:** Settings → System shows a read-only card of the host unattended-upgrades: on or off, allowed pockets, and the last run. The app does not change those files.
- **Added:** A package the host will not auto-install (Docker, the regular updates pocket) is marked on the list.
- **Added:** The reboot banner says how long the machine has been waiting.
- **Added:** The phased-updates switch says it only changes apt inside this app.
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.11
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.10` ➡️ **`v0.8.11`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.11` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Added:** Updating Docker or containerd warns that this page will drop for about a minute. The install keeps running on the host. Automatic and scheduled updates leave those packages for a manual update.
- **Added:** Settings → System shows a read-only card of the host unattended-upgrades: on or off, allowed pockets, and the last run. The app does not change those files.
- **Added:** A package the host will not auto-install (Docker, the regular updates pocket) is marked on the list.
- **Added:** The reboot banner says how long the machine has been waiting.
- **Added:** The phased-updates switch says it only changes apt inside this app.
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.10
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.9` ➡️ **`v0.8.10`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.10` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Added:** The terminal key row has a Paste button. The command is inserted and does not run until you press Enter. If the browser will not read the clipboard, a box opens so you can paste there.
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.9
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.8` ➡️ **`v0.8.9`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.9` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The last-check time in the update card sits on its own line, like the host tiles, so the date is no longer cut off.
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.8
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.7` ➡️ **`v0.8.8`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.8` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Changed:** Check for Updates opens a status card instead of a toast. It shows a loading line, then how many updates and security patches were found.
- **Changed:** Dates follow the language: day/month and 24-hour when the app is in Vietnamese, month/day and AM/PM when it is in English.
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.7
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.6` ➡️ **`v0.8.7`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.7` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** Restarting services has its own progress panel. It lists the services being restarted and that the machine stays up, instead of the update steps (download, install, configure).
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.6
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.5` ➡️ **`v0.8.6`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.6` (`sha256:pending`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** The Livepatch status card stays light in light mode. It was see-through over the dark dimmer, so it looked gray next to the white host card.
- **Fixed:** Livepatch Check reads both the client's sentences and its JSON. A kernel that is not covered is shown as that, not as an empty "could not read".

## 0.8.5
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v0.8.4` ➡️ **`v0.8.5`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Go Toolchain:** `go 1.27.5` *(static binary, build image `golang:1.27.5-bookworm`)*
- **Ubuntu Runtime:** `ubuntu:26.04`
- **Go Modules:** none *(standard library only)*

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/ubuntu-update:v0.8.5` (`sha256:bcc7ba60abedc3a61c865f44c9fd36bec28c43baca60705e9c24e265f549a83e`)
- **Latest Tag:** `ghcr.io/boystyle2010/ubuntu-update:latest`

### 🚀 What's Changed
- **Fixed:** Livepatch Check opens at once, then fills in the client's own status: kernel coverage, patch state, version and last check. It no longer waits on Ubuntu Pro or shows only a generic sentence.
- **Fixed:** The last update check on the main page uses a US date (MM/DD/YYYY).
- **Fixed:** The Livepatch check opens in a host-style card. Check and Close match the Dry Run button, and the card shows a loading line while the client is queried.

---

## [v0.8.4] - 2026-12-21

### Changed
- Check opens a status popup with the kernel, the patch sentence, the last check-in and the Ubuntu Pro warning, instead of a one-line toast.
- The Ubuntu Pro warning uses the client's own sentence when Ubuntu Pro sends one, including `description_override`.

## [v0.8.3] - 2026-12-21

### Changed
- The Livepatch row no longer repeats the warning sentence. That note stays under the Ubuntu Pro service, next to Warning.

## [v0.8.2] - 2026-12-21

### Added
- Livepatch has a Check button. It shows whether a new patch is ready, a patch is being applied, or there is nothing to apply.

### Fixed
- Applying Livepatch when the client reports nothing to apply no longer says the update completed. The result names the real state.

## [v0.8.1] - 2026-12-21

### Changed
- The Terminal opens as the machine's normal user, not root. Press Root and enter the Ubuntu Update password again for a root session. Commands that need root are inserted with `sudo`, which asks for the machine account's password.
- Ubuntu Pro shows the warning sentence from `pro status` next to a service in the Warning state, instead of only the word Warning.

### Security
- A Terminal session is not root unless the signed-in user asks for it and enters the current password again.

## [v0.8.0] - 2026-12-21

### Added
- Services that need a restart (`needrestart -b -r l`) are listed, with a button to restart them without rebooting the machine.
- Pending snap refreshes (`snap refresh --list`), with refresh all or one snap.
- Optional snapshot before an upgrade (off by default): Timeshift, or a read-only btrfs / zfs snapshot. If the snapshot fails, the upgrade does not start.
- Ubuntu Pro status for esm-infra, esm-apps and Livepatch. The app never attaches a machine and never accepts an Ubuntu Pro token. If the machine is already attached, Livepatch can be turned on here; if it is already on, pending patches can be applied (`canonical-livepatch refresh`).

### Changed
- New passwords are hashed with PBKDF2-SHA256 at 600,000 iterations. Existing hashes keep the iteration count they were stored with.
- Disk cleanup runs through `systemd-run`, like apt, so a container restart in the middle of autoremove does not break dpkg. `find -delete` reports its real exit code.
- Rotated logs and files in `/tmp` are marked "review" and are not selected by default.

### Security
- Changing the password clears the Home OS link code (it could sign back in as a full session). Existing read-only API tokens are kept.
- Creating a Home OS link code or an API token asks for the current password.
- Session and CSRF cookies are `SameSite=Strict`.
- ntfy, Gotify, webhook and Web Push URLs that point at a link-local address (including `169.254.169.254`) are rejected. Private LAN addresses stay allowed.
- While the public sample password from `docker-compose.yml` is still in use, host-changing actions are refused (upgrade, dpkg repair, hold, reboot, cleanup, terminal, snap refresh, service restart, Livepatch, scheduled updates). Sign-in and changing the password still work.
- Livepatch output is not written to the log when a line looks like a token or other secret. The API accepts only `refresh` or `enable`.

## [v0.7.6] - 2026-12-18

### Added
- Settings → Appearance → Home-screen app → **Allow zoom** (off by default, like Home OS): the home-screen app no longer zooms on pinch, double tap or when a field is focused unless you turn it on.

## [v0.7.5] - 2026-12-18

### Added
- Phased updates: packages Ubuntu is still rolling out to other machines first ("deferred due to phasing") are marked **Phased**. Update All, automatic security updates and scheduled updates skip them, like `apt upgrade` does; updating one package by hand still installs it. Settings → Behaviour → "Include phased updates" turns this off.
- The update progress panel shows when apt is waiting for another program (for example unattended-upgrades) to release the apt lock.

### Changed
- Built with Go 1.27 (Go 1.23 no longer gets security fixes); Web Push encryption now uses the standard `crypto/hkdf` and is checked against the RFC 8291 test vector.
- Runtime image moved to Ubuntu 26.04 LTS; the CSS build uses Node 24.
- The weekly base image check also reports (without applying) a newer Go version or a newer Ubuntu LTS.
- Dry Run now simulates exactly what Update All installs (the same packages, held / excluded / phased ones left out) and shows apt's errors.

### Fixed
- Updates, dpkg repair and Clean Up no longer fail at once with "Could not get lock" when unattended-upgrades or another apt process is running: apt now waits up to 5 minutes for the lock.
- A mirror or network that stops answering can no longer leave "Checking…" stuck forever (and block Hold, Clean Up and Dry Run): `apt-get update` has network timeouts and is stopped after 10 minutes; apt queries are stopped after 3 minutes.
- Fixed unsynchronised access to the last-check and last-failure times used by the automatic checker.

## [v0.7.4] - 2026-12-13

### Changed
- Settings and sheet Back / Close buttons now match OmniDrive: 44px glass circle with a thin rim, bolder vector chevron and X exactly centred; sub-pages show a divider under the title bar.

## [v0.7.3] - 2026-12-13

### Fixed
- Terminal on iPhone: the main page no longer shows through under the keyboard; only the Terminal background is visible.

## [v0.7.2] - 2026-12-13

### Fixed
- Terminal on iPhone: the suggestions and the key bar now sit right above the on-screen keyboard instead of being hidden under it; the quick-command row hides while the keyboard is open to leave room for the shell.
- New fix assistant / "Analyze error" icon (a magnifier with a pulse line), centred properly in its button.

## [v0.7.1] - 2026-12-13

### Added
- Terminal: command suggestions while typing, from the first letter — commands you ran before in this browser first (lines that look like they hold a password / token are never kept), then about 70 common commands with a short description. A tap puts the command on the line; it still needs Enter to run.

## [v0.7.0] - 2026-12-13

### Added
- Terminal: a root shell on the host in the browser (xterm.js, bundled), with quick-command chips (upgradable packages, dpkg repair, disk, memory, failed services, recent errors, containers, Ubuntu Pro…) that are only inserted, never run, and a key bar for phones (Esc, Tab, Ctrl+C/D/L, arrows). Off by default; turning it on asks for the password again, it needs password sign-in, only browser sessions can use it (never API Tokens), every open / close is written to the activity log. Closing the screen keeps the shell; idle shells close after 30 minutes.
- Fix assistant (free, offline): recognises common apt / dpkg / system errors in the Terminal output or a failed update log (interrupted dpkg, apt lock, broken dependencies, full disk or /boot, DNS / network, broken lists, missing repository keys, invalid repositories, wrong clock, file conflicts, failed services, out of memory…), explains them and offers commands to copy or insert into the Terminal. Nothing is sent anywhere.
- Repair an interrupted dpkg in one tap: a banner when dpkg was left half-way, a "Repair now" button on a failed update (`dpkg --configure -a` + `apt-get -f install`), and an automatic repair before the next update.

### Fixed
- Updates no longer leave dpkg "interrupted" when they upgrade Docker: on systemd hosts apt runs in its own transient unit (`systemd-run`), so it finishes even when the Docker restart stops this container; the app reattaches to the job after it restarts and records the result.
- Livepatch showed "Not installed" while it was enabled: the status now comes from `pro status` and `/snap/bin/canonical-livepatch`.
- Typing a wrong current password (changing the password, turning on the Terminal) no longer signs you out.

## [v0.6.2] - 2026-12-13

### Fixed
- The page behind an open sheet or dialog (package details, changelog, update progress, Settings) no longer scrolls, including on iPhone; the scroll position is kept.
- The update progress panel no longer flickers while an update runs: it is built once and only its content changes.

## [v0.6.1] - 2026-12-13

### Added

- Open package details with changelog on tap; fix copy over HTTP

## [v0.6.0] - 2026-12-13

### Added
- Update progress panel: live percent and steps (prepare → download → install → configure → clean up → done) read from apt's status pipe, elapsed time, download size, current package, log viewer; keeps running in the background and resumes after a page reload. The summary shows updated / failed packages, whether a restart is needed, and a plain-language hint for common apt errors (dpkg locked or interrupted, network, disk full). A second update cannot be started while one is running.
- Scheduled automatic updates: security-only or all packages, chosen weekdays and time, optional automatic restart within a time window when the host needs it. Results go to History; a failed run is not retried for 12 hours.
- Notifications: ntfy, Telegram, Gotify, Webhook and Web Push (VAPID + RFC 8291 encryption) for new security updates, finished / failed updates, required restarts, low disk space and new Ubuntu Update versions.
- Sign-in from Home OS with a single-use signed ticket (`hos_…` link code) and an embedded mode (`?embed=homeos`) that follows Home OS colours, theme, glass and corner radius, with a back button; Ubuntu Update can be updated through Home OS → AppManager Pro.
- "All packages" filter listing every installed package (size, section, automatic / manual, held), with a details sheet.
- Package changelogs (with CVE links) in the update confirmation.
- Read-only API Tokens (`uu_…`) for `GET /api/v1/status`.
- Audit log: sign-ins, password / 2FA changes, updates, holds, restarts and settings changes with user and IP.
- 2FA backup codes (10 single-use codes).
- Start screen (splash) when the app opens: animated logo, once per launch, never inside Home OS; switch + Preview in Settings → Appearance.
- New Ubuntu release notice with an upgrade guide (never runs `do-release-upgrade` itself), kernel list, Livepatch status and `/boot` usage warning.

## [v0.5.3] - 2026-12-08

### Fixed
- iPhone: the bottom of the wallpaper now eases into the base colour, so it blends with the strip Safari paints under its floating toolbar (visible seam in Settings).

## [v0.5.2] - 2026-12-08

### Changed
- Wallpapers use a tinted base colour like Home OS / AppManager Pro (e.g. navy `#090f1d` instead of pure black) with glows spread down to the bottom edge, so the page fills the whole screen on iPhone, including the strip behind Safari's floating toolbar.

## [v0.5.1] - 2026-12-08

### Changed
- New app icon (console window + update badge) in the same style as AppManager Pro and OmniDrive; `icons/icon.svg` is the source, PNGs are rendered with `tools/render-icons.js`.
- Pushes to `main` now publish the `edge` image; `latest` is only published by releases.

### Fixed
- Host tiles (kernel / disk / uptime) no longer wrap: short value on one line with a small second line (e.g. `7.0.0-38` / `generic`).
- Redesigned the default-password and reboot-required notices: tinted card, readable text and a full-width action button.
- Home page wallpaper was hidden behind the page background (only black was visible).
- Settings wallpaper did not reach the bottom of the screen behind Safari's toolbar on iPhone.
- Image now carries OCI labels (version, source), so AppManager Pro and other update checkers show the real version instead of `latest`.

## [v0.5.0] - 2026-12-08

### Added
- **Junk Cleaner 2.0:** Background cleanup job with live progress, two new categories (crash reports, disabled Snap revisions), per-item details (e.g. packages `autoremove` will remove) and a confirmation listing exactly what will be cleaned. The **Clean Up** button on the home page now opens the cleaner and shows how much space can be freed.
- **Confirmation dialogs:** Glass confirm dialogs with a "This will…" list for upgrade all / upgrade one, hold / unhold, reboot, cleanup, password change, disabling 2FA, logout and closing Settings with unsaved changes.
- **Appearance:** Any accent color with a hex code field, 5 wallpapers, glass blur and surface opacity sliders, Dark / Light / Auto theme.
- **About page:** App update card (current vs latest, release notes, check now), server info, links and license.
- **Default password warning** on the home page when the sample password from `docker-compose.yml` is still in use.
- `TRUSTED_PROXIES` environment variable for running behind a reverse proxy.

### Changed
- Redesigned UI to match Home OS / AppManager Pro: stronger glass, consistent rounded corners in Settings, Settings with a draft + save bar, solid PWA status bar in the same color as the header.
- Login page redesigned with the shared design system and a 6-cell OTP input (paste, autofill, auto-submit, countdown).
- Tailwind CSS is compiled at image build time (no CDN); QR code library is bundled.
- Release changelog generation groups conventional commits and no longer writes placeholder sections.

### Removed
- "Calm background" setting.

### Fixed
- Brute-force lockout never triggered after 5 failed sign-ins.
- Cleanup button on the home page was not connected to the junk cleaner.

### Security
- Only trust `X-Forwarded-For` / `X-Forwarded-Proto` from `TRUSTED_PROXIES` (lockout could be bypassed by spoofing the header).
- Reject cross-site state-changing requests (Origin / Sec-Fetch-Site check), add Content-Security-Policy, COOP, CORP and HSTS (over HTTPS).
- Limit OTP guesses to 3 per sign-in ticket; wrong current-password checks count toward the lockout.
- `apt-get install` for single packages uses `--only-upgrade` so the UI cannot install new packages.
- Validate app update links and release notes from GitHub; no directory listing for static files.

## [v0.4.0] - 2026-12-08

Disk & Junk Cleaner, PBKDF2-SHA256 credential management, and 2FA OTP authentication.

### Added
- **Disk & Junk Cleaner:** Inspect host disk usage (used, free, percentage) and selectively clean 5 safe categories (APT cache, unused `autoremove` packages, systemd journal logs, old rotated logs, and stale `/tmp` files) with freed-space reporting.
- **Account Management:** Change username and password directly in **Settings → Security & Login**, persisted to `data/auth.json` (with `RESET_AUTH=1` recovery support).
- **Two-Factor Authentication (2FA OTP):** Standard RFC 6238 TOTP support with client-side QR code setup, secret key copy, replay protection, and a 2-step OTP flow on `/login`.

### Security
- **Encrypted Passwords:** Switched password storage to **PBKDF2-HMAC-SHA256** (210,000 iterations + 16-byte random salt) and automatically revoke other active sessions when the password is changed.

### Fixed
- Removed the left border line on mobile in the Settings drawer and updated the English language flag to the US flag.
- Blended top/bottom background edges on `/login` with the iOS status bar and reset scroll position to top when navigating to Settings sub-pages.

## [v0.2.0] - 2026-12-07

### Added
- Dedicated iOS Liquid Glass login page (`/login`) with HttpOnly session cookies, CSRF protection, and brute-force rate limiting.
- Redesigned iOS Liquid Glass UI across dashboard, settings drawer, and app icon.

### Fixed
- Unified Vietnamese / English translations across UI, history, disk info, and settings.
- Hardened APT package validation against argument injection and added `dpkg` execution lock.

## [v0.1.0] - 2026-12-07

### Base images
- Update golang base image `1.23-bookworm` -> `1.23.12-bookworm`

### Added
- Initial Go + Tailwind CSS 4 release with Host Mode (`nsenter`), CasaOS support, PWA, and EN/VI settings.
