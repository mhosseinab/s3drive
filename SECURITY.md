# Security

Do not include real S3 credentials, session tokens, customer endpoints or logs containing sensitive object names in a public issue. Report security issues privately using GitHub private vulnerability reporting if enabled. If it is not enabled, contact the repository owner privately.

Use a dedicated bucket-scoped principal and keep the JSON file private. Rotate credentials immediately if they have been committed or shared accidentally; deleting a commit does not revoke them. Keep the launcher and its pinned dependencies updated. Use HTTPS endpoints.

SFTP and FTPS passwords and SSH private keys are also secrets. Verify SFTP host keys and TLS certificates by default. The `allow_self_signed_cert` option disables both TLS chain and hostname verification; `allow_unknown_host_key` disables SSH server identity checks. Both can expose credentials and data to impersonation and should remain false outside controlled test environments. Prefer trusted CA and known-hosts files.

Support ZIPs include full existing rclone logs as recorded, not a guarantee of secret-free content. The exporter excludes configuration, keys, environment and cache contents. Review logs privately before sharing; do not attach them to public issues. Debug logging may expose additional server or filename details.
