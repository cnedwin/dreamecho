pluginManagement {
    repositories {
        gradlePluginPortal()
        google()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "dreamecho-player-native"

include(":protocol")

include(":ui-compile")

if (providers.gradleProperty("dreamechoAndroid").orNull == "true") include(":app")
