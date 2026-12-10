# Changelog

## [0.2.3](https://github.com/marcelorodrigo/freshguard/compare/v0.2.2...v0.2.3) (2026-12-10)


### Bug Fixes

* **web:** size table columns from the grid, not from a cell ([#655](https://github.com/marcelorodrigo/freshguard/issues/655)) ([c27cc30](https://github.com/marcelorodrigo/freshguard/commit/c27cc308b721ecfb44bb1ab7d9bbcbf799583d18))

## [0.2.2](https://github.com/marcelorodrigo/freshguard/compare/v0.2.1...v0.2.2) (2026-12-09)


### Bug Fixes

* **web:** align the list toolbars on the control, not the group centre ([#652](https://github.com/marcelorodrigo/freshguard/issues/652)) ([48c90dd](https://github.com/marcelorodrigo/freshguard/commit/48c90dd73d82f65e80d09a681e47c57fdea05c8c))

## [0.2.1](https://github.com/marcelorodrigo/freshguard/compare/v0.2.0...v0.2.1) (2026-12-09)


### Bug Fixes

* **cmd:** apply FRESHGUARD_TZ to every subcommand and log the resolved zone ([#649](https://github.com/marcelorodrigo/freshguard/issues/649)) ([3e2798b](https://github.com/marcelorodrigo/freshguard/commit/3e2798baf68c401f43abbd72ce3c8fbd4c1cc4c0))
* **config:** default FRESHGUARD_TZ to UTC and record whether it was set ([#647](https://github.com/marcelorodrigo/freshguard/issues/647)) ([8caf2d7](https://github.com/marcelorodrigo/freshguard/commit/8caf2d718a465e83f38f477c6664105e39274c5a)), closes [#644](https://github.com/marcelorodrigo/freshguard/issues/644)

## [0.2.0](https://github.com/marcelorodrigo/freshguard/compare/v0.1.0...v0.2.0) (2026-12-06)


### Features

* **web:** adopt ui-sdk and Lucide as the component layer ([#612](https://github.com/marcelorodrigo/freshguard/issues/612)) ([#626](https://github.com/marcelorodrigo/freshguard/issues/626)) ([4d5b3da](https://github.com/marcelorodrigo/freshguard/commit/4d5b3da99a43526da151e754559b6c1db14e37cb))
* **web:** ship the FreshGuard redesign ([#643](https://github.com/marcelorodrigo/freshguard/issues/643)) ([a668623](https://github.com/marcelorodrigo/freshguard/commit/a6686230e2a4eda8a48e8eeef222ba704b540409))


### Dependencies

* **web:** add ui-sdk for evaluation ([#616](https://github.com/marcelorodrigo/freshguard/issues/616)) ([#619](https://github.com/marcelorodrigo/freshguard/issues/619)) ([32bbdc7](https://github.com/marcelorodrigo/freshguard/commit/32bbdc72bc51d2b152a058f0dd612bdb9e31f38a))

## [0.1.0](https://github.com/marcelorodrigo/freshguard/compare/v0.0.1...v0.1.0) (2026-12-03)


### Features

* **android:** capability host, signed releases and self-update ([#548](https://github.com/marcelorodrigo/freshguard/issues/548)) ([#572](https://github.com/marcelorodrigo/freshguard/issues/572)) ([4e82991](https://github.com/marcelorodrigo/freshguard/commit/4e829913abe0c568eca49993195ac853044cf103))
* **api:** answer failures as RFC 9457 problem objects ([#589](https://github.com/marcelorodrigo/freshguard/issues/589)) ([9f14858](https://github.com/marcelorodrigo/freshguard/commit/9f148586f7a7806e2c515432fc157011e714d7ac))
* **api:** move the version into the media type and finish the route surface ([#593](https://github.com/marcelorodrigo/freshguard/issues/593)) ([bac1fc5](https://github.com/marcelorodrigo/freshguard/commit/bac1fc5cc0696f703c7029063f3bf97df3046005))
* **api:** page collections by cursor with absolute links ([#591](https://github.com/marcelorodrigo/freshguard/issues/591)) ([b8d4c87](https://github.com/marcelorodrigo/freshguard/commit/b8d4c87018d04facb3e7f8708f64ba959ba9acfb)), closes [#585](https://github.com/marcelorodrigo/freshguard/issues/585)
* **web:** put the theme switch in the header, left of the user menu ([#602](https://github.com/marcelorodrigo/freshguard/issues/602)) ([129cee2](https://github.com/marcelorodrigo/freshguard/commit/129cee2254d76ea23ac7e44cba63ec04513ba1f3))
* **web:** three-way System/Light/Dark theme with a Profile control and Android follow-through ([#581](https://github.com/marcelorodrigo/freshguard/issues/581)) ([ad7e6ce](https://github.com/marcelorodrigo/freshguard/commit/ad7e6cedd63d9fc1f5c7db0cd43dbd414a1c0bbb))


### Bug Fixes

* **api:** keep the request host out of the 201 Location ([#598](https://github.com/marcelorodrigo/freshguard/issues/598)) ([6b5543c](https://github.com/marcelorodrigo/freshguard/commit/6b5543c2d2c493e309ffe8853e80888c50b6c9fc))
* **ci:** count the SPA's screens in the Sonar coverage gate ([#603](https://github.com/marcelorodrigo/freshguard/issues/603)) ([f1fdeed](https://github.com/marcelorodrigo/freshguard/commit/f1fdeed1364b053d981917447148b9dae6b470f5))


### Dependencies

* bump eslint-plugin-vue from 10.12.1 to 10.13.0 in /web in the web-dependencies group ([#595](https://github.com/marcelorodrigo/freshguard/issues/595)) ([d9f3dd5](https://github.com/marcelorodrigo/freshguard/commit/d9f3dd531a3d294d11e96a4ba988c2c23ecb7b7b))

## [0.0.1](https://github.com/marcelorodrigo/freshguard/compare/v0.0.1...v0.0.1) (2026-12-01)

Initial version using Go and SQLite.
