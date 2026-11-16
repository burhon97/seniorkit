#include "kv/kv.h"

#include <stdio.h>
#include <string.h>

static int failures;

#define CHECK(cond)                                                    \
    do {                                                               \
        if (!(cond)) {                                                 \
            fprintf(stderr, "%s:%d: CHECK failed: %s\n", __FILE__,     \
                    __LINE__, #cond);                                  \
            failures++;                                                \
        }                                                              \
    } while (0)

static void test_parse_valid(void) {
    struct kv_pair p = {0};
    CHECK(kv_parse("name=kv", 7, &p) == 0);
    CHECK(strcmp(p.key, "name") == 0);
    CHECK(strcmp(p.value, "kv") == 0);
    kv_pair_free(&p);
}

static void test_parse_rejects_malformed(void) {
    struct kv_pair p = {0};
    CHECK(kv_parse("novalue", 7, &p) == -1);
    CHECK(kv_parse("=x", 2, &p) == -1);
    CHECK(kv_parse("", 0, &p) == -1);
    CHECK(kv_parse(NULL, 3, &p) == -1);
    CHECK(p.key == NULL && p.value == NULL);
}

static void test_parse_port(void) {
    unsigned short port = 0;
    CHECK(kv_parse_port("8080", &port) == 0 && port == 8080);
    CHECK(kv_parse_port("0", &port) == -1);
    CHECK(kv_parse_port("65536", &port) == -1);
    CHECK(kv_parse_port("12abc", &port) == -1);
    CHECK(kv_parse_port("", &port) == -1);
}

int main(void) {
    test_parse_valid();
    test_parse_rejects_malformed();
    test_parse_port();
    if (failures != 0) {
        fprintf(stderr, "%d check(s) failed\n", failures);
        return 1;
    }
    return 0;
}
