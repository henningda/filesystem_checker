# Filesystem checker

A small filesystem checker and [Prometheus](https://prometheus.io/) exporter
that checks whether the paths you give it still respond, and emits the result
of those checks as metrics to your Prometheus server or other monitoring
system.

It is based on
[teralytics/filesystem_liveness_exporter](https://github.com/teralytics/filesystem_liveness_exporter),
with the mount-point discovery replaced by explicitly listed paths. See
[Differences from the original](#differences-from-the-original) below.

Every path you pass on the command line is checked on each scrape of
`/metrics`. Checks are performed concurrently, one goroutine per path, and a
scrape waits at most `-check.timeout` seconds for them, so a single
unresponsive path neither delays the checks of the others nor makes the whole
scrape time out. A path that has not answered by then is reported as failed
and timed out.

If your filesystem responds to `readdir()` on a directory when the underlying
backing device is unresponsive (for example, because the `readdir()` is
cached), then the test result will not be faithful.

## Usage

Paths are passed as positional arguments. The trailing slash decides how a
path is checked:

- a path ending in `/` is treated as a directory and checked with `readdir()`,
- any other path is treated as a file and checked with `read()`.

```sh
filesystem_checker -web.listen-address :10458 \
  /mnt/nfs-share/ /mnt/cephfs/ /mnt/nfs-share/canary.txt
```

Metrics are then available at `http://localhost:10458/metrics`.

Run `filesystem_checker -?` to get information on the flags:

- `-check.timeout`: seconds a scrape waits for each check before it reports
  the path as failed and timed out (default 5). Keep it below the scrape
  timeout of Prometheus (10 seconds by default). The HTTP write timeout is 5
  seconds more than this.
- `-web.listen-address`: a standard `host:port` or `:port` address to
  listen on (default `:10458`).
- `-verbose`: whether to print verbose liveness checks on standard error.

A minimal Prometheus scrape configuration:

```yaml
scrape_configs:
  - job_name: filesystem_checker
    static_configs:
      - targets: ['localhost:10458']
```

## Metrics

Every metric carries a `mountpoint` label holding the checked path exactly as
it was given on the command line.

For every checked path:

- `filesystem_checker_live`: a gauge, 1 or 0, whether the path responded to
  `readdir()` or `read()`.
- `filesystem_checker_error`: a gauge, 1 or 0, whether the path failed to
  `readdir()` or `read()` in the last check.
- `filesystem_checker_timed_out`: a gauge, 1 or 0, whether the check had not
  returned within `-check.timeout`. A timed-out path also has
  `filesystem_checker_error` 1 and `filesystem_checker_live` 0.
- `filesystem_checker_scan_duration_seconds`: a gauge measuring how long the
  path took to respond. For a path that timed out, it is how long its check
  has been running, so it keeps growing while the path hangs.

And, for directories only (paths ending in `/`):

- `filesystem_checker_children`: a gauge showing the number of entries in the
  directory.

## Building

The program is plain Go with no external dependencies:

```sh
go build
```

To cross-compile for Linux, as the checked-in
`filesystem_checker_linuxamd64` binary was built:

```sh
GOOS=linux GOARCH=amd64 go build -o filesystem_checker_linuxamd64
```

## Differences from the original

Compared to
[teralytics/filesystem_liveness_exporter](https://github.com/teralytics/filesystem_liveness_exporter):

- **Explicit paths instead of mount point discovery.** The original scanned
  the mount table and checked every mounted filesystem of a matching type.
  This version checks exactly the paths passed as arguments, so the
  `-check.fstypes` and `-check.read-file` flags are gone along with the
  mount-table parsing code.
- **Files and directories in one run.** The original checked either the mount
  points or one file name under each mount point. Here the trailing slash on
  each argument selects `readdir()` or `read()` per path, so both kinds of
  check can be mixed in a single invocation.
- **Renamed metrics.** `vfs_filesystem_live`, `vfs_filesystem_error` and
  `vfs_filesystem_scan_duration_seconds` are now `filesystem_checker_live`,
  `filesystem_checker_error` and `filesystem_checker_scan_duration_seconds`.
- **New metric.** `filesystem_checker_children` reports the number of entries
  found in each checked directory.
- **Checks run in-process.** The original re-executed its own binary as a
  subprocess per check and killed it when the timeout expired. This version
  performs the check directly in a goroutine. A read that hangs in the
  kernel cannot be aborted, so a hung check is left running, and a scrape
  stops waiting for it after `-check.timeout` and reports the path as timed
  out. Later scrapes do not start another check of that path while the hung
  one is still running; they wait for that one, again for at most
  `-check.timeout`. A path that hangs for good therefore holds one goroutine
  and one thread, not one more for every scrape.
- **Errors are reported as errors.** The original treated `EPERM` and
  `ENOTDIR` as evidence that the filesystem was alive. Since the paths are
  now chosen explicitly, those results mean the check did not do what was
  asked, and they are reported as failures instead.

## License

This program is distributed under the [Apache 2.0](LICENSE) license.
