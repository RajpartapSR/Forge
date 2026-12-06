# Contributing to Forge

Thank you for wanting to help. Bug reports, ideas and pull requests are all welcome.

## Reporting a problem

Open an issue and tell us what you did, what you expected and what happened, plus your Windows version and the Forge
version (shown on Home). If Forge wrote a crash report (Help > Crash Reports), you can attach it, but look through it
first and remove anything personal. Please do not attach models that you do not have the right to share.

## Sending a change

1. Fork the repository and make a branch.
2. Build it as described in the README. Forge is plain Go with vendored dependencies: please do not add new
   dependencies without discussing it in an issue first.
3. Keep `gofmt` and `go vet ./...` clean, and keep changes focused: one fix or feature per pull request.
4. Describe what the change does and why. For a change to what users see, a screenshot helps.

## Rules of the project

* Forge makes no network connections of its own, and collects nothing. Changes must keep it that way.
* The text of the Privacy Policy and Terms of Use (`app/legal.go`) is changed only by the maintainer.
* Contributions are licensed under the MIT License, on the same terms as the rest of Forge, and you keep the copyright
  in your own work. Contributors are credited as "Forge contributors". Only send code you wrote yourself or have the
  right to share under that license.
* The names Forge and EmberForge Labs and the Forge logo are covered by [TRADEMARKS.md](TRADEMARKS.md).

Be kind and patient with each other. Harassment and personal attacks have no place here.
