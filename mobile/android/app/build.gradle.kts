// AGP 9 compiles Kotlin itself (built-in Kotlin), so there is no
// `org.jetbrains.kotlin.android` plugin here: applying it is an error now.
plugins {
    alias(libs.plugins.android.application)
}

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
        versionCode = (project.findProperty("freshguardVersionCode") as String?)?.toInt() ?: 1
        versionName = (project.findProperty("freshguardVersionName") as String?) ?: "0.0.0-dev"
    }

    buildTypes {
        // No signing, no shrinking, no releases in v1 (decision D12).
        debug {
            isMinifyEnabled = false
        }
        release {
            isMinifyEnabled = false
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
