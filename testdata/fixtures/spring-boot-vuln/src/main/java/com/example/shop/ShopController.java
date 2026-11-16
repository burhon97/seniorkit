package com.example.shop;

import io.jsonwebtoken.Jwts;
import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.InputStream;
import java.io.ObjectInputStream;
import java.security.MessageDigest;
import java.util.List;
import java.util.Map;
import java.util.Random;
import javax.crypto.Cipher;
import javax.xml.parsers.DocumentBuilderFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.CrossOrigin;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.multipart.MultipartFile;

@RestController
@CrossOrigin
public class ShopController {
    private final JdbcTemplate jdbc;

    public ShopController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @GetMapping("/products")
    List<Map<String, Object>> search(@RequestParam String q) {
        return jdbc.queryForList("SELECT * FROM products WHERE name LIKE '%" + q + "%'");
    }

    @PostMapping("/thumbnail")
    String thumbnail(@RequestParam String file) throws Exception {
        Process p = Runtime.getRuntime().exec("convert " + file + " thumb.png");
        return "exit " + p.waitFor();
    }

    @PostMapping("/cart")
    Object restoreCart(@RequestBody byte[] body) throws Exception {
        ObjectInputStream in = new ObjectInputStream(new ByteArrayInputStream(body));
        return in.readObject();
    }

    @PostMapping("/import")
    Object importXml(InputStream xml) throws Exception {
        return DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(xml);
    }

    @PostMapping("/upload")
    String upload(MultipartFile file) throws Exception {
        file.transferTo(new File("/srv/uploads", file.getOriginalFilename()));
        return "ok";
    }

    @GetMapping("/login/next")
    String next(@RequestParam String url) {
        return "redirect:" + url;
    }

    String hashPassword(String password) throws Exception {
        return new String(MessageDigest.getInstance("MD5").digest(password.getBytes()));
    }

    byte[] encrypt(byte[] data, javax.crypto.SecretKey key) throws Exception {
        Cipher c = Cipher.getInstance("DES/ECB/PKCS5Padding");
        c.init(Cipher.ENCRYPT_MODE, key);
        return c.doFinal(data);
    }

    String resetToken() {
        String resetToken = Long.toHexString(new Random().nextLong());
        return resetToken;
    }

    String user(String token) {
        return Jwts.parser().setSigningKey("changeme").build().parseSignedClaims(token).getPayload().getSubject();
    }

    String adminEmail() {
        return System.getenv("ADMIN_EMAIL");
    }

    void audit(String event) {
        try {
            jdbc.update("INSERT INTO audit(event) VALUES (?)", event);
        } catch (Exception e) {
        }
    }

    void report() {
        try {
            jdbc.execute("VACUUM");
        } catch (Exception e) {
            e.printStackTrace();
        }
    }
}
