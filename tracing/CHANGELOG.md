# Changelog

## [1.13.1](https://github.com/meysam81/x/compare/tracing-v1.13.0...tracing-v1.13.1) (2026-12-25)


### Bug Fixes

* **deps-security:** update module github.com/grpc-ecosystem/grpc-gateway/v2 to v2.29.0 [security] ([#133](https://github.com/meysam81/x/issues/133)) ([0c0b1db](https://github.com/meysam81/x/commit/0c0b1db417134cbcc089a1d1c9fab17b2a6f9fc4))
* **deps-security:** update module go.opentelemetry.io/otel to v1.47.0 [security] ([#100](https://github.com/meysam81/x/issues/100)) ([7fa97b7](https://github.com/meysam81/x/commit/7fa97b7156e114ee8c08e931160ef12dc8cc6c18))
* **deps-security:** update module go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp to v1.45.0 [security] ([#102](https://github.com/meysam81/x/issues/102)) ([7afcc91](https://github.com/meysam81/x/commit/7afcc914e0b150599191206fca95ff761349d17b))
* **deps-security:** update module go.opentelemetry.io/otel/sdk to v1.47.0 [security] ([#103](https://github.com/meysam81/x/issues/103)) ([dbf1e10](https://github.com/meysam81/x/commit/dbf1e10a29067d80c2bdb616c45232ecf737294e))
* **deps-security:** update module go.opentelemetry.io/otel/trace to v1.47.0 [security] ([#119](https://github.com/meysam81/x/issues/119)) ([5e0ac0e](https://github.com/meysam81/x/commit/5e0ac0e43ded9a9226e3648c36e708619e63cebb))
* **deps-security:** update module golang.org/x/net to v0.62.0 [security] ([#106](https://github.com/meysam81/x/issues/106)) ([65d3a07](https://github.com/meysam81/x/commit/65d3a07260dd16ded6e6829de5a663c6f7f7b26c))
* **deps-security:** update module golang.org/x/net to v0.64.0 [security] ([#128](https://github.com/meysam81/x/issues/128)) ([55e9ba0](https://github.com/meysam81/x/commit/55e9ba053d3cbcd376f026c5bc22c0b716035b0c))
* **deps-security:** update module google.golang.org/grpc to v1.83.2 [security] ([#109](https://github.com/meysam81/x/issues/109)) ([db0a62d](https://github.com/meysam81/x/commit/db0a62d1095bc3fd08cff7b1c96b6938641d546d))
* **tracing:** build the resource without a schema URL so any otel sdk can merge it ([#134](https://github.com/meysam81/x/issues/134)) ([4158d56](https://github.com/meysam81/x/commit/4158d56aaa2f34dbc7ec0d350bafe8ba3475005d))

## [1.13.0](https://github.com/meysam81/x/compare/tracing-v1.12.5...tracing-v1.13.0) (2026-11-15)


### Features

* **chimux:** readiness endpoint, probe-aware metrics, tracing fixes ([#95](https://github.com/meysam81/x/issues/95)) ([fff2410](https://github.com/meysam81/x/commit/fff2410e19353b1ae9cc28a8c68592aa7d8b57f3))

## [1.12.5](https://github.com/meysam81/x/compare/tracing-v1.12.4...tracing-v1.12.5) (2026-02-24)


### Bug Fixes

* add go doc to modules ([c186d76](https://github.com/meysam81/x/commit/c186d7656f8574fba53da28232d13453d75c3d3c))

## [1.12.4](https://github.com/meysam81/x/compare/tracing-v1.12.3...tracing-v1.12.4) (2026-02-21)


### Bug Fixes

* remove replace for dependencies to x/logging ([73e0edc](https://github.com/meysam81/x/commit/73e0edc2fb92bd7a69b706443864d7a4afa33760))

## [1.12.3](https://github.com/meysam81/x/compare/tracing-v1.12.2...tracing-v1.12.3) (2026-02-19)


### Bug Fixes

* **deps:** update module github.com/go-chi/chi/v5 to v5.2.5 ([#45](https://github.com/meysam81/x/issues/45)) ([19069ee](https://github.com/meysam81/x/commit/19069eefc07f43ae78f07e3a4100b679042b343b))
* **deps:** update opentelemetry-go monorepo to v1.40.0 ([#48](https://github.com/meysam81/x/issues/48)) ([5317ea4](https://github.com/meysam81/x/commit/5317ea4ed06ad61812497001e3aa22171ce09135))

## [1.12.2](https://github.com/meysam81/x/compare/tracing-v1.0.0...tracing-v1.12.2) (2026-02-19)


### Features

* add OTEL tracing lib ([fbf3b80](https://github.com/meysam81/x/commit/fbf3b805c5ec63c02291187777cafaa98e1e0487))
* create monorepo per-dir module for reduced dependency hell ([7072769](https://github.com/meysam81/x/commit/7072769bfc890c146b7caf12af6edc8d0f0f31c4))


### Bug Fixes

* allow overriding tracer shutdown timeout ([e631e6e](https://github.com/meysam81/x/commit/e631e6e35dc88cfa8163143eb476c5eb52936e2a))
* **CI:** release 1.12.2 ([3d24fcb](https://github.com/meysam81/x/commit/3d24fcb67c2d58a6b75a00f36d4742c49c39a60c))
* close trace on context signal ([56735ec](https://github.com/meysam81/x/commit/56735ecc094a1007b8e50848686d544451c525ce))
* do not pass otlp endpoint if none is provided ([3360a94](https://github.com/meysam81/x/commit/3360a94fff445d2529de6ab2afd2fb513862a0d0))
