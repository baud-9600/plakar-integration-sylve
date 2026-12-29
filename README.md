# Plakar integration for Sylve jails and virtual machines

[![build](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml/badge.svg)](https://github.com/baud-9600/plakar-integration-sylve/actions/workflows/build.yml)
[![Open Weights Endorsed](https://kongeskog.github.io/boycott-claude/badges/open-weights-endorsed.svg)](https://kongeskog.github.io/boycott-claude/) [![Built Without Claude](https://kongeskog.github.io/boycott-claude/badges/no-claude.svg)](https://kongeskog.github.io/boycott-claude/)

Plakar connector for Sylve guests on FreeBSD ZFS hosts. Backs up a jail or
VM with a recursive ZFS snapshot, streams `zfs send -R` into Plakar, and
removes the temporary snapshot. Restore pipes the stream into `zfs receive -F`.

Modelled on the Plakar Proxmox integration; the SSH/local runner is adapted
from gillesdubois/plakar-integration-proxmox (ISC).

## Usage

```sh
go build -o sylveImporter ./plugin/importer
go build -o sylveExporter ./plugin/exporter
plakar pkg create ./manifest.yaml v0.1.1
plakar pkg add -allow-unsigned ./sylve_v0.1.1_freebsd_amd64.ptar

plakar source add sylve sylve+backup://10.10.10.99 \
    mode=remote conn_method=identity conn_username=root \
    conn_identity_file=/usr/local/etc/plakar/id_ed25519

# one jail or VM per snapshot
plakar at /backup/plakar backup -o guest=152 -o kind=jail @sylve
plakar at /backup/plakar backup -o guest=131 -o kind=vm -o pool=vmpool @sylve
plakar at /backup/plakar restore -to @sylve-restore <snapshot-id>
```

Restore refuses to overwrite an existing dataset unless
`-o force_restore=true` is passed; that destroys the target recursively.
`-o target=<dataset>` overrides the destination dataset name.

## Status

- Backup verified on FreeBSD 15.2 with Plakar 1.1.7 on jail 120: 25 MiB
  snapshot, 11 MiB stored, 12 seconds.
- Restore was not verified on a live guest.
- Full `zfs send -R` streams; cross-snapshot deduplication is not guaranteed.
- No inventory connector yet.

## License

ISC. Runner code derives from the Proxmox integration by Gilles Dubois.
