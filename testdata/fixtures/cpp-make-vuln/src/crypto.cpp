#include <cstdlib>
#include <string>

#include <curl/curl.h>
#include <openssl/evp.h>
#include <openssl/md5.h>
#include <openssl/ssl.h>

std::string new_session_token() {
    std::string session_token = std::to_string(std::rand());
    return session_token;
}

void fingerprint(const unsigned char* data, size_t len, unsigned char* out) {
    MD5(data, len, out);
}

const EVP_CIPHER* note_cipher() {
    return EVP_des_ede3_cbc();
}

void insecure_clients(SSL_CTX* ctx, CURL* curl) {
    SSL_CTX_set_verify(ctx, SSL_VERIFY_NONE, nullptr);
    curl_easy_setopt(curl, CURLOPT_SSL_VERIFYPEER, 0L);
}
