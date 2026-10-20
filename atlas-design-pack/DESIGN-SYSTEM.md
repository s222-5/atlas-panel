# Atlas – Design System

Visual language for Atlas (a Linux server panel). Every screen exists in a **full light theme and a full dark theme**; both must be implemented with the same layout. Use CSS custom properties on a theme class (`.lt` / `.dk`), plus a user setting: Light / Dark / System.

## Color tokens

| Token | Light | Dark | Use |
|---|---|---|---|
| `--bg` | #f4f6f9 | #0e131a | Page background |
| `--sf` | #ffffff | #161d27 | Cards, sidebar, top bar |
| `--sf2` | #eef1f5 | #1f2937 | Buttons, selected rows, hover |
| `--bd` | #dfe4ea | #2a3546 | Borders, dividers |
| `--tx` | #17202b | #e7ecf3 | Primary text |
| `--mu` | #566274 | #93a0b4 | Secondary text |
| `--ac` | #1f6feb | #5b9cff | Accent, primary button, active pane |
| `--on` | #ffffff | #06101f | Text on accent |
| `--ok` | #0f7a54 | #34c38f | Success, running |
| `--er` | #c9313d | #f0616d | Error, stopped, delete |
| `--rt` | #b45309 | #ff9b3d | Root mode (amber) |
| `--tmb` / `--tmt` / `--tmg` | #fbfcfd / #1b2430 / #0f7a54 | #0a0e14 / #d7dde8 / #5fd39b | Terminal background / text / prompt |

Never rely on color alone: status always has a text label (Running, Stopped, Root, Irreversible).

## Typography and shape

- Font: `system-ui, -apple-system, "Segoe UI", sans-serif` (nothing is downloaded). Monospace: `ui-monospace, Menlo, Consolas, monospace` for paths, commands, services.
- Sizes: base 14px / 1.45; page title 18px; card heading 14px (600); small 12-13px; stat value 22px desktop, 18px phone.
- Radii: controls 8px, cards 12px, modals 14px, bottom sheets 18px (top corners), pills 99px.
- Spacing: card padding 16px; page padding 24px 28px (desktop), 16px (phone); gaps 10-20px.
- Icons: inline SVG, 24 viewBox, stroke `currentColor`, width 1.7, displayed at 18px. Used: dashboard, files, terminal, services, audit log, accounts, more.

## Layout rules

- Desktop: left sidebar 224px (brand, nav, user and mode at the bottom), top bar with page title and mode pill, content area. Min touch target 40px (desktop) / 44px (tablet and phone).
- Files: tree and second pane are mutually exclusive. Collapsed one becomes a 44px rail with a vertical label and an expand button. Split view = two panes, active pane has accent border.
- Phone (390 x 844 reference): top bar 56px, bottom tab bar (Home, Files, Terminal, Services, More), bottom sheets for menus and confirmations, selection mode replaces the tab bar with an action bar. Terminal screen hides the tab bar and shows an extra-keys row (Esc, Tab, Ctrl, Alt, arrows, |, ~, /).

## Screen classes

Wide = desktop and landscape tablet (sidebar layout, split view, tree). Compact = phone and portrait tablet (bottom tab bar, sheets, single pane). Screens in `screens/` named `Phone*` are the compact references; the others are the wide references. Same tokens and components in both.

## Components

Button (default, primary, root-outline, danger text), pill/chip, card, table (header row 12px muted), progress bar (6px), banner, modal (460px) and bottom sheet, context menu (290px, shortcuts right-aligned), preview card (500px, first 64 KB, plain text only), tree row, tab, segmented control (Tree | Split), form field (label above, 44px input), terminal block, audit-log row with Undo / Expired / Irreversible state.

## Root mode (must be unmistakable)

- 3px amber inset border on the app frame, banner "Root mode active - ends in mm:ss" with Extend and End now, amber pill "ROOT mm:ss" in the top bar, sidebar user label "Root mode".
- Confirmation dialogs show the exact command, and a red "Cannot be undone" note when an action is not reversible.

## i18n

UI language is English now but all strings must be keys (e.g. `files.delete`) in per-language JSON files; server messages and audit events are language-neutral codes plus parameters, translated in the client. Use logical CSS properties (start/end) for future RTL.

## Screen inventory (visual references, sample data only)

| Screen | File |
|---|---|
| Dashboard (light) | `screens/MainLight.html` |
| Dashboard (dark) | `screens/Main.html` |
| Files – split view (light) | `screens/Files.html` |
| Files – split view (dark) | `screens/FilesDark.html` |
| Files – tree (light) | `screens/FilesTree.html` |
| Files – tree (dark) | `screens/FilesTreeDark.html` |
| Files – archive and preview (light) | `screens/FilesArchiveLight.html` |
| Files – archive and preview (dark) | `screens/FilesArchive.html` |
| Root mode – confirm (light) | `screens/RootModeLight.html` |
| Root mode – confirm (dark) | `screens/RootMode.html` |
| Audit log (light) | `screens/Audit.html` |
| Audit log (dark) | `screens/AuditDark.html` |
| Terminal (light) | `screens/TerminalLight.html` |
| Terminal (dark) | `screens/Terminal.html` |
| Sign in (light) | `screens/Login.html` |
| Sign in (dark) | `screens/LoginDark.html` |
| First-time setup (light) | `screens/SetupLight.html` |
| First-time setup (dark) | `screens/Setup.html` |
| Accounts (superuser) (light) | `screens/Accounts.html` |
| Accounts (superuser) (dark) | `screens/AccountsDark.html` |
| Phone – dashboard (light) | `screens/PhoneDashboardLight.html` |
| Phone – dashboard (dark) | `screens/PhoneDashboard.html` |
| Phone – files, selection (light) | `screens/PhoneFiles.html` |
| Phone – files, selection (dark) | `screens/PhoneFilesDark.html` |
| Phone – terminal and keys (light) | `screens/PhoneTerminalLight.html` |
| Phone – terminal and keys (dark) | `screens/PhoneTerminal.html` |
| Phone – root mode confirm (light) | `screens/PhoneRootLight.html` |
| Phone – root mode confirm (dark) | `screens/PhoneRoot.html` |
| Phone – more menu (light) | `screens/PhoneMore.html` |
| Phone – more menu (dark) | `screens/PhoneMoreDark.html` |
| Phone – folder tree (light) | `screens/PhoneTree.html` |
| Phone – folder tree (dark) | `screens/PhoneTreeDark.html` |
| Phone – destination picker (light) | `screens/PhonePicker.html` |
| Phone – destination picker (dark) | `screens/PhonePickerDark.html` |
| Phone – audit log (light) | `screens/PhoneAuditLight.html` |
| Phone – audit log (dark) | `screens/PhoneAudit.html` |
| Phone – row menu (⋮) (light) | `screens/PhoneRowMenu.html` |
| Phone – row menu (⋮) (dark) | `screens/PhoneRowMenuDark.html` |
| Phone – file preview (light) | `screens/PhonePreview.html` |
| Phone – file preview (dark) | `screens/PhonePreviewDark.html` |
