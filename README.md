# Plakar integration for Sylve jails, VMs and containers

[![build](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml/badge.svg)](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml)
[![Open Weights Endorsed](https://kongeskog.github.io/boycott-claude/badges/open-weights-endorsed.svg)](https://kongeskog.github.io/boycott-claude/) [![Built Without Claude](https://kongeskog.github.io/boycott-claude/badges/no-claude.svg)](https://kongeskog.github.io/boycott-claude/)

Plakar connector for Sylve guests on FreeBSD ZFS hosts. Backs up a jail, VM or
Podman container with a recursive ZFS snapshot, streams `zfs send -R` into
Plakar, and removes the temporary snapshot. Restore streams the saved
`zfs send` data into `zfs receive -F`. An inventory connector lists jails,
VMs and containers for Plakar Control Plane.

Modelled on the Plakar Proxmox integration; the SSH/local runner is adapted
from gillesdubois/plakar-integration-proxmox (ISC).

## Install

```sh
go build -o sylveImporter ./plugin/importer
go build -o sylveExporter ./plugin/exporter
go build -o sylveInventory ./plugin/inventory
plakar pkg create ./manifest.yaml v0.1.4
plakar pkg add -allow-unsigned ./sylve_v0.1.4_freebsd_amd64.ptar
```

## Usage

```sh
plakar source add sylve sylve+backup://srv01.asdfghasdfgh.de \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/usr/local/etc/plakar/id_ed25519

# one jail, VM or container per snapshot
plakar at /backup backup -o guest=152 -o kind=jail @sylve
plakar at /backup backup -o guest=112 -o kind=vm @sylve
plakar at /backup backup -o guest=7 -o kind=container @sylve
plakar at /backup backup -o guest=131 -o kind=vm -o pool=vmpool @sylve

plakar destination add sylve-restore sylve+backup://srv01.asdfghasdfgh.de \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/usr/local/etc/plakar/id_ed25519
plakar at /backup restore -to @sylve-restore <snapshot-id>
```

`-o guest=<id>` is required. `-o kind=jail|vm|container` defaults to
`auto`, which tries jail datasets (`rpool/sylve/jails/<id>`,
`vmpool/sylve/jails/<id>`), VM datasets
(`rpool/sylve/virtual-machines/<id>`, `vmpool/sylve/virtual-machines/<id>`)
then container datasets (`rpool/sylve/containers/<id>`,
`vmpool/sylve/containers/<id>`). Use `-o pool=<pool>` to select a pool
explicitly or when an id exists in multiple pools.

Restore refuses to overwrite an existing dataset unless
`-o force_restore=true` is passed; that destroys the target recursively.
`-o target=<dataset>` overrides the destination dataset name.

Container backups cover the container's ZFS dataset recursively; external
dataset mounts attached to a container are not included.

## Inventory

The `sylve-inventory` connector is for Plakar Control Plane. It accepts the
same connection options as the importer (`location`, `mode`, `conn_*`,
`ssh_retry_*`) and walks the `rpool` and `vmpool` jail, VM and container
datasets, reading each guest's `.sylve/jail.json`, `.sylve/vm.json` or
`.sylve/container.json`.

Each entry has:

- URN: `urn:sylve:<host>:<kind>:<pool>:<id>`
- Resource: `sylve:jail`, `sylve:vm` or `sylve:container`
- Tags: `pool=<pool>`, `type=<kind>`
- Endpoint attributes: `guest`, `kind`, `pool` (importer options)
- Details: raw guest JSON configuration

The same guest id in different pools is listed as separate entries with
distinct URNs. Non-numeric datasets such as `sylve/containers/images` are
skipped.

## Configuration

| Option | Required | Description |
|---|---|---|
| `location` | yes | Sylve host, e.g. `sylve+backup://srv01.asdfghasdfgh.de` |
| `mode` | yes | `local` or `remote`; remote runs `zfs` over SSH; `local` requires root |
| `conn_method` | remote | `identity` or `password` |
| `conn_username` | remote | SSH user |
| `conn_identity_file` | identity | Private key path |
| `conn_identity_key` | identity | Private key content |
| `conn_password` | password | SSH password |
| `guest` | backup | Guest id (jail, VM or container) |
| `kind` | no | `auto`, `jail`, `vm`, or `container`; default `auto` |
| `pool` | no | ZFS pool when an id is ambiguous or explicit |
| `target` | restore | Destination dataset instead of the recorded dataset |
| `force_restore` | restore | Destroy and replace an existing target dataset |
| `ssh_retry_count` | no | SSH connection retries, default `3` |
| `ssh_retry_delay` | no | Delay between retries, default `2s` |

## Snapshot layout

```
/manifest.json   guest kind, id, name, dataset and snapshot metadata
/dataset.zfs     full `zfs send -R` stream
```

## Status

Tested on 2026-12-30 on srv01, FreeBSD 15.2-STABLE, Plakar 1.1.7, plugin
v0.1.4:

- Jail 120 (`alpine`): `kind=auto` selected jail; 25 MiB snapshot, 11 MiB
  stored, about 12 seconds. Manifest recorded `kind=jail`, dataset
  `rpool/sylve/jails/120`.
- VM 112 (`pbx`): both `kind=vm` and `kind=auto` selected VM; about 1 MiB
  snapshot, 1.5-2.6 MiB stored, 8-11 seconds. Manifest recorded `kind=vm`,
  dataset `rpool/sylve/virtual-machines/112`.
- Temporary `plakar-*` ZFS snapshots were removed after each backup.
- Wrong-kind requests fail, and duplicate VM ids across pools report
  `exists in multiple pools; set pool=`.
- Restore refusal for existing jail and VM datasets was verified.
- Restore order bug fixed in v0.1.2: `dataset.zfs` may arrive before
  `manifest.json`, so the exporter buffers the stream to a temporary file
  until the manifest is read. Restoring into a new live dataset was not
  verified on a production guest.
- Container 159 (`test`): both `kind=container` and `kind=auto` selected
  container; 52 KiB snapshot, 1.5-1.7 MiB stored, 2.4-2.8 seconds. Manifest
  recorded `kind=container`, dataset `rpool/sylve/containers/159`; temporary
  ZFS snapshot removed; restore refusal for the existing dataset verified.
- Inventory tested in both `mode=local` and `mode=remote`: 54 entries
  (38 jails, 15 VMs, 1 container). Remote mode resolved container 159 as
  `test`; duplicate VM 140 appears separately for `rpool` and `vmpool`.
- Unit tests cover container resolution, auto-detection, metadata naming and
  inventory listing.
- Full `zfs send -R` streams; cross-snapshot deduplication is not guaranteed.

## License

ISC. Runner code derives from the Proxmox integration by Gilles Dubois.
