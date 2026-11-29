plugins { kotlin("jvm") }

kotlin {
    jvmToolchain(21)
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        allWarningsAsErrors.set(true)
    }
    sourceSets.main { kotlin.srcDir("../app/src/main/kotlin") }
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

dependencies {
    implementation(project(":protocol"))
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.9.0")
    compileOnly("org.robolectric:android-all:14-robolectric-10818077")
}

dependencyLocking {
    lockAllConfigurations()
} // Compile-only check against the published AOSP Android 14 framework API. This
// task neither builds an APK nor claims Android lifecycle/render verification.
