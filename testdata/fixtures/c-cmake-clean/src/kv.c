#include "kv/kv.h"

#include <errno.h>
#include <limits.h>
#include <stdlib.h>
#include <string.h>

static char *dup_range(const char *s, size_t n) {
    char *p = calloc(n + 1, 1);
    if (p == NULL) {
        return NULL;
    }
    memcpy(p, s, n);
    return p;
}

int kv_parse(const char *line, size_t len, struct kv_pair *out) {
    const char *eq;
    char *key = NULL;
    char *value = NULL;

    if (line == NULL || out == NULL || len == 0) {
        return -1;
    }
    eq = memchr(line, '=', len);
    if (eq == NULL || eq == line) {
        return -1;
    }
    key = dup_range(line, (size_t)(eq - line));
    value = dup_range(eq + 1, len - (size_t)(eq - line) - 1);
    if (key == NULL || value == NULL) {
        free(key);
        free(value);
        return -1;
    }
    out->key = key;
    out->value = value;
    return 0;
}

void kv_pair_free(struct kv_pair *p) {
    if (p == NULL) {
        return;
    }
    free(p->key);
    free(p->value);
    p->key = NULL;
    p->value = NULL;
}

int kv_parse_port(const char *s, unsigned short *out) {
    char *end = NULL;
    long v;

    if (s == NULL || out == NULL || *s == '\0') {
        return -1;
    }
    errno = 0;
    v = strtol(s, &end, 10);
    if (errno != 0 || *end != '\0' || v < 1 || v > 65535) {
        return -1;
    }
    *out = (unsigned short)v;
    return 0;
}
