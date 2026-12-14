// Versions are pinned to a known-compatible set (AGP 8.5 + Kotlin 1.9).
// If Android Studio offers newer ones, upgrade AGP and Chaquopy together (see https://chaquo.com/chaquopy/doc/current/versions.html).
plugins {
    id("com.android.application") version "8.5.2" apply false
    id("org.jetbrains.kotlin.android") version "1.9.24" apply false
}
