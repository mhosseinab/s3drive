# Security

Do not include real S3 credentials, session tokens, customer endpoints or logs containing sensitive object names in a public issue. Report security issues privately using GitHub private vulnerability reporting if enabled. If it is not enabled, contact the repository owner privately.

Use a dedicated bucket-scoped principal and keep the JSON file private. Rotate credentials immediately if they have been committed or shared accidentally; deleting a commit does not revoke them. Keep the launcher and its pinned dependencies updated. Use HTTPS endpoints.
