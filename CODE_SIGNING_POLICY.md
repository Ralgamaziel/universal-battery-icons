# Code signing policy

Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org).

Windows may block or warn about an executable that is not signed. From the release that follows the approval of this project by SignPath Foundation, `universal-battery-icons.exe` is signed. Nothing else is signed.

- **Built from this repository only.** The executable is built by the GitHub Actions workflow of this repository, on GitHub-hosted runners, from the source code published here, and sent to SignPath by that workflow.
- **Roles.** Committers, reviewers and approvers: [Ralgamaziel](https://github.com/Ralgamaziel), the owner of the repository. Every signing request is approved by hand in SignPath before the release is published.
- **Privacy.** This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it. The only connection it makes on its own is the check for a newer version on this repository's GitHub releases, which sends no personal information.
- **System changes.** The app only changes the system when asked in its menu (start with Windows, which can be turned off the same way).
