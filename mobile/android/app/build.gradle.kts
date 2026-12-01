// AGP 9 compiles Kotlin itself (built-in Kotlin), so there is no
// `org.jetbrains.kotlin.android` plugin here: applying it is an error now.
plugins {
    alias(libs.plugins.android.application)
}

// The release keystore lives in CI secrets and nowhere else. When the material
// is absent this variant stays unsigned, and the release job refuses to publish
// an unsigned APK rather than falling back to a debug key nobody can update
// over (docs/releases.md, "Android is a separate train").
val releaseKeystore: String? = System.getenv("FRESHGUARD_KEYSTORE")
val releaseKeystorePassword: String? = System.getenv("FRESHGUARD_KEYSTORE_PASSWORD")
val releaseKeyAlias: String? = System.getenv("FRESHGUARD_KEY_ALIAS")
val releaseKeyPassword: String? = System.getenv("FRESHGUARD_KEY_PASSWORD")
val signingAvailable = listOf(
    releaseKeystore,
    releaseKeystorePassword,
    releaseKeyAlias,
    releaseKeyPassword,
).all { !it.isNullOrBlank() }

android {
    namespace = "app.freshguard.shell"
    compileSdk = 37

    defaultConfig {
        applicationId = "app.freshguard.shell"
        minSdk = 26
        // 37 is where local-network traffic is gatekept; setup asks for the
        // grant before the first page load (ticket #558).
        targetSdk = 37
        // The release job overrides both from the `android-vX.Y.Z` tag:
        // versionCode = major*10000 + minor*100 + patch. A local build stays
        // 0.0.0-dev / 1 and is never published.
        versionCode = System.getenv("FRESHGUARD_VERSION_CODE")?.toIntOrNull()
            ?: (project.findProperty("freshguardVersionCode") as String?)?.toInt() ?: 1
        versionName = System.getenv("FRESHGUARD_VERSION_NAME")
            ?: (project.findProperty("freshguardVersionName") as String?) ?: "0.0.0-dev"
    }

    signingConfigs {
        if (signingAvailable) {
            create("release") {
                storeFile = file(releaseKeystore!!)
                storePassword = releaseKeystorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        // No shrinking: the shell is small enough that ProGuard would only
        // break reflection the WebView bridge does not have.
        debug {
            isMinifyEnabled = false
        }
        release {
            isMinifyEnabled = false
            // Null when CI did not provide the keystore: the release job then
            // finds app-release-unsigned.apk and fails.
            signingConfig = signingConfigs.findByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        viewBinding = true
    }
}

dependencies {
    implementation(libs.androidx.appcompat)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity)
    implementation(libs.androidx.webkit)

    testImplementation(libs.junit)
    testImplementation(libs.json)
}
