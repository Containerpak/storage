# Storage Driver Protocol v1

## Connection

The client opens a private Unix socket, writes one JSON request followed by a newline, reads one JSON response, and closes the connection. A frame cannot exceed 1 MiB. Socket directories use mode `0700`, sockets use mode `0600`, and Linux servers accept only peers with the same user ID.

```json
{"version":1,"id":"1824:1","method":"probe","payload":{}}
```

```json
{"version":1,"id":"1824:1","result":{"name":"fvs","version":"1","protocol":1,"capabilities":["prepare","verify","remove","gc"]}}
```

Errors use a stable code and a diagnostic message:

```json
{"version":1,"id":"1824:2","error":{"code":"invalid_request","message":"storage: invalid request"}}
```

## Prepare

Layer order in a request follows image order, with the base layer first. `lower_dirs` uses OverlayFS priority order, with the highest layer first.

```json
{"version":1,"id":"1824:3","method":"prepare","payload":{"layers":["base","application"],"clear_privileged_bits":true,"overlay_whiteouts":true,"prune_loose_blocks":true}}
```

```json
{"version":1,"id":"1824:3","result":{"lower_dirs":["/driver/layers/application/rootfs","/driver/layers/base/rootfs"]}}
```

`existing_only` forbids new materialization. Each returned directory must be persistent, immutable while indexed, and located below the assigned driver root. Publication must be atomic. An interrupted operation may leave private partial data, but it must not replace a valid checkout or enter the runtime index.

`overlay_whiteouts` asks the driver to expose OCI whiteouts in a form accepted by rootless OverlayFS. `clear_privileged_bits` removes setuid and setgid bits from the derived checkout. `prune_loose_blocks` allows the driver to reclaim source representations after it has published and synchronized an equivalent recoverable object.

## Verify and repair

`verify` checks every requested checkout against the authoritative source. A repair creates a new checkout and atomically replaces the damaged derived directory. It must not mutate source layer metadata.

```json
{"version":1,"id":"1824:4","method":"verify","payload":{"layers":["base","application"],"repair":true}}
```

## Remove and garbage collection

`remove` deletes derived data for explicit layer identifiers. `gc` compares the driver's prepared set with `live_layers`. Without `apply`, it reports candidates. With `apply`, it removes those candidates and reports the same result.

The source store remains authoritative. Driver removal and garbage collection must never delete source layers.

## Runtime index

cpak validates every returned path, then atomically updates a mode `0600` JSON index under the driver root:

```json
{"format":1,"driver":"fvs","layers":{"base":"/driver/layers/base/rootfs","application":"/driver/layers/application/rootfs"}}
```

Application launch reads this index, resolves the requested layer set, and gives the ordered directories directly to OverlayFS.

## Failure rules

- Reject unknown request fields and trailing JSON values.
- Reject empty, duplicate, or path-like layer identifiers.
- Reject a result that escapes the assigned driver root through a direct path or symlink.
- Keep the previous runtime index when preparation fails.
- Keep completed per-layer checkouts so an interrupted batch can resume.
- Stop the service after the maintenance operation completes.
