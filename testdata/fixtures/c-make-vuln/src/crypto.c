#include <stdlib.h>
#include <time.h>
#include <curl/curl.h>
#include <openssl/evp.h>
#include <openssl/md5.h>
#include <openssl/ssl.h>

int make_session_token(void) {
    srand((unsigned)time(NULL));
    int session_token = rand();
    return session_token;
}

void hash_password(const unsigned char *pw, size_t n, unsigned char *out) {
    MD5(pw, n, out);
}

const EVP_CIPHER *note_cipher(void) {
    return EVP_des_ede3_cbc();
}

void insecure_tls(SSL_CTX *ctx, CURL *curl) {
    SSL_CTX_set_verify(ctx, SSL_VERIFY_NONE, NULL);
    curl_easy_setopt(curl, CURLOPT_SSL_VERIFYPEER, 0L);
}
