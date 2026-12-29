# Security reports

## Report privately

Please keep sensitive findings out of public issues, pull requests and CI logs. If **Security → Report a vulnerability** is available for this repository, use it to contact maintainers privately. Otherwise, use a private contact explicitly published by the maintainer. If none is listed, ask for a private reporting channel without mentioning the issue, affected host or reproduction details.

Include the commit or version, OS and architecture, affected workflow, impact, and minimal reproduction steps using synthetic data. Describe whether the issue involves Docker permissions, the SSH server, saved host settings, or local files. State which versions you have actually tested. Coordinate any public disclosure with the maintainer.

## Keep credentials out of reports and commits

- Never attach private keys, keychain exports, tokens, passwords, Docker credentials, real host configurations, SSH trust files or image archives.
- Replace private registry names, usernames, paths, hostnames and IP addresses with examples. Review every line of a log and every screenshot before sharing.
- If a secret was exposed, revoke or rotate it immediately. Notify the owner and maintainers privately. Removing a file from the latest commit does not remove existing copies from history, caches, forks or artifacts.

## Test safely

Use an isolated Docker environment and a disposable SSH account with the permissions required for the test. Verify the server fingerprint through a trusted channel before connecting. If the key changes unexpectedly, stop and investigate before updating trust settings. Limit automated tests to synthetic credentials and fixtures. Keep production hosts and credentials out of CI.
