# Security Policy

## Supported versions

Persona is currently pre-1.0. Security fixes are applied to the latest commit on
`main` and the most recent release.

| Version | Supported |
|---|---|
| `main` / latest release | ✅ |
| Older builds | ❌ |

## Reporting a vulnerability

**Please do not report security vulnerabilities through public issues, pull
requests, or discussions.**

Report them privately using GitHub's security advisory flow:

1. Open the repository's **Security** tab.
2. Choose **Report a vulnerability**.
3. Include a clear description, reproduction steps or proof of concept, the
   affected version/commit, and any relevant logs with secrets removed.

If GitHub Security Advisories are not available to you, contact the maintainer
privately through [GitHub](https://github.com/Cyber24BD).

Please give the maintainers a reasonable opportunity to investigate and release
a fix before discussing the issue publicly.

## What to include

- Operating system and Persona version or commit
- Affected module or endpoint
- Step-by-step reproduction
- Expected impact and any known mitigations
- Whether secrets, local files, or the local server are involved

## Scope and security model

Persona is a local-first desktop app. Helpful context when assessing reports:

- App data is stored locally in SQLite and a local attachments folder.
- AI API keys and the MCP token are stored in the OS keychain, with a `0600`
  fallback file when the keychain is unavailable.
- Secrets should never appear in backups, `settings.json`, logs, or the database.
- The local server binds only to `127.0.0.1:11436`.
- Network access happens only for user-configured AI providers, external MCP
  servers, and ICS calendar URLs.
- MCP requests require bearer-token authentication and can be limited to
  read-only mode.

Out-of-scope reports include vulnerabilities requiring a compromised local
machine or malicious OS-level access, and issues in third-party services that
are not caused by Persona's integration.

## Safe harbor

We welcome good-faith security research that avoids privacy violations, data
destruction, service disruption, and public disclosure before a fix is
available. We will not pursue legal action against researchers who follow this
policy and report issues responsibly.
