# <img src="docs/media/atlas-logo.png" width="44" height="44" alt="" align="absmiddle"> Atlas Panel

**Manage a Linux server in your browser. Undo supported changes from the activity log.**

[Install](docs/install.md) · [Install with AI](docs/install.md#install-with-an-ai-assistant) · [22-second demo](docs/media/atlas-demo-en.mp4?raw=true) · [Technical overview](docs/README.md#technical-overview) · [Türkçe](README.tr.md)

## Was the wrong service stopped? Who stopped it?

Your site goes down during maintenance. Atlas shows `nginx.service` as inactive. If someone stopped it through the panel, a superuser can see which account did it and when.

Choose **Undo** on a reversible entry and check the service name in the preview. When you confirm, Atlas asks systemd to start the service. Check the result in Services.

![Atlas showing the Undo confirmation for a test service](docs/media/atlas-demo.jpg)

Atlas runs on a single server. You can also monitor resource usage, edit files and open a terminal in the same panel.

## Try Atlas

[**Step-by-step installation**](docs/install.md) · [Download the preview](https://github.com/s222-5/atlas-panel/releases/tag/v0.1.0-preview.1)

Use an **x86-64 Linux test VM** on your private network. The guide shows how to connect over SSH without exposing the panel to the internet. The package needs no Go installation.

**Try Undo without stopping a service.**

1. Choose **Files → New file** and create `test.txt`. Use **Copy** to make a copy named `copy.txt`.
2. Find the copy operation in **Audit log**. Choose **Undo** and confirm the preview.
3. Return to Files. The original should still be there and the copy should be gone.

Make another copy, edit it and save. Choose **Undo** on the **copy** entry again. Atlas shows a conflict when it detects the edit. Choose **Cancel** to keep your edited copy.

Keep production data off this preview. The VM needs systemd and Landlock ABI 3+ for file operations.

Undo covers supported panel actions only. It cannot reverse terminal commands. Keep separate backups. Service changes require temporary root mode. Use separate accounts because root mode applies across sessions of the same account.

[Compare panels](docs/README.md#which-panel-fits-your-workflow) · [Documentation](docs/README.md) · [Contribute](CONTRIBUTING.md)

[Report a bug](https://github.com/s222-5/atlas-panel/issues/new?template=bug_report.yml) · [Security reporting](SECURITY.md) · [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
