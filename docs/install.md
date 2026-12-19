# Install Atlas Panel on a Linux VM

[Türkçe](../KURULUM.md)

**v0.1.0-preview.1 · Linux x86-64 · systemd**. Use a fresh, disposable VM reachable over SSH on your private network. You do not need a VPN on the same private network. If you are elsewhere, an existing VPN can provide access to that network. Keep production data and real credentials off it. Take a VM snapshot before installing. The browser can run on a Mac, Windows or Linux computer. Only the server runs Atlas.

## 1. Connect from your computer

**On the VM**, sign in with a Linux account that can use sudo. SSH access must be enabled. Run these commands in the VM terminal to find your username and IP addresses.

```sh
whoami
hostname -I
```

**On your own computer**, open a new terminal. Replace `USERNAME` with the output of `whoami` and `SERVER_IP` with the VM’s private IP address reachable from your computer. Keep the `@` between them. For example, if your username is `deniz` and the address is `192.168.56.10`, the command ends in `deniz@192.168.56.10`.

```sh
ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:12024:127.0.0.1:2024 USERNAME@SERVER_IP
```

1. If asked to confirm the host on first connection, verify the SSH host key fingerprint against the VM console. If it matches, type `yes` and press Enter.
2. **At the `password:` prompt, type the password for your Linux account on the VM and press Enter.** No characters or asterisks appear as you type. SSH key authentication may skip the account password prompt.
3. When the shell opens, run `whoami` and `hostname`. Check that the username and machine name match the intended server.

Keep this session open. It forwards port 12024 on your computer to port 2024 inside the VM. Run the remaining commands in this SSH session. No public firewall rule for either port is needed.

## 2. Check the VM

```sh
uname -m
ps -p 1 -o comm=
sudo -v
sudo ss -ltn 'sport = :2024'
command -v bash curl tar sha256sum openssl
```

Expect **x86_64**, **systemd**, no listener on 2024 and a path for every tool. Install missing utilities with your distribution’s package manager. The installer also uses standard Linux account management tools. File workspaces need **Landlock ABI 3+** enabled in the guest kernel. These commands do not test Landlock.

**If port 2024 is busy** — A header alone means this check found no listener. If you see a `LISTEN` row, identify the process before step 3.

```sh
sudo ss -ltnp 'sport = :2024'
systemctl is-active atlas-panel atlas-panel-helper
```

Read the `Process` column. The second command reports the panel and helper states, in that order.

- If `atlas-panel` is listening, skip the fresh install. Check the installed version with `/usr/local/bin/atlas-panel version`. Follow the upgrade section only if you intend to upgrade. To test a fresh installation, choose a VM without Atlas.
- If another process is listening, leave it running and use a test VM with port 2024 available.
- `*:2024` indicates a wildcard listener. An SSH tunnel does not restrict access to an existing listener. The fresh installation in this guide listens only on `127.0.0.1:2024`.

## 3. Download and verify

The [release package](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1) contains the executable and installer. Go is optional. Use **3A** if the VM can reach GitHub. If the connection fails (for example, `curl: (7)`), use **3B**. Only one method is needed.

### 3A. Download directly on the VM

Run in the SSH session. On success, skip 3B and check the expected output below.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
url=https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1
work=$(mktemp -d) &&
cd "$work" &&
curl -fLSsO "$url/$pkg.tar.gz" &&
curl -fLSsO "$url/$pkg.tar.gz.sha256" &&
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
./dist/atlas-panel version
```

### 3B. Transfer from your computer over SSH

**1. In the existing SSH session on the VM**, create an empty directory. Copy the printed path and leave this session open.

```sh
work=$(mktemp -d) && cd "$work" && pwd
```

**2. In your computer’s browser**, download both files into the same folder. Keep the original names and leave the archive compressed.

- [atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz](https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1/atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz)
- [atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256](https://github.com/s222-5/atlas-panel/releases/download/v0.1.0-preview.1/atlas-panel-0.1.0-preview.1-linux-amd64.tar.gz.sha256)

**3. Open a new terminal tab on your Mac or Linux computer.** Replace `USERNAME@SERVER_IP` with your SSH login and address. Replace `/tmp/tmp.ABC1234567/` with the directory printed in step 1, including a trailing slash. Adjust the Downloads path if needed.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
cd "$HOME/Downloads" &&
scp "$pkg.tar.gz" "$pkg.tar.gz.sha256" USERNAME@SERVER_IP:/tmp/tmp.ABC1234567/
```

If prompted, enter your Linux account password on the VM. Characters stay hidden as you type. Wait for both files to transfer successfully before continuing.

**4. Return to the original SSH tab.** Verify and extract the package in the temporary directory.

```sh
pkg=atlas-panel-0.1.0-preview.1-linux-amd64
sha256sum -c "$pkg.tar.gz.sha256" &&
tar -xzf "$pkg.tar.gz" &&
cd "$pkg" &&
./dist/atlas-panel version
```

### Expected output for both methods

Look for **OK** and **atlas-panel 0.1.0-preview.1**. Stop on any error or mismatch. The checksum detects corruption. It cannot authenticate the publisher. Stay in the extracted directory.

## 4. Install for SSH access

The default configuration listens on all interfaces. Set a loopback address **before the first start**. This command refuses to overwrite an existing config.yaml. If it stops, inspect the existing installation before proceeding.

```sh
sudo install -d -m 0755 /etc/atlas-panel &&
sudo bash -C -c 'echo "listen_addr: 127.0.0.1:2024" > /etc/atlas-panel/config.yaml' &&
sudo bash scripts/install.sh
```

The installer preserves this file, creates the atlas-panel system account, installs the binary in /usr/local/bin and starts the web panel and its root helper. It keeps panel data under /var/lib/atlas-panel.

## 5. Verify the installation

```sh
systemctl is-active atlas-panel
systemctl is-active atlas-panel-helper
sudo ss -ltn 'sport = :2024'
sudo curl -fsS --noproxy '*' --cacert /var/lib/atlas-panel/tls/cert.pem https://127.0.0.1:2024/api/health
```

Both services should report **active**. Check for **127.0.0.1:2024** and **{"status":"ok"}**. The health endpoint checks the web panel. Test a file operation separately to check the workspace. Print the server certificate fingerprint.

```sh
sudo openssl x509 -in /var/lib/atlas-panel/tls/cert.pem -noout -fingerprint -sha256
```

## 6. Create the first administrator

Open **https://127.0.0.1:12024** in your computer’s browser. For the default self-signed certificate, inspect its SHA-256 fingerprint in the browser and compare it with the SSH output before accepting the certificate. Stop if you cannot verify a match. Read the one-time setup code privately.

```sh
sudo cat /run/atlas-panel-setup/setup.token
```

Enter the code within 15 minutes. Choose a username of at least 3 characters and a unique password of at least 12 characters. Create the superuser. Never share the code or include it in screenshots. Use separate accounts because temporary root mode applies across sessions of the same account.

## 7. Try it and reconnect

Check CPU and memory. In Files, copy a disposable text file, find the copy in the activity log and preview Undo. Confirm that only the copy disappears and the original remains. Never test by stopping SSH. To disconnect, sign out and exit SSH. To reconnect, repeat step 1 and open the same local URL. Atlas keeps running on the VM.

## Troubleshooting

```sh
sudo systemctl status atlas-panel atlas-panel-helper --no-pager
sudo journalctl -u atlas-panel -u atlas-panel-helper -b -n 50 --no-pager
```

| Symptom | Next step |
| --- | --- |
| Local URL unreachable | Keep SSH open. If local port 12024 is busy, change only that port in the tunnel and browser. For a remote conflict on 2024, identify the listener before installing. |
| Code expired | Only if setup is unfinished, run `sudo systemctl restart atlas-panel` and read the new code. After setup, sign in with your account. |
| Dashboard loads but Files fails | Check the helper, the VM kernel’s Landlock support and the account workspace. Keep isolation enabled. |
| Repeated restarts | Diagnose the first error in the journal. Both units limit starts to 10 per 30 seconds. After fixing the cause, wait for the interval to pass and start both units. |

Redact credentials and personal information before sharing logs. To undo the entire test installation, restore the VM snapshot taken before step 1. This discards changes made since the snapshot.

## Build from source instead of downloading

On the target VM, use a clean checkout of the intended revision with Go 1.26.12 or newer. From the repository root, replace step 3 with these commands, then continue at step 4.

```sh
go version
bash scripts/build.sh
```

## Upgrade and recovery

For a package upgrade, verify and extract the new package as in step 3 using its version and URL. From its extracted directory, stop both units and save the old panel data, configuration, executable and units before installing. Back up Linux home directories separately. A VM snapshot also preserves account mappings. Protect backups as secrets. A full restore to a blank host is still under evaluation.

```sh
sudo systemctl stop atlas-panel-helper atlas-panel &&
sudo tar -czf "/root/atlas-panel-$(date +%Y%m%d-%H%M%S).tar.gz" \
  -C / var/lib/atlas-panel etc/atlas-panel usr/local/bin/atlas-panel \
  etc/systemd/system/atlas-panel.service etc/systemd/system/atlas-panel-helper.service &&
sudo bash scripts/install.sh
```

Repeat step 5. For a custom certificate or address, use the matching CA and URL.

## Configuration

This walkthrough sets only `listen_addr` to `127.0.0.1:2024`. See [the full example](../config.example.yaml) for standard settings. Linux takes the first available file in /etc/atlas-panel/config.yaml, /etc/atlas-panel/config.yml, ./config.yaml and ./config.yml. Nonempty ATLAS_* variables override file values. Put comments on separate lines.

| File key | Environment variable | Standard install |
| --- | --- | --- |
| `listen_addr` | `ATLAS_LISTEN_ADDR` | `:2024` |
| `tls_cert_file`, `tls_key_file` | `ATLAS_TLS_CERT`, `ATLAS_TLS_KEY` | Generated when blank |
| `data_dir` | `ATLAS_DATA_DIR` | `/var/lib/atlas-panel` |
| `socket_path` | `ATLAS_SOCKET_PATH` | `/var/run/atlas-panel/atlas-panel.sock` |
| `session_lifetime`, `inactivity_timeout` | `ATLAS_SESSION_LIFETIME`, `ATLAS_INACTIVITY_TIMEOUT` | `12h`, `30m` |
| `root_mode_default_duration` | `ATLAS_ROOT_MODE_DURATION` | `10m` |
| `undo_retention_days`, `undo_max_size_bytes` | `ATLAS_UNDO_RETENTION_DAYS`, `ATLAS_UNDO_MAX_SIZE` | 7 days, 5 GiB |
| `log_level`, `language` | `ATLAS_LOG_LEVEL`, `ATLAS_LANGUAGE` | `info`, `en` |
| Yol | İçerik |
| --- | --- |
| `/usr/local/bin/atlas-panel` | Panel ve yardımcı süreç ikilisi |
| `/etc/atlas-panel/config.yaml` | Yapılandırma |
| `/var/lib/atlas-panel/` | SQLite, IPC anahtarı, TLS dosyaları ve geri alma verileri |
| `/var/run/atlas-panel/` | systemd tarafından oluşturulan IPC soketi dizini |
| `/etc/systemd/system/atlas-panel.service` | Web paneli |
| `/etc/systemd/system/atlas-panel-helper.service` | Root yetkili yardımcı süreç |

If changing data or socket paths, update both units’ environments together. The panel generates the IPC key at first startup. systemd retries the helper until the key is ready.

Each Atlas account uses a separate Linux workspace. Existing accounts can get a workspace on first file or terminal access. Both use the assigned Linux identity. Previously shared files stay in place.

## Recover the superuser

Run only when you intend to reset access. If the panel uses a custom data directory, supply the same ATLAS_DATA_DIR to rescue.

```sh
sudo systemctl stop atlas-panel-helper atlas-panel
sudo /usr/local/bin/atlas-panel rescue
sudo systemctl start atlas-panel atlas-panel-helper
```

Confirm with `RESET`. The command displays a temporary password and recovery codes once, disables TOTP, ends account sessions and records RECOVERY_RESET. Change the password and re-enable TOTP on first login.

## Installed paths

| Path | Purpose |
| --- | --- |
| /usr/local/bin/atlas-panel | Panel and helper binary |
| /etc/atlas-panel/config.yaml | Configuration |
| /var/lib/atlas-panel/ | SQLite, IPC key, TLS files and undo data |
| /var/run/atlas-panel/ | systemd-managed IPC socket directory |
| /etc/systemd/system/atlas-panel.service | Web service |
| /etc/systemd/system/atlas-panel-helper.service | Privileged helper |

### Restart services

Use `sudo systemctl restart atlas-panel` for the panel. After replacing the IPC key or binary, run `sudo systemctl restart atlas-panel atlas-panel-helper`. Stopping the panel also stops the helper. Check both after a cold start. Investigate any start-limit failure before retrying.

[Configuration](../config.example.yaml) · [Security](../SECURITY.md) · [Back to Atlas](../README.md)

## Install with an AI assistant

Copy the entire block into Codex or another assistant with terminal access. Set up SSH first. If the assistant needs a target, give it the test VM’s SSH alias. Keep passwords and private keys out of chat.

```text
Install Atlas Panel v0.1.0-preview.1 only on the fresh Linux test VM I
specify. If the target is unclear, ask for its SSH alias. Do not assume
my computer or another server is the target.

Follow steps 1–5 of this versioned guide:
https://github.com/s222-5/atlas-panel/blob/b18b45de18c8d7edb96ddc75134cf33c23e4e599/docs/install.md

Check the target, x86-64 Linux, systemd, required tools, port 2024 and
any existing Atlas installation. Stop if an Atlas account, service,
configuration or data already exists. Do not upgrade, delete or reset.
If you lack server access, give me manual steps only.

Verify the official package checksum and version. Inspect the installer.
Summarize the target and system changes. Ask for explicit permission
before using sudo for installation unless I already authorized it on
this target. Bind the panel to 127.0.0.1:2024 before first startup.
Do not change the firewall. Stop and explain any failed check.

Check both services, the listening address and /api/health with TLS
verification. Do not read the setup token, request a password or create
an account. Report results, unverified checks, the certificate fingerprint,
the SSH tunnel command for my computer and the local panel URL.
I will create the first administrator myself.
```

**Finish in your browser.** If the tunnel is already open, keep it running. In [step 6](#6-create-the-first-administrator), verify the certificate, read the token privately in your terminal and enter it directly in Atlas. Then [try the panel](#7-try-it-and-reconnect).
