plugins {
    // AGP 9 compiles the Kotlin sources itself (built-in Kotlin).
    id("com.android.application")
}

android {
    namespace = "io.github.dovvai.groovee"
    compileSdk = 36
    // The NDK gomobile builds with (Makefile's ANDROID_NDK_HOME); AGP uses
    // its strip tool on libgojni.so.
    ndkVersion = "29.0.13599879"

    defaultConfig {
        applicationId = "io.github.dovvai.groovee"
        minSdk = 26
        targetSdk = 36 // 37+ will need Android's local-network permission for discovery and control
        versionCode = 1
        versionName = "1.0"
        // The Go library is built for arm64 only.
        ndk { abiFilters += "arm64-v8a" }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            // Sideloaded only: the debug key lets it install over a debug
            // build without losing the saved lights.
            signingConfig = signingConfigs.getByName("debug")
        }
    }
}

dependencies {
    // The Go bridge, built by `make android-aar`.
    implementation(files("libs/groovee.aar"))
    implementation("androidx.webkit:webkit:1.18.0")
    implementation("androidx.core:core:1.17.0")
}
