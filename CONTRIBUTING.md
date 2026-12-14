# Contributing to AriDeck

Thanks for helping. This guide gets you from clone to pull request.

## Setup

You need Go 1.26+, Node 22+ and, for integration tests, Docker.

```sh
make web        # build the React app into web/dist
make build      # build bin/arideck with the UI inside
make test       # Go unit tests (race detector on)
make test-web   # frontend type check and tests
```

For UI work, run the Go service (`./bin/arideck`) and `cd web && npm run dev`; Vite serves on http://localhost:5173 and forwards `/api` to the service.

## Integration tests

```sh
cp deploy/asterisk/.env.example deploy/asterisk/.env   # set passwords
make pbx-up                                            # Asterisk 24 test server in Docker
make integration
make pbx-down
```

## How the code is organised

- Handlers in `internal/api` stay thin and call `internal/service`.
- Only `internal/ari` imports the ARI library.
- Every new ARI operation needs a unit test with the fake ARI and, where practical, an integration test.

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:` and so on); release notes are built from them.
- Sign off every commit to certify the [Developer Certificate of Origin](https://developercertificate.org/): `git commit -s`. There is no contributor agreement to sign.
- Keep pull requests focused, and make sure `make test test-web vet` passes.

## Reporting bugs and ideas

Open an issue using the templates. For security problems, see [SECURITY.md](SECURITY.md) instead.
