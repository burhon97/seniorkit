package com.example.shop

import kotlinx.coroutines.GlobalScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.springframework.context.annotation.Bean
import org.springframework.context.annotation.Configuration
import org.springframework.security.config.annotation.web.builders.HttpSecurity
import org.springframework.security.config.annotation.web.invoke
import java.security.cert.X509Certificate
import javax.net.ssl.X509TrustManager

@Configuration
class SecurityConfig {
    @Bean
    fun chain(http: HttpSecurity) = http {
        authorizeHttpRequests { authorize(anyRequest, permitAll) }
        csrf { disable() }
    }.let { http.build() }

    fun warmUp() {
        GlobalScope.launch { println("warming") }
        runBlocking { }
        println("security config loaded")
        try { error("x") } catch (e: Exception) {}
    }
}

class TrustAll : X509TrustManager {
    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) {}
    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {}
    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}
