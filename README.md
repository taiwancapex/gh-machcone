# gh machcone

**Which packages build on your merged pull requests, what waits for you on GitHub, and which open issue to take next**, in the terminal. An extension for the [GitHub CLI](https://cli.github.com) that reads from [Machcone](https://machcone.taiwancapex.com).

```sh
gh extension install taiwancapex/gh-machcone
gh machcone
```

This is an invented account:

```
$ gh machcone ann
Ann Example (ann)
214 public pull requests merged into 37 projects owned by others, 58 reviewed there

Packages that build on this work
  DEPENDENTS  PACKAGE      REGISTRY   PROJECT              MERGED
  12,480      quick-parse  npm        parsers/quick-parse  9
  3,105       tidelog      PyPI       tidelog/tidelog      2
  418         smallmap     crates.io  ann/smallmap         own project

Waiting on GitHub
  changes requested  Read dates without a time zone  https://github.com/...
  review asked       Drop support for old versions   https://github.com/...

Open issues that ask for help
  Document the retry option  https://github.com/...

Read on 30 December 2026. Everything, and how it is counted:
https://machcone.taiwancapex.com/u/ann
```

## Use

| Command | Shows |
|---|---|
| `gh machcone` | your own map |
| `gh machcone <username>` | the map of an account |
| `gh machcone <owner/project>` | who had work merged in a project, and its packages |
| `gh machcone .` | the same for the project in this folder |

An address on github.com works in place of a name.

| Flag | Does |
|---|---|
| `--web` | opens the page in the browser instead |
| `--card` | prints the Markdown of the card for a README |
| `--json` | prints the data as the site sends it; fields may change |
| `--refresh` | asks for a newer map than the one the site has |

If the site has no map yet, it makes one, which takes a few minutes. You can stop waiting: the map goes on, and the same command shows it later. The site limits how many new maps one network address may ask for.

A count is explained on the page that the command names last. Do not add counts up: packages overlap.

## What it sends and reads

- **To machcone.taiwancapex.com:** the name of the account or project you ask about, and the version of this extension. Without a name, that is your own username. As with any website, the site also sees your network address; [what it stores](https://machcone.taiwancapex.com/privacy) is listed there.
- **From your GitHub sign-in:** only your username, and for `gh machcone .` the name of the project and whether it is public. It asks `gh` for these, never reads your token, and changes nothing on GitHub. The name of a private project found with `.` is not sent. A name that you type yourself is.
- Nothing is stored on your computer, and there is no telemetry.

Do you not want a map of yourself? [Opt out](https://machcone.taiwancapex.com/privacy) without signing in.

## Build it yourself

It is Go with no dependencies: `go build`, then `gh extension install .` in this folder. `go test ./...` needs no network. `MACHCONE_URL` points it at another copy of the site.

A wrong or missing count is a matter of the site: [open an issue there](https://github.com/taiwancapex/machcone/issues).

[MIT license](LICENSE). The name Machcone is not covered by it. This is not a product of GitHub.
