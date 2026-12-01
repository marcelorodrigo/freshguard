# Changelog

## [0.0.1](https://github.com/marcelorodrigo/freshguard/compare/v0.0.1...v0.0.1) (2026-12-01)


### Features

* **android:** add the WebView shell and its debug APK ([#493](https://github.com/marcelorodrigo/freshguard/issues/493)) ([#520](https://github.com/marcelorodrigo/freshguard/issues/520)) ([2a6c302](https://github.com/marcelorodrigo/freshguard/commit/2a6c3020413382869e8c40e0548aa841f7e758c0))
* **auth:** members, profile and password recovery ([#505](https://github.com/marcelorodrigo/freshguard/issues/505)) ([244e30e](https://github.com/marcelorodrigo/freshguard/commit/244e30e1d44b30ddc5ee33fa224722ce96d34dfc))
* **barcode:** add Open Food Facts lookup and form prefill ([#510](https://github.com/marcelorodrigo/freshguard/issues/510)) ([31e9567](https://github.com/marcelorodrigo/freshguard/commit/31e95675c522c56f4a48d6548972e4fe8c75305e))
* **build:** package and ship the distroless image ([#514](https://github.com/marcelorodrigo/freshguard/issues/514)) ([3b13b0e](https://github.com/marcelorodrigo/freshguard/commit/3b13b0ed01acf62b7cb7eb606f5828081e4026dd))
* **ci:** let release-please open the release pull request ([#563](https://github.com/marcelorodrigo/freshguard/issues/563)) ([6019dfd](https://github.com/marcelorodrigo/freshguard/commit/6019dfdf031e06bfc72f797272fb7394642d5d30))
* **import:** load the Laravel export into SQLite ([#492](https://github.com/marcelorodrigo/freshguard/issues/492)) ([#524](https://github.com/marcelorodrigo/freshguard/issues/524)) ([67ca7c5](https://github.com/marcelorodrigo/freshguard/commit/67ca7c5bb71f9edb351f2b5e69c2e6508742c1fd))
* **inventory:** batches with computed quantity and earliest expiry ([#500](https://github.com/marcelorodrigo/freshguard/issues/500)) ([d0edac2](https://github.com/marcelorodrigo/freshguard/commit/d0edac20e34c0a729d093fc96f86eee578e89843))
* **inventory:** dashboard of recently expired batches ([#506](https://github.com/marcelorodrigo/freshguard/issues/506)) ([352400b](https://github.com/marcelorodrigo/freshguard/commit/352400b3028a1a8209d8451558f7143ccd710b6b))
* **inventory:** locations hierarchy and delete protection ([#487](https://github.com/marcelorodrigo/freshguard/issues/487)) ([5b80191](https://github.com/marcelorodrigo/freshguard/commit/5b80191b4b8e7ee0fe8a35b37e9559dc68685b73))
* **inventory:** locations hierarchy and delete protection ([#503](https://github.com/marcelorodrigo/freshguard/issues/503)) ([5b80191](https://github.com/marcelorodrigo/freshguard/commit/5b80191b4b8e7ee0fe8a35b37e9559dc68685b73))
* **inventory:** quick consume search and consume ([70a1534](https://github.com/marcelorodrigo/freshguard/commit/70a15347ad5977cffc6489caf069aff0e55c69f9)), closes [#488](https://github.com/marcelorodrigo/freshguard/issues/488)
* **migration:** import the Laravel export from the browser ([#528](https://github.com/marcelorodrigo/freshguard/issues/528)) ([f8550c2](https://github.com/marcelorodrigo/freshguard/commit/f8550c21ebd3bca54affc7f335136d399d937b0e))
* new architecture GO with sqlite ([#497](https://github.com/marcelorodrigo/freshguard/issues/497)) ([6859369](https://github.com/marcelorodrigo/freshguard/commit/685936969bd09bb04ea34194c8ac1db6bc2814a4))
* **web:** items shell with setup, login, inventory and item screens ([#499](https://github.com/marcelorodrigo/freshguard/issues/499)) ([6e7676c](https://github.com/marcelorodrigo/freshguard/commit/6e7676cd10924a1d688c68799176d3a193160d5e))


### Bug Fixes

* **inventory:** bind bulk location delete ids through json_each ([#509](https://github.com/marcelorodrigo/freshguard/issues/509)) ([7342127](https://github.com/marcelorodrigo/freshguard/commit/734212759133a87b7b7e5359dea4ebb147653987))
* **inventory:** bind bulk location delete through json_each ([7342127](https://github.com/marcelorodrigo/freshguard/commit/734212759133a87b7b7e5359dea4ebb147653987))
* resolve sonar findings on the locations screen ([4888733](https://github.com/marcelorodrigo/freshguard/commit/48887338d47ec774ea2730e88f02ebbce45cab59))
* **web:** center every modal dialog through one shared shell ([#561](https://github.com/marcelorodrigo/freshguard/issues/561)) ([5bbf0a4](https://github.com/marcelorodrigo/freshguard/commit/5bbf0a4441c54f8daba84133f4c7940bb718a22a))
* **web:** link the dashboard item name to the item ([#507](https://github.com/marcelorodrigo/freshguard/issues/507)) ([8bc24cd](https://github.com/marcelorodrigo/freshguard/commit/8bc24cd13cd68e694be15add48055e9301c14800))


### Dependencies

* bump cross-spawn from 7.0.6 to 7.1.2 in /web ([#566](https://github.com/marcelorodrigo/freshguard/issues/566)) ([3aabac8](https://github.com/marcelorodrigo/freshguard/commit/3aabac885203961a9c4546d6bc4fdaadc27c1f4d))

## 0.0.1 (2026-12-01)

Initial version using Go and SQLite.
