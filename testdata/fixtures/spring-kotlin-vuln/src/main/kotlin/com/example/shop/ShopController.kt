package com.example.shop

import org.springframework.jdbc.core.JdbcTemplate
import org.springframework.web.bind.annotation.*
import org.springframework.web.multipart.MultipartFile
import java.io.File
import java.io.ObjectInputStream
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.xml.parsers.DocumentBuilderFactory
import kotlin.random.Random

@RestController
@CrossOrigin("*")
class ShopController(private val jdbc: JdbcTemplate) {
    @GetMapping("/orders")
    fun orders(@RequestParam customer: String) = jdbc.queryForList("select * from orders where customer = '$customer'")

    @PostMapping("/export")
    fun export(@RequestParam name: String) = Runtime.getRuntime().exec("zip /tmp/out.zip $name")

    @PostMapping("/import")
    fun import(@RequestBody body: ByteArray) = ObjectInputStream(body.inputStream()).readObject()

    @PostMapping("/feed")
    fun feed(@RequestBody xml: String) = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(xml.byteInputStream())

    @PostMapping("/upload")
    fun upload(@RequestParam file: MultipartFile) = file.transferTo(File("/srv/uploads", file.originalFilename))

    @GetMapping("/back")
    fun back(@RequestParam next: String) = "redirect:$next"

    fun hash(password: String) = MessageDigest.getInstance("MD5").digest(password.toByteArray())

    fun encrypt(data: ByteArray) = Cipher.getInstance("AES").doFinal(data)

    fun resetToken(): String {
        val resetToken = Random.nextLong().toString()
        return resetToken
    }

    fun pending(): Nothing = TODO("refunds")
}
