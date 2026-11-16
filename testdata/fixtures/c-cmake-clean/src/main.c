#include "kv/kv.h"

#include <stdio.h>
#include <string.h>

int main(void) {
    char line[256];
    int rc = 0;

    while (fgets(line, sizeof line, stdin) != NULL) {
        struct kv_pair p = {0};
        size_t n = strcspn(line, "\n");

        if (kv_parse(line, n, &p) != 0) {
            fprintf(stderr, "malformed line: %.*s\n", (int)n, line);
            rc = 1;
            continue;
        }
        printf("%s -> %s\n", p.key, p.value);
        kv_pair_free(&p);
    }
    return rc;
}
