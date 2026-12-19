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
