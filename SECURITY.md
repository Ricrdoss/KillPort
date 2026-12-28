# Security policy

## Report a vulnerability privately

Use **GitHub Security Advisories** for issues such as stopping a different
process than the one confirmed, exposing private process data, or executing
commands from a process name or working directory.

1. In the upstream GitHub repository, open **Security and quality**.
2. Select **Report a vulnerability** and fill in the private advisory form.
3. Choose **Submit report**. Use the resulting private discussion to share
   follow-up details and coordinate a fix and disclosure with the maintainers.

If the button is missing, ask in a public issue **only** for a private security
contact or for maintainers to enable
[private vulnerability reporting](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately).
Keep details, patches and reproductions out of public issues and pull requests.

## What to include

- The affected KillPort version or commit, operating system and architecture.
- The permissions and settings needed to reproduce the issue.
- Minimal steps using a disposable local process you control, the expected
  outcome and what actually happened.
- Who could be affected, the potential impact and any workaround you found.

Replace real arguments, tokens, paths, usernames, addresses and project names
with synthetic values. Review screenshots and terminal output before sharing.
Even a confirmation prompt can contain a complete command line.

## Local safeguards

Use your usual account. KillPort never elevates privileges automatically.
Check the process name, PID and command before confirming a stop. A process can
own more than one port, and forcing it to exit can discard unsaved work.
Treat process metadata as untrusted text. Never execute a command copied from
the process list or its JSON output.
