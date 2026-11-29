plugins { id("com.android.application") version "9.1.1" }

android {
    namespace = "com.dreamecho.player"
    compileSdk = 36
    defaultConfig {
        applicationId = "com.dreamecho.player"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "0.1.0"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildTypes { release { isMinifyEnabled = false } }
}

dependencies { implementation(project(":protocol")) }
