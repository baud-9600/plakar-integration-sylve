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
plakar pkg create ./manifest.yaml v0.1.7
plakar pkg add -allow-unsigned ./sylve_v0.1.7_<os>_<arch>.ptar
```

## Usage

```sh
plakar source add sylve sylve+backup://sylve.example.org \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/path/to/key

# one jail, VM or container per snapshot
plakar at /var/backups/plakar backup -o guest=<id> -o kind=jail @sylve
plakar at /var/backups/plakar backup -o guest=<id> -o kind=vm @sylve
plakar at /var/backups/plakar backup -o guest=<id> -o kind=container @sylve
plakar at /var/backups/plakar backup -o guest=<id> -o kind=vm -o pool=<pool> @sylve

plakar destination add sylve-restore sylve+backup://sylve.example.org \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/path/to/key
plakar at /var/backups/plakar restore -to @sylve-restore <snapshot-id>
```

`-o guest=<id>` is required. `-o kind=jail|vm|container` defaults to
`auto`, which searches the supported datasets for a jail, VM and container
matching the id. Use `-o pool=<pool>` to select a pool explicitly or when an
id exists in multiple pools. `mode=local` requires Plakar to run as root;
`mode=remote` runs `zfs` commands over SSH.

Restore refuses to overwrite an existing dataset unless
`-o force_restore=true` is passed; that destroys the target recursively.
`-o target=<dataset>` overrides the destination dataset name.

Container backups cover the container's ZFS dataset recursively; external
dataset mounts attached to a container are not included.

## Inventory

The `sylve-inventory` connector is for Plakar Control Plane. It accepts the
same connection options as the importer (`location`, `mode`, `conn_*`,
`ssh_retry_*`) and walks the pool's jail, VM and container datasets, reading
each guest's `.sylve/jail.json`, `.sylve/vm.json` or
`.sylve/container.json`.

Each entry has:

- URN: `urn:sylve:<host>:<kind>:<pool>:<id>`
- Resource: `sylve:jail`, `sylve:vm` or `sylve:container`
- Tags: `pool=<pool>`, `type=<kind>`
- Endpoint attributes: `guest`, `kind`, `pool` (importer options)
- Details: raw guest JSON configuration

Non-numeric datasets such as image datasets are skipped. The same guest id in
different pools is listed as separate entries with distinct URNs.

## Configuration

| Option | Required | Description |
|---|---|---|
| `location` | yes | Sylve host, e.g. `sylve+backup://sylve.example.org` |
| `mode` | yes | `local` or `remote`; remote runs `zfs` over SSH |
| `conn_method` | remote | `identity` or `password` |
| `conn_username` | remote | SSH user |
| `conn_identity_file` | identity | Private key path |
| `conn_identity_key` | identity | Private key content |
| `conn_password` | password | SSH password |
| `guest` | backup | Guest id (jail, VM or container) |
| `kind` | no | `auto`, `jail`, `vm`, or `container`; default `auto` |
| `pool` | no | ZFS pool when an id is ambiguous or explicit |
| `format` | no | For jails/containers: `files` (browseable hierarchy, default) or `dataset` (`zfs send` stream) |
| `target` | restore | Destination dataset instead of the recorded dataset |
| `force_restore` | restore | Destroy and replace an existing target dataset |
| `ssh_retry_count` | no | SSH connection retries, default `3` |
| `ssh_retry_delay` | no | Delay between retries, default `2s` |

## Snapshot layout

```
/manifest.json   guest kind, id, name, dataset and snapshot metadata
/dataset.zfs     full `zfs send -R` stream
```

## Notes

- Full `zfs send -R` streams are stored; cross-snapshot deduplication is not
  guaranteed.
- Jails and containers default to `format=files`: Plakar stores the file
  hierarchy individually, so files can be browsed and restored one by one and
  content deduplication applies. `format=dataset` keeps the `zfs send -R`
  stream layout instead.
- VM backups create a recursive native ZFS snapshot and keep it on the host,
  storing only a small manifest in Plakar (`mode=snapshot-only`); no VM data
  stream is deduplicated.
- The exporter buffers `dataset.zfs` until `manifest.json` is read, so
  restore does not depend on record order.

## License

ISC. Runner code derives from the Proxmox integration by Gilles Dubois.
