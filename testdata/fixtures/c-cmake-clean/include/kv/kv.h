#ifndef KV_KV_H
#define KV_KV_H

#include <stddef.h>

/* A parsed "key=value" pair. Both strings are owned by the pair. */
struct kv_pair {
    char *key;
    char *value;
};

/* Parses one "key=value" line of at most len bytes into *out.
 * Returns 0 on success and -1 on malformed input or allocation failure;
 * *out is untouched on failure. Release the result with kv_pair_free. */
int kv_parse(const char *line, size_t len, struct kv_pair *out);

/* Frees the strings of a pair; accepts NULL. */
void kv_pair_free(struct kv_pair *p);

/* Parses a decimal port number (1-65535). Returns 0 on success, -1 otherwise. */
int kv_parse_port(const char *s, unsigned short *out);

#endif
