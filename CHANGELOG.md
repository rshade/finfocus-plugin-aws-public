# Changelog

## [0.3.7](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.6...v0.3.7) (2026-12-30)


### Bug Fixes

* **deps:** update module go.yaml.in/yaml/v3 to v4 ([#574](https://github.com/rshade/finfocus-plugin-aws-public/issues/574)) ([383dbdf](https://github.com/rshade/finfocus-plugin-aws-public/commit/383dbdfa3c7c2583e80e6fda36688db20d5ac39c))

## [0.3.6](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.5...v0.3.6) (2026-12-29)


### Features

* **pricing:** price Multi-AZ RDS instances at AWS Multi-AZ rates ([#577](https://github.com/rshade/finfocus-plugin-aws-public/issues/577)) ([65f1786](https://github.com/rshade/finfocus-plugin-aws-public/commit/65f17866888c71edba2ced06c00246fe5a209809)), refs [#561](https://github.com/rshade/finfocus-plugin-aws-public/issues/561)


### Bug Fixes

* **deps:** build releases with Go 1.27.5 and block on vulnerabilities ([#575](https://github.com/rshade/finfocus-plugin-aws-public/issues/575)) ([24849db](https://github.com/rshade/finfocus-plugin-aws-public/commit/24849db4ad6bd9af64c115578d7f37a5a2c8c047))
* **deps:** update go dependencies ([#571](https://github.com/rshade/finfocus-plugin-aws-public/issues/571)) ([04bba3d](https://github.com/rshade/finfocus-plugin-aws-public/commit/04bba3d85242c8b9f174eb16520814e0149d01ab))
* **ecs:** price Fargate services from the linked task definition ([#578](https://github.com/rshade/finfocus-plugin-aws-public/issues/578)) ([2d9ab6b](https://github.com/rshade/finfocus-plugin-aws-public/commit/2d9ab6bbfac9523f29430f37280c04a9ff2b6d0b))

## [0.3.5](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.4...v0.3.5) (2026-12-20)


### Bug Fixes

* **capabilities:** use served plugin metadata for Supports ([#564](https://github.com/rshade/finfocus-plugin-aws-public/issues/564)) ([dec6483](https://github.com/rshade/finfocus-plugin-aws-public/commit/dec648395dc5c97c64a2ee93200c2862bd3fcb8f))
* **plugin:** mark actual cost results as estimated ([#560](https://github.com/rshade/finfocus-plugin-aws-public/issues/560)) ([5b82fe6](https://github.com/rshade/finfocus-plugin-aws-public/commit/5b82fe6a0e73a1861a62a45215b5e207b7e47020))
* **plugin:** price EKS clusters without a version or SKU ([#563](https://github.com/rshade/finfocus-plugin-aws-public/issues/563)) ([9e93556](https://github.com/rshade/finfocus-plugin-aws-public/commit/9e935564b6b2ec8606b467bcf441aad572a50fb6))
* **plugin:** show defaulted ECS Fargate inputs in billing detail ([#565](https://github.com/rshade/finfocus-plugin-aws-public/issues/565)) ([0f22395](https://github.com/rshade/finfocus-plugin-aws-public/commit/0f223956f20f47868c7eaa51251dcdf681f71722)), closes [#562](https://github.com/rshade/finfocus-plugin-aws-public/issues/562)


### Documentation

* **roadmap:** rebuild the roadmap after the 2026-12-18 issue triage ([#557](https://github.com/rshade/finfocus-plugin-aws-public/issues/557)) ([bfcb1c4](https://github.com/rshade/finfocus-plugin-aws-public/commit/bfcb1c48d67d62044eaea195af41ca653df47a76))

## [0.3.4](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.3...v0.3.4) (2026-12-18)


### Features

* **plugin:** optional extended-support policy rule as a policy source ([#554](https://github.com/rshade/finfocus-plugin-aws-public/issues/554)) ([b57d8cc](https://github.com/rshade/finfocus-plugin-aws-public/commit/b57d8cc3b968c50473671a89a687c0dc9d45828b))
* **plugin:** parse CloudFormation and SAM templates for pricing ([#544](https://github.com/rshade/finfocus-plugin-aws-public/issues/544)) ([9ef7333](https://github.com/rshade/finfocus-plugin-aws-public/commit/9ef733391b75212fed357b9c8b1e7609bdd54555))
* **plugin:** price aws-native type tokens through their aws twins ([#539](https://github.com/rshade/finfocus-plugin-aws-public/issues/539)) ([6521398](https://github.com/rshade/finfocus-plugin-aws-public/commit/652139888b8d9531a3f26be35cf493444cb17bb1))


### Bug Fixes

* **plugin:** support only the resource types each estimator prices ([#547](https://github.com/rshade/finfocus-plugin-aws-public/issues/547)) ([f5d004c](https://github.com/rshade/finfocus-plugin-aws-public/commit/f5d004c0f3ac37372033342ef9b89189690e7272))
* **router:** install downloaded region binaries atomically ([#552](https://github.com/rshade/finfocus-plugin-aws-public/issues/552)) ([7388f3d](https://github.com/rshade/finfocus-plugin-aws-public/commit/7388f3d84f32f7dadf2187dc670612afdb479cc9)), closes [#536](https://github.com/rshade/finfocus-plugin-aws-public/issues/536)

## [0.3.3](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.2...v0.3.3) (2026-12-09)


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.3.2 ([#533](https://github.com/rshade/finfocus-plugin-aws-public/issues/533)) ([e6cfcc9](https://github.com/rshade/finfocus-plugin-aws-public/commit/e6cfcc9610dea3c4cc6863eadf782ad936b282e9))


### Documentation

* **readme:** link FinFocus to finfocus.dev ([#534](https://github.com/rshade/finfocus-plugin-aws-public/issues/534)) ([1ed5e2c](https://github.com/rshade/finfocus-plugin-aws-public/commit/1ed5e2c9d53b7f86a9513508cad8bd0ede2ee61b))

## [0.3.2](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.1...v0.3.2) (2026-12-06)


### Features

* **pricing:** report AWS support lifecycle and phase prices ([#529](https://github.com/rshade/finfocus-plugin-aws-public/issues/529)) ([9cd3ca7](https://github.com/rshade/finfocus-plugin-aws-public/commit/9cd3ca774459b58845ba0cba2d671167b3af88da))
* **recommendations:** suggest version upgrades before support fees ([#531](https://github.com/rshade/finfocus-plugin-aws-public/issues/531)) ([8d4297e](https://github.com/rshade/finfocus-plugin-aws-public/commit/8d4297e0279e5a21665c49575070036fe0f501bb)), closes [#513](https://github.com/rshade/finfocus-plugin-aws-public/issues/513)


### Documentation

* add the FinFocus logo to the README ([#528](https://github.com/rshade/finfocus-plugin-aws-public/issues/528)) ([4909382](https://github.com/rshade/finfocus-plugin-aws-public/commit/49093825e891ba0282513db7fd1ca88c5d795b39))

## [0.3.1](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.3.0...v0.3.1) (2026-12-04)


### Features

* **plugin:** price RDS and ElastiCache extended support from support_type ([#520](https://github.com/rshade/finfocus-plugin-aws-public/issues/520)) ([b4dff65](https://github.com/rshade/finfocus-plugin-aws-public/commit/b4dff65d288df777bc7ca64b448d3f71050e404b)), closes [#510](https://github.com/rshade/finfocus-plugin-aws-public/issues/510)


### Bug Fixes

* **build:** stop region builds when no build tag resolves ([#517](https://github.com/rshade/finfocus-plugin-aws-public/issues/517)) ([9240f0f](https://github.com/rshade/finfocus-plugin-aws-public/commit/9240f0f11ff79eb6c727a4ca6bdf899a3d9907c7))
* **deps:** update go dependencies ([#506](https://github.com/rshade/finfocus-plugin-aws-public/issues/506)) ([1d41966](https://github.com/rshade/finfocus-plugin-aws-public/commit/1d4196625752b757ae848d9faa7c3a80b102e0b0))
* **plugin:** price RDS by engine edition, license model, and SQL Server license ([#521](https://github.com/rshade/finfocus-plugin-aws-public/issues/521)) ([745531f](https://github.com/rshade/finfocus-plugin-aws-public/commit/745531fed2b37e525d5f598fcfefbf7592ceb1e1)), closes [#511](https://github.com/rshade/finfocus-plugin-aws-public/issues/511)
* **pricing:** index EBS storage at the Single-AZ base rate ([#508](https://github.com/rshade/finfocus-plugin-aws-public/issues/508)) ([d8a4622](https://github.com/rshade/finfocus-plugin-aws-public/commit/d8a46227075c32470736d604531156729a06692b))
* **pricing:** price io2 EBS storage listed in GB-month ([#518](https://github.com/rshade/finfocus-plugin-aws-public/issues/518)) ([9e3a560](https://github.com/rshade/finfocus-plugin-aws-public/commit/9e3a5607e904e50a2ccab4cb910f0bd1a68e730a)), closes [#514](https://github.com/rshade/finfocus-plugin-aws-public/issues/514)

## [0.3.0](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.5...v0.3.0) (2026-11-20)


### ⚠ BREAKING CHANGES

* **plugin:** the Adapter column and the adapter field in finfocus output change from finfocus-plugin-aws-public to aws-public. A routing rule or --adapter value written as finfocus-plugin-aws-public stops matching on core releases that do not accept either name; write aws-public instead.

### Features

* **plugin:** estimate Elastic IP cost from public IPv4 rates ([#478](https://github.com/rshade/finfocus-plugin-aws-public/issues/478)) ([9c8b4e3](https://github.com/rshade/finfocus-plugin-aws-public/commit/9c8b4e3b1da93ff8995ed48c205028ac4a3d477d)), closes [#477](https://github.com/rshade/finfocus-plugin-aws-public/issues/477)
* **pricing:** stamp responses with the Price List publication date ([#494](https://github.com/rshade/finfocus-plugin-aws-public/issues/494)) ([898463a](https://github.com/rshade/finfocus-plugin-aws-public/commit/898463aca21cc7181bb8094c42c4d318c9b85c80))


### Bug Fixes

* **deps:** update go dependencies ([#483](https://github.com/rshade/finfocus-plugin-aws-public/issues/483)) ([2e59f21](https://github.com/rshade/finfocus-plugin-aws-public/commit/2e59f21bc74dfabd71ccb003c669bfbae68bd997))
* **plugin:** log service_type when GetPricingSpec validation fails ([#495](https://github.com/rshade/finfocus-plugin-aws-public/issues/495)) ([816fd34](https://github.com/rshade/finfocus-plugin-aws-public/commit/816fd3477799130a365149319cc5d1a988c6e720)), closes [#480](https://github.com/rshade/finfocus-plugin-aws-public/issues/480)
* **plugin:** price an ASG from the referenced launch template ([#500](https://github.com/rshade/finfocus-plugin-aws-public/issues/500)) ([72f642b](https://github.com/rshade/finfocus-plugin-aws-public/commit/72f642b725d8b075989886966ea4727a7f2fc6cc)), closes [#492](https://github.com/rshade/finfocus-plugin-aws-public/issues/492)
* **plugin:** price free ec2 networking resources at zero ([#476](https://github.com/rshade/finfocus-plugin-aws-public/issues/476)) ([00bf9c5](https://github.com/rshade/finfocus-plugin-aws-public/commit/00bf9c502ececb262583c51c3d1529e896722611)), closes [#475](https://github.com/rshade/finfocus-plugin-aws-public/issues/475)
* **plugin:** report the registry name aws-public from Name() ([#503](https://github.com/rshade/finfocus-plugin-aws-public/issues/503)) ([8ff09f4](https://github.com/rshade/finfocus-plugin-aws-public/commit/8ff09f4971dbb0cb3e03e9ef72fa2118495a76a2)), closes [#502](https://github.com/rshade/finfocus-plugin-aws-public/issues/502)
* **plugin:** stop pricing non-cluster EKS types as a control plane ([#499](https://github.com/rshade/finfocus-plugin-aws-public/issues/499)) ([30c0e6b](https://github.com/rshade/finfocus-plugin-aws-public/commit/30c0e6bbeac203ab6e95c020218e66931bffce5e))
* **pricing:** index S3 by API class and keep DynamoDB Standard storage ([#501](https://github.com/rshade/finfocus-plugin-aws-public/issues/501)) ([421d4b7](https://github.com/rshade/finfocus-plugin-aws-public/commit/421d4b7addd45eed91d8f78313ce5a1182b3c17c)), closes [#493](https://github.com/rshade/finfocus-plugin-aws-public/issues/493)
* **pricing:** index the On-Demand EC2 SKU when variants collide ([#498](https://github.com/rshade/finfocus-plugin-aws-public/issues/498)) ([ad2b26d](https://github.com/rshade/finfocus-plugin-aws-public/commit/ad2b26d399bb6ebd80eca19bbf5bb3d2ff3f4ee4))
* **recommendations:** keep recommendation ids stable and honor exclusions ([#496](https://github.com/rshade/finfocus-plugin-aws-public/issues/496)) ([e882b45](https://github.com/rshade/finfocus-plugin-aws-public/commit/e882b4516f25b195896283ee8299131e0cb76739))


### Documentation

* link the FinFocus docs at finfocus.dev ([#485](https://github.com/rshade/finfocus-plugin-aws-public/issues/485)) ([45e8882](https://github.com/rshade/finfocus-plugin-aws-public/commit/45e8882c5a694f3b1a8cdea7cdaa0d4db12e745a))

## [0.2.5](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.4...v0.2.5) (2026-11-04)


### Features

* **plugin:** add Amazon EFS cost estimator ([#462](https://github.com/rshade/finfocus-plugin-aws-public/issues/462)) ([fec9c64](https://github.com/rshade/finfocus-plugin-aws-public/commit/fec9c64d6e1ed76a27c6b0e24aacff8f95f38278))
* **plugin:** price ECS Fargate services per task ([#463](https://github.com/rshade/finfocus-plugin-aws-public/issues/463)) ([452ecb1](https://github.com/rshade/finfocus-plugin-aws-public/commit/452ecb114d2741bf65453b9789639c7487baabb1)), closes [#393](https://github.com/rshade/finfocus-plugin-aws-public/issues/393)
* **plugin:** price EKS Fargate pods by vCPU and GiB ([#461](https://github.com/rshade/finfocus-plugin-aws-public/issues/461)) ([5fe29e4](https://github.com/rshade/finfocus-plugin-aws-public/commit/5fe29e4bdc73538f617a7842426e0c66ea6eb981))
* **recommendations:** add static ElastiCache, Lambda arm64, and NAT endpoint advice ([#459](https://github.com/rshade/finfocus-plugin-aws-public/issues/459)) ([b9a4b47](https://github.com/rshade/finfocus-plugin-aws-public/commit/b9a4b47c908d3883cd561376e54b550398a53349)), closes [#395](https://github.com/rshade/finfocus-plugin-aws-public/issues/395)


### Bug Fixes

* decline non-aws Supports calls ([#473](https://github.com/rshade/finfocus-plugin-aws-public/issues/473)) ([cefdb48](https://github.com/rshade/finfocus-plugin-aws-public/commit/cefdb488ae9a5785be5dcf03b68d6e7c80d763e0))
* **deps:** update go dependencies ([#458](https://github.com/rshade/finfocus-plugin-aws-public/issues/458)) ([9c305f8](https://github.com/rshade/finfocus-plugin-aws-public/commit/9c305f8565c758350f20583a9ad5ed9d013383bc))
* **plugin:** skip Graviton recommendations for Windows instances ([#460](https://github.com/rshade/finfocus-plugin-aws-public/issues/460)) ([1c5edb3](https://github.com/rshade/finfocus-plugin-aws-public/commit/1c5edb3550dc3b492ae77eb5b98d127c0df9d2c2)), closes [#455](https://github.com/rshade/finfocus-plugin-aws-public/issues/455)
* **router:** decline Supports without a region and keep child status codes ([#474](https://github.com/rshade/finfocus-plugin-aws-public/issues/474)) ([74d041b](https://github.com/rshade/finfocus-plugin-aws-public/commit/74d041be52f0d5facf0f80080148f8ce1c732948))


### Documentation

* link AWS public pricing and FinFocus from the README ([#451](https://github.com/rshade/finfocus-plugin-aws-public/issues/451)) ([5bfa651](https://github.com/rshade/finfocus-plugin-aws-public/commit/5bfa6510486272d2566dd41728c3bde78ba78e12))
* update stale finfocus-spec and Go version references ([#465](https://github.com/rshade/finfocus-plugin-aws-public/issues/465)) ([8f9f4a9](https://github.com/rshade/finfocus-plugin-aws-public/commit/8f9f4a9219e9794e22f2d582998fc3568a7412fd))

## [0.2.4](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.3...v0.2.4) (2026-10-21)


### Bug Fixes

* **release:** verify every archive and raise binary size limit ([#449](https://github.com/rshade/finfocus-plugin-aws-public/issues/449)) ([dd799c8](https://github.com/rshade/finfocus-plugin-aws-public/commit/dd799c8587ead2050f38f9bc30d2444652f04661))

## [0.2.3](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.2...v0.2.3) (2026-10-19)


### Features

* **plugin:** price terraform attribute names ([#448](https://github.com/rshade/finfocus-plugin-aws-public/issues/448)) ([94a1c60](https://github.com/rshade/finfocus-plugin-aws-public/commit/94a1c607fb0e809bad311d35f4846c30bcbfe839))


### Bug Fixes

* **deps:** update go dependencies ([#440](https://github.com/rshade/finfocus-plugin-aws-public/issues/440)) ([cc40662](https://github.com/rshade/finfocus-plugin-aws-public/commit/cc40662ea45ca51290976ebd8526bef2714d6021))
* **router:** skip non-aws providers before child launch ([#445](https://github.com/rshade/finfocus-plugin-aws-public/issues/445)) ([2d6fca4](https://github.com/rshade/finfocus-plugin-aws-public/commit/2d6fca4f8b1c6759594e4539f6e984672d2118df)), closes [#437](https://github.com/rshade/finfocus-plugin-aws-public/issues/437)

## [0.2.2](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.1...v0.2.2) (2026-10-16)


### Features

* **plugin:** advertise environment settings via GetPluginInfo ([#435](https://github.com/rshade/finfocus-plugin-aws-public/issues/435)) ([1b7b3df](https://github.com/rshade/finfocus-plugin-aws-public/commit/1b7b3dfbc298e1657751f77a7f95dacfb28de2d4))

## [0.2.1](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.2.0...v0.2.1) (2026-10-08)


### Features

* **plugin:** read actual cost resource descriptor ([#422](https://github.com/rshade/finfocus-plugin-aws-public/issues/422)) ([7132740](https://github.com/rshade/finfocus-plugin-aws-public/commit/71327403454d6484d55ea44a0c6b9e97d36c4885))


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.2.0 ([#424](https://github.com/rshade/finfocus-plugin-aws-public/issues/424)) ([11a8dd9](https://github.com/rshade/finfocus-plugin-aws-public/commit/11a8dd968837a23576d0e44587ad17bef563ebed))
* **deps:** update module github.com/rshade/finfocus-spec to v0.7.5 ([#429](https://github.com/rshade/finfocus-plugin-aws-public/issues/429)) ([a0aabce](https://github.com/rshade/finfocus-plugin-aws-public/commit/a0aabcebe680c5ebdf5a6806f469d433ccaa0f3b))
* include summary in multi-region recommendation responses ([#432](https://github.com/rshade/finfocus-plugin-aws-public/issues/432)) ([2ca6794](https://github.com/rshade/finfocus-plugin-aws-public/commit/2ca679494d0e7005b127bbe2cd11ce0e0ea28f4f))
* **plugin:** read Pulumi storage inputs for RDS estimates ([#430](https://github.com/rshade/finfocus-plugin-aws-public/issues/430)) ([37335ca](https://github.com/rshade/finfocus-plugin-aws-public/commit/37335cae7960aec795d780da8b6b7053991eafde)), closes [#428](https://github.com/rshade/finfocus-plugin-aws-public/issues/428)

## [0.2.0](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.10...v0.2.0) (2026-10-04)


### ⚠ BREAKING CHANGES

* PULUMICOST_TEST_MODE, PULUMICOST_MAX_BATCH_SIZE, and PULUMICOST_STRICT_VALIDATION are no longer read. Use the FINFOCUS_* equivalents.

### refactor

* remove PULUMICOST_* env vars and add prose/commit linting ([#411](https://github.com/rshade/finfocus-plugin-aws-public/issues/411)) ([3e5824f](https://github.com/rshade/finfocus-plugin-aws-public/commit/3e5824f2210576df4376b3a2434520f4c946be90))


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.10 ([#412](https://github.com/rshade/finfocus-plugin-aws-public/issues/412)) ([870b852](https://github.com/rshade/finfocus-plugin-aws-public/commit/870b85289c5fcf8e57549ac28c6a18227bab2909))
* **deps:** update module github.com/rshade/finfocus-spec to v0.7.3 ([#414](https://github.com/rshade/finfocus-plugin-aws-public/issues/414)) ([a5edd7f](https://github.com/rshade/finfocus-plugin-aws-public/commit/a5edd7f557529764624c0941627866bef7f085ca))

## [0.1.10](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.9...v0.1.10) (2026-10-03)


### Bug Fixes

* **ci:** make the embedded-pricing guard actually run ([c7b5743](https://github.com/rshade/finfocus-plugin-aws-public/commit/c7b574386c02da1091c925bb10ad6812dbcd8122))
* **deps:** update module github.com/aws/aws-sdk-go-v2 to v1.47.1 ([#374](https://github.com/rshade/finfocus-plugin-aws-public/issues/374)) ([5a2490b](https://github.com/rshade/finfocus-plugin-aws-public/commit/5a2490bb3703b0555a5cb2bdc5f0d3e9138cfbf1))
* **deps:** update module github.com/goccy/go-json to v0.11.2 ([#405](https://github.com/rshade/finfocus-plugin-aws-public/issues/405)) ([f4eedb9](https://github.com/rshade/finfocus-plugin-aws-public/commit/f4eedb9304945389d3b69f6f375233ed9c4c1586))
* **deps:** update module github.com/prometheus/client_golang to v1.24.1 ([#381](https://github.com/rshade/finfocus-plugin-aws-public/issues/381)) ([191eaa8](https://github.com/rshade/finfocus-plugin-aws-public/commit/191eaa849d5af9942b654767578337dab9a6a93d))
* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.9 ([#387](https://github.com/rshade/finfocus-plugin-aws-public/issues/387)) ([854ba6d](https://github.com/rshade/finfocus-plugin-aws-public/commit/854ba6deebecbcaff263b8d5b2d8fac329d5669e))
* **deps:** update module github.com/rshade/finfocus-spec to v0.6.2 ([#378](https://github.com/rshade/finfocus-plugin-aws-public/issues/378)) ([cd23857](https://github.com/rshade/finfocus-plugin-aws-public/commit/cd23857189f35b3e8542a29ae5601a17bc63bc9f))
* **deps:** update module github.com/rshade/finfocus-spec to v0.7.1 ([#408](https://github.com/rshade/finfocus-plugin-aws-public/issues/408)) ([28a46bd](https://github.com/rshade/finfocus-plugin-aws-public/commit/28a46bd9f262bac5dea471f319469689bb12dd39))
* **deps:** update module github.com/rshade/finfocus-spec to v0.7.2 ([#410](https://github.com/rshade/finfocus-plugin-aws-public/issues/410)) ([760bc45](https://github.com/rshade/finfocus-plugin-aws-public/commit/760bc452f72ff8eed8ff09352df0eeb2b4ecef3b))
* **deps:** update module google.golang.org/grpc to v1.84.0 ([#383](https://github.com/rshade/finfocus-plugin-aws-public/issues/383)) ([dd313a8](https://github.com/rshade/finfocus-plugin-aws-public/commit/dd313a80746f16af63eea07969798b0875ef2cc7))
* **pricing:** read NAT Gateway prices from the AmazonEC2 offer ([#401](https://github.com/rshade/finfocus-plugin-aws-public/issues/401)) ([ffd2bc2](https://github.com/rshade/finfocus-plugin-aws-public/commit/ffd2bc20178dde6ce2808a231dccdf3812a35fd6)), closes [#389](https://github.com/rshade/finfocus-plugin-aws-public/issues/389)
* **pricing:** resolve colliding price-list SKUs deterministically ([#397](https://github.com/rshade/finfocus-plugin-aws-public/issues/397)) ([c7b5743](https://github.com/rshade/finfocus-plugin-aws-public/commit/c7b574386c02da1091c925bb10ad6812dbcd8122))


### Documentation

* **roadmap:** sync roadmap with GitHub and scope router network exception ([#398](https://github.com/rshade/finfocus-plugin-aws-public/issues/398)) ([6ec212b](https://github.com/rshade/finfocus-plugin-aws-public/commit/6ec212bcdf9480a7e58d7d48528291fa9185a39a))

## [0.1.9](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.8...v0.1.9) (2026-09-24)


### Features

* **plugin:** add ASG cost estimator for aws:autoscaling/group:Group ([#357](https://github.com/rshade/finfocus-plugin-aws-public/issues/357)) ([4f81f05](https://github.com/rshade/finfocus-plugin-aws-public/commit/4f81f0568f6af537832f5e2d82bc3f9e88481969))
* **plugin:** resolve Terraform resource types to Pulumi tokens ([#382](https://github.com/rshade/finfocus-plugin-aws-public/issues/382)) ([19fa7c4](https://github.com/rshade/finfocus-plugin-aws-public/commit/19fa7c4ef3a484d2620bec09bec78f957f32c93f))


### Bug Fixes

* **deps:** update module github.com/aws/aws-sdk-go-v2 to v1.41.5 ([#356](https://github.com/rshade/finfocus-plugin-aws-public/issues/356)) ([d342d9b](https://github.com/rshade/finfocus-plugin-aws-public/commit/d342d9be11f24296d7c4a1b22aa70fa218e03485))
* **deps:** update module github.com/rs/zerolog to v1.35.0 ([#358](https://github.com/rshade/finfocus-plugin-aws-public/issues/358)) ([70ab663](https://github.com/rshade/finfocus-plugin-aws-public/commit/70ab6633e80039b4aeb9f4603a019b9b77d3353d))
* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.8 ([#354](https://github.com/rshade/finfocus-plugin-aws-public/issues/354)) ([4b47c3e](https://github.com/rshade/finfocus-plugin-aws-public/commit/4b47c3e6d79867e8bf82c28d376e760d7fd744f5))

## [0.1.8](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.7...v0.1.8) (2026-03-26)


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.7 ([#350](https://github.com/rshade/finfocus-plugin-aws-public/issues/350)) ([0fd8c3a](https://github.com/rshade/finfocus-plugin-aws-public/commit/0fd8c3a0b0bf85ed8c5e31fbc0ca34061231a374))
* **router:** fix checksum verification and child process port conflict ([#352](https://github.com/rshade/finfocus-plugin-aws-public/issues/352)) ([62ab343](https://github.com/rshade/finfocus-plugin-aws-public/commit/62ab343a3793c94612095a7d79c68a479e39646f))

## [0.1.7](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.6...v0.1.7) (2026-03-26)


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.6 ([#346](https://github.com/rshade/finfocus-plugin-aws-public/issues/346)) ([45d6a8d](https://github.com/rshade/finfocus-plugin-aws-public/commit/45d6a8dc9e2cf7e55ae9453400ef2af1e9d173a4))
* filter region archives from router validation & index bare metal EC2 pricing ([#348](https://github.com/rshade/finfocus-plugin-aws-public/issues/348)) ([e79734d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e79734db090a32258df18aace592f625c7731e33)), closes [#347](https://github.com/rshade/finfocus-plugin-aws-public/issues/347)

## [0.1.6](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.5...v0.1.6) (2026-03-24)


### Features

* add multi-region router and resolve correctness bugs ([#305](https://github.com/rshade/finfocus-plugin-aws-public/issues/305)) ([b282acf](https://github.com/rshade/finfocus-plugin-aws-public/commit/b282acf1fcb306d12e98afdb6381dab7309541dd))
* **plugin:** populate defaults metadata on GetProjectedCostResponse ([#335](https://github.com/rshade/finfocus-plugin-aws-public/issues/335)) ([26f3639](https://github.com/rshade/finfocus-plugin-aws-public/commit/26f3639cc8044681a8712e143c013e001b81b673))
* **router:** add multi-region router with child process orchestration ([#296](https://github.com/rshade/finfocus-plugin-aws-public/issues/296)) ([afd4702](https://github.com/rshade/finfocus-plugin-aws-public/commit/afd47023d6fc52a5d1ff6cf38be0c8590a7814d3)), closes [#245](https://github.com/rshade/finfocus-plugin-aws-public/issues/245)
* **router:** create router binary entrypoint with eager warm-up ([#341](https://github.com/rshade/finfocus-plugin-aws-public/issues/341)) ([1e6faad](https://github.com/rshade/finfocus-plugin-aws-public/commit/1e6faad893ba420f1264bea856e3882d0a459d34))


### Bug Fixes

* **deps:** update module github.com/goccy/go-json to v0.10.6 ([#311](https://github.com/rshade/finfocus-plugin-aws-public/issues/311)) ([8a64298](https://github.com/rshade/finfocus-plugin-aws-public/commit/8a64298f9fa9e6c790297cb7c023193f6a6933b0))
* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.1.5 ([#302](https://github.com/rshade/finfocus-plugin-aws-public/issues/302)) ([39a97c8](https://github.com/rshade/finfocus-plugin-aws-public/commit/39a97c8306390a412f811426c65e596e065e0d3a))
* **deps:** update module github.com/rshade/finfocus-spec to v0.5.7 ([#297](https://github.com/rshade/finfocus-plugin-aws-public/issues/297)) ([f33bad8](https://github.com/rshade/finfocus-plugin-aws-public/commit/f33bad8188ea66e51c2846ee164eee98da510c34))
* **deps:** update module google.golang.org/grpc to v1.79.2 ([#303](https://github.com/rshade/finfocus-plugin-aws-public/issues/303)) ([cbef734](https://github.com/rshade/finfocus-plugin-aws-public/commit/cbef73408017a1eceec017593a6f38a5db809386))
* **deps:** update module google.golang.org/grpc to v1.79.3 ([#328](https://github.com/rshade/finfocus-plugin-aws-public/issues/328)) ([3702ac8](https://github.com/rshade/finfocus-plugin-aws-public/commit/3702ac846a42d878cfbb357f054b491dbab31fbc))
* **plugin:** add zero-cost branch to GetPricingSpec switch ([#339](https://github.com/rshade/finfocus-plugin-aws-public/issues/339)) ([b0c4c8c](https://github.com/rshade/finfocus-plugin-aws-public/commit/b0c4c8c0271ed004c19c804286d4d9359bcdba90)), closes [#319](https://github.com/rshade/finfocus-plugin-aws-public/issues/319)
* **plugin:** make allowEmptyRegion service-aware in parseResourceFromRequest ([#331](https://github.com/rshade/finfocus-plugin-aws-public/issues/331)) ([eff0b4f](https://github.com/rshade/finfocus-plugin-aws-public/commit/eff0b4fcd41a2fca98b0256d8c0bd44ba5a87e8e)), closes [#324](https://github.com/rshade/finfocus-plugin-aws-public/issues/324)
* **plugin:** replace global logger in parsePositiveIntField with injected logger ([#333](https://github.com/rshade/finfocus-plugin-aws-public/issues/333)) ([d67b237](https://github.com/rshade/finfocus-plugin-aws-public/commit/d67b2372765e6e45bf51a9356c67fad0b33563d9)), closes [#323](https://github.com/rshade/finfocus-plugin-aws-public/issues/323)
* **plugin:** update TestParsePositiveIntField to match renamed function ([#336](https://github.com/rshade/finfocus-plugin-aws-public/issues/336)) ([2306559](https://github.com/rshade/finfocus-plugin-aws-public/commit/2306559c0cf87daaaf3dbffa42dccb40701c60e5))
* **release:** add exact artifact count validation in release-router.sh ([#345](https://github.com/rshade/finfocus-plugin-aws-public/issues/345)) ([f7bd08e](https://github.com/rshade/finfocus-plugin-aws-public/commit/f7bd08e0f496edde9eaac023535cf34ef0af9d3d)), closes [#343](https://github.com/rshade/finfocus-plugin-aws-public/issues/343)
* **router:** align logger plugin_name with region binary convention ([5f9ea3d](https://github.com/rshade/finfocus-plugin-aws-public/commit/5f9ea3d94f3acbf18b955da24ba321034a9ca891)), closes [#344](https://github.com/rshade/finfocus-plugin-aws-public/issues/344)
* **router:** extract region from ARN-format resource IDs in GetActual… ([#330](https://github.com/rshade/finfocus-plugin-aws-public/issues/330)) ([35db9b3](https://github.com/rshade/finfocus-plugin-aws-public/commit/35db9b3c4ad1482d18a8a7b890a4e15035a04c8e)), closes [#320](https://github.com/rshade/finfocus-plugin-aws-public/issues/320)
* **router:** restore context propagation for child process lifecycle ([#326](https://github.com/rshade/finfocus-plugin-aws-public/issues/326)) ([66b7c55](https://github.com/rshade/finfocus-plugin-aws-public/commit/66b7c55d354a316122c16f0b161da2602ab942f3))


### Documentation

* **carbon,router:** fix MinWatts validation and add locking invariant ([#327](https://github.com/rshade/finfocus-plugin-aws-public/issues/327)) ([b5c12c9](https://github.com/rshade/finfocus-plugin-aws-public/commit/b5c12c903a1a0f37af58c9335dcfd25822d1f5b2)), closes [#325](https://github.com/rshade/finfocus-plugin-aws-public/issues/325)
* **plugin:** document parseGoMapString space limitation and add defensive test ([#329](https://github.com/rshade/finfocus-plugin-aws-public/issues/329)) ([776ed8a](https://github.com/rshade/finfocus-plugin-aws-public/commit/776ed8abfb4849e2355e4230db874e621e47fbb3)), closes [#315](https://github.com/rshade/finfocus-plugin-aws-public/issues/315)

## [0.1.5](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.4...v0.1.5) (2026-01-24)


### Features

* **actual:** implement runtime-based actual cost from Pulumi metadata ([#217](https://github.com/rshade/finfocus-plugin-aws-public/issues/217)) ([aa8a951](https://github.com/rshade/finfocus-plugin-aws-public/commit/aa8a9519018cee51620ba6743280c40337143d36)), closes [#196](https://github.com/rshade/finfocus-plugin-aws-public/issues/196)
* add support for 4 Asia Pacific AWS regions ([#19](https://github.com/rshade/finfocus-plugin-aws-public/issues/19)) ([1c19ca5](https://github.com/rshade/finfocus-plugin-aws-public/commit/1c19ca5cb9f557399068f7daea1405b25b5be984)), closes [#1](https://github.com/rshade/finfocus-plugin-aws-public/issues/1)
* add support for additional US regions (us-west-1, us-gov-west-1, us-gov-east-1) ([#46](https://github.com/rshade/finfocus-plugin-aws-public/issues/46)) ([ce71fd4](https://github.com/rshade/finfocus-plugin-aws-public/commit/ce71fd45f35379ca9f8db86f12ace007f54950de)), closes [#4](https://github.com/rshade/finfocus-plugin-aws-public/issues/4)
* automate region build matrix ([#49](https://github.com/rshade/finfocus-plugin-aws-public/issues/49)) ([8003dcf](https://github.com/rshade/finfocus-plugin-aws-public/commit/8003dcff87680c42255c5a6ebb0092389a5b0ed5))
* **build:** replace sed/awk YAML parsing with Go-based parser  ([#72](https://github.com/rshade/finfocus-plugin-aws-public/issues/72)) ([df27421](https://github.com/rshade/finfocus-plugin-aws-public/commit/df27421015168860c140beeedb7b6394d3ac29b6))
* **carbon:** implement carbon emission estimation for EC2 instances ([#132](https://github.com/rshade/finfocus-plugin-aws-public/issues/132)) ([6de8039](https://github.com/rshade/finfocus-plugin-aws-public/commit/6de80391c5b483a907d0d5851609b9a7daacb3fa))
* **carbon:** implement comprehensive carbon estimation for AWS resources ([#220](https://github.com/rshade/finfocus-plugin-aws-public/issues/220)) ([996aaca](https://github.com/rshade/finfocus-plugin-aws-public/commit/996aaca531e01180b32a386a16831f03360a834e)), closes [#135](https://github.com/rshade/finfocus-plugin-aws-public/issues/135) [#136](https://github.com/rshade/finfocus-plugin-aws-public/issues/136) [#137](https://github.com/rshade/finfocus-plugin-aws-public/issues/137) [#138](https://github.com/rshade/finfocus-plugin-aws-public/issues/138) [#139](https://github.com/rshade/finfocus-plugin-aws-public/issues/139) [#140](https://github.com/rshade/finfocus-plugin-aws-public/issues/140)
* **cloudwatch:** implement CloudWatch cost estimation ([#210](https://github.com/rshade/finfocus-plugin-aws-public/issues/210)) ([f95f4ad](https://github.com/rshade/finfocus-plugin-aws-public/commit/f95f4ad7a221d392515922deb0ec9cd24cbb60a3)), closes [#19](https://github.com/rshade/finfocus-plugin-aws-public/issues/19)
* **config:** expose CORS and health settings via env vars ([#249](https://github.com/rshade/finfocus-plugin-aws-public/issues/249)) ([a73aaef](https://github.com/rshade/finfocus-plugin-aws-public/commit/a73aaef8ca95d6c56f632218711e5636d0885426)), closes [#243](https://github.com/rshade/finfocus-plugin-aws-public/issues/243)
* **docker:** add multi-region Docker image and ElastiCache carbon su… ([#251](https://github.com/rshade/finfocus-plugin-aws-public/issues/251)) ([148f092](https://github.com/rshade/finfocus-plugin-aws-public/commit/148f092adf226a2f9d731b083fba129a10a9e789))
* **dynamodb:** add validation, error handling, and integration tests ([#218](https://github.com/rshade/finfocus-plugin-aws-public/issues/218)) ([e87e640](https://github.com/rshade/finfocus-plugin-aws-public/commit/e87e640077a8ff8fdde9edb796ff66be03898d06)), closes [#147](https://github.com/rshade/finfocus-plugin-aws-public/issues/147) [#149](https://github.com/rshade/finfocus-plugin-aws-public/issues/149) [#151](https://github.com/rshade/finfocus-plugin-aws-public/issues/151) [#152](https://github.com/rshade/finfocus-plugin-aws-public/issues/152)
* **dynamodb:** implement DynamoDB On-Demand and Provisioned cost est… ([#141](https://github.com/rshade/finfocus-plugin-aws-public/issues/141)) ([5d5814d](https://github.com/rshade/finfocus-plugin-aws-public/commit/5d5814ddc1789fcd7ce8dae3ce809a361a0983bf))
* **eks:** add EKS pricing validation and missing pricing test coverage ([#93](https://github.com/rshade/finfocus-plugin-aws-public/issues/93)) ([de697c4](https://github.com/rshade/finfocus-plugin-aws-public/commit/de697c49f36ddf6eb6e16c313e8582e38ed8ed52)), closes [#90](https://github.com/rshade/finfocus-plugin-aws-public/issues/90)
* **eks:** implement EKS cluster cost estimation ([#76](https://github.com/rshade/finfocus-plugin-aws-public/issues/76)) ([cc5a19a](https://github.com/rshade/finfocus-plugin-aws-public/commit/cc5a19accba384c05397a77c9c8d65594192a825))
* **elasticache:** implement cost estimation for ElastiCache clusters ([#219](https://github.com/rshade/finfocus-plugin-aws-public/issues/219)) ([f483015](https://github.com/rshade/finfocus-plugin-aws-public/commit/f483015bc4a00922c252e82659cdc03cb6cb03c3))
* **elb:** implement Elastic Load Balancing (ALB/NLB) cost estimation ([#154](https://github.com/rshade/finfocus-plugin-aws-public/issues/154)) ([62989a0](https://github.com/rshade/finfocus-plugin-aws-public/commit/62989a0b0245d05c771c9317db1269776f674dcf)), closes [#017](https://github.com/rshade/finfocus-plugin-aws-public/issues/017)
* **finops:** implement GetRecommendations RPC for cost optimization ([#106](https://github.com/rshade/finfocus-plugin-aws-public/issues/106)) ([deb8eff](https://github.com/rshade/finfocus-plugin-aws-public/commit/deb8effc4cd16cbd1add1c32e6757a5317a7cfbc)), closes [#105](https://github.com/rshade/finfocus-plugin-aws-public/issues/105)
* implement AWS public pricing plugin with gRPC interface ([5f1de2e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5f1de2edd0851519cd0998ce077358a65a3eb3d2))
* implement fallback GetActualCost using runtime × list price ([#34](https://github.com/rshade/finfocus-plugin-aws-public/issues/34)) ([25122b2](https://github.com/rshade/finfocus-plugin-aws-public/commit/25122b2a599083d4e324c9815283689219fc0b53)), closes [#24](https://github.com/rshade/finfocus-plugin-aws-public/issues/24)
* implement Zerolog Structured Logging with Trace Propagation ([#39](https://github.com/rshade/finfocus-plugin-aws-public/issues/39)) ([8ab8037](https://github.com/rshade/finfocus-plugin-aws-public/commit/8ab803714fa9ab6fe96d09adb2a6dd807eba45f2))
* **lambda:** implement Lambda function cost estimation ([#121](https://github.com/rshade/finfocus-plugin-aws-public/issues/121)) ([193cc41](https://github.com/rshade/finfocus-plugin-aws-public/commit/193cc4184687516cd56e07b038b2772047c9cfa1)), closes [#53](https://github.com/rshade/finfocus-plugin-aws-public/issues/53)
* MVP implementation - AWS public pricing plugin ([b093949](https://github.com/rshade/finfocus-plugin-aws-public/commit/b093949bb5dab85ad95f3fc415e5d30b948ca887))
* **natgw:** implement VPC NAT Gateway cost estimation ([#195](https://github.com/rshade/finfocus-plugin-aws-public/issues/195)) ([cce77ab](https://github.com/rshade/finfocus-plugin-aws-public/commit/cce77abe0e34cab60b230a0d8d3ccc6e2c27ea38)), closes [#56](https://github.com/rshade/finfocus-plugin-aws-public/issues/56)
* **plugin:** add FOCUS 1.2 cost records, RDS recommendations, and pricing specs ([313c322](https://github.com/rshade/finfocus-plugin-aws-public/commit/313c322e891b6b299e462e4ac028ef7558ad68ae))
* **plugin:** add IAM resources to zero-cost handling ([#284](https://github.com/rshade/finfocus-plugin-aws-public/issues/284)) ([07a5481](https://github.com/rshade/finfocus-plugin-aws-public/commit/07a5481e5199403da04937ed14361eceb6cf4126)), closes [#274](https://github.com/rshade/finfocus-plugin-aws-public/issues/274)
* **plugin:** add zero-cost resource handling and expand carbon metrics advertisement ([#270](https://github.com/rshade/finfocus-plugin-aws-public/issues/270)) ([114d3a9](https://github.com/rshade/finfocus-plugin-aws-public/commit/114d3a91ef69d4687403fe873d9f83e96bb85e41)), closes [#237](https://github.com/rshade/finfocus-plugin-aws-public/issues/237) [#257](https://github.com/rshade/finfocus-plugin-aws-public/issues/257)
* **plugin:** implement core protocol intelligence features ([#233](https://github.com/rshade/finfocus-plugin-aws-public/issues/233)) ([9e45deb](https://github.com/rshade/finfocus-plugin-aws-public/commit/9e45deb5b76a960e0f4c3e8a23a339a437cadda8)), closes [#207](https://github.com/rshade/finfocus-plugin-aws-public/issues/207) [#208](https://github.com/rshade/finfocus-plugin-aws-public/issues/208) [#209](https://github.com/rshade/finfocus-plugin-aws-public/issues/209)
* **plugin:** rename project to finfocus-plugin-aws-public ([#246](https://github.com/rshade/finfocus-plugin-aws-public/issues/246)) ([e71cb7d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e71cb7db35c4349633f67e2d3fbf256d88baeef6)), closes [#239](https://github.com/rshade/finfocus-plugin-aws-public/issues/239)
* **pricing:** add Canada and South America regions with real AWS pri… ([#43](https://github.com/rshade/finfocus-plugin-aws-public/issues/43)) ([2406c34](https://github.com/rshade/finfocus-plugin-aws-public/commit/2406c34e48ed975358d77b52240c901ed1a1f710))
* **rebrand:** complete migration to FinFocus branding ([#240](https://github.com/rshade/finfocus-plugin-aws-public/issues/240)) ([8b35440](https://github.com/rshade/finfocus-plugin-aws-public/commit/8b354404d76727618204f97fe1b591cbfde68db6)), closes [#233](https://github.com/rshade/finfocus-plugin-aws-public/issues/233)
* **recommendations:** pass through ResourceDescriptor.Id to recommendations ([#199](https://github.com/rshade/finfocus-plugin-aws-public/issues/199)) ([2b9f3fd](https://github.com/rshade/finfocus-plugin-aws-public/commit/2b9f3fde72a621b40d04f0ba10eae78ea8482d69)), closes [#198](https://github.com/rshade/finfocus-plugin-aws-public/issues/198)
* **recommendations:** support target_resources batch processing ([#122](https://github.com/rshade/finfocus-plugin-aws-public/issues/122)) ([80165f6](https://github.com/rshade/finfocus-plugin-aws-public/commit/80165f69b75864b84bde51b6568f323be0ada09d)), closes [#118](https://github.com/rshade/finfocus-plugin-aws-public/issues/118)
* **region:** add us-west-1 (N. California) region support ([#278](https://github.com/rshade/finfocus-plugin-aws-public/issues/278)) ([3f1582e](https://github.com/rshade/finfocus-plugin-aws-public/commit/3f1582ef36646a65dce3e6eaaff38ad28c9c9364)), closes [#273](https://github.com/rshade/finfocus-plugin-aws-public/issues/273)
* **s3:** implement S3 storage cost estimation ([#99](https://github.com/rshade/finfocus-plugin-aws-public/issues/99)) ([06167dc](https://github.com/rshade/finfocus-plugin-aws-public/commit/06167dc150c5119ecb18d08b1b546a482e9ecfee))


### Bug Fixes

* adding in new test patterns ([#282](https://github.com/rshade/finfocus-plugin-aws-public/issues/282)) ([a856d77](https://github.com/rshade/finfocus-plugin-aws-public/commit/a856d778f96f2f5cf1a364c970f44a914b735e50))
* **deps:** update github.com/rshade/pulumicost-core digest to 4680d9c ([#18](https://github.com/rshade/finfocus-plugin-aws-public/issues/18)) ([38f0bde](https://github.com/rshade/finfocus-plugin-aws-public/commit/38f0bdea8ce2b3d119372a097b3872f1b027a769))
* **deps:** update github.com/rshade/pulumicost-core digest to b2ad29f ([#11](https://github.com/rshade/finfocus-plugin-aws-public/issues/11)) ([859d4d1](https://github.com/rshade/finfocus-plugin-aws-public/commit/859d4d1fdda7fb36a51cda6b4b0f983f8eb1fad6))
* **deps:** update github.com/rshade/pulumicost-core digest to c93f761 ([#21](https://github.com/rshade/finfocus-plugin-aws-public/issues/21)) ([060cb63](https://github.com/rshade/finfocus-plugin-aws-public/commit/060cb6316d28d21fd2ff788e8eff5327e7f17a8c))
* **deps:** update module github.com/goccy/go-yaml to v1.19.0 ([#61](https://github.com/rshade/finfocus-plugin-aws-public/issues/61)) ([e83e42b](https://github.com/rshade/finfocus-plugin-aws-public/commit/e83e42b50bc0083a1adb55c887f48a104d666eb3))
* **deps:** update module github.com/goccy/go-yaml to v1.19.1 ([#108](https://github.com/rshade/finfocus-plugin-aws-public/issues/108)) ([5e3587a](https://github.com/rshade/finfocus-plugin-aws-public/commit/5e3587ad913a39d858d3741484676a7cdc1c388c))
* **deps:** update module github.com/goccy/go-yaml to v1.19.2 ([#231](https://github.com/rshade/finfocus-plugin-aws-public/issues/231)) ([cff3b0e](https://github.com/rshade/finfocus-plugin-aws-public/commit/cff3b0e4b02400f9ba376127b78692200255f168))
* **deps:** update module github.com/rshade/pulumicost-core to v0.1.0 ([#32](https://github.com/rshade/finfocus-plugin-aws-public/issues/32)) ([3477911](https://github.com/rshade/finfocus-plugin-aws-public/commit/3477911cb7150a81eeef979b110874f71ba5c695))
* **deps:** update module github.com/rshade/pulumicost-core to v0.1.1 ([#41](https://github.com/rshade/finfocus-plugin-aws-public/issues/41)) ([251f432](https://github.com/rshade/finfocus-plugin-aws-public/commit/251f4322e0cb9af7b444cb96e02fe5d9040eafe7))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.10 ([#148](https://github.com/rshade/finfocus-plugin-aws-public/issues/148)) ([e8402cd](https://github.com/rshade/finfocus-plugin-aws-public/commit/e8402cd555f312ce658b54ab308f1b01eb408060))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.11 ([#167](https://github.com/rshade/finfocus-plugin-aws-public/issues/167)) ([820b46b](https://github.com/rshade/finfocus-plugin-aws-public/commit/820b46b3153ddc7e29b7736c2b1843a2720fc1aa))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.12 ([#173](https://github.com/rshade/finfocus-plugin-aws-public/issues/173)) ([a1b7dc7](https://github.com/rshade/finfocus-plugin-aws-public/commit/a1b7dc73d5704e031daa1143ffc4073827246303))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.14 ([#189](https://github.com/rshade/finfocus-plugin-aws-public/issues/189)) ([adf84ee](https://github.com/rshade/finfocus-plugin-aws-public/commit/adf84ee7caf247abab69e08c4154280d5e0cd38a))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.15 ([#204](https://github.com/rshade/finfocus-plugin-aws-public/issues/204)) ([c57b000](https://github.com/rshade/finfocus-plugin-aws-public/commit/c57b000eee9390517177df9235e954970e27d67a))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.16 ([#232](https://github.com/rshade/finfocus-plugin-aws-public/issues/232)) ([023bf21](https://github.com/rshade/finfocus-plugin-aws-public/commit/023bf212114b78931222b5b236d7ac0a066a44fe))
* **deps:** update module github.com/rshade/pulumicost-plugin-aws-public to v0.0.9 ([#117](https://github.com/rshade/finfocus-plugin-aws-public/issues/117)) ([0e8fa71](https://github.com/rshade/finfocus-plugin-aws-public/commit/0e8fa710c60e1cd7d54fbd3530e0b10aeacd91b7))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.3.0 ([#12](https://github.com/rshade/finfocus-plugin-aws-public/issues/12)) ([e4d435d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e4d435d5ca86ab9402f272fd44c362a5eef7246f))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.0 ([#37](https://github.com/rshade/finfocus-plugin-aws-public/issues/37)) ([997ca6c](https://github.com/rshade/finfocus-plugin-aws-public/commit/997ca6c92d476130703683aea7d417df5bfb7a27))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.1 ([#40](https://github.com/rshade/finfocus-plugin-aws-public/issues/40)) ([5de522e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5de522ec3acaddae79dbc3eb5b28c614e326c02a))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.10 ([#131](https://github.com/rshade/finfocus-plugin-aws-public/issues/131)) ([de00623](https://github.com/rshade/finfocus-plugin-aws-public/commit/de006236e7c5439404a0904de5ecdc9d582b53a0))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.12 ([#200](https://github.com/rshade/finfocus-plugin-aws-public/issues/200)) ([c99bc97](https://github.com/rshade/finfocus-plugin-aws-public/commit/c99bc973d6593cad8a04ca010e627e0fd0ed460c))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.13 ([#230](https://github.com/rshade/finfocus-plugin-aws-public/issues/230)) ([b623e8d](https://github.com/rshade/finfocus-plugin-aws-public/commit/b623e8df9c9a24045e91b1d056d6db0679debd40))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.14 ([#236](https://github.com/rshade/finfocus-plugin-aws-public/issues/236)) ([97a946e](https://github.com/rshade/finfocus-plugin-aws-public/commit/97a946e61aa5620e3f8ee9a8ee9177809d25f08d))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.2 ([#47](https://github.com/rshade/finfocus-plugin-aws-public/issues/47)) ([21dbb97](https://github.com/rshade/finfocus-plugin-aws-public/commit/21dbb97f4ccc7a0ea23f535128cc97d87eaa74e2))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.3 ([#69](https://github.com/rshade/finfocus-plugin-aws-public/issues/69)) ([b56c439](https://github.com/rshade/finfocus-plugin-aws-public/commit/b56c439873dec68432d6ff621308e90663692d1d))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.7 ([#100](https://github.com/rshade/finfocus-plugin-aws-public/issues/100)) ([b623aa3](https://github.com/rshade/finfocus-plugin-aws-public/commit/b623aa30c5b6715e14a4226b78f668b5f6957a07))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.8 ([#107](https://github.com/rshade/finfocus-plugin-aws-public/issues/107)) ([a9a3360](https://github.com/rshade/finfocus-plugin-aws-public/commit/a9a33605c9125b7b1e43a81afe96b57aca22675c))
* **deps:** update module github.com/rshade/pulumicost-spec to v0.4.9 ([#119](https://github.com/rshade/finfocus-plugin-aws-public/issues/119)) ([861b171](https://github.com/rshade/finfocus-plugin-aws-public/commit/861b17175b2f89f3aded3747e0b95c73b9437083))
* **deps:** update module google.golang.org/grpc to v1.78.0 ([#194](https://github.com/rshade/finfocus-plugin-aws-public/issues/194)) ([df698dc](https://github.com/rshade/finfocus-plugin-aws-public/commit/df698dc396abc6697a754e532c3ae7f4d2f20a69))
* **deps:** update module google.golang.org/protobuf to v1.36.11 ([#101](https://github.com/rshade/finfocus-plugin-aws-public/issues/101)) ([463e44a](https://github.com/rshade/finfocus-plugin-aws-public/commit/463e44ae649bc89a2e558bd047dd7fcfe5bc8b2c))
* **eks:** resolve pricing parser zero-value bug and case-sensitive support_type ([#95](https://github.com/rshade/finfocus-plugin-aws-public/issues/95)) ([8b24250](https://github.com/rshade/finfocus-plugin-aws-public/commit/8b24250104126abc9dc6e08d144f73220883072c)), closes [#89](https://github.com/rshade/finfocus-plugin-aws-public/issues/89)
* **elb:** address CodeRabbit review comments for ELB cost estimation ([#168](https://github.com/rshade/finfocus-plugin-aws-public/issues/168)) ([f3e7cea](https://github.com/rshade/finfocus-plugin-aws-public/commit/f3e7cea9d12543e63484cec35c110cd1bd1f8883))
* prevent panic in recommendations batch processing and improve validation ([#153](https://github.com/rshade/finfocus-plugin-aws-public/issues/153)) ([84c2b82](https://github.com/rshade/finfocus-plugin-aws-public/commit/84c2b825eb1167508a433461a7e676e72b1a4ecd))
* release us-west-1 ([#285](https://github.com/rshade/finfocus-plugin-aws-public/issues/285)) ([79b0ad1](https://github.com/rshade/finfocus-plugin-aws-public/commit/79b0ad1fc0ede6f550e3b029951eb9a3492636a6))
* **release:** fix automated release workflow for GoReleaser v2 ([84fc43e](https://github.com/rshade/finfocus-plugin-aws-public/commit/84fc43e7ed052237c14e04e286de5af6cc2c2140))
* **release:** remove verify-regions step blocking automated releases ([ebfe7e3](https://github.com/rshade/finfocus-plugin-aws-public/commit/ebfe7e3436afe964070a0f614f1c3190299d4386))
* **resource:** enhance resource type compatibility ([#81](https://github.com/rshade/finfocus-plugin-aws-public/issues/81)) ([74fd00d](https://github.com/rshade/finfocus-plugin-aws-public/commit/74fd00dcf7cfc77b08c26574285eb750e58f4379))
* **resource:** Support Pulumi resource type format ([#97](https://github.com/rshade/finfocus-plugin-aws-public/issues/97)) ([2fb4008](https://github.com/rshade/finfocus-plugin-aws-public/commit/2fb4008af3908522654171939eabd02e4a796562)), closes [#82](https://github.com/rshade/finfocus-plugin-aws-public/issues/82)


### Documentation

* add missing docstrings and carbon estimation documentation ([#268](https://github.com/rshade/finfocus-plugin-aws-public/issues/268)) ([b49bb46](https://github.com/rshade/finfocus-plugin-aws-public/commit/b49bb4608aba820d8748069abf11bf115ca02f12)), closes [#225](https://github.com/rshade/finfocus-plugin-aws-public/issues/225) [#226](https://github.com/rshade/finfocus-plugin-aws-public/issues/226) [#254](https://github.com/rshade/finfocus-plugin-aws-public/issues/254) [#255](https://github.com/rshade/finfocus-plugin-aws-public/issues/255) [#256](https://github.com/rshade/finfocus-plugin-aws-public/issues/256)
* clarify zerolog logging requirements in constitution v2.1.1 ([#74](https://github.com/rshade/finfocus-plugin-aws-public/issues/74)) ([88e8d2f](https://github.com/rshade/finfocus-plugin-aws-public/commit/88e8d2f585a73f26fe22bf28903c931ebd43f7db))
* comprehensive documentation improvements and fixes ([#193](https://github.com/rshade/finfocus-plugin-aws-public/issues/193)) ([ca93f63](https://github.com/rshade/finfocus-plugin-aws-public/commit/ca93f633c3a2f8a9a4b1e5b63c0e90679fb182e8))
* **eks:** clarify EKS cost estimation scope in CLAUDE.md ([#92](https://github.com/rshade/finfocus-plugin-aws-public/issues/92)) ([bac39ac](https://github.com/rshade/finfocus-plugin-aws-public/commit/bac39ac9bb318d339f1c4f6dd662775bd6a23015))
* updating claude.md for size issues ([#187](https://github.com/rshade/finfocus-plugin-aws-public/issues/187)) ([2bfd8d9](https://github.com/rshade/finfocus-plugin-aws-public/commit/2bfd8d9059a6b607d1973ee4622505a77d52e725))
* updating the coonstitution ([0c15505](https://github.com/rshade/finfocus-plugin-aws-public/commit/0c1550548c65d2646f7d30243c19f0246220297a))


### Miscellaneous

* release 0.1.0 ([#248](https://github.com/rshade/finfocus-plugin-aws-public/issues/248)) ([dce7d35](https://github.com/rshade/finfocus-plugin-aws-public/commit/dce7d357abb15f6e65da46b605ae00a01d98fd8f))
* release 0.1.5 ([6bc2d8a](https://github.com/rshade/finfocus-plugin-aws-public/commit/6bc2d8a1466f8b1c4da6d412018f417b033c6b67))

## [0.1.4](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.3...v0.1.4) (2026-01-19)


### Features

* **plugin:** add IAM resources to zero-cost handling ([#284](https://github.com/rshade/finfocus-plugin-aws-public/issues/284)) ([07a5481](https://github.com/rshade/finfocus-plugin-aws-public/commit/07a5481e5199403da04937ed14361eceb6cf4126)), closes [#274](https://github.com/rshade/finfocus-plugin-aws-public/issues/274)
* **region:** add us-west-1 (N. California) region support ([#278](https://github.com/rshade/finfocus-plugin-aws-public/issues/278)) ([3f1582e](https://github.com/rshade/finfocus-plugin-aws-public/commit/3f1582ef36646a65dce3e6eaaff38ad28c9c9364)), closes [#273](https://github.com/rshade/finfocus-plugin-aws-public/issues/273)


### Bug Fixes

* adding in new test patterns ([#282](https://github.com/rshade/finfocus-plugin-aws-public/issues/282)) ([a856d77](https://github.com/rshade/finfocus-plugin-aws-public/commit/a856d778f96f2f5cf1a364c970f44a914b735e50))

## [0.1.3](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.2...v0.1.3) (2026-01-18)


### Features

* **plugin:** add zero-cost resource handling and expand carbon metrics advertisement ([#270](https://github.com/rshade/finfocus-plugin-aws-public/issues/270)) ([114d3a9](https://github.com/rshade/finfocus-plugin-aws-public/commit/114d3a91ef69d4687403fe873d9f83e96bb85e41)), closes [#237](https://github.com/rshade/finfocus-plugin-aws-public/issues/237) [#257](https://github.com/rshade/finfocus-plugin-aws-public/issues/257)

## [0.1.2](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.1...v0.1.2) (2026-01-17)


### Documentation

* add missing docstrings and carbon estimation documentation ([#268](https://github.com/rshade/finfocus-plugin-aws-public/issues/268)) ([b49bb46](https://github.com/rshade/finfocus-plugin-aws-public/commit/b49bb4608aba820d8748069abf11bf115ca02f12)), closes [#225](https://github.com/rshade/finfocus-plugin-aws-public/issues/225) [#226](https://github.com/rshade/finfocus-plugin-aws-public/issues/226) [#254](https://github.com/rshade/finfocus-plugin-aws-public/issues/254) [#255](https://github.com/rshade/finfocus-plugin-aws-public/issues/255) [#256](https://github.com/rshade/finfocus-plugin-aws-public/issues/256)

## [0.1.1](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.1.0...v0.1.1) (2026-01-16)


### Features

* **docker:** add multi-region Docker image and ElastiCache carbon su… ([#251](https://github.com/rshade/finfocus-plugin-aws-public/issues/251)) ([148f092](https://github.com/rshade/finfocus-plugin-aws-public/commit/148f092adf226a2f9d731b083fba129a10a9e789))

## [0.1.0](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.17...v0.1.0) (2026-01-14)


### Features

* **config:** expose CORS and health settings via env vars ([#249](https://github.com/rshade/finfocus-plugin-aws-public/issues/249)) ([a73aaef](https://github.com/rshade/finfocus-plugin-aws-public/commit/a73aaef8ca95d6c56f632218711e5636d0885426)), closes [#243](https://github.com/rshade/finfocus-plugin-aws-public/issues/243)
* **plugin:** rename project to finfocus-plugin-aws-public ([#246](https://github.com/rshade/finfocus-plugin-aws-public/issues/246)) ([e71cb7d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e71cb7db35c4349633f67e2d3fbf256d88baeef6)), closes [#239](https://github.com/rshade/finfocus-plugin-aws-public/issues/239)
* **rebrand:** complete migration to FinFocus branding ([#240](https://github.com/rshade/finfocus-plugin-aws-public/issues/240)) ([8b35440](https://github.com/rshade/finfocus-plugin-aws-public/commit/8b354404d76727618204f97fe1b591cbfde68db6)), closes [#233](https://github.com/rshade/finfocus-plugin-aws-public/issues/233)


### Miscellaneous

* release 0.1.0 ([#248](https://github.com/rshade/finfocus-plugin-aws-public/issues/248)) ([dce7d35](https://github.com/rshade/finfocus-plugin-aws-public/commit/dce7d357abb15f6e65da46b605ae00a01d98fd8f))

## [0.0.17](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.16...v0.0.17) (2026-01-12)


### Features

* **plugin:** implement core protocol intelligence features ([#233](https://github.com/rshade/finfocus-plugin-aws-public/issues/233)) ([9e45deb](https://github.com/rshade/finfocus-plugin-aws-public/commit/9e45deb5b76a960e0f4c3e8a23a339a437cadda8)), closes [#207](https://github.com/rshade/finfocus-plugin-aws-public/issues/207) [#208](https://github.com/rshade/finfocus-plugin-aws-public/issues/208) [#209](https://github.com/rshade/finfocus-plugin-aws-public/issues/209)


### Bug Fixes

* **deps:** update module github.com/goccy/go-yaml to v1.19.2 ([#231](https://github.com/rshade/finfocus-plugin-aws-public/issues/231)) ([cff3b0e](https://github.com/rshade/finfocus-plugin-aws-public/commit/cff3b0e4b02400f9ba376127b78692200255f168))
* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.16 ([#232](https://github.com/rshade/finfocus-plugin-aws-public/issues/232)) ([023bf21](https://github.com/rshade/finfocus-plugin-aws-public/commit/023bf212114b78931222b5b236d7ac0a066a44fe))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.14 ([#236](https://github.com/rshade/finfocus-plugin-aws-public/issues/236)) ([97a946e](https://github.com/rshade/finfocus-plugin-aws-public/commit/97a946e61aa5620e3f8ee9a8ee9177809d25f08d))

## [0.0.16](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.15...v0.0.16) (2026-01-08)


### Features

* **actual:** implement runtime-based actual cost from Pulumi metadata ([#217](https://github.com/rshade/finfocus-plugin-aws-public/issues/217)) ([aa8a951](https://github.com/rshade/finfocus-plugin-aws-public/commit/aa8a9519018cee51620ba6743280c40337143d36)), closes [#196](https://github.com/rshade/finfocus-plugin-aws-public/issues/196)
* **carbon:** implement comprehensive carbon estimation for AWS resources ([#220](https://github.com/rshade/finfocus-plugin-aws-public/issues/220)) ([996aaca](https://github.com/rshade/finfocus-plugin-aws-public/commit/996aaca531e01180b32a386a16831f03360a834e)), closes [#135](https://github.com/rshade/finfocus-plugin-aws-public/issues/135) [#136](https://github.com/rshade/finfocus-plugin-aws-public/issues/136) [#137](https://github.com/rshade/finfocus-plugin-aws-public/issues/137) [#138](https://github.com/rshade/finfocus-plugin-aws-public/issues/138) [#139](https://github.com/rshade/finfocus-plugin-aws-public/issues/139) [#140](https://github.com/rshade/finfocus-plugin-aws-public/issues/140)
* **cloudwatch:** implement CloudWatch cost estimation ([#210](https://github.com/rshade/finfocus-plugin-aws-public/issues/210)) ([f95f4ad](https://github.com/rshade/finfocus-plugin-aws-public/commit/f95f4ad7a221d392515922deb0ec9cd24cbb60a3)), closes [#19](https://github.com/rshade/finfocus-plugin-aws-public/issues/19)
* **dynamodb:** add validation, error handling, and integration tests ([#218](https://github.com/rshade/finfocus-plugin-aws-public/issues/218)) ([e87e640](https://github.com/rshade/finfocus-plugin-aws-public/commit/e87e640077a8ff8fdde9edb796ff66be03898d06)), closes [#147](https://github.com/rshade/finfocus-plugin-aws-public/issues/147) [#149](https://github.com/rshade/finfocus-plugin-aws-public/issues/149) [#151](https://github.com/rshade/finfocus-plugin-aws-public/issues/151) [#152](https://github.com/rshade/finfocus-plugin-aws-public/issues/152)
* **elasticache:** implement cost estimation for ElastiCache clusters ([#219](https://github.com/rshade/finfocus-plugin-aws-public/issues/219)) ([f483015](https://github.com/rshade/finfocus-plugin-aws-public/commit/f483015bc4a00922c252e82659cdc03cb6cb03c3))
* **natgw:** implement VPC NAT Gateway cost estimation ([#195](https://github.com/rshade/finfocus-plugin-aws-public/issues/195)) ([cce77ab](https://github.com/rshade/finfocus-plugin-aws-public/commit/cce77abe0e34cab60b230a0d8d3ccc6e2c27ea38)), closes [#56](https://github.com/rshade/finfocus-plugin-aws-public/issues/56)
* **plugin:** add FOCUS 1.2 cost records, RDS recommendations, and pricing specs ([313c322](https://github.com/rshade/finfocus-plugin-aws-public/commit/313c322e891b6b299e462e4ac028ef7558ad68ae))


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.15 ([#204](https://github.com/rshade/finfocus-plugin-aws-public/issues/204)) ([c57b000](https://github.com/rshade/finfocus-plugin-aws-public/commit/c57b000eee9390517177df9235e954970e27d67a))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.12 ([#200](https://github.com/rshade/finfocus-plugin-aws-public/issues/200)) ([c99bc97](https://github.com/rshade/finfocus-plugin-aws-public/commit/c99bc973d6593cad8a04ca010e627e0fd0ed460c))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.13 ([#230](https://github.com/rshade/finfocus-plugin-aws-public/issues/230)) ([b623e8d](https://github.com/rshade/finfocus-plugin-aws-public/commit/b623e8df9c9a24045e91b1d056d6db0679debd40))

## [0.0.15](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.14...v0.0.15) (2025-12-26)


### Features

* **recommendations:** pass through ResourceDescriptor.Id to recommendations ([#199](https://github.com/rshade/finfocus-plugin-aws-public/issues/199)) ([2b9f3fd](https://github.com/rshade/finfocus-plugin-aws-public/commit/2b9f3fde72a621b40d04f0ba10eae78ea8482d69)), closes [#198](https://github.com/rshade/finfocus-plugin-aws-public/issues/198)


### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.14 ([#189](https://github.com/rshade/finfocus-plugin-aws-public/issues/189)) ([adf84ee](https://github.com/rshade/finfocus-plugin-aws-public/commit/adf84ee7caf247abab69e08c4154280d5e0cd38a))
* **deps:** update module google.golang.org/grpc to v1.78.0 ([#194](https://github.com/rshade/finfocus-plugin-aws-public/issues/194)) ([df698dc](https://github.com/rshade/finfocus-plugin-aws-public/commit/df698dc396abc6697a754e532c3ae7f4d2f20a69))


### Documentation

* comprehensive documentation improvements and fixes ([#193](https://github.com/rshade/finfocus-plugin-aws-public/issues/193)) ([ca93f63](https://github.com/rshade/finfocus-plugin-aws-public/commit/ca93f633c3a2f8a9a4b1e5b63c0e90679fb182e8))

## [0.0.14](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.13...v0.0.14) (2025-12-21)

### Bug Fixes

* **release:** correct verify script to match actual archive naming pattern ([d46ccd3](https://github.com/rshade/finfocus-plugin-aws-public/commit/d46ccd36c8d31a1868a81bcea6f1cd87b7993a0e))

### Documentation

* updating claude.md for size issues ([#187](https://github.com/rshade/finfocus-plugin-aws-public/issues/187)) ([2bfd8d9](https://github.com/rshade/finfocus-plugin-aws-public/commit/2bfd8d9059a6b607d1973ee4622505a77d52e725))

## [0.0.13](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.12...v0.0.13) (2025-12-21)

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.12 ([#173](https://github.com/rshade/finfocus-plugin-aws-public/issues/173)) ([a1b7dc7](https://github.com/rshade/finfocus-plugin-aws-public/commit/a1b7dc73d5704e031daa1143ffc4073827246303))

### Miscellaneous

* **pricing:** embed raw AWS pricing JSON per service ([#172](https://github.com/rshade/finfocus-plugin-aws-public/issues/172)) ([b6898f1](https://github.com/rshade/finfocus-plugin-aws-public/commit/b6898f1b31413bec04eb8eb8ed3e49f24ada0c32))

## [0.0.12](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.11...v0.0.12) (2025-12-21)

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.11 ([#167](https://github.com/rshade/finfocus-plugin-aws-public/issues/167)) ([820b46b](https://github.com/rshade/finfocus-plugin-aws-public/commit/820b46b3153ddc7e29b7736c2b1843a2720fc1aa))
* **elb:** address CodeRabbit review comments for ELB cost estimation ([#168](https://github.com/rshade/finfocus-plugin-aws-public/issues/168)) ([f3e7cea](https://github.com/rshade/finfocus-plugin-aws-public/commit/f3e7cea9d12543e63484cec35c110cd1bd1f8883))

## [0.0.11](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.10...v0.0.11) (2025-12-20)

### Features

* **elb:** implement Elastic Load Balancing (ALB/NLB) cost estimation ([#154](https://github.com/rshade/finfocus-plugin-aws-public/issues/154)) ([62989a0](https://github.com/rshade/finfocus-plugin-aws-public/commit/62989a0b0245d05c771c9317db1269776f674dcf)), closes [#017](https://github.com/rshade/finfocus-plugin-aws-public/issues/017)

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.10 ([#148](https://github.com/rshade/finfocus-plugin-aws-public/issues/148)) ([e8402cd](https://github.com/rshade/finfocus-plugin-aws-public/commit/e8402cd555f312ce658b54ab308f1b01eb408060))
* prevent panic in recommendations batch processing and improve validation ([#153](https://github.com/rshade/finfocus-plugin-aws-public/issues/153)) ([84c2b82](https://github.com/rshade/finfocus-plugin-aws-public/commit/84c2b825eb1167508a433461a7e676e72b1a4ecd))

## [0.0.10](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.9...v0.0.10) (2025-12-20)

### Features

* **carbon:** implement carbon emission estimation for EC2 instances ([#132](https://github.com/rshade/finfocus-plugin-aws-public/issues/132)) ([6de8039](https://github.com/rshade/finfocus-plugin-aws-public/commit/6de80391c5b483a907d0d5851609b9a7daacb3fa))
* **dynamodb:** implement DynamoDB On-Demand and Provisioned cost est… ([#141](https://github.com/rshade/finfocus-plugin-aws-public/issues/141)) ([5d5814d](https://github.com/rshade/finfocus-plugin-aws-public/commit/5d5814ddc1789fcd7ce8dae3ce809a361a0983bf))
* **lambda:** implement Lambda function cost estimation ([#121](https://github.com/rshade/finfocus-plugin-aws-public/issues/121)) ([193cc41](https://github.com/rshade/finfocus-plugin-aws-public/commit/193cc4184687516cd56e07b038b2772047c9cfa1)), closes [#53](https://github.com/rshade/finfocus-plugin-aws-public/issues/53)
* **recommendations:** support target_resources batch processing ([#122](https://github.com/rshade/finfocus-plugin-aws-public/issues/122)) ([80165f6](https://github.com/rshade/finfocus-plugin-aws-public/commit/80165f69b75864b84bde51b6568f323be0ada09d)), closes [#118](https://github.com/rshade/finfocus-plugin-aws-public/issues/118)

### Bug Fixes

* **deps:** update module github.com/goccy/go-yaml to v1.19.1 ([#108](https://github.com/rshade/finfocus-plugin-aws-public/issues/108)) ([5e3587a](https://github.com/rshade/finfocus-plugin-aws-public/commit/5e3587ad913a39d858d3741484676a7cdc1c388c))
* **deps:** update module github.com/rshade/finfocus-plugin-aws-public to v0.0.9 ([#117](https://github.com/rshade/finfocus-plugin-aws-public/issues/117)) ([0e8fa71](https://github.com/rshade/finfocus-plugin-aws-public/commit/0e8fa710c60e1cd7d54fbd3530e0b10aeacd91b7))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.10 ([#131](https://github.com/rshade/finfocus-plugin-aws-public/issues/131)) ([de00623](https://github.com/rshade/finfocus-plugin-aws-public/commit/de006236e7c5439404a0904de5ecdc9d582b53a0))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.9 ([#119](https://github.com/rshade/finfocus-plugin-aws-public/issues/119)) ([861b171](https://github.com/rshade/finfocus-plugin-aws-public/commit/861b17175b2f89f3aded3747e0b95c73b9437083))

## [0.0.9](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.8...v0.0.9) (2025-12-17)

### Features

* **finops:** implement GetRecommendations RPC for cost optimization ([#106](https://github.com/rshade/finfocus-plugin-aws-public/issues/106)) ([deb8eff](https://github.com/rshade/finfocus-plugin-aws-public/commit/deb8effc4cd16cbd1add1c32e6757a5317a7cfbc)), closes [#105](https://github.com/rshade/finfocus-plugin-aws-public/issues/105)
* **s3:** implement S3 storage cost estimation ([#99](https://github.com/rshade/finfocus-plugin-aws-public/issues/99)) ([06167dc](https://github.com/rshade/finfocus-plugin-aws-public/commit/06167dc150c5119ecb18d08b1b546a482e9ecfee))

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-spec to v0.4.7 ([#100](https://github.com/rshade/finfocus-plugin-aws-public/issues/100)) ([b623aa3](https://github.com/rshade/finfocus-plugin-aws-public/commit/b623aa30c5b6715e14a4226b78f668b5f6957a07))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.8 ([#107](https://github.com/rshade/finfocus-plugin-aws-public/issues/107)) ([a9a3360](https://github.com/rshade/finfocus-plugin-aws-public/commit/a9a33605c9125b7b1e43a81afe96b57aca22675c))
* **deps:** update module google.golang.org/protobuf to v1.36.11 ([#101](https://github.com/rshade/finfocus-plugin-aws-public/issues/101)) ([463e44a](https://github.com/rshade/finfocus-plugin-aws-public/commit/463e44ae649bc89a2e558bd047dd7fcfe5bc8b2c))
* **resource:** Support Pulumi resource type format ([#97](https://github.com/rshade/finfocus-plugin-aws-public/issues/97)) ([2fb4008](https://github.com/rshade/finfocus-plugin-aws-public/commit/2fb4008af3908522654171939eabd02e4a796562)), closes [#82](https://github.com/rshade/finfocus-plugin-aws-public/issues/82)

## [0.0.8](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.7...v0.0.8) (2025-12-07)

### Features

* **eks:** add EKS pricing validation and missing pricing test coverage ([#93](https://github.com/rshade/finfocus-plugin-aws-public/issues/93)) ([de697c4](https://github.com/rshade/finfocus-plugin-aws-public/commit/de697c49f36ddf6eb6e16c313e8582e38ed8ed52)), closes [#90](https://github.com/rshade/finfocus-plugin-aws-public/issues/90)

### Bug Fixes

* **eks:** resolve pricing parser zero-value bug and case-sensitive support_type ([#95](https://github.com/rshade/finfocus-plugin-aws-public/issues/95)) ([8b24250](https://github.com/rshade/finfocus-plugin-aws-public/commit/8b24250104126abc9dc6e08d144f73220883072c)), closes [#89](https://github.com/rshade/finfocus-plugin-aws-public/issues/89)

### Documentation

* **eks:** clarify EKS cost estimation scope in CLAUDE.md ([#92](https://github.com/rshade/finfocus-plugin-aws-public/issues/92)) ([bac39ac](https://github.com/rshade/finfocus-plugin-aws-public/commit/bac39ac9bb318d339f1c4f6dd662775bd6a23015))

## [0.0.7](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.6...v0.0.7) (2025-12-07)

### Features

* **eks:** implement EKS cluster cost estimation ([#76](https://github.com/rshade/finfocus-plugin-aws-public/issues/76)) ([cc5a19a](https://github.com/rshade/finfocus-plugin-aws-public/commit/cc5a19accba384c05397a77c9c8d65594192a825))

### Bug Fixes

* **resource:** enhance resource type compatibility ([#81](https://github.com/rshade/finfocus-plugin-aws-public/issues/81)) ([74fd00d](https://github.com/rshade/finfocus-plugin-aws-public/commit/74fd00dcf7cfc77b08c26574285eb750e58f4379))

## [0.0.6](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.5...v0.0.6) (2025-12-06)

### Bug Fixes

* **release:** fix automated release workflow for GoReleaser v2 ([84fc43e](https://github.com/rshade/finfocus-plugin-aws-public/commit/84fc43e7ed052237c14e04e286de5af6cc2c2140))
* **release:** remove verify-regions step blocking automated releases ([ebfe7e3](https://github.com/rshade/finfocus-plugin-aws-public/commit/ebfe7e3436afe964070a0f614f1c3190299d4386))

## [0.0.5](https://github.com/rshade/finfocus-plugin-aws-public/compare/v0.0.4...v0.0.5) (2025-12-06)

### Features

* add support for 4 Asia Pacific AWS regions ([#19](https://github.com/rshade/finfocus-plugin-aws-public/issues/19)) ([1c19ca5](https://github.com/rshade/finfocus-plugin-aws-public/commit/1c19ca5cb9f557399068f7daea1405b25b5be984)), closes [#1](https://github.com/rshade/finfocus-plugin-aws-public/issues/1)
* add support for additional US regions (us-west-1, us-gov-west-1, us-gov-east-1) ([#46](https://github.com/rshade/finfocus-plugin-aws-public/issues/46)) ([ce71fd4](https://github.com/rshade/finfocus-plugin-aws-public/commit/ce71fd45f35379ca9f8db86f12ace007f54950de)), closes [#4](https://github.com/rshade/finfocus-plugin-aws-public/issues/4)
* automate region build matrix ([#49](https://github.com/rshade/finfocus-plugin-aws-public/issues/49)) ([8003dcf](https://github.com/rshade/finfocus-plugin-aws-public/commit/8003dcff87680c42255c5a6ebb0092389a5b0ed5))
* **build:** replace sed/awk YAML parsing with Go-based parser ([#72](https://github.com/rshade/finfocus-plugin-aws-public/issues/72)) ([df27421](https://github.com/rshade/finfocus-plugin-aws-public/commit/df27421015168860c140beeedb7b6394d3ac29b6))
* implement AWS public pricing plugin with gRPC interface ([5f1de2e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5f1de2edd0851519cd0998ce077358a65a3eb3d2))
* implement fallback GetActualCost using runtime × list price ([#34](https://github.com/rshade/finfocus-plugin-aws-public/issues/34)) ([25122b2](https://github.com/rshade/finfocus-plugin-aws-public/commit/25122b2a599083d4e324c9815283689219fc0b53)), closes [#24](https://github.com/rshade/finfocus-plugin-aws-public/issues/24)
* implement Zerolog Structured Logging with Trace Propagation ([#39](https://github.com/rshade/finfocus-plugin-aws-public/issues/39)) ([8ab8037](https://github.com/rshade/finfocus-plugin-aws-public/commit/8ab803714fa9ab6fe96d09adb2a6dd807eba45f2))
* MVP implementation - AWS public pricing plugin ([b093949](https://github.com/rshade/finfocus-plugin-aws-public/commit/b093949bb5dab85ad95f3fc415e5d30b948ca887))
* **pricing:** add Canada and South America regions with real AWS pricing ([#43](https://github.com/rshade/finfocus-plugin-aws-public/issues/43)) ([2406c34](https://github.com/rshade/finfocus-plugin-aws-public/commit/2406c34e48ed975358d77b52240c901ed1a1f710))

### Bug Fixes

* **deps:** update github.com/rshade/finfocus-core digest to 4680d9c ([#18](https://github.com/rshade/finfocus-plugin-aws-public/issues/18)) ([38f0bde](https://github.com/rshade/finfocus-plugin-aws-public/commit/38f0bdea8ce2b3d119372a097b3872f1b027a769))
* **deps:** update github.com/rshade/finfocus-core digest to b2ad29f ([#11](https://github.com/rshade/finfocus-plugin-aws-public/issues/11)) ([859d4d1](https://github.com/rshade/finfocus-plugin-aws-public/commit/859d4d1fdda7fb36a51cda6b4b0f983f8eb1fad6))
* **deps:** update github.com/rshade/finfocus-core digest to c93f761 ([#21](https://github.com/rshade/finfocus-plugin-aws-public/issues/21)) ([060cb63](https://github.com/rshade/finfocus-plugin-aws-public/commit/060cb6316d28d21fd2ff788e8eff5327e7f17a8c))
* **deps:** update module github.com/goccy/go-yaml to v1.19.0 ([#61](https://github.com/rshade/finfocus-plugin-aws-public/issues/61)) ([e83e42b](https://github.com/rshade/finfocus-plugin-aws-public/commit/e83e42b50bc0083a1adb55c887f48a104d666eb3))
* **deps:** update module github.com/rshade/finfocus-core to v0.1.0 ([#32](https://github.com/rshade/finfocus-plugin-aws-public/issues/32)) ([3477911](https://github.com/rshade/finfocus-plugin-aws-public/commit/3477911cb7150a81eeef979b110874f71ba5c695))
* **deps:** update module github.com/rshade/finfocus-core to v0.1.1 ([#41](https://github.com/rshade/finfocus-plugin-aws-public/issues/41)) ([251f432](https://github.com/rshade/finfocus-plugin-aws-public/commit/251f4322e0cb9af7b444cb96e02fe5d9040eafe7))
* **deps:** update module github.com/rshade/finfocus-spec to v0.3.0 ([#12](https://github.com/rshade/finfocus-plugin-aws-public/issues/12)) ([e4d435d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e4d435d5ca86ab9402f272fd44c362a5eef7246f))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.0 ([#37](https://github.com/rshade/finfocus-plugin-aws-public/issues/37)) ([997ca6c](https://github.com/rshade/finfocus-plugin-aws-public/commit/997ca6c92d476130703683aea7d417df5bfb7a27))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.1 ([#40](https://github.com/rshade/finfocus-plugin-aws-public/issues/40)) ([5de522e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5de522ec3acaddae79dbc3eb5b28c614e326c02a))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.2 ([#47](https://github.com/rshade/finfocus-plugin-aws-public/issues/47)) ([21dbb97](https://github.com/rshade/finfocus-plugin-aws-public/commit/21dbb97f4ccc7a0ea23f535128cc97d87eaa74e2))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.3 ([#69](https://github.com/rshade/finfocus-plugin-aws-public/issues/69)) ([b56c439](https://github.com/rshade/finfocus-plugin-aws-public/commit/b56c439873dec68432d6ff621308e90663692d1d))

### Documentation

* clarify zerolog logging requirements in constitution v2.1.1 ([#74](https://github.com/rshade/finfocus-plugin-aws-public/issues/74)) ([88e8d2f](https://github.com/rshade/finfocus-plugin-aws-public/commit/88e8d2f585a73f26fe22bf28903c931ebd43f7db))
* updating the constitution ([0c15505](https://github.com/rshade/finfocus-plugin-aws-public/commit/0c1550548c65d2646f7d30243c19f0246220297a))

## [0.0.4](https://github.com/rshade/finfocus-plugin-aws-public/compare/finfocus-plugin-aws-public-v0.0.3...finfocus-plugin-aws-public-v0.0.4) (2025-11-30)

### Features

* **pricing:** add Canada and South America regions with real AWS pricing ([#43](https://github.com/rshade/finfocus-plugin-aws-public/issues/43)) ([2406c34](https://github.com/rshade/finfocus-plugin-aws-public/commit/2406c34e48ed975358d77b52240c901ed1a1f710))

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-core to v0.1.1 ([#41](https://github.com/rshade/finfocus-plugin-aws-public/issues/41)) ([251f432](https://github.com/rshade/finfocus-plugin-aws-public/commit/251f4322e0cb9af7b444cb96e02fe5d9040eafe7))

## [0.0.3](https://github.com/rshade/finfocus-plugin-aws-public/compare/finfocus-plugin-aws-public-v0.0.2...finfocus-plugin-aws-public-v0.0.3) (2025-11-29)

### Features

* implement Zerolog Structured Logging with Trace Propagation ([#39](https://github.com/rshade/finfocus-plugin-aws-public/issues/39)) ([8ab8037](https://github.com/rshade/finfocus-plugin-aws-public/commit/8ab803714fa9ab6fe96d09adb2a6dd807eba45f2))

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-spec to v0.4.0 ([#37](https://github.com/rshade/finfocus-plugin-aws-public/issues/37)) ([997ca6c](https://github.com/rshade/finfocus-plugin-aws-public/commit/997ca6c92d476130703683aea7d417df5bfb7a27))
* **deps:** update module github.com/rshade/finfocus-spec to v0.4.1 ([#40](https://github.com/rshade/finfocus-plugin-aws-public/issues/40)) ([5de522e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5de522ec3acaddae79dbc3eb5b28c614e326c02a))

## [0.0.2](https://github.com/rshade/finfocus-plugin-aws-public/compare/finfocus-plugin-aws-public-v0.0.1...finfocus-plugin-aws-public-v0.0.2) (2025-11-26)

### Features

* implement fallback GetActualCost using runtime × list price ([#34](https://github.com/rshade/finfocus-plugin-aws-public/issues/34)) ([25122b2](https://github.com/rshade/finfocus-plugin-aws-public/commit/25122b2a599083d4e324c9815283689219fc0b53)), closes [#24](https://github.com/rshade/finfocus-plugin-aws-public/issues/24)

### Bug Fixes

* **deps:** update module github.com/rshade/finfocus-core to v0.1.0 ([#32](https://github.com/rshade/finfocus-plugin-aws-public/issues/32)) ([3477911](https://github.com/rshade/finfocus-plugin-aws-public/commit/3477911cb7150a81eeef979b110874f71ba5c695))

## [0.0.1](https://github.com/rshade/finfocus-plugin-aws-public/compare/finfocus-plugin-aws-public-v0.0.1...finfocus-plugin-aws-public-v0.0.1) (2025-11-26)

### Features

* add support for 4 Asia Pacific AWS regions ([#19](https://github.com/rshade/finfocus-plugin-aws-public/issues/19)) ([1c19ca5](https://github.com/rshade/finfocus-plugin-aws-public/commit/1c19ca5cb9f557399068f7daea1405b25b5be984)), closes [#1](https://github.com/rshade/finfocus-plugin-aws-public/issues/1)
* implement AWS public pricing plugin with gRPC interface ([5f1de2e](https://github.com/rshade/finfocus-plugin-aws-public/commit/5f1de2edd0851519cd0998ce077358a65a3eb3d2))
* MVP implementation - AWS public pricing plugin ([b093949](https://github.com/rshade/finfocus-plugin-aws-public/commit/b093949bb5dab85ad95f3fc415e5d30b948ca887))

### Bug Fixes

* **deps:** update github.com/rshade/finfocus-core digest to 4680d9c ([#18](https://github.com/rshade/finfocus-plugin-aws-public/issues/18)) ([38f0bde](https://github.com/rshade/finfocus-plugin-aws-public/commit/38f0bdea8ce2b3d119372a097b3872f1b027a769))
* **deps:** update github.com/rshade/finfocus-core digest to b2ad29f ([#11](https://github.com/rshade/finfocus-plugin-aws-public/issues/11)) ([859d4d1](https://github.com/rshade/finfocus-plugin-aws-public/commit/859d4d1fdda7fb36a51cda6b4b0f983f8eb1fad6))
* **deps:** update github.com/rshade/finfocus-core digest to c93f761 ([#21](https://github.com/rshade/finfocus-plugin-aws-public/issues/21)) ([060cb63](https://github.com/rshade/finfocus-plugin-aws-public/commit/060cb6316d28d21fd2ff788e8eff5327e7f17a8c))
* **deps:** update module github.com/rshade/finfocus-spec to v0.3.0 ([#12](https://github.com/rshade/finfocus-plugin-aws-public/issues/12)) ([e4d435d](https://github.com/rshade/finfocus-plugin-aws-public/commit/e4d435d5ca86ab9402f272fd44c362a5eef7246f))

### Documentation

* updating the constitution ([0c15505](https://github.com/rshade/finfocus-plugin-aws-public/commit/0c1550548c65d2646f7d30243c19f0246220297a))
