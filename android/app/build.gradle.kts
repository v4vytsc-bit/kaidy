plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "dev.kaidy.app"
    compileSdk = 35

    defaultConfig {
        applicationId = "dev.kaidy.app"
        minSdk = 24
        targetSdk = 35
        versionCode = 1122
        versionName = "1.1.22"

        ndk {
            abiFilters += listOf("arm64-v8a")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            // Sign release with debug key by default when no custom keystore is provided,
            // so CI builds produce an immediately installable APK.
            signingConfig = signingConfigs.getByName("debug")
        }
        debug {
            applicationIdSuffix = ""
        }
    }

    packaging {
        jniLibs {
            // Required so Android extracts libkaidy.so into nativeLibraryDir with +x permissions
            // (Android 10+ W^X blocks executing binaries directly from app filesDir).
            useLegacyPackaging = true
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.13.1")
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.webkit:webkit:1.12.1")
}
