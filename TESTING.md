# Manual release checklist

Use a disposable bucket and test-only least-privilege credentials. Never test destructive operations on production data.

- Clean Windows 10 and Windows 11 x64: double-click, accept UAC, verify driver and rclone installation and Explorer drive visibility. Test UAC cancellation and restart-required installer exit codes.
- Repeat launch: no second installation; same configuration opens existing drive. Conflicting bucket or different access mode using the same letter should fail. An occupied physical drive must not be opened or overwritten by the launcher.
- AWS with region omitted and explicitly set; custom S3 endpoint with region omitted, explicit `auto` or provider-specific region; path-style and virtual-host addressing where supported.
- Read-only mount: list and download, reject create/rename/delete. Writable mount: upload, download, rename, delete test objects; verify resulting keys and checksums from another client. Test large files, network interruptions, and recovery of pending cached uploads.
- Restart Windows, then double-click to remount. Test expired session token, invalid credentials, offline startup, missing config, malformed JSON, and unwritable drive letters.
- Verify unsigned EXE behavior, icon at small/large Explorer sizes, progress/error dialog readability, and no credentials in command-line child process arguments or ordinary logs.
- Verify the release SHA256SUMS.txt against the downloaded EXE. Inspect CI and release job outcomes.

Automated CI does not mount a real bucket or install a filesystem driver. Record manual results before recommending production use.

### Windows connection window

- On Windows 10 and 11, launch with valid JSON configuration. Verify that only the app name, configured drive letter, current connection stage and progress bar are shown. No bucket name or credentials appear in the status window.
- Check the four connection stages on a fresh machine and with cached dependencies.
- Verify the window disappears automatically when the drive is ready and File Explorer opens. The mount remains active without a persistent window.
- Check rendering at 100%, 125%, 150% and 200% Windows display scaling.
- Verify a failed connection closes the progress window and reports the error.

### SFTP and FTPS

- Mount SFTP using a password and an unencrypted private key, including a non-default port and remote path. Verify a missing or mismatched SSH host key fails by default; test deliberate opt-out separately.
- Mount explicit FTPS on port 21 and implicit FTPS on port 990. Verify a valid certificate, a trusted custom CA, rejection of an untrusted certificate by default, and deliberate verification opt-out. Repeat for HTTPS S3. Never use production passwords for insecure trust tests.
- Verify both list probe and mount use the same trust settings. Exercise read-only and writable mounts and cache isolation between all three backends.

### Support diagnostics

- Run `S3Drive.exe --diagnostics` with and without a valid configuration, during an active mount and after a failed transfer. Confirm Explorer selects the ZIP, all available log snapshots and system metadata are present, and no config, key or cache file is included.
- Export to a new explicit path, confirm existing files are not overwritten, and verify a mount remains active. Check missing log directory and unreadable log reporting.
- Verify `--debug` enables verbose rclone logs on a new mount, then export again. Do not interrupt pending uploads.

### Configurable VFS cache

- Mount each backend using default cache settings and an alternate fixed local disk. Confirm existing default cache layout is preserved, configured rclone flags are applied, and read-only and writable caches stay isolated.
- Verify invalid sizes, durations and cache paths fail; reject a network or mounted drive as the cache location. Test a slow upload on a disposable disk with limited space and confirm dirty files are preserved. Do not treat size/free-space targets as hard quotas.
- Export diagnostics with the same configuration or cache-dir override and check the reported volume and mount log. Complete pending uploads before switching cache roots.

### Resilient transfer settings

- Verify the eight transfer settings are parsed and applied to the mount, with S3 multipart options omitted on SFTP and FTPS. Confirm startup probe timeouts remain bounded.
- On a disposable local cache volume, disconnect and reconnect the network during a large upload. Verify pending data stays in cache, rclone retries, and the same cache recovers after restart. Check server size/hash where available.
- Approach the configured free-space target and verify a single warning per low-space episode plus timestamped queue/disk entries in launcher logs. Verify warning does not stop uploads. A full disk can still reject writes; do not test against production content.

### Automatic updates

- CI covers numeric version comparison, opt-out and CLI precedence, checksum and digest rejection, unsafe redirect hosts, invalid PE, rollback, and moving a running Windows test executable aside.
- Manually install an older updater-enabled version in a writable folder and publish a newer validated stable release. Launch it and confirm the new version starts, JSON and cache are unchanged, and the previous EXE is retained. Verify an already mounted drive is not restarted.
- Test GitHub unreachable, a locked or read-only install directory, invalid assets, and auto_update=false. The current executable should mount normally on recoverable failures. Verify a failed relaunch restores the original. Do not use production transfers for fault injection.
