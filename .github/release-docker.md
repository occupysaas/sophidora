
## Run it with Docker

This starts Sophidora and its database, and asks for a password for your account. The
image is for amd64 and arm64.

```sh
mkdir sophidora && cd sophidora
curl -fsSLO https://raw.githubusercontent.com/@REPOSITORY@/@TAG@/compose.yaml
echo SOPHIDORA_VERSION=@VERSION@ > .env
docker compose up -d
docker compose run --rm sophidora add-user -email you@example.com -name "Your name" -admin
```

Then open <http://127.0.0.1:8080>. Only your computer can reach it.

The [README](https://github.com/@REPOSITORY@/blob/@TAG@/README.md#try-it) says more.

## Run the program itself

Each archive has one program and the licences of everything in it. It needs
PostgreSQL 18: `sophidora help` lists the settings. The programs for macOS and
Windows are not signed, so these systems warn about them.

## Check what you downloaded

```sh
sha256sum --ignore-missing -c SHA256SUMS
gh attestation verify sophidora_@VERSION@_linux_amd64.tar.gz --repo @REPOSITORY@
gh attestation verify oci://ghcr.io/@REPOSITORY@:@VERSION@ --repo @REPOSITORY@
```

Image: `ghcr.io/@REPOSITORY@:@VERSION@@@DIGEST@`
