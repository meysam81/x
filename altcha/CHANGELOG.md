# Changelog

## 0.1.0 (2026-12-09)


### Features

* **altcha:** a bounded in-memory replay store for production use ([55107ca](https://github.com/meysam81/x/commit/55107ca28db1d2f298191bd579b1c56a0d7fb681))
* **altcha:** issue, verify and spend ALTCHA challenges once ([269d9cd](https://github.com/meysam81/x/commit/269d9cd1eec7c9dcd8a76f52575a5d8ed8ddfb65))
* **altcha:** pin the wire format with a reference solver and a vector ([2124921](https://github.com/meysam81/x/commit/212492186d2a3367dd6c02b19e73ec4ecd4bd7bf))
* **altcha:** replay store interface and its conformance suite ([67cfaf8](https://github.com/meysam81/x/commit/67cfaf8636a952cc96238a738c645e72fdd06759))


### Bug Fixes

* **altcha:** keep spent challenges past their expiry so a replay at the deadline fails ([a5391ee](https://github.com/meysam81/x/commit/a5391ee20b0f2f71698a1f9c0441b4f6dfa5325c))
* **altcha:** refuse a challenge whose parameters are not the service's ([e2eeb56](https://github.com/meysam81/x/commit/e2eeb569c1413eff167754b7f33cb3bbb46a84f9))
* **CI:** release 1.12.2 ([3d24fcb](https://github.com/meysam81/x/commit/3d24fcb67c2d58a6b75a00f36d4742c49c39a60c))
* **deps-security:** update module golang.org/x/crypto to v0.59.0 [security] ([#117](https://github.com/meysam81/x/issues/117)) ([2016ecb](https://github.com/meysam81/x/commit/2016ecb966dc56d9eab8e38970fe67caefbc666a))


### Documentation

* **altcha:** rate-limit before Verify, restart and error-text caveats, the memory store ([650e513](https://github.com/meysam81/x/commit/650e51372559c1950fbaaf96b9caff19c3d8c068))
