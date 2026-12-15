# Security

## Report a vulnerability privately

Use [GitHub private vulnerability reporting](https://github.com/13constant/ide8flow/security/advisories/new). Include the affected commit, impact, steps to reproduce in an isolated project, and relevant browser or operating system details.

Keep private reports out of public issues. Remove API keys, cookies, project keys, shared URLs and personal information from any example or log.

## Running your own instance

- The default listener is local. Restrict access to trusted users. For remote use, put the service behind HTTPS and set `IDE8FLOW_SECURE_COOKIES=1`.
- Protect the entire data directory, including the SQLite database, sidecar files, project folders and encryption key. Back it up together. See the [backup guide](docs/self-hosting.md#workspace-upgrades-and-backups).
- A share link gives access to every screen and its source. Project exports can include design and research notes. Review the content before sharing.
- Server-configured AI keys may be used by people who can reach the service. Review your provider settings and spending limits before enabling them. AI requests can include the brief, attached references, relevant project source and selections.
- Remote preview assets are off by default. Review exported HTML and third-party assets before publishing. Treat generated content as untrusted.

If you accidentally disclose credentials, revoke them at the issuer and replace them. Removing the file from a later commit cannot invalidate a leaked secret.
