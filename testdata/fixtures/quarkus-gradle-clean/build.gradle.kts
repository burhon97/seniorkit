plugins {
    java
    id("io.quarkus") version "3.20.0"
    id("com.diffplug.spotless") version "7.0.2"
    id("net.ltgt.errorprone") version "4.1.0"
}

repositories { mavenCentral() }

dependencies {
    implementation(enforcedPlatform("io.quarkus.platform:quarkus-bom:3.20.0"))
    implementation("io.quarkus:quarkus-rest-jackson")
    implementation("io.quarkus:quarkus-hibernate-validator")
    errorprone("com.google.errorprone:error_prone_core:2.36.0")
    testImplementation("io.quarkus:quarkus-junit5")
    testImplementation("io.rest-assured:rest-assured")
}

java {
    toolchain { languageVersion = JavaLanguageVersion.of(21) }
}

tasks.test { useJUnitPlatform() }

spotless {
    java { googleJavaFormat() }
}
