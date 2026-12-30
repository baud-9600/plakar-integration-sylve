# Plakar integration for Sylve jails, VMs and containers

[![build](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml/badge.svg)](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml)
[![Open Weights Endorsed](https://kongeskog.github.io/boycott-claude/badges/open-weights-endorsed.svg)](https://kongeskog.github.io/boycott-claude/) [![Built Without Claude](https://kongeskog.github.io/boycott-claude/badges/no-claude.svg)](https://kongeskog.github.io/boycott-claude/)

Plakar connector for Sylve guests on FreeBSD ZFS hosts. Jails and Podman
containers are backed up as browseable file hierarchies by default, with
optional `zfs send -R` dataset streams. VMs create a native recursive ZFS
snapshot on the host and store only a small manifest in Plakar. An inventory
connector lists jails, VMs and containers for Plakar Control Plane.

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

# jails and containers: file hierarchy (default)
plakar at /var/backups/plakar backup -o guest=<id> -o kind=jail @sylve
plakar at /var/backups/plakar backup -o guest=<id> -o kind=container @sylve

# jails and containers: zfs send stream instead
plakar at /var/backups/plakar backup -o guest=<id> -o kind=jail -o format=dataset @sylve

# VMs: native ZFS snapshot + manifest-only Plakar snapshot
plakar at /var/backups/plakar backup -o guest=<id> -o kind=vm @sylve
plakar at /var/backups/plakar backup -o guest=<id> -o kind=vm -o pool=<pool> @sylve
```

`-o guest=<id>` is required. `-o kind=jail|vm|container` defaults to
`auto`, which searches the supported datasets for a jail, VM and container
matching the id. Use `-o pool=<pool>` to select a pool explicitly or when an
id exists in multiple pools. `mode=local` requires Plakar to run as root;
`mode=remote` uses SSH and SFTP.

For jails and containers, `-o format=files` is the default: the guest's
ZFS snapshot is walked and stored as individual files, so files can be
browsed and restored one by one with content deduplication. `-o format=dataset`
stores the full `zfs send -R` stream instead.

## Restore

File-hierarchy snapshots are restored through Plakar like any filesystem
snapshot:

```sh
plakar at /var/backups/plakar restore -to /path/to/restore <snapshot-id>
```

Dataset-stream snapshots restore through a Sylve destination:

```sh
plakar destination add sylve-restore sylve+backup://sylve.example.org \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/path/to/key
plakar at /var/backups/plakar restore -to @sylve-restore <snapshot-id>
```

Restore refuses to overwrite an existing dataset unless
`-o force_restore=true` is passed; that destroys the target recursively.
`-o target=<dataset>` overrides the destination dataset name.

VM snapshots keep the native ZFS snapshot on the host (name recorded in
`manifest.json`); use ZFS snapshot rollback, clone or send to restore them.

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
| `format` | no | For jails/containers: `files` (default) or `dataset` |
| `target` | restore | Destination dataset instead of the recorded dataset |
| `force_restore` | restore | Destroy and replace an existing target dataset |
| `ssh_retry_count` | no | SSH connection retries, default `3` |
| `ssh_retry_delay` | no | Delay between retries, default `2s` |

## Snapshot layouts

Jails and containers with `format=files` (default):

```
/<file hierarchy>   directories, regular files and symlinks from the ZFS snapshot
```

Jails and containers with `format=dataset`:

```
/manifest.json   guest kind, id, name, dataset and snapshot metadata
/dataset.zfs     full `zfs send -R` stream
```

VMs (snapshot-only):

```
/manifest.json   guest metadata plus mode=snapshot-only and native snapshot name
```

## Notes

- File-hierarchy backups use Plakar content deduplication and allow individual
  file restore. The temporary ZFS snapshot is removed after the backup
  completes.
- Dataset streams use full `zfs send -R`; cross-snapshot deduplication is not
  guaranteed.
- VM backups keep the recursive ZFS snapshot on the host and do not stream
  disk data into Plakar.
- External ZFS datasets mounted into a jail or container are not included.
- The dataset exporter buffers `dataset.zfs` until `manifest.json` is read,
  so restore does not depend on record order.

## License

ISC. Runner code derives from the Proxmox integration by Gilles Dubois.
