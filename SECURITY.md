# Security

Do not include real S3 credentials, session tokens, customer endpoints or logs containing sensitive object names in a public issue. Report security issues privately using GitHub private vulnerability reporting if enabled. If it is not enabled, contact the repository owner privately.

Use a dedicated bucket-scoped principal and keep the JSON file private. Rotate credentials immediately if they have been committed or shared accidentally; deleting a commit does not revoke them. Keep the launcher and its pinned dependencies updated. Use HTTPS endpoints.

SFTP and FTPS passwords and SSH private keys are also secrets. Verify SFTP host keys and TLS certificates by default. The `allow_self_signed_cert` option disables both TLS chain and hostname verification; `allow_unknown_host_key` disables SSH server identity checks. Both can expose credentials and data to impersonation and should remain false outside controlled test environments. Prefer trusted CA and known-hosts files.

Support ZIPs include full existing rclone logs as recorded, not a guarantee of secret-free content. The exporter excludes configuration, keys, environment and cache contents. Review logs privately before sharing; do not attach them to public issues. Debug logging may expose additional server or filename details.

Automatic updates trust the public `mhosseinab/s3drive` GitHub release channel over HTTPS, compare stable version tags and verify the SHA-256 manifest plus the GitHub asset digest when provided. These checks are not independent publisher signatures. Protect repository write access and release permissions; never store the executable in a folder writable by untrusted users. Updates do not use storage credentials or disable GitHub TLS verification. The JSON, key files and cache are not modified. Set `auto_update: false` in JSON to disable checking.
