package com.example.shop;

import javax.net.ssl.HttpsURLConnection;
import java.net.URL;

public class PartnerClient {
    String fetch(String url) throws Exception {
        HttpsURLConnection conn = (HttpsURLConnection) new URL(url).openConnection();
        conn.setHostnameVerifier((host, session) -> true);
        return new String(conn.getInputStream().readAllBytes());
    }
}
