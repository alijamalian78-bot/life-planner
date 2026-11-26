plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("com.chaquo.python")
}

android {
    namespace = "ir.planner.app"
    compileSdk = 34

    defaultConfig {
        applicationId = "ir.planner.app"
        minSdk = 26
        targetSdk = 34
        versionCode = 1
        versionName = "1.0"
        ndk {
            // real phones (arm) + emulator (x86_64). Remove ABIs you do not need to make the APK smaller.
            abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64")
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
}

chaquopy {
    defaultConfig {
        version = "3.11"
        pip {
            // Optional: a PyPI mirror reachable from Iran. Uncomment the next line if the default index is slow/blocked.
            // options("-i", "https://mirror-pypi.runflare.com/simple")
            install("-r", "../../requirements-android.txt")
        }
        // Flask reads templates/, static/ and migrations/ from disk, so the package must be extracted from the APK.
        extractPackages("planner")
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.13.1")
    implementation("androidx.appcompat:appcompat:1.7.0")
    implementation("androidx.activity:activity-ktx:1.9.1")
}
