# Atlas Panel v0.1.0-preview.1

[Türkçe](preview-0.1.0.tr.md)

Your entire Linux server. One simple dashboard.

Use a disposable x86-64 Linux VM with systemd and Landlock ABI 3 or newer on a private network. Keep real credentials and production data off the test VM.

## Install the preview package

Keep the archive and its matching checksum together. On the Linux VM, verify the download before running the installer. If verification fails, stop.

```sh
sha256sum -c atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256 &&
tar -xzf atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz &&
cd atlas-panel-0.1.0-preview.1-linux-amd64 &&
./dist/atlas-panel version &&
sudo bash scripts/install.sh
```

In a private terminal, run `sudo cat /run/atlas-panel-setup/setup.token`. Open the VM's HTTPS address on port 2024 and create the first administrator. The code expires after 15 minutes. If setup is unfinished, restart the panel to issue a fresh code. Never paste the code into a report.

## What to try

1. Check CPU and memory on the dashboard.
2. In root mode, stop a disposable test service. Check that it stays listed as inactive.
3. Find the event in the activity log, preview Undo and restore the service. Confirm it runs again.

Use separate accounts. Full recovery onto an empty server and concurrent root sessions still need review. Undo cannot substitute for a backup. Report problems with the revision from `REVISION`, your Linux distribution, steps and expected result. Follow `SECURITY.md` for sensitive findings.

## Build from source

From a clean checkout of the intended revision, run `bash scripts/package-preview.sh` with Go 1.26.12 or newer, Git, Bash, tar and govulncheck on PATH. The script scans source and the Linux amd64 executable, then writes the archive and SHA256 file under `dist/`. The digest checks file integrity. It does not authenticate the publisher.
