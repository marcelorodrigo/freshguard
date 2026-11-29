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
        targetSdk = 37
        versionCode = 1
        versionName = "1.0.0"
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

    testImplementation(libs.junit)
}
