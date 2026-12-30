# Changelog

## v0.3.1

- Maintenance release: updated go-gh, the GitHub CLI library, to 2.17.1, and the GitHub Actions that test, build and deploy the project. Nothing changes in the report.

## v0.3.0

- Faster reports: requests run at the same time, the most starred repository takes one request instead of one per 100 repositories, and accounts with more than 1000 merged pull requests no longer load a list that cannot be used.
- Fixed: counts always come from github.com, also when `GH_HOST` or your gh config points to a GitHub Enterprise server.
- Fixed: an expired or wrong gh token no longer fails every count. The report falls back to public data and says why; without a username, the error names the real cause.
- Fixed: Pull Shark blamed "more than 1000 PRs" whenever the pull request list was incomplete.
- Fixed: Starstruck keeps the stars of the repository GitHub names when listing your own repositories fails.
- Fixed: the site kept a result with failed counts for an hour or more. It now retries after a minute.
- Fixed: links to achievement pages in a profile README are no longer taken for earned badges. Thanks to [@Muguett-DBY](https://github.com/Muguett-DBY).
- The site answers AI agents in Markdown (`Accept: text/markdown`) and has about, contact and privacy pages.
- Built with Go 1.27.5 (v0.2.0 used 1.25.0), which brings later security fixes in Go's standard library.

## v0.2.0

- Web checker at [gh-achievements.vercel.app/check/](https://gh-achievements.vercel.app/check/): public data for any username, or sign in with GitHub to include private repositories. The sign-in token is used for one check and revoked at once; nothing is stored.
- The site shows GitHub's own badge artwork.
- Site moved to Vercel. The old GitHub Pages URLs redirect.
- New look for the site: your badges stand on a lit shelf, with a light and a dark theme (follows your system, switch in the header).
- Progress reads as count against the next threshold, e.g. `72 / 128 to x3`.
- A star button for the repository in the header and after your results.
- The terminal report now reads like the site: your badges on display, the ones still to collect, the archive in one line, and the same wording (`72 / 128 to x3`, `Top tier`, `Since 2020`).
- `gh achievements --all` lists the archive, every highlight and each badge's notes; notes that report a problem always show.
- The first report printed to a terminal ends with one request to star the repository. It never repeats: a marker file, `gh-achievements/star-shown` in your user config directory, remembers it.
- README: the achievements table shows every tier's medal and amount, and screenshots of the site in light and dark.

## v0.1.0

First release.

- `gh achievements [username]`: all 15 known GitHub achievements and 6 profile highlights, your tier, unlock date and progress to the next tier.
- Official tiers, unlock dates and milestones read from GitHub's own badge history.
- Pull Shark counts calibrated against the merged pull requests GitHub names; Starstruck uses the repositories GitHub names.
- No token setup: reuses `gh auth login`, falls back to public data.
- `--json` output, `--no-color`, `NO_COLOR`.
- Prebuilt binaries for macOS, Linux and Windows (amd64, arm64).
