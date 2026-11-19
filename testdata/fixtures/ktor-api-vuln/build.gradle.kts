plugins {
    kotlin("jvm") version "2.3.21"
    id("io.ktor.plugin") version "3.3.2"
}

dependencies {
    implementation("io.ktor:ktor-server-netty")
    implementation("io.ktor:ktor-server-cors")
}
