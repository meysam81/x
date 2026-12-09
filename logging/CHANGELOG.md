# Changelog

## [1.12.4](https://github.com/meysam81/x/compare/logging-v1.12.3...logging-v1.12.4) (2026-12-09)


### Bug Fixes

* **deps-security:** update module golang.org/x/sys to v0.44.0 [security] ([#107](https://github.com/meysam81/x/issues/107)) ([ccb621c](https://github.com/meysam81/x/commit/ccb621c3263ffc2c3c473c00f59d7e808e0bf17e))

## [1.12.3](https://github.com/meysam81/x/compare/logging-v1.12.2...logging-v1.12.3) (2026-02-24)


### Bug Fixes

* add go doc to modules ([c186d76](https://github.com/meysam81/x/commit/c186d7656f8574fba53da28232d13453d75c3d3c))

## [1.12.2](https://github.com/meysam81/x/compare/logging-v1.0.0...logging-v1.12.2) (2026-02-19)


### Features

* add logging with zerolog ([bfc7c8b](https://github.com/meysam81/x/commit/bfc7c8bc2838ff5ba8154e44053029a833f86dfb))
* **chimux:** disable healthcheck logging by default ([98c1d06](https://github.com/meysam81/x/commit/98c1d06b27c2a6b7941afbfb9c36c1f5e2a60549))
* create monorepo per-dir module for reduced dependency hell ([7072769](https://github.com/meysam81/x/commit/7072769bfc890c146b7caf12af6edc8d0f0f31c4))
* **logging:** add http middleware ([d4718a6](https://github.com/meysam81/x/commit/d4718a68a5d575ae8b240a72287b775241c9b53c))
* **logging:** return a pointer to the logger instead ([b663d33](https://github.com/meysam81/x/commit/b663d33489f7f84bff1dc8c024a89c43504da1bb))


### Bug Fixes

* **CI:** release 1.12.2 ([3d24fcb](https://github.com/meysam81/x/commit/3d24fcb67c2d58a6b75a00f36d4742c49c39a60c))
* **logging:** pass timeformat to the console writer ([a3a879a](https://github.com/meysam81/x/commit/a3a879a15c7a2bddb018b33a876016e080d3cf4f))
* **logging:** return non-pointer logger with caller attached ([2dc2f1d](https://github.com/meysam81/x/commit/2dc2f1d21f64dbd2178815b0d528790528e38fad))
* rename files to comply with go community ([593eb2d](https://github.com/meysam81/x/commit/593eb2d652be45f6b87d461ea3c9ea1cad8902ea))
* simplify log colors with enabled input ([a39087f](https://github.com/meysam81/x/commit/a39087f4d4796e0d213543949076c1b419e1a3eb))
* simplify log level argument ([ac6ca0a](https://github.com/meysam81/x/commit/ac6ca0aac8ce7dedef538a847be98f9a64bd6093))
