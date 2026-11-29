import groovy.json.JsonOutput
import groovy.json.JsonSlurper

plugins { kotlin("jvm") }

val generatedRoutes = layout.buildDirectory.dir("generated/contract-routes")
val publicApi = rootProject.projectDir.resolve("../../../contracts/openapi/public.openapi.json")
val generateContractRoutes by tasks.registering {
    inputs.file(publicApi)
    outputs.dir(generatedRoutes)
    doLast {
        val api = JsonSlurper().parse(publicApi) as? Map<*, *> ?: error("Invalid canonical OpenAPI")
        val paths = api["paths"] as? Map<*, *> ?: error("Missing canonical paths")
        val routes = sortedMapOf<String, Pair<String, String>>()
        for ((uri, methods) in paths) {
            require(uri is String && Regex("""/api/dreamecho/v[1-9][0-9]*/[^/?#\s][^?#\s]*""").matches(uri))
            for ((method, body) in methods as? Map<*, *> ?: error("Invalid method inventory")) {
                if (method !in setOf("get", "post", "put", "patch", "delete")) continue
                val id =
                    (body as? Map<*, *>)?.get("operationId") as? String
                        ?: error("Missing operation ID")
                require(Regex("^[a-z][A-Za-z0-9]*$").matches(id))
                require(routes.put(id, method.toString().uppercase() to uri) == null)
            }
        }
        fun literal(value: String) = JsonOutput.toJson(value).replace("$", "\\$")
        val source = buildString {
            appendLine("// Generated from canonical public OpenAPI; do not edit.")
            appendLine("package com.dreamecho.player.contracts")
            appendLine("object DreamEchoRoutes {")
            appendLine("  data class Route(val method:String,val template:String) {")
            appendLine("    fun path(parameters:Map<String,String> = emptyMap()):String {")
            appendLine(
                "      val names=Regex(\"\\\\{([A-Za-z0-9]+)\\\\}\").findAll(template).map{it.groupValues[1]}.toSet()"
            )
            appendLine("      require(parameters.keys==names)")
            appendLine(
                "      var result=template;for((key,value) in parameters){require(Regex(\"^de_[a-z0-9]+_[0-9a-hjkmnp-tv-z]{26}$\").matches(value));result=result.replace(\"{\"+key+\"}\",value)}"
            )
            appendLine("      return result")
            appendLine("    }")
            appendLine("  }")
            for ((id, route) in routes) appendLine(
                "  val $id=Route(${literal(route.first)},${literal(route.second)})"
            )
            appendLine("}")
        }
        val file =
            generatedRoutes.get().file("com/dreamecho/player/contracts/DreamEchoRoutes.kt").asFile
        file.parentFile.mkdirs()
        file.writeText(source)
    }
}

kotlin {
    jvmToolchain(21)
    compilerOptions {
        jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17)
        allWarningsAsErrors.set(true)
    }
    sourceSets.main { kotlin.srcDir(generatedRoutes) }
}

tasks.named("compileKotlin") { dependsOn(generateContractRoutes) }

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

dependencies {
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.9.0")
    implementation("io.github.erdtman:java-json-canonicalization:1.1")
    implementation("com.squareup.okhttp3:okhttp:5.5.1")
    implementation("com.squareup.okio:okio:3.18.2")
    testImplementation("junit:junit:4.13.2")
}

dependencyLocking { lockAllConfigurations() }

tasks.test {
    useJUnit()
    systemProperty("dreamecho.repository", rootProject.projectDir.resolve("../../..").canonicalPath)
}

val smoke by sourceSets.creating {
    compileClasspath += sourceSets.main.get().output
    runtimeClasspath += sourceSets.main.get().output
}

configurations[smoke.implementationConfigurationName].extendsFrom(
    configurations.implementation.get()
)

configurations[smoke.runtimeOnlyConfigurationName].extendsFrom(configurations.runtimeOnly.get())

tasks.register<JavaExec>("nativeSmoke") {
    dependsOn(smoke.classesTaskName)
    classpath = smoke.runtimeClasspath
    mainClass.set("com.dreamecho.player.adapters.NativeSmoke")
}

tasks.register<JavaExec>("preferenceSmoke") {
    dependsOn(smoke.classesTaskName)
    classpath = smoke.runtimeClasspath
    mainClass.set("com.dreamecho.player.adapters.PreferenceSmoke")
}

tasks.register<JavaExec>("exportContractFixtures") {
    dependsOn(smoke.classesTaskName)
    classpath = smoke.runtimeClasspath
    mainClass.set("com.dreamecho.player.adapters.ContractFixtureExporter")
    args(layout.buildDirectory.file("contract-fixtures.json").get().asFile.absolutePath)
}
