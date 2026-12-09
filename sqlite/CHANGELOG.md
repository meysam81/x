# Changelog

## Upgrading

- **WAL really applies.** Earlier releases never applied the journal mode they claimed (the DSN keys were unknown to both drivers), so existing databases are in rollback-journal mode. The first open after upgrading converts the file to WAL; the setting is persistent in the file. `WithJournalMode("delete")` opts out.
- **A plain file copy is no longer a complete backup.** In WAL mode committed data may live in the `-wal` file until a checkpoint. Back up with `VACUUM INTO`, the SQLite online backup (`.backup`), or copy `.db`, `-wal` and `-shm` together while no process has the database open. Downgrading leaves `-wal` and `-shm` files beside the database.
- **Deferred transactions.** The default transaction is deferred. A transaction that reads, then writes, fails at once with `SQLITE_BUSY` when another connection has written since its first read; the busy timeout is not consulted. Measured under 4 writers, 6 readers and one long reader for 30 s: about 79% of write attempts failed with the cgo driver and about 99% with the pure-Go driver. Start such transactions with `WithTxLock("immediate")`, or write in one statement.
- **`WithTxLock("immediate")` makes every transaction a writer.** A transaction that only reads still takes the write lock when it begins, on both drivers, so a long one starves every writer (a concurrent writer gets "database is locked" after the busy timeout). The one exception is the pure-Go driver (modernc.org/sqlite) with a transaction opened with `sql.TxOptions{ReadOnly: true}`, which does not block writers; the cgo driver (mattn/go-sqlite3) takes the lock even then. Under immediate, read outside a transaction, or keep read transactions short.
- **In-memory databases.** `":memory:"` lives in one connection. The pool closes a connection idle for 60 s (`WithConnMaxIdleTime`, seconds) or older than 600 s (`WithConnMaxLifetime`), and the database goes with it; with `WithConnMaxOpen` above 1 each connection has its own empty database. For an in-memory database set both durations to 0 (unlimited) and keep one connection. `file::memory:?cache=shared` is refused.
- **Also true after the upgrade:** the default busy timeout is 5 s on both drivers (the pure-Go build used 0), foreign keys stay off unless `WithForeignKeys(true)`, and `file:` paths are refused.

## [1.13.0](https://github.com/meysam81/x/compare/sqlite-v1.12.5...sqlite-v1.13.0) (2026-12-09)


### Bug Fixes

* **sqlite:** add a driver-independent unique violation check ([5ec4779](https://github.com/meysam81/x/commit/5ec47794c5be5249ce2b926cd7669173b9f1d178))
* **sqlite:** apply journal mode to every connection and add foreign keys, busy timeout, synchronous and tx lock options ([552a341](https://github.com/meysam81/x/commit/552a341c6d0939ea9477bac7dfc28edfa21efdc7))
* **sqlite:** document the WAL conversion, backups, transaction locks and in-memory limits ([c9b064d](https://github.com/meysam81/x/commit/c9b064d427812f40acb1feb2257068899c7ea32b))
* **sqlite:** keep group-writable files, refuse file: paths, honour every mode and bound the busy timeout ([4e5a425](https://github.com/meysam81/x/commit/4e5a425aa384368e802f1c01a893eaf0e8d0344c))
* **sqlite:** validate mode, honour read-only opens and clean the path before escaping ([d7aef5e](https://github.com/meysam81/x/commit/d7aef5e384e6c25b79d042acaa3d64683aa97b6a))

## [1.12.5](https://github.com/meysam81/x/compare/sqlite-v1.12.4...sqlite-v1.12.5) (2026-11-15)


### Bug Fixes

* **sqlite:** allow in-memory dsn ([e280136](https://github.com/meysam81/x/commit/e2801366db35cf8f48c9d7ba75593aa4185eeed5))

## [1.12.4](https://github.com/meysam81/x/compare/sqlite-v1.12.3...sqlite-v1.12.4) (2026-02-24)


### Bug Fixes

* add go doc to modules ([c186d76](https://github.com/meysam81/x/commit/c186d7656f8574fba53da28232d13453d75c3d3c))

## [1.12.3](https://github.com/meysam81/x/compare/sqlite-v1.12.2...sqlite-v1.12.3) (2026-02-19)


### Bug Fixes

* **deps:** update module github.com/mattn/go-sqlite3 to v1.14.34 ([#34](https://github.com/meysam81/x/issues/34)) ([eb26ffe](https://github.com/meysam81/x/commit/eb26ffe1f7544171f2abbf5dc1d24367dec33dc3))
* **deps:** update module modernc.org/sqlite to v1.46.1 ([#55](https://github.com/meysam81/x/issues/55)) ([c735690](https://github.com/meysam81/x/commit/c7356901a1d547258b2409052a3596d9f61b53bf))

## [1.12.2](https://github.com/meysam81/x/compare/sqlite-v1.0.0...sqlite-v1.12.2) (2026-02-19)


### Features

* create monorepo per-dir module for reduced dependency hell ([7072769](https://github.com/meysam81/x/commit/7072769bfc890c146b7caf12af6edc8d0f0f31c4))
* initial commit ([078b9ab](https://github.com/meysam81/x/commit/078b9ab1cd30890e43506636f13b7e63b93a9054))


### Bug Fixes

* allow cgo disabled builds for sqlite ([cc1230e](https://github.com/meysam81/x/commit/cc1230eac50b666704e387bc37ca66ccaee2a1c7))
* **CI:** release 1.12.2 ([3d24fcb](https://github.com/meysam81/x/commit/3d24fcb67c2d58a6b75a00f36d4742c49c39a60c))
* modify the engine per cgo build tag ([c30ffe5](https://github.com/meysam81/x/commit/c30ffe52a07fb87b69fcb62998488855b9d369f2))
* rename files to comply with go community ([593eb2d](https://github.com/meysam81/x/commit/593eb2d652be45f6b87d461ea3c9ea1cad8902ea))
