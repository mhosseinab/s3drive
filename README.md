<p align="center"><img src="assets/icon.png" alt="S3Drive icon" width="112"></p>

# S3Drive

[![CI](https://github.com/mhosseinab/s3drive/actions/workflows/ci-release.yml/badge.svg)](https://github.com/mhosseinab/s3drive/actions/workflows/ci-release.yml)

Mount an Amazon S3 or S3-compatible bucket, SFTP directory or FTPS directory as a Windows drive with a double-click. A tiny native Go launcher takes care of rclone and WinFsp. No PowerShell, WinGet, runtime or background service is required on the user's machine.

## Quick start

1. Download `S3Drive.exe` and the matching `s3-drive.example.json`, `sftp.example.json` or `ftps.example.json` from [Releases](https://github.com/mhosseinab/s3drive/releases).
2. Rename the JSON file to `s3-drive.json`, fill in your remote and restricted credentials, and place it beside the EXE.
3. Double-click the EXE. The first launch downloads verified dependency archives and may prompt for administrator approval to install WinFsp. Subsequent launches reuse the installation.
4. Open the drive in File Explorer. After signing out or restarting Windows, double-click again to reconnect. No automatic startup registration is performed.

Windows 10/11 x64 is the supported target. The launcher is unsigned, so SmartScreen may prompt. Do not ignore unexpected warnings or install an executable obtained from an untrusted source.

## Automatic updates

Starting with the first updater-enabled release, S3Drive checks the public GitHub repository for a newer stable release when you launch it to mount a drive. If an update is available, it downloads and verifies the EXE against the release SHA-256 manifest (and GitHub's asset digest when available), checks the executable version, replaces the EXE and starts the new version with the same arguments. No administrator access, GitHub login or additional installer is required. The executable directory must be writable.

Your JSON configuration, credentials, trust files and VFS cache are not changed. An already mounted drive is not restarted. There is no background polling or automatic restart during transfers. If GitHub is inaccessible or verification fails, the existing version continues to mount normally. The check/download has a 20-second network budget; local staging and version checks are separately bounded. A previous executable is retained as `S3Drive.exe.previous`; do not remove it while a previous launcher is running. If a rollback fails, the app reports the backup location for manual recovery.

Automatic updates are enabled by default. To disable them, add this optional field to the existing JSON:

```json
{
  "auto_update": false
}
```

Or disable the check for one launch:

```powershell
.\S3Drive.exe --auto-update=false
```

The updater only accepts newer stable version tags and fixed assets from this repository. Development builds, help, version, configuration validation and diagnostics never check for updates. Release checks use HTTPS with normal certificate verification even when remote-storage certificate verification is disabled. SHA-256 checks protect integrity but are not independent publisher signatures; trust in the GitHub repository and release pipeline is required. Older versions without the updater require one final manual EXE replacement.

## Configuration

```json
{
  "bucket": "my-bucket",
  "endpoint": "https://s3.example.com",
  "access_key_id": "YOUR_ACCESS_KEY",
  "secret_access_key": "YOUR_SECRET_KEY",
  "drive": "S:",
  "read_only": true
}
```

Remove `endpoint` to use AWS S3. `region` is optional, but some S3 providers require a particular signing region. `read_only: false` permits writes and deletion only if the credentials also authorize those operations. `force_path_style` defaults to true for custom endpoints; set it to false for providers requiring virtual-hosted addressing.

| JSON field | CLI option | Default |
| --- | --- | --- |
| `bucket` | `--bucket` | Required |
| `endpoint` | `--endpoint` | AWS endpoint |
| `region` | `--region` | rclone/provider default |
| `access_key_id` | `--access-key-id` | `AWS_ACCESS_KEY_ID` fallback |
| `secret_access_key` | `--secret-access-key` | `AWS_SECRET_ACCESS_KEY` fallback |
| `session_token` | `--session-token` | `AWS_SESSION_TOKEN` fallback |
| `drive` | `--drive` | `S:` |
| `read_only` | `--read-only=false` | `true` |
| `force_path_style` | `--force-path-style=false` | `true` for custom endpoints; otherwise rclone default |

### SFTP and FTPS

Select the backend with `backend` (or `--backend`). Omit it for existing S3 configurations.

```json
{
  "backend": "sftp",
  "host": "files.example.com",
  "port": 22,
  "username": "YOUR_USERNAME",
  "password": "YOUR_PASSWORD",
  "path": "/files",
  "known_hosts_file": "known_hosts",
  "allow_unknown_host_key": false,
  "drive": "S:",
  "read_only": true
}
```

SFTP uses SSH, defaults to port 22, and requires a verified OpenSSH `known_hosts` file beside the configuration by default. Supply an administrator-verified host key, not an unverified scan. Use `key_file` instead of `password` for an unencrypted SSH private key. Set `allow_unknown_host_key: true` only if deliberately disabling all host key verification; remove `known_hosts_file` in that case.

```json
{
  "backend": "ftps",
  "host": "files.example.com",
  "port": 21,
  "username": "YOUR_USERNAME",
  "password": "YOUR_PASSWORD",
  "path": "/files",
  "tls_mode": "explicit",
  "allow_self_signed_cert": false,
  "drive": "S:",
  "read_only": true
}
```

FTPS uses TLS, not SSH. Explicit TLS defaults to port 21; set `tls_mode: "implicit"` and omit `port` to use port 990. Plain FTP is not supported. An empty `path` mounts the login/default directory; specify an absolute or relative path as appropriate for the server.

For HTTPS S3 and FTPS, `allow_self_signed_cert: true` disables certificate and hostname verification, accepting **any** certificate (not only self-signed certificates). This is insecure and must be explicitly enabled. Prefer `ca_cert: "server-ca.pem"` with a trusted PEM certificate instead; verification then remains enabled. Do not combine these options. SFTP has separate SSH trust settings.

| JSON field | CLI option | Default |
| --- | --- | --- |
| `backend` | `--backend` | `s3` |
| `host` | `--host` | Required for SFTP/FTPS |
| `port` | `--port` | 22 / 21 / 990 |
| `username` | `--username` | Required for SFTP/FTPS |
| `password` | `--password` | `S3DRIVE_PASSWORD` fallback |
| `path` | `--path` | Login/default directory |
| `key_file` | `--key-file` | Optional SFTP private key |
| `known_hosts_file` | `--known-hosts-file` | `known_hosts` for SFTP |
| `allow_unknown_host_key` | `--allow-unknown-host-key=true` | false |
| `tls_mode` | `--tls-mode` | explicit (FTPS) |
| `allow_self_signed_cert` | `--allow-self-signed-cert=true` | false |
| `ca_cert` | `--ca-cert` | System trust |

Relative key, certificate and known-hosts paths are resolved relative to the selected JSON file. Credentials still pass through the child process environment; passwords are obscured via rclone stdin, not supplied in child command arguments.

### Local VFS cache settings

All backends support the same optional cache settings in JSON. Existing configurations remain valid.

```json
{
  "cache_dir": "D:\\S3DriveCache",
  "cache_max_size": "10G",
  "cache_min_free_space": "5G",
  "cache_max_age": "5m",
  "cache_poll_interval": "5s",
  "write_back": "1s"
}
```

Merge these fields into your existing configuration; the snippet is not a complete connection configuration.

| JSON field | CLI option | Default |
| --- | --- | --- |
| `cache_dir` | `--cache-dir` | `%LOCALAPPDATA%\\OneClickS3Drive\\cache` |
| `cache_max_size` | `--cache-max-size` | 10G |
| `cache_min_free_space` | `--cache-min-free-space` | 5G |
| `cache_max_age` | `--cache-max-age` | 5m |
| `cache_poll_interval` | `--cache-poll-interval` | 5s |
| `write_back` | `--write-back` | 1s |

Sizes accept positive whole numbers with K, M, G or T binary suffixes. Durations use Go duration syntax (e.g. 5s, 5m, 1h); write-back may be 0s. The cache root must be on a local fixed disk, not the mounted drive. Relative paths resolve beside the selected JSON file. S3Drive appends a per-remote cache identity and isolates read-only caches.

The size and free-space targets are **not hard limits**: open files and pending uploads cannot be evicted. Do not copy more data than local storage can accommodate. Do not change cache_dir or delete the previous cache until all pending uploads have completed and critical files are verified on the server. Cache contents are not automatically migrated.

```powershell
.\S3Drive.exe --cache-dir "D:\S3DriveCache" --cache-max-size 20G --cache-min-free-space 10G
```

### Unstable internet and large uploads

Optional transfer tuning applies to long-lived mounts. Defaults favor fewer parallel uploads and more tolerance of transient network failures.

```json
{
  "transfers": 2,
  "retries": 10,
  "low_level_retries": 20,
  "retries_sleep": "10s",
  "timeout": "5m",
  "connect_timeout": "30s",
  "s3_upload_concurrency": 2,
  "s3_chunk_size": "16M"
}
```

| JSON field | CLI option | Default |
| --- | --- | --- |
| `transfers` | `--transfers` | 2 |
| `retries` | `--retries` | 10 |
| `low_level_retries` | `--low-level-retries` | 20 |
| `retries_sleep` | `--retries-sleep` | 10s |
| `timeout` | `--timeout` | 5m |
| `connect_timeout` | `--connect-timeout` | 30s |
| `s3_upload_concurrency` | `--s3-upload-concurrency` | 2 |
| `s3_chunk_size` | `--s3-chunk-size` | 16M |

S3 multipart settings are used only for S3; SFTP and FTPS use the common settings. Integer 0 selects the default; positive limits are 64 for concurrency and 100 for retry counts. S3 chunks must be between 5M and 5G. The startup access probe retains its separate short timeout and retry budget, so it can still fail when the remote is offline. High-level retry count and delay do not override the VFS write-back retry schedule. Failed cached uploads are retried by rclone and can be recovered on subsequent mounts using the same cache and configuration.

For large video batches on an unstable connection, consider a dedicated local disk with at least 70 GiB free, a 50G cache target, a 20G free-space target and 1m cache age. Use smaller batches when space is limited. Keep the existing cache location until pending uploads finish.

During a mount, S3Drive monitors local free space every five seconds, logs observed rclone queue counts and displays a warning below the configured free-space target. It does not block new writes, automatically unmount or delete cache data. The warning is advisory, not hard backpressure. Pending uploads still need enough local storage, and Explorer copy completion is not proof of remote upload completion.

### CLI examples

```powershell
.\S3Drive.exe --config C:\Private\storage.json --drive T: --read-only=false
.\S3Drive.exe --bucket my-bucket --endpoint https://s3.example.com --drive S:
.\S3Drive.exe --check-config --config C:\Private\storage.json
.\S3Drive.exe --config C:\Private\sftp.json --drive T:
.\S3Drive.exe --backend ftps --host files.example.com --username demo --tls-mode implicit --path /files
.\S3Drive.exe --diagnostics
.\S3Drive.exe --diagnostics --diagnostics-output "C:\Temp\support.zip"
.\S3Drive.exe --debug
.\S3Drive.exe --help
.\S3Drive.exe --version
```

The second example assumes credentials are provided by the adjacent JSON or AWS environment variables. Fully argument-based configuration is supported via `--access-key-id`, `--secret-access-key` and `--session-token`, but avoid command-line secrets in production: Windows process inspection, shell history and logs can expose them. A protected file or environment variables are preferable.

Precedence is explicit CLI flags > values in JSON > credential environment fallback > defaults. An explicitly selected configuration file must exist; the default file can be absent when flags/environment supply everything. Unknown JSON keys and unsupported flags are rejected. Boolean flags use `=false` rather than a separate `false` argument.

The GUI executable opens Explorer on a successful mount. Automatic updates are controlled by `auto_update` or `--auto-update=false`. Diagnostic CLI options use redirected output or the parent console when available; Windows shells may return before a GUI process exits. Use `Start-Process -Wait -PassThru` for automation that needs the exit code. Normal mounting keeps the launcher alive for the lifetime of rclone.

## Support diagnostics

After a failed transfer (for example, Windows error `0x8007045D`) or mount, collect a support ZIP before restarting or disconnecting the drive.

| Flag | Description |
| --- | --- |
| `--diagnostics` | Export all available launcher and rclone log snapshots and system metadata to a ZIP without mounting or disconnecting. |
| `--diagnostics-output FILE` | Choose the ZIP destination. Requires `--diagnostics`; the parent directory must exist and existing files are not overwritten. |
| `--debug` | Enable verbose rclone logging for a new mount. Off by default. |

### Collect logs after an error

Open a terminal in the folder containing `S3Drive.exe` and run:

```powershell
.\S3Drive.exe --diagnostics
```

A timestamped ZIP is saved in the Windows temporary directory and selected in File Explorer. Send this ZIP privately to support. No valid configuration or active connection is required. The command can also run while the drive is mounted and does not interrupt transfers or delete cached uploads.

To save the ZIP to a specific location:

```powershell
.\S3Drive.exe --diagnostics --diagnostics-output "C:\Temp\support.zip"
```

### Reproduce a problem with verbose logging

Start a **new mount** with debug logging:

```powershell
.\S3Drive.exe --debug
```

Reproduce the error, then run `--diagnostics` in another terminal. If a custom configuration is needed, use `--config FILE --debug` when mounting. Debug mode does not change logging on an already running mount. Do not stop a writable mount with pending uploads just to enable debug logging.

The archive contains complete snapshots of available launcher and rclone logs, the launcher version, Windows build, dependency detection and available configured cache-volume space (use the same `--config` or `--cache-dir` as the mount if overridden). Launcher logs record the actual mount cache path and its free space at startup. Missing or incomplete logs are recorded in `diagnostics.txt`.

Configuration files, environment variables, private key files and cached data are not collected. Existing raw rclone logs may still contain private filenames, server information or sensitive material. Review before sharing and never post publicly.

## Operations and security

- rclone v1.76.1 and WinFsp v2.1 are pinned to specific upstream releases and SHA-256 digests. Only the exact rclone archive member is extracted. The versioned dependency cache is private to the Windows user by default; existing binaries in that cache are trusted on subsequent runs.
- Only the WinFsp MSI is elevated. The mount runs under the invoking Windows user, not as administrator. Do not launch the EXE elevated.
- Configuration stays in the user-provided JSON; secrets are passed to rclone in its child environment, not on the rclone command line. The launcher does not write a second credentials file. The JSON is plaintext, not encrypted. Restrict its NTFS permissions and do not commit it. Environment variables are also accessible to processes with sufficient permissions.
- The default drive is read-only. Use bucket-scoped credentials, never root/account-wide credentials. List/read permissions typically include `s3:ListBucket` and `s3:GetObject`; write access requires additional object permissions for uploads/deletes and multipart operations as applicable.
- S3 is not a POSIX/NTFS filesystem. Renames may copy and delete objects, empty directories may not persist, and concurrent editing/locking semantics differ. The drive is not suitable for databases or shared files requiring strong locking guarantees.
- Local VFS caching is enabled; 10 GiB is a target, not a hard cap. Open files and pending uploads can exceed it. Do not terminate the application, sign out, or shut down before transfers complete. Check the log and confirm critical uploads in the provider UI. There is no dedicated safe-disconnect interface in this release.
- Dependencies and logs are under `%LOCALAPPDATA%\OneClickS3Drive`; cached objects are there by default, or under the configured local `cache_dir`. Cached content is not encrypted by the app. Writable cache uses the same identity as v2 to preserve recovery data; read-only cache is separate. The same drive cannot be mounted twice by this launcher in one Windows session. Multiple users/sessions should not share a writable cache.
- HTTP custom endpoints are supported for compatibility, but HTTPS is strongly recommended; HTTP exposes data and authentication material in transit. Expired temporary credentials require remounting with fresh credentials.

## Development

The project uses the Go standard library only. Go 1.26 is the source minimum; CI and release builds use Go 1.26.x. Responsibilities are separated into small files: configuration and CLI parsing, dependency installation, rclone options, Windows APIs, mount orchestration and UI. No external framework is necessary.

```bash
go test -race ./...
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
  -ldflags='-s -w -H=windowsgui -X main.version=dev' -o S3Drive.exe .
S3DRIVE_TEST_EXE="$PWD/S3Drive.exe" go test ./...
```

The seven-size icon is embedded in the binary through the checked-in `resource_windows_amd64.syso`. Edit `assets/icon.ico` and run `python3 tools/icon_resource.py` to regenerate the COFF resource; Python is only needed for development. The PNG is the repository preview.

On Windows, `./tools/build-windows.ps1` builds, verifies the embedded icon and smoke-tests the actual binary without any real S3 credentials or network mount. The end-user EXE itself never runs PowerShell.

## Release process

CI runs on Linux and Windows for pushes and pull requests. A version tag push (for example `v0.2.1`) or a push to `main` whose HEAD commit subject is exactly `release: vX.Y.Z` requests a release. The publish job has `needs: [ci]`, requires successful CI and a commit reachable from `main`, and rebuilds and smoke-tests the actual release binary. For a release commit, it creates the version tag at the tested commit only after the build succeeds; existing tags must point to the same commit. It then calls `gh release create`. Ordinary commits and pull requests cannot publish. Release assets are the EXE, all three example JSON files and SHA-256 manifest. No personal access token or AWS secret is needed for CI. Enable branch protection for `main` and restrict tag creation in GitHub Settings for stronger repository governance.

```bash
git tag -a v0.2.1 -m 'Support diagnostics'
git push origin v0.2.1
```

Alternatively, create an explicitly named release commit on `main` (use a new, unused version):

```bash
git commit --allow-empty -m 'release: v0.2.2'
git push origin main
```

Live mounting against AWS, S3-compatible providers, SFTP and FTPS, WinFsp elevation on a clean Windows machine, writeback recovery and Explorer behavior need manual verification before broad distribution. See [TESTING.md](TESTING.md).

## License

MIT for this launcher. rclone and WinFsp are separate upstream projects downloaded at runtime under their respective licenses; they are not redistributed in the launcher release.

- [rclone release and checksum](https://github.com/rclone/rclone/releases/tag/v1.76.1)
- [WinFsp release and checksum](https://github.com/winfsp/winfsp/releases/tag/v2.1)
