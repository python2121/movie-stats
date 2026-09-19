# Vendored dependencies

Local copies of upstream SwiftPM packages, patched so the app builds with
the bare Command Line Tools on the macOS 27 SDK (see CLAUDE.md, "Never use
`@ViewState`"). Upstream is in maintenance mode and still uses `@ViewState`, whose
macro plugin only ships inside Xcode.

| Package            | Upstream                                          | Version | Patch                              |
|--------------------|---------------------------------------------------|---------|------------------------------------|
| swift-markdown-ui  | https://github.com/gonzalezreal/swift-markdown-ui | 2.4.1   | `@State` → `@ViewState`; docs/tests dropped |
| NetworkImage       | https://github.com/gonzalezreal/NetworkImage      | 6.0.1   | `@State` → `@ViewState`; tests dropped |

Both are MIT licensed; the LICENSE files are kept alongside.
